//go:build browser

package browser

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// subjectEvaluations are the evaluations worked out on request for the account
// on screen: the screen they are on, the form that asks and the card the answer
// is shown in.
var subjectEvaluations = []struct{ view, form, result string }{
	{"overtime", "#form-overtime", "#overtime-result"},
	{"report", "#form-report", "#report-result"},
	{"report", "#form-statement", "#statement-result"},
}

// lookingAfterTwo makes a manager, Mona, who looks after Ann and Bea, signs in
// as Mona and turns the screens to Ann's time. It answers Ann's and Bea's ids.
func (p *page) lookingAfterTwo() (ann, bea uint) {
	p.t.Helper()

	p.readyAdmin()

	var made struct {
		Ann uint `json:"ann"`
		Bea uint `json:"bea"`
	}

	p.awaitJSON(`(async () => {
		const make = (name, email, role) => api('/users', {
			method: 'POST',
			body: JSON.stringify({ name, email, role, password: '`+teamPassword+`' }),
		});

		const mona = await make('Mona', 'mona@example.com', 'manager');
		const ann = await make('Ann', 'ann@example.com', 'user');
		const bea = await make('Bea', 'bea@example.com', 'user');

		await api('/settings/managers', { method: 'PUT', body: JSON.stringify({ enabled: true }) });

		for (const member of [ann, bea]) {
			await api('/users/' + member.id + '/managers', {
				method: 'PUT', body: JSON.stringify({ managerIds: [mona.id] }),
			});
		}

		return { ann: ann.id, bea: bea.id };
	})()`, &made)

	p.signInAgainAs("mona@example.com")
	p.lookAfter(made.Ann, "Ann")

	return made.Ann, made.Bea
}

// lookAfter turns the screens to the time of an account the manager looks
// after, with the picker under the tabs.
func (p *page) lookAfter(id uint, name string) {
	p.t.Helper()

	p.run("look after "+name, chromedp.WaitVisible("#viewing-for", chromedp.ByID),
		p.chooseOption("#viewing-for-picker", strconv.Itoa(int(id))))
	p.waitForText("#viewing-text", "the time of "+name)
	p.settled()
}

// shownEvaluations names the evaluation cards on screen, whichever screen they
// are on.
func (p *page) shownEvaluations() []string {
	p.t.Helper()

	var shown []string

	p.evalJSON(`JSON.stringify(['#overtime-result', '#report-result', '#statement-result']
		.filter((card) => !document.querySelector(card).hidden))`, &shown)

	return shown
}

// What was worked out for one account is put away when the screens turn to
// another, all of it, and stays away: the cards are hidden, and a change of
// language does not draw the first account's figures again under the second
// one's name.
//
// The statement stayed on screen, the one evaluation the switch did not hide -
// Ann's billable hours under the banner saying the screens were Bea's, beside a
// workbook button that exported Bea's. The two it did hide came back at the next
// change of language, because their draws were kept with Ann's answers and each
// draw shows the card it fills.
func TestTurningToAnotherAccountPutsAwayWhatWasWorkedOutForTheFirst(t *testing.T) {
	t.Parallel()

	p := open(t)
	_, bea := p.lookingAfterTwo()

	for _, evaluation := range subjectEvaluations {
		p.showView(evaluation.view)
		p.showTabOf(evaluation.form)
		p.run("work out "+evaluation.form+" for Ann", p.click(evaluation.form+` button[type="submit"]`),
			chromedp.WaitVisible(evaluation.result, chromedp.ByQuery))
	}

	p.lookAfter(bea, "Bea")

	if shown := p.shownEvaluations(); len(shown) > 0 {
		t.Errorf("turned to Bea, Ann's %v are still on screen", shown)
	}

	p.run("open My account", p.openFromTheAccount("settings"))
	p.showTabOf("#language-picker")
	p.chooseLanguage("de")

	if shown := p.shownEvaluations(); len(shown) > 0 {
		t.Errorf("turned to Bea and then to German, Ann's %v came back", shown)
	}
}

