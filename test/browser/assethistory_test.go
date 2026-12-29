//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// aLaptopWithAPast makes a location, the first asset, and a laptop, the second, of five
// versions: what it is called and says of itself changes with the second, what it is made of
// with the third, its class asks for something else by the fourth, and the fifth says the same
// as that one in another order. A contact it named first is gone by the end.
const aLaptopWithAPast = makeAPlace + `
	const office = await makeAPlace('Harbour office');
	const [erika, max] = [await send('/contacts', { name: 'Erika Musterfrau' }), await send('/contacts', { name: 'Max Muster' })];
	const valueOf = async (list, name) => (await api('/general-catalog?class=' + list)).items.find((value) => value.name === name).id;
	const says = (data, section, said) => Object.assign(data[section][0].sub, Object.fromEntries(Object.entries(said).map(([key, values]) =>
		[key, values.map((value) => (typeof value === 'object' ? value : { value: String(value) }))])));
	const yes = [{ value: String(await valueOf('ITSM::ConfigItem::YesNo', 'yes')) }];
	const desk = 'The laptop stands on the desk by the window of the harbour office and is taken home on Fridays with its bag.';

	const laptop = await makeAnItem('computer', 'Erika laptop', (data) => {
		says(data, 'SectionGeneral', { Vendor: ['Acme'], Description: [desk] });
		says(data, 'SectionOwner', { OwnerContact: [erika.id] });
		says(data, 'SectionHardware', { RAM: ['8 GB', '16 GB', '32 GB'] });
		says(data, 'SectionNetwork', { NIC: [
			{ value: 'eth0', sub: { IPoverDHCP: yes, IPAddress: [{ value: '192.0.2.7' }] } },
			{ value: 'eth1', sub: { IPoverDHCP: yes, IPAddress: [{ value: '192.0.2.8' }] } }] });
	});
	const change = async (how) => {
		const { name, deploymentStateId, incidentStateId, data } = (await api('/cmdb/items/' + laptop.id)).version;
		const next = { name, deploymentStateId, incidentStateId, data };
		how(next, data);
		await send('/cmdb/items/' + laptop.id + '/versions', next);
	};
	const [production, operational, type] = [await valueOf('ITSM::ConfigItem::DeploymentState', 'production'),
		await valueOf('ITSM::Core::IncidentState', 'operational'), await valueOf('ITSM::ConfigItem::Computer::Type', 'laptop')];

	await change((next, data) => {
		Object.assign(next, { name: 'Max laptop', deploymentStateId: production, incidentStateId: operational });
		says(data, 'SectionOwner', { OwnerContact: [max.id] });
	});
	await change((next, data) => {
		says(data, 'SectionGeneral', { Type: [type], Location: [office.id], Description: [desk + ' The battery was replaced.'] });
		says(data, 'SectionNetwork', { NIC: [{ value: 'eth1', sub: { IPoverDHCP: yes, IPAddress: [{ value: '192.0.2.9' }] } }] });
		says(data, 'SectionHardware', { RAM: ['8 GB', '32 GB'] });
		says(data, 'SectionWarranty', { FirstUsageDate: ['2026-11-22'] });
	});

	const computer = classes.find((entry) => entry.name === 'computer');
	const [{ attributes }] = (await api('/cmdb/classes/' + computer.id + '/definitions')).items;
	const general = attributes.find((section) => section.key === 'SectionGeneral');
	general.sub = [...general.sub.filter(({ key }) => key !== 'Vendor'),
		{ key: 'AssetTag', name: 'Asset tag', type: 'Text', countMin: 0, countDefault: 1, countMax: 1 }];
	await send('/cmdb/classes/' + computer.id + '/definitions', { attributes });

	await change((next, data) => {
		delete data.SectionGeneral[0].sub.Vendor;
		says(data, 'SectionGeneral', { AssetTag: ['T-1'] });
	});
	await change((next, data) => says(data, 'SectionHardware', { RAM: ['32 GB', '8 GB'] }));
	await api('/contacts/' + erika.id, { method: 'DELETE' });
`

// whatHappened reads the history of the open asset as it is listed, without when it happened.
const whatHappened = `JSON.stringify([...document.querySelectorAll('#table-asset-history > tbody > tr')].map((row) =>
	['action', 'comment', 'by', 'version'].map((column) => row.querySelector('[data-column="' + column + '"]').textContent).join(' | ')))`

