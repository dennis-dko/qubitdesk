//go:build browser

package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// A file chosen with an article is named beside the chooser, attached once the
// article is written, listed under it with its size, which for a file of a few
// words is a kilobyte rather than none, and saved under the name it came with -
// not the dated name an export gets.
func TestAFileChosenWithAnArticleIsListedAndSavedUnderItsName(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	report := filepath.Join(tempdir.New(t), "jam report.txt")
	if err := os.WriteFile(report, []byte("The roller is worn."), 0o600); err != nil {
		t.Fatal(err)
	}

	var made bool

	p.awaitJSON(`(async () => {
		const queue = (await api('/queues')).items[0];
		await api('/tickets', { method: 'POST', body: JSON.stringify(
			{ title: 'Printer', queueId: queue.id, body: 'It jams.' }) });
		await refreshAll();
		return true;
	})()`, &made)

	p.openTicketTitled("Printer")

	p.run("choose the report", chromedp.SetUploadFiles(`#form-article [name="files"]`, []string{report}, chromedp.ByQuery))
	p.waitForText(`[data-files-of="article-attach"]`, "jam report.txt")

	p.run("write in it",
		chromedp.SetValue(`#form-article [name="body"]`, "The report is attached.", chromedp.ByQuery),
		p.click(`#form-article button[type="submit"]`))
	p.waitForText("#ticket-articles", "jam report.txt")

	if listed := p.text("#ticket-articles .file-marks"); listed != "jam report.txt 1 kB" {
		t.Errorf("the report is listed as %q, want its name and a kilobyte", listed)
	}

	if left := p.text(`[data-files-of="article-attach"]`); left != "" {
		t.Errorf("after the article was written the form still names %q", left)
	}

	into := tempdir.New(t)

	p.run("take downloads here", browser.SetDownloadBehavior(browser.SetDownloadBehaviorBehaviorAllow).
		WithDownloadPath(filepath.FromSlash(into)).WithEventsEnabled(true))
	p.run("save the report", chromedp.Evaluate(`[...document.querySelectorAll('#ticket-articles .file-marks button')]
		.find((button) => button.textContent.startsWith('jam report.txt')).click()`, nil))

	saved := waitForDownload(t, into, ".txt")

	if name := filepath.Base(saved); name != "jam report.txt" {
		t.Errorf("the report was saved as %q, want the name it came with", name)
	}

	if content, err := os.ReadFile(saved); err != nil || string(content) != "The roller is worn." {
		t.Errorf("the saved report reads %q, %v", content, err)
	}
}

// The files chosen for an article are named beside the button that chose them, and a
// name with nowhere to break folds there: on a telephone it ran past the form and
// made the page wider than the screen.
func TestALongNameOfAChosenFileStaysInItsForm(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`
		const queue = (await api('/queues')).items[0];
		await send('/tickets', { title: 'Printer', queueId: queue.id, body: 'It jams.' });`)

	report := filepath.Join(tempdir.New(t), strings.Repeat("printer", 14)+".txt")
	if err := os.WriteFile(report, []byte("The roller is worn."), 0o600); err != nil {
		t.Fatal(err)
	}

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.goToAddress("tickets/1")
	p.waitShown("#form-article")
	p.run("choose the report", chromedp.SetUploadFiles(`#form-article [name="files"]`, []string{report}, chromedp.ByQuery))
	p.waitForText(`[data-files-of="article-attach"]`, filepath.Base(report))

	var past float64

	p.run("measure it", chromedp.Evaluate(`document.querySelector('[data-files-of="article-attach"]').getBoundingClientRect().right
		- document.querySelector('#form-article').getBoundingClientRect().right`, &past))

	if past > 0 {
		t.Errorf("the name of the file chosen runs %.0f pixels past the form it was chosen in", past)
	}
}

// An article whose file is refused is not written. The files go with the
// article in the request that writes it, so a refusal leaves nothing written
// and the text where it was typed, for the file to be taken off and the article
// written once - where the article used to be written first and the file
// refused after it, with the text gone from the form.
func TestAnArticleWhoseFileIsRefusedIsNotWritten(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	empty := filepath.Join(tempdir.New(t), "empty.txt")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	p.makeThroughTheAPI(`
		const queue = (await api('/queues')).items[0];
		await send('/tickets', { title: 'Printer', queueId: queue.id, body: 'It jams.' });`)

	p.run("open the tickets", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.openTicketTitled("Printer")

	p.run("choose an empty file", chromedp.SetUploadFiles(`#form-article [name="files"]`, []string{empty}, chromedp.ByQuery))
	p.waitForText(`[data-files-of="article-attach"]`, "empty.txt")
	p.run("write in it",
		chromedp.SendKeys(`#form-article .text-surface`, "The report is attached.", chromedp.ByQuery),
		p.click(`#form-article button[type="submit"]`))
	p.waitForText("#toast", "no file was uploaded")
	p.atRest()

	if got := p.text("#ticket-articles"); strings.Contains(got, "The report is attached.") {
		t.Errorf("an article whose file was refused was written: %q", got)
	}

	if got := p.value(`#form-article [name="body"]`); got != "The report is attached." {
		t.Errorf("after the refusal the text reads %q, want it where it was typed", got)
	}
}
