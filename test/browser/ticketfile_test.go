//go:build browser

package browser

import (
	"archive/zip"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// aTicketWithFiles opens "The printer jams" for Carl Carter, who has the portal: a report
// came with its second article, and three files with its third, two of them under names a
// folder on Windows could not hold beside the others.
const aTicketWithFiles = `
	const carl = await send('/contacts', { name: 'Carl Carter', email: 'carl@example.com' });
	await api('/contacts/' + carl.id + '/portal-access', { method: 'PUT', body: JSON.stringify({ password: 'initial-password-1' }) });

	const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
	const file = (filename, said) => ({ filename, contentType: 'text/plain', content: btoa(said) });
	const { id } = await send('/tickets', { title: 'The printer jams', queueId: desk.id, body: 'It jams.', contactId: carl.id, customerVisible: true });
	const write = (subject, ...attachments) => send('/tickets/' + id + '/articles', { channel: 'note', customerVisible: true, subject, body: 'See the files.', attachments });

	await write('The report', file('report 10.txt', 'The roller is worn.'));
	await write('The photos', file('roller.txt', 'before'), file('Roller.txt', 'after'), file('Prüfung: Walze?.txt', 'passed'));
`

// allFiles is the button that saves every file of an article, by the words on it.
const allFiles = `[...document.querySelectorAll('.conversation button')].filter((button) => button.textContent === 'Download all attachments')`

// takeDownloads has the browser save what it downloads into a folder of the case's own.
func (p *page) takeDownloads(t *testing.T) string {
	t.Helper()

	into := tempdir.New(t)

	p.run("take downloads here", browser.SetDownloadBehavior(browser.SetDownloadBehaviorBehaviorAllow).
		WithDownloadPath(filepath.FromSlash(into)).WithEventsEnabled(true))

	return into
}

// archiveIn waits for an archive to be saved in a folder, takes it away for the next one
// and answers its name, what each file in it says and when that came.
func archiveIn(t *testing.T, into string) (name string, said, came map[string]string) {
	t.Helper()

	saved := waitForDownload(t, into, ".zip")

	archive, err := zip.OpenReader(saved)
	if err != nil {
		t.Fatalf("opening %s: %v", filepath.Base(saved), err)
	}

	said, came = map[string]string{}, map[string]string{}

	for _, file := range archive.File {
		if file.NonUTF8 {
			t.Errorf("the archive does not say that %q is written in UTF-8", file.Name)
		}

		content, err := file.Open()
		if err != nil {
			t.Fatalf("opening %q in the archive: %v", file.Name, err)
		}

		words, err := io.ReadAll(content)
		if err != nil {
			t.Errorf("reading %q in the archive: %v", file.Name, err)
		}

		_ = content.Close()
		said[file.Name], came[file.Name] = string(words), file.Modified.Format("2006-01-02 15:04")
	}

	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(saved); err != nil {
		t.Fatal(err)
	}

	return filepath.Base(saved), said, came
}

// The files of an article are saved with one press where there are several, by whoever
// reads the ticket: as one archive named after it, each file with what it says and the
// moment it came, under its own name or the nearest a folder can hold beside the others.
func TestTheFilesOfAnArticleAreSavedTogether(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketWithFiles)

	into := p.takeDownloads(t)

	var then string

	p.awaitJSON(`api('/tickets/1/articles').then((page) => {
		const { day, time } = dayAndTimeIn(page.items.at(-1).createdAt, readerZone());

		return day + ' ' + time;
	})`, &then)

	want := map[string]string{"roller.txt": "before", "Roller (2).txt": "after", "Prüfung_ Walze_.txt": "passed"}

	savedByOnePress := func(reader, conversation string) {
		t.Helper()

		p.waitForText(conversation, "The photos")
		p.waitEvaluates("how many articles offer all their files to "+reader, `String(`+allFiles+`.length)`, "1")
		p.run("save them all", chromedp.Evaluate(allFiles+`[0].closest('details').open = true`, nil),
			chromedp.Evaluate(allFiles+`[0].click()`, nil))

		name, said, came := archiveIn(t, into)

		if !regexp.MustCompile(`^20\d{14}-Attachments-20\d\d-\d\d-\d\d\.zip$`).MatchString(name) {
			t.Errorf("the archive %s saved is called %q, want the ticket's number, what it holds and the day", reader, name)
		}

		if !maps.Equal(said, want) {
			t.Errorf("the archive %s saved holds %q, want %q", reader, said, want)
		}

		for file, moment := range came {
			if moment != then {
				t.Errorf("%q in the archive %s saved came %s, want %s as the article did", file, reader, moment, then)
			}
		}
	}

	p.goToAddress("tickets/1")
	savedByOnePress("an agent", "#ticket-articles")

	p.enterThePortalAs("carl@example.com")
	p.goToAddress("portal/1")
	savedByOnePress("the customer", "#portal-conversation")
}

