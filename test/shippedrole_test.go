package test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// TestTheAccessDocumentListsTheRolesThatShip holds the table of roles in
// doc/access.md to the roles an installation is given, and its last column to
// the ones nothing changes. It listed three roles under names none of them
// carried any more after the roles were rebuilt, and said none of the shipped
// ones could be changed, which is true of four.
func TestTheAccessDocumentListsTheRolesThatShip(t *testing.T) {
	document, err := os.ReadFile(filepath.Join("..", "doc", "access.md"))
	if err != nil {
		t.Fatal(err)
	}

	listed := map[string]bool{}
	for _, row := range regexp.MustCompile(`(?m)^\| \*\*([^*]+)\*\* \| [^|]+ \|([^|]*)\|\r?$`).FindAllStringSubmatch(string(document), -1) {
		listed[row[1]] = regexp.MustCompile(`\bfixed\b`).MatchString(row[2])
	}

	shipped := map[string]bool{}
	for _, role := range model.DefaultRoles() {
		shipped[role.Name] = role.IsFixed()
	}

	if !maps.Equal(listed, shipped) {
		t.Errorf("doc/access.md lists the roles %v,\nand an installation is given %v\n(true for a role nothing changes)",
			inOrder(listed), inOrder(shipped))
	}
}

// inOrder is what roles holds as lines in alphabetical order, so that two of
// them can be read beside each other.
func inOrder(roles map[string]bool) []string {
	var lines []string

	for _, name := range slices.Sorted(maps.Keys(roles)) {
		if roles[name] {
			name += " (fixed)"
		}

		lines = append(lines, name)
	}

	return lines
}
