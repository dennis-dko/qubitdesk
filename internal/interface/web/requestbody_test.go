package web_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Every operation describes the body its handler reads, field for field, and an
// operation whose handler reads none describes none.
//
// Nineteen of the eighty POST, PUT and PATCH operations described their body
// when this was written. The other sixty-one said nothing, which reads the same
// whether a route takes nothing - a sign-out, a restart - or a whole form, and
// forty-four of them read one: a new account, a correction, the directory's
// settings. Of the nineteen, the plan for backups left out the version its
// handler reads with the rest of the plan.
//
// The handler is the authority, so its source is read rather than a list: the
// route's handler in the router, the struct it hands to bind or bindOptional -
// directly, through a function of its own such as askingWith, or through one it
// calls - and that struct's JSON names. A field added to a request is then held
// to the description without anybody remembering to look.
//
// It compares the top level: the names, and for a JSON body each value's kind.
// What an object inside the body holds is described and not compared here.
func TestEveryOperationDescribesTheBodyItsHandlerReads(t *testing.T) {
	routes := handlerOfEveryRoute(t)
	reader := newBodyReader(t)

	var document struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatalf("the served openapi.json is not valid JSON: %v", err)
	}

	resolve := func(raw json.RawMessage) describedSchema {
		for range 5 {
			var schema describedSchema
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatalf("a schema in openapi.json does not read: %v", err)
			}

			name, isReference := strings.CutPrefix(schema.Ref, "#/components/schemas/")
			if !isReference {
				return schema
			}

			raw = document.Components.Schemas[name]
			if raw == nil {
				t.Fatalf("openapi.json refers to %s, which it does not hold", schema.Ref)
			}
		}

		t.Fatal("openapi.json refers from schema to schema five times over, which is a circle")

		return describedSchema{}
	}

	keys := make([]string, 0, len(routes))
	for route := range routes {
		keys = append(keys, route)
	}

	sort.Strings(keys)

	reading := 0

	for _, route := range keys {
		handler := routes[route]
		method, address, _ := strings.Cut(route, " ")

		raw, described := document.Paths[address][strings.ToLower(method)]
		if !described {
			// TestEveryRouteIsDescribedAndEveryDescriptionIsARoute says so.
			continue
		}

		var operation struct {
			Body *struct {
				Required bool `json:"required"`
				Content  map[string]struct {
					Schema json.RawMessage `json:"schema"`
				} `json:"content"`
			} `json:"requestBody"`
		}

		if err := json.Unmarshal(raw, &operation); err != nil {
			t.Fatalf("%s is not an operation: %v", route, err)
		}

		read := reader.bodiesOf(handler)

		if len(read) > 1 {
			t.Fatalf("%s reads %d bodies, and this guard compares one", handler, len(read))
		}

		switch {
		case len(read) == 0 && operation.Body == nil:
			continue
		case len(read) == 0:
			t.Errorf("%s describes a body, and %s reads none", route, handler)

			continue
		case operation.Body == nil:
			t.Errorf("%s reads a body the description does not mention: %s takes %s",
				route, handler, strings.Join(read[0].names(), ", "))

			continue
		}

		reading++
		body := read[0]

		mediaType := "application/json"
		if body.upload {
			mediaType = "multipart/form-data"
		}

		content, isThere := operation.Body.Content[mediaType]
		if !isThere || len(operation.Body.Content) != 1 {
			t.Errorf("%s describes its body as something other than %s alone, which is what %s reads",
				route, mediaType, handler)

			continue
		}

		if body.optional && operation.Body.Required {
			t.Errorf("%s describes its body as required, and %s reads it with bindOptional, which "+
				"takes a request without one", route, handler)
		}

		schema := resolve(content.Schema)

		var missing, unread []string

		for _, name := range body.names() {
			if _, isDescribed := schema.Properties[name]; !isDescribed {
				missing = append(missing, name)
			}
		}

		for name, property := range schema.Properties {
			wanted, isRead := body.fields[name]
			if !isRead {
				unread = append(unread, name)

				continue
			}

			// A form carries every value as text, whatever the field it lands in.
			if body.upload || wanted.kind == "" {
				continue
			}

			got := resolve(property)

			if got.Type != wanted.kind || wanted.format != "" && got.Format != wanted.format {
				t.Errorf("%s describes %q as %s, and %s reads it as %s", route, name,
					strings.TrimSpace(got.Type+" "+got.Format), handler,
					strings.TrimSpace(wanted.kind+" "+wanted.format))
			}
		}

		sort.Strings(unread)

		if len(missing) > 0 {
			t.Errorf("%s does not describe %v, which %s reads", route, missing, handler)
		}

		if len(unread) > 0 {
			t.Errorf("%s describes %v, which %s does not read", route, unread, handler)
		}
	}

	if reading == 0 {
		t.Fatal("no described body was compared with a handler; the way handlers read a body changed " +
			"and this guard no longer guards anything")
	}
}

