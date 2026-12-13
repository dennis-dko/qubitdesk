package test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// CLAUDE.md names things, and until now only its line numbers were read back.
//
// TestCLAUDEmdStillPointsAtWhatItSaysItDoes covers the seven `file.go:N`
// citations, which is the sharpest kind of claim the document makes and also the
// narrowest: a hand-kept table of seven. Everything else the file asserts about
// the tree - the paths it names in passing, the packages its layout enumerates,
// the task targets it tells somebody to run - was unwatched, and none of it is
// visible to go vet, to staticcheck or to any suite, because the document is not
// compiled.
//
// The three cases below are the same idea widened, and they were taken from the
// directivecheck command in a sibling repository, where two claims had already
// gone stale before anything read them: a package the layout did not name, and a
// count that had moved from two to four while the sentence stating it had not.
// Nothing here is stale today - all three pass on the tree they were written
// against - so they are regression guards rather than a report of anything, and
// saying that plainly is part of what they are worth.
//
// Only claims with one mechanical answer are checked. The document also states
// things a program cannot settle - which remedy repairs a working copy, why the
// one permitted panic is permitted - and those stay unguarded on purpose. A check
// that guesses at prose is one whose output gets skimmed, and then the entries
// that are real go past unread.

// backticked matches the `...` spans the document uses for every path, command
// and identifier it names.
var backticked = regexp.MustCompile("`([^`]+)`")

// namedTask matches a task target the document tells somebody to run. The
// trailing alternation stops `task release VERSION=vX.Y.Z` from capturing the
// argument as part of the name.
var namedTask = regexp.MustCompile("`task ([a-z][a-z0-9:._-]*)(?:`| )")

// taskTarget matches a target declaration in the Taskfile, which is the only
// place a target is defined: two spaces, a name, a colon, end of line.
var taskTarget = regexp.MustCompile(`(?m)^  ([a-z][a-zA-Z0-9:._-]*):[ \t]*$`)

// fileSuffix lists the endings that make a backticked token a file rather than a
// directory, and it is the whole of that decision.
//
// The distinction is what makes this checkable at all. The document asserts that
// some paths exist and that others deliberately do not - there is no `adr/`, and
// `path` is imported nowhere - and telling an "exists" from a "deliberately does
// not" means reading the prose around it. Every one of those absence claims is a
// directory or a package. Reading file paths only makes that question disappear
// rather than answering it badly.
//
// An ending missing here is a kind of file the document can name wrongly without
// anything noticing, which is how the Android app's Kotlin went unread.
var fileSuffix = []string{
	".go", ".md", ".yml", ".yaml", ".json", ".js", ".css", ".html",
	".env", ".example", ".sh", ".conf", ".template", ".ldif", ".in", ".txt",
	".kt",
}

// ignoredPath lists the files the document names that are not in the tree, and
// that is the point of naming them: `deploy/.env` and `cmd/configs/datasource.json`
// hold real passwords and are git-ignored, so a clone that has them has been
// configured and a clone that has not is correct.
//
// Listed here rather than resolved with `git check-ignore`, for two reasons. It
// keeps the case free of a dependency on git being on the PATH, and it makes the
// next addition a decision somebody writes down instead of a rule that quietly
// widens.
var ignoredPath = map[string]bool{
	"deploy/.env":             true,
	"configs/datasource.json": true,
}

