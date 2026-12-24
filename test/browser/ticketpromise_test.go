//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// ticketsUnderGold opens "Printer jams" (1) under an SLA that promises everything and warns
// after four fifths of it, "A quiet one" (2) under one that promises nothing, and "Under
// none" (3).
const ticketsUnderGold = `
	const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk').id;
	const gold = await send('/service-levels', { name: 'Gold', firstResponseMinutes: 60, updateMinutes: 120, solutionMinutes: 480, warnPercent: 80 });
	const quiet = await send('/service-levels', { name: 'No escalation' });
	for (const [title, serviceLevelId] of [['Printer jams', gold.id], ['A quiet one', quiet.id], ['Under none']]) {
		await send('/tickets', { title, body: 'It broke.', queueId: desk, serviceLevelId });
	}
`

// promiseCard is how the card of a ticket's SLA stands: whether it is shown and open, the
// colour of its head, what the head says beside its title, and what is under it, each
// promise in lines parted by a stroke.
type promiseCard struct {
	Shown, Open bool
	Tone        string
	Head, Said  []string
}

// readsPromises answers a promiseCard. A colour is the head's own only where it is drawn.
const readsPromises = `JSON.stringify((() => {
	const card = document.querySelector('#ticket-promises');
	const lines = (part) => part.innerText.trim().split(/\s*\n\s*/).join(' | ');
	const seen = (selector) => [...card.querySelectorAll(selector)].filter((part) => part.checkVisibility()).map(lines);
	return {
		Shown: card.checkVisibility(), Open: card.open,
		Tone: getComputedStyle(card.querySelector('summary')).backgroundColor === 'rgba(0, 0, 0, 0)' ? '' : card.dataset.tone,
		Head: seen('.promise-marks > *'), Said: seen('.promise, .promises > *:not(.promises-in-full)'),
	};
})())`

// promises reads the card of the open ticket's SLA.
func (p *page) promises() promiseCard {
	p.t.Helper()

	var card promiseCard

	p.evalJSON(readsPromises, &card)

	return card
}

// Under what a ticket is stands a card saying how its SLA stands: folded at first, with a
// mark for each promise in its head, and opened with the lines of each. It stays as it was
// left while the ticket is read again, says what the ticket waiting and being finished
// change, and is folded again for another ticket. An SLA that promises nothing says so, and
// a ticket under none has no such card.
func TestHowATicketsSLAStandsIsSaidUnderWhatItIs(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsUnderGold)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-heading", "Printer jams")

	running := []string{"First response: running", "Next response: running", "Solution: running"}

	if card := p.promises(); !card.Shown || card.Open || card.Tone != "" || !slices.Equal(card.Head, running) || len(card.Said) > 0 {
		t.Errorf("the ticket's SLA stands as %+v, want folded and in no colour, saying %q", card, running)
	}

	if facts := p.text("#ticket-facts"); strings.Contains(facts, "SLA") {
		t.Errorf("what the ticket is says how its SLA stands as well: %q", facts)
	}

	p.run("open the card", p.click("#ticket-promises > summary"))

	card := p.promises()
	if !card.Open || len(card.Head) > 0 || len(card.Said) != 4 || card.Said[0] != "SLA/service agreement | Gold" {
		t.Fatalf("opened, the card says %+v, want the SLA's name and each promise, and nothing beside its title", card)
	}

	for place, promise := range running {
		if said := card.Said[place+1]; !strings.HasPrefix(said, promise+" | Start time | ") || !strings.Contains(said, " left | Violation | no") {
			t.Errorf("the promise says %q, want %q with its lines", said, promise)
		}
	}

	change := func(state, more string) {
		p.run("set it to "+state, chromedp.Evaluate(`api('/tickets/1', { method: 'PUT', body: JSON.stringify({
			stateId: cache.states.find((state) => state.name === '`+state+`').id`+more+` }) }).then(() => readTheTicketAgain(1))`, nil, awaitPromise))
	}

	change("pending-reminder", `, pendingUntil: new Date(Date.now() + 3600e3).toISOString()`)

	if card = p.promises(); !card.Open || !strings.HasPrefix(card.Said[2], "Next response: suspended | ") || !strings.Contains(card.Said[2], " | Target time | suspended | ") {
		t.Errorf("while the ticket waits its card says %+v, want it open still and the next response suspended", card)
	}

	change("closed", "")

	if card = p.promises(); card.Tone != "green" || len(card.Said) != 3 || !strings.HasPrefix(card.Said[1], "First response: fulfilled | ") ||
		!strings.HasPrefix(card.Said[2], "Solution: fulfilled | ") || !strings.Contains(card.Said[2], " early | Violation | no") {
		t.Errorf("once the ticket is finished its card says %+v, want a green one with the two promises that are left fulfilled", card)
	}

	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "A quiet one")

	if card = p.promises(); !card.Shown || card.Open || card.Tone != "" || len(card.Head) > 0 {
		t.Errorf("under an SLA that promises nothing the card stands as %+v, want folded again and nothing beside its title", card)
	}

	p.run("open the card", p.click("#ticket-promises > summary"))

	if card = p.promises(); !slices.Equal(card.Said, []string{"SLA/service agreement | No escalation", "This SLA sets no times."}) {
		t.Errorf("under an SLA that promises nothing the card says %q", card.Said)
	}

	p.goToAddress("tickets/3")
	p.waitForText("#ticket-heading", "Under none")

	if card = p.promises(); card.Shown {
		t.Errorf("a ticket under no SLA has the card %+v", card)
	}
}

