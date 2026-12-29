//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// iconIn is the icon drawn in the first element a script finds: the name of its
// drawing and its colour, or a picture with its size in pixels, and nothing where
// there is none. A drawing the document does not hold takes up no room, and is not
// drawn.
func (p *page) iconIn(element string) string {
	p.t.Helper()

	var icon string

	p.evalJSON(`JSON.stringify((() => {
		const sign = (`+element+`)?.querySelector('.sign');
		if (!sign) return '';
		if (sign.localName === 'img') return 'a picture of ' + sign.naturalWidth + ' by ' + sign.naturalHeight;
		if (!sign.getBBox().width) return 'nothing drawn';

		return [sign.querySelector('use').getAttribute('href').replace('#sign-', ''), sign.dataset.tone].filter(Boolean).join(' ');
	})())`, &icon)

	return icon
}

// entryRow is a script finding the row of a table whose entry has the name given.
func entryRow(table, name string) string {
	return `[...document.querySelectorAll('` + table + ` tbody tr')]
		.find((row) => [...row.cells].some((cell) => cell.textContent === ` + jsString(name) + `))`
}

// What a ticket is sorted by is told apart by its icon wherever the ticket is
// shown: in the list, whose column has room for a priority's number alone, and in
// the ticket itself, where the state is a badge in its icon's colour. A customer reads the state as the service desk does, although the
// portal is told nothing else of it.
func TestATicketIsShownWithTheIconsOfWhatItIsSortedBy(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`
		const named = async (list, name) => (await api(list)).items.find((entry) => entry.name === name).id;

		await send('/tickets', { title: 'Printer jammed', body: 'Again.', queueId: await named('/queues', 'Service Desk'),
			priorityId: await named('/ticket-priorities', '2-high'), typeId: await named('/ticket-types', 'incident') });`)
	p.run("open the tickets", p.openScreen("tickets"), chromedp.Evaluate(`loadTicketPage()`, nil, awaitPromise))
	p.waitForText("#table-tickets tbody", "Printer jammed")

	// iconBeside finds the icon beside a name among the places a ticket shows one.
	iconBeside := func(places, name string) string {
		return p.iconIn(fmt.Sprintf(`[...document.querySelectorAll(%q)].find((place) => place.textContent === %q)`, places, name))
	}

	badge := func(place string) string {
		var tone string

		p.evalJSON(fmt.Sprintf(`JSON.stringify(document.querySelector(%q)?.dataset.tone ?? 'no badge')`, place+" .status"), &tone)

		return tone
	}

	for name, icon := range map[string]string{"Service Desk": "headset blue", "new": "letter green", "2": "dot orange"} {
		if got := iconBeside("#table-tickets tbody td", name); got != icon {
			t.Errorf("the list shows %q beside %q; want %q", got, name, icon)
		}
	}

	if said := p.attr(`#table-tickets td[data-column="priority"] [role="img"]`, "aria-label"); said != "2 high" {
		t.Errorf("the list shows a priority by its number, and says %q to whoever cannot see it", said)
	}

	if got := badge("#table-tickets tbody"); got != "green" {
		t.Errorf("the list's badge of a new ticket is in %q; want the green of its icon", got)
	}

	p.openTicketTitled("Printer jammed")

	for name, icon := range map[string]string{
		"Service Desk": "headset blue", "new": "letter green", "2 high": "dot orange", "incident": "exclamation orange",
	} {
		if got := iconBeside("#ticket-facts dd", name); got != icon {
			t.Errorf("the ticket shows %q beside %q; want %q", got, name, icon)
		}
	}

	p.becomeCustomerWithATicket(nil)
	p.run("open the portal", p.click(`.tab[data-view="portal"]`))
	p.waitForText("#table-portal tbody", "Laptop fan")

	if got, tone := iconBeside("#table-portal tbody td", "new"), badge("#table-portal tbody"); got != "letter green" || tone != "green" {
		t.Errorf("the portal shows a new ticket's state with %q, in %q; want what the service desk sees", got, tone)
	}
}

