//go:build browser

package browser

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// The API reference shows the specification's code and bold as code and bold.
//
// The descriptions in /openapi.json are CommonMark, as OpenAPI allows, so Swagger
// UI and Postman draw them; fifty-odd of them use `code` for a field, a header or
// a path, and **bold** for the word a sentence turns on. The reference rendered
// every one through textContent, and the page read "send `X-API-Token: <token>`"
// and "the owner's **current** role" with the marks in it.
func TestTheAPIReferenceShowsCodeAndBoldAsSuch(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.run("open the reference", chromedp.Navigate(p.app.BaseURL()+"/api-docs"),
		chromedp.WaitVisible(".op", chromedp.ByQuery))

	var shown struct {
		Ticks  int `json:"ticks"`
		Stars  int `json:"stars"`
		Code   int `json:"code"`
		Strong int `json:"strong"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const read = document.querySelector('#doc-description').innerText + document.querySelector('#doc-body').innerText;

		return {
			ticks: (read.match(/`+"`"+`/g) || []).length,
			stars: (read.match(/\*\*/g) || []).length,
			code: document.querySelectorAll('#doc-description code, #doc-body p code, #doc-body td code').length,
			strong: document.querySelectorAll('#doc-description strong, #doc-body strong').length,
		};
	})())`, &shown)

	if shown.Ticks > 0 || shown.Stars > 0 {
		t.Errorf("the reference shows %d backticks and %d pairs of asterisks as written, "+
			"where the specification means code and bold", shown.Ticks, shown.Stars)
	}

	if shown.Code == 0 || shown.Strong == 0 {
		t.Errorf("the reference draws %d pieces of code and %d of bold in its descriptions; "+
			"the specification has both", shown.Code, shown.Strong)
	}
}

// The API reference shows the fields of every body an operation takes.
//
// A body described by a shared schema was drawn as "See schema: TimesheetInput",
// and the page draws no schema anywhere, so the fields of a booking, a project and
// both exports could not be read on it; a body sent as a form - the four imports -
// was not drawn at all. Asked of three bodies, one of each shape: a schema of the
// document's own, a shared one, and a form.
func TestTheAPIReferenceShowsTheFieldsOfEveryBody(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.run("open the reference", chromedp.Navigate(p.app.BaseURL()+"/api-docs"),
		chromedp.WaitVisible(".op", chromedp.ByQuery))

	var shown struct {
		Named     int      `json:"named"`
		Booking   []string `json:"booking"`
		Directory []string `json:"directory"`
		Upload    []string `json:"upload"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const blocks = [...document.querySelectorAll('.op')];
		const fields = (method, path) => {
			const block = blocks.find((b) => b.querySelector('.method').textContent === method &&
				b.querySelector('.op-path').textContent.endsWith(path));
			const heading = [...(block ? block.querySelectorAll('h3') : [])]
				.find((h) => h.textContent.startsWith('Request body'));
			const table = heading ? heading.nextElementSibling : null;

			return table ? [...table.querySelectorAll('tbody tr td:first-child')].map((td) => td.textContent) : [];
		};

		return {
			named: blocks.filter((b) => b.textContent.includes('See schema')).length,
			booking: fields('POST', '/timesheets'),
			directory: fields('PUT', '/settings/ldap'),
			upload: fields('POST', '/timesheets/import'),
		};
	})())`, &shown)

	if shown.Named > 0 {
		t.Errorf("%d operations name a schema for their body instead of showing its fields", shown.Named)
	}

	for _, want := range []struct {
		what   string
		fields []string
		field  string
	}{
		{"a booking", shown.Booking, "durationHours"},
		{"the directory's settings", shown.Directory, "bindPassword"},
		{"an import", shown.Upload, "file"},
	} {
		if !slices.Contains(want.fields, want.field) {
			t.Errorf("the body of %s shows the fields %v, without %s", want.what, want.fields, want.field)
		}
	}
}

