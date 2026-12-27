//go:build browser

package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/input"
	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/markuptest"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

const (
	// anArticle is the field the cases here put pictures into: the text of a ticket's next
	// article, which files go along with.
	anArticle = "#form-article text-editor"

	// pictureTool is the tool that puts one in, and has a menu for the one that is selected.
	pictureTool = anArticle + ` [data-tool="picture"]`

	// pictureMenu is what that opens, and writtenBox the box some of its entries open in its place.
	pictureMenu = anArticle + " .text-menu"
	writtenBox  = pictureMenu + " .written-box input"

	// filesBeside names the files chosen beside that text.
	filesBeside = `[...document.querySelector('#form-article').elements.files.files].map((file) => file.name).join()`
)

// textIn is what a page is asked for what stands in one of its editors, the selection
// marked in it. The pictures somebody has put in are called new-1, new-2 and so on there,
// in the order they stand in, because the page makes up their ids.
func textIn(editor string) string {
	return `(() => {
		const { text, sound } = JSON.parse(` + markuptest.EditorHolds(editor) + `);
		const ids = [...new Set(text.match(/picture-[0-9a-z]+@qubitdesk/g))];

		return ids.reduce((said, id, i) => said.replaceAll(id, 'new-' + (i + 1)), text) + (sound ? '' : ' OUT OF SHAPE');
	})()`
}

// openTheTicketWithPictures opens the ticket of aTicketWithPictures as the administrator,
// where its next article is written.
func (p *page) openTheTicketWithPictures() {
	p.t.Helper()

	p.readyAdmin()
	p.makeThroughTheAPI(aTicketWithPictures)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "And the back.")
	p.atRest()
}

