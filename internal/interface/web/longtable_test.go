package web_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// fixedLength names every table that does not page, with the reason its length
// cannot grow. A table filled through fillTable pages unless it says
// data-pager="off", so a list nobody expected to grow cannot become an endless
// card - and a table that says it should have a reason a reader can check.
var fixedLength = map[string]string{
	"table-overview-days": "the last two weeks are fourteen days",
	"table-bulk":          "it holds what was ticked on one page of a list, all of which is changed",
}

// Every table that is filled from data sits in the box it scrolls in.
//
// A long table scrolls inside that box rather than lengthening the page, and the
// selection bar and the search are put above it. The backup table stood in its
// card without one, so the bar meant to stand above the box stood above the
// whole card, outside it.
func TestEveryTableSitsInTheBoxItScrollsIn(t *testing.T) {
	markup := withoutMarkupComments(readAsset(t, "index.html"))

	tables := tableOpening.FindAllStringSubmatchIndex(markup, -1)
	if len(tables) < 10 {
		t.Fatalf("found %d tables with an id; the pattern no longer matches the markup", len(tables))
	}

	for _, at := range tables {
		id := markup[at[2]:at[3]]
		before := strings.TrimSpace(markup[:at[0]])

		opening := strings.LastIndex(before, "<")
		if opening < 0 || !tableWrap.MatchString(before[opening:]) {
			t.Errorf("%s is not the first thing inside a div.table-wrap", id)
		}
	}
}

// A table that does not page says why, and every reason given is for a table
// that still says so.
func TestATableThatDoesNotPageSaysWhy(t *testing.T) {
	markup := withoutMarkupComments(readAsset(t, "index.html"))

	var off []string

	for _, tag := range tableTag.FindAllString(markup, -1) {
		if !strings.Contains(tag, `data-pager="off"`) {
			continue
		}

		id := elementID.FindStringSubmatch(tag)
		if id == nil {
			t.Errorf("a table without an id says it does not page: %s", tag)

			continue
		}

		off = append(off, id[1])

		if _, named := fixedLength[id[1]]; !named {
			t.Errorf(`%s says data-pager="off" without a reason in fixedLength`, id[1])
		}
	}

	for id := range fixedLength {
		if !slices.Contains(off, id) {
			t.Errorf(`fixedLength gives a reason for %s, which no longer says data-pager="off"`, id)
		}
	}
}

// A filter is offered only where it works: on a table that pages in the
// browser. A server-paged table is searched by its own form, and one that does
// not page shows no filter at all, so a data-filter on either would promise a
// control that never appears.
func TestAFilterIsOnlyNamedWhereTheTablePagesInTheBrowser(t *testing.T) {
	markup := withoutMarkupComments(readAsset(t, "index.html"))

	for _, block := range tableBlock.FindAllString(markup, -1) {
		if !strings.Contains(block, "data-filter") {
			continue
		}

		opening := tableTag.FindString(block)
		if strings.Contains(opening, `data-pager="off"`) || strings.Contains(opening, `data-pager="server"`) {
			t.Errorf("a heading names a filter in a table that does not page in the browser: %s", opening)
		}

		if strings.Count(block, "data-filter") > 1 {
			t.Errorf("more than one heading names a filter in %s; a table offers one", opening)
		}
	}
}

func withoutMarkupComments(markup string) string {
	return markupComment.ReplaceAllString(markup, "")
}

var (
	tableOpening = regexp.MustCompile(`<table\s[^>]*\bid="([^"]+)"[^>]*>`)
	tableTag     = regexp.MustCompile(`<table(?:\s[^>]*)?>`)
	tableBlock   = regexp.MustCompile(`(?s)<table(?:\s[^>]*)?>.*?</table>`)
	tableWrap    = regexp.MustCompile(`^<div\s[^>]*\bclass="(?:[^"]*\s)?table-wrap(?:\s[^"]*)?"[^>]*>$`)
)

