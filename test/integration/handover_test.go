//go:build integration

package integration

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// There is one wait for the handover, and only one.
//
// The installer serves on the same port the application will, mounts its page at
// "/" and therefore answers every path - so deciding "has the application taken
// over yet" is a question with a wrong answer readily available, and every case
// that gets it wrong fails somewhere else entirely, seconds later, on a port that
// has closed in between.
//
// Two cases asked it. One asked through the shared wait and one had its own
// copy, and when the shared one was corrected the copy was left behind - so the
// fix held for one case and the other went on failing, in CI, on a different job,
// as "GET /: EOF". One bug in two places, half-fixed, is worse than either half:
// it reads as a flake that was already dealt with.
//
// The wait is the harness's now, AwaitTheApplication, because the browser suite
// installs the demo for the README's pictures and asks the same question.
// So the question has one implementation, and this is what keeps it that way.
func TestOnlyTheSharedWaitAsksWhetherTheApplicationHasTakenOver(t *testing.T) {
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	files := token.NewFileSet()

	var elsewhere []string

	for _, name := range sources {
		// Not itself: this file names the thing it is looking for.
		if name == "handover_test.go" {
			continue
		}

		file, parseErr := parser.ParseFile(files, name, nil, 0)
		if parseErr != nil {
			t.Fatalf("reading %s: %v", name, parseErr)
		}

		// A loop whose body asks the branding route is a poll, whatever it
		// calls to ask: read from the code rather than by the name of a helper,
		// which is what the first copy was written without. A route named in
		// what a loop ranges over is a list of routes, not a question repeated.
		ast.Inspect(file, func(node ast.Node) bool {
			var body *ast.BlockStmt

			switch loop := node.(type) {
			case *ast.ForStmt:
				body = loop.Body
			case *ast.RangeStmt:
				body = loop.Body
			default:
				return true
			}

			ast.Inspect(body, func(inner ast.Node) bool {
				if text, ok := inner.(*ast.BasicLit); ok && text.Kind == token.STRING &&
					strings.Contains(text.Value, "/api/v1/branding") {
					elsewhere = append(elsewhere, files.Position(text.Pos()).String())
				}

				return true
			})

			return false
		})
	}

	for _, at := range elsewhere {
		t.Errorf("%s polls the application awake outside the harness's AwaitTheApplication. That is the question "+
			"the installer can answer wrongly - its page is served for every path - "+
			"so a second copy of the test for it is a second chance to accept the "+
			"installer and hand back a port that is about to close. Call the shared "+
			"wait", at)
	}
}
