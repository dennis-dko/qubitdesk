package mcp

import (
	"regexp"
	"strings"
	"testing"
)

// TestEveryIdAToolTakesComesFromAnotherTool holds the tools to what an assistant
// can find out with them. change_ticket took a state, a priority, a type and an
// owner by id, and open_ticket a customer, while no tool said what any of them
// were: an assistant asked to close a ticket had to guess the number its state
// is kept under. So every id a tool takes names the tool it comes from, and
// that tool is offered.
func TestEveryIdAToolTakesComesFromAnotherTool(t *testing.T) {
	offered := map[string]bool{}

	for _, each := range tools() {
		offered[each.name] = true
	}

	source := regexp.MustCompile(`\bfrom ([a-z]+(?:_[a-z]+)+)\b`)
	checked := 0

	for _, each := range tools() {
		properties, _ := each.input["properties"].(map[string]any)

		for name, raw := range properties {
			property, _ := raw.(map[string]any)
			if property["type"] != "integer" || (name != "id" && !strings.HasSuffix(name, "Id")) {
				continue
			}

			checked++

			description, _ := property["description"].(string)

			found := source.FindStringSubmatch(description)
			if found == nil {
				t.Errorf("%s takes %s without saying which tool it comes from: %q", each.name, name, description)

				continue
			}

			if !offered[found[1]] || found[1] == each.name {
				t.Errorf("%s takes %s from %s, which is no other tool", each.name, name, found[1])
			}
		}
	}

	if checked < 5 {
		t.Fatalf("checked %d ids, so this scan has stopped reading the tools' arguments", checked)
	}
}
