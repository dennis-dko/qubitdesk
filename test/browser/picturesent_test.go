//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// writeTheArticle presses the button that sends a ticket's next article.
const writeTheArticle = `#form-article button[type="submit"]`

// anotherTicket opens a second ticket beside the one of aTicketWithPictures.
const anotherTicket = `const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
	await send('/tickets', { title: 'Another one', queueId: desk.id, body: 'It broke.' });`

// articlesOf is how many articles a ticket has, as the server counts them.
func (p *page) articlesOf(ticket int) int {
	p.t.Helper()

	var count int

	p.awaitJSON(fmt.Sprintf(`api('/tickets/%d/articles').then(({ items }) => items.length)`, ticket), &count)

	return count
}

// What is sent while pictures are still being read goes once all of them are in the text.
// One whose text was left meanwhile, for another ticket's, sends nothing: what the field
// holds by then was written for that one, and the picture belongs to neither. A text shown
// as its HTML by then is shown as it looks again, with the picture in it.
func TestAPictureStillBeingReadIsWaitedFor(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTheTicketWithPictures()
	p.makeThroughTheAPI(anotherTicket)
	p.run("have pictures read when it is said", chromedp.Evaluate(`(() => {
		const read = pictureRead;
		const held = [];

		window.pictureRead = (file) => new Promise((done, failed) => { held.push(() => read(file).then(done, failed)); });
		window.readTheLast = () => held.pop()();
	})()`, nil))

	readTheLast := func() {
		t.Helper()
		p.run("have the last one read", chromedp.Evaluate(`readTheLast()`, nil))
	}

	p.writeIn(anArticle, `<p>See: |</p>`)
	p.pasteInto(anArticle, brought{Files: []string{"picture 1.png"}})
	p.pasteInto(anArticle, brought{Files: []string{"picture 2.png"}})
	p.run("write it", p.click(writeTheArticle))
	readTheLast()
	p.waitEvaluates("the text with one of them", textIn(anArticle), `<p>See: <img src="cid:new-1" alt="picture 2.png">|</p>`)
	p.drawn()

	if count := p.articlesOf(1); count != 2 {
		t.Errorf("with a picture still being read the ticket has %d articles, want the two it had", count)
	}

	readTheLast()
	p.waitForText("#ticket-articles", "See:")

	if got, want := p.filesOfTheNewest(1), "picture 1.png image/png in the text, picture 2.png image/png in the text"; got != want {
		t.Errorf("with the article went %q, want %q", got, want)
	}

	p.waitEvaluates("the field once it is written", textIn(anArticle), `<p>|</p>`)

	p.writeIn(anArticle, `<p>For the first|</p>`)
	p.pasteInto(anArticle, brought{Files: []string{"picture.png"}})
	p.run("write it and go on", p.click(writeTheArticle))
	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "Another one")
	readTheLast()
	p.waitForText("#toast", "The picture was still being read when the text was left. Nothing has been sent.")

	if first, second := p.articlesOf(1), p.articlesOf(2); first != 3 || second != 1 {
		t.Errorf("a text left while its picture was being read leaves %d and %d articles, want 3 and 1", first, second)
	}

	p.waitEvaluates("the text of the other ticket", textIn(anArticle), `<p>|</p>`)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-heading", "The cable is loose")
	p.waitEvaluates("the text that was left", textIn(anArticle), `<p>|For the first</p>`)

	p.writeIn(anArticle, `<p>a|</p>`)
	p.pasteInto(anArticle, brought{Files: []string{"picture.png"}})
	p.run("show the HTML", chromedp.Evaluate(`document.querySelector('`+anArticle+`').toggleSource()`, nil))
	readTheLast()
	p.waitEvaluates("the text shown as it looks", textIn(anArticle), `<p>a<img src="cid:new-1" alt="picture.png">|</p>`)

	if p.visible(anArticle + " .text-source") {
		t.Error("the HTML goes on being shown, and the picture put in behind it")
	}
}

// The pictures of a draft are there again with it: back from another ticket they stand
// where they stood and go with the article, and after a reload, which only the words of a
// draft outlast, what they show is said in their place. Whoever signs out leaves none.
func TestThePicturesOfADraftAreKept(t *testing.T) {
	t.Parallel()

	const kept = `String(picturesPutIn.size + picturesCopied.size)`

	p := open(t)
	p.openTheTicketWithPictures()
	p.makeThroughTheAPI(anotherTicket)

	begin := func() {
		t.Helper()
		p.writeIn(anArticle, `<p>a|b</p>`)
		p.bring(anArticle, brought{Files: []string{"picture ü 1.png"}})
	}

	begin()
	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "Another one")
	p.waitEvaluates("the text of the other ticket", textIn(anArticle), `<p>|</p>`)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-heading", "The cable is loose")
	p.waitEvaluates("the draft that was left", textIn(anArticle), `<p>|a<img src="cid:new-1" alt="picture ü 1.png">b</p>`)
	p.waitEvaluates("its picture", picturesIn(anArticle), "picture ü 1.png 30 30 none")
	p.run("write it", p.click(writeTheArticle))
	p.waitEvaluates("the field once it is written", textIn(anArticle), `<p>|</p>`)

	if got, want := p.filesOfTheNewest(1), "picture ü 1.png image/png in the text"; got != want {
		t.Errorf("with the article went %q, want %q", got, want)
	}

	begin()
	p.reload()
	p.waitForText("#ticket-articles", "And the back.")
	p.waitEvaluates("the draft after a reload", textIn(anArticle), `<p>|a[picture ü 1.png]b</p>`)

	begin()
	p.copyTheArticle(`[data-article="1"]`)
	p.waitEvaluates("how many pictures the page keeps", kept, "4")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.waitEvaluates("how many are left once somebody has signed out", kept, "0")

	// What there is no room for goes, the oldest first, and never the one just put in.
	p.waitEvaluates("which are kept of more than there is room for", `(() => {
		for (const [name, size] of [['a', 40], ['b', 40], ['c', 10]]) pictureTaken(name, 'x'.repeat(size << 20));
		const some = [...picturesPutIn.values()].map(({ name }) => name).join();
		pictureTaken('d', 'x'.repeat(70 << 20));
		return some + ' and ' + [...picturesPutIn.values()].map(({ name }) => name).join();
	})()`, "b,c and d")
}

