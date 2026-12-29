//go:build browser

package browser

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// theCharts reads the charts over the list of assets, each by what stands over its bars, what its
// bars say as they are pointed at, and the way to the rest of them.
const theCharts = `[...document.querySelectorAll('#asset-charts > .card')].map((card) =>
	[...card.querySelectorAll('.chart-held > p, .count-bar, [data-rest]')]
		.map((part) => part.title || part.textContent).join(', ')).join(' | ')`

// assetBar is the bar of one of the charts that is told in the words given.
func assetBar(chart, words string) string {
	return fmt.Sprintf(`#asset-%s-chart .count-bar[aria-label=%q]`, chart, words)
}

// The charts count all the list is asked for rather than the page it is on: everything in use for
// what stands beside it, whatever the overview leaves out, and what a search found, past its use or
// not. With a class picked the states are that class's, and the classes stay to be compared.
func TestTheChartsCountAllTheAssetListIsAskedFor(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the assets", p.openScreen("assets"))
	p.waitEvaluates("an inventory with nothing in it", theCharts, "No assets. | No assets. | No assets.")

	p.makeThroughTheAPI(theHarboursAssets)

	const everythingInUse = "4 in 3 classes, Computer: 2, Hardware: 1, Location: 1 | " +
		"Production: 2, Maintenance: 1, Planned: 1 | " +
		"Warning: 1, Incident: 1, Computer: 1 (Warning: 0, Incident: 1), Location: 1 (Warning: 1, Incident: 0)"

	p.waitEvaluates("on the overview", theCharts, everythingInUse)
	p.pickAssets("All in use")
	p.waitEvaluates("everything in use", theCharts, everythingInUse)
	p.pickAssets("Computer")
	p.waitEvaluates("a class", theCharts,
		"2 of 4, Computer: 2, Hardware: 1, Location: 1 | Production: 2 | Warning: 0, Incident: 1, Computer: 1 (Warning: 0, Incident: 1)")
	p.pickAssets("Network")
	p.waitEvaluates("a class with nothing in it", theCharts, "0 of 4, Computer: 2, Hardware: 1, Location: 1 | No assets. | No assets.")
	p.run("two classes, as an address can ask for", chromedp.Evaluate(`location.hash = '#assets?inUse=true&class=' +
		['hardware', 'location'].map((name) => assetLists.classes.find((entry) => entry.name === name).id).join(',')`, nil))
	p.waitEvaluates("two classes", theCharts, "2 of 4, Computer: 2, Hardware: 1, Location: 1 | Maintenance: 1, Planned: 1 | "+
		"Warning: 1, Incident: 0, Location: 1 (Warning: 1, Incident: 0)")

	// A colleague adds one, which is counted as soon as anything else is picked.
	p.makeThroughTheAPI(makeAPlace + `await makeAPlace('Harbour gate'); return true;`)
	p.pickAssets("Overview")
	p.waitEvaluates("on the overview, with a colleague's", theCharts, "5 in 3 classes, Computer: 2, Location: 2, Hardware: 1 | "+
		"Production: 2, Expired: 1, Maintenance: 1, Planned: 1 | "+
		"Warning: 1, Incident: 2, Location: 2 (Warning: 1, Incident: 1), Computer: 1 (Warning: 0, Incident: 1)")

	p.submitSearch(assetSearch, "harbour")
	p.waitEvaluates("what a search found", theCharts, "3 in 1 class, Location: 3 | Expired: 1, Inactive: 1, Planned: 1 | "+
		"Warning: 1, Incident: 1, Location: 2 (Warning: 1, Incident: 1)")
	p.chooseLanguage("de")
	p.waitEvaluates("the same in German", theCharts, "3 in 1 Klasse, Standort: 3 | Abgelaufen: 1, Geplant: 1, Inaktiv: 1 | "+
		"Warnung: 1, Störung: 1, Standort: 2 (Warnung: 1, Störung: 1)")

	// Where no state means a warning there is no bar for one: it would ask for no state, and so for all.
	p.makeThroughTheAPI(`const states = (await api('/general-catalog?class=ITSM::Core::IncidentState')).items;
		await api('/general-catalog/' + states.find(({ functionality }) => functionality === 'warning').id,
			{ method: 'PUT', body: JSON.stringify({ functionality: 'operational' }) });`)
	p.waitEvaluates("where no state means a warning", theCharts, "3 in 1 Klasse, Standort: 3 | Abgelaufen: 1, Geplant: 1, Inaktiv: 1 | "+
		"Störung: 1, Standort: 1 (Störung: 1)")
}

