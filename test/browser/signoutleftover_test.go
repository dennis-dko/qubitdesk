//go:build browser

package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/dennis-dko/timepulse/internal/support/spreadsheet"
	"github.com/dennis-dko/qubitdesk/test/harness"
)

// An import checked by one account leaves nothing behind for the next.
//
// The import cards are not forms, so the sign-out's form reset never reached
// them: the file stayed chosen, the verdict stayed written and the Import button
// stayed offered - a clean verdict brings it with it. The checked rows went too
// little further. The time entries' table is emptied with every other table, and
// one line later the sign-out redraws for the language, which drew the kept
// verdict straight back; the tables' own cards were never emptied at all. So
// whoever signed in next found the last person's rows - their projects and notes
// and hours - and a button that would write them into their own account.
func TestASignOutTakesAnImportsFileAndVerdictWithIt(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	entries, err := spreadsheet.Write([]spreadsheet.Row{
		{Date: time.Now(), Hours: 2, Description: "A note of somebody else's"},
	})
	if err != nil {
		t.Fatalf("building the entries: %v", err)
	}

	projects, err := spreadsheet.WriteProjects("en", []spreadsheet.ProjectRow{
		{Name: "A project of somebody else's", StartDate: time.Now()},
	})
	if err != nil {
		t.Fatalf("building the projects: %v", err)
	}

	entriesPath := filepath.Join(dir, "entries.xlsx")
	projectsPath := filepath.Join(dir, "projects.xlsx")

	for path, book := range map[string][]byte{entriesPath: entries, projectsPath: projects} {
		if err := os.WriteFile(path, book, 0o600); err != nil {
			t.Fatalf("writing %s: %v", path, err)
		}
	}

	p := open(t)
	p.readyWorker()

	const card = `#view-projects .card:has(input[type="file"])`

	p.run("check a file of time entries", p.click(`.tab[data-view="timesheets"]`), p.click(`#timesheets-tabs [data-card-tab="entries"]`),
		chromedp.WaitVisible("#wb-actions", chromedp.ByID),
		chromedp.SetUploadFiles("#wb-file", []string{entriesPath}, chromedp.ByQuery))
	p.waitShown("#wb-preview")
	p.run("press check", p.click("#wb-preview"))
	p.waitForText("#table-workbook tbody", "A note of somebody else's")

	// The check opens over the screen; closed, its verdict and the file stay behind
	// for the sign-out to take away.
	p.run("close the check", chromedp.KeyEvent("\u001b"))

	p.run("check a file of projects", p.click(`.tab[data-view="projects"]`),
		chromedp.WaitVisible(card, chromedp.ByQuery),
		chromedp.SetUploadFiles(card+` input[type="file"]`, []string{projectsPath}, chromedp.ByQuery),
		p.click(card+` button[data-i18n="wb.preview"]`))
	p.waitForText(card+" table.import-preview tbody", "A project of somebody else's")
	p.run("close that check too", chromedp.KeyEvent("\u001b"))

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	var left struct {
		Rows, Files int
		Offered     bool
		Said        string
	}

	p.run("read what the next account would find", chromedp.Evaluate(`(() => {
		const cards = ['#entries-card', '`+card+`'].map((s) => document.querySelector(s));

		return {
			rows: cards.filter((c) => /somebody else's/.test(c.querySelector('table.import-preview tbody').textContent)).length,
			files: cards.reduce((n, c) => n + c.querySelector('input[type="file"]').files.length, 0),
			offered: cards.some((c) => !c.querySelector('button[data-i18n="wb.import"]').hidden),
			said: cards.map((c) => c.querySelector('p.muted:not([data-i18n])')?.textContent ?? '').join(''),
		};
	})()`, &left))

	if left.Rows > 0 {
		t.Errorf("%d import card(s) still show the rows the last account checked", left.Rows)
	}

	if left.Files > 0 {
		t.Errorf("%d file(s) are still chosen for whoever signs in next", left.Files)
	}

	if left.Offered {
		t.Error("an Import button is still offered for the last account's file")
	}

	if left.Said != "" {
		t.Errorf("the verdict on the last account's file is still written: %q", left.Said)
	}
}

