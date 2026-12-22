//go:build browser

package browser

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// aPictureFile writes a PNG of a photograph's shape to a file a case can choose.
func aPictureFile(t *testing.T) string {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 600, 400))

	for y := range 400 {
		for x := range 600 {
			img.Set(x, y, color.RGBA{R: uint8(x * 255 / 600), G: uint8(y * 255 / 400), B: 160, A: 255})
		}
	}

	path := filepath.Join(tempdir.New(t), "me.png")

	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}

	return path
}

// TestAPictureChosenOnMyAccountStandsOnTheBar walks the picture the maintainer
// asked for on 2026-12-02: chosen on My account as a logo is - a file, then the
// part of it to show - it stands on the bar in place of the initials, is there
// again after a reload, and once removed the initials are back. Each of the two
// waits for the card's Save button, as the logo waits for the branding's: the
// maintainer's decision on 2026-12-07.
func TestAPictureChosenOnMyAccountStandsOnTheBar(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))
	p.readyWorker()
	p.chooseLanguage("de")

	var title string

	p.evalJSON(`JSON.stringify(t('crop.pictureTitle', ''))`, &title)

	onTheBar := func() bool {
		var drawn bool

		p.run("look at the bar", chromedp.Evaluate(`(() => {
			const picture = document.querySelector('#who img.who-picture');
			return Boolean(picture && picture.complete && picture.naturalWidth > 0);
		})()`, &drawn))

		return drawn
	}

	// Asked of the server, because the bar only draws what the page believes.
	kept := func() bool {
		var version int64

		p.awaitJSON(`api('/me').then((me) => me.pictureVersion ?? 0)`, &version)

		return version != 0
	}

	p.run("open my account", chromedp.Evaluate(`switchView('settings')`, nil))
	p.showTabOf("#picture-card")
	p.run("choose a picture", chromedp.SetUploadFiles("#picture-file", []string{aPictureFile(t)}, chromedp.ByQuery))
	p.waitShown("#crop-overlay")
	p.waitForText("#crop-title", title)
	p.run("use the part chosen", p.click("#crop-apply"))
	p.waitShown("#picture-preview img")
	p.waitShown("#picture-remove")
	p.atRest()

	if onTheBar() || kept() {
		t.Error("a picture chosen and not saved is on the bar or kept by the server already, " +
			"want it shown on the card alone until the card is saved")
	}

	p.run("save the picture", p.click("#picture-card button[type=submit]"))
	p.waitFor("the picture on the bar", onTheBar)

	p.reload()
	p.waitFor("the picture on the bar after a reload", onTheBar)

	p.run("open my account", chromedp.Evaluate(`switchView('settings')`, nil))
	p.showTabOf("#picture-card")
	p.run("remove the picture", p.click("#picture-remove"))
	p.waitGone("#picture-preview img")
	p.atRest()

	if !onTheBar() || !kept() {
		t.Error("a picture removed and not saved is gone from the bar or from the server already, " +
			"want it kept until the card is saved")
	}

	p.run("save the removal", p.click("#picture-card button[type=submit]"))
	p.waitFor("the initials back on the bar", func() bool { return !onTheBar() })

	var initials string

	p.run("read the initials", chromedp.Evaluate(`getComputedStyle(document.querySelector('#who'), '::before').content`, &initials))

	if initials == "none" || initials == "normal" || initials == "" {
		t.Errorf("with the picture removed the bar draws %s, want the initials", initials)
	}

	// A picture chosen and removed again before it was saved leaves nothing to
	// save, and saving says so rather than claiming a picture it does not have.
	p.run("choose a picture again", chromedp.SetUploadFiles("#picture-file", []string{aPictureFile(t)}, chromedp.ByQuery))
	p.waitShown("#crop-overlay")
	p.run("use the part chosen again", p.click("#crop-apply"))
	p.waitShown("#picture-preview img")
	p.run("remove it before saving", p.click("#picture-remove"))
	p.waitGone("#picture-preview img")
	p.run("save with nothing chosen", p.click("#picture-card button[type=submit]"))
	p.waitEvaluates("the answer to saving nothing", `String([...document.querySelectorAll('#toast > *')]
		.some((shown) => shown.dataset.message === t('picture.unchanged', '')))`, "true")
}

// pictureCrop is a part of a picture as the page and the API both write it.
type pictureCrop struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// near reports whether two parts are the same to the four places the server
// keeps a part to.
func (c pictureCrop) near(other pictureCrop) bool {
	same := func(a, b float64) bool { return a-b < 0.001 && b-a < 0.001 }

	return same(c.X, other.X) && same(c.Y, other.Y) && same(c.W, other.W) && same(c.H, other.H)
}