// writeIn puts a text into one of the page's editors, the selection marked in it, as if
// somebody had written it.
func (p *page) writeIn(editor, marked string) {
	p.t.Helper()

	var ready bool

	p.evalJSON(markuptest.EditorTakes(editor, marked), &ready)
	p.run("say that it is written", chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).changed()`, editor), nil))
}

// chooseFilesAt presses what has the browser ask for files, and chooses some. The dialog
// itself is waited for: files handed to the field behind it would not notice a press that
// opens none.
func (p *page) chooseFilesAt(selector string, paths ...string) {
	p.t.Helper()

	opened := make(chan cdp.BackendNodeID, 1)
	heard, stop := context.WithCancel(p.ctx)

	defer stop()

	chromedp.ListenTarget(heard, func(event any) {
		if dialog, is := event.(*cdppage.EventFileChooserOpened); is {
			select {
			case opened <- dialog.BackendNodeID:
			default:
			}
		}
	})

	p.run("have the browser hand its dialog over", cdppage.SetInterceptFileChooserDialog(true))
	p.run("press "+selector, p.click(selector))

	select {
	case field := <-opened:
		p.run("choose the files", dom.SetFileInputFiles(paths).WithBackendNodeID(field))
	case <-time.After(waitPatience):
		p.t.Fatalf("a press on %s opened no dialog to choose files in", selector)
	}
}

// chooseFrom presses an entry of the menu a picture has opened, by what it says.
func (p *page) chooseFrom(words string) {
	p.t.Helper()

	p.run("find "+words, chromedp.Evaluate(fmt.Sprintf(`for (const entry of document.querySelectorAll(%q)) entry.toggleAttribute('data-meant', entry.textContent === %q)`,
		pictureMenu+" > button", words), nil))
	p.run("choose "+words, p.click(pictureMenu+" > [data-meant]"))
}

// aFileOfWords is a file that is no picture, called as it is wanted.
func aFileOfWords(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(tempdir.New(t), name)
	if err := os.WriteFile(path, []byte("all is well"), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// The tool asks for files, puts the pictures among them where the cursor is and has any
// other go along beside the text. A picture has a menu of its own then, at the spot it is
// pressed at and under the tool from the keyboard: how wide it is drawn, how it stands among
// the words, what it says to whoever cannot see it, the words under it, and the way out. It
// is sent with the article, in whose text it stands as it stood in the field.
func TestAPictureIsChosenAndChanged(t *testing.T) {
	t.Parallel()

	const (
		picture = anArticle + " img"
		entries = `[...document.querySelectorAll('` + pictureMenu + ` > button')].map((entry) => entry.textContent).join(', ')`
		ticked  = `[...document.querySelectorAll('` + pictureMenu + ` > [aria-checked="true"]')].map((entry) => entry.textContent).join(', ')`
		focused = `document.activeElement.matches('.text-surface') ? 'the text' : document.activeElement.textContent`
		drawn   = `(({ width }) => String(Math.round(width)))(document.querySelector('` + picture + `').getBoundingClientRect())`
	)

	p := open(t)
	p.openTheTicketWithPictures()

	chosen := []string{aPictureFile(t), aFileOfWords(t, "words.txt")}

	p.writeIn(anArticle, `<p>Before| and behind.</p>`)
	p.chooseFilesAt(pictureTool, chosen...)
	p.waitEvaluates("the text", textIn(anArticle), `<p>Before<img src="cid:new-1" alt="me.png">| and behind.</p>`)
	p.waitForText("#toast", "Attached as a file: words.txt")
	p.waitForText(`[data-files-of="article-attach"]`, "words.txt")

	// The very same one is chosen again as well as another would be.
	p.chooseFilesAt(pictureTool, chosen[0])
	p.chooseFilesAt(pictureTool, chosen[0])
	p.waitEvaluates("the text with it twice more", textIn(anArticle),
		`<p>Before<img src="cid:new-1" alt="me.png"><img src="cid:new-2" alt="me.png"><img src="cid:new-3" alt="me.png">| and behind.</p>`)
	p.typeKeys("<Ctrl+z><Ctrl+z>")

	p.run("press the picture", p.click(picture))
	p.waitEvaluates("what its menu offers", entries, "Caption, Alternative text…, In the text, Wrapped, on the left, Wrapped, on the right, On its own, "+
		"Original size, 400 pixels wide, 800 pixels wide, Width in pixels…, Delete the picture")
	p.waitEvaluates("where the focus is", focused, "the text")
	p.waitEvaluates("the tool, with the picture selected", `String(document.querySelector('`+pictureTool+`').classList.contains('on'))`, "true")
	p.typeKeys("<Escape>")
	p.waitGone(pictureMenu)

	for _, tc := range []struct{ ticked, entry, after string }{
		{"In the text, Original size", "400 pixels wide", `<p>Before[<img src="cid:new-1" alt="me.png" width="400">] and behind.</p>`},
		{"In the text, 400 pixels wide", "Wrapped, on the right", `<p>Before[<img src="cid:new-1" alt="me.png" width="400" class="align-right">] and behind.</p>`},
		{"Wrapped, on the right, 400 pixels wide", "Wrapped, on the left", `<p>Before[<img src="cid:new-1" alt="me.png" width="400" class="align-left">] and behind.</p>`},
		{"Wrapped, on the left, 400 pixels wide", "On its own", `<p>Before</p><p>[<img src="cid:new-1" alt="me.png" width="400">]</p><p>and behind.</p>`},
		{"In the text, 400 pixels wide", "800 pixels wide", `<p>Before</p><p>[<img src="cid:new-1" alt="me.png" width="800">]</p><p>and behind.</p>`},
		{"In the text, 800 pixels wide", "Original size", `<p>Before</p><p>[<img src="cid:new-1" alt="me.png">]</p><p>and behind.</p>`},
	} {
		p.run("press the picture before "+tc.entry, p.click(picture))
		p.waitEvaluates("what the menu ticks before "+tc.entry, ticked, tc.ticked)
		p.chooseFrom(tc.entry)
		p.waitEvaluates("the text after "+tc.entry, textIn(anArticle), tc.after)
	}

	p.run("the tool from the keyboard", chromedp.Focus(pictureTool, chromedp.ByQuery))
	p.typeKeys("<Enter>")
	p.waitEvaluates("the entry the keyboard begins at", focused, "In the text")
	p.waitEvaluates("what the menu of a picture on its own offers", entries, "Caption, Alternative text…, In the text, Wrapped, on the left, Wrapped, on the right, "+
		"Original size, 400 pixels wide, 800 pixels wide, Width in pixels…, Delete the picture")
	p.typeKeys("<ArrowDown><Enter>")
	p.waitEvaluates("the text after the keyboard", textIn(anArticle), `<p>Before</p><p>[<img src="cid:new-1" alt="me.png" class="align-left">]</p><p>and behind.</p>`)
	p.waitEvaluates("where the focus is after the keyboard", focused, "the text")

	var wide string

	p.run("how wide it is drawn", chromedp.Evaluate(drawn, &wide))
	p.run("press it for its width", p.click(picture))
	p.chooseFrom("Width in pixels…")
	p.run("wait for the box", chromedp.WaitVisible(writtenBox, chromedp.ByQuery))

	if held := p.value(writtenBox); held != wide {
		t.Errorf("the box of the width begins with %q and the picture is drawn %s wide", held, wide)
	}

	p.typeKeys("5<Enter>")

	if refused := p.refusalOf(writtenBox); refused == "" || !p.visible(pictureMenu) {
		t.Errorf("a width of 5 is refused with %q", refused)
	}

	p.typeKeys("<Ctrl+a>250<Enter>")
	p.waitEvaluates("the text after its width", textIn(anArticle), `<p>Before</p><p>[<img src="cid:new-1" alt="me.png" width="250" class="align-left">]</p><p>and behind.</p>`)

	for _, tc := range []struct{ typed, alt string }{{"<Ctrl+a><Backspace>", "me.png"}, {" The  lamp ", "The lamp"}} {
		p.run("press it for its words", p.click(picture))
		p.chooseFrom("Alternative text…")
		p.run("wait for the box", chromedp.WaitVisible(writtenBox, chromedp.ByQuery))
		p.typeKeys(tc.typed + "<Enter>")
		p.waitEvaluates("the text after its words", textIn(anArticle),
			`<p>Before</p><p>[<img src="cid:new-1" alt="`+tc.alt+`" width="250" class="align-left">]</p><p>and behind.</p>`)
	}

	p.run("press it for the words under it", p.click(picture))
	p.chooseFrom("Caption")
	p.typeKeys("Fig. 1")

	const whole = `<p>Before</p><p><img src="cid:new-1" alt="The lamp" width="250"></p><figcaption>Fig. 1|</figcaption><p>and behind.</p>`

	p.waitEvaluates("the text with a caption", textIn(anArticle), whole)
	p.run("press it once more", p.click(picture))
	p.chooseFrom("Delete the picture")
	p.waitEvaluates("the text without it", textIn(anArticle), `<p>Before</p><p>|</p><figcaption>Fig. 1</figcaption><p>and behind.</p>`)
	p.typeKeys("<Ctrl+z>")
	p.waitEvaluates("the picture brought back", textIn(anArticle), `<p>Before</p><p>[<img src="cid:new-1" alt="The lamp" width="250">]</p><figcaption>Fig. 1</figcaption><p>and behind.</p>`)

	p.saveShot(t, "textpicture.png")
	p.run("write the article", p.click(`#form-article button[type="submit"]`))
	p.waitForText("#ticket-articles", "Fig. 1")
	p.run("fold it out", chromedp.Evaluate(`document.querySelector('#ticket-articles > li:last-child details').open = true`, nil))
	p.waitEvaluates("the picture in the article", picturesIn("#ticket-articles > li:last-child"), "The lamp 600 250 none")
	p.waitEvaluates("the field once it is written", textIn(anArticle)+` + `+filesBeside, `<p>|</p>`)

	if got, want := p.filesOfTheNewest(1), "me.png image/png in the text, words.txt text/plain"; got != want {
		t.Errorf("with the article went %q, want %q", got, want)
	}
}

