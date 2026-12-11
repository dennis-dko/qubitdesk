package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// Every function, binding and class a script declares is used by something.
//
// The scripts have no build step and no linter that would say so: a declaration
// whose last caller went keeps its doc comment, reads as part of the code, and
// tells the next reader something about the page that is no longer true.
// timesheetFilterQuery was the one this found - "the same filters as a query
// string for the export" - after the export menu had made exportWorkbook build
// its own query from timesheetFilterParams, so the export no longer used it at
// all. deadcode does this for the Go side; nothing did it for the scripts.
//
// A declaration counts as used when its name appears anywhere else in the four
// scripts with their comments taken out. Strings are kept, so a name handed over
// as a string is a use; a name mentioned only in prose is not. Only declarations
// at the start of a line are asked about - the top level of each file, which is
// where everything a page calls from elsewhere lives.
func TestEveryDeclarationInTheScriptsIsUsed(t *testing.T) {
	scripts := []string{"app.js", "theme.js", "sw.js", "api-docs.js"}
	identifier := regexp.MustCompile(`[A-Za-z_$][\w$]*`)
	declared := regexp.MustCompile(
		`(?m)^(?:async\s+)?(?:function\*?\s+|class\s+|(?:const|let|var)\s+)([A-Za-z_$][\w$]*)`)

	code := map[string]string{}
	occurrences := map[string]int{}

	for _, name := range scripts {
		code[name] = withoutScriptComments(readAsset(t, name))

		for _, word := range identifier.FindAllString(code[name], -1) {
			occurrences[word]++
		}
	}

	if occurrences["fillTable"] < 2 {
		t.Fatal("app.js does not use fillTable twice, so this test is no longer reading the scripts")
	}

	for _, name := range scripts {
		for _, match := range declared.FindAllStringSubmatchIndex(code[name], -1) {
			if word := code[name][match[2]:match[3]]; occurrences[word] < 2 {
				line := strings.Count(code[name][:match[0]], "\n") + 1
				t.Errorf("%s:%d declares %s, and nothing in the scripts uses it", name, line, word)
			}
		}
	}
}

// The reader above is only as good as what it takes for a comment: a // inside a
// string taken for one cuts the rest of the line away, and every name on it with
// it, and a /* inside 'image/*' would swallow code up to the next */.
func TestTheScriptReaderDropsCommentsAndNothingElse(t *testing.T) {
	src := "const a = 'https://kept/a'; // dropped1\n" +
		"const b = \"image/*\"; /* dropped2 */ const c = 1;\n" +
		"const d = /\\/\\/kept-d/g.test(x); // dropped3\n" +
		"const e = `${a} // kept-e`;\n" +
		"/**\n * dropped4\n */\n" +
		"const f = 4 / 2; const g = 'kept-g';\n"

	got := withoutScriptComments(src)

	for _, kept := range []string{"https://kept/a", `"image/*"`, "const c = 1", `/\/\/kept-d/g`, "// kept-e`", "kept-g"} {
		if !strings.Contains(got, kept) {
			t.Errorf("the reader lost %q:\n%s", kept, got)
		}
	}

	for _, dropped := range []string{"dropped1", "dropped2", "dropped3", "dropped4"} {
		if strings.Contains(got, dropped) {
			t.Errorf("the reader kept the comment %q:\n%s", dropped, got)
		}
	}

	if strings.Count(got, "\n") != strings.Count(src, "\n") {
		t.Errorf("the reader moved the lines: %d of %d left", strings.Count(got, "\n"), strings.Count(src, "\n"))
	}
}

// withoutScriptComments blanks a script's comments and keeps everything else - its
// strings, its template literals and its regular expressions - so that a //
// inside 'https://' or a /* inside 'image/*' is not taken for one. Line breaks
// inside a comment are kept, so line numbers stay where they were.
func withoutScriptComments(src string) string {
	const (
		inCode = iota
		inString
		inLineComment
		inBlockComment
		inRegexp
	)

	var (
		out      strings.Builder
		state    = inCode
		quote    byte
		inClass  bool
		previous byte = '\n' // the last character of code that was not a space
	)

	for i := 0; i < len(src); i++ {
		c := src[i]

		var next byte
		if i+1 < len(src) {
			next = src[i+1]
		}

		switch state {
		case inCode:
			switch {
			case c == '/' && next == '/':
				state = inLineComment
				i++

				continue
			case c == '/' && next == '*':
				state = inBlockComment
				i++

				continue
			case c == '/' && strings.IndexByte("(,=:[!&|?{};+-*%<>~^\n", previous) >= 0:
				state, inClass = inRegexp, false
			case c == '\'' || c == '"' || c == '`':
				state, quote = inString, c
			}

			out.WriteByte(c)

			if c != ' ' && c != '\t' && c != '\r' {
				previous = c
			}
		case inString:
			out.WriteByte(c)

			if c == '\\' && i+1 < len(src) {
				i++
				out.WriteByte(src[i])

				continue
			}

			if c == quote {
				state, previous = inCode, c
			}
		case inRegexp:
			out.WriteByte(c)

			switch {
			case c == '\\' && i+1 < len(src):
				i++
				out.WriteByte(src[i])
			case c == '[':
				inClass = true
			case c == ']':
				inClass = false
			case c == '/' && !inClass:
				state, previous = inCode, c
			case c == '\n':
				// Not a regular expression after all - a division at the end of a
				// line - so the line ends whatever it was.
				state, previous = inCode, c
			}
		case inLineComment:
			if c == '\n' {
				state = inCode
				out.WriteByte(c)
			}
		case inBlockComment:
			if c == '*' && next == '/' {
				state = inCode
				i++
			} else if c == '\n' {
				out.WriteByte(c)
			}
		}
	}

	return out.String()
}
