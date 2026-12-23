package web_test

import (
	"strings"
	"testing"
)

// A doc comment in the scripts belongs to the declaration directly below it.
//
// Eleven of them in app.js sat above another declaration's doc comment instead:
// somebody had put a new declaration, with its own comment, between a comment
// and the function it described. The function then stood further down with no
// description at all, and an editor showed both comments over the newcomer.
// Reading the file does not show it - each comment still reads correctly where
// it is - and test/doccomment_test.go, which asks the same of the Go side,
// never looks at the scripts.
//
// So: what follows on the line that closes a doc comment is code, not another
// comment and not an empty line - either way round it describes nothing, and one
// stood five hundred lines above its function behind an empty line. The first
// comment of a script is the script's own.
func TestNoDocCommentInTheScriptsIsCutLooseFromItsDeclaration(t *testing.T) {
	for _, script := range everyScript(t) {
		lines := strings.Split(readAsset(t, script), "\n")
		comments := 0

		for i := 0; i < len(lines); i++ {
			if !strings.HasPrefix(strings.TrimSpace(lines[i]), "/*") {
				continue
			}

			opened := i
			for !strings.HasSuffix(strings.TrimSpace(lines[i]), "*/") {
				i++
			}

			comments++

			if comments == 1 || !strings.HasPrefix(strings.TrimSpace(lines[opened]), "/**") {
				continue
			}

			below := strings.TrimSpace(lines[i+1])
			if below == "" || strings.HasPrefix(below, "/*") || strings.HasPrefix(below, "//") {
				t.Errorf("%s:%d: a doc comment has no declaration below it and describes nothing: %.80s",
					script, opened+1, strings.TrimSpace(lines[opened]+" "+strings.TrimSpace(lines[opened+1])))
			}
		}
	}
}
