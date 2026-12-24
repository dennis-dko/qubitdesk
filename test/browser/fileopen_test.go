//go:build browser

package browser

import (
	"context"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// aTicketToLookAt opens "The cable is loose" for Carl Carter, who has the portal. With its
// second article came four pictures - one made of drawing commands, one that is none
// whatever its name says, and two made of points - a PDF, a text under a PDF's name and a
// log.
const aTicketToLookAt = `
	const carl = await send('/contacts', { name: 'Carl Carter', email: 'carl@example.com' });
	await api('/contacts/' + carl.id + '/portal-access', { method: 'PUT', body: JSON.stringify({ password: 'initial-password-1' }) });

	const points = (width, height) => {
		const canvas = Object.assign(document.createElement('canvas'), { width, height });
		canvas.getContext('2d').fillRect(0, 0, width, height);
		return canvas.toDataURL().split(',')[1];
	};
	const file = (filename, contentType, content) => ({ filename, contentType, content });
	const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
	const { id } = await send('/tickets', { title: 'The cable is loose', queueId: desk.id, body: 'It wobbles.', contactId: carl.id, customerVisible: true });

	await send('/tickets/' + id + '/articles', { channel: 'note', customerVisible: true, subject: 'To look at', body: 'See the files.', attachments: [
		file('front 10.png', 'image/png', points(30, 90)), file('front 2.png', 'image/png', points(80, 50)), file('damaged.jpg', 'image/jpeg', btoa('no picture')),
		file('cable.svg', 'image/svg+xml', btoa('<svg xmlns="http://www.w3.org/2000/svg" width="40" height="24"><path d="M4 12h32" stroke="black"/></svg>')),
		file('measured.pdf', 'application/pdf', btoa('%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 1 /Kids [3 0 R] >>\nendobj\n' +
			'3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF')),
		file('renamed.pdf', 'application/pdf', btoa('no PDF')), file('log.txt', 'text/plain', btoa('all is well')) ] });
`

// lookingAt says which picture is looked at, which of how many it is and what is drawn of
// it, or where the focus is where none is looked at.
const lookingAt = `(() => {
	const card = document.querySelector('.picture-card');
	if (!card) return 'none, on ' + document.activeElement.textContent;

	const drawn = card.querySelector('.picture-stage > :not(.spinner)');

	return [card.querySelector('h2').textContent, card.querySelector('.muted').textContent,
		drawn?.naturalWidth ? drawn.naturalWidth + ' by ' + drawn.naturalHeight : drawn?.textContent].join(' | ');
})()`

// pressTheFile presses a file's name in the article it came with.
func pressTheFile(name string) chromedp.Action {
	return chromedp.Click(`//*[contains(concat(" ", @class, " "), " conversation ")]//button[starts-with(normalize-space(), "`+name+`")]`, chromedp.BySearch, chromedp.NodeVisible)
}

// openTheTicketToLookAt signs an administrator in and opens the ticket aTicketToLookAt
// makes, with the card its files are on.
func (p *page) openTheTicketToLookAt() {
	p.t.Helper()

	p.readyAdmin()
	p.makeThroughTheAPI(aTicketToLookAt)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "To look at")
	p.run("open the article", p.click(`[data-article="2"] summary`))
}

// A file is told apart by the ending of its name, which is what the reader's computer goes
// by as well, and by the type it was sent under where that says nothing. Every kind has a
// drawing of its own.
func TestAFilesKindIsSaidByItsNameFirst(t *testing.T) {
	t.Parallel()

	p := open(t)

	for file, want := range map[string]string{
		"'report.PDF', 'application/octet-stream'": "pdf red",
		"'photo.jpg', 'application/pdf'":           "picture violet",
		"'plan', 'image/png'":                      "picture violet",
		"'backup.tar.gz', 'application/gzip'":      "archive yellow",
		"'offer.docx', 'application/zip'":          "words blue",
		"'notes.txt', 'text/plain'":                "words grey",
		"'costs.csv', 'text/plain'":                "table green",
		"'costs', 'text/csv'":                      "table green",
		"'talk.odp', ''":                           "slides orange",
		"'mail.eml', 'message/rfc822'":             "letter teal",
		"'message.wav', 'audio/wav'":               "sound teal",
		"'screen.mp4', 'video/mp4'":                "film violet",
		"'setup.exe', 'application/octet-stream'":  "other grey",
		"'.png', 'application/octet-stream'":       "picture violet",
	} {
		var got string

		p.run("tell "+file, chromedp.Evaluate(`(([filename, contentType]) => {
			const { kind, tone } = kindOfFile({ filename, contentType });
			return kind + ' ' + tone;
		})([`+file+`])`, &got))

		if got != want {
			t.Errorf("a file of %s is drawn as %q, want %q", file, got, want)
		}
	}

	var undrawn []string

	p.evalJSON(`JSON.stringify([...FILE_KINDS, { kind: 'other' }].map(({ kind }) => 'icon-file-' + kind).filter((id) => !document.querySelector('symbol#' + id)))`, &undrawn)

	if len(undrawn) > 0 {
		t.Errorf("these kinds have no drawing: %q", undrawn)
	}
}

