//go:build browser

package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// Every field is drawn as the fields beside it. A text box of several lines was
// drawn by the browser alone - every one of them, in a typewriter face on a grey
// box beside the rounded fields - because the rule that draws the fields named
// inputs and selects; and fieldsets no rule named kept the browser's grooved
// frame, round a change's fields among them. A fieldset is framed by the
// interface's line or by nothing, never by the browser's groove. A list of which
// several can be chosen has the corners of a text box of several lines, or the ends
// of a field of one line cut into its first option and its last.
func TestEveryFieldIsDrawnAsTheFieldsBesideIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var wrong []string

	p.run("compare every text box, icon and group with the fields", chromedp.Evaluate(`(() => {
		const input = document.querySelector('.grid > label > input[type="text"]');
		const field = getComputedStyle(input);
		const wrong = [];

		// The box a formatted text's HTML is written in stands in the frame of its field.
		for (const box of document.querySelectorAll('textarea:not(.text-source), text-editor, icon-field')) {
			const drawn = getComputedStyle(box);

			// A form's JSON in its expert mode is code, read in a fixed-width face so
			// that its indentation lines up; it is drawn as a field in every other way.
			const compared = box.classList.contains('expert-json')
				? ['backgroundColor', 'borderTopColor', 'borderTopStyle']
				: ['fontFamily', 'backgroundColor', 'borderTopColor', 'borderTopStyle'];

			for (const property of compared) {
				if (drawn[property] !== field[property]) {
					wrong.push('the ' + box.localName + ' ' + (box.name || box.id) + ' has ' + property + ' ' + drawn[property] +
						' where a field has ' + field[property]);
				}
			}
		}

		const lines = getComputedStyle(document.querySelector('textarea:not(.text-source)')).borderTopLeftRadius;
		const several = [...document.querySelectorAll('select[multiple]')];
		if (!several.length) wrong.push('no list of which several can be chosen is there to look at');

		for (const list of several) {
			const { borderTopLeftRadius, paddingTop } = getComputedStyle(list);
			if (borderTopLeftRadius !== lines || parseFloat(paddingTop) < 8) {
				wrong.push('the list ' + list.name + ' has corners of ' + borderTopLeftRadius + ' and its first option ' + paddingTop + ' below them, where a text box has corners of ' + lines);
			}
		}

		// An icon's drawing starts where the words of the fields beside it do.
		const inset = (element) => parseFloat(getComputedStyle(element).paddingInlineStart);
		for (const face of document.querySelectorAll('.icon-face')) {
			const start = inset(face.parentElement) + inset(face);
			if (start !== inset(input)) {
				wrong.push('the icon-field of ' + face.closest('form').getAttribute('id') + ' starts ' + start + 'px in where a field starts ' + inset(input) + 'px in');
			}
		}

		// Switched off it is dimmed as much as they are: once, and not again by the button in it.
		const icon = document.querySelector('icon-field');
		const opacity = (element) => Number(getComputedStyle(element).opacity);
		icon.disabled = input.disabled = true;
		const dimmed = opacity(icon) * opacity(icon.querySelector('.icon-face'));
		if (dimmed !== opacity(input)) {
			wrong.push('switched off, an icon-field is drawn at ' + dimmed + ' where a field is at ' + opacity(input));
		}
		icon.disabled = input.disabled = false;

		for (const set of document.querySelectorAll('fieldset')) {
			const frame = getComputedStyle(set).borderTopStyle;
			if (frame !== 'none' && frame !== 'solid') {
				wrong.push((set.id || set.className) + " keeps the browser's " + frame + ' frame');
			}
		}

		return wrong;
	})()`, &wrong))

	for _, w := range wrong {
		t.Error(w)
	}
}

