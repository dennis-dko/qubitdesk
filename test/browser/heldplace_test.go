//go:build browser

package browser

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// aTicketOfHighPictures opens "The cable is loose", whose first article shows three pictures
// 400 pixels high among its words, and writes two more articles in it.
const aTicketOfHighPictures = `
	const points = (width, height) => {
		const canvas = Object.assign(document.createElement('canvas'), { width, height });
		canvas.getContext('2d').fillRect(0, 0, width, height);
		return canvas.toDataURL().split(',')[1];
	};
	const names = ['front', 'back', 'plug'];
	const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
	const { id } = await send('/tickets', { title: 'The cable is loose', queueId: desk.id,
		bodyHtml: '<p>As it looks:</p>' + names.map((name) => '<p><img src="cid:' + name + '@page" alt="the ' + name + '"></p>').join(''),
		attachments: names.map((name, i) => ({ filename: name + '.png', contentId: name + '@page', content: points(300 + i, 400) })) });

	for (const body of ['Looked at.', 'Mended.']) await send('/tickets/' + id + '/articles', { body });
`

// holdThePictures keeps the pictures a page asks for from arriving, and answers what lets the
// three of aTicketOfHighPictures come: it waits until the page has asked for them, and until
// they are drawn.
func (p *page) holdThePictures() (letThemCome func()) {
	p.t.Helper()

	var asked atomic.Int32

	chromedp.ListenTarget(p.ctx, func(event any) {
		if _, held := event.(*fetch.EventRequestPaused); held {
			asked.Add(1)
		}
	})

	p.run("hold the pictures", fetch.Enable().WithPatterns([]*fetch.RequestPattern{
		{URLPattern: "*/attachments/*", ResourceType: network.ResourceTypeImage},
	}))

	return func() {
		p.t.Helper()

		for deadline := time.Now().Add(waitPatience); asked.Load() < 3; time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				p.t.Fatalf("the page has asked for %d of its three pictures%s", asked.Load(), p.thrown())
			}
		}

		p.run("let the pictures come", fetch.Disable())
		p.waitEvaluates("how high the pictures are",
			`[...document.querySelectorAll('#ticket-articles img')].map((picture) => picture.height).join(' ')`, "400 400 400")
		p.drawn()
	}
}

// underTheHead is how many pixels an article's card begins below the ticket's head, which
// stays in its place as the page is scrolled.
func (p *page) underTheHead(article int) int {
	p.t.Helper()

	var pixels int

	p.run(fmt.Sprintf("where article %d stands", article), chromedp.Evaluate(fmt.Sprintf(
		`Math.round(document.querySelector('#ticket-articles [data-article="%d"]').getBoundingClientRect().top
			- document.querySelector('#ticket-detail').getBoundingClientRect().bottom)`, article), &pixels))

	return pixels
}

// A picture has no height until it has come, and one that comes late pushes nothing away that
// somebody is reading further down: the page grows above the window and not in it.
func TestALatePictureMovesNothingThatIsRead(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketOfHighPictures)

	letThemCome := p.holdThePictures()

	p.run("a window lower than the ticket", chromedp.EmulateViewport(1280, 700))
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "Mended.")
	p.atRest()
	p.run("scroll to the second article", chromedp.Evaluate(`document.querySelector('#ticket-articles [data-article="2"]').scrollIntoView()`, nil))

	before := p.underTheHead(2)

	letThemCome()

	if after := p.underTheHead(2); after < before-1 || after > before+1 {
		t.Errorf("the second article stood %d pixels under the ticket's head, and stands %d under it since the pictures above it came", before, after)
	}
}

// An article somebody is led to is held where it was brought while pictures above it come. The
// browser does that for those above the window alone, and in one high enough to show them they
// would push the article down. It is held until its reader does something themselves, so that a
// card they fold leaves the page where they are - and somebody still turning the wheel as they
// are led there is led there all the same.
func TestAnArticleLedToIsHeldInItsPlace(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketOfHighPictures)

	letThemCome := p.holdThePictures()

	p.run("a window as high as the ticket", chromedp.EmulateViewport(1280, 1700))
	p.goToAddress("tickets/1/2")
	p.waitEvaluates("the article named", articleInHand, "#tickets/1 2 of 1 2")
	p.atRest()

	before := p.underTheHead(2)

	letThemCome()

	if after := p.underTheHead(2); after < before-1 || after > before+1 {
		t.Errorf("the article stood %d pixels under the ticket's head, and stands %d under it since the pictures above it came", before, after)
	}

	p.run("fold the first article in a low window", chromedp.EmulateViewport(1280, 700),
		p.click(`#ticket-articles [data-article="1"] summary`))
	p.waitEvaluates("the cards that are out", articleInHand, "#tickets/1 1 of 2")
	p.drawn()

	if at := p.underTheHead(1); at < 0 {
		t.Errorf("the page has gone from the article that was folded, whose heading stands %d pixels under the ticket's head", at)
	}

	// A browser tells of a turning wheel once before each time it draws.
	p.run("keep turning the wheel", chromedp.Evaluate(`(function turn() {
		window.dispatchEvent(new WheelEvent('wheel'));
		requestAnimationFrame(turn);
	})()`, nil))
	p.goToAddress("tickets/1/3")
	p.waitEvaluates("the last article named", articleInHand, "#tickets/1 3 of 2 3")
	p.drawn()

	if at := p.underTheHead(3); at < 0 || at > 20 {
		t.Errorf("the last article stands %d pixels under the ticket's head, want it right under it", at)
	}
}
