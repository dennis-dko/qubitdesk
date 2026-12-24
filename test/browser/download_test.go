//go:build browser

package browser

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// downloads is what a page saves, in a folder of its case's own.
type downloads struct {
	t    *testing.T
	into string
	done chan string
}

// takeDownloads has the browser save what the page downloads into a folder of its case's
// own.
func (p *page) takeDownloads() *downloads {
	p.t.Helper()

	saved := &downloads{t: p.t, into: tempdir.New(p.t), done: make(chan string, 64)}

	chromedp.ListenTarget(p.ctx, func(event any) {
		if download, is := event.(*browser.EventDownloadProgress); is && download.State == browser.DownloadProgressStateCompleted {
			saved.done <- download.FilePath
		}
	})
	p.run("take downloads here", browser.SetDownloadBehavior(browser.SetDownloadBehaviorBehaviorAllow).
		WithDownloadPath(filepath.FromSlash(saved.into)).WithEventsEnabled(true))

	return saved
}

// next waits for the next file whose name ends so, takes it out of the folder and answers
// what it was called and what it holds.
//
// It goes by the browser saying that it is done, because the folder says so too early at
// both ends. A name may stand there before anything is in the file. And once everything is,
// the browser still writes down on Windows where the file came from - so one taken away
// before that is made again, empty, and found by whoever looks whether nothing was saved.
//
// Files of another ending are passed over: the folder is the browser's, which keeps things
// of its own there.
func (d *downloads) next(ending string) (name string, holds []byte) {
	d.t.Helper()

	var others []string

	patience := time.After(waitPatience)

	for {
		select {
		case path := <-d.done:
			if !strings.HasSuffix(path, ending) {
				others = append(others, path)

				continue
			}

			holds, err := os.ReadFile(path)
			if err != nil {
				d.t.Fatal(err)
			}

			if err := os.Remove(path); err != nil {
				d.t.Fatal(err)
			}

			return filepath.Base(path), holds
		case <-patience:
			d.t.Fatalf("no %s file was saved within %s, only %q", ending, waitPatience, others)
		}
	}
}

// archive waits for the next archive and answers what it was called, what each file in it
// says and when that came.
func (d *downloads) archive() (name string, said, came map[string]string) {
	d.t.Helper()

	name, holds := d.next(".zip")

	archive, err := zip.NewReader(bytes.NewReader(holds), int64(len(holds)))
	if err != nil {
		d.t.Fatalf("opening %s: %v", name, err)
	}

	said, came = map[string]string{}, map[string]string{}

	for _, file := range archive.File {
		if file.NonUTF8 {
			d.t.Errorf("the archive does not say that %q is written in UTF-8", file.Name)
		}

		content, err := file.Open()
		if err != nil {
			d.t.Fatalf("opening %q in the archive: %v", file.Name, err)
		}

		words, err := io.ReadAll(content)
		if err != nil {
			d.t.Errorf("reading %q in the archive: %v", file.Name, err)
		}

		_ = content.Close()
		said[file.Name], came[file.Name] = string(words), file.Modified.Format("2006-01-02 15:04")
	}

	return name, said, came
}

// left says what stands in the folder and was not taken out of it.
func (d *downloads) left() []string {
	d.t.Helper()

	entries, err := os.ReadDir(d.into)
	if err != nil {
		d.t.Fatal(err)
	}

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}