// An evaluation run by one account leaves nothing behind for the next.
//
// An evaluation is computed when somebody asks for one, and nothing on the next
// sign-in asks again: the result card stayed up with the last account's total,
// its target and booked hours, and the picture of where their time went, for
// whoever opened the screen next. The sign-out emptied the tables and redrew the
// rows back into them.
func TestASignOutTakesTheLastEvaluationWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.run("evaluate", p.click(`.tab[data-view="report"]`),
		chromedp.WaitVisible("#form-report", chromedp.ByID),
		p.click(`#form-report button[type="submit"]`))
	p.waitShown("#report-result")

	p.run("work out the balance", p.click(`.tab[data-view="overtime"]`),
		p.click(`#overtime-tabs [data-card-tab="overtime"]`),
		chromedp.WaitVisible("#form-overtime", chromedp.ByID),
		p.click(`#form-overtime button[type="submit"]`))
	p.waitShown("#overtime-result")

	// The statement of work too, which says what somebody's hours are charged at.
	var charged bool

	p.awaitJSON(`(async () => {
		const project = await api('/projects', { method: 'POST', body: JSON.stringify({ name: 'Charged', startDate: todayISO(), billable: true, hourlyRate: 90 }) });
		await api('/timesheets', { method: 'POST', body: JSON.stringify({ projectId: project.id, date: todayISO(), durationHours: 2 }) });
		return true;
	})()`, &charged)

	p.run("open the statement", p.click(`.tab[data-view="report"]`))
	p.showTabOf("#form-statement")
	p.run("work out the statement", p.click(`#form-statement button[type="submit"]`))
	p.waitShown("#statement-result")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	var left []string

	p.run("read what the next account would find", chromedp.Evaluate(`(() => {
		const left = [];

		for (const card of ['#report-result', '#overtime-result', '#statement-result']) {
			if (!document.querySelector(card).hidden) left.push(card + ' is up');
		}

		for (const text of ['#report-total', '#overtime-total', '#overtime-meta', '#overtime-rule', '#report-chart-caption', '#statistics-total', '#year-summary', '#report-budget']) {
			if (document.querySelector(text).textContent.trim()) left.push(text + ' says ' + document.querySelector(text).textContent);
		}

		for (const holder of ['#table-report tbody', '#table-overtime tbody', '#table-statement tbody', '#table-statement tfoot', '#report-chart', '#chart-days', '#chart-projects', '#year-tiles']) {
			if (document.querySelector(holder).childElementCount) left.push(holder + ' holds a drawing');
		}

		return left;
	})()`, &left))

	for _, what := range left {
		t.Errorf("after the sign-out %s", what)
	}
}

