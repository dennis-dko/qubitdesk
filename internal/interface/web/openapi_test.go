package web_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/interface/api/v1/rest"
)

// The published API description and the routes that exist are the same list.
//
// It had drifted in both directions by the time this was written: six endpoints
// nobody had written down - including a whole pair for moving spreadsheets in and
// out - and one described in detail that had been removed, so anybody following the
// documentation got a 404 for it.
//
// Neither kind of drift announces itself. The description is served to whoever
// clicks "API documentation", and it is read by people who cannot see the router.

// routeExpression finds the registrations in the router.
var routeExpression = regexp.MustCompile(`app\.(GET|POST|PUT|DELETE|PATCH)\(base\+"([^"]+)"`)

// registeredRoutes reads the routes out of the router source.
//
// From the source rather than by starting the application: a route table is what
// the file says, and reading it needs no database, no port and no configuration.
func registeredRoutes(t *testing.T) map[string]bool {
	t.Helper()

	// The test's own directory is internal/interface/web, and the router is two
	// levels up in api/v1.
	source, err := os.ReadFile(filepath.Join("..", "api", "v1", "router.go"))
	if err != nil {
		t.Fatalf("reading the router: %v", err)
	}

	found := map[string]bool{}

	for _, match := range routeExpression.FindAllStringSubmatch(string(source), -1) {
		found[match[1]+" "+match[2]] = true
	}

	if len(found) == 0 {
		t.Fatal("no routes found in the router; the registration shape changed and this " +
			"guard no longer guards anything")
	}

	return found
}

// documentedRoutes reads the operations out of the description that is served.
func documentedRoutes(t *testing.T) map[string]bool {
	t.Helper()

	var document struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatalf("the served openapi.json is not valid JSON: %v", err)
	}

	if len(document.Paths) == 0 {
		t.Fatal("openapi.json describes no paths")
	}

	methods := map[string]bool{
		"get": true, "post": true, "put": true, "delete": true, "patch": true,
	}

	found := map[string]bool{}

	for path, operations := range document.Paths {
		for method := range operations {
			if methods[strings.ToLower(method)] {
				found[strings.ToUpper(method)+" "+path] = true
			}
		}
	}

	return found
}

func TestEveryRouteIsDescribedAndEveryDescriptionIsARoute(t *testing.T) {
	routes := registeredRoutes(t)
	described := documentedRoutes(t)

	var undocumented, imaginary []string

	for route := range routes {
		if !described[route] {
			undocumented = append(undocumented, route)
		}
	}

	for route := range described {
		if !routes[route] {
			imaginary = append(imaginary, route)
		}
	}

	sort.Strings(undocumented)
	sort.Strings(imaginary)

	if len(undocumented) > 0 {
		t.Errorf("%d route(s) the application serves are missing from openapi.json: %v",
			len(undocumented), undocumented)
	}

	if len(imaginary) > 0 {
		t.Errorf("%d operation(s) in openapi.json have no route, so anybody following "+
			"the documentation gets a 404: %v", len(imaginary), imaginary)
	}
}

// Every operation documents as its success the status GoFr answers it with.
//
// A handler here returns a value and an error, and GoFr picks the status from the
// method alone: 201 for a POST that answers something, 204 for a DELETE - which
// sends no body, whatever the handler returned - and 200 for the rest
// (handleSuccess in GoFr's responder). Every described operation is a GoFr route,
// which the test above holds, so the document cannot honestly say anything else.
// It did: every DELETE but one said 200, ten POSTs said 200, eleven said 200 or
// 201 with one description under both, and the second step of a passkey sign-in,
// a PUT, said 201 - forty operations, and the suites never noticed, because their
// cases accept either.
//
// A handler that answers a POST with nothing would be answered 202; none does,
// and the day one does, the document says so and this test learns the exception.
func TestEverySuccessIsTheStatusGoFrAnswersWith(t *testing.T) {
	var document struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatalf("the served openapi.json is not valid JSON: %v", err)
	}

	answers := map[string]string{
		"GET": "200", "PUT": "200", "PATCH": "200", "POST": "201", "DELETE": "204",
	}

	var wrong []string

	for path, entries := range document.Paths {
		for method, raw := range entries {
			want, isOperation := answers[strings.ToUpper(method)]
			if !isOperation {
				continue
			}

			var operation struct {
				Responses map[string]json.RawMessage `json:"responses"`
			}

			if err := json.Unmarshal(raw, &operation); err != nil {
				t.Fatalf("%s %s is not an operation: %v", method, path, err)
			}

			var successes []string

			for status := range operation.Responses {
				if strings.HasPrefix(status, "2") {
					successes = append(successes, status)
				}
			}

			sort.Strings(successes)

			if len(successes) != 1 || successes[0] != want {
				wrong = append(wrong, strings.ToUpper(method)+" "+path+" documents "+
					strings.Join(successes, " and ")+", answers "+want)
			}
		}
	}

	sort.Strings(wrong)

	if len(wrong) > 0 {
		t.Errorf("%d operation(s) document a success GoFr never sends:\n%s",
			len(wrong), strings.Join(wrong, "\n"))
	}
}

