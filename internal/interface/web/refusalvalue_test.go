package web_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// A value a refusal carries is written the way the rest of the screen writes it.
//
// fillIn writes a number the way the tables do, and every string as it arrives.
// A day arrived in the order the wire uses and a state as the word it is stored
// under, so a German refusal said "am 2026-10-04" beside a form showing
// 04.10.2026, and "ist completed" beside a badge saying "abgeschlossen".
// REFUSAL_VALUES in app.js names, by code and position, which values are which;
// this reads every WithCode call the server makes, and fails on one sending a day
// or a state that the table does not name, and on a row nothing sends any more.
//
// The kinds are recognised by how they are written, which is what the scans
// that found them saw: a day is a value formatted with time.DateOnly, a state is
// a field called State or Status, or a model.State constant, and the name of a
// state, a priority, a ticket type or a role is the Name of a variable the
// services call state, priority, kind or role - each ships under an identifier
// the screen translates, so "pending-auto-close" stood in a German refusal
// beside a badge saying something else. The name of a field a form asks for is
// a variable the services call field, because it travels as the name the wire
// gives it: a refused macro step said "stateId" about a box labelled Status. An
// attribute of an asset is the path the check of it calls path, by its keys. A
// value spelled any other way is not seen, and that is the limit of what this
// can promise - TestTheRefusalScanRecognisesADayAndAState holds the recognising
// itself.
func TestARefusalWritesItsValuesTheWayTheScreenDoes(t *testing.T) {
	sent := refusalValueKinds(t)

	// The one refusal not made through WithCode: rest builds "not found" from
	// what was looked for, and its first value is the server's word for the kind
	// of record - "timesheet mit der Kennung 42 wurde nicht gefunden" on a German
	// screen until it went through entityName.
	if names := notFoundEntities(t); len(names) > 0 {
		sent["notFound#0"] = "entityName"

		dict := dictionaries(t)["de"]

		for _, name := range names {
			if _, found := dict["entity."+name]; !found {
				t.Errorf("the server can answer that a %s is not there, and the German "+
					"dictionary has no entity.%s to name it by", name, name)
			}
		}
	}

	if len(sent) == 0 {
		t.Fatal("found no refusal that sends a day, a state or the kind of record it " +
			"looked for; this case is reading nothing")
	}

	block := regexp.MustCompile(`(?s)const REFUSAL_VALUES = \{(.*?)\n\};`).
		FindStringSubmatch(pageScript(t))
	if block == nil {
		t.Fatal("app.js no longer declares REFUSAL_VALUES")
	}

	named := map[string]string{}

	for _, row := range regexp.MustCompile(`(\w+):\s*\{([^}]*)\}`).FindAllStringSubmatch(block[1], -1) {
		for _, entry := range regexp.MustCompile(`(\d+):\s*(\w+)`).FindAllStringSubmatch(row[2], -1) {
			named[row[1]+"#"+entry[1]] = entry[2]
		}
	}

	for at, writer := range sent {
		if named[at] != writer {
			t.Errorf("the server sends a value at %s that the screen writes with %s, and "+
				"REFUSAL_VALUES has %q there - the reader is shown it as it travels",
				at, writer, named[at])
		}
	}

	for at, writer := range named {
		if _, still := sent[at]; !still {
			t.Errorf("REFUSAL_VALUES writes %s with %s, and no refusal sends a day or a "+
				"status there any more", at, writer)
		}
	}

	// And every place a refusal's values go into a sentence asks the table. There
	// are two - a notice, and a row of an import preview - and they carry the same
	// refusals: a day over its ceiling is refused the same way one entry at a time
	// or eighty at once.
	js := pageScript(t)

	for _, direct := range regexp.MustCompile(`fillIn\([^;]*?\.(?:values|problemValues)\)`).
		FindAllString(js, -1) {
		if !strings.Contains(direct, "refusalValues(") {
			t.Errorf("a refusal's values go into its sentence past REFUSAL_VALUES: %s", direct)
		}
	}
}