// The head of the card takes the colour of the worst promise, green and grey only where every
// one is fulfilled or suspended, and none while they run.
func TestTheHeadOfAnSLAsCardIsColouredByTheWorstPromise(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith("null")

	for _, tc := range []struct{ states, tone string }{
		{"running running", ""}, {"kept running", ""}, {"kept suspended", ""}, {"suspended running", ""},
		{"kept warned", "yellow"}, {"warned broken", "red"}, {"broken kept", "red"}, {"broken suspended", "red"},
		{"suspended suspended", "grey"}, {"kept kept", "green"}, {"", ""},
	} {
		p.run("draw "+tc.states, chromedp.Evaluate(`drawTicketPromises({ serviceLevelId: 1, promises: `+jsString(tc.states)+`.split(' ').filter(Boolean)
			.map((state, i) => ({ promise: ['firstResponse', 'solution'][i], state, from: '2026-12-21T09:00:00Z', due: null, warnAt: null, keptAt: null,
				deviationMinutes: null, serviceDeviationMinutes: null })) })`, nil))

		if card := p.promises(); card.Tone != tc.tone {
			t.Errorf("with its promises %s the card's head is %q, want %q", tc.states, card.Tone, tc.tone)
		}
	}
}

// A promise is said in full in seven lines, whichever way it stands: its moments in the
// reader's zone with that zone's name, how far off its moment it is on which side of it - in
// days by the wall, in hours of service time, which has no days of twenty-four - and whether
// it was violated.
func TestAPromiseIsSaidInFull(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTicketWith("null")
	p.chooseLanguage("de")
	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "Beta printer")
	p.run("draw a promise in every state", chromedp.Evaluate(`(() => {
		me.user.effectiveTimezone = 'Europe/Berlin';
		const from = '2026-12-21T09:00:00Z';
		const due = '2026-12-21T10:00:00Z';
		const warnAt = '2026-12-21T09:48:00Z';
		drawTicketPromises({ serviceLevelId: 1, promises: [
			{ promise: 'firstResponse', state: 'broken', from, due, warnAt, keptAt: '2026-12-24T03:30:00Z', deviationMinutes: 3930, serviceDeviationMinutes: 1470 },
			{ promise: 'update', state: 'suspended', from, due: null, warnAt: null, keptAt: null, deviationMinutes: null, serviceDeviationMinutes: null },
			{ promise: 'solution', state: 'kept', from, due, warnAt: null, keptAt: '2026-12-21T08:30:00Z', deviationMinutes: -90, serviceDeviationMinutes: 0 },
			{ promise: 'solution', state: 'warned', from, due, warnAt, keptAt: null, deviationMinutes: -2880, serviceDeviationMinutes: -960 },
			{ promise: 'solution', state: 'running', from, due, warnAt: null, keptAt: null, deviationMinutes: -5, serviceDeviationMinutes: -5 },
			{ promise: 'solution', state: 'broken', from, due, warnAt: null, keptAt: null, deviationMinutes: 1, serviceDeviationMinutes: 1 },
		] });
		document.querySelector('#ticket-promises').open = true;
	})()`, nil))

	const from, due = "Startzeitpunkt | 21.12.2026, 10:00 MEZ | Zielzeit | ", "21.12.2026, 11:00 MEZ | Erfüllungszeitpunkt | "

	want := []string{
		"Reaktionszeit: verletzt | " + from + due + "24.12.2026, 04:30 MEZ | Erinnerung | 21.12.2026, 10:48 MEZ | " +
			"Abweichung (Servicezeit) | 24 Std. 30 Min. zu spät | Abweichung | 2 Tg. 17 Std. 30 Min. zu spät | Verletzung | ja",
		"Nächste Antwort: ausgesetzt | " + from + "ausgesetzt | Erfüllungszeitpunkt | – | Erinnerung | – | " +
			"Abweichung (Servicezeit) | – | Abweichung | – | Verletzung | nein",
		"Lösung: erfüllt | " + from + due + "21.12.2026, 09:30 MEZ | Erinnerung | – | " +
			"Abweichung (Servicezeit) | 0 Min. | Abweichung | 1 Std. 30 Min. früher | Verletzung | nein",
		"Lösung: Erinnerung erreicht | " + from + due + "– | Erinnerung | 21.12.2026, 10:48 MEZ | " +
			"Abweichung (Servicezeit) | noch 16 Std. | Abweichung | noch 2 Tg. | Verletzung | nein",
		"Lösung: läuft | " + from + due + "– | Erinnerung | – | " +
			"Abweichung (Servicezeit) | noch 5 Min. | Abweichung | noch 5 Min. | Verletzung | nein",
		"Lösung: verletzt | " + from + due + "– | Erinnerung | – | " +
			"Abweichung (Servicezeit) | 1 Min. zu spät | Abweichung | 1 Min. zu spät | Verletzung | ja",
	}

	if said := p.promises().Said[1:]; !slices.Equal(said, want) {
		t.Errorf("the promises are said as\n%s\nwant\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}
}

// How the promises stand is read again while one of them is owed, because their time runs on
// while nobody writes: what has changed meanwhile is said without the ticket being opened
// again. Nothing is asked once none is owed any more, nor while another screen is shown, and
// an answer that comes once another ticket is open is not drawn into that one's card.
func TestThePromisesOnScreenAreReadAgainWhileOneIsOwed(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsUnderGold)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-heading", "Printer jams")

	p.run("note what is asked", chromedp.Evaluate(`(() => {
		const real = api;
		window.asked = [];
		window.api = (path, options) => { window.asked.push(path + (options?.background ? ' by itself' : '')); return real(path, options); };
	})()`, nil))

	asks := func() []string {
		p.settled()

		var asked []string

		p.run("read them again", chromedp.Evaluate(`window.asked.length = 0; readThePromisesAgain()`, nil, awaitPromise))
		p.evalJSON(`JSON.stringify(window.asked.filter((path) => /^\/tickets\/\d/.test(path)))`, &asked)

		return asked
	}

	p.run("the overview", p.openScreen("overview"))
	p.waitShown("#view-overview")

	if asked := asks(); len(asked) > 0 {
		t.Errorf("with another screen shown the page asked for %q", asked)
	}

	p.goToAddress("tickets/1")
	p.waitShown("#ticket-detail")

	client := adminSession(t, p)
	adminCall(t, client, p.app.BaseURL(), "PUT", "/tickets/1", map[string]any{"serviceLevelId": 1, "stateId": closedState(t, p)})

	if asked := asks(); !slices.Equal(asked, []string{"/tickets/1 by itself"}) {
		t.Errorf("with a promise owed the page asked for %q, want the ticket alone, as a request nobody made", asked)
	}

	if card := p.promises(); card.Tone != "green" || !slices.Equal(card.Head, []string{"First response: fulfilled", "Solution: fulfilled"}) {
		t.Errorf("once a colleague has finished the ticket its card says %+v", card)
	}

	if asked := asks(); len(asked) > 0 {
		t.Errorf("with nothing owed any more the page asked for %q", asked)
	}

	adminCall(t, client, p.app.BaseURL(), "PUT", "/tickets/2", map[string]any{"serviceLevelId": 1})
	p.goToAddress("tickets/2")
	p.waitForText("#ticket-heading", "A quiet one")
	p.settled()
	p.holdTheAnswerTo("GET /tickets/2")
	p.run("read them again", chromedp.Evaluate(`void readThePromisesAgain()`, nil))
	p.awaitTheHeldRequest()
	p.goToAddress("tickets/3")
	p.waitForText("#ticket-heading", "Under none")
	p.answerTheHeldRequest()

	if card := p.promises(); card.Shown {
		t.Errorf("the last ticket's promises were drawn into the card of the next one: %+v", card)
	}
}

