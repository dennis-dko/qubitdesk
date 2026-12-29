package test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// The number of rows an UPDATE changed is read as whether its row is there
// only where it can say so, and each of those places is named here.
//
// MySQL counts the rows a statement changed and the other two databases the
// rows it found, so an entry saved as it stood counts as none on MySQL alone -
// and six repositories answered such a save with "not found", although
// base.update was written for it and says so. A case that saves a change passes
// on every database, which is why this reads the statements: a count is kept of
// a DELETE, which removes what it finds, and for an UPDATE the row is asked for
// with base.update or base.updateOwned.
//
// Keyed by the function rather than the line, so the row survives the file
// growing around it; a row whose function no longer keeps such a count fails.
func TestTheCountOfAnUpdateIsNotReadAsWhetherItsRowIsThere(t *testing.T) {
	const repositories = "internal/infrastructure/persistence/sqldb/"

	named := map[string]string{
		repositories + "sqldb.go:update":      "asks whether the row is there once nothing changed",
		repositories + "sqldb.go:updateOwned": "asks whether the row is there once nothing changed",

		// The condition of each of these holds only for a row the statement
		// then changes, so what MySQL changed is what it found.
		repositories + "configitem_repository.go:addConfigItemVersion": "moves an item on to a version " +
			"written a statement before",
		repositories + "contact_repository.go:LinkAccount": "links a contact no account is linked to",
		repositories + "ticket_repository.go:AddFollowUp": "moves a ticket out of the state it stands in, " +
			"and turns a lock around",
		repositories + "ticket_housekeeping.go:guarded": "ends a wait, a lock or what was said about " +
			"either, and asks for it as it stood",
		repositories + "mail_outbox_repository.go:record":       "every attempt raises the count of attempts",
		repositories + "notification_mail_repository.go:record": "every attempt raises the count of attempts",
	}

	found := map[string][]int{}
	ofDeletes := 0

	walk(t, filepath.Join("..", filepath.FromSlash(repositories)), func(path, body string) {
		shown := strings.TrimPrefix(filepath.ToSlash(path), "../")

		updates, deletes := countsKeptIn(t, path, body)
		ofDeletes += deletes

		for function, lines := range updates {
			found[shown+":"+function] = append(found[shown+":"+function], lines...)
		}
	})

	if ofDeletes == 0 {
		t.Fatal("no count of a DELETE found at all; this test is reading nothing")
	}

	for _, site := range sortedKeys(found) {
		if _, known := named[site]; !known {
			t.Errorf("%s keeps how many rows a statement changed at line(s) %v, which on MySQL is none for "+
				"an entry saved as it stood. Ask with base.update, or base.updateOwned for a row that is "+
				"somebody's, whether the row is there; if its condition holds only for a row the "+
				"statement then changes, name it here with why", site, found[site])
		}
	}

	for _, site := range sortedKeys(named) {
		if _, still := found[site]; !still {
			t.Errorf("%s is named here and no longer keeps the count of an UPDATE; drop the row, "+
				"or the list stops describing the tree", site)
		}
	}
}

// countsKeptIn returns, per enclosing function, the lines where the number of
// rows exec answers is kept for a statement that is no DELETE - a statement it
// cannot read counts as one - and how many are kept of a DELETE.
func countsKeptIn(t *testing.T, path, body string) (map[string][]int, int) {
	t.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, body, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}

	kept := map[string][]int{}
	ofDeletes := 0

	for _, decl := range file.Decls {
		function, ok := decl.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}

		dropped := map[ast.Expr]bool{}

		ast.Inspect(function.Body, func(n ast.Node) bool {
			if assigned, ok := n.(*ast.AssignStmt); ok && len(assigned.Rhs) == 1 {
				if first, ok := assigned.Lhs[0].(*ast.Ident); ok && first.Name == "_" {
					dropped[assigned.Rhs[0]] = true
				}
			}

			call, ok := n.(*ast.CallExpr)
			if !ok || !calls(call, "exec") || len(call.Args) < 2 || dropped[call] {
				return true
			}

			if strings.HasPrefix(strings.ToUpper(statementOpens(call.Args[1])), "DELETE") {
				ofDeletes++
			} else {
				kept[function.Name.Name] = append(kept[function.Name.Name], fset.Position(call.Pos()).Line)
			}

			return true
		})
	}

	return kept, ofDeletes
}

// statementOpens is how a statement begins: the first literal of one joined
// with +, or the name it is kept under - as the ticket catalogs keep theirs,
// stmts.delete - and nothing where neither says.
func statementOpens(expr ast.Expr) string {
	for {
		joined, ok := expr.(*ast.BinaryExpr)
		if !ok {
			break
		}

		expr = joined.X
	}

	if named, ok := expr.(*ast.SelectorExpr); ok {
		return named.Sel.Name
	}

	text, _ := literalString(expr)

	return text
}