// The API reference shows every operation beside a request that can be copied,
// with the body the specification gives as its example.
//
// It listed a body's fields and nothing that could be sent, so what a booking or
// the directory's settings look like as JSON had to be put together from the
// table. Asked of every operation, and of three shapes in detail: a booking, sent
// as JSON with a token; an import, sent as a form naming its file; and a sign-in,
// the one kind sent without a token.
func TestTheAPIReferenceShowsARequestToCopyBesideEveryOperation(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.run("open the reference", chromedp.Navigate(p.app.BaseURL()+"/api-docs"),
		chromedp.WaitVisible(".op", chromedp.ByQuery))

	type operation struct {
		Request string `json:"request"`
		Body    string `json:"body"`
	}

	var shown struct {
		Operations int       `json:"operations"`
		Requests   int       `json:"requests"`
		JSONBodies int       `json:"jsonBodies"`
		Examples   int       `json:"examples"`
		Booking    operation `json:"booking"`
		Upload     operation `json:"upload"`
		SignIn     operation `json:"signIn"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const blocks = [...document.querySelectorAll('.op')];
		const code = (block, label) => [...block.querySelectorAll('.docs-code')]
			.find((c) => c.querySelector('.docs-code-head span').textContent === label);
		const of = (method, path) => {
			const block = blocks.find((b) => b.querySelector('.method').textContent === method &&
				b.querySelector('.op-path').textContent.endsWith(path));
			const read = (label) => block && code(block, label) ? code(block, label).querySelector('pre').textContent : '';

			return { request: read('Request'), body: read('Body') };
		};

		return {
			operations: blocks.length,
			requests: blocks.filter((b) => code(b, 'Request')).length,
			jsonBodies: blocks.filter((b) => [...b.querySelectorAll('h3')].some((h) => h.textContent === 'Request body')).length,
			examples: blocks.filter((b) => code(b, 'Body')).length,
			booking: of('POST', '/api/v1/timesheets'),
			upload: of('POST', '/timesheets/import'),
			signIn: of('POST', '/auth/login'),
		};
	})())`, &shown)

	if shown.Operations == 0 || shown.Requests != shown.Operations {
		t.Errorf("%d of %d operations show a request to copy", shown.Requests, shown.Operations)
	}

	if shown.JSONBodies == 0 || shown.Examples != shown.JSONBodies {
		t.Errorf("%d of the %d operations taking a JSON body show an example of it", shown.Examples, shown.JSONBodies)
	}

	booking := shown.Booking.Request
	for _, part := range []string{"curl -X POST '", "/api/v1/timesheets'", `Authorization: Bearer $TIMEPULSE_TOKEN`,
		"Content-Type: application/json", "-d '{"} {
		if !strings.Contains(booking, part) {
			t.Errorf("the request for a booking does not hold %q:\n%s", part, booking)
		}
	}

	// The body beside the command is the body inside it.
	var shownBody, sentBody map[string]any

	if err := json.Unmarshal([]byte(shown.Booking.Body), &shownBody); err != nil {
		t.Fatalf("the body shown for a booking is not JSON: %v\n%s", err, shown.Booking.Body)
	}

	_, sent, _ := strings.Cut(booking, "-d '")
	if err := json.Unmarshal([]byte(strings.TrimSuffix(sent, "'")), &sentBody); err != nil {
		t.Fatalf("the body the booking's request sends is not JSON: %v\n%s", err, booking)
	}

	if !reflect.DeepEqual(shownBody, sentBody) || shownBody["durationHours"] == nil {
		t.Errorf("a booking shows the body %v and sends %v; both should be the specification's example", shownBody, sentBody)
	}

	if !strings.Contains(shown.Upload.Request, "-F 'file=@") || shown.Upload.Body != "" {
		t.Errorf("an import is to be sent as a form naming its file, with no JSON beside it; shown:\n%s\n%s",
			shown.Upload.Request, shown.Upload.Body)
	}

	if shown.SignIn.Request == "" || strings.Contains(shown.SignIn.Request, "Authorization") {
		t.Errorf("a sign-in needs no token, and its request is shown as:\n%s", shown.SignIn.Request)
	}
}