// What happened to an asset is read out of its versions, the latest first: what each says
// otherwise than the one before it, by its place in the form and from what to what it went, in
// the reader's words. One taken out of several is told as that and not as a change of those
// after it, a long text from where it changed, and what a contact is called whom nobody finds
// any more is not known. A version that says the same in another order says that it is there.
func TestAnAssetsHistoryTellsWhatEachVersionChanged(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLaptopWithAPast)

	saved := p.takeDownloads()

	for _, reads := range []struct {
		language, history, head, between string
		kinds, want                      []string
	}{
		{
			"en", "History", `"Action","Comment","Created","Created by","Version"`, `","`,
			[]string{"Asset created", "Attribute changed", "Class definition changed", "Deployment state changed", "Incident state changed", "Name changed", "New version"},
			[]string{
				"New version |  | 5",
				"Class definition changed | Version 1 → Version 2 | 4",
				"Attribute changed | General › Asset tag: – → T-1 | 4",
				"Attribute changed | General › Vendor: Acme → – | 4",
				"Attribute changed | General › Type: – → Laptop | 3",
				"Attribute changed | General › Location: – → Harbour office | 3",
				"Attribute changed | General › Description: …\u00a0bag. → …\u00a0bag. The battery was replaced. | 3",
				"Attribute changed | Network › Network interface › IP address: 192.0.2.8 → 192.0.2.9 | 3",
				"Attribute changed | Network › Network interface 1: eth0 → – | 3",
				"Attribute changed | Network › Network interface 1 › IP over DHCP: Yes → – | 3",
				"Attribute changed | Network › Network interface 1 › IP address: 192.0.2.7 → – | 3",
				"Attribute changed | Hardware › RAM 2: 16 GB → – | 3",
				"Attribute changed | Warranty › First usage date: 11/21/2026 → 11/22/2026 | 3",
				"Name changed | Erika laptop → Max laptop | 2",
				"Deployment state changed | Expired → Production | 2",
				"Incident state changed | Incident → Operational | 2",
				"Attribute changed | Owner › Owner contact: #2, not available → Max Muster | 2",
				"Asset created | Erika laptop | 1",
			},
		},
		{
			"de", "Historie", `"Aktion";"Kommentar";"Erstellt am";"Erstellt von";"Version"`, `";"`,
			[]string{"Asset erstellt", "Attribut geändert", "Klassendefinition geändert", "Name geändert", "Neue Version", "Verwendungsstatus geändert", "Vorfallsstatus geändert"},
			[]string{
				"Neue Version |  | 5",
				"Klassendefinition geändert | Version 1 → Version 2 | 4",
				"Attribut geändert | Allgemeine Informationen › Asset tag: – → T-1 | 4",
				"Attribut geändert | Allgemeine Informationen › Hersteller: Acme → – | 4",
				"Attribut geändert | Allgemeine Informationen › Typ: – → Laptop | 3",
				"Attribut geändert | Allgemeine Informationen › Standort: – → Harbour office | 3",
				"Attribut geändert | Allgemeine Informationen › Beschreibung: …\u00a0bag. → …\u00a0bag. The battery was replaced. | 3",
				"Attribut geändert | Netzwerkinformationen › Netzwerkschnittstelle › IP-Adresse: 192.0.2.8 → 192.0.2.9 | 3",
				"Attribut geändert | Netzwerkinformationen › Netzwerkschnittstelle 1: eth0 → – | 3",
				"Attribut geändert | Netzwerkinformationen › Netzwerkschnittstelle 1 › IP via DHCP: Ja → – | 3",
				"Attribut geändert | Netzwerkinformationen › Netzwerkschnittstelle 1 › IP-Adresse: 192.0.2.7 → – | 3",
				"Attribut geändert | Hardware-Informationen › RAM 2: 16 GB → – | 3",
				"Attribut geändert | Garantieinformationen › Inbetriebnahme: 21.11.2026 → 22.11.2026 | 3",
				"Name geändert | Erika laptop → Max laptop | 2",
				"Verwendungsstatus geändert | Abgelaufen → Produktiv | 2",
				"Vorfallsstatus geändert | Störung → Betriebsbereit | 2",
				"Attribut geändert | Besitzerinformationen › Zugeordneter Kontakt: #2, nicht verfügbar → Max Muster | 2",
				"Asset erstellt | Erika laptop | 1",
			},
		},
	} {
		if reads.language != "en" {
			p.chooseLanguage(reads.language)
		}

		p.goToAddress("assets/2")
		p.waitForText("#asset-heading", "Max laptop")
		p.showTabOf("#asset-history")
		p.waitForRows("#table-asset-history tbody tr", len(reads.want))

		var got, want []string

		for _, line := range reads.want {
			said, version, _ := cutLast(line, " | ")
			want = append(want, said+" | System Administrator | "+version)
		}

		if p.evalJSON(whatHappened, &got); !slices.Equal(got, want) {
			t.Errorf("in %q the history says\n%s\nwant\n%s", reads.language, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}

		// In a sentence that folds, an icon is torn from its word.
		if icons := p.count("#table-asset-history td svg"); icons > 0 {
			t.Errorf("in %q the history shows %d icons among its words", reads.language, icons)
		}

		var kinds []string

		p.evalJSON(`JSON.stringify([...document.querySelectorAll('#asset-history .pager-choice option')].slice(1).map((option) => option.textContent))`, &kinds)

		if !slices.Equal(kinds, reads.kinds) {
			t.Errorf("in %q the history is narrowed to one of %q, want %q", reads.language, kinds, reads.kinds)
		}

		p.run("only what its class asks for by now", p.chooseOption("#asset-history .pager-choice", reads.kinds[slices.IndexFunc(reads.kinds, func(kind string) bool {
			return strings.HasPrefix(kind, "Class") || strings.HasPrefix(kind, "Klass")
		})]), p.click("#asset-history [data-csv]"))

		name, content := saved.next(".csv")

		var said struct{ Name, At string }

		p.evalJSON(`JSON.stringify((() => {
			`+inAFile+`
			return { Name: '00000002-`+reads.history+`-' + todayISO() + '.csv', At: inAFile(openAssetShown.versions[1].createdAt) };
		})())`, &said)

		if name != said.Name {
			t.Errorf("in %q the history is saved as %q, want %q", reads.language, name, said.Name)
		}

		line := strings.Split(want[1], " | ")
		if file := "\ufeff" + reads.head + "\r\n\"" + strings.Join([]string{line[0], line[1], said.At, line[2], line[3]}, reads.between) + "\"\r\n"; string(content) != file {
			t.Errorf("in %q the file holds\n%s\nwant\n%s", reads.language, content, file)
		}
	}

	p.run("the office it stands in by now", p.chooseOption("#asset-history .pager-choice", ""), p.click(`#table-asset-history a[href="#assets/1"]`))
	p.waitForText("#asset-heading", "Harbour office")
	p.waitForRows("#table-asset-history tbody tr", 1)
}