// A form left correcting a record goes back to creating one when its account
// signs out.
//
// The sign-out resets every form, and a reset leaves a hidden field's value
// where it was - which is why each form's own reset clears its id by hand. Those
// resets were not called on the way out, so a form somebody had been correcting
// kept the record's id under its "edit" heading. Whoever signed in next and
// filled it in to make something new changed the record the last person had
// open: an administrator adding an account overwrote the one their predecessor
// was correcting.
func TestASignOutPutsEveryFormBackToCreating(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// The administrator's own row offers no correction, so somebody else's first.
	p.run("add somebody", p.click(`.tab[data-view="users"]`),
		p.startCreating("user"),
		chromedp.SendKeys(`#form-user input[name="name"]`, "Wilma", chromedp.ByQuery),
		chromedp.SendKeys(`#form-user input[name="email"]`, "wilma@example.com", chromedp.ByQuery),
		p.chooseOption(`#form-user select[name="role"]`, "user"),
		chromedp.SendKeys(`#form-user input[name="password"]`, "wilma-password-1", chromedp.ByQuery),
		p.click(`#form-user button[type="submit"]`))
	p.waitForText("#table-users tbody", "wilma@example.com")

	p.run("start correcting the account", p.click(`#table-users tbody button[data-action="edit"]`))

	// A shipped role is opened to be looked at, through the same form and with
	// its id in the same field - by the page, because the account's correction
	// stands over the screen and covers the way to the roles.
	p.run("open a role", chromedp.Evaluate(`editRole(cache.roles[0]); true`, nil))

	// Read from the forms rather than the screen: one window stands over the
	// other.
	var correcting bool

	p.run("confirm both forms are correcting", chromedp.Evaluate(`[['user', 'Add user'], ['role', 'Create role']]
		.every(([kind, creating]) => document.querySelector('#form-' + kind).elements.id.value
			&& document.querySelector('#' + kind + '-form-title').textContent.trim() !== creating)`, &correcting))

	if !correcting {
		t.Fatal("this case starts from both forms correcting a record, and they are not")
	}

	// Through doLogout, which the way out calls: the corrections stand over the
	// bar it is on. A session the server ends - expired, or taken back - reaches
	// the same handBackTheScreen with the windows still open, which is why they
	// have to close on the way out.
	p.run("sign out", chromedp.Evaluate(`doLogout(); true`, nil), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if overlays := p.count(".form-overlay"); overlays != 0 {
		t.Errorf("%d correction window(s) still stand over the sign-in after signing out", overlays)
	}

	var left []string

	p.run("read what the next account would find", chromedp.Evaluate(`(() => {
		const left = [];

		for (const [kind, creating] of [['user', 'Add user'], ['role', 'Create role']]) {
			const form = document.querySelector('#form-' + kind);
			const heading = document.querySelector('#' + kind + '-form-title').textContent.trim();

			if (form.elements.id.value) left.push('the ' + kind + ' form still holds the id ' + form.elements.id.value);
			if (heading !== creating) left.push('the ' + kind + ' form is still headed ' + JSON.stringify(heading));
		}

		return left;
	})()`, &left))

	for _, what := range left {
		t.Errorf("after the sign-out %s", what)
	}
}

// A question still open when the session ends goes with it, answered no.
//
// A question is an overlay like the windows, and handing the screen back hid it
// and left it standing: in the document with whatever had been typed into it - a
// password chosen for somebody else, when it asked about a reset - and with its
// Escape still listened for, so the next account's first Escape anywhere answered
// the last account's question, and its caller went on under somebody else.
func TestAQuestionOpenWhenTheSessionEndsGoesWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// Asked as resetPassword asks it, by the page, with the answer kept where the
	// case can read it.
	p.run("ask", chromedp.Evaluate(`window.answered = 'not yet';
		confirmDialog({
			title: 'Reset password', text: 'Give Wilma a password to sign in with once.',
			confirmLabel: 'Reset password', danger: false,
			field: { id: 'case-password', label: 'New password', minLength: 8 },
		}).then((answer) => { window.answered = answer; });
		true`, nil),
		chromedp.WaitVisible("#case-password", chromedp.ByID),
		chromedp.SendKeys("#case-password", "chosen-for-wilma", chromedp.ByID))

	// Through doLogout, as the windows' case above: the question stands over the
	// way out, and a session the server ends reaches the same handBackTheScreen.
	p.run("sign out", chromedp.Evaluate(`doLogout(); true`, nil), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if left := p.count(".confirm-overlay"); left != 0 {
		t.Errorf("%d question(s) still in the document after the sign-out, with what was typed into them", left)
	}

	p.waitEvaluates("the question's answer", `String(window.answered)`, "false")
}

// The access window a session ended under opens again for the next account.
//
// A sign-out reaches the ways out of the windows that create or correct a
// record, the day's, the second factor's and the clock's - not the access
// window's. Handing the screen back hid it with the form inside it, still counted
// as open, and a window counted as open is not opened a second time: whoever
// pressed Access next, on any account's row, was shown nothing until the page
// was loaded again.
func TestTheAccessWindowASessionEndedUnderOpensAgain(t *testing.T) {
	t.Parallel()

	const email = "leaver@example.com"

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, email, "leavers-password-1")

	p.run("open the accounts", p.openScreen("users"), chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))
	p.atRest()

	var id int

	p.evalJSON(fmt.Sprintf(`JSON.stringify(cache.users.find((u) => u.email === %q)?.id ?? 0)`, email), &id)

	if id == 0 {
		t.Fatal("the new account is not in the list")
	}

	access := fmt.Sprintf(`#table-users tr[data-record="%d"] [data-action="access"]`, id)

	p.run("open its access", p.click(access))
	p.waitShown("#form-access")

	// Through doLogout, as the windows' case above: the window stands over the
	// way out.
	p.run("sign out", chromedp.Evaluate(`doLogout(); true`, nil), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if overlays := p.count(".form-overlay"); overlays != 0 {
		t.Errorf("%d window(s) still stand behind the sign-in after signing out", overlays)
	}

	p.signIn(harness.AdminEmail, adminPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	p.run("open the accounts again", p.openScreen("users"), chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))
	p.atRest()
	p.run("open its access again", p.click(access))
	p.waitShown("#form-access")
}

