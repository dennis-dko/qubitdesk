//go:build browser

package browser

import (
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/dennis-dko/qubitdesk/test/markuptest"
	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// aTicketWithPictures opens "The cable is loose" for Carl Carter, who has the portal. The
// text of its first article shows three pictures - the front, smaller than it is, the back
// at the right, which nobody described, and a sign of the maker, which leads to their page
// and is wider than any text - and a log came beside it. Its second article shows one more,
// higher than the words beside it, and shows it again below; nothing came with that.
const aTicketWithPictures = `
	const carl = await send('/contacts', { name: 'Carl Carter', email: 'carl@example.com' });
	await api('/contacts/' + carl.id + '/portal-access', { method: 'PUT', body: JSON.stringify({ password: 'initial-password-1' }) });

	const points = (width, height) => {
		const canvas = Object.assign(document.createElement('canvas'), { width, height });
		canvas.getContext('2d').fillRect(0, 0, width, height);
		return canvas.toDataURL().split(',')[1];
	};
	const picture = (name, width, height) => ({ filename: name + '.png', contentId: name + '@page', content: points(width, height) });
	const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
	const { id } = await send('/tickets', { title: 'The cable is loose', queueId: desk.id, contactId: carl.id, customerVisible: true,
		bodyHtml: '<p>The front: <img src="cid:front@page" alt="the front" width="120"></p><p><img src="cid:back@page" class="align-right">And the back.</p>' +
			'<p><a href="https://example.com/cable"><img src="cid:maker@page" alt="the maker"></a></p>',
		attachments: [picture('front', 300, 200), { filename: 'log.txt', contentType: 'text/plain', content: btoa('all is well') },
			picture('back', 80, 50), picture('maker', 3000, 60)] });

	await send('/tickets/' + id + '/articles', { channel: 'note', customerVisible: true, subject: 'The plug',
		bodyHtml: '<p><img src="cid:plug@page" alt="the plug" class="align-left">It is bent.</p><p><img src="cid:plug@page" alt="once more" width="20"></p>',
		attachments: [picture('plug', 40, 190)] });
`

// picturesIn is what stands in a text: each picture by what it shows, how wide it is in
// points and how wide it is drawn - "as the text" where that is all the room there is, to
// a point, and the text scrolls nowhere for it - and at which side.
func picturesIn(text string) string {
	return `[...document.querySelectorAll('` + text + ` img')].map((picture) => {
		const text = picture.closest('.prose');
		const wide = picture.getBoundingClientRect().width;
		const fills = Math.abs(wide - picture.closest('p').getBoundingClientRect().width) < 1 && text.scrollWidth === text.clientWidth;
		return [picture.alt, picture.naturalWidth, fills ? 'as the text' : Math.round(wide), getComputedStyle(picture).float].join(' ');
	}).join(', ')`
}

// The pictures of an article stand in its text for whoever reads it: an agent, on the
// ticket and in the list, and the customer in the portal - as wide as the text says and
// never wider than it, one that nobody described under the name of its file. They are not
// listed once more among the files. A press on one, or Enter, shows it over the page among
// the others of the text, and Escape gives it the focus back; one that is a link leads
// where that does.
func TestThePicturesOfAnArticleStandInItsText(t *testing.T) {
	t.Parallel()

	const (
		drawn  = "the front 300 120 none, back.png 80 80 right, the maker 3000 as the text none"
		plug   = `#ticket-articles [data-article="2"]`
		focus  = `document.activeElement.alt ?? document.activeElement.localName`
		marked = `[...document.querySelectorAll('.conversation [data-article="1"] .file-mark > :first-child, .conversation [data-article="1"] [data-saves]')].map((mark) => mark.textContent).join()`
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketWithPictures)

	read := func(reader, text string) {
		t.Helper()

		p.waitEvaluates("the pictures "+reader+" sees", picturesIn(text), drawn)
		p.waitEvaluates("which of them can be pressed", `[...document.querySelectorAll('`+text+` img[role="button"]')].map((picture) => picture.alt + ': ' + picture.title).join()`,
			"the front: Enlarge,back.png: Enlarge")
		p.run("a press on the second", p.click(text+` img[alt="back.png"]`))
		p.waitEvaluates("what "+reader+" looks at", lookingAt, "back.png | 2 of 3 | 80 by 50")
		p.run("Escape", chromedp.KeyEvent(kb.Escape))
		p.waitGone(".picture-overlay")
		p.waitEvaluates("where the focus of "+reader+" is", focus, "back.png")
		p.run("the first with the keyboard", chromedp.Focus(text+` img[alt="the front"]`, chromedp.ByQuery))
		p.pressKey(markuptest.Press{Key: "Enter"})
		p.waitEvaluates("what "+reader+" looks at next", lookingAt, "front.png | 1 of 3 | 300 by 200")
		p.run("Escape again", chromedp.KeyEvent(kb.Escape))
		p.waitGone(".picture-overlay")

		var led string

		p.run("a press on the link", chromedp.Evaluate(`new Promise((led) => {
			document.addEventListener('click', (e) => {
				e.preventDefault();
				setTimeout(() => led(e.target.closest('a').href + ', ' + document.querySelectorAll('.picture-overlay').length + ' opened'));
			}, { once: true });
			document.querySelector('`+text+` img[alt="the maker"]').click();
		})`, &led, awaitPromise))

		if led != "https://example.com/cable, 0 opened" {
			t.Errorf("a press of %s on the picture that is a link leads to %s", reader, led)
		}
	}

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "And the back.")
	read("an agent", `#ticket-articles [data-article="1"]`)
	p.waitEvaluates("the files beside the text, and how many the heading says", marked, "1Attached files: 1,log.txt 1 kB")
	p.waitEvaluates("how many the ticket's own list counts", `document.querySelector('[data-card-tab="files"] .tab-count')?.textContent ?? ''`, "(1)")

	p.run("fold the second article out", p.click(plug+" summary"))
	p.waitEvaluates("its picture", picturesIn(plug), "the plug 40 40 left, once more 40 20 none")
	p.run("a press where it is shown again", p.click(plug+` img[alt="once more"]`))
	p.waitEvaluates("what is looked at", lookingAt, "plug.png |  | 40 by 190")
	p.run("Escape", chromedp.KeyEvent(kb.Escape))
	p.waitGone(".picture-overlay")

	if said := p.count(plug + " :is([data-saves], .files)"); said != 0 {
		t.Error("an article nothing came with but the picture in its text says that files did")
	}

	p.waitEvaluates("the article a file added later is told to be with", `(() => {
		const written = (createdAt, contentId) => ({ createdAt, attachments: [{ filename: 'front.png', contentId }] });
		return articleOfEntry({ event: 'attachment', at: '3', newValue: 'front.png' }, [written('1', 'front@page'), written('2')]).createdAt;
	})()`, "2")
	p.saveShot(t, "articlepicture.png")

	p.run("the tickets", p.openScreen("tickets"))
	p.waitForText("#table-tickets", "The cable is loose")
	p.run("fold out how it began", p.click(`[data-fold-out="1"]`))
	read("an agent in the list", "#table-tickets-1 .ticket-article-body")

	p.enterThePortalAs("carl@example.com")
	p.goToAddress("portal/1")
	p.waitForText("#portal-conversation", "And the back.")
	read("the customer", `#portal-conversation [data-article="1"]`)
	p.waitEvaluates("the files beside the text in the portal", marked, "log.txt 1 kB")

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.drawn()
	p.waitEvaluates("the pictures on a telephone", picturesIn(`#portal-conversation [data-article="1"]`), drawn)
	p.waitEvaluates("whether what stands below a picture at the side stands clear of it", `(() => {
		const text = document.querySelector('#portal-conversation [data-article="2"] .ticket-article-body');
		const picture = text.querySelector('img');
		return picture.naturalHeight + ', ' + (picture.getBoundingClientRect().bottom <= text.getBoundingClientRect().bottom);
	})()`, "190, true")
	p.saveShot(t, "articlepicture-phone.png")
}