// An evaluation that answers after the screens have turned to another account
// is not shown: it is the first account's, and the screens are the second's.
//
// Ann's balance, report and statement are held on their way back until the
// screens are Bea's, which is the order a slow answer and a quick turn of the
// picker produce. Each was drawn when it came, under the banner naming Bea.
func TestAnEvaluationAnsweredAfterTurningToAnotherAccountIsNotShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	ann, bea := p.lookingAfterTwo()

	p.run("hold Ann's evaluations on their way back", chromedp.Evaluate(fmt.Sprintf(`(() => {
		const original = window.fetch;
		const evaluations = ['/users/%[1]d/overtime', '/reports?', '/reports/statement?'];

		window.__held = [];
		window.__answered = 0;

		window.fetch = (url, options) => {
			const asked = String(url);
			const ann = asked.includes('/users/%[1]d/overtime') || asked.includes('userId=%[1]d');

			if (!ann || !evaluations.some((path) => asked.includes(path))) return original(url, options);

			return new Promise((resolve, reject) => window.__held.push(() => original(url, options)
				.then(resolve, reject)
				.finally(() => setTimeout(() => { window.__answered += 1; }, 100))));
		};
	})()`, ann), nil))

	for _, evaluation := range subjectEvaluations {
		p.showView(evaluation.view)
		p.showTabOf(evaluation.form)
		p.run("work out "+evaluation.form+" for Ann", p.click(evaluation.form+` button[type="submit"]`))
	}

	p.waitUntil("Ann's three evaluations are held", `window.__held.length === 3`)

	p.lookAfter(bea, "Bea")

	p.run("let Ann's evaluations arrive", chromedp.Evaluate(`window.__held.forEach((release) => release())`, nil))
	p.waitUntil("Ann's evaluations have arrived", `window.__answered === 3`)

	if shown := p.shownEvaluations(); len(shown) > 0 {
		t.Errorf("Ann's evaluations answered after the screens turned to Bea, and %v are on screen", shown)
	}
}

// waitUntil polls until a script says true.
func (p *page) waitUntil(what, script string) {
	p.t.Helper()

	deadline := time.Now().Add(waitPatience)

	for time.Now().Before(deadline) {
		var done bool

		p.run(what, chromedp.Evaluate(script, &done))

		if done {
			return
		}

		time.Sleep(100 * time.Millisecond)
	}

	p.t.Fatalf("%s: never happened\n\napplication log:\n%s", what, p.app.Log())
}

// An account taken out of the manager's care while its time is on screen takes
// what was worked out for it along: the screens are the manager's own again, and
// Ann's statement is not left standing on them.
//
// The assignment is taken back in the database and the page reloaded, which is
// what a change of rights brings about; how the page hears of it is the event
// stream's business and not this case's.
func TestAnAccountTakenBackTakesWhatWasWorkedOutForItAlong(t *testing.T) {
	t.Parallel()

	p := open(t)
	ann, _ := p.lookingAfterTwo()

	p.showView("report")
	p.showTabOf("#form-statement")
	p.run("work out Ann's statement", p.click(`#form-statement button[type="submit"]`),
		chromedp.WaitVisible("#statement-result", chromedp.ByQuery))

	if _, err := p.app.DB(t).Exec(`DELETE FROM managed_accounts WHERE user_id = ` +
		strconv.Itoa(int(ann))); err != nil {
		t.Fatalf("take Ann out of Mona's care: %v", err)
	}

	var whose string

	p.awaitJSON(`(async () => {
		await refreshAll();

		return document.documentElement.dataset.viewingFor ?? 'own';
	})()`, &whose)

	if whose != "own" {
		t.Fatalf("Ann was taken back and the screens are still %q's", whose)
	}

	if shown := p.shownEvaluations(); len(shown) > 0 {
		t.Errorf("Ann was taken out of Mona's care, and her %v is still on screen", shown)
	}
}

// bookForAnn gives Ann, as Mona books it, a project of her own and three hours
// today without a project - so every screen of Ann's time says something the
// same screen of Bea's does not.
func (p *page) bookForAnn(ann uint) {
	p.t.Helper()

	var done bool

	p.awaitJSON(fmt.Sprintf(`(async () => {
		await api('/projects', { method: 'POST', body: JSON.stringify({ name: "Ann's matter", ownerId: %[1]d }) });
		await api('/timesheets', {
			method: 'POST',
			body: JSON.stringify({ date: todayISO(), durationHours: 3, description: 'written for Ann', userId: %[1]d }),
		});
		await refreshAll();

		return true;
	})()`, ann), &done)
}

