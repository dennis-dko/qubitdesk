//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A field the browser refuses is refused in the screen's language.
//
// The forms state their rules in the markup - a required field, a number between
// two bounds, a label of at most so many characters - and the browser holds a form
// to them before anything is sent, in its own words: on a German screen in an
// English browser, "Value must be less than or equal to 3650." and "Please fill
// out this field." The words are the application's now, in the screen's language;
// decided on 2026-10-17.
//
// A refusal of its own makes a field invalid until it is taken back, so a value
// the script puts in afterwards - which raises no input event - must not meet the
// old refusal.
func TestABrowserRefusalSpeaksTheScreensLanguage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.chooseLanguage("de")

	p.showView("settings")
	p.showTabOf("#form-token")
	p.waitShown("#form-token")

	const (
		label = `#form-token input[name="name"]`
		days  = `#form-token input[name="expiresInDays"]`
	)

	p.run("label the token", chromedp.SetValue(label, "a token", chromedp.ByQuery))

	for _, attempt := range []struct{ value, want string }{
		{"4000", "Höchstens 3650."},
		{"-1", "Mindestens 0."},
	} {
		var said string

		p.run("ask for "+attempt.value+" days",
			chromedp.SetValue(days, attempt.value, chromedp.ByQuery),
			p.click(`#form-token button[type="submit"]`),
			chromedp.Evaluate(`document.querySelector('`+days+`').validationMessage`, &said))

		if said != attempt.want {
			t.Errorf("%q days is refused with %q, where the German screen would say %q",
				attempt.value, said, attempt.want)
		}
	}

	var said string

	// Emptied by hand rather than with chromedp's SetValue, which drops an empty
	// argument and so writes "undefined" into a text field - measured. A number
	// field sanitises that back to nothing, which is how the same call emptied the
	// hours this case used to ask about.
	p.run("leave the label out",
		chromedp.SetValue(days, "30", chromedp.ByQuery),
		chromedp.Evaluate(`(() => {
			const field = document.querySelector('`+label+`');
			field.value = '';
			field.dispatchEvent(new Event('input', { bubbles: true }));
		})()`, nil),
		p.click(`#form-token button[type="submit"]`),
		chromedp.Evaluate(`document.querySelector('`+label+`').validationMessage`, &said))

	if want := "Bitte fülle dieses Feld aus."; said != want {
		t.Errorf("a token without a label is refused with %q, where the German screen would say %q",
			said, want)
	}

	// Assigned the way the script fills a form, which raises no event at all -
	// chromedp's SetValue raises input and change, and would take the old refusal
	// back by the ordinary road.
	p.run("put a good label in from the script and make the token",
		chromedp.Evaluate(`document.querySelector('`+label+`').value = 'filled-in-by-script'`, nil),
		p.click(`#form-token button[type="submit"]`))

	p.waitForText("#table-tokens tbody", "filled-in-by-script")
}

// A time alone says of no day that it is that one's, and was dropped without a word. So its day is
// asked for as soon as there is one, wherever a moment is written: in a field of the form, in one
// the installation added and in an attribute of an asset. A day that is taken away takes its time
// with it. A form that held a moment asks for none once it holds none, and what is no longer on
// screen holds nothing back - the start of a plan goes with the work orders it was for.
func TestATimeIsAskedForItsDay(t *testing.T) {
	t.Parallel()

	const (
		form    = `[...document.querySelectorAll('main form')].find((form) => form.checkVisibility() && !form.matches('.list-narrow'))`
		missing = `[...` + form + `.elements].filter((field) => field.willValidate && !field.validity.valid && !field.matches('.date-native'))
			.map((field) => (field.checkVisibility() ? '' : 'out of sight: ') + (field.getAttribute('aria-label') ?? leadingText(field.closest('label')).trim())).join(', ')`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(twoChanges + `
		const hardware = (await api('/general-catalog?class=ITSM::ConfigItem::Class')).items.find((entry) => entry.name === 'hardware');
		await send('/cmdb/classes/' + hardware.id + '/definitions', { attributes: [
			{ key: 'LastSeen', name: 'Last seen', type: 'DateTime', countMin: 0, countDefault: 1, countMax: 1 }] });
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It broke.', fields: { PlanBegin: ['2031-03-04T08:00:00Z'] } });`)

	say := func(what, name, value string) {
		t.Helper()

		p.run("say "+what, chromedp.Evaluate(`((box) => {
			box.value = '`+value+`';
			for (const event of ['input', 'change', 'blur']) box.dispatchEvent(new Event(event, { bubbles: event !== 'blur' }));
		})([...`+form+`.elements].find((field) => field.getAttribute('aria-label') === '`+name+`'))`, nil))
	}

	// What the form asks for, and the time that stands beside a day.
	andTheTime := func(name string) string {
		return missing + ` + ' | ' + ` + form + `.querySelector('[aria-label="` + name + `, time"]').value`
	}

	for _, moment := range []struct {
		name, needs, withATime string
		begin                  func()
	}{
		{"Requested for", "Title", "Title, Requested for", func() {
			p.goToAddress("changes/1/edit")
			p.waitForValue(`#form-change [name="requestedTime"]`)
			p.goToAddress("changes/new")
		}},
		{"Plan Begin", "Title, Text", "Title, Plan Begin, Text", func() {
			p.goToAddress("tickets/1/edit")
			p.waitForValue(`#form-ticket [name="dynamic.PlanBegin.time"]`)
			p.goToAddress("tickets/new")
		}},
		{"Last seen", "Name, Deployment state, Incident state", "Name, Deployment state, Incident state, Last seen",
			func() { p.beginAnAsset("Hardware") }},
	} {
		moment.begin()
		p.waitEvaluates("what the form for "+moment.name+" asks for", missing, moment.needs)
		say("a time", moment.name+", time", "08:00")
		p.waitEvaluates("what it asks for with a time", missing, moment.withATime)
		say("no day yet", moment.name, "")
		p.waitEvaluates("what it asks for once the day was passed by", andTheTime(moment.name), moment.withATime+" | 08:00")
		say("no time", moment.name+", time", "")
		p.waitEvaluates("what it asks for with neither", missing, moment.needs)
		say("a time again", moment.name+", time", "08:00")
		p.waitEvaluates("what it asks for with a time again", missing, moment.withATime)
		say("its day", moment.name, "03/04/2031")
		p.waitEvaluates("what it asks for with its day", missing, moment.needs)
		say("no day", moment.name, "")
		p.waitEvaluates("what it asks for without a day, and the time left beside it", andTheTime(moment.name), moment.needs+" | ")
	}

	p.goToAddress("changes/1/new")
	p.waitForText("#workorder-form-title", "Add a work order")
	say("when it starts", "Planned start", "03/04/2031")
	say("at which time", "Planned start, time", "08:00")
	p.waitEvaluates("what a plan with a start asks for", missing, "Title, Planned end")
	say("no day", "Planned start", "")
	p.waitEvaluates("what it asks for once that is taken away", missing, "Title")

	p.goToAddress("changes/1/copy")
	p.waitEvaluates("what one like another asks for", missing, "")
	say("when to begin", "Planned start, time", "08:00")
	p.run("send it", p.click("#change-submit"))
	p.waitEvaluates("where it is held back", `document.activeElement.getAttribute('aria-label') + ': ' + document.activeElement.validationMessage`,
		"Planned start: Please fill in this field.")
	p.run("do without the work orders", p.click(`#form-change .switch-track`), p.click("#change-submit"))
	p.waitForText("#toast", "Change added")
}