// refusalValueKinds reads every WithCode call under internal/ and answers, for
// each value the screen writes in words of its own, which function in app.js
// writes it: "code#position" -> "fmtDate", "statusName" and so on.
//
// The same files serverErrorCodes reads, for the same reasons: not the tests,
// not apperror's own example, not the installer, which has a page of its own.
func refusalValueKinds(t *testing.T) map[string]string {
	t.Helper()

	kinds := map[string]string{}

	eachRefusal(t, func(code string, call *ast.CallExpr) {
		for i, value := range call.Args[1:] {
			if writer := writtenWith(value); writer != "" {
				kinds[code+"#"+strconv.Itoa(i)] = writer
			}
		}
	})

	return kinds
}

// eachRefusal visits every WithCode call under internal/ that sends values, with
// the code it names.
func eachRefusal(t *testing.T, visit func(code string, call *ast.CallExpr)) {
	t.Helper()

	root := filepath.Join("..", "..", "..", "internal")
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			strings.HasSuffix(path, filepath.Join("apperror", "apperror.go")) ||
			strings.Contains(path, filepath.Join("interface", "installer")) {
			return nil
		}

		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}

		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}

			if method, ok := call.Fun.(*ast.SelectorExpr); !ok || method.Sel.Name != "WithCode" {
				return true
			}

			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}

			if code, err := strconv.Unquote(literal.Value); err == nil {
				visit(code, call)
			}

			return true
		})

		return nil
	})
	if err != nil {
		t.Fatalf("reading the server's refusals: %v", err)
	}
}

// An English refusal names a value the way the screen does as well. English has
// no dictionary, so its reader is shown the server's own sentence, and the page
// writes each value REFUSAL_VALUES names over the one it was sent - which it finds
// by the quotes around it, because a state called "open" is a word of other
// sentences too. So the server quotes every such name. A day is found without.
func TestTheServerQuotesTheNamesOfARefusal(t *testing.T) {
	read := 0

	eachRefusal(t, func(code string, call *ast.CallExpr) {
		sentence, said := sentenceOf(call)
		if sentence == "" {
			return // put together by a function of its own
		}

		written := howEachIsWritten(sentence, len(said))

		for _, value := range call.Args[1:] {
			writer := writtenWith(value)
			if writer == "" || writer == "fmtDate" {
				continue
			}

			at := slices.IndexFunc(said, func(arg ast.Expr) bool { return types.ExprString(arg) == types.ExprString(value) })
			if at < 0 {
				t.Errorf("%s sends %s and does not say it: %q", code, types.ExprString(value), sentence)

				continue
			}

			read++

			if written[at] != 'q' {
				t.Errorf("%s says %s with %%%c, and the screen looks for it in quotes: %q", code,
					types.ExprString(value), written[at], sentence)
			}
		}
	})

	if read < 15 {
		t.Fatalf("found %d names in the server's refusals; the reading has stopped finding them", read)
	}
}

// sentenceOf is the format a refusal's sentence is written with and what goes into it, or nothing
// where the refusal is not made by apperror right where its code is given.
func sentenceOf(withCode *ast.CallExpr) (sentence string, said []ast.Expr) {
	made, ok := withCode.Fun.(*ast.SelectorExpr).X.(*ast.CallExpr)
	if !ok || len(made.Args) == 0 {
		return "", nil
	}

	if by, ok := made.Fun.(*ast.SelectorExpr); !ok || !strings.HasSuffix(by.Sel.Name, "f") {
		return "", nil
	}

	ast.Inspect(made.Args[0], func(node ast.Node) bool {
		if part, ok := node.(*ast.BasicLit); ok && part.Kind == token.STRING {
			if words, err := strconv.Unquote(part.Value); err == nil {
				sentence += words
			}
		}

		return true
	})

	return sentence, made.Args[1:]
}

// howEachIsWritten is the verb a format writes each of its arguments with, by the argument's place.
func howEachIsWritten(sentence string, arguments int) map[int]rune {
	written := map[int]rune{}
	places := make([]any, arguments)

	for at := range places {
		places[at] = verbOf{at: at, written: written}
	}

	_ = fmt.Sprintf(sentence, places...)

	return written
}

// verbOf stands for an argument of a format and notes the verb it is written with.
type verbOf struct {
	at      int
	written map[int]rune
}

