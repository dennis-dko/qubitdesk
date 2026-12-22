package service_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// What a step writes into a ticket is kept as it was formatted beside what it says,
// as every text somebody formats is: written anew, and none of it where it says no
// more than its words.
func TestWhatAStepWritesIsKeptAsItWasFormatted(t *testing.T) {
	f := newMacroFixture(t)

	for name, tc := range map[string]struct {
		sent, kept []string
	}{
		"markup": {
			[]string{"bodyHtml", `<p onclick="x()">Call <b>today</b></p>`},
			[]string{"body", "Call today", "bodyHtml", "<p>Call <strong>today</strong></p>"},
		},
		"markup beside its words": {
			[]string{"body", " Call  today ", "bodyHtml", "<p>Call <b>today</b></p>"},
			[]string{"body", "Call today", "bodyHtml", "<p>Call <strong>today</strong></p>"},
		},
		"markup that formats nothing": {
			[]string{"bodyHtml", "<p>Call</p><p>today</p>"},
			[]string{"body", "Call\n\ntoday"},
		},
		"words alone":               {[]string{"body", "Call today"}, []string{"body", "Call today"}},
		"words with an empty other": {[]string{"body", "Call today", "bodyHtml", " "}, []string{"body", "Call today"}},
	} {
		t.Run(name, func(t *testing.T) {
			made, err := f.macros.Create(context.Background(), command.MacroCommand{
				Name:    ptr(name),
				Actions: &[]command.MacroActionCommand{step(model.ActionArticleCreate, append(tc.sent, "channel", "note")...)},
			})
			if err != nil {
				t.Fatal(err)
			}

			want := step(model.ActionArticleCreate, append(tc.kept, "channel", "note")...).Parameters
			if got := made.Actions[0].Parameters; fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("the step is kept with %q, want %q", got, want)
			}
		})
	}
}

// A text a step could not write is refused by the name it was sent under, and a step
// that writes none takes no markup.
func TestATextAStepCouldNotWriteIsRefused(t *testing.T) {
	f := newMacroFixture(t)
	long := strings.Repeat("a", model.MaxMacroTextLength+1)

	for name, refused := range map[string]struct {
		sent      command.MacroActionCommand
		parameter string
	}{
		"words of another text":    {step(model.ActionArticleCreate, "channel", "note", "body", "Later", "bodyHtml", "<b>Today</b>"), "bodyHtml"},
		"too many words":           {step(model.ActionArticleCreate, "channel", "note", "body", long), "body"},
		"too many formatted words": {step(model.ActionArticleCreate, "channel", "note", "bodyHtml", "<b>"+long+"</b>"), "body"},
		"markup that says nothing": {step(model.ActionArticleCreate, "channel", "note", "bodyHtml", "<p><br></p>"), "body"},
		"a value of no name":       {step(model.ActionTitleSet, "title", "Today", "", "<b>Today</b>"), ""},
		"a formatted title":        {step(model.ActionTitleSet, "title", "Today", "titleHtml", "<b>Today</b>"), "titleHtml"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.macros.Create(context.Background(), command.MacroCommand{Name: ptr(name), Actions: &[]command.MacroActionCommand{refused.sent}})

			detail, ok := apperror.Detail(err)
			if !ok || detail.Code != "macroStepInvalid" || len(detail.Values) != 2 || detail.Values[1] != refused.parameter {
				t.Errorf("the macro was answered %v; want its step refused for %s", err, refused.parameter)
			}
		})
	}
}

// What a job writes into the tickets it finds is formatted as its step is, and says
// what the markup says where an older version read other words out of it.
func TestAJobWritesAnArticleAsItsStepIsFormatted(t *testing.T) {
	ctx := context.Background()
	f := newAutomationFixture(t)

	ticket := f.open(t, f.admin, f.desk, "Printer")
	call := f.macro(t, "Call", true, model.MacroAction{Type: model.ActionArticleCreate, Parameters: map[string]string{
		"channel": "note", "body": "Call - today", "bodyHtml": "<p>Call <strong>today</strong></p>",
	}})

	run, err := f.automation.Run(ctx, f.job(t, queuesIn(f.desk.ID), call), model.RunManual)
	if err != nil || run.Changed != 1 {
		t.Fatalf("the run reads %+v, %v; want the ticket taken through", run, err)
	}

	articles, err := f.tickets.Articles(ctx, f.admin, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	if last := articles[len(articles)-1]; last.Body != "Call today" || last.BodyHTML != "<p>Call <strong>today</strong></p>" {
		t.Errorf("the job wrote %q, formatted %q; want it as its step is", last.Body, last.BodyHTML)
	}
}