// A file that cannot be had is named with the reason, and nothing is saved that lacks it,
// neither from an article nor from the list of the ticket's files. The button is off while
// the files are on their way, and has its focus back afterwards.
func TestNoArchiveIsSavedWithoutOneOfItsFiles(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketWithFiles)

	into := p.takeDownloads(t)

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "The photos")

	// The second to be asked for is one the ticket does not have, and takes its time to say so.
	p.run("lose a file", chromedp.Evaluate(`(() => {
		const server = reach;

		reach = async (url, options) => {
			if (!url.includes('/attachments/') || (window.asked += 1) !== 2) return server(url, options);

			await new Promise((answer) => { window.answerIt = answer; });

			return server(url.replace(/\d+$/, '999'), options);
		};
	})()`, nil))
	p.run("open the article", chromedp.Evaluate(allFiles+`[0].closest('details').open = true`, nil))

	for _, from := range []struct {
		button string
		files  int
	}{
		{`#ticket-articles [data-article="3"] .row > button`, 3},
		{`#ticket-files .bulk-bar > [data-for-ticked]`, 4},
	} {
		if from.files == 4 {
			p.showTabOf("#ticket-files")
			p.run("tick every file", p.click("#table-ticket-file .pick-all"))
			p.waitShown(from.button)
		}

		p.run("save them from the keyboard", chromedp.Evaluate(`window.asked = 0; window.answerIt = null`, nil),
			chromedp.Focus(from.button, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
		p.waitEvaluates("whether the button is off while they are fetched",
			`String(Boolean(window.answerIt) && document.querySelector('`+from.button+`').disabled)`, "true")
		p.run("answer", chromedp.Evaluate(`window.answerIt()`, nil))
		p.waitForText("#toast", "roller.txt: attachment with id 999 not found")

		if focused := p.focusOnceBack(from.button); focused != from.button {
			t.Errorf("after the refusal the focus is on %q rather than on the button that was pressed", focused)
		}

		p.run("save them again", chromedp.Evaluate(`for (const note of document.querySelectorAll('#toast > *')) note.remove()`, nil), p.click(from.button))

		if _, said, _ := archiveIn(t, into); len(said) != from.files {
			t.Errorf("once every file is there the archive holds %q, want all %d", said, from.files)
		}

		if left, err := os.ReadDir(into); err != nil || len(left) != 0 {
			t.Errorf("without one of its files an archive was saved all the same: %v, %v", left, err)
		}
	}
}

// drawFilesOfTwoArticles draws three articles into the agent's open ticket, the first with
// two files and the last with one, and says what the list of them shows: the words of its
// tab, its headings and every line, the moments named after their articles.
const drawFilesOfTwoArticles = `(() => {
	const written = { sender: 'agent', channel: 'note', authorId: 90, authorName: 'Ann Agent', body: 'See the files.' };
	const then = { first: '2026-08-03T10:00:00Z', last: '2026-08-05T10:00:00Z' };

	drawTicketDetail(openTicketShown, [
		{ ...written, id: 21, createdAt: then.first, attachments: [{ id: 1, filename: 'photo 10.jpg', size: 2411725 }, { id: 2, filename: 'photo 9.jpg', size: 9 }] },
		{ ...written, id: 22, createdAt: '2026-08-04T10:00:00Z' },
		{ ...written, id: 23, createdAt: then.last, attachments: [{ id: 3, filename: 'Prüfung.pdf', size: 45056 }] },
	], []);

	const said = (row) => [...row.cells].map((cell) => cell.textContent).filter(Boolean).join(' | ');
	const lines = [document.querySelector('#ticket-tab-files').textContent, ...[...document.querySelectorAll('#table-ticket-file tr')].map(said)];

	return JSON.stringify(lines.map((line) => Object.entries(then).reduce((all, [name, moment]) => all.replace(fmtMoment(moment), name), line)));
})()`

// The files of a ticket are listed on a tab of their own, which says how many there are:
// those of the latest article first and by their names within one, each with its size, when
// it came and the way to its article. They go with their ticket, and with who read it.
func TestATicketsFilesAreListedWithTheWayToTheirArticle(t *testing.T) {
	t.Parallel()

	const (
		read = `(() => {
			const card = document.querySelector('[data-article="21"]');
			return [card.querySelector('details').open, document.activeElement === card.querySelector('summary')].join(' ');
		})()`
		listed = `[...document.querySelectorAll('#ticket-tab-files, #table-ticket-file tbody, #ticket-files .bulk-bar.shown')].map((part) => part.textContent.trim()).filter(Boolean).join(' | ')`
	)

	p := open(t)
	p.openTicketWith("null")

	for _, reads := range []struct {
		language string
		want     []string
	}{
		{"de", []string{"Anhänge (3)", "Dateiname | Dateigröße | Erstellt am | Artikel",
			"Prüfung.pdf | 44 kB | last | #3", "photo 9.jpg | 1 kB | first | #1", "photo 10.jpg | 2,3 MB | first | #1"}},
		{"en", []string{"Attachments (3)", "File name | File size | Created | Article",
			"Prüfung.pdf | 44 kB | last | #3", "photo 9.jpg | 1 kB | first | #1", "photo 10.jpg | 2.3 MB | first | #1"}},
	} {
		p.chooseLanguage(reads.language)

		var got []string

		p.evalJSON(drawFilesOfTwoArticles, &got)

		if !slices.Equal(got, reads.want) {
			t.Errorf("in %q the files are listed as\n%s\nwant\n%s", reads.language, strings.Join(got, "\n"), strings.Join(reads.want, "\n"))
		}
	}

	p.showTabOf("#ticket-files")
	p.run("to the article a file came with", p.click(`#table-ticket-file [aria-label="Go to article #1"]`))
	p.waitEvaluates("whether its card is open and has the focus", read, "true true")

	p.run("tick a file", p.click(`[aria-label="Select: Prüfung.pdf"]`))
	p.waitForText("#ticket-files .bulk-bar.shown", "1 selected")
	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "Beta printer")
	p.waitEvaluates("the files of the next ticket", listed, "Attachments (0) | No attachments yet.")

	p.run("files for the next one", chromedp.Evaluate(drawFilesOfTwoArticles, nil))
	p.showTabOf("#ticket-files")
	p.run("tick one of them", p.click(`[aria-label="Select: Prüfung.pdf"]`))
	p.waitForText("#ticket-files .bulk-bar.shown", "1 selected")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.waitEvaluates("the files left for whoever signs in next", listed, "Attachments")
}