// A picture is asked for once its article is folded out, and not again when the ticket is
// read anew, for which the server would have to send it anew: the one that is there stays,
// and what stands below it stands still.
func TestAPictureIsAskedForOnceItIsSeen(t *testing.T) {
	t.Parallel()

	const plug = `#ticket-articles [data-article="2"] img`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketWithPictures)

	var asked []string

	chromedp.ListenTarget(p.ctx, func(event any) {
		if request, is := event.(*network.EventRequestWillBeSent); is && strings.Contains(request.Request.URL, "/attachments/") {
			asked = append(asked, request.Request.URL[strings.LastIndex(request.Request.URL, "/")+1:])
		}
	})

	// What the browser has been asked for before one picture of its own is known once that is there.
	heard := func(when, want string) {
		t.Helper()

		p.run("one picture more", chromedp.Evaluate(`new Promise((there) => {
			const probe = new Image();
			probe.onload = probe.onerror = () => there(true);
			probe.src = '/api/v1/tickets/1/attachments/0/' + Date.now();
		})`, nil, awaitPromise))

		var pictures []string

		for _, name := range asked {
			if strings.HasSuffix(name, ".png") {
				pictures = append(pictures, name)
			}
		}

		if got := strings.Join(pictures, " "); got != want {
			t.Errorf("%s the server has been asked for %q, want %q", when, got, want)
		}
	}

	p.run("hear what is asked for", network.Enable())
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "It is bent")
	p.waitEvaluates("the pictures of the article that is out", `String([...document.querySelectorAll('#ticket-articles [data-article="1"] img')].every((picture) => picture.naturalWidth))`, "true")
	heard("with the second article folded", "front.png back.png maker.png")

	p.run("fold it out", p.click(`#ticket-articles [data-article="2"] summary`))
	p.waitEvaluates("its picture", `String(document.querySelector('`+plug+`').naturalWidth)`, "40")
	heard("with the second article out", "front.png back.png maker.png plug.png")

	var stays bool

	p.awaitJSON(`(async () => {
		const before = document.querySelector('`+plug+`');
		const card = before.closest('li');
		await readTheTicketAgain(1);
		return !card.isConnected && before === document.querySelector('`+plug+`');
	})()`, &stays)

	if !stays {
		t.Error("the ticket read again has another picture in the place of the one that was there")
	}

	heard("with the ticket read again", "front.png back.png maker.png plug.png")
}

