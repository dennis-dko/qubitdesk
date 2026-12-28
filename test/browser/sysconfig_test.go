//go:build browser

package browser

import (
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// theOption is an option's row on the system configuration's card, as a script
// finds it.
func theOption(name string) string {
	return `[...document.querySelectorAll('#table-sysconfig tbody tr')]
		.find((row) => row.querySelector('code')?.textContent === ` + jsString(name) + `)`
}

// openTheOption opens an option to change it, once its row is drawn.
func (p *page) openTheOption(name string) {
	p.waitForText("#table-sysconfig tbody", name)
	p.run("open "+name, chromedp.Evaluate(theOption(name)+`.querySelector('button.link').click()`, nil),
		chromedp.WaitVisible("#form-sysconfig", chromedp.ByID))
}

// An option changed on the system configuration's card is obeyed at once: a
// ticket is named after the installation's own word for one, with a divider
// whose space is kept as typed, and putting the options back to their defaults
// names it as a fresh installation does.
func TestTheSystemConfigurationNamesTheTickets(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const queue = (await api('/queues')).items[0];
		await api('/tickets', { method: 'POST', body: JSON.stringify(
			{ title: 'Printer', queueId: queue.id, body: 'It jams.' }) });
		await refreshAll();
		return true;
	})()`, &made)

	p.run("open the settings", p.openFromTheAccount("admin"),
		chromedp.WaitVisible("#table-sysconfig", chromedp.ByID))
	p.waitForText("#table-sysconfig tbody", "Ticket::Hook")

	set := func(name, value string) {
		p.openTheOption(name)
		p.run("change "+name, chromedp.SetValue(`#form-sysconfig [name="text"]`, value, chromedp.ByQuery),
			p.click("#sysconfig-submit"))
		p.waitGone("#form-sysconfig")
	}

	set("Ticket::Hook", "Call#")
	set("Ticket::HookDivider", ": ")
	p.waitForText("#table-sysconfig tbody", "Call# · changed")

	heading := func() string {
		p.openTicketTitled("Printer")

		return p.text("#ticket-heading")
	}

	if got := heading(); !strings.HasPrefix(got, "Call#: 2026") {
		t.Errorf("the ticket is headed %q; want it named Call#: and its number", got)
	}

	p.run("back to the settings", p.openFromTheAccount("admin"),
		chromedp.WaitVisible("#table-sysconfig", chromedp.ByID))

	for _, name := range []string{"Ticket::Hook", "Ticket::HookDivider"} {
		p.openTheOption(name)
		p.run("put "+name+" back", chromedp.WaitVisible("#sysconfig-default", chromedp.ByID),
			p.click("#sysconfig-default"))
		p.waitGone("#form-sysconfig")
	}

	// Each put-back draws the table again once its own request has landed, and the
	// form goes away before that: the table is read once it has been drawn.
	p.settled()

	if changed := p.text("#table-sysconfig tbody"); strings.Contains(changed, "changed") {
		t.Errorf("after both were put back the table still says %q", changed)
	}

	if got := heading(); !strings.HasPrefix(got, "Ticket#2026") {
		t.Errorf("the ticket is headed %q; want QubitDesk's Ticket# and its number", got)
	}
}

// The installation's calendar is chosen on the system configuration's card
// from the calendars still offered, around the clock first, and the option's
// row then names it.
func TestTheInstallationsCalendarIsChosenOnTheCard(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var office int

	p.awaitJSON(`(async () => {
		const made = await api('/calendars', { method: 'POST', body: JSON.stringify(
			{ name: 'Office', hours: [{ weekday: 1, from: '08:00', to: '17:00' }] }) });
		await api('/calendars', { method: 'POST', body: JSON.stringify({ name: 'Old office', valid: false }) });
		await refreshAll();
		return made.id;
	})()`, &office)

	p.run("open the settings", p.openFromTheAccount("admin"),
		chromedp.WaitVisible("#table-sysconfig", chromedp.ByID))
	p.waitForText("#table-sysconfig tbody", "TimeWorkingHours")

	if got := p.text("#table-sysconfig tbody"); !strings.Contains(got, "around the clock") {
		t.Errorf("before a calendar is named the card reads %q; want around the clock", got)
	}

	p.openTheOption("TimeWorkingHours")
	p.waitShown(`#form-sysconfig [name="calendar"]`)

	var offered []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#form-sysconfig [name="calendar"] option')]
		.map((option) => option.textContent))`, &offered)

	if strings.Join(offered, "|") != "around the clock|Office" {
		t.Errorf("the calendars offered are %q; want around the clock first and the one still offered", offered)
	}

	p.run("choose the office", p.chooseOption(`#form-sysconfig [name="calendar"]`, strconv.Itoa(office)),
		p.click("#sysconfig-submit"))
	p.waitGone("#form-sysconfig")

	// The row is drawn again once the save has landed, and the form goes away
	// before that.
	p.settled()

	var named string

	p.evalJSON(`JSON.stringify(`+theOption("TimeWorkingHours")+`.textContent)`, &named)

	if !strings.Contains(named, "Office · changed") {
		t.Errorf("after choosing the office the option's row reads %q", named)
	}
}