func (v verbOf) Format(_ fmt.State, verb rune) { v.written[v.at] = verb }

// notFoundEntities is every kind of record the server names in a "not found",
// read from its apperror.NotFound calls - and nothing when rest has stopped
// sending the kind as the refusal's first value, which this would then be
// guarding a value that no longer travels.
func notFoundEntities(t *testing.T) []string {
	t.Helper()

	root := filepath.Join("..", "..", "..", "internal")

	errorsGo, err := os.ReadFile(filepath.Join(root, "interface", "api", "v1", "rest", "error.go"))
	if err != nil {
		t.Fatalf("reading rest's errors: %v", err)
	}

	if !strings.Contains(string(errorsGo), "values:  []any{detail.Entity, detail.ID}") {
		return nil
	}

	seen := map[string]bool{}

	// A store answers a missing row through problemReading, which names the kind
	// to apperror.NotFound for it. Read only the direct calls, this was blind to
	// a kind no other code names - the picture, the first such - and called its
	// translation unused.
	call := regexp.MustCompile(`(?:apperror\.NotFound\(|problemReading\([a-zA-Z]+, )"([a-z]+)"`)

	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		for _, m := range call.FindAllSubmatch(source, -1) {
			seen[string(m[1])] = true
		}

		return nil
	})
	if err != nil {
		t.Fatalf("reading the server's not-found refusals: %v", err)
	}

	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// writtenWith is the function in app.js that writes a value of this shape, or
// nothing for a value the screen shows as it arrives.
func writtenWith(value ast.Expr) string {
	switch v := value.(type) {
	case *ast.CallExpr:
		format, ok := v.Fun.(*ast.SelectorExpr)
		if !ok || format.Sel.Name != "Format" || len(v.Args) != 1 {
			return ""
		}

		if layout, ok := v.Args[0].(*ast.SelectorExpr); ok && layout.Sel.Name == "DateOnly" {
			if pkg, ok := layout.X.(*ast.Ident); ok && pkg.Name == "time" {
				return "fmtDate"
			}
		}
	case *ast.Ident:
		if v.Name == "field" {
			return "fieldName"
		}
	case *ast.SelectorExpr:
		if v.Sel.Name == "State" || v.Sel.Name == "Status" {
			return "statusName"
		}

		if path, ok := v.X.(*ast.Ident); ok && path.Name == "path" && v.Sel.Name == "shown" {
			return "attributePath"
		}

		if pkg, ok := v.X.(*ast.Ident); ok && pkg.Name == "model" &&
			strings.HasPrefix(v.Sel.Name, "State") {
			return "statusName"
		}

		if record, ok := v.X.(*ast.Ident); ok && v.Sel.Name == "Name" {
			return map[string]string{
				"state": "statusName", "priority": "priorityName", "kind": "ticketTypeName", "role": "roleTitle",
				"class": "catalogValueTitle", "entry": "catalogValueTitle", "standing": "catalogValueTitle",
			}[record.Name]
		}
	}

	return ""
}

// The scan above is held to the shapes it promises to see, because the tree
// does not always hold one: when no refusal sends a day or a state, every
// refusal it reads comes back empty, which is also what a scan that had stopped
// recognising them would report.
func TestTheRefusalScanRecognisesADayAndAState(t *testing.T) {
	const source = `package p

func f() {
	_ = apperror.WithCode("c", day.Format(time.DateOnly), ticket.State, model.StateOpen, ticket.Title,
		state.Name, priority.Name, kind.Name, role.Name, class.Name, entry.Name, queue.Name, field, name,
		path.shown, path)
}`

	file, err := parser.ParseFile(token.NewFileSet(), "p.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}

	var got []string

	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if method, ok := call.Fun.(*ast.SelectorExpr); ok && method.Sel.Name == "WithCode" {
				for _, value := range call.Args[1:] {
					got = append(got, writtenWith(value))
				}
			}
		}

		return true
	})

	want := []string{"fmtDate", "statusName", "statusName", "", "statusName", "priorityName", "ticketTypeName",
		"roleTitle", "catalogValueTitle", "catalogValueTitle", "", "fieldName", "", "attributePath", ""}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("the values were read as written by %q, want %q", got, want)
	}
}
