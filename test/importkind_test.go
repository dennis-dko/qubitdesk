package test

import (
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// The kinds of row the check of an import shows are the states the server
// writes a row in, and refused. A kind the server never writes is code nobody
// reaches, and a state it writes that the screen has no kind for is drawn as
// something else. The screen carried two kinds of the time recording's import of
// time entries - recorded already, and repeating an earlier row of the file -
// which no file of accounts or roles is answered with: a repeated row is refused
// here.
func TestTheImportsKindsAreTheStatesTheServerWrites(t *testing.T) {
	service := read(t, filepath.Join("..", "internal", "application", "v1", "service", "sheet_workbook_service.go"))
	script := read(t, filepath.Join("..", "internal", "interface", "web", "asset", "app.js"))

	var written []string

	for _, state := range regexp.MustCompile(`\bRow[A-Z]\w*\s*=\s*"(\w+)"`).FindAllStringSubmatch(service, -1) {
		written = append(written, state[1])
	}

	if len(written) < 3 {
		t.Fatalf("read %d states from the sheet service, so this scan has stopped reading", len(written))
	}

	declared := regexp.MustCompile(`const IMPORT_KINDS = \[([^\]]*)\]`).FindStringSubmatch(script)
	if declared == nil {
		t.Fatal("app.js declares no IMPORT_KINDS, so this scan has stopped reading")
	}

	var shown []string

	for _, kind := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(declared[1], -1) {
		shown = append(shown, kind[1])
	}

	want := append(written, "refused")

	for _, kind := range shown {
		if !slices.Contains(want, kind) {
			t.Errorf("the screen knows an import row of kind %s, which the server never writes", kind)
		}
	}

	for _, kind := range want {
		if !slices.Contains(shown, kind) {
			t.Errorf("the server writes import rows of state %s, which the screen has no kind for", kind)
		}
	}
}
