package mcp

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestTheAPIDocumentListsTheToolsOffered holds the table of tools in doc/api.md
// to the tools offered, in both directions. It is where somebody setting up an
// assistant reads what it will be able to do, and nothing compared the two: a
// tool without a row is one nobody is told of, and a row without a tool promises
// one that is not there.
func TestTheAPIDocumentListsTheToolsOffered(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "doc", "api.md"))
	if err != nil {
		t.Fatalf("reading doc/api.md: %v", err)
	}

	document := string(raw)
	offered := map[string]bool{}

	for _, each := range tools() {
		offered[each.name] = true

		if !strings.Contains(document, "| `"+each.name+"` |") {
			t.Errorf("%s is offered and doc/api.md has no row for it", each.name)
		}
	}

	rows := regexp.MustCompile("(?m)^\\| `([a-z_]+)` \\| [^|]+ \\| `(?:GET|POST|PUT|DELETE) /").
		FindAllStringSubmatch(document, -1)
	if len(rows) == 0 {
		t.Fatal("doc/api.md has no table of tools, so this scan has stopped reading it")
	}

	for _, row := range rows {
		if !offered[row[1]] {
			t.Errorf("doc/api.md has a row for %s, which no tool is", row[1])
		}
	}
}
