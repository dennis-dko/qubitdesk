package web_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Every way two records are linked, and every kind of record that is, has its words on the
// page and stands in what the API says of a link. The API's description named two kinds of
// record while the server took three.
func TestEveryLinkTheServerKeepsIsSaidAndDescribed(t *testing.T) {
	var ways, kinds []string
	for _, way := range model.LinkTypes() {
		ways = append(ways, string(way))
	}

	for _, kind := range model.LinkObjects() {
		kinds = append(kinds, string(kind))
	}

	script := pageScript(t)

	for table, want := range map[string][]string{"LINKED_AS": ways, "LINK_KINDS": kinds} {
		held := regexp.MustCompile(`(?s)const ` + table + ` = \{(.*?)\n\};`).FindStringSubmatch(script)
		if held == nil {
			t.Fatalf("the page has no %s; this test is reading nothing", table)
		}

		var got []string
		for _, match := range regexp.MustCompile(`(?m)^  (\w+): \{`).FindAllStringSubmatch(held[1], -1) {
			got = append(got, match[1])
		}

		if !slices.Equal(got, want) {
			t.Errorf("%s holds %q, the server %q", table, got, want)
		}
	}

	type choice struct {
		Enum []string `json:"enum"`
	}

	type parameter struct {
		Name   string `json:"name"`
		Schema choice `json:"schema"`
	}

	type route struct {
		Parameters  []parameter `json:"parameters"`
		RequestBody struct {
			Content map[string]struct {
				Schema struct {
					Properties map[string]choice `json:"properties"`
				} `json:"schema"`
			} `json:"content"`
		} `json:"requestBody"`
	}

	var described struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &described); err != nil {
		t.Fatal(err)
	}

	read := func(path, method string) route {
		var found route
		if err := json.Unmarshal(described.Paths[path][method], &found); err != nil {
			t.Fatalf("the description of %s %s cannot be read: %v", method, path, err)
		}

		return found
	}

	for path, method := range map[string]string{"/links": "get", "/links/{id}": "delete"} {
		asked := read(path, method).Parameters
		at := slices.IndexFunc(asked, func(one parameter) bool { return one.Name == "object" })

		if at < 0 || !slices.Equal(asked[at].Schema.Enum, kinds) {
			t.Errorf("%s %s is described with %+v, the server's kinds of record are %q", method, path, asked, kinds)
		}
	}

	takes := read("/links", "post").RequestBody.Content["application/json"].Schema.Properties

	for field, want := range map[string][]string{"sourceObject": kinds, "targetObject": kinds, "type": ways} {
		if got := takes[field].Enum; !slices.Equal(got, want) {
			t.Errorf("a new link's %s is described as one of %q, the server takes %q", field, got, want)
		}
	}
}
