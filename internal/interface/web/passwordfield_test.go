package web_test

import (
	"regexp"
	"testing"
)

// Every password field but the sign-in's tells a browser's password manager what
// it holds, so that the manager does not put the sign-in into it.
//
// Firefox fills the saved sign-in into every pair of a text field and a password
// field the moment the page loads, unless the password field says it holds a new
// password - "off" does not stop it there, Firefox ignores that on a password
// field. The directory's bind password, the provider's client secret and the
// database's password said nothing, so all three cards were filled with the
// administrator's own address and password on every load; the page took that for
// somebody editing them, and a press of Save would have stored that password as
// the bind password. The sign-in's own field is left to the sign-in.
func TestEveryPasswordFieldSaysWhatItHolds(t *testing.T) {
	markup := asset(t, "/")

	forms := regexp.MustCompile(`(?s)<form[^>]*id="([^"]+)"[^>]*>(.*?)</form>`).FindAllStringSubmatch(markup, -1)
	fields := regexp.MustCompile(`<input[^>]*type="password"[^>]*>`)
	token := regexp.MustCompile(`autocomplete="(new-password|current-password)"`)

	checked := 0

	for _, form := range forms {
		if form[1] == "form-login" {
			continue
		}

		for _, field := range fields.FindAllString(form[2], -1) {
			checked++

			if !token.MatchString(field) {
				t.Errorf("a password field in %s does not say whether it holds a new or the current "+
					"password, so a password manager fills the sign-in into it: %s", form[1], field)
			}
		}
	}

	if checked < 5 {
		t.Fatalf("found %d password fields outside the sign-in; this guard is reading the wrong markup", checked)
	}
}