// The filter narrows the API reference to the operations that match, the index
// with them, and says so when nothing does.
func TestTheAPIReferenceFilterNarrowsItToWhatMatches(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.run("open the reference", chromedp.Navigate(p.app.BaseURL()+"/api-docs"),
		chromedp.WaitVisible(".op", chromedp.ByQuery))

	var shown struct {
		Operations int      `json:"operations"`
		Paths      []string `json:"paths"`
		Links      []string `json:"links"`
		Sections   int      `json:"sections"`
		None       bool     `json:"none"`
	}

	read := func() {
		p.evalJSON(`JSON.stringify({
			operations: document.querySelectorAll('.op').length,
			paths: [...document.querySelectorAll('.op:not([hidden]) .op-path')].map((c) => c.textContent),
			links: [...document.querySelectorAll('.docs-index .index-link:not([hidden])')]
				.filter((a) => a.closest('.index-group:not([hidden])'))
				.map((a) => a.textContent),
			sections: document.querySelectorAll('.docs-tag:not([hidden])').length,
			none: !document.querySelector('#doc-none').hidden,
		})`, &shown)
	}

	p.run("look for the transfer", chromedp.SendKeys("#doc-filter", "transfer", chromedp.ByQuery))
	read()

	if len(shown.Paths) == 0 || len(shown.Paths) >= shown.Operations || shown.None {
		t.Fatalf("filtering for transfer shows %d of %d operations, and says nothing matches: %v",
			len(shown.Paths), shown.Operations, shown.None)
	}

	for _, path := range shown.Paths {
		if !strings.Contains(path, "transfer") {
			t.Errorf("filtering for transfer still shows %s", path)
		}
	}

	// The index's overview stays, and every operation it lists is one shown.
	if len(shown.Links) != len(shown.Paths)+2 || shown.Sections == 0 {
		t.Errorf("filtering for transfer leaves the index %v, beside the operations %v", shown.Links, shown.Paths)
	}

	p.run("look for nothing there is", chromedp.Evaluate(`document.querySelector('#doc-filter').value = ''`, nil),
		chromedp.SendKeys("#doc-filter", "no such endpoint", chromedp.ByQuery))
	read()

	if len(shown.Paths) != 0 || shown.Sections != 0 || !shown.None {
		t.Errorf("filtering for what no operation holds shows %v in %d sections, and says nothing matches: %v",
			shown.Paths, shown.Sections, shown.None)
	}
}

