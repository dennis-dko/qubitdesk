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

	p.run("compare every text box and every group with the fields", chromedp.Evaluate(`(() => {
		const field = getComputedStyle(document.querySelector('.grid > label > input[type="text"]'));
		const wrong = [];

		// The box a formatted text's HTML is written in stands in the frame of its field.
		for (const box of document.querySelectorAll('textarea:not(.text-source), text-editor')) {
			const drawn = getComputedStyle(box);

			// A form's JSON in its expert mode is code, read in a fixed-width face so
			// that its indentation lines up; it is drawn as a field in every other way.
			const compared = box.classList.contains('expert-json')
				? ['backgroundColor', 'borderTopColor', 'borderTopStyle']
				: ['fontFamily', 'backgroundColor', 'borderTopColor', 'borderTopStyle'];

			for (const property of compared) {
				if (drawn[property] !== field[property]) {
					wrong.push('the text box ' + (box.name || box.id) + ' has ' + property + ' ' + drawn[property] +
						' where a field has ' + field[property]);
				}
			}
		}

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