// describedSchema is what this guard reads of a schema in the description.
type describedSchema struct {
	Ref        string                     `json:"$ref"`
	Type       string                     `json:"type"`
	Format     string                     `json:"format"`
	Properties map[string]json.RawMessage `json:"properties"`
}

// handlerOfEveryRoute reads which handler serves each route out of the router:
// "PUT /me/theme" is "AuthHandler.SetTheme".
func handlerOfEveryRoute(t *testing.T) map[string]string {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", "api", "v1", "router.go"), nil, 0)
	if err != nil {
		t.Fatalf("reading the router: %v", err)
	}

	typeOfField := map[string]string{}
	routes := map[string]string{}

	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.TypeSpec:
			if holder, isStruct := node.Type.(*ast.StructType); isStruct && node.Name.Name == "Handlers" {
				for _, field := range holder.Fields.List {
					if pointer, isPointer := field.Type.(*ast.StarExpr); isPointer {
						if named, isQualified := pointer.X.(*ast.SelectorExpr); isQualified {
							for _, name := range field.Names {
								typeOfField[name.Name] = named.Sel.Name
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			register, isSelector := node.Fun.(*ast.SelectorExpr)
			if !isSelector || len(node.Args) != 2 {
				return true
			}

			if app, isIdent := register.X.(*ast.Ident); !isIdent || app.Name != "app" {
				return true
			}

			joined, isJoined := node.Args[0].(*ast.BinaryExpr)
			if !isJoined {
				return true
			}

			literal, isLiteral := joined.Y.(*ast.BasicLit)
			method, isMethod := node.Args[1].(*ast.SelectorExpr)

			if !isLiteral || !isMethod {
				return true
			}

			field, isField := method.X.(*ast.SelectorExpr)
			if !isField {
				return true
			}

			address, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatalf("a route in the router is not a plain string: %v", err)
			}

			routes[register.Sel.Name+" "+address] = field.Sel.Name + "." + method.Sel.Name
		}

		return true
	})

	for route, handler := range routes {
		field, name, _ := strings.Cut(handler, ".")

		named, isKnown := typeOfField[field]
		if !isKnown {
			t.Fatalf("%s is served by h.%s, which Handlers does not declare as a handler of the rest package",
				route, field)
		}

		routes[route] = named + "." + name
	}

	if registered := registeredRoutes(t); len(registered) != len(routes) {
		t.Fatalf("the router registers %d routes, and %d of them were read with their handler; the "+
			"registration took a shape this guard does not read", len(registered), len(routes))
	}

	return routes
}

// module is the path every package of this tree is imported by.
const module = "github.com/dennis-dko/timepulse"

// formOf names the JSON form of the types that read their own, which the source
// of their fields does not show.
var formOf = map[string]valueShape{
	"time.Time":                 {"string", "date-time"},
	"mime/multipart.FileHeader": {"string", "binary"},
	module + "/internal/interface/api/v1/rest.Date": {"string", "date"},
}

// valueShape is a value's JSON kind as the description names it, and its format
// where one is decided.
type valueShape struct {
	kind   string
	format string
}

// readBody is what a handler hands to bind: its fields by the name a client
// sends, whether it may be left out, and whether it arrives as a form.
type readBody struct {
	fields   map[string]valueShape
	optional bool
	upload   bool
}

func (b readBody) names() []string {
	names := make([]string, 0, len(b.fields))
	for name := range b.fields {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// declaration is a function or a type with the file it stands in, whose imports
// decide what a qualified name in it means.
type declaration struct {
	function *ast.FuncDecl
	typ      ast.Expr
	file     *ast.File
	dir      string
}

// goPackage is one directory of the tree, parsed without its tests.
type goPackage struct {
	types     map[string]declaration
	functions map[string]declaration
}

// binder says which argument a function binds a body into, and whether it lets
// the body be left out.
type binder struct {
	argument int
	optional bool
}

// bodyReader reads the rest package for what each handler binds.
type bodyReader struct {
	t        *testing.T
	packages map[string]*goPackage
	binders  map[string]binder
	rest     string
}

func newBodyReader(t *testing.T) *bodyReader {
	t.Helper()

	reader := &bodyReader{
		t:        t,
		packages: map[string]*goPackage{},
		rest:     "internal/interface/api/v1/rest",
		binders: map[string]binder{
			"bind":         {argument: 1},
			"bindOptional": {argument: 1, optional: true},
			// GoFr's own, which the import's form is read with directly.
			".Bind": {argument: 0},
		},
	}

	// A function that hands one of its parameters on to a binder binds into
	// that parameter itself.
	for changed := true; changed; {
		changed = false

		for key, function := range reader.pkg(reader.rest).functions {
			if _, isBinder := reader.binders[key]; isBinder || function.function.Body == nil {
				continue
			}

			parameters := parametersOf(function.function)

			ast.Inspect(function.function.Body, func(node ast.Node) bool {
				call, isCall := node.(*ast.CallExpr)
				if !isCall {
					return true
				}

				called, isBinder := reader.binders[reader.callee(function, call)]
				if !isBinder || called.argument >= len(call.Args) {
					return true
				}

				if name, isIdent := call.Args[called.argument].(*ast.Ident); isIdent {
					if at, isParameter := parameters[name.Name]; isParameter {
						reader.binders[key] = binder{argument: at, optional: called.optional}
						changed = true

						return false
					}
				}

				return true
			})
		}
	}

	return reader
}

// pkg parses a directory of the tree once.
func (r *bodyReader) pkg(dir string) *goPackage {
	if parsed, isParsed := r.packages[dir]; isParsed {
		return parsed
	}

	parsed := &goPackage{types: map[string]declaration{}, functions: map[string]declaration{}}
	r.packages[dir] = parsed

	root := filepath.Join("..", "..", "..", filepath.FromSlash(dir))

	entries, err := os.ReadDir(root)
	if err != nil {
		r.t.Fatalf("reading %s: %v", dir, err)
	}

	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, entry.Name()), nil, 0)
		if err != nil {
			r.t.Fatalf("reading %s/%s: %v", dir, entry.Name(), err)
		}

		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					if named, isType := spec.(*ast.TypeSpec); isType {
						parsed.types[named.Name.Name] = declaration{typ: named.Type, file: file, dir: dir}
					}
				}
			case *ast.FuncDecl:
				parsed.functions[functionKey(decl)] = declaration{function: decl, file: file, dir: dir}
			}
		}
	}

	return parsed
}

