package web_test

import (
	"strings"
	"testing"
)

// Every row that offers an action names its record.
//
// A table is drawn again whenever what it shows may have changed, and a row's
// open menu is opened again over the row of the same record - see
// rowMenuToKeep. A row that names none loses its menu from under the pointer:
// only the accounts and the roles named theirs, and twenty-four tables did
// not, so whoever opened a team's menu while a save was still reloading the
// screens watched it go.
func TestEveryRowWithActionsNamesItsRecord(t *testing.T) {
	const opening = "el('tr', "

	script := readAsset(t, "app.js")
	offering := 0

	for at := strings.Index(script, opening); at >= 0; {
		row := bracketed(script, at+len("el"))
		if row == "" {
			t.Fatalf("the row at line %d is never closed; the reading no longer matches the script",
				strings.Count(script[:at], "\n")+1)
		}

		// The cell as a child of the row, or built above it and handed over.
		if strings.Contains(row, "class: 'actions'") || strings.HasSuffix(strings.TrimRight(row, ",\n )"), " actions") {
			offering++

			if !strings.Contains(row, "'data-record': ") {
				t.Errorf("the row at line %d offers actions and names no record: %s",
					strings.Count(script[:at], "\n")+1, firstLine(row))
			}
		}

		next := strings.Index(script[at+len(opening):], opening)
		if next < 0 {
			break
		}

		at += len(opening) + next
	}

	if offering < 20 {
		t.Errorf("found %d rows offering actions; the reading no longer matches the script", offering)
	}
}

// bracketed is the script from the bracket at the index given to the one that
// closes it, and nothing where none does. What stands in a string, a template
// or a comment is passed over, because a bracket there closes nothing.
func bracketed(script string, at int) string {
	depth := 0

	for i := at; i < len(script); i++ {
		switch script[i] {
		case '\'', '"', '`':
			i = endOfText(script, i)
		case '/':
			if strings.HasPrefix(script[i:], "//") {
				i += strings.IndexByte(script[i:], '\n')
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth == 0 {
				return script[at : i+1]
			}
		}
	}

	return ""
}

// endOfText is where the string or the template opened at the index given ends,
// which a template can hold others in.
func endOfText(script string, at int) int {
	for i := at + 1; i < len(script); i++ {
		switch {
		case script[i] == '\\':
			i++
		case script[i] == script[at]:
			return i
		case script[at] == '`' && strings.HasPrefix(script[i:], "${"):
			i += len(bracketed(script, i+1))
		}
	}

	return len(script)
}

// firstLine is what a stretch of the script says up to its first line break.
func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")

	return line
}
