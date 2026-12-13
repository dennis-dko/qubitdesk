package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const before = `package announce

import "sync"

// Hub holds the open streams.
type Hub struct {
	mu          sync.Mutex
	subscribers map[int]chan string
}

// Subscribers is how many connections are open. For tests and for the
// operations log.
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return len(h.subscribers)
}
`

// A comment changed, added between two lines or taken away is nothing the
// compiler reads, and neither is a file laid out again - so none of them is a
// reason to cut a release.
func TestACommentOrTheLayoutAloneShipsNothing(t *testing.T) {
	for name, after := range map[string]string{
		"a doc comment shortened": `package announce

import "sync"

// Hub holds the open streams.
type Hub struct {
	mu          sync.Mutex
	subscribers map[int]chan string
}

// Subscribers is how many connections are open. For tests.
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return len(h.subscribers)
}
`,
		"a comment put between two lines and one at a line's end": `package announce

import "sync"

// Hub holds the open streams.
type Hub struct {
	mu sync.Mutex
	// subscribers is keyed by the stream.
	subscribers map[int]chan string /* never nil */
}

// Subscribers is how many connections are open. For tests and for the
// operations log.
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock() // released on every way out

	return len(h.subscribers)
}
`,
		"the comments gone and the layout changed": `package announce
import "sync"
type Hub struct {
	mu sync.Mutex
	subscribers map[int]chan string
}
func (h *Hub) Subscribers() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.subscribers) }
`,
	} {
		if why := ships(change{path: "internal/infrastructure/announce/announce.go", from: []byte(before), to: []byte(after)}); why != "" {
			t.Errorf("%s: shipped as %q", name, why)
		}
	}
}

// What the compiler reads ships: the code, and the directives that are comments
// only in form, because they decide what is built and what it carries.
func TestCodeAndDirectivesShip(t *testing.T) {
	for name, pair := range map[string][2]string{
		"a value": {
			"package x\n\nconst limit = 3\n",
			"package x\n\nconst limit = 4\n",
		},
		"a name": {
			"package x\n\nfunc a() {}\n",
			"package x\n\nfunc b() {}\n",
		},
		"a string's words": {
			"package x\n\nconst word = \"Stunden\"\n",
			"package x\n\nconst word = \"Std.\"\n",
		},
		"what is embedded": {
			"package x\n\nimport \"embed\"\n\n//go:embed asset\nvar assets embed.FS\n",
			"package x\n\nimport \"embed\"\n\n//go:embed asset/*.js\nvar assets embed.FS\n",
		},
		"where it is built": {
			"//go:build unix\n\npackage x\n",
			"//go:build !unix\n\npackage x\n",
		},
		"a cgo preamble": {
			"package x\n\n// int one() { return 1; }\nimport \"C\"\n",
			"package x\n\n// int one() { return 2; }\nimport \"C\"\n",
		},
	} {
		if why := ships(change{path: "internal/x/x.go", from: []byte(pair[0]), to: []byte(pair[1])}); why == "" {
			t.Errorf("%s: changed and shipped nothing", name)
		}
	}
}

// A Go file added or removed ships, even one holding only a comment: the rule
// stays one nobody has to argue about.
func TestAGoFileAddedOrRemovedShips(t *testing.T) {
	added := change{path: "internal/x/doc.go", to: []byte("// Package x is new.\npackage x\n")}
	removed := change{path: "internal/x/old.go", from: []byte("package x\n\nfunc old() {}\n")}

	for _, c := range []change{added, removed} {
		if ships(c) == "" {
			t.Errorf("%s added or removed and shipped nothing", c.path)
		}
	}
}

// A Go file that does not scan ships, because nothing about it can be trusted
// to be a comment.
func TestAGoFileThatDoesNotScanShips(t *testing.T) {
	c := change{path: "internal/x/x.go", from: []byte("package x\n"), to: []byte("package x\n\nconst s = \"open\n")}

	if ships(c) == "" {
		t.Error("a file with an unterminated string shipped nothing")
	}
}

// Where no release is built from is named, and everything not named ships.
func TestWhatNoReleaseIsBuiltFrom(t *testing.T) {
	for p, unbuilt := range map[string]bool{
		"doc/audit-open.md":                            true,
		"doc/image/app-scan.png":                       true,
		"test/integration/idle_test.go":                true,
		"test/harness/harness.go":                      true,
		"internal/application/v1/service/x_test.go":    true,
		"internal/support/spreadsheet/testdata/a.xlsx": true,
		"README.md":                     true,
		"CLAUDE.md":                     true,
		"deploy/OPERATION.md":           true,
		".github/workflows/release.yml": true,
		".vscode/settings.json":         true,
		"Taskfile.yml":                  true,
		".golangci.yml":                 true,
		"build/nextversion/main.go":     true,
		"build/shipped/main.go":         true,
		"internal/interface/mobile/src/test/kotlin/LanguageTest.kt": true,

		"internal/interface/web/asset/app.js":              false,
		"internal/interface/web/asset/notes.md":            false,
		"internal/interface/installer/asset/install.html":  false,
		"internal/support/i18n/locale/de.json":             false,
		"internal/interface/mobile/src/main/kotlin/Web.kt": false,
		"cmd/configs/.env":                                 false,
		"deploy/compose.yaml":                              false,
		"build/windows-resource.sh":                        false,
		"build/icon.ico":                                   false,
		"go.mod":                                           false,
		"go.sum":                                           false,
		"Dockerfile":                                       false,
		".dockerignore":                                    false,
		".gitattributes":                                   false,
	} {
		if got := carriedByNoRelease(p); got != unbuilt {
			t.Errorf("carriedByNoRelease(%q) = %v, want %v", p, got, unbuilt)
		}
	}
}

