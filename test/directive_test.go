package test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// CLAUDE.md points at exact lines, and nothing kept them pointing there.
//
// Nine places in that file and in doc/audit-method.md name a `file.go:N` and
// say what is at it - the one permitted panic and the two Must... calls that
// are panics under another name, the statement formatting model.RoleUser into
// SQL (one of those sqlformat_test.go names), the directory GoFr reads its
// configuration from, the one time.Sleep, and three of the four deliberate
// calls to VisibleTo instead of RequireVisible, which visibleto_test.go names.
// They are the difference between "audit this rule and read the exception" and "audit this
// rule and rediscover the exception", which is most of what makes an audit of
// this repository cheap rather than expensive.
//
// Two of the original seven had drifted by the time anybody looked: the Sprintf exception
// had moved 1308 -> 1337 as the migration chain grew, and the VisibleTo call
// 259 -> 272. Neither is wrong in a way anything would report. An auditor
// following either reference reads an unremarkable line, concludes the exception
// is gone, and either files the real one as a violation or, worse, trusts the
// document over the tree.
//
// CLAUDE.md's own rule is that a directive which has stopped being true is worse
// than no directive. This is the mechanism that rule was missing.
//
// The expected substring is written here rather than parsed out of the prose
// around the reference. That is the duplication, and it is the point: this test
// is what compares the two, and it cannot do that by reading only one of them.
func TestCLAUDEmdStillPointsAtWhatItSaysItDoes(t *testing.T) {
	references := []struct {
		// path as CLAUDE.md writes it, which is sometimes only the base name.
		reference string
		// resolved is the path from the repository root.
		resolved string
		line     int
		contains string
	}{
		{
			reference: "internal/interface/web/web.go:75",
			resolved:  "internal/interface/web/web.go",
			line:      75,
			contains:  "panic(",
		},
		// The two Must... sites beside it. They are panics the word `panic(`
		// does not find, which is why the document names them and why they are
		// watched here: the rule about them is a rule about where they sit, so a
		// reference that has drifted off the declaration says nothing at all.
		{
			reference: "internal/application/v1/service/service.go:19",
			resolved:  "internal/application/v1/service/service.go",
			line:      19,
			contains:  "regexp.MustCompile(",
		},
		{
			reference: "internal/interface/api/v1/rest/security.go:150",
			resolved:  "internal/interface/api/v1/rest/security.go",
			line:      150,
			contains:  "netip.MustParsePrefix(",
		},
		// The statement's own words rather than "fmt.Sprintf(", which some thirty
		// lines of that file satisfy - so the reference slid from the statement
		// formatting model.RoleUser onto one formatting a column type, and stayed
		// green the whole way.
		{
			reference: "internal/infrastructure/persistence/migration/migration.go:1586",
			resolved:  "internal/infrastructure/persistence/migration/migration.go",
			line:      1586,
			contains:  "WHERE name = '%s') WHERE role_id IS NULL",
		},
		{
			reference: "internal/infrastructure/config/datasource.go:143",
			resolved:  "internal/infrastructure/config/datasource.go",
			line:      143,
			contains:  "const configLocation",
		},
		{
			reference: "restart_handler.go:575",
			resolved:  "internal/interface/api/v1/rest/restart_handler.go",
			line:      575,
			contains:  "time.Sleep(",
		},
		{
			reference: "project_application_service.go:252",
			resolved:  "internal/application/v1/service/project_application_service.go",
			line:      252,
			contains:  "VisibleTo(",
		},
		{
			reference: "workbook_application_service.go:631",
			resolved:  "internal/application/v1/service/workbook_application_service.go",
			line:      631,
			contains:  "VisibleTo(",
		},
		{
			reference: "timesheet_application_service.go:474",
			resolved:  "internal/application/v1/service/timesheet_application_service.go",
			line:      474,
			contains:  "VisibleTo(",
		},
	}

	root := ".."
	directives := rules(t, root)

	// Every reference in the table is one CLAUDE.md actually makes. Without this
	// the table could quietly outlive the sentence that needed it, and go on
	// passing about a reference nobody reads any more.
	for _, want := range references {
		if !strings.Contains(directives, "`"+want.reference+"`") {
			t.Errorf("this test expects CLAUDE.md or doc/audit-method.md to cite %s and it no longer does; "+
				"drop the row if the directive went, or fix the row if it moved",
				want.reference)
		}
	}

	// And every reference CLAUDE.md makes is one this table checks, or a new
	// directive would be added with nothing watching it.
	cited := regexp.MustCompile("`([a-zA-Z0-9_/.-]+\\.go):([0-9]+)`")

	for _, m := range cited.FindAllStringSubmatch(directives, -1) {
		found := false

		for _, want := range references {
			if want.reference == m[1]+":"+m[2] {
				found = true

				break
			}
		}

		if !found {
			t.Errorf("CLAUDE.md or doc/audit-method.md cites %s:%s and this test does not check it, "+
				"so nothing would notice when it drifts", m[1], m[2])
		}
	}

	for _, want := range references {
		lines := strings.Split(read(t, filepath.Join(root, want.resolved)), "\n")

		if want.line > len(lines) {
			t.Errorf("CLAUDE.md or doc/audit-method.md cites %s but the file has only %d lines",
				want.reference, len(lines))

			continue
		}

		if strings.Contains(lines[want.line-1], want.contains) {
			continue
		}

		// Say where it went. An auditor reading this failure wants the new line
		// number, not the news that the old one is wrong - and finding it by hand
		// in a 1,554-line migration chain is the tedious half of the job.
		t.Errorf("CLAUDE.md or doc/audit-method.md cites %s for %q and line %d reads %q%s",
			want.reference, want.contains, want.line,
			strings.TrimSpace(lines[want.line-1]), whereItWent(lines, want.contains))
	}
}

