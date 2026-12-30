package web_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// besideTheTabs names the cards of a record's own screen that stand on it whichever
// of its tabs is chosen, each with the reason. On any other screen every card is on
// a tab.
var besideTheTabs = map[string]string{
	"ticket-detail":       "the head: what the ticket is called and what can be done with it",
	"ticket-promises":     "how the promises of its SLA stand, over what was written in it",
	"ticket-conversation": "what was written in the ticket, read beside any of its parts",
	"form-article":        "the article being written, under the ones it goes with",
	"ticket-contact":      "whom the ticket is for, in the column beside all of it",
	"ticket-assets":       "the assets of whom it is for, in the same column",
	"ticket-others":       "what else is open for them, in the same column",
	"ticket-suggestions":  "what the knowledge base says about it, in the same column",
	"asset-detail":        "the head: what the asset is called and what can be done with it",
	"asset-versions":      "what each of its versions held, read beside any of its parts",
	"change-detail":       "the head: what the change is called and what can be done with it",
	"change-workorders":   "the work orders it is carried out in, read beside any of its parts",
}

// Every card on a screen with tabs names a tab that screen has, and every tab has
// a panel and something on it.
//
// The cards are moved into their tabs' panels by the script, by the name each
// card carries: one that names no tab, or one the screen does not have, is moved
// nowhere and stays where the markup put it - outside every panel, on screen
// whichever tab is chosen, or hidden with none of them. Nothing would say so
// until somebody looked. A card that names a tab off such a screen is a mistake
// the other way round, so it is reported too.
func TestEveryCardOnATabbedScreenNamesATabItHas(t *testing.T) {
	markup := readAsset(t, "index.html")
	places := placesLedTo(markup)
	beside := map[string]bool{}

	cardTab := regexp.MustCompile(`\sdata-tab="([^"]+)"`)
	tabs := regexp.MustCompile(`<button [^>]*role="tab"[^>]*>`)
	panels := regexp.MustCompile(`<div [^>]*role="tabpanel"[^>]*>`)
	attribute := func(name string) *regexp.Regexp { return regexp.MustCompile(`\s` + name + `="([^"]+)"`) }

	screens := 0

	for _, section := range regexp.MustCompile(`(?s)<section id="view-[a-z-]+".*?</section>`).FindAllString(markup, -1) {
		id := elementID.FindStringSubmatch(section)[1]

		if !strings.Contains(section, `class="screen-tabs"`) {
			if found := cardTab.FindString(section); found != "" {
				t.Errorf("%s has no tabs, and a card on it names one:%s", id, found)
			}

			continue
		}

		screens++

		var offered, panelled []string

		for _, tab := range tabs.FindAllString(section, -1) {
			key := attribute("data-card-tab").FindStringSubmatch(tab)
			controls := attribute("aria-controls").FindStringSubmatch(tab)

			if key == nil || controls == nil {
				t.Errorf("%s has a tab that names no key or no panel: %s", id, tab)

				continue
			}

			offered = append(offered, key[1])

			if !strings.Contains(section, `id="`+controls[1]+`"`) {
				t.Errorf("%s's tab %q controls %q, which is not on the screen", id, key[1], controls[1])
			}
		}

		for _, panel := range panels.FindAllString(section, -1) {
			if key := attribute("data-card-panel").FindStringSubmatch(panel); key != nil {
				panelled = append(panelled, key[1])
			}
		}

		if !slices.Equal(offered, panelled) {
			t.Errorf("%s offers the tabs %q and has panels for %q", id, offered, panelled)
		}

		used := map[string]int{}

		for _, card := range cardOpening.FindAllString(section, -1) {
			name := cardTab.FindStringSubmatch(card)
			if name == nil {
				named := elementID.FindStringSubmatch(card)

				if !places[id] && named != nil && besideTheTabs[named[1]] != "" {
					beside[named[1]] = true
				} else {
					t.Errorf("a card on %s names no tab, so it is on none of them: %s", id, card)
				}

				continue
			}

			if !slices.Contains(offered, name[1]) {
				t.Errorf("a card on %s names the tab %q, which the screen does not have: %s", id, name[1], card)
			}

			used[name[1]]++
		}

		for _, key := range offered {
			if used[key] == 0 {
				t.Errorf("%s's tab %q has no card on it", id, key)
			}
		}
	}

	for id := range besideTheTabs {
		if !beside[id] {
			t.Errorf("besideTheTabs names %s, which is no card beside the tabs of a record's own screen", id)
		}
	}

	// My account and Settings, as the time recording this was cloned from sorted
	// them on 2026-11-18 - its other four tabbed screens are its own - and the
	// overview, whose second tab the statistics became on 2026-11-23: a point of
	// their own in the navigation spread it over two lines of a 1600-pixel
	// window, which holds no more points than it has. And a ticket, since
	// 2026-12-24: what it is, what it is linked with and what happened to it are
	// read one at a time, over what was written in it - and an asset, since
	// 2026-12-28, for the same reason, over its versions, and a change, since
	// 2026-12-30, over its work orders. Counted, so a seventh is a decision somebody
	// writes down here rather than one that happens.
	if screens != 6 {
		t.Errorf("%d screens have tabs, want My account, Settings, the overview, a ticket, an asset and a change", screens)
	}
}
