//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// Every field is drawn as the fields beside it. A text box of several lines was
// drawn by the browser alone - every one of them, in a typewriter face on a grey
// box beside the rounded fields - because the rule that draws the fields named
// inputs and selects; and fieldsets no rule named kept the browser's grooved
// frame, round a change's fields among them. A fieldset is framed by the
// interface's line or by nothing, never by the browser's groove.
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
