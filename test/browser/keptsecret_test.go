//go:build browser

package browser

import (
	"encoding/json"
	"testing"

	"github.com/chromedp/chromedp"
)

// The directory's bind password and the provider's client secret are shown as
// filled, masked boxes where one is stored, and the page never holds either.
//
// Asked for by the maintainer on 2026-12-03: every field shows what was saved. A
// secret itself cannot be - the server never sends it, for the reason the
// database password's case gives - but an empty box beside a stored one read as
// "none stored". So both boxes hold the database card's stand-in, which is never
// sent: saving a card as it stands sends no secret, and the server keeps the one
// stored. Clicked into, a box is empty for typing; left empty, it stands for the
// stored one again.
func TestTheDirectoryAndProviderSecretsAreShownKeptAndNeverHeld(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	if status := p.askThePage("PUT", "/settings/ldap", `JSON.stringify({
		enabled: false, host: 'ldap.example.com', port: 389, baseDn: 'ou=people,dc=example,dc=com',
		bindDn: 'cn=reader,dc=example,dc=com', bindPassword: 'the-bind-secret', userFilter: '(uid=%s)',
		nameAttribute: 'cn', emailAttribute: 'mail', idAttribute: 'entryUUID', defaultRole: 'agent' })`); status != "200" {
		t.Fatalf("storing a directory answered %s", status)
	}

	if status := p.askThePage("PUT", "/settings/openid", `JSON.stringify({
		enabled: false, issuer: 'https://id.example.com/dex', clientId: 'qubitdesk',
		clientSecret: 'the-client-secret', label: 'Test' })`); status != "200" {
		t.Fatalf("storing a provider answered %s", status)
	}

	p.run("open Settings", p.openFromTheAccount("admin"))
	p.showTabOf("#form-ldap")

	// What the cards send, passed on to the server as it is.
	p.run("watch what is sent", chromedp.Evaluate(`(async () => {
		const server = api;
		window.sent = [];
		api = (path, options) => {
			if (options?.method === 'PUT' && (path === '/settings/ldap' || path === '/settings/openid')) {
				window.sent.push({ path, body: JSON.parse(options.body) });
			}
			return server(path, options);
		};
		await loadAdmin();
		return true;
	})()`, nil, awaitPromise))

	type box struct {
		Type    string `json:"type"`
		Kept    bool   `json:"kept"`
		EyeShut bool   `json:"eyeShut"`
	}

	read := func(form, name string) box {
		var b box

		p.evalJSON(`JSON.stringify((() => {
			const field = document.querySelector('`+form+`').elements.`+name+`;
			const eye = field.closest('.password-field')?.querySelector('button');
			return { type: field.type, kept: field.value === '•'.repeat(8), eyeShut: !!eye && eye.disabled };
		})())`, &b)

		return b
	}

	for _, secret := range []struct{ form, name string }{
		{"#form-ldap", "bindPassword"},
		{"#form-openid", "clientSecret"},
	} {
		if b := read(secret.form, secret.name); b.Type != "password" || !b.Kept || !b.EyeShut {
			t.Errorf("%s's %s is of type %q, holds the stand-in %v, eye shut %v; want a filled, masked box with nothing to reveal",
				secret.form, secret.name, b.Type, b.Kept, b.EyeShut)
		}
	}

	// Saved as they stand, both send no secret.
	p.run("save the directory as it stands", chromedp.Evaluate(`document.querySelector('#form-ldap').requestSubmit()`, nil),
		chromedp.Poll(`window.sent.length > 0`, nil))
	p.showTabOf("#form-openid")
	p.run("save the provider as it stands", chromedp.Evaluate(`document.querySelector('#form-openid').requestSubmit()`, nil),
		chromedp.Poll(`window.sent.length > 1`, nil))

	var sent []struct {
		Path string         `json:"path"`
		Body map[string]any `json:"body"`
	}

	var raw string

	p.run("what was sent", chromedp.Evaluate(`JSON.stringify(window.sent)`, &raw))

	if err := json.Unmarshal([]byte(raw), &sent); err != nil {
		t.Fatalf("reading what was sent: %v; %s", err, raw)
	}

	for _, request := range sent {
		for _, name := range []string{"bindPassword", "clientSecret"} {
			if value, ok := request.Body[name].(string); ok && value != "" {
				t.Errorf("saving %s as it stood sent %s %q; want nothing, which keeps the one stored",
					request.Path, name, value)
			}
		}
	}

	var stored struct {
		Password bool `json:"password"`
		Secret   bool `json:"secret"`
	}

	p.awaitJSON(`(async () => ({ password: (await api('/settings/ldap')).hasPassword,
		secret: (await api('/settings/openid')).hasSecret }))()`, &stored)

	if !stored.Password || !stored.Secret {
		t.Errorf("after saving as they stood the server keeps a bind password %v and a client secret %v; want both",
			stored.Password, stored.Secret)
	}

	// Clicked into, the box is empty for typing; left empty, it stands for the
	// stored one again.
	var typing, left string

	p.run("click into the client secret", chromedp.Evaluate(`(() => {
		const field = document.querySelector('#form-openid').elements.clientSecret;
		field.focus();
		return field.value;
	})()`, &typing))
	p.run("leave it empty", chromedp.Evaluate(`(() => {
		const field = document.querySelector('#form-openid').elements.clientSecret;
		field.blur();
		return field.value === '•'.repeat(8) ? 'kept' : field.value;
	})()`, &left))

	if typing != "" || left != "kept" {
		t.Errorf("clicked into, the box holds %q, and left empty %q; want it empty for typing and then the stand-in again",
			typing, left)
	}
}
