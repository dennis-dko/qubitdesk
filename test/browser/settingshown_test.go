//go:build browser

package browser

import (
	"fmt"
	"sort"
	"testing"
)

// Every setting a card holds is shown as it was saved once the page is loaded
// again: the directory, the provider, the zone, the managers, notifications, the
// limits, the log and the backups' plan.
//
// The maintainer saved the directory, the provider and the database on
// 2026-12-03 and found all three cards empty after a reload - Firefox had filled
// his sign-in into them, see TestAFormTheBrowserFillsInGoesOnShowingWhatIsSaved -
// and his wish was the general one: whatever was saved is what a field shows,
// and where nothing is, what the configuration supplies. The second half is held
// card by card where the configuration has a say; this holds every field of
// these cards to the first, so a loader that stops filling one is a red case
// rather than an empty field somebody finds.
func TestEverySettingIsShownAsSavedAfterAReload(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for _, store := range []struct{ path, body string }{
		{"/settings/ldap", `{ enabled: false, host: 'ldap.example.com', port: 1389, startTls: true, useTls: false,
			skipVerify: false, baseDn: 'ou=people,dc=example,dc=com', bindDn: 'cn=reader,dc=example,dc=com',
			userFilter: '(uid=%s)', nameAttribute: 'displayName', emailAttribute: 'mail',
			idAttribute: 'entryUUID', defaultRole: 'user' }`},
		{"/settings/openid", `{ enabled: false, issuer: 'https://id.example.com/dex', clientId: 'qubitdesk',
			label: 'Dex (Test)' }`},
		{"/settings/timezone", `{ timezone: 'Europe/Berlin' }`},
		{"/settings/managers", `{ enabled: true }`},
		{"/settings/push", `{ enabled: true }`},
		{"/settings/operational", `{ sessionIdleMinutes: 45, maxDailyHours: 9, rateLimit: 300,
			rateLimitWindowSeconds: 60 }`},
		{"/settings/telemetry", `{ logLevel: 'DEBUG' }`},
		{"/settings/backups/plan", `{ schedule: '0 2 * * *', keep: 9 }`},
	} {
		if status := p.askThePage("PUT", store.path, "JSON.stringify("+store.body+")"); status != "200" {
			t.Fatalf("storing %s answered %s", store.path, status)
		}
	}

	p.reload()
	p.run("open Settings", p.openFromTheAccount("admin"))

	want := map[string]map[string]string{
		"#form-ldap": {
			"enabled": "false", "host": "ldap.example.com", "port": "1389", "startTls": "true", "useTls": "false",
			"skipVerify": "false", "baseDn": "ou=people,dc=example,dc=com", "bindDn": "cn=reader,dc=example,dc=com",
			"userFilter": "(uid=%s)", "nameAttribute": "displayName", "emailAttribute": "mail",
			"idAttribute": "entryUUID", "defaultRole": "user",
		},
		"#form-openid":      {"enabled": "false", "issuer": "https://id.example.com/dex", "clientId": "qubitdesk", "label": "Dex (Test)"},
		"#form-timezone":    {"timezone": "Europe/Berlin"},
		"#form-managers":    {"enabled": "true"},
		"#form-push":        {"enabled": "true"},
		"#form-operational": {"sessionIdleMinutes": "45", "maxDailyHours": "9", "rateLimit": "300", "rateLimitWindowSeconds": "60"},
		"#form-telemetry":   {"logLevel": "DEBUG"},
		"#form-backup-plan": {"schedule": "0 2 * * *", "keep": "9"},
	}

	forms := make([]string, 0, len(want))
	for form := range want {
		forms = append(forms, form)
	}

	sort.Strings(forms)

	for _, form := range forms {
		p.showTabOf(form)

		var shown map[string]string

		p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
			const form = document.querySelector(%q);
			const values = {};
			for (const field of form.elements) {
				if (!field.name) continue;
				values[field.name] = field.type === 'checkbox' ? String(field.checked) : field.value;
			}
			return values;
		})())`, form), &shown)

		for field, value := range want[form] {
			if shown[field] != value {
				t.Errorf("after a reload %s shows %s as %q, want the saved %q", form, field, shown[field], value)
			}
		}
	}
}
