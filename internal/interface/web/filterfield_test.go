package web_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// The API document names the fields a filter's condition asks as the model
// knows them, in every operation that takes a filter. It keeps them in four
// lists - a job's and a notification's, made and changed - and nothing held
// those to the model: they went on naming twelve fields once a filter could ask
// sixteen, and every structural check passed.
func TestTheDocumentNamesTheFieldsAFilterAsks(t *testing.T) {
	var document any
	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatal(err)
	}

	want := make([]string, 0, len(model.TicketFields()))
	for _, definition := range model.TicketFields() {
		want = append(want, string(definition.Field))
	}

	var lists [][]string

	var walk func(node any)
	walk = func(node any) {
		switch node := node.(type) {
		case map[string]any:
			if enum := conditionFields(node); enum != nil {
				lists = append(lists, enum)
			}

			for _, child := range node {
				walk(child)
			}
		case []any:
			for _, child := range node {
				walk(child)
			}
		}
	}

	walk(document)

	if len(lists) == 0 {
		t.Fatal("no filter condition found in the document; this test is reading nothing")
	}

	for _, names := range lists {
		if !slices.Equal(names, want) {
			t.Errorf("a filter condition in the document names the fields %v; the model's are %v", names, want)
		}
	}
}

// conditionFields is the enum of the field a filter's conditions name, where
// node describes a group of conditions, and nil anywhere else.
func conditionFields(node map[string]any) []string {
	conditions, _ := node["conditions"].(map[string]any)
	items, _ := conditions["items"].(map[string]any)
	properties, _ := items["properties"].(map[string]any)
	field, _ := properties["field"].(map[string]any)

	enum, ok := field["enum"].([]any)
	if !ok {
		return nil
	}

	names := make([]string, 0, len(enum))
	for _, name := range enum {
		text, _ := name.(string)
		names = append(names, text)
	}

	return names
}
