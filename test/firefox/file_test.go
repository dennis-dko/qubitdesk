//go:build firefox

package firefox

import (
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// The files of a ticket are shown in Firefox as well: a picture in the text it stands in,
// and over the page by a press; a drawing over the page, read out of the page's own memory;
// and a PDF in a window of its own, which goes with the account that opened it. Firefox
// shows a PDF in a page of its own, which it keeps from the page that opened the window, so
// the browser is asked what the window shows.
func TestAFileOfATicketIsShownInFirefox(t *testing.T) {
	const files = `#ticket-articles .file-mark > button:first-child`

	app := harness.Start(t)
	b := openBrowser(t)

	b.goTo(app.BaseURL())
	signIn(t, b)
	b.goTo(app.BaseURL())
	settleGreeting(b)
	b.eval(`(() => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const files = [{ filename: 'cable.svg', contentType: 'image/svg+xml', content: btoa('<svg xmlns="http://www.w3.org/2000/svg" width="40" height="24"><path d="M4 12h32" stroke="black"/></svg>') },
			{ filename: 'measured.pdf', contentType: 'application/pdf', content: btoa('%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 1 /Kids [3 0 R] >>\nendobj\n' +
				'3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF') },
			{ filename: 'plug.png', contentId: 'plug@page', content: Object.assign(document.createElement('canvas'), { width: 30, height: 20 }).toDataURL().split(',')[1] }];
		api('/queues').then(({ items }) => send('/tickets', { title: 'The cable is loose', queueId: items.find((queue) => queue.name === 'Service Desk').id, body: 'It wobbles.' }))
			.then(({ id }) => send('/tickets/' + id + '/articles', { channel: 'note', subject: 'To look at', bodyHtml: '<p>The plug: <img src="cid:plug@page" alt="the plug"></p>', attachments: files }))
			.then(() => { location.hash = '#tickets/1'; });
		return true;
	})()`)
	b.waitFor(`document.querySelectorAll('`+files+`').length === 2`, "the ticket's files were never listed")
	b.eval(`(() => { document.querySelector('` + files + `').closest('details').open = true; return true; })()`)

	b.waitFor(`document.querySelector('#ticket-articles .prose img')?.naturalWidth === 30`, "the picture never stood in its text")

	for what, look := range map[string]struct{ at, wide string }{
		"the picture": {`#ticket-articles .prose img`, "30"},
		"the drawing": {`#ticket-articles li:nth-child(1) > .file-mark > button`, "40"},
	} {
		b.click(look.at)
		b.waitFor(`document.querySelector('.picture-stage > img')?.naturalWidth === `+look.wide, what+" was never shown")
		b.click(`.picture-card [data-shut]`)
		b.waitFor(`!document.querySelector('.picture-card')`, what+" was never put away")
	}

	b.click(`#ticket-articles li:nth-child(2) > .file-mark > button`)

	if shown := b.windowsBeside(app.BaseURL(), 1); !strings.HasSuffix(strings.Join(shown, " "), "/api/v1/tickets/1/attachments/2/measured.pdf") {
		t.Errorf("beside the page Firefox shows %q, want the PDF under its name", shown)
	}

	b.eval(`(() => { doLogout(); return true; })()`)

	if shown := b.windowsBeside(app.BaseURL(), 0); len(shown) > 0 {
		t.Errorf("after the sign-out Firefox still shows %q", shown)
	}
}

// windowsBeside waits until so many windows show something other than the application's own
// page, and answers the addresses of those there are by then.
func (b *browser) windowsBeside(page string, count int) []string {
	b.t.Helper()

	var shown []string

	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		shown = shown[:0]

		result, _ := b.call("browsingContext.getTree", map[string]any{})["result"].(map[string]any)
		contexts, _ := result["contexts"].([]any)

		for _, each := range contexts {
			context, _ := each.(map[string]any)
			if url, _ := context["url"].(string); url != "about:blank" && !strings.HasPrefix(url, page+"/#") && url != page+"/" {
				shown = append(shown, url)
			}
		}

		if len(shown) == count {
			break
		}
	}

	return shown
}