// functionKey is a function's name, or a method's with its type before it.
func functionKey(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return function.Name.Name
	}

	receiver := function.Recv.List[0].Type
	if pointer, isPointer := receiver.(*ast.StarExpr); isPointer {
		receiver = pointer.X
	}

	if named, isIdent := receiver.(*ast.Ident); isIdent {
		return named.Name + "." + function.Name.Name
	}

	return function.Name.Name
}

// parametersOf numbers a function's parameters as its calls pass them.
func parametersOf(function *ast.FuncDecl) map[string]int {
	numbered := map[string]int{}
	at := 0

	for _, field := range function.Type.Params.List {
		if len(field.Names) == 0 {
			at++

			continue
		}

		for _, name := range field.Names {
			numbered[name.Name] = at
			at++
		}
	}

	return numbered
}

// callee names what a call in the rest package reaches, as functions and the
// binders are keyed: a function of the package, a method on the caller's own
// receiver, or GoFr's Bind. Anything else is a call this guard does not follow.
func (r *bodyReader) callee(caller declaration, call *ast.CallExpr) string {
	switch called := call.Fun.(type) {
	case *ast.Ident:
		return called.Name
	case *ast.SelectorExpr:
		if called.Sel.Name == "Bind" && len(call.Args) == 1 {
			return ".Bind"
		}

		receiver, isIdent := called.X.(*ast.Ident)
		if !isIdent || caller.function.Recv == nil || len(caller.function.Recv.List[0].Names) == 0 ||
			caller.function.Recv.List[0].Names[0].Name != receiver.Name {
			return ""
		}

		owner, _, _ := strings.Cut(functionKey(caller.function), ".")

		return owner + "." + called.Sel.Name
	}

	return ""
}

