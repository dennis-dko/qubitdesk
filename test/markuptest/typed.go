package markuptest

import "strings"

// Typed are what somebody writes in the page's editor with the keys alone, and what
// stands there afterwards, the selection marked as in Changed. The keys are the
// signs they type, with every other key by its name; see Presses.
//
// Each engine types by itself where it can be left to, and where that is, and what
// it leaves behind, is its own: so every one of these is typed in both.
var Typed = []struct {
	Name, Before, Keys, After string
}{
	// Words and lines.
	{"words", `<p>|</p>`, "Hello there", `<p>Hello there|</p>`},
	{"words in the middle of others", `<p>a|c</p>`, " b ", `<p>a b |c</p>`},
	{"two lines", `<p>|</p>`, "a b<Enter>c", `<p>a b</p><p>c|</p>`},
	{"a line break", `<p>a|</p>`, "<Shift+Enter>b", `<p>a<br>b|</p>`},
	{"plain text behind a heading", `<h2>a|</h2>`, "<Enter>b", `<h2>a</h2><p>b|</p>`},
	{"words in a listing", "<pre>|</pre><p>b</p>", "a<Enter>  <Ctrl+b>b", "<pre>a\n  b|</pre><p>b</p>"},
	{"words over a table at the top", table("|a", "b", "c", "d"), "<Enter>y", `<p>y|</p>` + table("a", "b", "c", "d")},

	// Marks.
	{"a word in bold", `<p>|</p>`, "a <Ctrl+b>b<Ctrl+b> c", `<p>a <strong>b</strong> c|</p>`},
	{"two marks", `<p>|</p>`, "<Ctrl+b>a<Ctrl+i>b<Ctrl+b>c", `<p><strong>a<em>b</em></strong><em>c|</em></p>`},
	{"a mark taken back before a word", `<p>a|</p>`, "<Ctrl+b><Ctrl+b>b", `<p>ab|</p>`},
	{"a mark that goes on in the next line", `<p>|</p>`, "<Ctrl+u>a<Enter>b", `<p><u>a</u></p><p><u>b|</u></p>`},
	{"what is selected in italics", `<p>a[b]c</p>`, "<Ctrl+i>", `<p>a<em>[b]</em>c</p>`},
	{"words behind a link", `<p><a href="https://example.com">a|</a></p>`, " b", `<p><a href="https://example.com">a</a> b|</p>`},
	{"words in a link", `<p><a href="https://example.com">a|c</a></p>`, "b", `<p><a href="https://example.com">ab|c</a></p>`},
	{"words before a link", `<p>|<a href="https://example.com">a</a></p>`, "b ", `<p>b |<a href="https://example.com">a</a></p>`},
	{"on with a word in bold, from the start of the next one", `<p>a<strong>b</strong>|c</p>`, "x", `<p>a<strong>bx|</strong>c</p>`},

	// In the place of others.
	{"a word for another", `<p>a [b] c</p>`, "xy", `<p>a xy| c</p>`},
	{"a word for one in bold", `<p>a<strong>[b]</strong>c</p>`, "xy", `<p>a<strong>xy|</strong>c</p>`},
	{"a word for lines", `<p>a[b</p><h2>c]d</h2>`, "x", `<p>ax|d</p>`},
	{"a word for everything", `<h1>a</h1><ul><li><p>b|</p></li></ul>`, "<Ctrl+a>x", `<p>x|</p>`},

	// Deleting.
	{"a sign", `<p>abc|</p>`, "<Backspace>", `<p>ab|</p>`},
	{"a sign ahead", `<p>a|bc</p>`, "<Delete>", `<p>a|c</p>`},
	{"the last sign, and one for it", `<p>a<strong>b|</strong></p>`, "<Backspace>c", `<p>a<strong>c|</strong></p>`},
	{"a sign and one more", `<p>a<strong>b|</strong></p>`, "<Backspace><Backspace>c", `<p>c|</p>`},
	{"a word at once", `<p>ab |cd</p><p>ef</p>`, "<Ctrl+Delete>x", `<p>ab x|</p><p>ef</p>`}, // one in a line takes the space behind it along on some systems
	{"a word in bold at once", `<p>ab <strong>|cd</strong></p>`, "<Ctrl+Delete>e", `<p>ab <strong>e|</strong></p>`},
	{"the end of the line above", `<p>a</p><p>|b</p>`, "<Backspace>", `<p>a|b</p>`},
	{"the line below", `<p>a|</p><p>b</p>`, "<Delete>", `<p>a|b</p>`},
	{"everything at once", `<h1>a</h1><ul><li><p>b|</p></li></ul>`, "<Ctrl+a><Backspace>", `<p>|</p>`},
	{"what is selected in a table", table("a[b", "c]", "d", "e"), "<Delete>x", table("ax|", "<br>", "d", "e")},

	// Lists.
	{"a list begun by its sign", `<p>|</p>`, "- a<Enter>b", `<ul><li><p>a</p></li><li><p>b|</p></li></ul>`},
	{"a numbered one", `<p>|</p>`, "1. a", `<ol><li><p>a|</p></li></ol>`},
	{"the sign alone, a step back", `<p>|</p>`, "* <Ctrl+z>a", `<p>* a|</p>`},
	{"no list behind a word", `<p>a|</p>`, " - b", `<p>a - b|</p>`},
	{"no list of a heading", `<h2>|</h2>`, "- a", `<h2>- a|</h2>`},
	{"no list in an entry", `<ul><li><p>|</p></li></ul>`, "- a", `<ul><li><p>- a|</p></li></ul>`},
	{"an entry into the one above", `<ul><li><p>a</p></li><li><p>|b</p></li></ul>`, "<Tab>", `<ul><li><p>a</p><ul><li><p>|b</p></li></ul></li></ul>`},
	{"an entry in and out", `<ul><li><p>a</p></li><li><p>|b</p></li></ul>`, "<Tab><Shift+Tab>", `<ul><li><p>a</p></li><li><p>|b</p></li></ul>`},
	{"a list left behind", `<ul><li><p>a|</p></li></ul>`, "<Enter><Enter>b", `<ul><li><p>a</p></li></ul><p>b|</p>`},

	// Tables.
	{"from cell to cell", table("a|", "b", "c", "d"), "<Tab><Tab>x", table("a", "b", "x|c", "d")},
	{"back to the cell before", table("a", "b", "|c", "d"), "<Shift+Tab>x", table("a", "x|b", "c", "d")},
	{"a new row behind the last cell", `<table><tbody><tr><td><p>a</p></td><td><p>b|</p></td></tr></tbody></table><p>z</p>`, "<Tab>x",
		`<table><tbody><tr><td><p>a</p></td><td><p>b</p></td></tr><tr><td><p>x|</p></td><td><p><br></p></td></tr></tbody></table><p>z</p>`},

	// Pictures.
	{"words before a picture", `<p>|<img data-cid="1" alt="x"></p>`, "a b", `<p>a b|<img src="cid:1" alt="x"></p>`},
	{"words behind a picture", `<p><img data-cid="1" alt="x">|</p>`, " a", `<p><img src="cid:1" alt="x"> a|</p>`},
	{"words between two pictures", `<p><img data-cid="1" alt="x">|<img data-cid="1" alt="y"></p>`, "a", `<p><img src="cid:1" alt="x">a|<img src="cid:1" alt="y"></p>`},
	{"a picture deleted", `<p>a<img data-cid="1" alt="x">|b</p>`, "<Backspace>c", `<p>ac|b</p>`},
	{"a picture ahead deleted", `<p>a|<img data-cid="1" alt="x">b</p>`, "<Delete>c", `<p>ac|b</p>`},
	{"a picture alone, a step back", `<p><img data-cid="1" alt="x">|</p>`, "<Backspace><Ctrl+z>", `<p><img src="cid:1" alt="x">|</p>`},
	{"a word for a picture", `<p>a[<img data-cid="1" alt="x">]b</p>`, "c", `<p>ac|b</p>`},
	{"past a picture with words beside it", `<p>a|<img data-cid="1" alt="x" class="align-right">b</p>`, "<ArrowRight>c", `<p>a<img src="cid:1" alt="x" class="align-right">c|b</p>`},
	{"and back past it", `<p>a<img data-cid="1" alt="x" class="align-right">|b</p>`, "<ArrowLeft>c", `<p>ac|<img src="cid:1" alt="x" class="align-right">b</p>`},
	{"from one that is selected to what is behind it", `<p>a[<img data-cid="1" alt="x" class="align-right">]b</p>`, "<ArrowRight>c", `<p>a<img src="cid:1" alt="x" class="align-right">c|b</p>`},
	{"over it", `<p>a|<img data-cid="1" alt="x" class="align-right">b</p>`, "<Shift+ArrowRight>", `<p>a[<img src="cid:1" alt="x" class="align-right">]b</p>`},
	{"a line under a picture", `<p><img data-cid="1" alt="x">|</p>`, "<Enter>a", `<p><img src="cid:1" alt="x"></p><p>a|</p>`},
	{"the line below a picture comes up", `<p><img data-cid="1" alt="x"></p><p>|a</p>`, "<Backspace>b", `<p><img src="cid:1" alt="x">b|a</p>`},
	{"words under a picture, and plain text behind them", `<p><img data-cid="1" alt="x"></p><figcaption>|</figcaption>`, "a<Enter>b",
		`<p><img src="cid:1" alt="x"></p><figcaption>a</figcaption><p>b|</p>`},

	// Back and forward again.
	{"what was typed, a step back", `<p>a|</p>`, "bc<Ctrl+z>", `<p>a|</p>`},
	{"and forward again", `<p>a|</p>`, "bc<Ctrl+z><Ctrl+y>", `<p>abc|</p>`},
	{"forward with Shift", `<p>a|</p>`, "bc<Ctrl+z><Ctrl+Shift+z>", `<p>abc|</p>`},
	{"a line is a step of its own", `<p>|</p>`, "a<Enter>b<Ctrl+z>", `<p>a</p><p>|</p>`},
	{"typing and deleting are two steps", `<p>|</p>`, "abc<Backspace><Backspace><Ctrl+z>", `<p>abc|</p>`},
	{"what was selected is selected again", `<p>a[b]c</p>`, "x<Ctrl+z>", `<p>a[b]c</p>`},
	{"nothing to go back to", `<p>a|</p>`, "<Ctrl+z><Ctrl+y>", `<p>a|</p>`},
	{"no way forward once something else was typed", `<p>|</p>`, "a<Ctrl+z>b<Ctrl+y>", `<p>b|</p>`},
}

// Press is one key somebody presses, by the name the browsers give it, with the keys
// held down under it.
type Press struct {
	Key         string
	Ctrl, Shift bool
}

// Presses reads what somebody types: each sign is a key, and a name between angle
// brackets is one, held with others where they stand before it - "ab<Ctrl+z>".
func Presses(typed string) []Press {
	var presses []Press

	for typed != "" {
		name, rest, named := strings.Cut(strings.TrimPrefix(typed, "<"), ">")

		if !strings.HasPrefix(typed, "<") || !named {
			sign := []rune(typed)[0]
			presses = append(presses, Press{Key: string(sign)})
			typed = typed[len(string(sign)):]

			continue
		}

		held := strings.Split(name, "+")
		press := Press{Key: held[len(held)-1]}

		for _, key := range held[:len(held)-1] {
			press.Ctrl = press.Ctrl || key == "Ctrl"
			press.Shift = press.Shift || key == "Shift"
		}

		presses = append(presses, press)
		typed = rest
	}

	return presses
}
