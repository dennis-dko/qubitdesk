//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// pressInEntryRow presses an action of the entry with the name given.
func (p *page) pressInEntryRow(table, name, action string) {
	p.t.Helper()

	p.waitForText(table+" tbody", name)
	p.run(action+" "+name, chromedp.Evaluate(entryRow(table, name)+
		`.querySelector('[data-action="`+action+`"]').click()`, nil))
}

// The icon of an entry is chosen in the entry's form: the field opens what there is
// to choose from, a colour stays for the drawing taken after it, and a drawing
// pressed is taken and puts the choice away. The entry's name is then shown with the
// icon before it, a correction finds it in the field, and "No icon" takes it away.
func TestAnIconIsChosenInItsFieldAndStandsBeforeTheName(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const form = "#form-priority"

	p.run("name a priority", p.openScreen("ticketsetup"), p.startCreating("priority"),
		chromedp.SetValue(form+` [name="name"]`, "6 someday", chromedp.ByQuery),
		chromedp.SetValue(form+` [name="level"]`, "6", chromedp.ByQuery))

	if said := p.attr(form+" .icon-face", "aria-label"); said != "Icon: No icon" {
		t.Errorf("a new priority's field says %q", said)
	}

	p.run("open the choice", p.click(form+" .icon-face"))
	p.waitShown(form + " .icon-menu")

	if drawings, colours := p.count(form+" .icon-grid .icon-cell"), p.count(form+" .icon-tones .icon-cell"); drawings != len(model.IconNames()) ||
		colours != len(model.IconTones())+1 {
		t.Errorf("the field offers %d drawings and %d colours; want %d and, with the text's own, %d",
			drawings, colours, len(model.IconNames()), len(model.IconTones())+1)
	}

	p.run("take the flag in orange", p.click(form+` .icon-cell[data-tone="orange"]`), p.click(form+` .icon-cell[data-drawing="flag"]`))
	p.waitGone(form + " .icon-menu")

	if said := p.attr(form+" .icon-face", "aria-label"); said != "Icon: Flag, Orange" {
		t.Errorf("with the flag taken in orange the field says %q", said)
	}

	var back bool

	p.evalJSON(`JSON.stringify(document.activeElement.matches('`+form+` .icon-face'))`, &back)

	if !back {
		t.Error("taking a drawing left the focus elsewhere than on the field")
	}

	p.run("add the priority", p.click("#priority-submit"))
	p.waitForText("#table-priority tbody", "6 someday")

	if got := p.iconIn(entryRow("#table-priority", "6 someday")); got != "flag orange" {
		t.Errorf("the priority's row shows %q before its name; want the flag in orange", got)
	}

	// The next new priority starts with none, and in no colour either.
	p.waitGone(form)

	p.pressInEntryRow("#table-priority", "6 someday", "edit")
	p.waitShown(form)

	if got := p.iconIn(`document.querySelector('` + form + ` .icon-face')`); got != "flag orange" {
		t.Errorf("correcting the priority finds %q in the field; want the flag in orange", got)
	}

	p.run("take the icon away", p.click(form+" .icon-face"),
		chromedp.Click(`//*[@id="form-priority"]//*[@class="icon-foot"]/button[text()="No icon"]`, chromedp.BySearch),
		p.click("#priority-submit"))
	p.waitGone(form)
	p.waitFor("the row without its icon", func() bool {
		return p.iconIn(entryRow("#table-priority", "6 someday")) == ""
	})
}

