package test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// notThreeStates names the answers that say valid for another reason than an
// entry's validity, with the reason.
var notThreeStates = map[string]string{
	"AutomationChoice": "says whether a choice is still offered to a rule, which a withdrawal for a while is not",
}

// Every entry that keeps validity keeps all three states - valid, invalid and
// invalid for a while - and says so wherever it travels: the model beside
// Valid keeps InvalidForNow, every request taking valid embeds ValidityRequest
// and every answer saying it embeds ValidityResponse. An entry added later
// with Valid alone would be one the screen offers a third state for and the
// server forgets.
func TestEveryEntryThatKeepsValidityKeepsAllThreeStates(t *testing.T) {
	structs := func(dir string) map[string]*ast.StructType {
		t.Helper()

		found := map[string]*ast.StructType{}
		fset := token.NewFileSet()

		files, err := filepath.Glob(filepath.Join("..", dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}

		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}

			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}

			ast.Inspect(file, func(node ast.Node) bool {
				if spec, ok := node.(*ast.TypeSpec); ok {
					if body, isStruct := spec.Type.(*ast.StructType); isStruct {
						found[spec.Name.Name] = body
					}
				}

				return true
			})
		}

		if len(found) == 0 {
			t.Fatalf("no structs found in %s; this test is reading nothing", dir)
		}

		return found
	}

	fieldOf := func(body *ast.StructType, name string) (ast.Expr, string, bool) {
		for _, field := range body.Fields.List {
			if len(field.Names) == 0 {
				if ident, ok := field.Type.(*ast.Ident); ok && ident.Name == name {
					return field.Type, "", true
				}

				continue
			}

			for _, declared := range field.Names {
				if declared.Name == name {
					tag := ""
					if field.Tag != nil {
						tag = reflect.StructTag(strings.Trim(field.Tag.Value, "`")).Get("json")
					}

					return field.Type, tag, true
				}
			}
		}

		return nil, "", false
	}

	models := 0

	for name, body := range structs(filepath.Join("internal", "domain", "model")) {
		if typ, _, ok := fieldOf(body, "Valid"); ok && isIdent(typ, "bool") {
			models++

			if typ, _, kept := fieldOf(body, "InvalidForNow"); !kept || !isIdent(typ, "bool") {
				t.Errorf("model.%s keeps Valid without InvalidForNow", name)
			}
		}
	}

	if models < 20 {
		t.Errorf("only %d model types keep validity; this test has stopped finding them", models)
	}

	for name, body := range structs(filepath.Join("internal", "interface", "api", "v1", "rest")) {
		typ, tag, ok := fieldOf(body, "Valid")
		if !ok || tag != "valid" {
			continue
		}

		if _, excused := notThreeStates[name]; excused {
			continue
		}

		embedded := "ValidityResponse"
		if _, pointer := typ.(*ast.StarExpr); pointer {
			embedded = "ValidityRequest"
		}

		if _, _, kept := fieldOf(body, embedded); !kept {
			t.Errorf("rest.%s carries valid without embedding %s", name, embedded)
		}
	}
}

// isIdent reports whether a type is the plain identifier name.
func isIdent(typ ast.Expr, name string) bool {
	ident, ok := typ.(*ast.Ident)

	return ok && ident.Name == name
}