// TestCLAUDEmdNamesOnlyFilesThatAreThere checks every file path the document
// names against the tree.
func TestCLAUDEmdNamesOnlyFilesThatAreThere(t *testing.T) {
	root := ".."
	doc := rules(t, root)

	tops := childDirs(t, root)

	var checked int

	for _, token := range namedPaths(doc, tops) {
		if ignoredPath[token] {
			continue
		}

		checked++

		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(token))); err != nil {
			t.Errorf("CLAUDE.md or doc/audit-method.md names %s and the tree has no such file. Either the "+
				"file moved and the sentence naming it did not, or the sentence is "+
				"describing something that no longer exists", token)
		}
	}

	tree := treeFiles(t, root)

	for _, token := range shortenedPaths(doc, tops) {
		if ignoredPath[token] {
			continue
		}

		checked++

		if !slices.ContainsFunc(tree, func(file string) bool { return strings.HasSuffix("/"+file, "/"+token) }) {
			t.Errorf("CLAUDE.md or doc/audit-method.md names %s and no file in the tree ends in it. A directory "+
				"it was under may have been renamed, which takes it out of the check "+
				"above, since that one knows this repository's paths by their first "+
				"directory", token)
		}
	}

	// A path count that silently fell to zero would make this case pass while
	// reading nothing, which is the failure a document check is most prone to.
	// It named twelve paths when this was written, the one git-ignored path set
	// aside, and twenty-eight once the logic-read ledger had moved out of it; the
	// floor is below either rather than at one, so ordinary editing does not trip
	// it and an extraction that has stopped working does.
	if checked < 8 {
		t.Fatalf("only %d file paths were found in CLAUDE.md; the extraction has "+
			"stopped matching the document rather than the document having emptied",
			checked)
	}
}

// TestCLAUDEmdNamesEveryPackageUnderInternal checks the layout from the other
// direction: not that what it names exists, but that what exists is named.
//
// Section 5 enumerates the tree, and an enumeration is a promise that it is
// complete. A package added without a line there is invisible to whoever reads
// the layout to find their way around, and that is exactly the reader the
// section is for.
func TestCLAUDEmdNamesEveryPackageUnderInternal(t *testing.T) {
	root := ".."
	doc := rules(t, root)

	for name := range childDirs(t, filepath.Join(root, "internal")) {
		// The segment has to end where the name ends, so that internal/api is
		// not found inside internal/application.
		named := regexp.MustCompile("internal/" + regexp.QuoteMeta(name) + "[/`, )]").MatchString(doc)
		if !named {
			t.Errorf("internal/%s is a top-level package and the layout in CLAUDE.md "+
				"does not name it", name)
		}
	}
}

// TestCLAUDEmdNamesOnlyTasksThatExist checks the commands the document tells
// somebody to run.
//
// This is the claim most likely to rot without anybody noticing, because a
// renamed target fails only for whoever types the old name - and they will
// reasonably assume they mistyped it rather than that the document is wrong.
func TestCLAUDEmdNamesOnlyTasksThatExist(t *testing.T) {
	root := ".."
	doc := rules(t, root)
	taskfile := read(t, filepath.Join(root, "Taskfile.yml"))

	targets := map[string]bool{}
	for _, m := range taskTarget.FindAllStringSubmatch(taskfile, -1) {
		targets[m[1]] = true
	}

	if len(targets) < 5 {
		t.Fatalf("only %d task targets were found in Taskfile.yml; the extraction "+
			"is reading the wrong shape", len(targets))
	}

	seen := map[string]bool{}

	for _, line := range strings.Split(doc, "\n") {
		for _, m := range namedTask.FindAllStringSubmatch(line, -1) {
			name := m[1]
			if seen[name] {
				continue
			}

			seen[name] = true

			if !targets[name] {
				t.Errorf("CLAUDE.md or doc/audit-method.md tells somebody to run `task %s` and Taskfile.yml "+
					"has no such target", name)
			}
		}
	}

	if len(seen) < 5 {
		t.Fatalf("only %d task names were found in CLAUDE.md; the extraction has "+
			"stopped matching the document", len(seen))
	}
}