// TestAnotherPartOfThePictureIsChosenByPressingIt walks the options the
// maintainer asked for on 2026-12-06, the logo's: the preview of the picture is
// pressed to choose another part of it, the chooser opens on the part chosen
// before - before the card is saved, after it and after a reload - and the
// second choice sends the part alone, because the picture it is cut from is kept
// on the server.
func TestAnotherPartOfThePictureIsChosenByPressingIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))
	p.readyWorker()

	p.run("open my account", chromedp.Evaluate(`switchView('settings')`, nil))
	p.showTabOf("#picture-card")

	// Nothing to choose a part of yet: the preview holds the initials and cannot
	// be pressed, and the sentence saying it can is not there.
	var before struct {
		Pressable bool `json:"pressable"`
		Hint      bool `json:"hint"`
	}

	p.evalJSON(`JSON.stringify({
		pressable: !document.querySelector('#picture-recrop').disabled,
		hint: !document.querySelector('#picture-crop-hint').hidden,
	})`, &before)

	if before.Pressable || before.Hint {
		t.Errorf("with no picture the preview can be pressed: %v, and says so: %v - want neither",
			before.Pressable, before.Hint)
	}

	first := pictureCrop{X: 0, Y: 0, W: 0.5, H: 0.75}

	p.run("choose a picture", chromedp.SetUploadFiles("#picture-file", []string{aPictureFile(t)}, chromedp.ByQuery))
	p.waitShown("#crop-overlay")
	p.run("take the top left", chromedp.Evaluate(`(() => {
		cropBox = { x: 0, y: 0, w: 0.5, h: 0.75 };
		drawCropBox();
		document.querySelector('#crop-apply').click();
		return 1;
	})()`, nil))
	p.waitShown("#picture-preview img")
	p.waitShown("#picture-crop-hint")

	// What the chooser opens on, read once it has placed a selection of its own:
	// the box is set beforehand to one it cannot have chosen, so the wait cannot
	// end on what the last choice left behind.
	openedOn := func(what string) pictureCrop {
		p.t.Helper()

		p.run("forget the last selection", chromedp.Evaluate(`(() => {
			cropBox = { x: 0.9, y: 0.9, w: 0.01, h: 0.01 };
			return 1;
		})()`, nil))
		p.run(what, p.click("#picture-recrop"))
		p.waitShown("#crop-overlay")

		var opened pictureCrop

		p.waitFor("the chooser to place its selection", func() bool {
			p.evalJSON(`JSON.stringify(cropBox)`, &opened)

			return opened.W != 0.01
		})

		return opened
	}

	// Not saved yet, so the server has nothing to cut another part from: the
	// chooser opens on the picture the card shows.
	if opened := openedOn("press the preview before saving"); !opened.near(first) {
		t.Errorf("pressing the preview of a picture not saved yet opened the chooser on %+v, "+
			"want the part chosen, %+v", opened, first)
	}

	p.run("put the chooser away", p.click("#crop-cancel"))
	p.waitGone("#crop-overlay")
	p.run("save the picture", p.click("#picture-card button[type=submit]"))

	var kept struct {
		Crop *pictureCrop `json:"crop"`
	}

	p.waitFor("the server to keep the first part", func() bool {
		p.awaitJSON(`api('/me/picture/source').catch(() => ({}))`, &kept)

		return kept.Crop != nil && kept.Crop.near(first)
	})

	if opened := openedOn("press the preview"); !opened.near(first) {
		t.Errorf("pressing the preview opened the chooser on %+v, want the part chosen, %+v", opened, first)
	}

	// The second choice, watched as it goes: the body it sends is the one thing
	// neither side's log shows.
	p.run("watch the save", chromedp.Evaluate(`(() => {
		window.__sent = [];
		const real = window.fetch;

		window.fetch = (url, options) => {
			if (String(url).endsWith('/me/picture') && options?.method === 'PUT') {
				window.__sent.push(String(options.body));
			}

			return real(url, options);
		};

		return 1;
	})()`, nil))

	second := pictureCrop{X: 0.5, Y: 0.25, W: 0.5, H: 0.75}

	p.run("take the bottom right", chromedp.Evaluate(`(() => {
		cropBox = { x: 0.5, y: 0.25, w: 0.5, h: 0.75 };
		drawCropBox();
		document.querySelector('#crop-apply').click();
		return 1;
	})()`, nil))
	p.run("save the second part", p.click("#picture-card button[type=submit]"))

	var sent []string

	p.waitFor("the second part to be sent", func() bool {
		p.evalJSON(`JSON.stringify(window.__sent)`, &sent)

		return len(sent) > 0
	})

	var body struct {
		Image *string     `json:"image"`
		Crop  pictureCrop `json:"crop"`
	}

	if err := json.Unmarshal([]byte(sent[0]), &body); err != nil {
		t.Fatalf("the second choice sent %.80q: %v", sent[0], err)
	}

	if body.Image != nil {
		t.Errorf("the second choice sent the picture again, %d characters of it, where the part alone will do",
			len(*body.Image))
	}

	if !body.Crop.near(second) {
		t.Errorf("the second choice sent the part %+v, want %+v", body.Crop, second)
	}

	p.waitFor("the server to keep the second part", func() bool {
		p.awaitJSON(`api('/me/picture/source')`, &kept)

		return kept.Crop != nil && kept.Crop.near(second)
	})

	p.reload()
	p.run("open my account again", chromedp.Evaluate(`switchView('settings')`, nil))
	p.showTabOf("#picture-card")
	p.waitShown("#picture-preview img")

	if opened := openedOn("press the preview after a reload"); !opened.near(second) {
		t.Errorf("after a reload the chooser opened on %+v, want the part kept, %+v", opened, second)
	}
}

