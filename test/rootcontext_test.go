package test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Every context.Background and context.TODO in production code is named here,
// by the function it is made in, with how many and why nothing is waiting on
// it.
//
// CLAUDE.md permits a context made from nothing in start-up wiring and in
// shutdown timeouts only: anywhere a request is waiting, one would carry on
// after the caller has gone. The audit's context sweep counted them by hand and
// wrote the count down, and the count went stale the day the start learnt to
// ask where an installation was left, with nothing watching it - so the count
// is held here, per function, and a new one has to say why it is not on a
// request path before it is accepted.
//
// Keyed by the function rather than the line, so the row survives the file
// growing around it; a row whose function no longer makes as many fails too.
func TestEveryContextMadeFromNothingIsNamed(t *testing.T) {
	named := map[string]struct {
		count int
		why   string
	}{
		"cmd/main.go:main": {5, "start-up before GoFr exists - the connection probe, the database " +
			"left behind, the stored telemetry and the stored directory settings - and the HTTPS " +
			"front end's shutdown timeout, after the requests have gone"},
		"cmd/main.go:refuseAPortInUse": {1, "the port pre-flight, asked twice while the application " +
			"starts and before it serves anything"},
		"cmd/main.go:runInstaller": {1, "the root of the installer's process, cancelled by a " +
			"signal; there is no application yet to take a context from"},
		"cmd/main.go:makeSQLiteWait": {1, "the SQLite connection hook, whose signature carries no " +
			"context; its one statement sets a pragma, which does not wait"},
		"cmd/recover.go:recoverSystemUser": {1, "the root of the recover command, a process that " +
			"starts no application and is start-up from end to end"},
		"internal/interface/installer/installer.go:Serve": {1, "the installer's shutdown timeout, " +
			"once the answer it was serving for has arrived"},
	}

	found := map[string]int{}

	for _, root := range []string{"internal", "cmd"} {
		walk(t, filepath.Join("..", root), func(path, body string) {
			shown := filepath.ToSlash(strings.TrimPrefix(filepath.ToSlash(path), "../"))

			for function, count := range contextsFromNothingIn(t, path, body) {
				found[shown+":"+function] += count
			}
		})
	}

	for _, site := range sortedKeys(found) {
		row, known := named[site]
		if !known {
			t.Errorf("%s makes %d context(s) from nothing and is not named here. Take the "+
				"caller's context instead; if nothing is waiting on this one - start-up wiring "+
				"or a shutdown timeout - name it here with why", site, found[site])

			continue
		}

		if found[site] != row.count {
			t.Errorf("%s makes %d context(s) from nothing, and this list says %d. Name the "+
				"change here with why, or take the caller's context", site, found[site], row.count)
		}
	}

	for _, site := range sortedKeys(named) {
		if _, still := found[site]; !still {
			t.Errorf("%s is named here and makes no context from nothing any more; drop the "+
				"row, or the list stops describing the tree", site)
		}
	}
}

// contextsFromNothingIn counts the calls to context.Background and context.TODO
// in a file, per enclosing top-level function - a function literal counts for
// the function it is written in - and per variable for one made at package level.
func contextsFromNothingIn(t *testing.T, path, body string) map[string]int {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), path, body, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}

	counts := map[string]int{}

	count := func(name string, root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == "context" &&
				(selector.Sel.Name == "Background" || selector.Sel.Name == "TODO") {
				counts[name]++
			}

			return true
		})
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Body != nil {
				count(d.Name.Name, d.Body)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if value, ok := spec.(*ast.ValueSpec); ok && len(value.Names) > 0 {
					for _, expr := range value.Values {
						count("var "+value.Names[0].Name, expr)
					}
				}
			}
		}
	}

	return counts
}