// TestTheLedgerNamesOnlyFilesThatAreThere checks the files the logic-read
// ledger in doc/audit-ledger.md is about.
//
// A row's first column is where every walk over the ledger starts: CLAUDE.md
// asks what has landed since the row's commit with git log over the path the
// row names, and git answers a path it does not know with nothing - which is
// what it answers for a file nothing has changed. So a file renamed, or named
// from anywhere but the repository's root, drops out of the walk without a
// word. The rows named their files from the layer down until 2026-10-09, and
// for installer.go that empty answer stood where three commits had landed since
// its last read. Every path a row names is a file from the root, then, and a
// neighbour it names by its bare name - parse.go beside logsink.go - is beside it.
func TestTheLedgerNamesOnlyFilesThatAreThere(t *testing.T) {
	root := ".."
	ledger := read(t, filepath.Join(root, "doc", "audit-ledger.md"))

	rows := 0

	for _, line := range strings.Split(ledger, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}

		rows++

		first, _, _ := strings.Cut(strings.TrimPrefix(line, "|"), "|")
		dir := ""

		for i, m := range backticked.FindAllStringSubmatch(first, -1) {
			path := filepath.Join(root, filepath.FromSlash(m[1]))
			where := "from its root"

			if i > 0 && !strings.Contains(m[1], "/") {
				path = filepath.Join(dir, m[1])
				where = "beside the row's first file"
			}

			if i == 0 {
				dir = filepath.Dir(path)
			}

			if _, err := os.Stat(path); err != nil {
				t.Errorf("the ledger has a row for %s, and the tree has no such file %s", m[1], where)
			}
		}
	}

	if rows < 5 {
		t.Fatalf("only %d rows were found in the ledger; the extraction has stopped matching it", rows)
	}
}

// standing is the sentence that opens the ledger's account of where it stands.
var standing = regexp.MustCompile(`\*\*Where it stands\.\*\* \*\*(\d+) of (\d+)\*\*`)

// readsAtTheBar is how a ledger row ends: how many of the two consecutive
// empty reads the bar asks for the file has.
var readsAtTheBar = regexp.MustCompile(`([0-2]) of 2 \|$`)

// TestTheLedgerCountsTheRowsItSaysStandAtTheBar holds the sentence that opens
// "Where it stands" to the rows below it.
//
// Condition 1 of the target state in doc/audit-method.md is arithmetic over the
// rows - each ends with how many of its two empty reads it has - while the
// sentence reporting that arithmetic is written by hand. The two parted for two
// months: the row for cmd/main.go went on ending "0 of 2" after the finding of
// 2026-10-04 that reset it, through the reads that brought it back to the bar
// and every paragraph since that said all ten stood there. Whoever counts the
// rows finds nine, and either reads main twice more for nothing or stops
// believing the paragraph, which is the one sentence an audit starts from.
func TestTheLedgerCountsTheRowsItSaysStandAtTheBar(t *testing.T) {
	ledger := read(t, filepath.Join("..", "doc", "audit-ledger.md"))

	claim := standing.FindStringSubmatch(ledger)
	if claim == nil {
		t.Fatal("the ledger has no sentence opening with where it stands; the extraction has stopped matching it")
	}

	rows, atTheBar := 0, 0

	var short []string

	for _, line := range strings.Split(ledger, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}

		rows++

		file := backticked.FindStringSubmatch(line)[1]

		reads := readsAtTheBar.FindStringSubmatch(strings.TrimRight(line, " \r"))
		if reads == nil {
			t.Errorf("the ledger's row for %s does not end with how many of its two empty reads it has", file)

			continue
		}

		if reads[1] == "2" {
			atTheBar++
		} else {
			short = append(short, file+" ("+reads[1]+" of 2)")
		}
	}

	if claim[1] != strconv.Itoa(atTheBar) || claim[2] != strconv.Itoa(rows) {
		t.Errorf("the ledger says %s of %s rows stand at the bar, and its rows say %d of %d - short of it: %s",
			claim[1], claim[2], atTheBar, rows, strings.Join(short, ", "))
	}
}

