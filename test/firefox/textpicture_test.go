//go:build firefox

package firefox

import (
	"regexp"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/harness"
	"github.com/dennis-dko/qubitdesk/test/markuptest"
)

// A picture comes into a text in Firefox as it does in Chrome, though each of the two says
// in its own way what stands where something is let go and what a press on a picture selects:
// it stands between the words it is let go between, has a menu where it is pressed, and is
// sent with the article, beside a file no text can show.
func TestAPictureIsPutIntoATextInFirefox(t *testing.T) {
	const (
		field = "#form-article text-editor"
		menu  = field + " .text-menu"
	)

	app := harness.Start(t)
	b := openBrowser(t)

	b.goTo(app.BaseURL())
	signIn(t, b)
	b.goTo(app.BaseURL())
	settleGreeting(b)
	b.eval(`(() => {
		api('/queues').then(({ items }) => api('/tickets', { method: 'POST', body: JSON.stringify({ title: 'The cable is loose', body: 'It wobbles.',
			queueId: items.find((queue) => queue.name === 'Service Desk').id }) })).then(() => { location.hash = '#tickets/1'; });
		return true;
	})()`)
	b.waitFor(`document.querySelector('`+field+`')?.checkVisibility() === true`, "the ticket never opened where its next article is written")

	b.click(field + " .text-surface")
	b.typeText("Look here")

	// bring has the field take files in, as an event of a clipboard of the page's own hands
	// them over: the machine's is somebody's. Firefox gives such an event another one, which
	// is empty.
	bring := func(event string) {
		t.Helper()
		b.eval(`(async () => {
			const editor = document.querySelector('` + field + `');
			const words = editor.surface.querySelector('p').firstChild;
			const spot = document.createRange();
			const picture = await new Promise((made) => Object.assign(document.createElement('canvas'), { width: 60, height: 40 }).toBlob(made));
			const data = new DataTransfer();

			for (const file of [new File([picture], 'plug.png'), new File(['all is well'], 'words.txt')]) data.items.add(file);
			spot.setStart(words, 4);

			const { left: clientX, top, height } = spot.getBoundingClientRect();
			const said = { bubbles: true, cancelable: true, clipboardData: data, dataTransfer: data, clientX, clientY: top + height / 2 };

			editor.surface.dispatchEvent(` + event + `);
			await editor.reading;

			return true;
		})()`)
	}

	holds := func(what, want string) {
		t.Helper()

		var held struct {
			Text  string `json:"text"`
			Sound bool   `json:"sound"`
		}

		b.evalJSON(markuptest.EditorHolds(field), &held)

		if got := regexp.MustCompile(`picture-[0-9a-z]+@qubitdesk`).ReplaceAllString(held.Text, "new"); got != want || !held.Sound {
			t.Errorf("%s the field holds %q, in shape: %t, want %q", what, got, held.Sound, want)
		}
	}

	// choose presses an entry of the picture's menu, by the key of its words: the page
	// speaks the language of the machine it is opened on.
	choose := func(entry string) {
		t.Helper()
		b.click(field + " img")
		b.waitFor(`document.querySelector('`+menu+`').matches(':popover-open')`, "a press on the picture opened no menu")
		b.eval(`(() => { for (const each of document.querySelectorAll('` + menu + ` > button')) each.toggleAttribute('data-meant', each.textContent.startsWith(t('editor.` + entry + `', '?'))); return true; })()`)
		b.click(menu + " > [data-meant]")
	}

	bring(`new DragEvent('drop', said)`)
	holds("let go between two words,", `<p>Look<img src="cid:new" alt="plug.png">| here</p>`)

	choose("wrappedRight")
	holds("wrapped,", `<p>Look[<img src="cid:new" alt="plug.png" class="align-right">] here</p>`)

	choose("width")
	b.typeText("45")
	b.pressKey(markuptest.Press{Key: "Enter"})
	holds("drawn smaller,", `<p>Look[<img src="cid:new" alt="plug.png" width="45" class="align-right">] here</p>`)

	b.pressKey(markuptest.Press{Key: "ArrowRight"})
	bring(`Object.defineProperty(new ClipboardEvent('paste', said), 'clipboardData', { value: data })`)
	holds("with another one pasted,", `<p>Look<img src="cid:new" alt="plug.png" width="45" class="align-right"><img src="cid:new" alt="plug.png">| here</p>`)

	b.click(`#form-article button[type="submit"]`)
	b.waitFor(`document.querySelectorAll('#ticket-articles .prose img').length === 2 && [...document.querySelectorAll('#ticket-articles .prose img')].every((picture) => picture.naturalWidth)`,
		"the article never came with its pictures")

	said := b.evalString(`[...document.querySelectorAll('#ticket-articles .prose img')].map((picture) => [picture.alt, picture.naturalWidth,
		Math.round(picture.getBoundingClientRect().width), getComputedStyle(picture).float].join(' ')).concat([...document.querySelectorAll('#ticket-articles .file-mark')]
		.map((mark) => mark.firstElementChild.textContent.trim())).join(', ')`)

	if want := "plug.png 60 45 right, plug.png 60 60 none, words.txt 1 kB, words.txt 1 kB"; said != want {
		t.Errorf("the article shows %q, want %q", said, want)
	}
}
