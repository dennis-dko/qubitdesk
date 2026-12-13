package test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Every call to Project.VisibleTo outside the rule itself is named here, with
// why it does not go through RequireVisible.
//
// RequireVisible answers a project the viewer may not see as not found, and
// lets a viewer of zero - authentication switched off - see everything. A
// direct VisibleTo does neither on its own, so each one is a place that had to
// decide it wants something else: to filter a list rather than refuse a
// request, or to refuse in a row's own words. The audit method named three such
// places for as long as a fourth had existed, because nothing asked the author
// of the fourth to say why - a count that carried a rule, with nothing watching
// it.
//
// Keyed by the function rather than the line, so the row survives the file
// growing around it; a row whose function no longer calls VisibleTo fails too.
func TestEveryDirectVisibleToCallIsNamed(t *testing.T) {
	named := map[string]string{
		"internal/domain/service/visibility.go:RequireVisible": "the rule itself",

		"internal/application/v1/service/project_application_service.go:ListProjects": "filters a list " +
			"rather than refusing a request, and carries the ViewerID != 0 guard itself",

		"internal/application/v1/service/workbook_application_service.go:findProject": "filters the " +
			"projects a file's name is looked up among to the row's account's own, so a colleague's of the " +
			"same name neither shadows it nor is revealed - a name only somebody else uses is refused as one " +
			"nobody uses",

		"internal/application/v1/service/timesheet_application_service.go:requireUserAndProject": "cannot " +
			"reach the zero case: the account is looked up first, and a booking always belongs to a real one",

		"internal/application/v1/service/statement_application_service.go:Statement": "filters the " +
			"projects of the caller's own entries rather than refusing a request - no project id arrives " +
			"from the caller - and an entry left on somebody else's project is theirs to read, not to charge for",
	}

	found := map[string][]int{}

	for _, root := range []string{"internal", "cmd"} {
		walk(t, filepath.Join("..", root), func(path, body string) {
			shown := filepath.ToSlash(strings.TrimPrefix(filepath.ToSlash(path), "../"))

			for function, lines := range visibleToCallsIn(t, path, body) {
				found[shown+":"+function] = append(found[shown+":"+function], lines...)
			}
		})
	}

	if len(found) == 0 {
		t.Fatal("no call to VisibleTo found at all; this test is reading nothing")
	}

	for _, site := range sortedKeys(found) {
		if _, known := named[site]; !known {
			t.Errorf("%s calls VisibleTo directly at line(s) %v and is not named here. "+
				"Use service.RequireVisible for a project id that arrives from a caller; "+
				"if this has to filter or refuse differently, name it here with why", site, found[site])
		}
	}

	for _, site := range sortedKeys(named) {
		if _, still := found[site]; !still {
			t.Errorf("%s is named here and no longer calls VisibleTo; drop the row, "+
				"or the list stops describing the tree", site)
		}
	}
}

// visibleToCallsIn returns, per enclosing function, the lines where a method
// called VisibleTo is called.
func visibleToCallsIn(t *testing.T, path, body string) map[string][]int {
	t.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, body, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}

	out := map[string][]int{}

	for _, decl := range file.Decls {
		function, ok := decl.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}

		ast.Inspect(function.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "VisibleTo" {
				out[function.Name.Name] = append(out[function.Name.Name], fset.Position(call.Pos()).Line)
			}

			return true
		})
	}

	return out
}