// Every operation that lists the refusals of a shared check lists all of them.
//
// Three checks are each run by more than one route, and the routes' descriptions
// enumerate what they refuse, which reads as complete. The one ahead of a restart
// - theNextStartWouldStart and refusedRestart - runs before a restart, a binary
// update and an image update; Contents.Refusal decides what the database card
// keeps. When both learned to refuse an empty database while the one reached
// before holds the installation, none of the enumerations learned it. And every
// sign-in - a password, a ticket, a passkey, a token - tells an account taken out
// of use how it stands (refuseOutOfUse), which no sign-in's description said. The
// codes are read from each check's own source, so the next refusal one learns
// fails here until every route listing that check's refusals names it.
func TestEveryRouteThatListsACheckNamesAllItRefuses(t *testing.T) {
	checks := []struct {
		name      string
		file      string
		functions []string
	}{
		{"the restart's check", filepath.Join("..", "api", "v1", "rest", "restart_handler.go"),
			[]string{"theNextStartWouldStart", "refusedRestart"}},
		{"what a database holds", filepath.Join("..", "..", "infrastructure", "config", "inspect.go"),
			[]string{"Refusal"}},
		{"an account out of use", filepath.Join("..", "..", "application", "v1", "service",
			"auth_application_service.go"), []string{"refuseOutOfUse"}},
	}

	var document struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatalf("the served openapi.json is not valid JSON: %v", err)
	}

	for _, check := range checks {
		codes := codesRefusedIn(t, check.file, check.functions...)
		listing := 0

		for path, entries := range document.Paths {
			for method, raw := range entries {
				text := string(raw)

				var named, missing []string

				for _, code := range codes {
					if strings.Contains(text, "`"+code+"`") {
						named = append(named, code)
					} else {
						missing = append(missing, code)
					}
				}

				if len(named) == 0 {
					continue
				}

				listing++

				if len(missing) > 0 {
					t.Errorf("%s %s lists %s refusing with %v and leaves out %v",
						strings.ToUpper(method), path, check.name, named, missing)
				}
			}
		}

		if listing == 0 {
			t.Errorf("no operation names a refusal of %s, while the routes that run it list them: the "+
				"descriptions lost them, or this guard no longer reads them", check.name)
		}
	}
}

// codesRefusedIn reads the codes out of a check's functions, so a refusal added
// to them is asked about without being named here.
func codesRefusedIn(t *testing.T, path string, functions ...string) []string {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}

	var codes []string

	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || !slices.Contains(functions, function.Name.Name) {
			continue
		}

		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall || len(call.Args) == 0 {
				return true
			}

			if selector, isSelector := call.Fun.(*ast.SelectorExpr); !isSelector || selector.Sel.Name != "WithCode" {
				return true
			}

			if literal, isLiteral := call.Args[0].(*ast.BasicLit); isLiteral && literal.Kind == token.STRING {
				if code, err := strconv.Unquote(literal.Value); err == nil {
					codes = append(codes, code)
				}
			}

			return true
		})
	}

	if len(codes) < 2 {
		t.Fatalf("found %v as the codes of %v in %s, which refuse with two or more; they were renamed or "+
			"their refusals take another shape, and this guard no longer guards them", codes, functions, path)
	}

	sort.Strings(codes)

	return codes
}

// The description says 429 exactly where the rate limiter counts a request.
//
// The two are kept in different places - the limiter decides by path in the rest
// package, the description is a file somebody edits by hand - and the start of a
// passkey sign-in was counted for a while before anybody would have thought to
// write it down. Asked of the limiter itself rather than of a list, so a sign-in
// added to it is held to the description without being named here. Requests are
// sent without a token, which the limiter counts on every route.
func TestTheDescriptionSaysTooManyRequestsWhereverTheLimiterCounts(t *testing.T) {
	var document struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatalf("the served openapi.json is not valid JSON: %v", err)
	}

	methods := map[string]bool{
		"get": true, "post": true, "put": true, "delete": true, "patch": true,
	}

	parameter := regexp.MustCompile(`\{[^}]+\}`)
	counted := 0

	for path, entries := range document.Paths {
		for method, raw := range entries {
			// A path also carries what its operations share, the parameters.
			if !methods[strings.ToLower(method)] {
				continue
			}

			method = strings.ToUpper(method)

			var operation struct {
				Responses map[string]json.RawMessage `json:"responses"`
			}

			if err := json.Unmarshal(raw, &operation); err != nil {
				t.Fatalf("%s %s is not an operation: %v", method, path, err)
			}

			limiter := rest.NewRateLimiter(1, time.Minute).Middleware()(http.HandlerFunc(
				func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))

			var last int

			for range 2 {
				r := httptest.NewRequest(method, "/api/v1"+parameter.ReplaceAllString(path, "1"), nil)
				r.RemoteAddr = "192.0.2.12:4000"

				w := httptest.NewRecorder()
				limiter.ServeHTTP(w, r)
				last = w.Code
			}

			limited := last == http.StatusTooManyRequests
			_, documented := operation.Responses["429"]

			if limited {
				counted++
			}

			switch {
			case limited && !documented:
				t.Errorf("%s %s is counted by the rate limiter and its description never says it can answer 429",
					method, path)
			case documented && !limited:
				t.Errorf("%s %s is described as answering 429, and the rate limiter does not count it",
					method, path)
			}
		}
	}

	if counted == 0 {
		t.Fatal("the rate limiter counted none of the described routes; the way it decides changed and this " +
			"guard no longer guards anything")
	}
}