// A file in the list is saved by a press on its name, and those that are ticked at once: as
// one archive, or as itself where it is one. They stay ticked.
func TestTickedFilesOfATicketAreSavedTogether(t *testing.T) {
	t.Parallel()

	const together = `#ticket-files .bulk-bar.shown > [data-for-ticked]`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketWithFiles)

	into := p.takeDownloads(t)

	theRoller := func(how string) {
		t.Helper()

		saved := waitForDownload(t, into, ".txt")

		if said, err := os.ReadFile(saved); filepath.Base(saved) != "roller.txt" || string(said) != "before" || err != nil {
			t.Errorf("%s, %q was saved with %q in it, %v", how, filepath.Base(saved), said, err)
		}

		if err := os.Remove(saved); err != nil {
			t.Fatal(err)
		}
	}

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "The photos")
	p.showTabOf("#ticket-files")
	p.run("press the name of one of an article's three", chromedp.Click(`//table[@id="table-ticket-file"]//button[text()="roller.txt"]`, chromedp.BySearch))
	theRoller("with a press on its name")

	p.run("tick two of them", p.click(`[aria-label="Select: roller.txt"]`), p.click(`[aria-label="Select: report 10.txt"]`))
	p.waitForText("#ticket-files .bulk-bar.shown", "2 selected")

	if said := p.text(together); said != "Bulk download" {
		t.Errorf("ticked files are offered %q", said)
	}

	p.run("save them", p.click(together))

	want := map[string]string{"roller.txt": "before", "report 10.txt": "The roller is worn."}

	if _, said, _ := archiveIn(t, into); !maps.Equal(said, want) {
		t.Errorf("two ticked files are saved as %q, want %q", said, want)
	}

	p.waitForText("#ticket-files .bulk-bar.shown", "2 selected")
	p.run("one of them alone", p.click(`[aria-label="Select: report 10.txt"]`))
	p.waitForText("#ticket-files .bulk-bar.shown", "1 selected")
	p.run("save it", p.click(together))
	theRoller("ticked alone")
}