// namedPaths returns every repository file CLAUDE.md names, in document order.
//
// tops is the set of top-level directories, and it is what separates this
// repository's own paths from the many that share their spelling: the standard
// library's path/filepath and net/http, a module path, a URL. Without it the
// case reports the standard library as missing from the tree.
func namedPaths(doc string, tops map[string]bool) []string {
	var out []string

	seen := map[string]bool{}

	for _, m := range backtickedPerLine(doc) {
		token := m
		if seen[token] || strings.ContainsAny(token, "<> ") || !strings.Contains(token, "/") {
			continue
		}

		// The document cites its exceptions as `file.go:N`, so the line number
		// comes off before the suffix decides anything. Without this the citations
		// - the sharpest claims in the file - are the ones this reads past.
		if colon := strings.LastIndex(token, ":"); colon > 0 {
			if _, err := strconv.Atoi(token[colon+1:]); err == nil {
				token = token[:colon]
			}
		}

		if seen[token] || !tops[strings.SplitN(token, "/", 2)[0]] || !looksLikeFile(token) {
			continue
		}

		seen[token] = true

		out = append(out, token)
	}

	return out
}

// shortenedPaths returns the file paths CLAUDE.md names that do not start at
// one of the tree's own top-level directories: those it names from somewhere
// below the root, as `sqldb/purge.go` or `rest/csrf.go`, and those whose first
// directory is gone.
//
// namedPaths cannot see either kind, because it recognises this repository's
// paths by their first directory. So renaming a directory took every sentence
// naming a file in it out of the check, and the check stayed green - found by
// renaming docs/ to doc/ while the document still named docs/audit-ledger.md.
// What is not a path here is what namedPaths' first directory kept out: an
// absolute or home path, a URL, a glob.
func shortenedPaths(doc string, tops map[string]bool) []string {
	var out []string

	seen := map[string]bool{}

	for _, token := range backtickedPerLine(doc) {
		if strings.ContainsAny(token, "<> *?~") || !strings.Contains(token, "/") || strings.HasPrefix(token, "/") {
			continue
		}

		if colon := strings.LastIndex(token, ":"); colon > 0 {
			if _, err := strconv.Atoi(token[colon+1:]); err == nil {
				token = token[:colon]
			}
		}

		if seen[token] || strings.Contains(token, ":") || tops[strings.SplitN(token, "/", 2)[0]] || !looksLikeFile(token) {
			continue
		}

		seen[token] = true

		out = append(out, token)
	}

	return out
}

// treeFiles returns every file under root as a slash path from root, leaving
// out the directories that hold nothing the document could mean: git's own,
// and those a build or a test run leaves behind.
func treeFiles(t *testing.T, root string) []string {
	t.Helper()

	var out []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			switch d.Name() {
			case ".git", ".tmp", ".gotmp", "bin":
				return filepath.SkipDir
			}

			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		out = append(out, filepath.ToSlash(rel))

		return nil
	})
	if err != nil {
		t.Fatalf("walk the tree: %v", err)
	}

	return out
}

// backtickedPerLine returns the contents of every `...` span, matched one line
// at a time.
//
// Per line rather than over the whole document, and that is not tidiness. The
// file contains fenced code blocks, so its backticks do not pair up when read
// straight through: everything after the first fence is matched against the
// wrong partner, and the extraction quietly returns half of what is there. Read
// whole, this found 6 of the document's 13 paths and reported nothing wrong,
// which is the shape of failure that makes a document check worse than none.
// Nothing here spans a line break, so the line is the right unit.
func backtickedPerLine(doc string) []string {
	var out []string

	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			continue
		}

		for _, m := range backticked.FindAllStringSubmatch(line, -1) {
			out = append(out, m[1])
		}
	}

	return out
}

// looksLikeFile reports whether a backticked token names a file rather than a
// directory.
func looksLikeFile(token string) bool {
	if token == "" || strings.HasSuffix(token, "/") {
		return false
	}

	for _, suffix := range fileSuffix {
		if strings.HasSuffix(token, suffix) {
			return true
		}
	}

	return false
}

// childDirs returns the names of the directories directly under path.
func childDirs(t *testing.T, path string) map[string]bool {
	t.Helper()

	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatalf("cannot read %s: %v", path, err)
	}

	out := map[string]bool{}

	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			out[entry.Name()] = true
		}
	}

	return out
}