// A field that has to be filled in has a star right behind its name, for as long as it has to be
// and in every form but the sign-in, which asks for nothing else. The star moves nothing, on a
// desktop and on a telephone, and is not part of what the field is called to whoever listens: the
// field says itself that it is required.
func TestAFieldThatHasToBeFilledInHasAStarBehindItsName(t *testing.T) {
	t.Parallel()

	p := open(t)

	// How many names have a star, and those that have one or lack one against what they ask for.
	const starred = `(() => {
		const star = (label) => getComputedStyle(label, '::after').content.startsWith('"*"');
		const needed = (label) => !label.closest('.login-fields') && Boolean(label.querySelector(':required, [required]'));
		const labels = [...document.querySelectorAll('form label')];

		return JSON.stringify({ stars: labels.filter(star).length, wrong: labels.filter((label) => star(label) !== needed(label))
			.map((label) => label.closest('form').getAttribute('id') + ': ' + leadingText(label).trim()) });
	})()`

	expect := func(when string, atLeast int) {
		t.Helper()

		var read struct {
			Stars int      `json:"stars"`
			Wrong []string `json:"wrong"`
		}

		p.evalJSON(starred, &read)

		if read.Stars < atLeast || len(read.Wrong) > 0 {
			t.Errorf("%s %d names have a star, want %d at least; wrong are %q", when, read.Stars, atLeast, read.Wrong)
		}
	}

	expect("before a sign-in,", 40)

	if asks := p.count("#form-login :required"); asks == 0 {
		t.Error("the sign-in asks for nothing, so it says nothing about a star")
	}

	p.readyAdmin()
	p.beginATicket()
	expect("over the form for a ticket,", 40)

	const title = `document.querySelector('#form-ticket').elements.title`

	p.run("a title nobody has to give", chromedp.Evaluate(title+`.required = false`, nil))
	expect("once a title is no longer needed,", 40)
	p.run("and one somebody has to", chromedp.Evaluate(title+`.required = true`, nil))

	for _, width := range []int64{1440, 360} {
		p.run("a window", chromedp.EmulateViewport(width, 900))
		p.drawn()

		var moved []string

		p.evalJSON(`(() => {
			const labels = [...document.querySelectorAll('#form-ticket label:has(:required, [required])')].filter((label) => label.checkVisibility());
			const boxes = () => labels.map((label) => {
				const { left, top, width, height } = label.lastElementChild.getBoundingClientRect();
				return leadingText(label).trim() + ' ' + [left, top, width, height].map(Math.round).join();
			});
			const starred = boxes();
			const fields = labels.map((label) => label.querySelector(':required, [required]'));

			// Where the star starts is where the words end, but for the gap between the two.
			const away = labels.filter((label) => {
				const words = document.createRange();
				words.selectNodeContents(label.firstChild);
				return Math.abs(parseFloat(getComputedStyle(label).gridTemplateColumns) - words.getBoundingClientRect().width) > 1;
			}).map((label) => leadingText(label).trim() + ' has it standing away');

			for (const field of fields) field.required = false;
			const bare = boxes();
			for (const field of fields) field.required = true;

			return JSON.stringify(starred.length < 3 ? ['only ' + starred] : [...away, ...starred.filter((box, i) => box !== bare[i])]);
		})()`, &moved)

		if len(moved) > 0 {
			t.Errorf("at %d pixels the star is out of place, or has moved %q", width, moved)
		}
	}

	if name := p.calledToWhoeverListens(title); name != "Title" {
		t.Errorf("the title is called %q to whoever listens, want Title", name)
	}
}

// calledToWhoeverListens is a field's name as the browser hands it to a screen reader.
func (p *page) calledToWhoeverListens(field string) string {
	p.t.Helper()

	var name string

	p.run("ask what a field is called", chromedp.ActionFunc(func(ctx context.Context) error {
		object, _, err := runtime.Evaluate(field).Do(ctx)
		if err != nil {
			return err
		}

		nodes, err := accessibility.GetPartialAXTree().WithObjectID(object.ObjectID).WithFetchRelatives(false).Do(ctx)
		if err != nil {
			return err
		}

		if len(nodes) != 1 || nodes[0].Name == nil {
			return fmt.Errorf("%d nodes stand for %s", len(nodes), field)
		}

		return json.Unmarshal(nodes[0].Name.Value, &name)
	}))

	return name
}

// A moment is one field: its day and its time stand side by side under one name, in a form's
// column and on a telephone, and each of the two is named for whoever listens, in the language
// the page is read in.
func TestADayAndItsTimeAreOneField(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It broke.' });`)

	expect := func(where, form string, want ...string) {
		t.Helper()

		for _, width := range []int64{1440, 901, 360} {
			p.run("a window", chromedp.EmulateViewport(width, 900))
			p.drawn()

			var got []string

			p.evalJSON(`JSON.stringify([...document.querySelectorAll('`+form+` .box-pair')].filter((pair) => pair.checkVisibility()).map((pair) => {
				const [day, time] = [pair.querySelector('.date-shown'), pair.querySelector('[type="time"]')];
				const beside = day.getBoundingClientRect().top === time.getBoundingClientRect().top;
				return [day, time].map((box) => box.getAttribute('aria-label')).join(' | ') + (beside ? '' : ', one over the other');
			}))`, &got)

			if !slices.Equal(got, want) {
				t.Errorf("%s at %d pixels the moments are %q, want %q", where, width, got, want)
			}
		}
	}

	p.goToAddress("tickets/new")
	p.waitShown("#ticket-fields .box-pair")
	expect("in the form for a ticket,", "#form-ticket", "Plan Begin | Plan Begin, time", "Plan End | Plan End, time")

	p.goToAddress("tickets/1/edit")
	p.waitForValue(`#form-ticket [name="id"]`)
	expect("in the form that corrects one,", "#form-ticket",
		"Pending until | Pending until, time", "Plan Begin | Plan Begin, time", "Plan End | Plan End, time")

	p.run("a desktop", chromedp.EmulateViewport(1440, 900))
	p.chooseLanguage("de")
	p.goToAddress("changes/new")
	p.waitShown("#form-change .box-pair")
	expect("in German, in the form for a change,", "#form-change", "Gewünscht für | Gewünscht für, Uhrzeit")

	p.makeThroughTheAPI(`const { id } = await send('/changes', { title: 'Replace the core switch' });
		await send('/changes/' + id + '/work-orders', { title: 'Rack the new one' });`)
	p.goToAddress("changes/1/1/edit")
	p.waitForValue(`#form-workorder [name="id"]`)
	expect("in the form of a work order,", "#form-workorder", "Geplanter Beginn | Geplanter Beginn, Uhrzeit", "Geplantes Ende | Geplantes Ende, Uhrzeit",
		"Tatsächlicher Beginn | Tatsächlicher Beginn, Uhrzeit", "Tatsächliches Ende | Tatsächliches Ende, Uhrzeit")
}

