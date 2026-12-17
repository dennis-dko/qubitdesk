package test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Every function in production code that points an account at a role holds the
// roles while it does, unless named here with why.
//
// A role is deleted only while nobody holds the roles: DeleteUnassigned counts
// the role's accounts and deletes it in one step that waits for every Hold. A
// function that writes an account's role without holding is the shape that left
// an account pointing at a role that was gone - SQLite and MySQL do not enforce
// the key - and nothing about it looks wrong in the function itself.
//
// An account's role is written by SetRole and by a Save of an account literal;
// a function doing either and calling Hold nowhere is reported.
func TestEveryWriteOfAnAccountsRoleHoldsTheRoles(t *testing.T) {
	notHolding := map[string]string{
		"internal/application/v1/service/auth_application_service.go:EnsureSystemUser": "gives the built-in " +
			"administrator the system role, which DeleteRole refuses before it counts anybody",
		"internal/application/v1/service/customer_portal.go:GivePortalAccess": "gives a contact's account " +
			"the shipped customer role, which DeleteRole refuses as one of the shipped roles before it " +
			"counts anybody",
	}

	writing := map[string]bool{}

	for _, root := range []string{"internal", "cmd"} {
		walk(t, filepath.Join("..", root), func(path, body string) {
			shown := filepath.ToSlash(strings.TrimPrefix(filepath.ToSlash(path), "../"))

			for function, holds := range roleWritesIn(t, path, body) {
				writing[shown+":"+function] = holds
			}
		})
	}

	if len(writing) == 0 {
		t.Fatal("no write of an account's role found at all; this test is reading nothing")
	}

	for _, site := range sortedKeys(writing) {
		_, named := notHolding[site]

		switch {
		case !writing[site] && !named:
			t.Errorf("%s writes an account's role and holds no roles: call Hold on the role repository "+
				"before finding the role and release it after the write, or name it here with why "+
				"the role cannot be deleted in between", site)
		case writing[site] && named:
			t.Errorf("%s is named as not holding the roles and now holds them; drop the row", site)
		}
	}

	for _, site := range sortedKeys(notHolding) {
		if _, still := writing[site]; !still {
			t.Errorf("%s is named here and no longer writes an account's role; drop the row, "+
				"or the list stops describing the tree", site)
		}
	}
}

// roleWritesIn returns, for every function in the file that writes an account's
// role, whether it calls Hold as well.
func roleWritesIn(t *testing.T, path, body string) map[string]bool {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), path, body, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}

	found := map[string]bool{}

	for _, decl := range file.Decls {
		function, ok := decl.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}

		writes, holds := false, false

		ast.Inspect(function.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			switch selector.Sel.Name {
			case "SetRole":
				writes = true
			case "Save":
				writes = writes || (len(call.Args) == 2 && isAccountLiteral(call.Args[1]))
			case "Hold":
				holds = holds || len(call.Args) == 0
			}

			return true
		})

		if writes {
			found[function.Name.Name] = holds
		}
	}

	return found
}

// isAccountLiteral reports whether expr is &model.User{...}.
func isAccountLiteral(expr ast.Expr) bool {
	pointer, ok := expr.(*ast.UnaryExpr)
	if !ok || pointer.Op != token.AND {
		return false
	}

	literal, ok := pointer.X.(*ast.CompositeLit)
	if !ok {
		return false
	}

	name, ok := literal.Type.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	pkg, ok := name.X.(*ast.Ident)

	return ok && pkg.Name == "model" && name.Sel.Name == "User"
}