// The month and the greeting an account was shown go with it as well.
//
// The calendar grid is not a table, so emptying the tables left the last
// account's days in it, each with its projects and hours, under the month's
// total - and a next account with no time of its own never draws over it,
// because the calendar returns before drawing for anybody who may not read
// entries. The greeting names whoever it greeted beside their day's hours and
// last entries, and is drawn again only when somebody arrives on it. The
// sign-out's own comment already counts rows left under a tab that is merely
// hidden as rows handed to the next person.
func TestASignOutTakesTheCalendarAndTheGreetingWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.bookAnHourOn(t, "A project of somebody else's")

	p.run("be greeted", p.click("#app-title"))
	p.waitForFilled("#welcome-title")

	// Booked behind the screen's back, so the screen is asked to catch up.
	p.run("look at the month", chromedp.Evaluate(`void refreshAll()`, nil),
		p.click(`.tab[data-view="calendar"]`),
		chromedp.WaitVisible("#calendar-days", chromedp.ByID))
	p.waitForText("#calendar-days", "A project of somebody else's")

	p.run("open the day", p.click(`#calendar-days .cal-projects`))
	p.waitShown("#calendar-day-card")

	// With the day's window still open, as a session that ends elsewhere does:
	// the day opens in a window since 2026-12-02, and the window covers the way
	// out somebody would press.
	p.run("sign out", chromedp.Evaluate(`void doLogout()`, nil),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	var left []string

	p.run("read what the next account would find", chromedp.Evaluate(`(() => {
		const left = [];

		for (const holder of ['#calendar-days', '#welcome-recent-list']) {
			if (document.querySelector(holder).childElementCount) left.push(holder + ' still holds what it drew');
		}

		for (const said of ['#calendar-summary', '#welcome-title', '#welcome-today', '#welcome-week-total',
			'#welcome-week-today', '#vacation-title', '#vacation-left']) {
			if (document.querySelector(said).textContent.trim()) left.push(said + ' says ' + document.querySelector(said).textContent);
		}

		if (!document.querySelector('#calendar-day-card').hidden) left.push('the day card is open');
		if (document.querySelector('.form-overlay')) left.push('a window still stands over the sign-in screen');

		return left;
	})()`, &left))

	for _, what := range left {
		t.Errorf("after the sign-out %s", what)
	}
}

