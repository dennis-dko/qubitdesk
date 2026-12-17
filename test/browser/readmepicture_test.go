//go:build browser

package browser

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
	"github.com/dennis-dko/qubitdesk/test/oidctest"
)

// readmePictures names the directory the README's pictures are written to.
const readmePictures = "QUBITDESK_README_PICTURES"

// The README's pictures are taken from the application rather than drawn.
//
// A screenshot in a README is a claim about what the application looks like, and
// it goes stale the way a comment does: silently, while everything around it
// moves on. So none of them is edited by hand. This books a year of somebody's
// working time through the API the screens read - five projects, days away, the
// times each recent day began and ended, a stopwatch running - and photographs
// the screens that show it, so a changed screen is one command away from a new
// picture: task readme:pictures.
//
// It is a camera rather than a check, so it runs only when asked and skips
// everywhere else, CI included. What it would assert is asserted screen by
// screen by the cases beside it.
func TestTheReadmePicturesAreTakenFromTheApplication(t *testing.T) {
	into := os.Getenv(readmePictures)
	if into == "" {
		t.Skip("takes the README's pictures only when asked: task readme:pictures")
	}

	if err := os.MkdirAll(into, 0o750); err != nil {
		t.Fatalf("cannot create %s: %v", into, err)
	}

	zone := afternoon(time.Now())
	provider := oidctest.Start(t)

	// INFO, so the live log has the request lines an administrator would see.
	p := openWith(t, "LOG_LEVEL=INFO")
	p.run("a desktop in the afternoon", chromedp.EmulateViewport(1280, 800),
		emulation.SetTimezoneOverride(zone))

	p.readyAdmin()
	p.awaitJSON(fmt.Sprintf(theInstallation, strconv.Quote(zone), strconv.Quote(provider.URL),
		strconv.Quote(oidctest.ClientID), strconv.Quote(oidctest.ClientSecret)), nil)
	p.reload()
	p.settled()

	p.showView("admin")
	p.showTabOf("#log-card")
	p.shootCard(into, "log", "#log-card")

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	// The whole sign-in screen rather than its card, for the sky behind it - in a
	// narrower window than the rest, so the card is not lost in it.
	p.run("a smaller window", chromedp.EmulateViewport(1040, 760))
	p.shoot(into, "signin")
	p.run("a desktop again", chromedp.EmulateViewport(1280, 800))

	p.signIn("robin@example.com", "robin-password-1")
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
	p.chooseTheme("light")

	p.awaitJSON(demoRecord, nil)
	p.reload()
	p.settled()

	today, first, last := p.shownMonth()
	from, to := first.Format(time.DateOnly), last.Format(time.DateOnly)

	p.showView("calendar")

	if first.Month() != today.Month() {
		p.run("go back a month", p.click("#calendar-prev"))
		p.waitEvaluates("the calendar's month", `ISO_DAY(currentCalendarMonth())`, from)
	}

	p.shoot(into, "calendar")
	p.showTabOf("#workday-card")
	p.shootCard(into, "workday", "#workday-card")

	// Back to the month: a screen comes back on the tab it was left on, and the
	// calendar's pictures further down are of the month.
	p.showTabOf("#month-card")

	p.showView("week")
	p.shootCard(into, "week", "#week-card")

	p.showView("timesheets")
	p.shootCard(into, "stopwatch", "#timer-card")
	p.showTabOf("#entries-card")
	p.run("search the month's meetings",
		chromedp.SendKeys("#filter-ts-q", "#meeting", chromedp.ByID),
		setPeriod("#filter-ts-from", "#filter-ts-to", from, to),
		chromedp.Evaluate(`document.querySelector('#filter-ts-to')
			.dispatchEvent(new Event('change', {bubbles: true}))`, nil))
	p.shootCard(into, "entry", "#view-timesheets .card:has(#table-timesheets)")

	p.showView("overtime")
	// After the hours of the days the screen arrived with, so they cannot land
	// over the month's.
	p.atRest()
	p.run("the month's hours", setPeriod("#statistics-from", "#statistics-to", from, to),
		p.click("#statistics-load"))
	p.shootCard(into, "activity", "#statistics-card",
		`#statistics-card h3[data-i18n="stats.perDay"]`, ".chart-wrap:has(#chart-days)")
	p.showTabOf("#year-card")

	if first.Year() != today.Year() {
		p.run("go back a year", p.click("#year-prev"))
		p.waitEvaluates("the year", `String(yearShown)`, strconv.Itoa(first.Year()))
	}

	p.shootCard(into, "year", "#year-card", "#year-card .table-wrap")
	p.showTabOf("#form-overtime")
	p.run("calculate the month's balance",
		setPeriod(`#form-overtime input[name="from"]`, `#form-overtime input[name="to"]`, from, to),
		p.click(`#form-overtime button[type="submit"]`))
	p.waitShown("#overtime-result")
	p.shootCard(into, "overtime", "#overtime-result")

	p.showView("report")
	p.run("evaluate the month",
		setPeriod(`#form-report input[name="from"]`, `#form-report input[name="to"]`, from, to),
		p.click(`#form-report button[type="submit"]`))
	p.waitShown("#report-result")
	p.run("as a pie", p.click(`#report-chart-switch [data-chart="pie"]`))
	p.shootCard(into, "report", "#report-result")
	p.showTabOf("#form-statement")
	p.run("work out the month's statement",
		setPeriod(`#form-statement input[name="from"]`, `#form-statement input[name="to"]`, from, to),
		p.click(`#form-statement button[type="submit"]`))
	p.waitShown("#statement-result")
	p.shootCard(into, "statement", "#statement-result")

	p.showView("projects")
	p.shootCard(into, "project", "#view-projects .card:has(#table-projects)")

	p.chooseTheme("dark")
	p.showView("calendar")
	p.shoot(into, "calendar-dark")
	p.chooseTheme("light")

	p.chooseLanguage("de")
	p.shoot(into, "calendar-de")
	p.chooseLanguage("en")

	// Opened at a desktop's width, because a telephone folds the tabs away.
	p.showView("timesheets")
	p.showTabOf("#timer-card")
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateScale(2)))
	p.shoot(into, "phone")

	photographTheInstaller(t, into, zone)
}

