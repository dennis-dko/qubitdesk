package web_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Every entry's comment is asked for the same way: under one word, whatever the
// API calls it, and in a box of several lines as long as the server keeps one. A
// change's description is no comment but what the change is about, and is asked
// for as itself.
func TestEveryCommentIsAskedForTheSameWay(t *testing.T) {
	const box = `<label class="wide" data-i18n="field.comment">Comment<textarea name="%s" rows="2" maxlength="%d" ` +
		`data-i18n-placeholder="field.optional" placeholder="optional"></textarea></label>`

	named := regexp.MustCompile(` name="(comment|note|description)"`)
	forms := regexp.MustCompile(`(?s)<form [^>]*id="([^"]+)".*?</form>`).FindAllStringSubmatch(asset(t, "/"), -1)
	asked := 0

	for _, form := range forms {
		if form[1] == "form-itsmchange" {
			continue
		}

		for _, line := range strings.Split(form[0], "\n") {
			found := named.FindStringSubmatch(line)
			if found == nil {
				continue
			}

			asked++

			if want := fmt.Sprintf(box, found[1], model.MaxDescriptionLength); strings.TrimSpace(line) != want {
				t.Errorf("%s asks for its %s with\n%s\nwant\n%s", form[1], found[1], strings.TrimSpace(line), want)
			}
		}
	}

	if asked == 0 {
		t.Fatal("no form asks for a comment, so this test is reading nothing")
	}
}