// TestAPartChosenWhileThePictureIsSavingWaitsForTheNextSave holds the save of
// the picture card to forgetting what it sent and nothing newer: a part chosen
// while the save is still on its way is what the next save keeps. Otherwise it
// vanished from the card as the slower answer arrived, and a photograph sent
// from a telephone on a weak network takes long enough for that.
func TestAPartChosenWhileThePictureIsSavingWaitsForTheNextSave(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))
	p.readyWorker()

	p.run("open my account", chromedp.Evaluate(`switchView('settings')`, nil))
	p.showTabOf("#picture-card")

	// Held back long enough to choose another part meanwhile, and said while it
	// is, so a case that chose it too late can tell.
	p.run("slow the save down", chromedp.Evaluate(`(() => {
		const real = window.fetch;

		window.__saving = false;
		window.fetch = async (url, options) => {
			if (!String(url).endsWith('/me/picture') || options?.method !== 'PUT') return real(url, options);

			window.__saving = true;
			await new Promise((done) => setTimeout(done, 4000));

			try {
				return await real(url, options);
			} finally {
				window.__saving = false;
			}
		};

		return 1;
	})()`, nil))

	first := pictureCrop{X: 0, Y: 0, W: 0.5, H: 0.75}
	second := pictureCrop{X: 0.5, Y: 0.25, W: 0.5, H: 0.75}

	p.run("choose a picture", chromedp.SetUploadFiles("#picture-file", []string{aPictureFile(t)}, chromedp.ByQuery))
	p.waitShown("#crop-overlay")
	p.run("take the top left", chromedp.Evaluate(`(() => {
		cropBox = { x: 0, y: 0, w: 0.5, h: 0.75 };
		drawCropBox();
		document.querySelector('#crop-apply').click();
		return 1;
	})()`, nil))
	p.waitGone("#crop-overlay")
	p.run("save the picture", p.click("#picture-card button[type=submit]"))

	// The chooser places its selection once its picture has loaded, so the box is
	// set beforehand to one it cannot have chosen.
	p.run("forget the last selection", chromedp.Evaluate(`(() => {
		cropBox = { x: 0.9, y: 0.9, w: 0.01, h: 0.01 };
		return 1;
	})()`, nil))
	p.run("press the preview", p.click("#picture-recrop"))
	p.waitShown("#crop-overlay")
	p.waitEvaluates("the chooser's selection", `String(cropBox.w !== 0.01)`, "true")

	var meanwhile bool

	p.run("take the bottom right", chromedp.Evaluate(`(() => {
		const saving = window.__saving;

		cropBox = { x: 0.5, y: 0.25, w: 0.5, h: 0.75 };
		drawCropBox();
		document.querySelector('#crop-apply').click();

		return saving;
	})()`, &meanwhile))

	if !meanwhile {
		t.Fatal("the first save had landed before the second part was chosen, so this proves nothing")
	}

	var kept struct {
		Crop *pictureCrop `json:"crop"`
	}

	p.waitFor("the first save to land", func() bool {
		p.awaitJSON(`api('/me/picture/source').catch(() => ({}))`, &kept)

		return kept.Crop != nil
	})
	p.atRest()

	if !kept.Crop.near(first) {
		t.Errorf("the first save kept the part %+v, want %+v", *kept.Crop, first)
	}

	var waiting struct {
		Crop *pictureCrop `json:"crop"`
	}

	p.evalJSON(`JSON.stringify({ crop: chosenPicture?.crop ?? null })`, &waiting)

	if waiting.Crop == nil || !waiting.Crop.near(second) {
		t.Fatalf("once the first save landed, the part chosen meanwhile is %+v, want %+v waiting to be saved",
			waiting.Crop, second)
	}

	p.run("save the second part", p.click("#picture-card button[type=submit]"))
	p.waitFor("the server to keep the second part", func() bool {
		p.awaitJSON(`api('/me/picture/source')`, &kept)

		return kept.Crop != nil && kept.Crop.near(second)
	})
}