// A press on a picture's name shows it over the page, among the other pictures of its
// article: with its name, and which of them it is, where the arrows beside it and those of
// the keyboard lead round and round. One the browser draws nothing from says so, and one
// made of drawing commands is drawn although the server hands it out as bytes alone. What
// is looked at is saved by a press on it or on the arrow in its heading, and shut with
// Escape, with its cross or by a press beside it, which gives the focus back to its name.
func TestAPictureOpensOverThePage(t *testing.T) {
	t.Parallel()

	const (
		next    = `.picture-card [data-step="1"]`
		cable   = "cable.svg | 1 of 4 | 40 by 24"
		damaged = "damaged.jpg | 2 of 4 | This picture cannot be shown here."
		front2  = "front 2.png | 3 of 4 | 80 by 50"
		front10 = "front 10.png | 4 of 4 | 30 by 90"
		shut    = "none, on front 2.png 1 kB"
	)

	p := open(t)
	p.openTheTicketToLookAt()
	saved := p.takeDownloads()

	beside := chromedp.MouseClickXY(4, 4)

	for _, step := range []struct {
		what string
		do   chromedp.Action
		want string
	}{
		{"a press on its name", pressTheFile("front 2.png"), front2},
		{"the arrow beside it", p.click(next), front10},
		{"the arrow beside the last", p.click(next), cable},
		{"the right arrow key", chromedp.KeyEvent(kb.ArrowRight), damaged},
		{"the left arrow key", chromedp.KeyEvent(kb.ArrowLeft), cable},
		{"the browser's own way back", chromedp.KeyEvent(kb.ArrowLeft, chromedp.KeyModifiers(input.ModifierAlt)), cable},
		{"the other arrow beside the first", p.click(`.picture-card [data-step="-1"]`), front10},
		{"Escape", chromedp.KeyEvent(kb.Escape), shut},
		{"a press on its name again", pressTheFile("front 2.png"), front2},
		{"a press beside it", beside, shut},
		{"a press on its name once more", pressTheFile("front 2.png"), front2},
		{"its cross", p.click(".picture-card [data-shut]"), shut},
		{"a press on the first", pressTheFile("cable.svg"), cable},
	} {
		p.run(step.what, step.do)
		p.waitEvaluates("what is looked at after "+step.what, lookingAt, step.want)
	}

	p.run("look at the next but one", p.click(next), p.click(next))
	p.waitEvaluates("what is looked at", lookingAt, front2)

	for how, press := range map[string]string{"the picture": ".picture-stage > img", "the arrow above it": ".picture-card [data-save]"} {
		p.run("a press on "+how, p.click(press))

		if name, _ := saved.next(".png"); name != "front 2.png" {
			t.Errorf("a press on %s saved %q, want the picture looked at", how, name)
		}
	}

	for range 7 {
		p.run("on to the next with Tab", chromedp.KeyEvent(kb.Tab))
	}

	p.waitEvaluates("whether the focus is still at the picture", `String(document.querySelector('.picture-card').contains(document.activeElement))`, "true")
	p.saveShot(t, "fileopen-picture.png")

	p.run("the session ends", chromedp.Evaluate(`doLogout(); true`, nil), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if left := p.count(".picture-overlay"); left != 0 {
		t.Error("after the sign-out the picture is still over the page")
	}
}

// keepWhatIsOpened remembers the windows the page opens, and what it asked for them.
const keepWhatIsOpened = `(() => {
	const open = window.open;
	window.opened = [];
	window.open = (...asked) => {
		const shown = open.apply(window, asked);
		window.opened.push({ shown, asked: asked.join(' ') });
		return shown;
	};
	return true;
})()`

// A press on a PDF's name shows it in a window of its own without a menu or an address,
// whose address ends on the name because that is what the browser calls it by, to whoever
// reads the ticket. The window goes with the account it was opened for.
func TestAPDFOpensInAWindowOfItsOwn(t *testing.T) {
	t.Parallel()

	const shows = `(() => {
		const { shown, asked } = window.opened.at(-1);
		if (shown.closed) return 'closed';
		return [asked.split(',')[0].trim(), decodeURIComponent(shown.location.pathname), shown.document.contentType, shown.menubar.visible || shown.locationbar.visible].join(' | ');
	})()`

	p := open(t)
	p.openTheTicketToLookAt()

	for _, reader := range []struct{ who, path string }{
		{"an agent", "/api/v1/tickets/1/attachments/5/measured.pdf"},
		{"the customer", "/api/v1/portal/tickets/1/attachments/5/measured.pdf"},
	} {
		if reader.who == "the customer" {
			p.enterThePortalAs("carl@example.com")
			p.goToAddress("portal/1")
			p.waitForText("#portal-conversation", "To look at")
			p.run("open the article", chromedp.Evaluate(`document.querySelector('#portal-thread [data-article="2"] details').open = true`, nil))
		}

		p.run("press the PDF", chromedp.Evaluate(keepWhatIsOpened, nil), pressTheFile("measured.pdf"))
		p.waitEvaluates("what the window shows "+reader.who, shows, "_blank popup | "+reader.path+" | application/pdf | false")
	}

	p.run("the session ends", chromedp.Evaluate(`doLogout(); true`, nil), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.waitEvaluates("whether the window went with it", shows, "closed")
}

// A PDF is saved instead where it cannot be shown: where it is none whatever its name says,
// where the browser keeps the window shut, and where it shows no PDF at all, as on a
// telephone. One that is refused is named with the reason, and no window is left behind.
func TestAPDFThatCannotBeShownIsSaved(t *testing.T) {
	t.Parallel()

	const left = `window.opened.map(({ shown }) => (!shown ? 'kept shut' : shown.closed ? 'closed' : 'open')).join(', ')`

	p := open(t)
	p.openTheTicketToLookAt()
	saved := p.takeDownloads()

	p.run("keep what is opened", chromedp.Evaluate(keepWhatIsOpened, nil))

	for _, step := range []struct{ what, first, file, left string }{
		{"a text under a PDF's name", `true`, "renamed.pdf", "closed"},
		{"a window kept shut", `(() => { const { open } = window; window.open = () => { window.opened.push({}); window.open = open; return null; }; return true; })()`, "measured.pdf", "closed, kept shut"},
		{"a browser that shows none", `Boolean(Object.defineProperty(navigator, 'pdfViewerEnabled', { value: false, configurable: true }))`, "measured.pdf", "closed, kept shut"},
	} {
		p.run(step.what, chromedp.Evaluate(step.first, nil), pressTheFile(step.file))

		if name, _ := saved.next(".pdf"); name != step.file {
			t.Errorf("%s: %q was saved, want %q", step.what, name, step.file)
		}

		p.waitEvaluates("the windows left after "+step.what, left, step.left)
	}

	p.run("a browser that shows them again", chromedp.Evaluate(`Boolean(Object.defineProperty(navigator, 'pdfViewerEnabled', { value: true, configurable: true }))`, nil))
	p.lose("/tickets/1")

	p.run("press what is gone", pressTheFile("measured.pdf"))
	p.waitForText("#toast", "measured.pdf: ticket with id 1 not found")
	p.waitEvaluates("the windows left after a refusal", left, "closed, kept shut, closed")

	p.run("look at what is gone", pressTheFile("front 2.png"))
	p.waitForText("#toast", "front 2.png: ticket with id 1 not found")
	p.waitEvaluates("what is looked at", lookingAt, "front 2.png | 3 of 4 | This picture cannot be shown here.")

	if left := saved.left(); len(left) != 0 {
		t.Errorf("of a ticket that is gone %q was saved", left)
	}
}

// The files of an article stand side by side or one under the other, as whoever reads it
// chose last: the button beside them turns the one into the other, for every article and
// for the next time, and is there only where there is something to arrange.
func TestTheFilesOfAnArticleStandAsTheirReaderHasThem(t *testing.T) {
	t.Parallel()

	const (
		change = `#ticket-articles [data-article="2"] [data-layout]`
		// How many lines the files of an article take, how many they are, and which of the
		// button's two drawings is shown.
		stand = `[...document.querySelectorAll('#ticket-articles > li')].filter((card) => card.querySelector('.files')).map((card) => {
			card.querySelector('details').open = true;
			const marks = [...card.querySelectorAll('.file-mark')];
			const drawn = [...card.querySelectorAll('[data-layout] svg')].filter((drawing) => drawing.checkVisibility()).map((drawing) => drawing.firstElementChild.getAttribute('href'));
			return [new Set(marks.map((mark) => Math.round(mark.getBoundingClientRect().top))).size === marks.length ? 'under' : 'beside', marks.length, ...drawn].join(' ');
		}).join(', ')`
		beside = "beside 7 #icon-files-under"
		under  = "under 7 #icon-files-beside"
	)

	p := open(t)
	p.openTheTicketToLookAt()
	p.waitEvaluates("how the files stand", stand, beside)

	p.run("one under the other", p.click(change))
	p.waitEvaluates("how they stand after a press", stand, under)

	p.makeThroughTheAPI(`await send('/tickets/1/articles', { channel: 'note', subject: 'One more', body: 'And this.',
		attachments: [{ filename: 'last.txt', contentType: 'text/plain', content: btoa('last') }] });`)
	p.reload()
	p.waitForText("#ticket-articles", "One more")
	p.waitEvaluates("how they stand the next time", stand, under+", under 1")

	p.run("side by side again", p.click(change))
	p.waitEvaluates("how they stand after another press", stand, beside+", under 1")

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitEvaluates("how they stand on a telephone, which has room for one", stand, "under 7, under 1")
}

// The paperclip in an article's heading saves the files that came with it and leaves the
// card folded, for a mouse. A finger there folds the card as on the rest of the heading,
// which on a telephone is little more than that sign.
func TestThePaperclipSavesTheFilesOfItsArticle(t *testing.T) {
	t.Parallel()

	const (
		clip = `#ticket-articles [data-article="3"] [data-saves]`
		card = `String(document.querySelector('#ticket-articles [data-article="3"] details').open)`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketWithFiles)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "The photos")

	saved := p.takeDownloads()

	p.run("press the paperclip", p.click(clip))

	if name, said, _ := saved.archive(); len(said) != 3 || !strings.Contains(name, "-Attachments-") {
		t.Errorf("the paperclip saved %q in %q, want the article's three files", said, name)
	}

	p.waitEvaluates("whether the card was folded out", card, "false")

	var at struct{ X, Y float64 }

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch),
		chromedp.ScrollIntoView(clip, chromedp.ByQuery))
	p.atRest()
	p.evalJSON(`JSON.stringify((() => {
		const { x, y, width, height } = document.querySelector('`+clip+`').getBoundingClientRect();
		return { X: x + width / 2, Y: y + height / 2 };
	})())`, &at)
	p.run("tap the paperclip", chromedp.ActionFunc(func(ctx context.Context) error {
		if err := input.DispatchTouchEvent(input.TouchStart, []*input.TouchPoint{{X: at.X, Y: at.Y}}).Do(ctx); err != nil {
			return err
		}

		return input.DispatchTouchEvent(input.TouchEnd, []*input.TouchPoint{}).Do(ctx)
	}))
	p.waitEvaluates("whether the card is folded out", card, "true")

	if left := saved.left(); len(left) != 0 {
		t.Errorf("a finger on the paperclip saved %q", left)
	}
}