// bodiesOf is what a handler binds, itself or in what it calls.
func (r *bodyReader) bodiesOf(handler string) []readBody {
	return r.bodiesIn(handler, map[string]bool{})
}

func (r *bodyReader) bodiesIn(key string, seen map[string]bool) []readBody {
	if seen[key] {
		return nil
	}

	seen[key] = true

	function, isFunction := r.pkg(r.rest).functions[key]
	if !isFunction || function.function.Body == nil {
		return nil
	}

	parameters := parametersOf(function.function)

	var bodies []readBody

	ast.Inspect(function.function.Body, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}

		called := r.callee(function, call)

		via, isBinder := r.binders[called]
		if !isBinder {
			if called != "" {
				bodies = append(bodies, r.bodiesIn(called, seen)...)
			}

			return true
		}

		argument := call.Args[via.argument]

		if name, isIdent := argument.(*ast.Ident); isIdent {
			if _, isParameter := parameters[name.Name]; isParameter {
				// Handed on: the caller says what it is.
				return true
			}
		}

		var bound *ast.Ident

		if address, isAddress := argument.(*ast.UnaryExpr); isAddress && address.Op == token.AND {
			bound, _ = address.X.(*ast.Ident)
		}

		if bound == nil {
			r.t.Fatalf("%s binds a body in a shape this guard does not read", key)
		}

		typ := localType(function.function, bound.Name)
		if typ == nil {
			r.t.Fatalf("%s binds %s, whose type this guard cannot find", key, bound.Name)
		}

		body := readBody{fields: map[string]valueShape{}, optional: via.optional}
		r.fieldsOf(typ, function, body.fields, &body.upload)
		bodies = append(bodies, body)

		return true
	})

	return bodies
}

// localType is the type a function declares one of its variables with.
func localType(function *ast.FuncDecl, name string) ast.Expr {
	var found ast.Expr

	ast.Inspect(function.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.ValueSpec:
			for _, declared := range node.Names {
				if declared.Name == name && node.Type != nil {
					found = node.Type
				}
			}
		case *ast.AssignStmt:
			for i, left := range node.Lhs {
				if declared, isIdent := left.(*ast.Ident); isIdent && declared.Name == name && i < len(node.Rhs) {
					if literal, isLiteral := node.Rhs[i].(*ast.CompositeLit); isLiteral {
						found = literal.Type
					}
				}
			}
		}

		return found == nil
	})

	return found
}

