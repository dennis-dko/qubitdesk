//go:build browser

package browser

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A macro is written as JSON in its form's expert mode: opening it writes what
// the fields hold; JSON that cannot be read keeps it open and says so; JSON
// that can is what the fields show once it is closed, and what is saved where
// it is sent from the JSON; and a step the server does not know is refused as
// it would be from the fields.
func TestAMacroIsWrittenAsJSONInItsFormsExpertMode(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const area = `#form-macro [data-expert-json]`

	write := func(text string) chromedp.Action {
		literal, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}

		return chromedp.Evaluate(`(() => {
			const area = document.querySelector('`+area+`');
			area.value = `+string(literal)+`;
			area.dispatchEvent(new Event('input', { bubbles: true }));
		})()`, nil)
	}

	expert := func() bool {
		var open bool

		p.evalJSON(`JSON.stringify(document.querySelector('#form-macro').classList.contains('expert'))`, &open)

		return open
	}

	p.run("open the automation", p.openScreen("automation"), p.startCreating("macro"))
	p.run("name it in the fields", chromedp.SetValue(`#form-macro [name="name"]`, "Retitle", chromedp.ByQuery))
	p.run("open the JSON", p.click(`#form-macro [data-expert]`))

	var written struct {
		Name     string `json:"name"`
		Validity string `json:"validity"`
	}

	p.evalJSON(`document.querySelector('`+area+`').value`, &written)

	if !expert() || written.Name != "Retitle" || written.Validity != "valid" {
		t.Fatalf("the expert mode opened %v with %+v; want the name the fields hold", expert(), written)
	}

	p.run("write what cannot be read", write("{"), p.click(`#form-macro [data-expert]`))
	p.waitForText("#toast", "The JSON cannot be read")

	if !expert() {
		t.Error("JSON that cannot be read was left for the fields; want the expert mode kept open")
	}

	p.run("write a step", write(`{"name": "Retitle", "description": "From the JSON", "valid": true,
		"actions": [{"type": "TitleSet", "parameters": {"title": "Checked"}}]}`),
		p.click(`#form-macro [data-expert]`))

	var steps int

	p.evalJSON(`JSON.stringify(document.querySelectorAll('#macro-steps > li').length)`, &steps)

	if expert() || p.value(`#form-macro [name="description"]`) != "From the JSON" || steps != 1 {
		t.Errorf("closing the JSON left the expert mode %v, the description %q and %d steps; want the fields "+
			"showing what was written", expert(), p.value(`#form-macro [name="description"]`), steps)
	}

	p.run("send it from the JSON", p.click(`#form-macro [data-expert]`),
		write(`{"name": "Retitle", "description": "Saved from the JSON", "valid": true,
			"actions": [{"type": "TitleSet", "parameters": {"title": "Checked"}}]}`),
		p.click("#macro-submit"))
	p.waitForText("#table-macro tbody", "Retitle")

	var saved struct {
		Description string `json:"description"`
		Steps       []struct {
			Type string `json:"type"`
		} `json:"actions"`
	}

	p.awaitJSON(`api('/macros').then((list) => list.items.find((macro) => macro.name === 'Retitle'))`, &saved)

	if saved.Description != "Saved from the JSON" || len(saved.Steps) != 1 || saved.Steps[0].Type != "TitleSet" {
		t.Errorf("the server keeps the macro as %+v; want what the JSON said", saved)
	}

	p.run("send a step there is not", p.startCreating("macro"), p.click(`#form-macro [data-expert]`),
		write(`{"name": "Nonsense", "valid": true, "actions": [{"type": "Nonsense", "parameters": {}}]}`),
		p.click("#macro-submit"))
	p.waitEvaluates("the refusal", `String(document.querySelector('#toast [data-kind="error"]') !== null)`, "true")

	var made bool

	p.awaitJSON(`api('/macros').then((list) => list.items.some((macro) => macro.name === 'Nonsense'))`, &made)

	if made {
		t.Error("a macro with a step the server does not know was kept")
	}
}

