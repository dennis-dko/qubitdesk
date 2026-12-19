//go:build browser

package browser

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// A mail filter is set up on the communication screen: two conditions, a queue,
// a priority and a waiting state whose wait appears only once the state is
// chosen. The table says in words what it tests and what it does, and opened
// again the form holds every condition and choice it was saved with. Ignoring
// the message puts the choices for a ticket away.
func TestAMailFilterIsSetUpOnTheCommunicationScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the communication", p.click(`.tab[data-view="communication"]`),
		chromedp.WaitVisible("#mailfilter-card", chromedp.ByID), p.startCreating("mailfilter"))

	if p.visible(`#form-mailfilter [name="pendingMinutes"]`) {
		t.Error("the wait is offered before a state that waits is chosen")
	}

	p.run("name the filter and its first condition",
		chromedp.SetValue(`#form-mailfilter [name="name"]`, "Alerts", chromedp.ByQuery),
		chromedp.SetValue(`#mailfilter-conditions > li:first-child [data-condition="header"]`, "From", chromedp.ByQuery),
		chromedp.SetValue(`#mailfilter-conditions > li:first-child [data-condition="pattern"]`,
			"alerts@monitor.example", chromedp.ByQuery),
		chromedp.Click(`#mailfilter-conditions > li:first-child label:has([data-condition="address"])`, chromedp.ByQuery))

	p.run("add a second condition", p.click("#mailfilter-add-condition"),
		chromedp.SetValue(`#mailfilter-conditions > li:nth-child(2) [data-condition="header"]`, "Subject", chromedp.ByQuery),
		chromedp.SetValue(`#mailfilter-conditions > li:nth-child(2) [data-condition="pattern"]`, "^critical",
			chromedp.ByQuery))

	p.run("choose where its tickets go",
		p.chooseOptionByText(`#form-mailfilter [name="queueId"]`, "Service Desk"),
		p.chooseOptionByText(`#form-mailfilter [name="priorityId"]`, "high"),
		p.chooseOptionByText(`#form-mailfilter [name="stateId"]`, "pending reminder"))

	if !p.visible(`#form-mailfilter [name="pendingMinutes"]`) {
		t.Fatal("a waiting state was chosen and the wait is not offered")
	}

	p.run("say how long it waits and keep it",
		chromedp.SetValue(`#form-mailfilter [name="pendingMinutes"]`, "60", chromedp.ByQuery),
		p.click("#mailfilter-submit"))
	p.waitForText("#table-mailfilter tbody", "Alerts")

	row := p.text("#table-mailfilter tbody tr")
	for _, words := range []string{"From is alerts@monitor.example", "Subject contains ^critical", "Service Desk",
		"high", "waits 60 minutes"} {
		if !strings.Contains(row, words) {
			t.Errorf("the filter's row reads %q, want it to say %q", row, words)
		}
	}

	p.run("open it again", p.click(`#table-mailfilter tbody button[data-action="edit"]`),
		chromedp.WaitVisible("#form-mailfilter", chromedp.ByID))

	type condition struct {
		Header  string `json:"header"`
		Pattern string `json:"pattern"`
		Address bool   `json:"address"`
	}

	var opened struct {
		Conditions []condition `json:"conditions"`
		Queue      string      `json:"queue"`
		Wait       string      `json:"wait"`
	}

	for deadline := time.Now().Add(waitPatience); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		p.evalJSON(`JSON.stringify({
			conditions: [...document.querySelectorAll('#mailfilter-conditions > li')].map((row) => ({
				header: row.querySelector('[data-condition="header"]').value,
				pattern: row.querySelector('[data-condition="pattern"]').value,
				address: row.querySelector('[data-condition="address"]').checked,
			})),
			queue: document.querySelector('#form-mailfilter [name="queueId"]').selectedOptions[0]?.textContent ?? '',
			wait: document.querySelector('#form-mailfilter [name="pendingMinutes"]').value,
		})`, &opened)

		if len(opened.Conditions) == 2 && opened.Wait == "60" {
			break
		}
	}

	want := []condition{{"From", "alerts@monitor.example", true}, {"Subject", "^critical", false}}
	if len(opened.Conditions) != 2 || opened.Conditions[0] != want[0] || opened.Conditions[1] != want[1] ||
		opened.Queue != "Service Desk" || opened.Wait != "60" {
		t.Errorf("the filter opened again holds %+v", opened)
	}

	p.run("ignore the message instead",
		chromedp.Click(`#form-mailfilter label:has([name="ignore"])`, chromedp.ByQuery))

	if p.visible("#mailfilter-choices") {
		t.Error("ignoring the message left the choices for its ticket offered")
	}
}