// afternoon names a zone in which it is early afternoon right now.
//
// The pictures show a day in progress - a morning booked, a stopwatch running
// since lunch - and which day that is, and what the clock reads, comes from the
// zone the installation keeps. Taken in Europe at one in the morning, the
// stopwatch had been running since the evening before. The fixed offsets of the
// tz database cover every hour, so whenever this runs there is one in which the
// record reads as an ordinary working afternoon. Their names are POSIX's, whose
// sign is the other way round: Etc/GMT-2 is two hours ahead of UTC.
func afternoon(now time.Time) string {
	offset := 14 - now.UTC().Hour()

	switch {
	case offset == 0:
		return "Etc/GMT"
	case offset > 0:
		return fmt.Sprintf("Etc/GMT-%d", offset)
	default:
		return fmt.Sprintf("Etc/GMT+%d", -offset)
	}
}

// shownMonth is the month the pictures show, worked out from the day the page
// says it is - the installation's zone decides that, not this machine's.
func (p *page) shownMonth() (today, first, last time.Time) {
	p.t.Helper()

	var day string

	p.run("read which day it is", chromedp.Evaluate(`todayISO()`, &day))

	today, err := time.Parse(time.DateOnly, day)
	if err != nil {
		p.t.Fatalf("the page's today %q is not a day: %v", day, err)
	}

	first, last = monthToShow(today)

	return today, first, last
}

// monthToShow is the month the pictures show, for a record that ends today:
// the current one once half of it is behind, and the one before until then.
// Taken on the first of a month, the current one held that single day, and the
// calendar, the working time, the entries, the hours, the balance and the
// statement each showed a day instead of a month.
func monthToShow(today time.Time) (first, last time.Time) {
	first = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)

	if today.Day() >= 15 {
		return first, today
	}

	first = first.AddDate(0, -1, 0)

	return first, first.AddDate(0, 1, -1)
}