// An answer the greeting asked for before the sign-out draws nothing after it.
//
// Every part of the greeting is fetched on its own and drawn when its answer
// arrives, and an answer can arrive after the account it was asked for has
// signed out. The sign-out empties the greeting, and the answer then drew the
// last account's entries and week back into it, behind the sign-in screen, for
// whoever signs in next. The case above found it in a full run of the suite and
// passed on its own, which is what a race looks like; here the order is forced.
// The answers are asked for while the session is still one and handed over only
// once the sign-out has emptied the screen.
//
// Twice, because the greeting asks in two rounds: the sentence about today first,
// and the week and the last entries only once it has it.
func TestAnAnswerTheGreetingAskedForBeforeTheSignOutDrawsNothing(t *testing.T) {
	t.Parallel()

	for _, held := range []struct {
		name    string
		pattern string
		answers int
	}{
		{"the sentence about today", `/api/v1/timesheets\?.*offset=0`, 1},
		{"the week and the last entries", `/api/v1/(me/days|timesheets\?from=[^&]+&to=[^&]+$)`, 2},
	} {
		t.Run(held.name, func(t *testing.T) {
			t.Parallel()

			p := open(t)
			p.readyWorker()
			p.bookAnHourOn(t, "A project of somebody else's")

			// The pattern goes in as a quoted string: inside a template literal \? is
			// only a question mark, and the last entries' pattern then matched nothing.
			p.run("hold the greeting's answers", chromedp.Evaluate(fmt.Sprintf(`(() => {
				window.held = [];
				window.read = 0;
				const real = window.fetch;
				const greeting = new RegExp(%q);
				window.fetch = (input, init) => {
					const url = typeof input === 'string' ? input : input.url;
					if (!greeting.test(url)) return real(input, init);

					// Asked now, while the session is still one, and answered when let go.
					const answer = real(input, init);

					return new Promise((resolve, reject) => window.held.push(() => answer.then((res) => {
						const json = res.json.bind(res);
						res.json = async () => {
							try {
								return await json();
							} finally {
								window.read += 1;
							}
						};
						resolve(res);
					}, reject)));
				};
				return 1;
			})()`, held.pattern), nil))

			p.run("be greeted", p.click("#app-title"))
			p.waitEvaluates("the greeting has asked", fmt.Sprintf(`String(window.held.length >= %d)`, held.answers), "true")

			// Pressed from the page rather than by the pointer: where the way out
			// stands on the bar is not what this is about.
			p.run("sign out", chromedp.Evaluate(`document.querySelector('#logout').click()`, nil),
				chromedp.WaitVisible("#form-login", chromedp.ByID))

			p.run("let the answers through", chromedp.Evaluate(`window.held.forEach((go) => go())`, nil))
			p.waitEvaluates("every answer has been read", `String(window.read >= window.held.length)`, "true")

			var left []string

			p.run("read what the next account would find", chromedp.Evaluate(`(() => {
				const left = [];

				for (const holder of ['#welcome-recent-list', '#welcome-week-bars']) {
					if (document.querySelector(holder).childElementCount) left.push(holder + ' holds what it drew');
				}

				for (const said of ['#welcome-today', '#welcome-week-total', '#welcome-week-today']) {
					const text = document.querySelector(said).textContent.trim();
					if (text) left.push(said + ' says ' + text);
				}

				return left;
			})()`, &left))

			for _, what := range left {
				t.Errorf("after the sign-out %s", what)
			}
		})
	}
}

// A sign-out takes the notices in the corner with it.
//
// A notice lingers for up to twenty seconds, and the stack sits above the sign-in
// screen on purpose - so whoever signed in next at the same desk read the last
// account's "Password changed", or a failure with that account's detail folded
// under it. Found by walking the interface: the administrator's password notice
// was still on screen after signing in as somebody else.
func TestASignOutTakesItsNoticesWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("raise a notice", chromedp.Evaluate(
		`toast('Something only this account was told')`, nil))
	p.waitShown("#toast .toast-note")

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	if left := p.text("#toast"); left != "" {
		t.Errorf("the sign-in screen still carries the last session's notice: %q", left)
	}
}