// fieldsOf adds a struct's fields to into by the name a client sends them
// under, promoting an embedded struct's as encoding/json does: a field of the
// outer struct wins over one promoted from inside it.
func (r *bodyReader) fieldsOf(typ ast.Expr, in declaration, into map[string]valueShape, upload *bool) {
	switch typ := typ.(type) {
	case *ast.StarExpr:
		r.fieldsOf(typ.X, in, into, upload)
	case *ast.Ident, *ast.SelectorExpr:
		declared, _ := r.named(typ, in)
		if declared.typ == nil {
			r.t.Fatalf("a body is bound into %v, which is not a struct of this tree", typ)
		}

		r.fieldsOf(declared.typ, declared, into, upload)
	case *ast.StructType:
		promoted := map[string]valueShape{}

		for _, field := range typ.Fields.List {
			name, tag := "", ""

			if field.Tag != nil {
				unquoted, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					r.t.Fatalf("a struct tag does not read: %v", err)
				}

				for _, key := range []string{"json", "file", "form"} {
					if value, isSet := reflect.StructTag(unquoted).Lookup(key); isSet {
						name, _, _ = strings.Cut(value, ",")
						tag = key

						break
					}
				}
			}

			if name == "-" {
				continue
			}

			if tag == "file" {
				*upload = true
			}

			if len(field.Names) == 0 {
				if name != "" {
					into[name] = r.shapeOf(field.Type, in)
				} else {
					r.fieldsOf(field.Type, in, promoted, upload)
				}

				continue
			}

			for _, declared := range field.Names {
				if !declared.IsExported() {
					continue
				}

				sent := name
				if sent == "" {
					sent = declared.Name
				}

				into[sent] = r.shapeOf(field.Type, in)
			}
		}

		for name, shape := range promoted {
			if _, isOwn := into[name]; !isOwn {
				into[name] = shape
			}
		}
	default:
		r.t.Fatalf("a body is bound into %T, which this guard does not read", typ)
	}
}

// named finds the declaration of a named type and the import path it is known
// by; a type outside this tree has none and only its path.
func (r *bodyReader) named(typ ast.Expr, in declaration) (declaration, string) {
	switch typ := typ.(type) {
	case *ast.Ident:
		return r.pkg(in.dir).types[typ.Name], module + "/" + in.dir + "." + typ.Name
	case *ast.SelectorExpr:
		qualifier, isIdent := typ.X.(*ast.Ident)
		if !isIdent {
			return declaration{}, ""
		}

		for _, imported := range in.file.Imports {
			importPath, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				r.t.Fatalf("an import does not read: %v", err)
			}

			name := importPath[strings.LastIndex(importPath, "/")+1:]
			if imported.Name != nil {
				name = imported.Name.Name
			}

			if name != qualifier.Name {
				continue
			}

			if inTree, isInTree := strings.CutPrefix(importPath, module+"/"); isInTree {
				return r.pkg(inTree).types[typ.Sel.Name], importPath + "." + typ.Sel.Name
			}

			return declaration{}, importPath + "." + typ.Sel.Name
		}
	}

	return declaration{}, ""
}

// shapeOf is the JSON kind of a field's value, empty where any value will do.
func (r *bodyReader) shapeOf(typ ast.Expr, in declaration) valueShape {
	switch typ := typ.(type) {
	case *ast.StarExpr:
		return r.shapeOf(typ.X, in)
	case *ast.ArrayType:
		return valueShape{kind: "array"}
	case *ast.MapType, *ast.StructType:
		return valueShape{kind: "object"}
	case *ast.InterfaceType:
		return valueShape{}
	case *ast.Ident:
		switch typ.Name {
		case "string":
			return valueShape{kind: "string"}
		case "bool":
			return valueShape{kind: "boolean"}
		case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
			return valueShape{kind: "integer"}
		case "float32", "float64":
			return valueShape{kind: "number"}
		case "any":
			return valueShape{}
		}
	}

	declared, known := r.named(typ, in)

	if shape, isListed := formOf[known]; isListed {
		return shape
	}

	if declared.typ == nil {
		r.t.Fatalf("a body carries a %s, whose JSON form this guard does not know; name it in formOf", known)
	}

	owner := known[strings.LastIndex(known, ".")+1:]
	for _, method := range []string{"UnmarshalJSON", "UnmarshalText"} {
		if _, readsItself := r.pkg(declared.dir).functions[owner+"."+method]; readsItself {
			r.t.Fatalf("a body carries a %s, which reads its own JSON; name its form in formOf", known)
		}
	}

	return r.shapeOf(declared.typ, declared)
}