// TestTheReadmePicturesShowAWholeMonthWhateverTheDay holds the camera to the
// month above across the turn of a month, of a year and a leap February.
func TestTheReadmePicturesShowAWholeMonthWhateverTheDay(t *testing.T) {
	for _, c := range []struct{ today, want string }{
		{"2026-12-01", "2026-11-01 2026-11-30"},
		{"2026-12-14", "2026-11-01 2026-11-30"},
		{"2026-12-15", "2026-12-01 2026-12-15"},
		{"2027-01-03", "2026-12-01 2026-12-31"},
		{"2028-03-02", "2028-02-01 2028-02-29"},
	} {
		today, err := time.Parse(time.DateOnly, c.today)
		if err != nil {
			t.Fatal(err)
		}

		first, last := monthToShow(today)

		if got := first.Format(time.DateOnly) + " " + last.Format(time.DateOnly); got != c.want {
			t.Errorf("taken on %s, the pictures show %s, want %s", c.today, got, c.want)
		}
	}
}

// setPeriod fills a pair of date fields the way the page does, so the box
// somebody reads holds the day as well as the one the form sends.
func setPeriod(fromField, toField, from, to string) chromedp.Action {
	return chromedp.Evaluate(fmt.Sprintf(`(() => {
		setDateField(document.querySelector(%q), %q);
		setDateField(document.querySelector(%q), %q);
	})()`, fromField, from, toField, to), nil)
}

// chooseTheme sets the appearance the way My account's profile does: chosen,
// then saved with the card. Left on its default it follows the time of day,
// which at night is dark - dark before a choice of dark has been kept, so this
// waits for the choice to be kept rather than for its colour.
func (p *page) chooseTheme(theme string) {
	p.t.Helper()

	p.run("choose "+theme, p.chooseOption("#theme-picker", theme), saveTheAppearance())
	p.waitEvaluates("the appearance "+theme+" kept and shown", fmt.Sprintf(`String(
		document.documentElement.dataset.themePreference === %[1]q &&
		document.documentElement.dataset.theme === window.qubitDeskTheme.resolve(%[1]q))`, theme), "true")
}

// saveTheAppearance saves the card the appearance and the language are chosen
// on, from wherever the page stands: the cases that change either do so on the
// way to something else, and the card itself is walked by
// TestTheAppearanceAndTheLanguageAreChosenOnMyAccountsProfile.
func saveTheAppearance() chromedp.Action {
	return chromedp.Evaluate(`document.querySelector('#appearance-card').requestSubmit()`, nil)
}

// showView opens a screen from its tab and waits for it to be drawn.
func (p *page) showView(view string) {
	p.t.Helper()

	p.run("open "+view, p.openScreen(view))
	p.waitShown("#view-" + view)
	p.settled()
}

// showTabOf presses the tab of the screen an element is on, as somebody looking
// for it would. The tab is read off the page rather than named here, so a card
// moved to another tab takes this with it.
func (p *page) showTabOf(selector string) {
	p.t.Helper()

	var tab string

	p.run("find the tab of "+selector, chromedp.Evaluate(fmt.Sprintf(`
		(() => {
			const panel = document.querySelector(%q)?.closest('[role="tabpanel"]');
			return panel ? '#' + panel.getAttribute('aria-labelledby') : '';
		})()`, selector), &tab))

	if tab == "" {
		p.t.Fatalf("%s is on no tab of a screen", selector)
	}

	p.run("open the tab of "+selector, p.click(tab))
}

// still waits for the screen to stop changing - nothing loading, no toast, no
// pointer over a control and no control focused - and puts it at the top, where
// the bar does not cover anything below it.
func (p *page) still() {
	p.t.Helper()

	p.atRest()
	p.waitFor("the toasts to go", func() bool { return p.count("#toast > *") == 0 })
	p.run("put the pointer away",
		chromedp.Evaluate(`document.activeElement?.blur(); window.scrollTo(0, 0)`, nil),
		chromedp.MouseEvent(input.MouseMoved, 1, 1))

	// The charts and the bar's highlight ease into place.
	time.Sleep(700 * time.Millisecond)
}

// shoot saves what the window shows as name.png in into.
func (p *page) shoot(into, name string) {
	p.t.Helper()

	p.still()

	var picture []byte

	p.run("photograph "+name, chromedp.CaptureScreenshot(&picture))
	keep(p.t, into, name, picture)
}