// cutLast cuts a line around the last time something stands in it.
func cutLast(line, around string) (before, after string, found bool) {
	at := strings.LastIndex(line, around)
	if at < 0 {
		return line, "", false
	}

	return line[:at], line[at+len(around):], true
}

// Several of one attribute are told apart by what they say rather than by where they stand:
// what both versions hold says nothing, one that goes on being called the same is the same one,
// and only what is left then is taken for changed, in its order. What was left empty was not
// there, and what a definition stopped asking for or asks for otherwise is read as the
// definition asks for it that its version was written under.
func TestWhatOccursSeveralTimesIsToldApartByWhatItSays(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for _, c := range []struct{ what, before, after, want string }{
		{"one taken out of the middle", `{ RAM: ['8', '16', '32'] }`, `{ RAM: ['8', '32'] }`, "RAM 2: 16 → –"},
		{"another order", `{ RAM: ['8', '16'] }`, `{ RAM: ['16', '8'] }`, ""},
		{"one of two that are alike", `{ RAM: ['8', '8'] }`, `{ RAM: ['8'] }`, "RAM 2: 8 → –"},
		{"two where there was none", `{}`, `{ RAM: ['8', '8'] }`, "RAM 1: – → 8, RAM 2: – → 8"},
		{"one changed and one gone", `{ RAM: ['8', '16'] }`, `{ RAM: ['32'] }`, "RAM: 8 → 32, RAM 2: 16 → –"},
		{"a box left empty", `{ RAM: ['8'] }`, `{ RAM: ['8', ''] }`, ""},
		{"one that goes on under its name", `{ NIC: [['eth0', ['1']], ['eth1', ['2']]] }`, `{ NIC: [['eth1', ['3', '2']]] }`,
			"NIC › IP 1: – → 3, NIC 1: eth0 → –, NIC 1 › IP: 1 → –"},
		{"one with another name", `{ NIC: [['eth0', ['1']]] }`, `{ NIC: [['eth9', ['1']]] }`, "NIC: eth0 → eth9"},
		{"the first of two of one name", `{ NIC: [['eth0', ['1']], ['eth0', ['2']]] }`, `{ NIC: [['eth0', ['2']]] }`,
			"NIC 1: eth0 → –, NIC 1 › IP: 1 → –"},
		{"one with another name before one with another address", `{ NIC: [['eth0', ['1']], ['eth1', ['2']]] }`,
			`{ NIC: [['eth9', ['1']], ['eth1', ['3']]] }`, "NIC 1: eth0 → eth9, NIC 2 › IP: 2 → 3"},
		{"what is asked for no more", `{ Old: ['kept'], RAM: ['8'] }`, `{ RAM: ['16'] }`, "RAM: 8 → 16, Old: kept → –"},
		{"a day that was a text", `{ Until: ['autumn'] }`, `{ Until: ['2026-11-21'] }`, "Until: autumn → 11/21/2026"},
		{"a text that was a day", `{ Since: ['2026-11-21'] }`, `{ Since: ['autumn'] }`, "Since: 11/21/2026 → autumn"},
	} {
		var got string

		p.evalJSON(`JSON.stringify((() => {
			const asks = (key, type = 'Text', sub = []) => ({ key, name: key, type, sub });
			const said = (data) => Object.fromEntries(Object.entries(data).map(([key, values]) => [key, values.map((value) =>
				(Array.isArray(value) ? { value: value[0], sub: said({ IP: value[1] }) } : { value }))]));
			const both = [asks('RAM'), asks('NIC', 'Text', [asks('IP')])];

			return attributeChanges([...both, asks('Old'), asks('Until'), asks('Since', 'Date')], said(`+c.before+`),
				[...both, asks('Until', 'Date'), asks('Since')], said(`+c.after+`))
				.map((change) => assetHistoryComment(change, { lists: new Map(), names: new Map() }).join('')).join(', ');
		})())`, &got)

		if got != c.want {
			t.Errorf("%s: %s into %s says %q, want %q", c.what, c.before, c.after, got, c.want)
		}
	}
}

