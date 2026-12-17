//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// regionPicker is what a holiday card's second picker shows: whether it is out,
// what it is called, and whether it has to be answered.
type regionPicker struct {
	Shown    bool   `json:"shown"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

func (p *page) regionPicker(selector string) regionPicker {
	p.t.Helper()

	var picker regionPicker

	p.run("read "+selector, chromedp.Evaluate(fmt.Sprintf(`(() => {
		const select = document.querySelector(%q);
		const label = select.closest('label');

		return { shown: !label.hidden, label: label.firstChild.textContent.trim(), required: select.required };
	})()`, selector), &picker))

	return picker
}

// The installation's card starts on Germany with the state still to choose,
// because nobody having chosen keeps none and Germany is where this application's
// own users keep their holidays. The second picker takes the word each country
// uses for its parts, has to be answered where they divide it, and is put away
// for a country without any.
func TestTheInstallationsHolidaysStartOnGermany(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="general"]`),
		chromedp.WaitVisible("#form-holidays", chromedp.ByID))

	p.waitForNode(`#instance-holidays option[value="BY"]`)

	if country, state := p.value("#instance-holiday-country"), p.value("#instance-holidays"); country != "DE" || state != "" {
		t.Errorf("a fresh installation's card stands on %q and %q, want Germany and no state yet", country, state)
	}

	if picker := p.regionPicker("#instance-holidays"); !picker.Shown || picker.Label != "State" || !picker.Required {
		t.Errorf("Germany's second picker is %+v", picker)
	}

	p.run("choose the United Kingdom", p.chooseOption("#instance-holiday-country", "GB"))

	if picker := p.regionPicker("#instance-holidays"); !picker.Shown || picker.Label != "Nation" || !picker.Required {
		t.Errorf("the United Kingdom's second picker is %+v, want a nation that has to be chosen", picker)
	}

	p.run("choose France", p.chooseOption("#instance-holiday-country", "FR"))

	if picker := p.regionPicker("#instance-holidays"); !picker.Shown || picker.Label != "Region" || picker.Required {
		t.Errorf("France's second picker is %+v, want a region that may be left on everywhere else", picker)
	}

	p.run("choose Austria", p.chooseOption("#instance-holiday-country", "AT"))

	if picker := p.regionPicker("#instance-holidays"); picker.Shown || picker.Required {
		t.Errorf("Austria, which has no regions, shows %+v", picker)
	}

	p.run("save it", p.click(`#form-holidays button[type="submit"]`))

	p.waitFor("Austria to be the installation's", func() bool {
		var place string

		p.awaitJSON(`api('/settings/holidays').then((holidays) => holidays.place)`, &place)

		return place == "AT"
	})
}
