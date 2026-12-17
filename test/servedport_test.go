package test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// HTTP_PORT has one reader, config.ServedPort, which reads it the way GoFr does.
// A reading of its own is a second rule, and it disagrees with GoFr on exactly
// the values GoFr discards: HTTP_PORT=0 put the installer on a random port and
// pointed the HTTPS front end at port 0, while GoFr served 8000.
func TestTheServedPortHasOneReader(t *testing.T) {
	const reader = "internal/infrastructure/config/port.go"

	var readers []string

	for _, root := range []string{"internal", "cmd"} {
		walk(t, filepath.Join("..", root), func(path, body string) {
			files := token.NewFileSet()

			file, err := parser.ParseFile(files, path, body, parser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("parsing %s: %v", path, err)
			}

			ast.Inspect(file, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && lit.Value == `"HTTP_PORT"` {
					shown := strings.TrimPrefix(filepath.ToSlash(path), "../")
					readers = append(readers, shown+":"+strconv.Itoa(files.Position(lit.Pos()).Line))
				}

				return true
			})
		})
	}

	if len(readers) == 0 {
		t.Fatal("HTTP_PORT is read nowhere; this test is reading nothing")
	}

	for _, at := range readers {
		if !strings.HasPrefix(at, reader+":") {
			t.Errorf("%s reads HTTP_PORT itself; ask config.ServedPort, which reads it the way GoFr does", at)
		}
	}
}