// Every file the binary takes in with //go:embed lies under an entry of
// embedded, and every entry holds one: the list is held to the directives
// rather than remembered, so a new one cannot take in a Markdown file, or one
// under doc/, that a change would then reach without a release.
func TestEmbeddedIsWhatTheBinaryEmbeds(t *testing.T) {
	files, err := embeddedFiles(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	// Asked of files known to be embedded, so that a walk finding no directive
	// at all cannot pass for one finding nothing wrong.
	for _, known := range []string{
		"internal/interface/web/asset/app.js",
		"internal/interface/installer/asset/install.html",
		"internal/support/i18n/locale/de.json",
	} {
		if !slices.Contains(files, known) {
			t.Errorf("%s was not found among the embedded files", known)
		}
	}

	held := map[string]bool{}

	for _, f := range files {
		i := slices.IndexFunc(embedded, func(dir string) bool { return strings.HasPrefix(f, dir) })
		if i < 0 {
			t.Errorf("%s is embedded and lies under no entry of embedded", f)

			continue
		}

		held[embedded[i]] = true

		if carriedByNoRelease(f) {
			t.Errorf("%s is embedded and counts as carried by no release", f)
		}
	}

	for _, dir := range embedded {
		if !held[dir] {
			t.Errorf("embedded names %s, which holds nothing the binary embeds", dir)
		}
	}
}

// embeddedFiles lists, as slash paths from root, every file a //go:embed
// directive takes in, in every package a release is built from.
func embeddedFiles(root string) ([]string, error) {
	var files []string

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}

		rel = filepath.ToSlash(rel)

		if d.IsDir() {
			if p != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || carriedByNoRelease(rel+"/")) {
				return filepath.SkipDir
			}

			return nil
		}

		if !strings.HasSuffix(rel, ".go") || carriedByNoRelease(rel) {
			return nil
		}

		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}

		for line := range strings.Lines(string(src)) {
			patterns, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "//go:embed ")
			if !ok {
				continue
			}

			for _, pattern := range strings.Fields(patterns) {
				taken, err := embeddedBy(filepath.Dir(p), pattern)
				if err != nil {
					return fmt.Errorf("%s: %w", rel, err)
				}

				for _, f := range taken {
					from, err := filepath.Rel(root, f)
					if err != nil {
						return err
					}

					files = append(files, filepath.ToSlash(from))
				}
			}
		}

		return nil
	})

	return files, err
}

// embeddedBy lists the files one pattern of a //go:embed directive takes in, a
// directory with everything under it.
func embeddedBy(dir, pattern string) ([]string, error) {
	if unquoted, err := strconv.Unquote(pattern); err == nil {
		pattern = unquoted
	}

	matches, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(pattern, "all:"))))
	if err != nil {
		return nil, err
	}

	// The compiler refuses a pattern that matches nothing, so here it means
	// the pattern was read wrongly.
	if len(matches) == 0 {
		return nil, fmt.Errorf("the pattern %s matches nothing", pattern)
	}

	var files []string

	for _, m := range matches {
		err := filepath.WalkDir(m, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				files = append(files, p)
			}

			return err
		})
		if err != nil {
			return nil, err
		}
	}

	return files, nil
}

// git's -z answer is read as status and path pairs, a path with a space in it
// included, and an empty answer is no change at all.
func TestGitsAnswerIsReadAsPairs(t *testing.T) {
	got, err := nameStatus([]byte("M\x00doc/audit-open.md\x00A\x00build/shipped/main.go\x00D\x00doc/a b.md\x00"))
	if err != nil {
		t.Fatal(err)
	}

	want := []entry{
		{"M", "doc/audit-open.md"},
		{"A", "build/shipped/main.go"},
		{"D", "doc/a b.md"},
	}

	if !slices.Equal(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}

	if none, err := nameStatus(nil); err != nil || none != nil {
		t.Errorf("an empty answer read as %v, %v", none, err)
	}

	if _, err := nameStatus([]byte("M\x00")); err == nil {
		t.Error("a status without its path was read without complaint")
	}
}