// CLAUDE.md counts its citations in prose and files that count among the numbers
// it keeps exact, and the test above is not what keeps it so: it holds the
// citations to its table and never reads the sentence counting them, which went
// on saying seven after there were nine. A count this cannot find is reported
// too, because passing over it would look exactly like one that agrees.
func TestCLAUDEmdCountsTheCitationsItMakes(t *testing.T) {
	directives := rules(t, "..")

	cited := map[string]bool{}
	for _, m := range regexp.MustCompile("`([a-zA-Z0-9_/.-]+\\.go:[0-9]+)`").FindAllStringSubmatch(directives, -1) {
		cited[m[1]] = true
	}

	numbers := map[string]int{
		"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7,
		"eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13,
		"fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18,
		"nineteen": 19, "twenty": 20,
	}

	counts := 0

	for _, m := range regexp.MustCompile(`\b([a-z]+) citations\b`).FindAllStringSubmatch(directives, -1) {
		said, isNumber := numbers[m[1]]
		if !isNumber {
			continue
		}

		counts++

		if said != len(cited) {
			t.Errorf("CLAUDE.md or doc/audit-method.md says %q and cites %d places", m[0], len(cited))
		}
	}

	if counts == 0 {
		t.Error("neither CLAUDE.md nor doc/audit-method.md counts its citations any more; " +
			"drop this test if the count went on purpose")
	}
}

// whereItWent names the lines that do carry the token, so the fix is a number
// somebody copies rather than a search somebody repeats.
func whereItWent(lines []string, token string) string {
	var found []string

	for i, line := range lines {
		if strings.Contains(line, token) {
			found = append(found, strconv.Itoa(i+1))
		}
	}

	if len(found) == 0 {
		return "; it appears nowhere in the file, so the directive itself may be out of date"
	}

	return "; " + token + " is now at line " + strings.Join(found, ", ")
}

func read(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}

	return strings.ReplaceAll(string(content), "\r\n", "\n")
}

// rules is CLAUDE.md and the audit method it points at, read as one document.
//
// The method left CLAUDE.md to keep it out of every session, and took paths,
// citations and task names with it; a check that read CLAUDE.md alone would
// have stopped watching those the day they moved.
func rules(t *testing.T, root string) string {
	t.Helper()

	return read(t, filepath.Join(root, "CLAUDE.md")) + "\n" +
		read(t, filepath.Join(root, "doc", "audit-method.md"))
}