// What the installation's cards said they found goes with the account that asked.
//
// A connection test writes its verdict under its card, and a directory preview
// its counts, and nothing took either away: the sign-out resets the fields, the
// next account's load fills them with the running connection, and the line under
// them went on saying what the last account's typed connection had answered - a
// file "not there yet", under the database the installation runs on - beside a
// preview's "would be deleted" over a table the sign-out had emptied.
func TestASignOutTakesWhatTheInstallationsCardsFoundWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="data"]`),
		chromedp.WaitVisible("#form-datasource", chromedp.ByID))
	p.waitForFilled("#datasource-active")

	// Typed and the refill forced, as in TestTheDatabaseCardAsksBeforeItKeepsANewInstallation.
	p.run("name a file that is not there", chromedp.Evaluate(`(() => {
		const name = document.querySelector('#form-datasource').elements.name;

		name.value = 'elsewhere';
		name.dispatchEvent(new Event('input', { bubbles: true }));
	})()`, nil))
	p.run("reload the card underneath it", chromedp.Evaluate(`loadAdmin()`, nil, awaitPromise))
	p.run("test it", p.click("#datasource-test"))
	p.waitForText("#datasource-test-result", "The file does not exist yet")

	// The preview answered as a directory would, because no directory is there.
	p.run("a directory to preview", chromedp.Evaluate(`(() => {
		const real = window.fetch;

		window.fetch = async (input, init) => {
			if (String(input).includes('/settings/ldap/sync/preview')) {
				return new Response(JSON.stringify({ data: {
					dryRun: true, directoryUsers: 5, localExternal: 6, created: [],
					candidates: [{ userId: 9, name: 'Somebody gone', email: 'gone@example.com', timesheets: 3 }],
				} }), { status: 200, headers: { 'Content-Type': 'application/json' } });
			}

			return real(input, init);
		};

		return true;
	})()`, nil))
	p.showTabOf("#sync-preview")
	p.run("preview the synchronisation", p.click("#sync-preview"))
	p.waitForText("#sync-status", "Would be deleted: 1")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	var left []string

	p.run("read what the next account would find", chromedp.Evaluate(`(() => {
		const left = ['#datasource-test-result', '#ldap-test-result', '#openid-test-result', '#sync-status']
			.map((said) => document.querySelector(said))
			.filter((said) => said.textContent.trim())
			.map((said) => '#' + said.id + ' says ' + said.textContent.trim());

		if (!document.querySelector('#sync-result').hidden) left.push('#sync-result is up');

		return left;
	})()`, &left))

	for _, what := range left {
		t.Errorf("after the sign-out %s", what)
	}
}

// A table sorted after a sign-out shows the rows of the account signed in, not
// those of the account before.
//
// A heading's sort button is made once, the first time its table is drawn, and
// stays on the heading - the sign-out forgets every table's paging and leaves the
// headings alone. The button kept the paging it was made with, rows and all, so
// the next account to press it sorted the last account's rows into its own
// table: Bea, sorting her projects, was shown Ann's. On a list the server pages
// the same press did nothing at all, because it sorted the forgotten paging and
// the loader asked the new one.
func TestATableSortedAfterASignOutShowsOnlyTheNewAccountsRows(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		for (const [name, email] of [['Ann', 'ann@example.com'], ['Bea', 'bea@example.com']]) {
			await api('/users', {
				method: 'POST',
				body: JSON.stringify({ name, email, role: 'user', password: '`+teamPassword+`' }),
			});
		}
		return true;
	})()`, &made)

	p.signInAgainAs("ann@example.com")

	p.awaitJSON(`(async () => {
		await api('/projects', { method: 'POST', body: JSON.stringify({ name: 'Ann alone', startDate: todayISO() }) });
		await loadProjects();
		return true;
	})()`, &made)

	p.run("open Ann's projects", p.click(`.tab[data-view="projects"]`),
		chromedp.WaitVisible("#table-projects", chromedp.ByID))
	p.waitForText("#table-projects tbody", "Ann alone")

	p.awaitJSON(`(async () => {
		await api('/timesheets', { method: 'POST', body: JSON.stringify({ date: todayISO(), durationHours: 1, description: 'Ann worked' }) });
		return true;
	})()`, &made)
	showTimeView(p)
	p.waitForText("#table-timesheets tbody", "Ann worked")

	p.signInAgainAs("bea@example.com")

	p.run("open Bea's projects", p.click(`.tab[data-view="projects"]`),
		chromedp.WaitVisible("#table-projects", chromedp.ByID))
	p.atRest()
	p.run("sort them by name", p.click(`#table-projects thead th.sortable:nth-of-type(2) .sort-toggle`))
	p.atRest()

	if rows := p.text("#table-projects tbody"); strings.Contains(rows, "Ann alone") {
		t.Errorf("Bea's projects, sorted, show Ann's: %q", rows)
	}

	const byDay = `#table-timesheets thead th[data-sort="date"]`

	showTimeView(p)
	p.atRest()
	p.run("sort Bea's entries by day", p.click(byDay+" .sort-toggle"))
	p.waitEvaluates("the day heading's sort",
		`document.querySelector('`+byDay+`').getAttribute('aria-sort') ?? ''`, "ascending")
}
