package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// TestThePlacesInTheDockAreTheMenusOwn holds a telephone's dock to the menu it stands in
// for: a place in it goes where the menu's goes, under the same name, mark and rights. The
// rights above all, because a place with none is offered to whoever may not open it, and to
// an account that has its initial password still to replace.
func TestThePlacesInTheDockAreTheMenusOwn(t *testing.T) {
	page := asset(t, "/")

	section := func(id string) string {
		start := strings.Index(page, `<nav id="`+id+`"`)
		if start < 0 {
			t.Fatalf("the page has no <nav id=%q>", id)
		}

		return page[start : start+strings.Index(page[start:], "</nav>")]
	}

	button := regexp.MustCompile(`(?s)<button[^>]*data-view="([^"]+)"[^>]*>.*?</button>`)
	rights := regexp.MustCompile(`data-perm="([^"]+)"`)
	name := regexp.MustCompile(`data-i18n="([^"]+)"`)
	mark := regexp.MustCompile(`href="(#[^"]+)"`)

	said := func(what *regexp.Regexp, of string) string {
		if found := what.FindStringSubmatch(of); found != nil {
			return found[1]
		}

		return ""
	}

	places := map[string]string{}
	for _, place := range button.FindAllStringSubmatch(section("tabs"), -1) {
		places[place[1]] = place[0]
	}

	inTheDock := button.FindAllStringSubmatch(section("dock"), -1)
	if len(inTheDock) < 4 || len(places) <= len(inTheDock) {
		t.Fatalf("read %d places in the dock and %d in the menu", len(inTheDock), len(places))
	}

	for _, item := range inTheDock {
		place, there := places[item[1]]
		if !there {
			t.Errorf("the dock leads to %s, which the menu does not", item[1])

			continue
		}

		for what, asked := range map[string]*regexp.Regexp{"rights": rights, "name": name, "mark": mark} {
			if in, of := said(asked, item[0]), said(asked, place); in == "" || in != of {
				t.Errorf("%s in the dock has the %s %q and in the menu %q", item[1], what, in, of)
			}
		}
	}
}