// filesOfTheNewest is what came with the article written last in a ticket.
func (p *page) filesOfTheNewest(ticket int) string {
	p.t.Helper()

	var files string

	p.awaitJSON(fmt.Sprintf(`api('/tickets/%d/articles').then(({ items }) => items.at(-1).attachments
		.map(({ filename, contentType, contentId }) => filename + ' ' + contentType + (contentId ? ' in the text' : '')).sort().join(', '))`, ticket), &files)

	return files
}

// brought is what somebody pastes: files, called after what is in them - a picture, a broken
// one, a drawing or words - and of the type a system goes by, which is what they end with,
// and the markup and the words that come with them.
type brought struct {
	Files  []string `json:"files"`
	Markup string   `json:"markup"`
	Words  string   `json:"words"`
}

// bring pastes something into an editor and waits until that has read it.
func (p *page) bring(editor string, given brought) {
	p.t.Helper()
	p.pasteInto(editor, given)
	p.awaitJSON(fmt.Sprintf(`document.querySelector(%q).reading`, editor), nil)
}

// pasteInto has an editor take in what somebody pastes, whose files it goes on reading. The
// clipboard is one of the page's own: the machine's is somebody's.
func (p *page) pasteInto(editor string, given brought) {
	p.t.Helper()

	written, err := json.Marshal(given)
	if err != nil {
		p.t.Fatal(err)
	}

	p.awaitJSON(fmt.Sprintf(`(async () => {
		const editor = document.querySelector(%q);
		const { files, markup, words } = %s;
		const data = new DataTransfer();
		const made = {
			picture: () => new Promise((made) => Object.assign(document.createElement('canvas'), { width: 30, height: 20 }).toBlob(made)),
			broken: () => new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10, 0, 0]),
			drawing: () => '<svg xmlns="http://www.w3.org/2000/svg"/>',
			words: () => 'all is well',
		};
		const types = { png: 'image/png', svg: 'image/svg+xml', txt: 'text/plain' };

		for (const name of files ?? []) data.items.add(new File([await made[/^[a-z]+/.exec(name)[0]]()], name, { type: types[name.split('.').at(-1)] }));
		if (markup) data.setData('text/html', markup);
		if (words) data.setData('text/plain', words);
		editor.surface.dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: data }));
	})()`, editor, written), nil)
}

