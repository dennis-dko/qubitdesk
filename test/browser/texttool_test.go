//go:build browser

package browser

import (
	"fmt"
	"slices"
	"testing"

	"github.com/chromedp/chromedp"
)

// tool is the button of one of the editor's tools.
func tool(name string) string { return fmt.Sprintf("%s [data-tool=%q]", theEditor, name) }

// menuEntry is an entry of the menu a tool has opened, counted from one.
func menuEntry(n int) string {
	return fmt.Sprintf("%s .text-menu > button:nth-of-type(%d)", theEditor, n)
}

// Every tool does to the text what it is called, pressed with the mouse, and the
// text keeps the focus and what is selected in it: a press that took either would
// leave the next word typed nowhere.
func TestEveryToolOfTheEditorDoesWhatItIsCalled(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	const table = `<table><tbody><tr><td><p>%s</p></td><td><p>b</p></td></tr></tbody></table><p>c</p>`

	cases := []struct {
		tool, before, keys string
		entry              string // what is pressed in the menu the tool opens
		after              string
	}{
		{"undo", `<p>a|</p>`, "b", "", `<p>a|</p>`},
		{"redo", `<p>a|</p>`, "b<Ctrl+z>", "", `<p>ab|</p>`},
		{"kind", `<p>a|b</p>`, "", menuEntry(3), `<h2>a|b</h2>`},
		{"kind", `<h2>a|b</h2>`, "", menuEntry(8), `<pre>a|b</pre><p><br></p>`},
		{"strong", `<p>a[b]</p>`, "", "", `<p>a<strong>[b]</strong></p>`},
		{"em", `<p>a[b]</p>`, "", "", `<p>a<em>[b]</em></p>`},
		{"u", `<p>a[b]</p>`, "", "", `<p>a<u>[b]</u></p>`},
		{"s", `<p>a[b]</p>`, "", "", `<p>a<s>[b]</s></p>`},
		{"sub", `<p>a[b]</p>`, "", "", `<p>a<sub>[b]</sub></p>`},
		{"sup", `<p>a[b]</p>`, "", "", `<p>a<sup>[b]</sup></p>`},
		{"code", `<p>a[b]</p>`, "", "", `<p>a<code>[b]</code></p>`},
		{"tone", `<p>a[b]</p>`, "", menuEntry(2), `<p>a<span class="tone-red">[b]</span></p>`},
		{"tone", `<p>a<span class="tone-red">[b]</span></p>`, "", menuEntry(1), `<p>a[b]</p>`},
		{"ground", `<p>a[b]</p>`, "", menuEntry(3), `<p>a<mark class="tone-green">[b]</mark></p>`},
		{"ul", `<p>a|</p>`, "", "", `<ul><li><p>a|</p></li></ul>`},
		{"ol", `<ul><li><p>a|</p></li></ul>`, "", "", `<ol><li><p>a|</p></li></ol>`},
		{"indent", `<ul><li><p>a</p></li><li><p>b|</p></li></ul>`, "", "", `<ul><li><p>a</p><ul><li><p>b|</p></li></ul></li></ul>`},
		{"outdent", `<ul><li><p>a|</p></li></ul>`, "", "", `<p>a|</p>`},
		{"align", `<p>a|</p>`, "", menuEntry(2), `<p class="align-center">a|</p>`},
		{"quote", `<p>a|</p><p>b</p>`, "", "", `<blockquote><p>a|</p></blockquote><p>b</p>`},
		{"table", `<p>|</p>`, "", theEditor + " .size-cell:nth-child(10)",
			`<table><tbody><tr><td><p>|</p></td><td><p><br></p></td></tr><tr><td><p><br></p></td><td><p><br></p></td></tr></tbody></table><p><br></p>`},
		{"table", fmt.Sprintf(table, "a|"), "", menuEntry(5),
			`<table><tbody><tr><th><p>a|</p></th><th><p>b</p></th></tr></tbody></table><p>c</p>`},
		{"table", fmt.Sprintf(table, "a|"), "", theEditor + " .text-menu > .danger", `<p>|</p><p>c</p>`},
		{"rule", `<p>a|</p><p>b</p>`, "", "", `<p>a</p><hr><p>|</p><p>b</p>`},
		{"clear", `<h2 class="align-right">a <strong>[b]</strong></h2>`, "", "", `<p>a [b]</p>`},

		// In cases of their own rather than here: what the first opens is written in, the
		// second needs a field that takes pictures, and the third shows the text otherwise.
		{"link", "", "", "", ""},
		{"picture", "", "", "", ""},
		{"source", "", "", "", ""},
	}

	var tools, tried []string

	p.evalJSON(`JSON.stringify(TEXT_TOOLS.flatMap(({ tools }) => tools).map(({ tool }) => tool))`, &tools)
	p.run("have every tool in sight", chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).tools.showAll()`, theEditor), nil))

	for _, tc := range cases {
		tried = append(tried, tc.tool)

		if tc.before == "" {
			continue
		}

		p.writeInTheEditor(tc.before, tc.keys)
		p.run("press "+tc.tool, p.click(tool(tc.tool)))

		if tc.entry != "" {
			p.run("choose from "+tc.tool, p.click(tc.entry))
		}

		p.expectInTheEditor(fmt.Sprintf("%s of %s", tc.tool, tc.before), tc.after)

		var holder string

		if p.evalJSON(`JSON.stringify(document.activeElement.className)`, &holder); holder != "text-surface prose" {
			t.Errorf("%s leaves the focus on %q rather than in the text", tc.tool, holder)
		}
	}

	for _, name := range tools {
		if !slices.Contains(tried, name) {
			t.Errorf("nothing here presses the tool %s", name)
		}
	}
}

// A tool pressed in a field nobody is in is for the cursor that was left there, which
// comes back with it: what is typed next goes on in the text, and Escape puts away
// the menu the tool has opened rather than the window the field stands in.
func TestAToolPressedBringsTheCursorBack(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()
	p.writeInTheEditor(`<p>a|</p>`, "")

	leave := func(where string) {
		t.Helper()
		p.run("leave the text", chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).focus()`, where), nil))
	}

	leave("#form-template [name=subject]")
	p.run("press bold", p.click(tool("strong")))
	p.typeKeys("b")
	p.expectInTheEditor("a word behind bold pressed from outside", `<p>a<strong>b|</strong></p>`)

	for _, from := range []string{"#form-template [name=subject]", tool("kind")} {
		leave(from)
		p.run("open the kinds of line", p.click(tool("kind")), chromedp.WaitVisible(theEditor+" .text-menu", chromedp.ByQuery))
		p.typeKeys("<Escape>")

		if p.visible(theEditor + " .text-menu") {
			t.Errorf("the menu opened with the focus on %s stays after Escape", from)
		}

		if !p.visible("#form-template") {
			t.Fatalf("Escape in a menu opened with the focus on %s closed the window under it", from)
		}
	}
}

// Where there is room for them every tool is in sight, without a button that shows
// the rest, and a tool that has opened a menu is still there once it has closed it.
func TestAWideEditorShowsEveryTool(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`
		const queue = (await api('/queues')).items[0];
		await send('/tickets', { title: 'Printer', queueId: queue.id, body: 'It jams.' });`)
	p.run("open the tickets", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.openTicketTitled("Printer")

	inSight := func(when string) {
		t.Helper()

		var hidden []string

		p.evalJSON(`JSON.stringify([...document.querySelectorAll('#form-article [data-tool]')]
			.filter((tool) => !tool.checkVisibility()).map((tool) => tool.dataset.tool))`, &hidden)

		if len(hidden) > 0 {
			t.Errorf("%s the tools %v are out of sight", when, hidden)
		}
	}

	inSight("on a wide field")

	if p.visible("#form-article [data-more]") {
		t.Error("a wide field offers to show the rest of its tools, and has none")
	}

	const menu = "#form-article .text-menu"

	p.run("open a menu", p.click(`#form-article [data-tool="kind"]`), chromedp.WaitVisible(menu, chromedp.ByQuery))
	p.typeKeys("<Escape>")
	p.waitGone(menu)
	inSight("once a menu was opened,")
}