// A forward quotes an article with the pictures of its text and says which files go along
// beside them. The field knows them from then on, whatever was written in it before: a
// step back and forward again brings them back, and so does a reload with the draft - and
// in the article that is written they stand where they stood. The server has them, so the
// page sends none of them, but one that somebody puts in above the quote.
func TestAForwardQuotesThePicturesOfAnArticle(t *testing.T) {
	t.Parallel()

	const (
		quoted = `#form-article .text-surface`
		drawn  = "the front 300 120 none, back.png 80 80 right, the maker 3000 as the text none"
	)

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await api('/mail-server', { method: 'PUT', body: JSON.stringify({ host: '127.0.0.1', port: ` +
		strconv.Itoa(smtp.Port) + `, security: 'none', username: 'desk@example.com', password: 'desk-password', from: 'desk@example.com' }) });
		me.sendsMail = (await api('/me')).sendsMail;` + aTicketWithPictures)

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "And the back.")
	p.run("a note first", chromedp.Evaluate(`document.querySelector('#form-article [name="body"]').write('Looked at.')`, nil),
		p.click(`#form-article button[type="submit"]`))
	p.waitForText("#ticket-articles", "Looked at.")
	p.waitEvaluates("whether the form is empty again", `String(document.querySelector('#form-article [name="body"]').value === '')`, "true")
	p.run("forward the first article", chromedp.Evaluate(`[...document.querySelectorAll('#ticket-articles [data-article="1"] button')]
		.find((button) => button.textContent === 'Forward').click()`, nil))
	p.waitEvaluates("the pictures of the quote", picturesIn(quoted), drawn)

	if got := p.text("#article-forwarding"); !strings.Contains(got, ", with log.txt.") {
		t.Errorf("the form says %q of what it forwards, want the log alone named", got)
	}

	p.run("a step back", chromedp.Evaluate(`document.querySelector('#form-article [name="body"]').undo()`, nil))
	p.waitEvaluates("the pictures after a step back", picturesIn(quoted), "")
	p.run("and forward again", chromedp.Evaluate(`document.querySelector('#form-article [name="body"]').redo()`, nil))
	p.waitEvaluates("the pictures brought back", picturesIn(quoted), drawn)

	p.run("name the vendor", chromedp.SendKeys(`#form-article [name="to"]`, "vendor@example.com", chromedp.ByQuery))
	p.reload()
	p.waitForText("#ticket-articles", "And the back.")
	p.waitEvaluates("the pictures of the draft after a reload", picturesIn(quoted), drawn)

	p.run("note what is sent", chromedp.Evaluate(`(() => {
		const real = api;
		window.api = (path, options) => {
			if (options?.method === 'POST') window.sentAlong = JSON.parse(options.body).attachments.map(({ filename }) => filename).join();
			return real(path, options);
		};
	})()`, nil))
	p.run("a picture of one's own above the quote", chromedp.Evaluate(`(({ surface }) => surface.focus())(document.querySelector('#form-article text-editor'))`, nil))
	p.bring("#form-article text-editor", brought{Files: []string{"picture.png"}})
	p.waitEvaluates("the pictures with that", picturesIn(quoted), "picture.png 30 30 none, "+drawn)

	// From the keyboard: the articles' own pictures arrive as the page scrolls down to the
	// button, and move it from under a press.
	p.run("reach the button", chromedp.Focus(`#form-article button[type="submit"]`, chromedp.ByQuery))
	p.pressKey(markuptest.Press{Key: "Enter"})
	p.waitForText("#ticket-articles", "vendor@example.com")
	p.waitEvaluates("the files the page sent, without the quote's", `window.sentAlong`, "picture.png")
	p.run("fold it out", chromedp.Evaluate(`document.querySelector('#ticket-articles > li:last-child details').open = true`, nil))
	p.waitEvaluates("the pictures of the forward", picturesIn("#ticket-articles > li:last-child"), "picture.png 30 30 none, "+drawn)
	p.waitEvaluates("its files", `[...document.querySelectorAll('#ticket-articles > li:last-child .file-mark > :first-child')].map((mark) => mark.textContent).join()`, "log.txt 1 kB")
}