// On a telephone a file is its tick box, its name and the way to its article on one line,
// however long the name, and under the name its size and when it came. What is ticked is
// said on a bar no wider than the list.
func TestOnATelephoneATicketsFilesAreReadDown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith("null")
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.evalJSON(strings.Replace(drawFilesOfTwoArticles, "'Prüfung.pdf'", "'projector'.repeat(12) + '.pdf'", 1), new([]string))
	p.showTabOf("#ticket-files")
	p.run("tick them all", p.click("#table-ticket-file .pick-all"))
	p.waitShown("#ticket-files .bulk-bar")

	type place struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page, Box, List              int
		All, Heading                         place
		Pick, Name, Article, Size, Came, Bar place
	}

	p.evalJSON(`JSON.stringify((() => {
		const box = document.querySelector('#table-ticket-file').parentElement;
		const row = box.querySelector('tbody tr');
		const at = (part) => {
			const { left, right, top, bottom } = part.getBoundingClientRect();
			return { Left: Math.round(left), Right: Math.round(right), Top: Math.round(top), Bottom: Math.round(bottom) };
		};
		const cell = (column) => at(row.querySelector('[data-column="' + column + '"]'));
		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, Box: box.clientWidth, List: box.scrollWidth,
			All: at(box.querySelector('thead .pick-hit')), Heading: at(box.querySelector('thead [data-column="file"]')),
			Pick: at(row.querySelector('.pick-hit')), Name: cell('file'), Article: cell('article'), Size: cell('size'), Came: cell('created'),
			Bar: at(document.querySelector('#ticket-files .bulk-bar')) };
	})())`, &seen)

	if seen.Page > seen.Window || seen.List > seen.Box || seen.Bar.Right-seen.Bar.Left > seen.Box {
		t.Errorf("a window %d pixels wide holds a page of %d, and a list's box of %d a list of %d over a bar at %+v", seen.Window, seen.Page, seen.Box, seen.List, seen.Bar)
	}

	if seen.All.Left != seen.Pick.Left || seen.All.Right > seen.Heading.Left {
		t.Errorf("the box that ticks them all stands at %+v, over a file's own at %+v and beside its heading at %+v", seen.All, seen.Pick, seen.Heading)
	}

	if across := []int{seen.Pick.Left, seen.Pick.Right, seen.Name.Left, seen.Name.Right, seen.Article.Left}; !slices.IsSorted(across) ||
		seen.Pick.Top >= seen.Name.Bottom || seen.Article.Top >= seen.Name.Bottom || seen.Size.Top < seen.Name.Bottom ||
		seen.Size.Left != seen.Name.Left || seen.Came.Top != seen.Size.Top || seen.Came.Left < seen.Size.Right {
		t.Errorf("the tick box, the name, the way to the article, the size and the moment stand at %+v, %+v, %+v, %+v and %+v",
			seen.Pick, seen.Name, seen.Article, seen.Size, seen.Came)
	}

	if small := p.tooSmallToPress("#ticket-files"); len(small) > 0 {
		t.Errorf("these are too small for a finger: %q", small)
	}

	p.saveShot(t, "ticketfile-phone.png")
}