var (
	// askedList is an AskedList of the page's: what it is called there, and its place.
	askedList = regexp.MustCompile(`const (\w+) = new AskedList\(\{\s*place: '([\w-]+)'`)

	// pagedList is what a PagedList of the page's is called, which its table is after "table-";
	// the customers' two lists are a kind of their own.
	pagedList = regexp.MustCompile("new (?:Paged|Customer)List\\(\\{\\s*name: ['`]([^'`]+)['`]")

	// customerKind is a kind of customer, on whose screen lists called after it stand.
	customerKind = regexp.MustCompile(`(?m)^const CUSTOMER_RECORDS = \{ (\w+): '\w+', (\w+): '\w+' \};$`)
)

// A table paged on the server has a loader its page buttons call. Without one,
// a press on "next" changes the page number the table keeps and nothing else.
// An AskedList registers the one of its place's table itself, as it is wired, and
// so does a PagedList that of its own.
func TestEveryServerPagedTableHasItsLoader(t *testing.T) {
	markup := withoutMarkupComments(readAsset(t, "index.html"))
	script := pageScript(t)

	loadedByItsList := map[string]bool{}
	for _, list := range askedList.FindAllStringSubmatch(script, -1) {
		loadedByItsList[list[2]] = strings.Contains(script, "SERVER_PAGE_LOADERS[this.table.id] = ") &&
			strings.Contains(script, "\n  "+list[1]+".wire();")
	}

	for _, wires := range []string{
		"SERVER_PAGE_LOADERS[table.id] = again;", "for (const list of CUSTOMER_LISTS) list.wire();", "for (const list of BELONGS_TO[kind]) list.wire();",
	} {
		if !strings.Contains(script, wires) {
			t.Errorf("no script says %q, which is how a PagedList's table gets its loader", wires)
		}
	}

	kinds := customerKind.FindStringSubmatch(script)
	if kinds == nil {
		t.Fatal("the kinds of customer are not read; this test no longer reads the scripts")
	}

	for _, list := range pagedList.FindAllStringSubmatch(script, -1) {
		for _, kind := range kinds[1:] {
			loadedByItsList["table-"+strings.ReplaceAll(list[1], "${kind}", kind)] = true
		}
	}

	var paged int

	for _, screen := range regexp.MustCompile(`(?s)<section id="view-([a-z-]+)".*?</section>`).FindAllStringSubmatch(markup, -1) {
		for _, tag := range tableTag.FindAllString(screen[0], -1) {
			if !strings.Contains(tag, `data-pager="server"`) {
				continue
			}

			paged++

			id := elementID.FindStringSubmatch(tag)
			if id == nil {
				t.Errorf("a table without an id is paged on the server: %s", tag)

				continue
			}

			if !loadedByItsList[screen[1]] && !loadedByItsList[id[1]] && !strings.Contains(script, "SERVER_PAGE_LOADERS['"+id[1]+"'] = ") {
				t.Errorf(`%s says data-pager="server" and no script registers a loader for it in SERVER_PAGE_LOADERS`, id[1])
			}
		}
	}

	if all := strings.Count(markup, `data-pager="server"`); paged == 0 || paged != all {
		t.Fatalf(`%d tables say data-pager="server" and %d were read, each on a screen; this test no longer reads the markup`, all, paged)
	}
}

// A heading names the server's word for its column only in a table the server
// pages. Everywhere else the browser sorts by what a column holds, and a word
// for a server that is never asked would read as a promise that it is.
func TestASortWordIsOnlyNamedWhereTheServerSorts(t *testing.T) {
	markup := withoutMarkupComments(readAsset(t, "index.html"))

	var named int

	for _, block := range tableBlock.FindAllString(markup, -1) {
		if !strings.Contains(block, "data-sort=") {
			continue
		}

		named++

		if opening := tableTag.FindString(block); !strings.Contains(opening, `data-pager="server"`) {
			t.Errorf("a heading names a sort word in a table the server does not page: %s", opening)
		}
	}

	if named == 0 {
		t.Fatal("no heading names a sort word, so this test is no longer reading the markup")
	}
}