// On a telephone a picture has the whole width of the screen and its arrows stand under it,
// where a thumb is, each large enough for a finger and none under the bar at the foot of
// the page.
func TestOnATelephoneAPictureHasTheScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTheTicketToLookAt()
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("look at a picture", pressTheFile("front 10.png"))
	p.waitEvaluates("what is looked at", lookingAt, "front 10.png | 4 of 4 | 30 by 90")

	var seen struct {
		Window, Page, Card, Head, Stage, Steps, Foot int
		Covered                                      []string
	}

	p.evalJSON(`JSON.stringify((() => {
		const card = document.querySelector('.picture-card');
		const box = (selector) => card.querySelector(selector).getBoundingClientRect();
		const buttons = [...card.querySelectorAll('button')];
		return { Window: innerWidth, Page: document.documentElement.scrollWidth, Card: Math.round(card.getBoundingClientRect().right),
			Head: Math.round(box('header').bottom), Stage: Math.round(box('.picture-stage').top), Steps: Math.round(box('[data-step="1"]').top - box('.picture-stage').bottom),
			Foot: Math.round(innerHeight - card.getBoundingClientRect().bottom),
			Covered: buttons.filter((button) => {
				const { x, y, width, height } = button.getBoundingClientRect();
				return !button.contains(document.elementFromPoint(x + width / 2, y + height / 2));
			}).map((button) => button.title) };
	})())`, &seen)

	if seen.Page > seen.Window || seen.Card > seen.Window || seen.Head > seen.Stage || seen.Steps < 0 || seen.Foot < 0 {
		t.Errorf("in a window %d pixels wide the page takes %d and the card reaches to %d; its heading ends at %d, the picture begins at %d, "+
			"the arrows stand %d below it and the card ends %d above the foot of the window", seen.Window, seen.Page, seen.Card, seen.Head, seen.Stage, seen.Steps, seen.Foot)
	}

	if len(seen.Covered) > 0 {
		t.Errorf("these lie under something else: %q", seen.Covered)
	}

	if small := p.tooSmallToPress(".picture-card"); len(small) > 0 {
		t.Errorf("these are too small for a finger: %q", small)
	}

	p.saveShot(t, "fileopen-phone.png")
}