// laidOnEachOther gives a page two functions: what is seen on the screen where the colours given
// lie on each other, the lowest first, and the colours an element stands on, its own the last.
const laidOnEachOther = `
	const paint = document.createElement('canvas').getContext('2d');
	const laid = (...colours) => {
		for (const colour of colours) {
			paint.fillStyle = '#010203';
			paint.fillStyle = colour;
			if (paint.fillStyle === '#010203') throw new Error('a canvas cannot read ' + colour);
			paint.fillRect(0, 0, 1, 1);
		}

		return 'rgb(' + [...paint.getImageData(0, 0, 1, 1).data].slice(0, 3).join(', ') + ')';
	};
	const groundsOf = (element) => {
		const grounds = [];
		for (let at = element; at; at = at.parentElement) grounds.unshift(getComputedStyle(at).backgroundColor);

		return grounds;
	};
`

// Every colour an icon can have is seen on the ground it stands on, in both themes:
// a shape from three to one on, and the words of a state, which are in its icon's
// colour on a tint of it, from the four and a half that words are read from.
func TestEveryColourOfAnIconIsSeenOnItsGround(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	type seen struct {
		Tone, Sign, Card, Words, Badge string
	}

	for _, theme := range []string{"light", "dark"} {
		var tones []seen

		p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
			document.documentElement.dataset.theme = %q;
			%s
			const card = [...document.querySelectorAll('.card')].find((shown) => shown.checkVisibility());
			const grounds = groundsOf(card);

			return ICON_TONES.map((tone) => {
				const sign = iconOf({ name: 'dot', tone });
				const badge = statusBadge({ name: 'new', icon: { name: 'dot', tone } });
				card.append(sign, badge);

				const own = getComputedStyle(badge);
				const seen = {
					tone,
					sign: laid(...grounds, getComputedStyle(sign).color), card: laid(...grounds),
					words: laid(...grounds, own.backgroundColor, own.color), badge: laid(...grounds, own.backgroundColor),
				};

				sign.remove();
				badge.remove();

				return seen;
			});
		})())`, theme, laidOnEachOther), &tones)

		if len(tones) == 0 {
			t.Fatal("no colour was measured, so this compares nothing")
		}

		for _, tone := range tones {
			for _, pair := range []struct {
				what, over, ground string
				least              float64
			}{
				{"an icon", tone.Sign, tone.Card, 3},
				{"a state's name", tone.Words, tone.Badge, 4.5},
			} {
				ratio, err := contrastOf(pair.over, pair.ground, 1)
				if err != nil {
					t.Fatal(err)
				}

				if ratio < pair.least {
					t.Errorf("in the %s theme %s in %s is %s on %s: %.2f:1, want at least %.1f:1",
						theme, pair.what, tone.Tone, pair.over, pair.ground, ratio, pair.least)
				}
			}
		}
	}
}

// A name that needs a second line goes on under itself rather than under its icon,
// where the icon would read as one of the first line alone.
func TestAFoldedNameStandsUnderItselfRatherThanUnderItsIcon(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const name = "waiting for the customer to find the serial number of the device"

	p.makeThroughTheAPI(`await send('/ticket-states', { name: ` + jsString(name) + `, type: 'pending-reminder', icon: { name: 'clock' } });`)
	p.run("open the ticket setup on a telephone", chromedp.EmulateViewport(360, 780), p.openScreen("ticketsetup"))
	p.waitForText("#table-state tbody", name)

	var starts []string

	p.evalJSON(`JSON.stringify((() => {
		const words = document.createRange();
		words.selectNodeContents([...(`+entryRow("#table-state", name)+`).querySelector('td:has(> .sign)').childNodes].at(-1));

		return [...words.getClientRects()].map((line) => line.left.toFixed(0));
	})())`, &starts)

	if len(starts) < 2 {
		t.Fatalf("the name stands on %d line; this measures one that folds", len(starts))
	}

	if other := strings.ReplaceAll(strings.Join(starts, " "), starts[0], ""); strings.TrimSpace(other) != "" {
		t.Errorf("the lines of a name beside an icon start at %v; want them all at the first's", starts)
	}
}