// What is pasted goes into the text where a text can show it and beside it where not,
// whatever it is called: pictures into it, the first where the cursor is, and drawings, words
// and what only begins as a picture does among the files - and all of them there from a
// listing. Markup that comes with a picture says what it shows, cells that come with one of
// them are the cells, and a picture held in the markup itself is taken out of it. An address
// is no picture, whosever it is: a stranger's would tell its owner who reads the text, and
// one of this server's would put a file into it that whoever had it copied here could not
// see. Only what was copied on this page is taken from where it stands.
func TestWhatIsPastedGoesIntoTheTextOrBesideIt(t *testing.T) {
	t.Parallel()

	const (
		front = `src="/api/v1/tickets/1/attachments/1/front.png"`
		back  = `src="/api/v1/tickets/1/attachments/3/back.png"`
		held  = `b<img src="data:image/png;base64,R0lGODlhAQABAAAAACw=" alt="c" width="40">d` // a gif, whatever it says
	)

	p := open(t)
	p.openTheTicketWithPictures()

	for _, tc := range []struct {
		what, before string
		copied       []int // the articles copied on this page before, one after another
		given        brought
		after        string
		beside       string
	}{
		{"a screenshot", `<p>a|d</p>`, nil, brought{Files: []string{"picture.png"}}, `<p>a<img src="cid:new-1" alt="picture.png">|d</p>`, ""},
		{"files with their names", `<p>a[b]d</p>`, nil,
			brought{Files: []string{"picture 1.png", "words.txt", "picture 2.png"}, Words: "picture 1.png\nwords.txt\npicture 2.png"},
			`<p>a<img src="cid:new-1" alt="picture 1.png"></p><p><img src="cid:new-2" alt="picture 2.png">|d</p>`, "words.txt"},
		{"files called something else", `<p>a|</p>`, nil, brought{Files: []string{"picture.txt", "words.png", "broken.png", "drawing.svg"}},
			`<p>a<img src="cid:new-1" alt="picture.txt">|</p>`, "words.png,broken.png,drawing.svg"},
		{"a picture copied elsewhere", `<p>a|</p>`, nil, brought{Files: []string{"picture.png"}, Markup: `<meta charset="utf-8"><img src="https://example.com/c.png" alt="The  cable">`},
			`<p>a<img src="cid:new-1" alt="The cable">|</p>`, ""},
		{"cells with a picture of them", `<p>a|</p>`, nil,
			brought{Files: []string{"picture.png"}, Markup: `<table><tr><td>1</td><td>2</td></tr></table>`, Words: "1\t2"},
			`<p>a</p><table><tbody><tr><td><p>1</p></td><td><p>2|</p></td></tr></tbody></table><p><br></p>`, ""},
		{"a picture into a listing", `<pre>a|</pre><p>b</p>`, nil, brought{Files: []string{"picture.png"}}, `<pre>a|</pre><p>b</p>`, "picture.png"},
		{"a picture held in the markup", `<p>a|</p>`, nil,
			brought{Markup: held}, `<p>ab<img src="cid:new-1" alt="c" width="40">d|</p>`, ""},
		{"one the text has already", `<p>a|</p>`, nil, brought{Markup: `b<img src="` + markuptest.PictureAddress + `" alt="c">d`}, `<p>ab<img src="cid:1" alt="c">d|</p>`, ""},
		{"a drawing held in the markup", `<p>a|</p>`, nil, brought{Markup: `b<img src="data:image/svg+xml;base64,PHN2Zy8+" alt="c">d`}, `<p>ab[c]d|</p>`, ""},
		{"a stranger's address", `<p>a|</p>`, nil, brought{Markup: `b<img src="https://example.com/c.png" alt="c">d`}, `<p>ab[c]d|</p>`, ""},
		{"an address here", `<p>a|</p>`, nil, brought{Markup: `b<img ` + front + ` alt="c">d`}, `<p>ab[c]d|</p>`, ""},
		{"an address here with its id", `<p>a|</p>`, nil, brought{Markup: `b<img data-cid="front@page" ` + front + ` alt="c">d`}, `<p>ab[c]d|</p>`, ""},
		{"what was copied here", `<p>a|</p>`, []int{1}, brought{Markup: `b<img data-cid="front@page" ` + front + ` alt="the front" width="120">d`},
			`<p>ab<img src="cid:new-1" alt="the front" width="120">d|</p>`, ""},
		{"what was copied here before something else", `<p>a|</p>`, []int{1, 2}, brought{Markup: `b<img data-cid="front@page" ` + front + ` alt="c">d`}, `<p>ab[c]d|</p>`, ""},
		{"the id of one that was, at another's address", `<p>a|</p>`, []int{1}, brought{Markup: `b<img data-cid="front@page" ` + back + ` alt="c">d`}, `<p>ab[c]d|</p>`, ""},
	} {
		p.run("begin again", chromedp.Evaluate(`document.querySelector('#form-article').reset(); forgetPictures()`, nil))

		for _, article := range tc.copied {
			p.copyTheArticle(fmt.Sprintf(`[data-article="%d"]`, article))
		}

		p.writeIn(anArticle, tc.before)
		p.bring(anArticle, tc.given)
		p.waitEvaluates("the text after "+tc.what, textIn(anArticle), tc.after)
		p.waitEvaluates("the files beside it after "+tc.what, filesBeside, tc.beside)
	}

	p.writeIn(anArticle, `<p>|</p>`)
	p.bring(anArticle, brought{Markup: held})
	p.run("write it", p.click(writeTheArticle))
	p.waitEvaluates("the field once it is written", textIn(anArticle), `<p>|</p>`)

	if got, want := p.filesOfTheNewest(1), "Picture.gif image/gif in the text"; got != want {
		t.Errorf("with a picture held in the markup went %q, want %q", got, want)
	}
}