// An option is changed in the field for what it holds: the paper of a print among the
// papers there are, its most pages within their bounds, which the form holds itself, a
// switch by turning it off, a manual's addresses in a field for each language. A number left
// empty is refused there, and does not keep the option opened after it from being saved,
// whose field for a number nobody sees.
func TestAnOptionIsChangedInTheFieldForWhatItHolds(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the settings", p.openFromTheAccount("admin"),
		chromedp.WaitVisible("#table-sysconfig", chromedp.ByID))

	shown := func(what, want string) {
		t.Helper()

		p.waitEvaluates(what, `[...document.querySelectorAll('#form-sysconfig .grid label')].filter((label) => !label.hidden)
			.map((label) => label.querySelector('input, select')).map((field) => field.name + '=' + field.value + ' '
				+ (field.options ? [...field.options].map((option) => option.value).join(',') : field.min + '-' + field.max)).join('|')`, want)
	}

	save := func(name, value, reads string) {
		t.Helper()

		p.run("save "+value, chromedp.SetValue(`#form-sysconfig [name="`+name+`"]`, value, chromedp.ByQuery), p.click("#sysconfig-submit"))

		if reads == "" {
			return
		}

		p.waitGone("#form-sysconfig")
		p.waitForText("#table-sysconfig tbody", reads)
	}

	p.openTheOption("PDF::PageSize")
	shown("the papers", "choice=A4 A3,A4,A5,Legal,Letter")
	save("choice", "A5", "A5 · changed")

	p.openTheOption("PDF::MaxPages")
	shown("the bounds", "number=100 1-1000")

	for value, wrong := range map[string]string{"": "valueMissing", "0": "rangeUnderflow", "1001": "rangeOverflow", "2.5": "stepMismatch"} {
		save("number", value, "")

		var why bool

		p.evalJSON(`JSON.stringify(document.querySelector('#form-sysconfig [name="number"]').validity.`+wrong+`)`, &why)

		if !why || !p.visible("#form-sysconfig") {
			t.Errorf("%q pages are taken: %s is %t", value, wrong, why)
		}
	}

	save("number", "1000", "1,000 · changed")

	p.openTheOption("PDF::MaxPages")
	save("number", "", "")
	p.run("give it up", p.click("#sysconfig-cancel"))
	p.waitGone("#form-sysconfig")

	p.openTheOption("Ticket::Hook")
	save("text", "Call#", "Call# · changed")

	p.openTheOption("Ticket::UnlockOnMove")
	p.run("turn it off", p.click(`#form-sysconfig [name="enabled"]`), p.click("#sysconfig-submit"))
	p.waitGone("#form-sysconfig")
	p.waitForText("#table-sysconfig tbody", "off · changed")

	p.openTheOption("Help::PortalManual")
	shown("a field for each language", "address.en= -|address.de= -")

	save("address.de", "ftp://hilfe.example", "")

	var why bool

	p.evalJSON(`JSON.stringify(document.querySelector('#form-sysconfig [name="address.de"]').validity.patternMismatch)`, &why)

	if !why || !p.visible("#form-sysconfig") {
		t.Errorf("an address that is not one of the web is taken: the pattern refuses it %t", why)
	}

	save("address.de", "https://hilfe.example/portal", "Deutsch: https://hilfe.example/portal · changed")
}
