package test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// Every Must... called inside a function in production code is named here,
// with why nothing a request carries can reach it.
//
// A Must is a panic under another name, so where it sits decides whether it is
// permitted. At package level it runs once, before anything is served, and a
// bad argument fails the first start deterministically - the idiomatic use, and
// not listed. Inside a function it runs whenever the function does, which is a
// panic on whatever that call was handed: permitted only where the argument is
// fixed when the binary is built. CLAUDE.md counted these calls without telling
// the two kinds apart, and the count went stale as package-level patterns were
// added, with nothing watching it - so the kind that carries the rule is held
// here, and the other is left to grow.
//
// Keyed by the function rather than the line, so the row survives the file
// growing around it; a row whose function no longer calls one fails too.
func TestEveryMustInAFunctionBodyIsNamed(t *testing.T) {
	named := map[string]string{
		"internal/interface/api/v1/rest/security.go:loopback": "two netip.MustParsePrefix on " +
			"compile-time literals",

		"internal/interface/api/v1/rest/adminlog.go:loggedRoutes": "regexp.MustCompile over patterns built " +
			"from the administrativeChanges table compiled into the binary, run once when the middleware " +
			"is made at start-up",
	}

	found := map[string][]int{}
	atPackageLevel := 0

	for _, root := range []string{"internal", "cmd"} {
		walk(t, filepath.Join("..", root), func(path, body string) {
			shown := filepath.ToSlash(strings.TrimPrefix(filepath.ToSlash(path), "../"))

			inFunctions, outside := mustCallsIn(t, path, body)
			atPackageLevel += outside

			for function, lines := range inFunctions {
				found[shown+":"+function] = append(found[shown+":"+function], lines...)
			}
		})
	}

	if atPackageLevel == 0 {
		t.Fatal("no Must... at package level found at all; this test is reading nothing")
	}

	for _, site := range sortedKeys(found) {
		if _, known := named[site]; !known {
			t.Errorf("%s calls a Must... inside a function at line(s) %v and is not named here. "+
				"Return the error instead, or move the call to package level; if its argument "+
				"is fixed when the binary is built, name it here with why", site, found[site])
		}
	}

	for _, site := range sortedKeys(named) {
		if _, still := found[site]; !still {
			t.Errorf("%s is named here and no longer calls a Must...; drop the row, "+
				"or the list stops describing the tree", site)
		}
	}
}

// mustCallsIn returns, per enclosing function, the lines where a Must... is
// called inside a function, and how many are called outside one. A function
// literal in a package-level initializer runs when it is called, so it counts
// as a function, under the name of the variable it initializes.
func mustCallsIn(t *testing.T, path, body string) (map[string][]int, int) {
	t.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, body, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}

	inFunctions := map[string][]int{}
	outside := 0

	record := func(name string, root ast.Node, rootIsFunction bool) {
		var walkIn func(n ast.Node, inFunction bool)

		walkIn = func(n ast.Node, inFunction bool) {
			ast.Inspect(n, func(child ast.Node) bool {
				if literal, ok := child.(*ast.FuncLit); ok && !inFunction {
					walkIn(literal.Body, true)

					return false
				}

				call, ok := child.(*ast.CallExpr)
				if !ok || !isMust(call) {
					return true
				}

				if inFunction {
					inFunctions[name] = append(inFunctions[name], fset.Position(call.Pos()).Line)
				} else {
					outside++
				}

				return true
			})
		}

		walkIn(root, rootIsFunction)
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Body != nil {
				record(d.Name.Name, d.Body, true)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) == 0 {
					continue
				}

				for _, expr := range value.Values {
					record(value.Names[0].Name, expr, false)
				}
			}
		}
	}

	return inFunctions, outside
}

// isMust reports whether a call is to a function named Must, or Must followed
// by a capital: template.Must, regexp.MustCompile, netip.MustParsePrefix.
func isMust(call *ast.CallExpr) bool {
	fun := call.Fun
	if index, ok := fun.(*ast.IndexExpr); ok {
		fun = index.X
	}

	var name string

	switch f := fun.(type) {
	case *ast.SelectorExpr:
		name = f.Sel.Name
	case *ast.Ident:
		name = f.Name
	default:
		return false
	}

	rest, ok := strings.CutPrefix(name, "Must")

	return ok && (rest == "" || unicode.IsUpper([]rune(rest)[0]))
}