// closedState is the id of the state a finished ticket is in.
func closedState(t *testing.T, p *page) uint {
	t.Helper()

	var id uint

	p.evalJSON(`JSON.stringify(cache.states.find((state) => state.name === 'closed').id)`, &id)

	return id
}

// The promises stand side by side where there is room, a moment never parted from its zone,
// and under one another on a telephone, where nothing of the card, its head's marks included,
// is wider than the screen and the head's marks stand under the title rather than beside it.
// The head's colour keeps to the card's corners.
func TestThePromisesStandSideBySideWhereThereIsRoom(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsUnderGold)
	p.chooseLanguage("de")
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-heading", "Printer jams")

	type laid struct {
		Tops, Over, Title int
		Parted            []string
		Corners, Under    bool
	}

	read := func(what string) laid {
		p.drawn()
		p.atRest()

		var seen laid

		p.evalJSON(`JSON.stringify((() => {
			const card = document.querySelector('#ticket-promises');
			const edge = card.getBoundingClientRect().right;
			const parts = [...card.querySelectorAll('.promise, .promise *, .promise-marks *, h2')].filter((part) => part.checkVisibility());
			const lines = (part) => {
				const words = document.createRange();
				words.selectNodeContents(part);
				return new Set([...words.getClientRects()].map((line) => Math.round(line.top))).size;
			};
			const round = (part) => parseFloat(getComputedStyle(part).borderTopLeftRadius);
			const [title, mark] = ['h2', '.promise-marks > *'].map((part) => card.querySelector(part).getBoundingClientRect());
			return {
				Title: lines(card.querySelector('h2')),
				Under: mark.top >= title.bottom && Math.abs(mark.left - title.left) < 1,
				Parted: parts.filter((part) => part.matches('dd') && lines(part) > 1).map((part) => part.textContent),
				Corners: round(card) > 1 && round(card.querySelector('summary')) === round(card) - parseFloat(getComputedStyle(card).borderTopWidth),
				Tops: new Set([...card.querySelectorAll('.promise')].map((part) => Math.round(part.getBoundingClientRect().top))).size,
				Over: Math.max(document.documentElement.scrollWidth - document.documentElement.clientWidth,
					...parts.map((part) => Math.ceil(part.getBoundingClientRect().right - edge))),
			};
		})())`, &seen)

		if seen.Over > 0 {
			t.Errorf("%s something is %d pixels wider than the card or the screen", what, seen.Over)
		}

		if seen.Title != 1 || !seen.Corners {
			t.Errorf("%s the title takes %d lines and the head keeping to the card's corners is %v", what, seen.Title, seen.Corners)
		}

		return seen
	}

	p.run("a wide window", chromedp.EmulateViewport(1440, 900))

	if seen := read("folded in a wide window"); seen.Under {
		t.Error("in a wide window the marks of the head stand under its title, want them beside it")
	}

	p.run("open the card", p.click("#ticket-promises > summary"))

	if seen := read("open in a wide window"); seen.Tops != 1 || len(seen.Parted) > 0 {
		t.Errorf("in a wide window the promises begin at %d heights and %q take a second line, want them side by side with a line for each",
			seen.Tops, seen.Parted)
	}

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

	if seen := read("open on a telephone"); seen.Tops != 3 {
		t.Errorf("on a telephone the promises begin at %d heights, want each under the last", seen.Tops)
	}

	p.saveShot(t, "ticketpromise-phone.png")
	p.run("fold the card", p.click("#ticket-promises > summary"))

	if seen := read("folded on a telephone"); !seen.Under {
		t.Error("on a telephone the marks of the head do not stand under its title")
	}

	if small := p.tooSmallToPress("#ticket-promises"); len(small) > 0 {
		t.Errorf("these are too small for a finger: %q", small)
	}
}