// copyTheArticle selects the text of an article of the ticket that is open, whose card is
// out, and says that it is copied, as the browser would, without anything on the machine's
// clipboard.
func (p *page) copyTheArticle(card string) {
	p.t.Helper()

	p.run("copy "+card, chromedp.Evaluate(fmt.Sprintf(`(() => {
		const text = document.querySelector(%q);
		getSelection().selectAllChildren(text);
		text.dispatchEvent(new ClipboardEvent('copy', { bubbles: true, cancelable: true, clipboardData: new DataTransfer() }));
	})()`, "#ticket-articles > "+card+" .prose"), nil))
}

// Files dragged from the desktop go in where they are let go, and a folder, which nobody can
// read, is refused by its name, as a file is that has gone by the time it is sent. A text
// that takes none has the browser refuse them, rather than leave the page for what was let
// go over it, and says so of one that is pasted.
func TestFilesAreLetGoWhereTheyBelong(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTheTicketWithPictures()

	letGo := func(editor string, paths ...string) {
		t.Helper()

		var at struct{ X, Y float64 }

		p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
			const line = document.querySelector(%q).surface.lastElementChild;
			line.scrollIntoView({ block: 'center' });
			const { left, top, height } = line.getBoundingClientRect();
			return { X: left + 1, Y: top + height / 2 };
		})())`, editor), &at)

		data := &input.DragData{Items: []*input.DragDataItem{}, Files: paths, DragOperationsMask: 1}

		for _, step := range []input.DispatchDragEventType{input.DragEnter, input.DragOver, input.Drop} {
			p.run("drag files: "+string(step), input.DispatchDragEvent(step, at.X, at.Y, data))
		}
	}

	folder := filepath.Join(tempdir.New(t), "holiday")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}

	p.writeIn(anArticle, `<p>ab|</p><p>cd</p>`)
	letGo(anArticle, folder)
	p.waitForText("#toast", "holiday cannot be read.")

	words := aFileOfWords(t, "words.txt")

	letGo(anArticle, aPictureFile(t), words)
	p.waitEvaluates("the text once they are let go", textIn(anArticle), `<p>ab</p><p><img src="cid:new-1" alt="me.png">|cd</p>`)
	p.waitEvaluates("the files beside it", filesBeside, "words.txt")

	// One that has gone from the disk by the time it is sent.
	if err := os.Remove(words); err != nil {
		t.Fatal(err)
	}

	p.run("write the article", p.click(`#form-article button[type="submit"]`))
	p.waitForText("#toast", "words.txt cannot be read.")
	p.waitEvaluates("the text that was not sent", textIn(anArticle), `<p>ab</p><p><img src="cid:new-1" alt="me.png">|cd</p>`)

	p.openTheEditor()
	p.writeIn(theEditor, `<p>ab|</p><p>cd</p>`)
	letGo(theEditor, aPictureFile(t))
	p.bring(theEditor, brought{Files: []string{"picture.png"}})
	p.waitForText("#toast", "This text takes neither pictures nor files.")
	p.expectInTheEditor("files over a text that takes none", `<p>ab|</p><p>cd</p>`)

	if p.count(theEditor+` [data-tool="picture"]`) > 0 {
		t.Error("a text that takes no pictures has the tool for one")
	}
}
