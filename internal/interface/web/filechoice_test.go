package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// TestEveryFileAFormSendsIsNamedOnceChosen holds every file input a form sends
// to a place on the page that says which files were chosen, marked with the
// input's id in data-files-of. The input itself stays out of sight, because the
// browser draws it in its own language, so without that place a file is chosen
// invisibly: the portal's two forms took a customer's files and showed nothing
// until the ticket came back with them, while the agents' form named each one.
// The profile picture and the logo send no field of a form - each is shown as
// the picture it is - so an input without a name is not asked.
func TestEveryFileAFormSendsIsNamedOnceChosen(t *testing.T) {
	page := asset(t, "/")

	id := regexp.MustCompile(`\bid="([^"]+)"`)
	sent := regexp.MustCompile(`\bname="[^"]+"`)
	asked := 0

	for _, input := range regexp.MustCompile(`<input type="file"[^>]*>`).FindAllString(page, -1) {
		if !sent.MatchString(input) {
			continue
		}

		named := id.FindStringSubmatch(input)
		if named == nil {
			t.Errorf("a file input a form sends has no id to be named by: %s", input)

			continue
		}

		asked++

		if !strings.Contains(page, `data-files-of="`+named[1]+`"`) {
			t.Errorf("#%s is sent with its form, and nothing on the page says which files were chosen", named[1])
		}
	}

	if asked < 3 {
		t.Fatalf("found %d file inputs a form sends, so this scan has stopped reading the page", asked)
	}
}