// shootCard saves one card as name.png in into, with a margin of the page around
// it, and without the parts of it hide names: the year's tiles are the picture,
// and the table of months under them would make it twice as tall.
func (p *page) shootCard(into, name, card string, hide ...string) {
	p.t.Helper()

	for _, part := range hide {
		p.run("put away "+part, chromedp.Evaluate(fmt.Sprintf(
			`document.querySelector(%q).style.display = 'none'`, part), nil))
	}

	p.still()

	var picture []byte

	p.run("photograph "+name, photograph(card, &picture))
	keep(p.t, into, name, picture)

	for _, part := range hide {
		p.run("bring back "+part, chromedp.Evaluate(fmt.Sprintf(
			`document.querySelector(%q).style.display = ''`, part), nil))
	}
}

// photographTheInstaller saves the screen a new installation opens on, in the
// zone the other pictures are taken in, so its sky is the afternoon's too.
func photographTheInstaller(t *testing.T, into, zone string) {
	t.Helper()

	app := harness.StartUnconfigured(t)

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), launch(t, "en-US")...)
	defer cancelAlloc()

	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()

	ctx, cancelTimeout := context.WithTimeout(ctx, 90*time.Second)
	defer cancelTimeout()

	var picture []byte

	// The window rather than the form alone, for the sky behind it: the sky is
	// fixed to the window, and a picture of the whole page would stretch it.
	if err := chromedp.Run(ctx,
		emulation.SetTimezoneOverride(zone),
		chromedp.EmulateViewport(1040, 760),
		chromedp.Navigate(app.BaseURL()),
		chromedp.WaitVisible("#heading", chromedp.ByID),
		chromedp.Sleep(time.Second),
		chromedp.CaptureScreenshot(&picture),
	); err != nil {
		t.Fatalf("photographing the installer: %v", err)
	}

	keep(t, into, "installer", picture)
}

// photograph captures the element the selector finds, with a margin of the page
// around it - beyond the window if it reaches further than the window does.
func photograph(selector string, picture *[]byte) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		var box struct{ X, Y, Width, Height float64 }

		if err := chromedp.Evaluate(fmt.Sprintf(`(() => {
			const r = document.querySelector(%q).getBoundingClientRect();
			return {X: r.left + scrollX, Y: r.top + scrollY, Width: r.width, Height: r.height};
		})()`, selector), &box).Do(ctx); err != nil {
			return err
		}

		const margin = 16

		shot, err := cdppage.CaptureScreenshot().
			WithCaptureBeyondViewport(true).
			WithClip(&cdppage.Viewport{
				X: box.X - margin, Y: box.Y - margin,
				Width: box.Width + 2*margin, Height: box.Height + 2*margin,
				Scale: 1,
			}).Do(ctx)
		*picture = shot

		return err
	})
}

// keep writes a picture.
func keep(t *testing.T, into, name string, picture []byte) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(into, name+".png"), picture, 0o644); err != nil {
		t.Fatalf("cannot write %s: %v", name, err)
	}

	t.Logf("%s.png: %d KB", name, len(picture)/1024)
}

// theInstallation is what the built-in administrator settles before anybody
// works: the zone, the public holidays of a state, a provider to sign in through,
// and the account whose year the pictures show.
const theInstallation = `(async () => {
	const put = (path, body) => api(path, {method: 'PUT', body: JSON.stringify(body)});
	await put('/settings/timezone', {timezone: %s});
	await put('/settings/holidays', {place: 'DE-BY'});
	await put('/settings/openid', {enabled: true, issuer: %s, clientId: %s, clientSecret: %s, label: ''});
	await api('/users', {method: 'POST', body: JSON.stringify({
		name: 'Robin Keller', email: 'robin@example.com', role: 'agent', password: 'robin-password-1'})});
	return true;
})()`