// A long text is quoted from where it changed, because one that something was added to begins
// as it did: a word before that, so that it is found again, and no more than a line of it. Two
// short ones stand as they are. What was left out ahead of a whole word stands apart from it
// without letting go of it, or the sign for it would end a line on its own.
func TestALongTextIsQuotedFromWhereItChanged(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	long := strings.TrimSpace(strings.Repeat("word ", 20))

	for _, c := range []struct{ what, before, after, wantBefore, wantAfter string }{
		{"two short ones", "On the desk.", "On the shelf.", "On the desk.", "On the shelf."},
		{"something added", long, long + "\nThe battery was replaced.", "…\u00a0word", "…\u00a0word\nThe battery was replaced."},
		{"something taken away", long + " and more", long, "…\u00a0word and more", "…\u00a0word"},
		{"a word in the middle", "Its " + long, "The " + long, ("Its " + long)[:80] + "…", ("The " + long)[:80] + "…"},
		{"nothing before", "", long, "", long[:80] + "…"},
		{"one word that never ends", strings.Repeat("x", 200) + "a", strings.Repeat("x", 200) + "b",
			"…" + strings.Repeat("x", 40) + "a", "…" + strings.Repeat("x", 40) + "b"},
		{"signs of two halves", strings.Repeat("😀", 90), strings.Repeat("😀", 90) + "!",
			"…" + strings.Repeat("😀", 40), "…" + strings.Repeat("😀", 40) + "!"},
	} {
		var got []string

		p.evalJSON(fmt.Sprintf(`JSON.stringify(quotedFromTheChange(%s, %s))`, jsString(c.before), jsString(c.after)), &got)

		if want := []string{c.wantBefore, c.wantAfter}; !slices.Equal(got, want) {
			t.Errorf("%s reads\n%q\nwant\n%q", c.what, got, want)
		}
	}
}