// A value the application goes by ships with an icon, and its icon is the one thing
// an installation changes about it. Its window offers that field alone and sends
// nothing else, which the server would refuse; and the field is worked with the keys
// as with the mouse: the arrows take what they come to and leave the choice open, up
// and down by a row, and Escape puts the choice away and not the window under it.
func TestAShippedStatesIconIsChosenWithTheKeys(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the ticket setup", p.openScreen("ticketsetup"))

	const form = "#form-state"

	p.pressInEntryRow("#table-state", "closed", "edit")
	p.waitShown(form)

	offered := func() string {
		var fields []string

		p.evalJSON(`JSON.stringify([...document.querySelector('`+form+`').elements]
			.filter((field) => field.name && field.type !== 'hidden' && field.offsetParent && !field.disabled)
			.map((field) => field.name))`, &fields)

		return strings.Join(fields, " ")
	}

	if got := offered(); got != "icon" {
		t.Errorf("the shipped state's window offers %q; want its icon alone", got)
	}

	at := func() string {
		var holder string

		p.evalJSON(`JSON.stringify((() => {
			const { classList, dataset } = document.activeElement;
			if (classList.contains('icon-face')) return 'the field';

			return dataset.drawing ?? (dataset.tone === undefined ? document.activeElement.textContent : 'colour ' + dataset.tone);
		})())`, &holder)

		return holder
	}

	names := model.IconNames()

	var row int

	step := func(keys, want string) {
		t.Helper()

		p.typeKeys(keys)

		if got := at(); got != want {
			t.Fatalf("after %s the focus is on %q; want it on %q", keys, got, want)
		}
	}

	if got := at(); got != "the field" {
		t.Fatalf("the window opens with the focus on %q; want it on the icon", got)
	}

	p.typeKeys("<Enter>")
	p.waitShown(form + " .icon-menu")

	if got := at(); got != "check" {
		t.Fatalf("the choice opens with the focus on %q; want it on the drawing the state ships with", got)
	}

	p.evalJSON(`JSON.stringify((() => {
		const cells = [...document.querySelectorAll('`+form+` .icon-grid .icon-cell')];

		return cells.findIndex((cell) => cell.offsetTop > cells[0].offsetTop);
	})())`, &row)

	step("<Home>", names[0])
	step("<ArrowRight>", names[1])
	step("<ArrowDown>", names[1+row])
	step("<ArrowUp>", names[1])
	step("<ArrowLeft><ArrowLeft>", names[0])
	step("<End>", names[len(names)-1])
	step("<Shift+Tab>", "colour grey")
	step("<ArrowLeft>", "colour violet")

	if got := p.iconIn(`document.querySelector('` + form + ` .icon-face')`); got != names[len(names)-1]+" violet" {
		t.Errorf("the arrows left %q in the field; want what they came to last", got)
	}

	step("<Escape>", "the field")

	if p.visible(form+" .icon-menu") || !p.visible(form) {
		t.Errorf("Escape left the choice open %v and the window open %v; want the choice closed alone",
			p.visible(form+" .icon-menu"), p.visible(form))
	}

	p.run("save it", p.click("#state-submit"))
	p.waitFor("the icon before the shipped state's name", func() bool {
		return p.iconIn(entryRow("#table-state", "closed")) == names[len(names)-1]+" violet"
	})
	p.waitGone(form)

	// The window for a state of the installation's own offers everything again.
	p.run("start a new state", p.startCreating("state"))

	if got := offered(); !strings.HasPrefix(got, "name type ") || !strings.Contains(got, "icon") {
		t.Errorf("after a shipped state a new one's window offers %q", got)
	}
}

// An icon can be a picture of the installation's own. The page sends it no larger
// than it has to, the server keeps it at the size an icon is drawn at, and a
// correction that leaves the picture alone keeps it as it is.
func TestAnIconCanBeAPictureOfTheInstallationsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const (
		form = "#form-queue"
		kept = "a picture of 64 by 42"
	)

	p.run("name a team", p.openScreen("ticketsetup"), p.startCreating("queue"),
		chromedp.SetValue(form+` [name="name"]`, "Field service", chromedp.ByQuery),
		chromedp.SetUploadFiles(form+` icon-field input[type="file"]`, []string{aPictureFile(t)}, chromedp.ByQuery))
	p.waitShown(form + " .icon-face img")
	p.waitFor("the picture in the field", func() bool {
		return p.iconIn(`document.querySelector('`+form+` .icon-face')`) == "a picture of 256 by 171"
	})
	p.run("add the team", p.click("#queue-submit"))
	p.waitForText("#table-queue tbody", "Field service")

	shown := func() string { return p.iconIn(entryRow("#table-queue", "Field service")) }

	p.waitFor("the picture before the team's name", func() bool { return shown() == kept })
	p.waitGone(form)

	p.pressInEntryRow("#table-queue", "Field service", "edit")
	p.waitShown(form)
	p.run("correct something else", chromedp.SetValue(form+` [name="unlockMinutes"]`, "45", chromedp.ByQuery), p.click("#queue-submit"))
	p.waitGone(form)
	p.waitFor("the team corrected", func() bool {
		return strings.Contains(p.text("#table-queue tbody"), "45")
	})

	if got := shown(); got != kept {
		t.Errorf("after a correction that left the icon alone the team shows %q; want %s", got, kept)
	}
}

// On a telephone the choice of an icon stays within the screen, scrolls nothing
// sideways, and every cell of it is as high as a finger needs - a drawing as wide,
// too, where the nine colours have to share one row.
func TestTheChoiceOfAnIconFitsATelephone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

	const form = "#form-type"

	p.run("open the choice", p.openScreen("ticketsetup"), p.startCreating("type"), p.click(form+" .icon-face"))
	p.waitShown(form + " .icon-menu")

	var wrong []string

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const menu = document.querySelector('%s .icon-menu');
		const box = menu.getBoundingClientRect();
		const wrong = [];

		if (box.left < 0 || box.right > innerWidth || box.top < 0 || box.bottom > innerHeight) {
			wrong.push('the choice stands from ' + box.left + ',' + box.top + ' to ' + box.right + ',' + box.bottom +
				' on a screen of ' + innerWidth + ' by ' + innerHeight);
		}

		if (menu.scrollWidth > menu.clientWidth) wrong.push('it is ' + menu.scrollWidth + ' wide in ' + menu.clientWidth);

		for (const cell of menu.querySelectorAll('.icon-cell')) {
			const { width, height } = cell.getBoundingClientRect();
			if (height < 44 || width < (cell.dataset.drawing ? 44 : 32)) wrong.push(cell.title + ' is ' + width + ' by ' + height);
		}

		return wrong;
	})())`, form), &wrong)

	for _, w := range wrong {
		t.Error(w)
	}
}