// A picture copied out of one ticket goes into the text of another as a file of that one,
// under the name it has, and into a ticket that is opened. Those the text shows already are
// not sent anew, however often it shows them.
func TestAPictureGoesFromOneTicketIntoAnother(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTheTicketWithPictures()
	p.makeThroughTheAPI(anotherTicket)
	p.writeIn(anArticle, `<p>|</p>`)
	p.bring(anArticle, brought{Files: []string{"picture ü 1.png"}})
	p.run("write it", p.click(writeTheArticle))
	p.waitEvaluates("the field once it is written", textIn(anArticle), `<p>|</p>`)

	// As a browser writes what is copied: the address is whole there.
	var copied string

	p.awaitJSON(`(async () => {
		const [file] = (await api('/tickets/1/articles')).items.at(-1).attachments;
		return '<p>See <img data-cid="' + file.contentId + '" src="' + new URL(shownAt(shelfOf({ id: 1 }), file), location.href).href + '" alt="the lamp" width="20">.</p>';
	})()`, &copied)

	for _, tc := range []struct {
		place, editor, send string
		ticket              int
	}{
		{"tickets/2", anArticle, writeTheArticle, 2},
		{"tickets/new", "#form-ticket text-editor", "#ticket-submit", 3},
	} {
		p.goToAddress("tickets/1")
		p.waitForText("#ticket-heading", "The cable is loose")
		p.waitEvaluates("the picture to copy", `String(document.querySelector('#ticket-articles > li:last-child img')?.dataset.cid.startsWith('picture-'))`, "true")
		p.run("fold it out", chromedp.Evaluate(`document.querySelector('#ticket-articles > li:last-child details').open = true`, nil))
		p.copyTheArticle("li:last-child")
		p.goToAddress(tc.place)
		p.waitShown(tc.editor)
		p.atRest()
		p.writeIn(tc.editor, `<p>|</p>`)
		p.bring(tc.editor, brought{Markup: copied + copied})
		p.run("give a new ticket its title", chromedp.Evaluate(`document.querySelector('#form-ticket').elements.title.value = 'A third'`, nil))
		p.run("send it", p.click(tc.send))
		p.waitEvaluates("where it leads, and the pictures there",
			`location.hash + ': ' + [...document.querySelectorAll('#ticket-articles > li:last-child img')].map((picture) => picture.alt).join()`,
			fmt.Sprintf("#tickets/%d: the lamp,the lamp", tc.ticket))

		if got, want := p.filesOfTheNewest(tc.ticket), "picture ü 1.png image/png in the text"; got != want {
			t.Errorf("into ticket %d went %q, want %q", tc.ticket, got, want)
		}
	}
}

// A customer's text takes pictures as the staff's does, in the ticket they open and in an
// answer, which may be a picture alone: they stand in what the customer reads of it then,
// and what was chosen beside them goes along as well.
func TestACustomerPutsPicturesIntoTheirText(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomer()
	p.run("open the portal", p.click(`.tab[data-view="portal"]`), chromedp.WaitVisible("#form-portal-ticket", chromedp.ByID))
	p.run("say what it is about", chromedp.SetValue(`#form-portal-ticket [name="title"]`, "The lamp flickers", chromedp.ByQuery))

	for i, tc := range []struct{ form, send, before string }{
		{"#form-portal-ticket", "#portal-ticket-submit", `<p>See |</p>`},
		{"#form-portal-answer", "#portal-answer-submit", `<p>|</p>`},
	} {
		text := fmt.Sprintf(`#portal-conversation [data-article="%d"]`, i+1)

		p.waitShown(tc.form)
		p.writeIn(tc.form+" text-editor", tc.before)
		p.bring(tc.form+" text-editor", brought{Files: []string{"picture.png", "words.txt"}})
		p.run("send it", p.click(tc.send))
		p.waitEvaluates("the picture in the text of "+tc.form, picturesIn(text), "picture.png 30 30 none")
		p.waitEvaluates("the files beside it", `[...document.querySelectorAll('`+text+` .file-mark > :first-child')].map((mark) => mark.textContent).join()`, "words.txt 1 kB")
		p.waitEvaluates("the field of "+tc.form+" once it is sent", textIn(tc.form+" text-editor"), `<p>|</p>`)
	}
}