// A form on a screen of its own ends with what is done with it, at its right: giving it up, and
// last what sends it.
func TestAFormOnAScreenOfItsOwnEndsWithCancelAndWhatSendsIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/changes', { title: 'Replace the core switch' });`)

	for _, form := range []struct{ address, selector, want string }{
		{"tickets/new", "#form-ticket", "Cancel | Open the ticket (submit), 12 apart, 0 from the end"},
		{"assets/new", "#form-asset", "Cancel | Save (submit), 12 apart, 0 from the end"},
		{"faq/new", "#form-faq-article", "Cancel | Save (submit), 12 apart, 0 from the end"},
		{"organisations/new", "#form-organisation", "Cancel | Save (submit), 12 apart, 0 from the end"},
		{"contacts/new", "#form-contact", "Cancel | Save (submit), 12 apart, 0 from the end"},
		{"changes/new", "#form-change", "Cancel | Save (submit), 12 apart, 0 from the end"},
		{"changes/1/new", "#form-workorder", "Cancel | Save (submit), 12 apart, 0 from the end"},
	} {
		p.goToAddress(form.address)
		p.waitShown(form.selector)
		p.waitEvaluates("what "+form.address+" ends with", `(() => {
			const row = document.querySelector('`+form.selector+`').lastElementChild;
			const [first, last] = [...row.children].filter((button) => button.checkVisibility());
			const [one, other] = [first, last].map((button) => button.getBoundingClientRect());
			return first.textContent + ' | ' + last.textContent + ' (' + last.type + '), ' + Math.round(other.left - one.right) + ' apart, ' +
				Math.round(row.getBoundingClientRect().right - other.right) + ' from the end';
		})()`, form.want)
	}
}

// The boxes of a row stand on one line, a switch among them: at their foot, so that a name folding
// over two lines leaves them beside each other - but at their head where one of them is a box of
// several lines, beside which the others would hang, as a field of the installation's own may be.
func TestTheFieldsOfARowStandOnOneLine(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")

	// How many pairs of fields stand beside each other, and each of them whose boxes begin on
	// different lines, by how much. A switch is its own box.
	const askew = `(() => {
		const askew = [];
		let rows = 0;

		for (const grid of document.querySelectorAll('.view:not([hidden]) .form-grid')) {
			const fields = [...grid.querySelectorAll('label:not(.wide)')].filter((label) => label.closest('.form-grid') === grid && label.checkVisibility())
				.map((label) => {
					const control = label.matches('.switch') ? label : [...label.querySelectorAll('input, select, textarea')].find((field) => field.checkVisibility());
					const { top, height } = control.getBoundingClientRect();

					return { label, box: label.getBoundingClientRect(), line: top + Math.min(height, 48) / 2 };
				});

			for (const [i, one] of fields.entries()) {
				for (const other of fields.slice(i + 1)) {
					if (Math.min(one.box.bottom, other.box.bottom) - Math.max(one.box.top, other.box.top) < 10) continue;

					const out = Math.round(one.line - other.line);
					rows += 1;
					if (Math.abs(out) > 1) askew.push([one, other].map(({ label }) => label.textContent.trim().slice(0, 20)).join(' and ') + ' ' + out + ' pixels apart');
				}
			}
		}

		return { rows, askew };
	})()`

	addresses := map[string]string{"contact": "contacts/new", "organisation": "organisations/new", "ticket": "tickets/new", "faq-article": "faq/new"}

	standInARow := func(when string, forms ...string) {
		t.Helper()

		for _, width := range []int64{1600, 1000} {
			p.run("a window", chromedp.EmulateViewport(width, 1000))

			for _, form := range forms {
				p.goToAddress(addresses[form])
				p.waitShown("#form-" + form)
				p.drawn()

				var stands struct {
					Rows  int      `json:"rows"`
					Askew []string `json:"askew"`
				}

				p.run("how the rows stand", chromedp.Evaluate(askew, &stands))

				if stands.Rows == 0 {
					t.Errorf("in a window %d pixels wide no two fields of the %s form stand beside each other%s", width, form, when)
				}

				for _, pair := range stands.Askew {
					t.Errorf("in a window %d pixels wide the %s form has %s%s", width, form, pair, when)
				}
			}
		}
	}

	standInARow("", "contact", "organisation", "ticket", "faq-article")

	p.makeThroughTheAPI(`await send('/dynamic-fields', { name: 'Languages', label: 'Languages', object: 'contact', type: 'multiselect',
		options: ['German', 'Danish', 'Polish'].map((label) => ({ key: label.toLowerCase(), label })) });`)
	p.reload()
	p.goToAddress(addresses["contact"])
	p.waitForText("#contact-fields", "Languages")
	standInARow(" with a field of several options of its own", "contact")
}
