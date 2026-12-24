//go:build browser

package browser

import (
	"archive/zip"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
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

// A file that cannot be had is named with the reason, and nothing is saved that lacks it.
// The button is off while the files are on their way, and has its focus back afterwards.
func TestNoArchiveIsSavedWithoutOneOfItsFiles(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aTicketWithFiles)

	into := p.takeDownloads(t)

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "The photos")

	// The second of three is one the ticket does not have, and takes its time to say so.
	p.run("lose a file", chromedp.Evaluate(`(() => {
		const server = reach;
		let asked = 0;

		reach = async (url, options) => {
			if (!url.includes('/attachments/') || (asked += 1) !== 2) return server(url, options);

			await new Promise((answer) => { window.answerIt = answer; });

			return server(url.replace(/\d+$/, '999'), options);
		};
	})()`, nil))

	const button = `#ticket-articles [data-article="3"] .row > button`

	p.run("save them all from the keyboard", chromedp.Evaluate(allFiles+`[0].closest('details').open = true`, nil),
		chromedp.Focus(button, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
	p.waitEvaluates("whether the button is off while they are fetched",
		`String(Boolean(window.answerIt) && document.querySelector('`+button+`').disabled)`, "true")
	p.run("answer", chromedp.Evaluate(`window.answerIt()`, nil))
	p.waitForText("#toast", "roller.txt: attachment with id 999 not found")

	if focused := p.focusOnceBack(button); focused != button {
		t.Errorf("after the refusal the focus is on %q rather than on the button that was pressed", focused)
	}

	p.run("save them all again", p.click(button))

	if _, said, _ := archiveIn(t, into); len(said) != 3 {
		t.Errorf("once every file is there the archive holds %q, want all three", said)
	}

	if left, err := os.ReadDir(into); err != nil || len(left) != 0 {
		t.Errorf("without one of its files an archive was saved all the same: %v, %v", left, err)
	}
}