// What the charts count is asked for once with what the lines beside the list count, and besides
// it where words were looked for. Another order of the list, or another of its pages, asks for
// neither. The list waits for both, so that it never stands under numbers of what it showed before.
func TestTheAssetsAreCountedOnceForTheLinesAndTheCharts(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.run("open the assets", p.openScreen("assets"))
	p.recordWhatIsAsked()

	counts := func(what string, do func(), want ...string) {
		t.Helper()

		p.atRest()
		p.whatWasAsked()
		do()
		p.atRest()

		var asked []string

		for _, request := range p.whatWasAsked() {
			if _, query, is := strings.Cut(request.URL, "/cmdb/items/breakdown?"); is {
				asked = append(asked, query)
			}
		}

		if strings.Join(asked, " ") != strings.Join(want, " ") {
			t.Errorf("%s asked for the counts %q, want %q", what, asked, want)
		}
	}

	counts("picking a class", func() { p.pickAssets("Computer") }, "inUse=true")
	counts("looking for words in it", func() { p.submitSearch(assetSearch, "server") }, "inUse=true", "q=server")
	counts("another order", func() { p.run("sort", p.click(`#table-asset th[data-sort="number"] button`)) })

	const said = `document.querySelector('#asset-list-card .list-said > p').textContent`

	p.holdTheAnswerTo("/cmdb/items/breakdown")
	p.pickAssets("All in use")
	p.awaitTheHeldAnswer()

	var meanwhile string

	p.awaitJSON(`new Promise((resolve) => setTimeout(() => resolve(`+said+`), 300))`, &meanwhile)

	if meanwhile != "Search result · Computer · 2 assets" {
		t.Errorf("with the counts still on their way the list says %q already", meanwhile)
	}

	p.answerTheHeldRequest()
	p.waitEvaluates("the list, once the counts are there", said, "All in use · 4 assets")
}

