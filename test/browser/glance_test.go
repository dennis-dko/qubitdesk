//go:build browser

package browser

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// Whoever runs the installation is shown how it stands on the greeting: the
// version it runs, its newest backup and the latest changes in the words of the
// log, each tile leading to the card that keeps it.
func TestTheGreetingShowsWhoeverRunsTheInstallationHowItStands(t *testing.T) {
	t.Parallel()

	p := openWith(t, "BACKUP_PASSPHRASE=the installation's own passphrase")
	p.readyAdmin()
	p.createAccount(t, "erika@example.com", "erika-password-1", "Ticket Agent")

	var running string

	p.awaitJSON(`(async () => {
		await api('/settings/backups', { method: 'POST' });
		return (await api('/settings/update')).running;
	})()`, &running)

	p.run("open the greeting", p.click("#app-title"),
		chromedp.WaitVisible("#glance-changes", chromedp.ByID))

	p.waitForText("#glance-changes-list", "Made a backup")

	if changes := p.text("#glance-changes-list"); !strings.Contains(changes, "Created the account Erika") {
		t.Errorf("the latest changes read %q, want the account made before the backup", changes)
	}

	if version := p.text("#glance-version-value"); version != running {
		t.Errorf("the version tile reads %q, want the %q the installation runs", version, running)
	}

	if newest := p.text("#glance-backup-value"); newest == "" || strings.Contains(newest, "None") {
		t.Errorf("after a backup was made, the backup tile reads %q", newest)
	}

	p.run("open the backups", p.click("#glance-backup-open"))
	p.waitShown("#backup-card")

	p.run("back to the greeting", p.click("#app-title"),
		chromedp.WaitVisible("#glance-backup", chromedp.ByID))

	p.chooseLanguage("de")
	p.waitForText("#glance-backup-title", "Neueste Sicherung")
}