// A text somebody formats is written in the JSON as it is sent, its markup under its
// name and Html: what the fields hold stands there so, and what is written there is
// what they show once it is closed - a macro's step and a notification's message
// alike.
func TestAFormattedTextIsWrittenInTheExpertMode(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for _, form := range []struct{ view, kind, field, json string }{
		{"automation", "macro", `#macro-steps [data-parameter="body"]`,
			`written.actions = [{ type: 'ArticleCreate', parameters: { channel: 'note', bodyHtml: markup } }]`},
		{"communication", "notification", `#notification-messages [data-language="de"][data-part="body"]`,
			`written.messages = [{ language: 'de', subject: 'Neu', bodyHtml: markup }]`},
	} {
		area, button := `#form-`+form.kind+` [data-expert-json]`, `#form-`+form.kind+` [data-expert]`

		p.run("open the form's JSON", p.openScreen(form.view), p.startCreating(form.kind), p.click(button))
		p.run("write a formatted text", chromedp.Evaluate(`(() => {
			const area = document.querySelector('`+area+`');
			const markup = '<p>From <b>here</b></p>';
			const written = JSON.parse(area.value);
			`+form.json+`;
			area.value = JSON.stringify(written);
		})()`, nil), p.click(button))

		if got := p.markupIn(form.field); got != "<p>From <strong>here</strong></p>" {
			t.Errorf("the %s's field shows %q; want what the JSON said, as it was formatted", form.kind, got)
		}

		p.run("go on writing it, and open the JSON", writeFormatted(form.field, "<p><em>and on</em></p>"), p.click(button))

		if got := p.value(area); !strings.Contains(got, `"bodyHtml": "<p>`) || !strings.Contains(got, `<em>and on</em>`) {
			t.Errorf("the %s's JSON reads\n%s\nwant the text as the field holds it", form.kind, got)
		}

		p.run("leave the form", p.click(`#`+form.kind+`-cancel`))
		p.waitGone(`#form-` + form.kind)
	}
}

// Every other form with an expert mode writes its fields as its JSON and fills
// them back from what is written there: the jobs', the notifications' and the
// mail filters' as the macros'.
func TestEveryExpertModeWritesItsFieldsAndFillsThemBack(t *testing.T) {
	t.Parallel()

	for _, form := range []struct{ view, kind, id string }{
		{"automation", "job", "form-job"},
		{"communication", "notification", "form-notification"},
		{"communication", "mailfilter", "form-mailfilter"},
	} {
		t.Run(form.kind, func(t *testing.T) {
			t.Parallel()

			p := open(t)
			p.readyAdmin()

			area := `#` + form.id + ` [data-expert-json]`

			p.run("open the form", p.openScreen(form.view), p.startCreating(form.kind))
			p.run("name it in the fields",
				chromedp.SetValue(`#`+form.id+` [name="name"]`, "Written", chromedp.ByQuery),
				p.click(`#`+form.id+` [data-expert]`))

			var written struct {
				Name string `json:"name"`
			}

			p.evalJSON(`document.querySelector('`+area+`').value`, &written)

			if written.Name != "Written" {
				t.Errorf("the JSON names it %q; want what the fields hold", written.Name)
			}

			// Opened at its top, as a document is: setting a field's value puts its
			// caret at the end, and focusing it there scrolled a long one to its foot.
			var top struct {
				Caret  int `json:"caret"`
				Scroll int `json:"scroll"`
			}

			p.evalJSON(`(() => { const area = document.querySelector('`+area+`');
				return JSON.stringify({ caret: area.selectionStart, scroll: Math.round(area.scrollTop) }); })()`, &top)

			if top.Caret != 0 || top.Scroll != 0 {
				t.Errorf("the JSON opened with its caret at %d and scrolled %d down; want it at its top", top.Caret, top.Scroll)
			}

			p.run("rename it in the JSON", chromedp.Evaluate(`(() => {
				const area = document.querySelector('`+area+`');
				const written = JSON.parse(area.value);
				written.name = 'Renamed';
				area.value = JSON.stringify(written);
			})()`, nil), p.click(`#`+form.id+` [data-expert]`))

			if got := p.value(`#` + form.id + ` [name="name"]`); got != "Renamed" {
				t.Errorf("closing the JSON left the name %q; want what was written", got)
			}
		})
	}
}
