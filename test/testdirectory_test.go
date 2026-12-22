package test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

// A test takes its directory from test/tempdir, never from t.TempDir. Windows
// keeps a file that was just removed for as long as a virus scanner is still
// reading it, and its directory is "not empty" until then - which t.TempDir
// does not try again for, as it does for two other refusals, so it fails a test
// that had passed. It was met one package at a time, the harness, the
// self-update, the updater, the databases and then the backups, each time as a
// red run that said nothing about the change it was run for.
func TestEveryTestTakesItsDirectoryFromTempdir(t *testing.T) {
	helper := filepath.Join("..", "test", "tempdir", "tempdir.go")
	taken := 0

	for _, dir := range []string{"build", "cmd", "deploy", "internal", "test"} {
		for _, path := range goFilesAndTestsUnder(t, filepath.Join("..", dir)) {
			fset := token.NewFileSet()

			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatalf("parsing %s: %v", path, err)
			}

			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || !calls(call, "TempDir") || isPackageCall(call, "os", "TempDir") {
					return true
				}

				if path == helper {
					taken++

					return true
				}

				t.Errorf("%s takes its directory from the testing package; take it from "+
					"tempdir.New, which waits until Windows lets go of what is in it",
					fset.Position(call.Pos()))

				return true
			})
		}
	}

	if taken != 1 {
		t.Errorf("%s asks the testing package for a directory %d times, want 1: "+
			"this check no longer sees what it looks for", helper, taken)
	}
}
