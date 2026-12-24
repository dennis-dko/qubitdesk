package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A text sent as markup is kept as what it says beside the markup that formats
// it, so that whoever reads one of the two reads the whole text; one whose words
// are all there is to it needs none.
func TestAFormattedTextIsKeptWithItsWords(t *testing.T) {
	f := newTemplating(t)

	for name, tc := range map[string]struct {
		sent         command.ResponseTemplateCommand
		words, shown string
	}{
		"words": {
			command.ResponseTemplateCommand{Body: ptr(" Hello <b>.\n\nBye. ")}, "Hello <b>.\n\nBye.", "",
		},
		"markup": {
			command.ResponseTemplateCommand{BodyHTML: ptr(`<p>Hello <b onclick="x()">you</b></p><ul><li>one</li></ul>`)},
			"Hello you\n\n- one", `<p>Hello <strong>you</strong></p><ul><li>one</li></ul>`,
		},
		"markup that formats nothing": {
			command.ResponseTemplateCommand{BodyHTML: ptr(`<p>Hello</p><p>you</p>`)}, "Hello\n\nyou", "",
		},
		"markup and what it says": {
			command.ResponseTemplateCommand{Body: ptr("Hello\nyou"), BodyHTML: ptr(`<p>Hello <i>you</i></p>`)},
			"Hello you", `<p>Hello <em>you</em></p>`,
		},
		"pictures, which it has no files for": {
			command.ResponseTemplateCommand{BodyHTML: ptr(`<p>Press <img src="cid:1" alt="this one"> or <img src="https://example.com/a.png" alt="that"></p>`)},
			"Press [this one] or [that]", "",
		},
		"words and no markup": {
			command.ResponseTemplateCommand{Body: ptr("Hello"), BodyHTML: ptr("")}, "Hello", "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			tc.sent.Name = ptr(name)

			made := f.make(t, tc.sent)
			if made.Body != tc.words || made.BodyHTML != tc.shown {
				t.Errorf("kept as %q and %q\nwant    %q and %q", made.Body, made.BodyHTML, tc.words, tc.shown)
			}
		})
	}
}

// A change that writes new words takes the old ones' formatting with it, one
// that sends the markup empty takes the formatting alone, and one that says
// nothing about the text leaves both.
func TestChangingAFormattedTextLeavesNoneOfTheOldOne(t *testing.T) {
	const bold = `<p><strong>Hello</strong></p>`

	for name, tc := range map[string]struct {
		change       command.ResponseTemplateCommand
		words, shown string
	}{
		"nothing about the text": {command.ResponseTemplateCommand{Comment: ptr("c")}, "Hello", bold},
		"other words":            {command.ResponseTemplateCommand{Body: ptr("Bye")}, "Bye", ""},
		"the formatting alone":   {command.ResponseTemplateCommand{BodyHTML: ptr(" ")}, "Hello", ""},
		"other markup":           {command.ResponseTemplateCommand{BodyHTML: ptr(`<h2>Bye</h2>`)}, "Bye", `<h2>Bye</h2>`},
	} {
		t.Run(name, func(t *testing.T) {
			f := newTemplating(t)
			made := f.make(t, command.ResponseTemplateCommand{Name: ptr("x"), BodyHTML: ptr(bold)})

			changed, err := f.templates.Update(context.Background(), made.ID, tc.change)
			if err != nil {
				t.Fatal(err)
			}

			if changed.Body != tc.words || changed.BodyHTML != tc.shown {
				t.Errorf("changed to %q and %q\nwant       %q and %q", changed.Body, changed.BodyHTML, tc.words, tc.shown)
			}
		})
	}
}

// Markup nobody can keep is refused by its own name, and what it says is held to
// the bound its words have. Words sent beside markup that says something else
// are refused too: kept, one of the two would be a text nobody was shown.
func TestAFormattedTextThatCouldNotBeKeptIsRefused(t *testing.T) {
	f := newTemplating(t)

	for name, refused := range map[string]struct {
		sent  command.ResponseTemplateCommand
		field string
	}{
		"nothing in it": {command.ResponseTemplateCommand{BodyHTML: ptr(`<p><br></p>`)}, "body"},
		"neither":       {command.ResponseTemplateCommand{BodyHTML: ptr("")}, "body"},
		"longer than any once it is written": {command.ResponseTemplateCommand{BodyHTML: ptr(strings.Repeat(
			`<p><a href="https://example.com/?`+strings.Repeat("&", 1900)+`">a</a></p>`, 100))}, "bodyHtml"},
		"longer than any": {command.ResponseTemplateCommand{BodyHTML: ptr("a" + strings.Repeat("<b></b>", model.MaxMarkupLength/7+1))}, "bodyHtml"},
		"too many words": {command.ResponseTemplateCommand{
			BodyHTML: ptr("<b>" + strings.Repeat("a", model.MaxTemplateBodyLength+1) + "</b>")}, "body"},
		"words of another": {command.ResponseTemplateCommand{Body: ptr("Bye"), BodyHTML: ptr("<b>Hello</b>")}, "bodyHtml"},
	} {
		t.Run(name, func(t *testing.T) {
			refused.sent.Name = ptr("x")

			_, err := f.templates.Create(context.Background(), refused.sent)
			if detail, ok := apperror.Detail(err); !ok || strings.Join(detail.Fields, ",") != refused.field {
				t.Errorf("the text was answered %v; want %s refused", err, refused.field)
			}
		})
	}
}

// A formatted template's placeholders are filled in both of what it says, and
// what they are filled with is never markup: a ticket's title is its customer's.
func TestAFormattedTemplateIsFilledAsWords(t *testing.T) {
	f := newTemplating(t)
	f.make(t, command.ResponseTemplateCommand{Name: ptr("Thanks"),
		BodyHTML: ptr(`<p>About <b>&lt;QBD_TICKET_Title&gt;</b>:</p><p>it is &lt;QBD_TICKET_State&gt;.</p>`)})

	ticket := f.open(t, f.agent, f.desk, "<script>alert(1)</script>")

	offered, err := f.templates.ForTicket(context.Background(), f.agent, ticket.ID)
	if err != nil || len(offered) != 1 {
		t.Fatalf("the ticket is offered %v, %v", offered, err)
	}

	const words, shown = "About <script>alert(1)</script>:\n\nit is new.",
		`<p>About <strong>&lt;script&gt;alert(1)&lt;/script&gt;</strong>:</p><p>it is new.</p>`

	if offered[0].Body != words || offered[0].BodyHTML != shown {
		t.Errorf("filled as %q and %q\nwant      %q and %q", offered[0].Body, offered[0].BodyHTML, words, shown)
	}
}