// A bar lists exactly what it counts and shows that it does, and pressed once more gives back what
// it was taken from. What the list is narrowed to stands over it, with the class still marked
// beside it, and whoever presses from the keyboard stays on the bar.
func TestABarOverTheAssetsListsWhatItCounts(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.run("open the assets", p.openScreen("assets"))

	const (
		everything = "All in use · 4 assets | #assets?inUse=true | Erika laptop, Harbour office, Printer, Web server"
		computers  = "Computer · 2 assets | #assets?inUse=true&class=computer | Erika laptop, Web server"
		marked     = `document.querySelector('#asset-picks [aria-current="true"] .lane-name')?.textContent ?? 'none'`
		pressed    = `(() => {
			const those = (is) => [...document.querySelectorAll('#asset-charts .count-bar')].filter(is).map((bar) => bar.title).join(', ');
			const told = those((bar) => bar.getAttribute('aria-pressed') === 'true');
			const drawn = those((bar) => getComputedStyle(bar).backgroundColor !== 'rgba(0, 0, 0, 0)');

			return told === drawn ? told : told + ', but drawn so: ' + drawn;
		})()`
	)

	press := func(chart, words, list, line, down string) {
		t.Helper()

		bar := assetBar(chart, words)

		p.waitShown(bar)
		p.run("press "+words, chromedp.Focus(bar, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
		p.waitEvaluates("what the bar of "+words+" lists", assetsListed, list)
		p.waitEvaluates("the line marked beside it", marked, line)
		p.waitEvaluates("the bar that is pressed", pressed, down)

		if on := p.whereFocusIs(bar); on != bar {
			t.Errorf("with the bar of %s pressed the focus is on %s", words, on)
		}
	}

	const critical = "Computer: 1 (Warning: 0, Incident: 1)"

	press("class", "Computer: 2", computers, "Computer", "Computer: 2")
	press("class", "Computer: 2", everything, "All in use", "")
	press("deployment", "Production: 2",
		"All in use · Production · 2 assets | #assets?inUse=true&deploymentState=production | Erika laptop, Web server", "All in use", "Production: 2")
	press("critical", "Warning: 1",
		"All in use · Warning · 1 asset | #assets?inUse=true&incidentState=warning | Harbour office", "All in use", "Warning: 1")
	press("critical", "Warning: 1", everything, "All in use", "")
	press("critical", critical,
		"Computer · with a warning or an incident · 1 asset | #assets?inUse=true&class=computer&critical=true | Web server", "Computer", critical)
	press("critical", critical, computers, "Computer", "Computer: 2")
	press("deployment", "Production: 2",
		"Computer · Production · 2 assets | #assets?inUse=true&class=computer&deploymentState=production | Erika laptop, Web server",
		"Computer", "Production: 2")
	press("critical", "Incident: 1",
		"Computer · Incident · 1 asset | #assets?inUse=true&class=computer&incidentState=incident | Web server", "Computer", "Incident: 1")
	p.waitEvaluates("what the browser's tab is called", `document.title`, "Assets: Computer · Incident – QubitDesk")
	p.reload()
	p.waitEvaluates("the bar that is pressed, once the page was loaded again", pressed, "Incident: 1")

	// What a search found is narrowed the same way, and stays what it found.
	p.pickAssets("Overview")
	p.submitSearch(assetSearch, "harbour")
	press("deployment", "Planned: 1",
		"Search result · Planned · 1 asset | #assets?q=harbour&deploymentState=planned | Harbour office", "none", "Planned: 1")
	p.waitEvaluates("the words that are looked for", `document.querySelector('`+assetSearch+`').value`, "harbour")
	press("deployment", "Planned: 1", "Search result · 2 assets | #assets?q=harbour | Harbour office, Harbour shed", "none", "")
}

// The charts are put away and brought back beside the search, as each account chooses in its
// browser. Where nobody chose they are shown only where the lanes stand beside the list: on a
// telephone they would stand between the search and what it finds.
func TestTheChartsAreShownWhereThereIsRoomOrAsTheReaderChose(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets)
	p.run("open the assets", p.openScreen("assets"))

	const (
		shown = `[document.querySelector('#asset-charts').checkVisibility(), document.querySelector('#asset-charts-turn').textContent,
			document.querySelector('#asset-charts-turn').getAttribute('aria-expanded')].join(', ')`
		there = "true, Hide charts, true"
		away  = "false, Show charts, false"
	)

	p.waitEvaluates("beside the lanes", shown, there)
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitEvaluates("on a telephone", shown, away)
	p.run("show them", p.click("#asset-charts-turn"))
	p.waitEvaluates("on a telephone, asked for", shown, there)

	if small := p.tooSmallToPress("#view-assets"); len(small) > 0 {
		t.Errorf("around the charts these are too small to press with a thumb: %v", small)
	}

	p.waitEvaluates("how far the page is wider than the screen", `String(document.documentElement.scrollWidth - innerWidth)`, "0")

	p.run("a window with room for them", chromedp.EmulateViewport(1280, 900))
	p.run("put them away", p.click("#asset-charts-turn"))
	p.waitEvaluates("put away", shown, away)
	p.pickAssets("Computer")
	p.waitForText("#asset-list-card .list-said", "Computer · 2 assets")
	p.waitEvaluates("put away, whatever is picked", shown, away)
	p.reload()
	p.waitForText("#asset-list-card .list-said", "Computer · 2 assets")
	p.waitEvaluates("put away, once the page was loaded again", shown, away)
	p.run("bring them back", p.click("#asset-charts-turn"))
	p.waitEvaluates("brought back", shown, there)
	p.waitEvaluates("what they count by then", theCharts,
		"2 of 4, Computer: 2, Hardware: 1, Location: 1 | Production: 2 | Warning: 0, Incident: 1, Computer: 1 (Warning: 0, Incident: 1)")
	p.run("put them away", p.click("#asset-charts-turn"))
	p.waitEvaluates("put away", shown, away)

	// Another account finds them as they open, with what its roles reach.
	p.becomeKeeperOfThePlaces()
	p.run("open the assets", p.openScreen("assets"))
	p.waitEvaluates("for a colleague", shown, there)
	p.waitEvaluates("what is counted for a colleague", theCharts, "3 in 2 classes, Computer: 2, Location: 1 | Production: 2, Planned: 1 | "+
		"Warning: 1, Incident: 1, Computer: 1 (Warning: 0, Incident: 1), Location: 1 (Warning: 1, Incident: 0)")
}

// Three charts stand beside each other wherever the lanes stand beside the list, so that the list
// is in sight under them; a chart with more bars than it has room for offers the rest, which stays
// once it was asked for until another account signs in, and a single one more is there at once.
func TestTheChartsLeaveTheAssetsInSight(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursAssets + `
		for (const [state, kind] of [['maintenance', 'building'], ['pilot', 'room'], ['repair', 'software'], ['review', 'network']]) {
			await makeOneThatIs(state, 'operational', kind, 'One in ' + state);
		}`)
	p.run("open the assets", p.openScreen("assets"))

	const (
		states     = "Maintenance: 2, Production: 2, Pilot: 1, Planned: 1, Repair: 1"
		deployment = `(` + theCharts + `).split(' | ')[1]`
	)

	p.waitEvaluates("a bar more than the first five", deployment, states+", Review: 1")
	p.makeThroughTheAPI(theHarboursAssets[:strings.Index(theHarboursAssets, "await makeOneThatIs")] +
		`await makeOneThatIs('test-qa', 'operational', 'location', 'One in test');`)
	p.waitEvaluates("two more than the first five", deployment, states+", Show 2 more")
	p.waitEvaluates("the classes, under a number that has the room of one", `(`+theCharts+`).split(' | ')[0]`,
		"9 in 7 classes, Computer: 2, Location: 2, Building: 1, Hardware: 1, Show 3 more")

	const rest = `#asset-deployment-chart [data-rest]`

	p.run("the rest, from the keyboard", chromedp.Focus(rest, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
	p.waitEvaluates("all of them", deployment, states+", Review: 1, Test/QA: 1")

	if sixth := assetBar("deployment", "Review: 1"); p.whereFocusIs(sixth) != sixth {
		t.Errorf("asked for the rest the focus is on %s, want it on the first bar that brought", p.whereFocusIs(sixth))
	}

	p.pickAssets("All in use")
	p.waitForText("#asset-list-card .list-said", "All in use · 9 assets")
	p.waitEvaluates("all of them still", deployment, states+", Review: 1, Test/QA: 1")

	for _, width := range []int64{1920, 1280, 1024, 1001} {
		var stand struct{ Lines, Least, Named int }

		p.run("a window", chromedp.EmulateViewport(width, 900))
		p.evalJSON(`JSON.stringify((() => {
			const cards = [...document.querySelectorAll('#asset-charts > .card')];
			const least = (what) => Math.floor(Math.min(...[...document.querySelectorAll('#asset-charts ' + what)].map((part) => part.clientWidth)));

			return { Lines: new Set(cards.map((card) => card.getBoundingClientRect().top)).size,
				Least: least('.count-bar-track'), Named: least('.count-bar-name') };
		})())`, &stand)

		if stand.Lines != 1 || stand.Least < 30 || stand.Named < 60 {
			t.Errorf("at %d pixels the charts stand on %d lines, their shortest track %d pixels long and their shortest name %d; "+
				"want one line, at least 30 and at least 60", width, stand.Lines, stand.Least, stand.Named)
		}
	}

	p.becomeColleague("Asset Reader")
	p.run("open the assets", p.openScreen("assets"))
	p.waitEvaluates("the first five for a colleague", deployment, states+", Show 2 more")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.waitEvaluates("what the charts hold once the colleague signed out", theCharts, " |  | ")
}

// A bar is as long as its count is against the longest of its chart, all of them drawn on one scale
// whatever their numbers are as wide as, and however short it is it is seen, on its card in both
// themes. One of two parts shows how much of it each is, in the colours the bars over it stand for,
// and one that counts what a state holds is in the colour of that state's icon.
func TestTheBarsOverTheAssetsAreDrawnToScale(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the assets", p.openScreen("assets"))
	p.waitEvaluates("an inventory with nothing in it", theCharts, "No assets. | No assets. | No assets.")
	p.atRest()
	p.run("counts of one figure and of four", chromedp.Evaluate(`(() => {
		const called = (entries, name) => entries.find((entry) => entry.name === name).id;
		const counted = (kind, incident, count) => ({ classId: called(assetLists.classes, kind),
			deploymentStateId: called(assetLists.deployment, 'production'), incidentStateId: called(assetLists.incident, incident), count });

		assetLists.charted = [counted('computer', 'operational', 800), counted('computer', 'warning', 300), counted('computer', 'incident', 100),
			counted('hardware', 'warning', 60), counted('location', 'incident', 1)];
		drawAssetCharts();
	})()`, nil))

	type bar struct {
		Long, Track float64
		Sign        string
		Parts       []struct {
			Long        float64
			Fill, Under string
		}
	}

	for _, theme := range []string{"light", "dark"} {
		var drawn map[string]bar

		p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
			document.documentElement.dataset.theme = %q;
			%s
			const long = (element) => element.getBoundingClientRect().width;

			return Object.fromEntries([...document.querySelectorAll('#asset-charts .count-bar')].map((bar) => {
				const sign = bar.querySelector('.count-bar-name > *');
				const { backgroundColor, color } = getComputedStyle(sign);

				return [bar.title, { Long: long(bar.querySelector('.count-bar-fill')), Track: long(bar.querySelector('.count-bar-track')),
					Sign: laid(sign.matches('.chart-key') ? backgroundColor : color),
					Parts: [...bar.querySelectorAll('.count-bar-fill > *')].map((part) =>
						({ Long: long(part), Fill: laid(...groundsOf(part)), Under: laid(...groundsOf(bar.closest('.card'))) })) }];
			}));
		})())`, theme, laidOnEachOther), &drawn)

		for words, bar := range drawn {
			for _, part := range bar.Parts {
				ratio, err := contrastOf(part.Fill, part.Under, 1)
				if err != nil {
					t.Fatal(err)
				}

				if ratio < 3 || part.Long < 2.5 {
					t.Errorf("in the %s theme a part of the bar of %s is %.1f pixels of %s on %s, %.2f:1; want at least 3 pixels and 3:1",
						theme, words, part.Long, part.Fill, part.Under, ratio)
				}
			}
		}

		near := func(what string, got, want float64) {
			t.Helper()

			if got < want-1.5 || got > want+1.5 {
				t.Errorf("in the %s theme %s is %.1f pixels long, want %.1f", theme, what, got, want)
			}
		}

		longest, short := drawn["Computer: 1,200"], drawn["Hardware: 60"]
		near("the longest bar", longest.Long, longest.Track)
		near("the track beside a count of two figures", short.Track, longest.Track)
		near("the bar of 60 beside one of 1,200", short.Long, longest.Track*60/1200)

		both, warned := drawn["Computer: 400 (Warning: 300, Incident: 100)"], drawn["Hardware: 60 (Warning: 60, Incident: 0)"]
		if len(both.Parts) != 2 || len(warned.Parts) != 1 {
			t.Fatalf("with warnings and incidents a bar has %d parts and with warnings alone %d, want 2 and 1, in %v",
				len(both.Parts), len(warned.Parts), slices.Collect(maps.Keys(drawn)))
		}

		near("the warnings' part", both.Parts[0].Long, (both.Long-2)*300/400)
		near("the incidents' part", both.Parts[1].Long, (both.Long-2)*100/400)

		production, warnings, incidents := drawn["Production: 1,261"], drawn["Warning: 360"], drawn["Incident: 101"]
		if len(production.Parts) != 1 || production.Parts[0].Fill != production.Sign {
			t.Errorf("in the %s theme the bar of a state is drawn %+v beside an icon in %s", theme, production.Parts, production.Sign)
		}

		if both.Parts[0].Fill != warnings.Sign || both.Parts[1].Fill != incidents.Sign || warnings.Sign == incidents.Sign {
			t.Errorf("in the %s theme warnings and incidents are drawn in %s and %s, and said to be drawn in %s and %s",
				theme, both.Parts[0].Fill, both.Parts[1].Fill, warnings.Sign, incidents.Sign)
		}
	}
}