// An entry leads to the version it is of: the versions are unfolded, the version's line is
// turned to and gone to, whatever page it is on and whatever the list was searched for, and what
// the version says stands under it - and goes on standing there where it did already. It leads
// there by an address, which can be sent to somebody else; one naming a version there is none of
// opens the asset alone.
func TestAnEntryOfAnAssetsHistoryLeadsToItsVersion(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLaptopChangedOnce + `for (let i = 3; i <= 12; i += 1) await changeTheVendor(laptop.id, 'Vendor ' + i);`)

	// Which versions are folded out, the one of them that has the focus and stands in sight, what
	// the list is searched for, and the address.
	const stands = `(() => {
		const { activeElement: arrow } = document;
		const line = arrow.closest('#table-asset-versions tr');
		const { top, bottom } = (line ?? document.body).getBoundingClientRect();
		const over = ['#asset-detail', '#table-asset-versions th'].map((lies) => document.querySelector(lies).getBoundingClientRect().bottom);
		const clear = over.every((ends) => top >= ends - 1) && bottom <= innerHeight;

		return [document.querySelector('#asset-versions').open ? 'unfolded' : 'folded',
			[...document.querySelectorAll('#table-asset-versions .fold-out')].map((row) => row.previousElementSibling.cells[0].textContent).join(' and '),
			'at', line && clear ? line.cells[0].textContent : 'none',
			'searched for', document.querySelector('#asset-versions .pager-query')?.value || 'nothing', location.hash].join(' ');
	})()`

	p.goToAddress("assets/2")
	p.waitForText("#asset-heading", "Erika laptop")
	p.showTabOf("#asset-history")
	p.waitForRows("#table-asset-history tbody tr", 12)
	p.run("ten versions a page, the versions folded away", p.chooseOption("#asset-versions .pager-size", "10"), p.click("#asset-versions > summary"))

	to := func(version string) {
		p.t.Helper()
		p.run("to version "+version, p.click(`#table-asset-history [aria-label="Go to version `+version+`"]`))
	}

	to("1")
	p.waitEvaluates("the first version, on another page", stands, "unfolded 1 at 1 searched for nothing #assets/2")
	p.searchFor("#asset-versions .pager-query", "nowhere")
	to("9")
	p.waitEvaluates("a version the search left out", stands, "unfolded 12 (current) and 9 at 9 searched for nothing #assets/2")
	to("9")
	p.atRest()
	p.waitEvaluates("a version folded out already", stands, "unfolded 12 (current) and 9 at 9 searched for nothing #assets/2")

	p.goToAddress("assets/1")
	p.waitForText("#asset-heading", "Harbour office")
	p.goToAddress("assets/2/11")
	p.waitEvaluates("a version by its address", stands, "unfolded 12 (current) and 11 at 11 searched for nothing #assets/2")
	p.run("stand on another", chromedp.Evaluate(`history.replaceState(null, '', '#assets/2/10')`, nil))
	p.reload()
	p.waitEvaluates("a version after a reload", stands, "unfolded 12 (current) and 10 at 10 searched for nothing #assets/2")

	for _, none := range []string{"0", "13"} {
		p.goToAddress("assets/1")
		p.waitForText("#asset-heading", "Harbour office")
		p.goToAddress("assets/2/" + none)
		p.waitForText("#asset-heading", "Erika laptop")
		p.atRest()
		p.waitEvaluates("a version "+none+" there is none of", stands, "unfolded 12 (current) at none searched for nothing #assets/2")
	}
}