// The tiles are put where their owner wants them: with the arrow keys on a
// tile's handle, which says where it now stands, and by dragging the handle.
// The order is kept on the account, so it is there again after a reload; the
// way back to the shipped order is offered once there is another; and the next
// account at the same desk is shown the order the screen ships with.
func TestTheTilesArePutWhereTheirOwnerWantsThem(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	order := func() string {
		var names string

		p.run("read the order", chromedp.Evaluate(`[...document.querySelectorAll('#dashboard > .tile')]
			.filter((tile) => !tile.hidden).map((tile) => tile.dataset.tile).join(',')`, &names))

		return names
	}

	kept := func(want string) {
		t.Helper()

		var got string

		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			p.awaitJSON(`(async () => (await api('/me')).user.dashboard.slice(0, 2).join(','))()`, &got)

			if got == want {
				return
			}
		}

		t.Errorf("the account keeps an arrangement beginning %q, want %q", got, want)
	}

	p.run("open the greeting", p.click("#app-title"),
		chromedp.WaitVisible("#glance-changes", chromedp.ByID))
	p.run("customize the dashboard", p.click("#dashboard-edit"))

	shipped := order()

	if !strings.HasPrefix(shipped, "version,backup,changes") || p.visible("#dashboard-reset") {
		t.Fatalf("the tiles stand %q before anything was moved, and the way back is offered: %v",
			shipped, p.visible("#dashboard-reset"))
	}

	// By the keyboard: the changes tile to the front.
	p.run("move the changes to the front", chromedp.Focus("#tile-grip-changes", chromedp.ByID),
		chromedp.KeyEvent(kb.Home))

	if got := order(); !strings.HasPrefix(got, "changes,version,backup") {
		t.Errorf("after Home on the changes tile's handle, the tiles stand %q", got)
	}

	// Every reading of the account draws the greeting again, and one taken before
	// that save landed must not put the tile back where it came from. Forced
	// rather than waited for: it is lost only when a reading is in flight.
	var drawn bool

	p.awaitJSON(`(async () => {
		me.user = { ...me.user, dashboard: [] };
		await renderWelcome();
		return true;
	})()`, &drawn)

	if got := order(); !strings.HasPrefix(got, "changes,version,backup") {
		t.Errorf("a reading taken before the save put the tiles back: they stand %q", got)
	}

	p.waitForText("#dashboard-said", "place 1 of")
	kept("changes,version")

	// Kept on the account rather than in this page.
	p.run("reload", chromedp.Reload(), chromedp.WaitVisible("#tabs", chromedp.ByID))
	p.settled()
	p.run("open the greeting", p.click("#app-title"),
		chromedp.WaitVisible("#glance-changes", chromedp.ByID))
	p.run("customize it again", p.click("#dashboard-edit"))

	if got := order(); !strings.HasPrefix(got, "changes,version,backup") || !p.visible("#dashboard-reset") {
		t.Errorf("after a reload the tiles stand %q, and the way back is offered: %v", got, p.visible("#dashboard-reset"))
	}

	// By dragging: the version's handle over the backup tile puts the version there.
	var move struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const grip = document.querySelector('#tile-grip-version').getBoundingClientRect();
		const over = document.querySelector('#glance-backup').getBoundingClientRect();
		return { x: over.left + over.width / 2 - (grip.left + grip.width / 2),
			y: over.top + over.height / 2 - (grip.top + grip.height / 2) };
	})())`, &move)

	p.drag("#tile-grip-version", move.X, move.Y)

	if got := order(); !strings.HasPrefix(got, "changes,backup,version") {
		t.Errorf("after dragging the version over the backup, the tiles stand %q", got)
	}

	kept("changes,backup")

	// Back to the order the screen ships with.
	p.run("go back to the shipped order", p.click("#dashboard-reset"))

	if got := order(); got != shipped {
		t.Errorf("after going back, the tiles stand %q, want %q", got, shipped)
	}

	kept("")

	// Moved again, and somebody else signs in at the same desk.
	p.run("move the changes to the front again", chromedp.Focus("#tile-grip-changes", chromedp.ByID),
		chromedp.KeyEvent(kb.Home))
	kept("changes,version")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	var after string

	p.run("read the order the next account starts from", chromedp.Evaluate(
		`[...document.querySelectorAll('#dashboard > .tile')].map((tile) => tile.dataset.tile).join(',')`, &after))

	if !strings.HasPrefix(after, "version,backup,changes") {
		t.Errorf("after the sign-out the tiles stand %q, the last account's order, want the shipped one", after)
	}
}

// Every tile leads to the screen it comes from by a link at its foot, in the
// same place on every tile.
//
// Asked for by the maintainer on 2026-12-02 in the time recording this was
// cloned from, whose figure tiles had theirs at the foot, whose last entries had
// theirs in the heading, and whose version had none.
func TestEveryTileLeadsToItsScreenFromItsFoot(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the greeting", chromedp.Evaluate(`switchView('welcome')`, nil))
	p.waitShown("#glance-version")
	p.atRest()

	var tiles []struct {
		Name string  `json:"name"`
		Last string  `json:"last"`
		Gap  float64 `json:"gap"`
	}

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#dashboard > .tile')]
		.filter((tile) => tile.getBoundingClientRect().height > 0)
		.map((tile) => {
			const shown = [...tile.children].filter((child) => child.getBoundingClientRect().height > 0);
			const last = shown[shown.length - 1];
			const style = getComputedStyle(tile);
			return {
				name: tile.dataset.tile,
				last: last.matches('button.link') ? 'link' : last.tagName.toLowerCase(),
				gap: tile.getBoundingClientRect().bottom - parseFloat(style.paddingBottom) - last.getBoundingClientRect().bottom,
			};
		}))`, &tiles)

	for _, tile := range tiles {
		if tile.Last != "link" || tile.Gap > 2 {
			t.Errorf("the %s tile ends with %s, %.0fpx above its foot, want its link at its foot", tile.Name, tile.Last, tile.Gap)
		}
	}

	p.run("open the latest changes from their tile", p.click("#glance-changes > button.link"))
	p.waitShown("#changes-card")
}