// The API reference fits a telephone: nothing on it is wider than the screen,
// and the index waits behind one button above the operations.
//
// Its requests are long lines that cannot be broken without changing what they
// send, so they scroll inside their own block; measured at the two widths the
// interface itself is held to at the narrow end.
func TestTheAPIReferenceFitsATelephone(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch),
		chromedp.Navigate(p.app.BaseURL()+"/api-docs"), chromedp.WaitVisible(".op", chromedp.ByQuery))

	for _, width := range []int64{360, 320} {
		p.run("resize", chromedp.EmulateViewport(width, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

		var over float64

		p.evalJSON(`JSON.stringify(document.documentElement.scrollWidth - document.documentElement.clientWidth)`, &over)

		if over > 1 {
			t.Errorf("at %dpx the API reference is %.0fpx wider than the screen", width, over)
		}
	}

	if !p.visible("#doc-index-toggle") || p.visible("#doc-index") {
		t.Fatal("on a telephone the index is to wait behind its button, and does not")
	}

	p.run("open the index", p.click("#doc-index-toggle"))

	if !p.visible("#doc-index") {
		t.Fatal("pressing Endpoints does not open the index")
	}

	p.run("follow a link", p.click(`#doc-index a[href^="#op-"]`))

	if p.visible("#doc-index") {
		t.Error("the index stays open over the page after a link in it was followed")
	}
}

// The index beside the API reference keeps the endpoint being read in sight.
//
// It marked the part of the page being read and left the mark wherever it stood
// in its own list, which beside the page is a box a window high holding two
// hundred links: reading an endpoint far down the page marked a link far below
// the box's edge, where the mark said nothing.
func TestTheAPIReferenceKeepsTheEndpointBeingReadInSight(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.run("a wide window", chromedp.EmulateViewport(1440, 900),
		chromedp.Navigate(p.app.BaseURL()+"/api-docs"), chromedp.WaitVisible(".op", chromedp.ByQuery))

	// Four fifths of the way down rather than the last, so the endpoint can reach
	// the top of the window, which is where the reference counts it as read.
	p.run("read an endpoint far down", chromedp.Evaluate(`(() => {
		const ops = [...document.querySelectorAll('.op')];
		window.__reading = ops[Math.floor(ops.length * 0.8)].id;
		document.getElementById(window.__reading).scrollIntoView();
	})()`, nil), chromedp.Poll(`document.querySelector('.index-link[aria-current]')?.getAttribute('href') === '#' + window.__reading`,
		nil, chromedp.WithPollingTimeout(5*time.Second)))

	var shown struct {
		Top       float64 `json:"top"`
		Bottom    float64 `json:"bottom"`
		BoxTop    float64 `json:"boxTop"`
		BoxBottom float64 `json:"boxBottom"`
		PageMoved bool    `json:"pageMoved"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const at = document.querySelector('.index-link[aria-current]').getBoundingClientRect();
		const box = document.querySelector('.docs-side').getBoundingClientRect();
		const read = document.getElementById(window.__reading).getBoundingClientRect();

		return { top: at.top, bottom: at.bottom, boxTop: box.top, boxBottom: box.bottom, pageMoved: read.top > innerHeight / 4 };
	})())`, &shown)

	if shown.Top < shown.BoxTop || shown.Bottom > shown.BoxBottom {
		t.Errorf("the endpoint being read is marked at %.0f to %.0f in an index showing %.0f to %.0f",
			shown.Top, shown.Bottom, shown.BoxTop, shown.BoxBottom)
	}

	if shown.PageMoved {
		t.Error("keeping the mark in sight moved the page away from the endpoint being read")
	}
}

// Back to the application returns to the tab the reference was opened from.
//
// The reference opens in a tab of its own from the token card, and its "Back to
// the application" loaded the application again in that tab: two of it open,
// and the one somebody came from still waiting where they had left it. Asked of
// the tabs the browser has: the reference's is gone afterwards, no other has
// opened, and the application's is the same page it was - a mark left in it
// before is still there, so it was returned to rather than loaded again.
func TestBackToTheApplicationReturnsToTheTabItCameFrom(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.run("open my account", chromedp.Evaluate(`switchView('settings')`, nil),
		p.click(`#settings-tabs [data-card-tab="api"]`))
	p.waitShown(`#token-card a[href="/api-docs"]`)
	p.run("leave a mark", chromedp.Evaluate(`window.__stayed = true`, nil))

	opened := chromedp.WaitNewTarget(p.ctx, func(info *target.Info) bool {
		return strings.HasSuffix(info.URL, "/api-docs")
	})

	p.run("open the reference", p.click(`#token-card a[href="/api-docs"]`))

	var id target.ID

	select {
	case id = <-opened:
	case <-time.After(waitPatience):
		t.Fatal("the reference did not open in a tab of its own")
	}

	docs, cancel := chromedp.NewContext(p.ctx, chromedp.WithTargetID(id))
	defer cancel()

	// Waited for the reference itself, which its script draws: a press on the
	// link before that script has run is a press on a plain link.
	if err := chromedp.Run(docs, chromedp.WaitVisible(".op", chromedp.ByQuery)); err != nil {
		t.Fatalf("the reference never drew itself: %v", err)
	}

	// The tab closes under the press, which chromedp may report as the press
	// failing - or not answer at all: the answer and the tab's going reach it
	// together, and handled the other way round the answer is dropped as one for
	// a tab that is gone, so an unanswered press would wait out the case's whole
	// time. It gets seconds instead; what happened to the tabs is what is asked
	// below.
	pressing, pressed := context.WithTimeout(docs, 5*time.Second)
	defer pressed()

	_ = chromedp.Run(pressing, chromedp.Click(backToTheApplication, chromedp.ByQuery))

	p.waitFor("the reference's tab to close", func() bool {
		for _, page := range p.pages() {
			if page.TargetID == id {
				return false
			}
		}

		return true
	})

	if pages := p.pages(); len(pages) != 1 {
		urls := make([]string, 0, len(pages))
		for _, page := range pages {
			urls = append(urls, page.URL)
		}

		t.Errorf("after going back the browser has %d tabs: %v", len(pages), urls)
	}

	var stayed bool

	p.run("read the mark", chromedp.Evaluate(`window.__stayed === true`, &stayed))

	if !stayed {
		t.Error("the application was loaded again rather than returned to")
	}
}

// Opened on its own - a bookmark, a typed address - the reference has no tab to
// return to, and its way back is the link it always was: the application, in the
// same tab.
func TestBackToTheApplicationFromAReferenceOpenedOnItsOwnLoadsIt(t *testing.T) {
	t.Parallel()

	p := open(t)

	p.run("open the reference", chromedp.Navigate(p.app.BaseURL()+"/api-docs"),
		chromedp.WaitVisible(".op", chromedp.ByQuery))
	p.run("go back", chromedp.Click(backToTheApplication, chromedp.ByQuery),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	if pages := p.pages(); len(pages) != 1 {
		t.Errorf("going back from a reference opened on its own left %d tabs", len(pages))
	}
}

// backToTheApplication is the reference's way back, found by what it links to.
const backToTheApplication = `header nav a[href="/"]`

// pages lists the tabs the browser has open.
func (p *page) pages() []*target.Info {
	p.t.Helper()

	targets, err := chromedp.Targets(p.ctx)
	if err != nil {
		p.t.Fatalf("listing the tabs: %v", err)
	}

	pages := targets[:0]

	for _, info := range targets {
		if info.Type == "page" {
			pages = append(pages, info)
		}
	}

	return pages
}