// Whoever may not see the customers is told that a contact cannot be named, and no contact is
// asked for. A history still waiting for what a contact is called is not drawn over that of the
// asset opened after it, and none is shown until then rather than the last one.
func TestAnAssetsHistoryKeepsToWhatItsReaderMaySee(t *testing.T) {
	t.Parallel()

	const named = `[...document.querySelectorAll('#table-asset-history td[data-column="comment"]')].map((cell) => cell.textContent).join(' / ')`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLaptopWithAPast)

	p.run("open the assets", p.openScreen("assets"))
	p.pickAssets("Computer")
	p.holdTheAnswerTo("/contacts/2")
	p.pressRowOf("#table-asset", "Max laptop")
	p.awaitTheHeldRequest()
	p.goToAddress("assets/1")
	p.waitEvaluates("the history of the office", named, "Harbour office")
	p.answerTheHeldRequest()
	p.atRest()
	p.waitEvaluates("the history of the office, the laptop's answered since", named, "Harbour office")

	p.holdTheAnswerTo("/contacts/2")
	p.goToAddress("assets/2")
	p.awaitTheHeldRequest()
	p.waitEvaluates("the laptop's history on its way", named, "")
	p.answerTheHeldRequest()
	p.waitForRows("#table-asset-history tbody tr", 18)

	p.becomeKeeperOfThePlaces()
	p.recordWhatIsAsked()
	p.goToAddress("assets/2")
	p.waitForRows("#table-asset-history tbody tr", 18)

	for _, asked := range p.whatWasAsked() {
		if strings.Contains(asked.URL, "/contacts") {
			t.Errorf("whoever may not see the customers has the page ask for %s", asked.URL)
		}
	}

	if said := p.text("#table-asset-history"); !strings.Contains(said, "Owner contact: #2, not available → #3, not available") {
		t.Errorf("whoever may not see the customers reads %q", said)
	}
}

// On a telephone what happened to an asset is read down as a ticket's history is: what was done
// and, at the line's end, the way to its version, what changed under it, and then when and by
// whom, the one after the other, nothing wider than the screen and everything large enough for
// a finger.
func TestOnATelephoneAnAssetsHistoryIsReadDown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(strings.ReplaceAll(aLaptopWithAPast, "'T-1'", "'projector'.repeat(9)"))
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.goToAddress("assets/2")
	p.waitForText("#asset-heading", "Max laptop")
	p.showTabOf("#asset-history")
	p.waitForRows("#table-asset-history tbody tr", 18)

	type place struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page, Box, List, End            int
		Action, Version, Comment, Created, Whom place
	}

	p.evalJSON(`JSON.stringify((() => {
		const box = document.querySelector('#table-asset-history').parentElement;
		const row = [...box.querySelectorAll('tbody tr')].find((line) => line.textContent.includes('Asset tag'));
		const at = (column) => {
			const { left, right, top, bottom } = row.querySelector('[data-column="' + column + '"]').getBoundingClientRect();
			return { Left: Math.round(left), Right: Math.round(right), Top: Math.round(top), Bottom: Math.round(bottom) };
		};
		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, Box: box.clientWidth, List: box.scrollWidth,
			End: Math.round(box.getBoundingClientRect().left) + box.clientWidth,
			Action: at('action'), Version: at('version'), Comment: at('comment'), Created: at('created'), Whom: at('by') };
	})())`, &seen)

	if seen.Page > seen.Window || seen.List > seen.Box {
		t.Errorf("a window %d pixels wide holds a page of %d, and the history's box of %d a list of %d", seen.Window, seen.Page, seen.Box, seen.List)
	}

	// By whom stands beside when, or on a line of its own where the letters are too wide for both.
	follows := seen.Whom.Top >= seen.Created.Bottom || seen.Whom.Top == seen.Created.Top && seen.Whom.Left >= seen.Created.Right

	if seen.Action.Bottom <= seen.Version.Top || seen.Version.Right < seen.End-1 || seen.Comment.Top < seen.Version.Bottom ||
		seen.Created.Top < seen.Comment.Bottom || !follows {
		t.Errorf("what was done, its version, what changed, when and by whom stand at %+v, %+v, %+v, %+v and %+v in a list that ends at %d",
			seen.Action, seen.Version, seen.Comment, seen.Created, seen.Whom, seen.End)
	}

	if small := p.tooSmallToPress("#asset-history"); len(small) > 0 {
		t.Errorf("these are too small for a finger: %q", small)
	}

	p.saveShot(t, "assethistory-phone.png")
}
