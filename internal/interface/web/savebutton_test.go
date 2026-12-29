package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// decidesWhatIsShown names the cards that hold a field and no button to save it,
// with what their fields are for instead: each decides what its card shows or
// what it does next, and nothing chosen in them is kept as a setting.
var decidesWhatIsShown = map[string]string{
	"ticket-list-card": "its fields narrow the tickets listed",
	"report-card":      "its fields are the period evaluated and what it is counted by",
	"asset-explorer":   "its field narrows the classes beside the list of assets",
	"asset-class-card": "its field narrows the classes beside the form an asset is added with",
	"itsmchange-card":  "its fields filter the changes listed",
	"run-card":         "its choice is the job whose runs are listed",
	"changes-card":     "its fields filter the administration log",
	"log-card":         "its fields decide what the log viewer shows",

	"portal-conversation": "its fields narrow what is shown of what was written in a ticket",
	"ticket-conversation": "its fields narrow what is shown of what was written in a ticket, as the customer's do",
}

// A setting is kept when its card is saved, never as it is chosen - decided by
// the maintainer on 2026-12-07, when the appearance and the language on My
// account's profile were the one card there that took hold at once, among cards
// that all waited for their Save button. So a card holding a field holds a
// submit button as well, or is named in decidesWhatIsShown with what its fields
// are for instead, and a name there that no longer describes such a card is
// reported too.
func TestEveryCardHoldingASettingHasASaveButton(t *testing.T) {
	markup := withoutMarkupComments(asset(t, "/"))
	typeOf := regexp.MustCompile(`\stype="([^"]+)"`)

	type card struct {
		id     string
		form   bool
		fields []string
		submit bool
	}

	type open struct {
		name string
		card *card
	}

	var (
		stack []open
		cards []*card
	)

	nearest := func() *card {
		for i := len(stack) - 1; i >= 0; i-- {
			if stack[i].card != nil {
				return stack[i].card
			}
		}

		return nil
	}

	for _, tag := range markupTag.FindAllStringSubmatch(markup, -1) {
		closing, name, attrs := tag[1] == "/", strings.ToLower(tag[2]), tag[3]

		if closing {
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].name == name {
					stack = stack[:i]

					break
				}
			}

			continue
		}

		kind := ""
		if found := typeOf.FindStringSubmatch(attrs); found != nil {
			kind = found[1]
		}

		if holder := nearest(); holder != nil {
			switch name {
			case "input", "select", "textarea", "text-editor":
				// Neither is a choice somebody makes in the card: a hidden field
				// carries what the card is about, and a file is sent by the
				// button beside it.
				if kind != "hidden" && kind != "file" {
					holder.fields = append(holder.fields, summarise(strings.TrimSpace(attrs)))
				}
			case "button":
				holder.submit = holder.submit || kind == "submit" || (kind == "" && holder.form)
			}
		}

		if voidElements[name] || strings.HasSuffix(attrs, "/") {
			continue
		}

		element := open{name: name}

		if cardClass.MatchString(attrs) {
			id := summarise(strings.TrimSpace(attrs))
			if found := elementID.FindStringSubmatch(attrs); found != nil {
				id = found[1]
			}

			element.card = &card{id: id, form: name == "form"}
			cards = append(cards, element.card)
		}

		stack = append(stack, element)
	}

	unsaved := map[string]bool{}

	for _, c := range cards {
		if len(c.fields) == 0 || c.submit {
			continue
		}

		unsaved[c.id] = true

		if _, named := decidesWhatIsShown[c.id]; !named {
			t.Errorf("the card %s holds %d field(s) and no button to save them, so what is chosen "+
				"there either takes hold at once or is never kept - first %s. Give it a Save "+
				"button, or name it in decidesWhatIsShown with what its fields are for",
				c.id, len(c.fields), c.fields[0])
		}
	}

	for id, why := range decidesWhatIsShown {
		if !unsaved[id] {
			t.Errorf("decidesWhatIsShown names %s (%s), which is no longer a card holding a field "+
				"and no Save button; take it off the list", id, why)
		}
	}
}
