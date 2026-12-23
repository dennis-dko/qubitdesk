package web_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// operationDescriptions reads every operation's description out of the API
// document, keyed by its method and path.
func operationDescriptions(t *testing.T) map[string]string {
	t.Helper()

	var document struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatalf("the served openapi.json is not valid JSON: %v", err)
	}

	descriptions := map[string]string{}

	for path, item := range document.Paths {
		for method, raw := range item {
			// A path item carries its parameters beside its operations.
			if !slices.Contains([]string{"get", "put", "post", "delete", "patch"}, method) {
				continue
			}

			var operation struct {
				Description string `json:"description"`
			}

			if err := json.Unmarshal(raw, &operation); err != nil {
				t.Fatalf("%s %s is not an operation: %v", method, path, err)
			}

			descriptions[method+" "+path] = operation.Description
		}
	}

	return descriptions
}

// Every right a description says an operation needs is one that exists.
//
// The statistics description sent its reader to "reports:read" for the project
// report, a right that had been retired - the report takes reports:read:own and
// answers with nobody's hours but the caller's. A right named as a requirement is
// a claim somebody acts on, so it is held to the model; one named as history ("there
// was ...") is not a requirement and is left alone.
func TestEveryRightADescriptionRequiresExists(t *testing.T) {
	needs := regexp.MustCompile("(?i)\\bneeds(?: only)? `?([a-z]+:[a-z]+(?::[a-z]+)?)`?")
	known := model.AllPermissions()

	required := 0

	for operation, description := range operationDescriptions(t) {
		for _, match := range needs.FindAllStringSubmatch(description, -1) {
			required++

			if !slices.Contains(known, match[1]) {
				t.Errorf("%s says it needs %q, which is not a right this application has", operation, match[1])
			}
		}
	}

	if required == 0 {
		t.Fatal("no description says what it needs; this case is reading nothing")
	}
}

// Every operation names the right its handler asks for, and requires no other.
//
// A description is written by hand beside code that moves. The text modules had
// a right of their own for a day before anybody read their description again,
// and it went on sending whoever set up a token for them to communication:write
// - a right that opens the mailboxes and not one text module.
//
// The right is read from the handler, where it asks for one by name; a handler
// that leaves it to a function of its own is not read here.
func TestAnOperationNamesTheRightItsHandlerAsksFor(t *testing.T) {
	var (
		reader       = newBodyReader(t)
		handlers     = reader.pkg(reader.rest).functions
		rights       = rightsByConstant(t)
		descriptions = operationDescriptions(t)
		takes        = regexp.MustCompile("[Tt]akes `([a-z]+:[a-z]+(?::[a-z]+)?)`")
		held         = 0
	)

	for route, handler := range handlerOfEveryRoute(t) {
		method, path, _ := strings.Cut(route, " ")
		description := descriptions[strings.ToLower(method)+" "+path]

		var asked []string

		ast.Inspect(handlers[handler].function, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}

			if ask, isMethod := call.Fun.(*ast.SelectorExpr); isMethod && strings.HasPrefix(ask.Sel.Name, "Require") {
				for _, argument := range call.Args {
					if named, isNamed := argument.(*ast.SelectorExpr); isNamed && rights[named.Sel.Name] != "" {
						asked = append(asked, rights[named.Sel.Name])
					}
				}
			}

			return true
		})

		if len(asked) == 0 {
			continue
		}

		held++

		for _, right := range asked {
			if !strings.Contains(description, "`"+right+"`") {
				t.Errorf("%s asks for %s, which its description does not say: %s", route, right, description)
			}
		}

		for _, said := range takes.FindAllStringSubmatch(description, -1) {
			if !slices.Contains(asked, said[1]) {
				t.Errorf("%s is said to take %s, and %s asks for %s", route, said[1], handler, strings.Join(asked, ", "))
			}
		}
	}

	if held < 100 {
		t.Fatalf("the rights of %d operations were read; the handlers ask in a way this case does not see", held)
	}
}

// TestTheDescriptionOfAnAttachedFileNamesItsBound holds what the upload of a
// file to an article says it takes at most, the staff's and the customer's, to
// what is taken: both said ten megabytes long after the bound was twenty, so
// whoever wrote against the description turned away files that would have gone.
func TestTheDescriptionOfAnAttachedFileNamesItsBound(t *testing.T) {
	var document struct {
		Paths map[string]struct {
			Post struct {
				RequestBody struct {
					Content map[string]struct {
						Schema struct {
							Properties map[string]struct {
								Description string `json:"description"`
							} `json:"properties"`
						} `json:"schema"`
					} `json:"content"`
				} `json:"requestBody"`
			} `json:"post"`
		} `json:"paths"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatal(err)
	}

	want := fmt.Sprintf("At most %d MB", model.MaxAttachmentBytes>>20)

	for _, area := range []string{"/tickets", "/portal/tickets"} {
		upload := document.Paths[area+"/{id}/articles/{article}/attachments"].Post
		if said := upload.RequestBody.Content["multipart/form-data"].Schema.Properties["file"].Description; said != want {
			t.Errorf("the upload under %s says a file is %q, want %q", area, said, want)
		}
	}
}