// The year beside the evaluations follows a turn to another account.
//
// It is loaded where it is looked at, and the reload after a turn asked
// nothing outside its own list, so Ann's year - three hours today - stayed on
// the overtime screen under the banner naming Bea.
func TestTheYearFollowsATurnToAnotherAccount(t *testing.T) {
	t.Parallel()

	p := open(t)
	ann, bea := p.lookingAfterTwo()
	p.bookForAnn(ann)

	p.showView("overtime")
	p.showTabOf("#year-card")
	p.waitUntil("Ann's year is drawn", `yearData?.days?.some((day) => day.booked > 0) ?? false`)

	p.lookAfter(bea, "Bea")

	var annsYear bool

	p.run("read the year on screen", chromedp.Evaluate(
		`yearData?.days?.some((day) => day.booked > 0) ?? false`, &annsYear))

	if annsYear {
		t.Error("the screens turned to Bea, and the year on them is Ann's")
	}
}

// What a screen loads for one account, answered after the screens have turned
// to another, is not drawn: the projects the booking form offers, the count of
// entries waiting for a project, the month and the statistics.
//
// Each is held on its way back for Ann while the screens turn to Bea and Bea's
// own answer is drawn, and then let through - the order one slow answer
// produces. Drawn, it replaced Bea's: the booking form offered Ann's project for
// Bea's time, which the server then refuses.
//
// Held from two refreshes, the second begun while the first still waits, and
// each of Ann's answers let through and counted. Counting exactly one is how
// this case failed on a loaded runner, where a refresh begun by a second change
// was still under way when settled returned; the overlap is forced here rather
// than left to the machine.
func TestALoadAnsweredAfterTurningToAnotherAccountIsNotDrawn(t *testing.T) {
	t.Parallel()

	p := open(t)
	ann, bea := p.lookingAfterTwo()
	p.bookForAnn(ann)

	for _, load := range []struct{ name, path, beas string }{
		{"the projects", "/projects?", `!cache.projects.some((project) => project.name === "Ann's matter")`},
		{"the count waiting for a project", "projectId=none", `unassignedEntries === 0`},
		{"the month", "/me/days?", `document.querySelectorAll('.cal-hours').length === 0`},
		{"the statistics", "/me/statistics?", `(statisticsShown?.totalHours ?? 0) === 0`},
	} {
		p.lookAfter(ann, "Ann")

		p.run("hold Ann's "+load.name, chromedp.Evaluate(fmt.Sprintf(`(() => {
			const original = window.__originalFetch ?? window.fetch;
			const whose = (asked, id) => asked.includes('userId=' + id) || asked.includes('ownerId=' + id);

			window.__originalFetch = original;
			window.__held = [];
			window.__anns = 0;
			window.__answered = 0;
			window.__beas = 0;
			window.__letThrough = false;

			window.fetch = (url, options) => {
				const asked = String(url);

				if (!asked.includes(%[1]q)) return original(url, options);

				if (whose(asked, %[2]d)) {
					return original(url, options).finally(() => setTimeout(() => { window.__beas += 1; }, 100));
				}

				if (!whose(asked, %[3]d)) return original(url, options);

				window.__anns += 1;

				const answer = () => original(url, options)
					.finally(() => setTimeout(() => { window.__answered += 1; }, 100));

				if (window.__letThrough) return answer();

				return new Promise((resolve, reject) => window.__held.push(() => answer().then(resolve, reject)));
			};

			refreshAll();
		})()`, load.path, bea, ann), nil))

		p.waitUntil("Ann's "+load.name+" are held", `window.__held.length >= 1`)

		p.run("ask for Ann's "+load.name+" again", chromedp.Evaluate(`refreshAll(), true`, nil))
		p.waitUntil("Ann's "+load.name+" are held twice", `window.__held.length >= 2`)

		p.run("turn to Bea", p.chooseOption("#viewing-for-picker", strconv.Itoa(int(bea))))
		p.waitUntil("Bea's "+load.name+" are drawn", `window.__beas >= 1`)

		p.run("let Ann's "+load.name+" arrive", chromedp.Evaluate(`(() => {
			window.__letThrough = true;
			window.__held.splice(0).forEach((release) => release());
		})()`, nil))
		p.waitUntil("Ann's "+load.name+" have arrived", `window.__answered === window.__anns`)
		p.settled()

		var beas bool

		p.run("read "+load.name, chromedp.Evaluate(load.beas, &beas))

		if !beas {
			t.Errorf("Ann's %s answered after the screens turned to Bea, and are drawn on them", load.name)
		}

		p.run("stop holding", chromedp.Evaluate(`window.fetch = window.__originalFetch`, nil))
	}
}