// demoRecord is somebody's last twelve months: five projects, three of them
// charged by the hour, three or four entries a working day with an activity in
// each, leave and a few days off sick, public holidays kept free, when each of
// the last two weeks' days began and ended, and a stopwatch running since
// shortly before one.
//
// The budgets are chosen to land one project past its budget and one in the
// last fifth of it, which is where the project list marks them; the activities
// are seven that keep seven different colours, where the charts would otherwise
// draw two of them alike.
const demoRecord = `(async () => {
	const pad = n => String(n).padStart(2, '0');
	const iso = d => d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate());
	const clock = minutes => pad(Math.floor(minutes / 60)) + ':' + pad(minutes % 60);
	const today = new Date();
	today.setHours(12, 0, 0, 0);
	const ago = n => { const d = new Date(today); d.setDate(d.getDate() - n); return d; };
	const post = (path, body) => api(path, {method: 'POST', body: JSON.stringify(body)});
	const put = (path, body) => api(path, {method: 'PUT', body: JSON.stringify(body)});
	const back = 365;

	const project = async (name, description, budgetHours, hourlyRate = null) => (await post('/projects', {
		name, description, budgetHours, startDate: iso(ago(back + 30)), status: 'active',
		billable: hourlyRate !== null, hourlyRate, currency: 'EUR'})).id;

	const web = await project('Website relaunch', 'New shop front and checkout', 800, 95);
	const app = await project('Mobile app', 'Release 2.4 for iOS and Android', 1000, 110);
	const support = await project('Customer support', 'Second-level tickets', null, 70);
	const tooling = await project('Internal tooling', 'Build pipeline and deployment', 160);
	const training = await project('Training', 'Courses and conferences', 100);

	const days = [
		[[web, 3.5, '#design Landing page layout'], [app, 2.5, '#review Release 2.4 pull requests'],
			[support, 1.5, '#support Ticket queue'], [tooling, 0.5, '#meeting Stand-up']],
		[[app, 4, '#development Offline sync'], [web, 2, '#meeting Sprint planning'],
			[support, 2.25, '#support Escalations']],
		[[web, 5, '#development Checkout flow'], [training, 1.5, '#ux Accessibility workshop'],
			[tooling, 1, '#devops CI pipeline']],
		[[app, 3, '#review Code review'], [support, 3, '#support Ticket queue'], [web, 2.75, '#design Icon set']],
		[[tooling, 2.5, '#devops Deployment scripts'], [app, 3.5, '#development Push notifications'],
			[web, 1.5, '#meeting Stakeholder demo'], [support, 1, '#support Ticket queue']],
	];

	const monday = (today.getDay() + 6) % 7;
	const away = new Set();
	for (const [first, length, kind] of [
		[monday + 4, 2, 'vacation'], [monday + 14, 1, 'sick'], [monday + 77, 12, 'vacation'],
		[monday + 133, 1, 'sick'], [monday + 196, 5, 'vacation'],
	]) {
		await post('/me/absences', {from: iso(ago(first)), to: iso(ago(first - length + 1)), kind});
		for (let i = 0; i < length; i++) away.add(iso(ago(first - i)));
	}

	const span = await api('/me/days?from=' + iso(ago(back)) + '&to=' + iso(ago(1)));
	for (const day of span.days) {
		if (day.holiday) away.add(day.date);
	}

	for (let n = back; n >= 1; n--) {
		const d = ago(n);
		if (d.getDay() === 0 || d.getDay() === 6 || away.has(iso(d))) continue;
		const plan = days[n % days.length];
		for (const [projectId, durationHours, description] of plan) {
			await post('/timesheets', {projectId, date: iso(d), durationHours, description});
		}
		if (n <= 14) {
			const begin = 8 * 60 + 15 + (n % 4) * 10;
			const end = begin + Math.round(plan.reduce((sum, e) => sum + e[1], 0) * 60) + 30;
			await put('/me/workdays/' + iso(d), {start: clock(begin), end: clock(end), breakMinutes: 30});
		}
	}

	for (const [projectId, durationHours, description] of [
		[tooling, 0.5, '#meeting Stand-up'], [support, 1.5, '#support Ticket queue'], [app, 2, '#review Code review'],
	]) {
		await post('/timesheets', {projectId, date: iso(today), durationHours, description});
	}

	await post('/me/templates', {projectId: tooling, durationHours: 0.5, description: '#meeting Stand-up'});
	await put('/me/vacation', {fromYear: today.getFullYear() - 1, days: 30});

	await post('/me/timer', {projectId: web, description: '#design Hero section'});
	await put('/me/timer', {startedAt: new Date(Date.now() - 80 * 60000).toISOString()});

	return true;
})()`
