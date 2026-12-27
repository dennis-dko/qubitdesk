package markuptest

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// Document is a text as the server reads it.
type Document interface {
	Markup() string
	Plain() bool
}

// tag is one tag of a markup in which every other angle bracket is escaped.
var tag = regexp.MustCompile(`<[^>]*>`)

// shown is what a text shows whatever its lines are built of: its words, with its
// pictures among them as they are written.
func shown(markup string) string {
	return tag.ReplaceAllStringFunc(markup, func(one string) string {
		if strings.HasPrefix(one, "<img ") {
			return one
		}

		return ""
	})
}

// PageReads fails for each text of Written the page's reader makes something else
// of than the server keeps, for anything it takes over that a text cannot hold, and
// where the two do not agree on whether any of it is formatted. The page is asked
// through a suite's own browser, and the server's reader is handed in, because its
// own cases are read from here.
//
// What the page shows is asked for by itself as well: the server puts right what it
// is sent, so a picture too wide or a word too many would be on the page until the
// text is saved, and gone from what is compared here.
func PageReads(t *testing.T, ask func(expression string, into any), parse func(markup string) Document) {
	t.Helper()

	markups := make([]string, 0, len(Written))
	for _, tc := range Written {
		markups = append(markups, tc.Markup)
	}

	asked, err := json.Marshal(markups)
	if err != nil {
		t.Fatal(err)
	}

	var read []struct {
		Markup string   `json:"markup"`
		Plain  bool     `json:"plain"`
		More   []string `json:"more"`
	}

	ask(`JSON.stringify(`+string(asked)+`.map((markup) => {
		const text = formattedText(markup, { get: () => ({ address: 'data:,' }) });

		const more = [...text.querySelectorAll('*')].flatMap((node) => [...node.attributes]
			.filter(({ name, value }) => !(node.localName === 'img' ? /^(data-cid|alt|width)$/ : /^(href|colspan|rowspan)$/).test(name)
				&& !(name === 'src' && value === 'data:,') && !(name === 'loading' && value === 'lazy')
				&& !(name === 'class' && /^(tone|align)-[a-z]+$/.test(value)))
			.map(({ name, value }) => node.localName + ' ' + name + '=' + value));

		return { markup: markupOf(text), plain: isPlain(text), more };
	}))`, &read)

	for i, tc := range Written {
		t.Run(tc.Name, func(t *testing.T) {
			kept := parse(read[i].Markup)

			if kept.Markup() != tc.Kept {
				t.Errorf("the page read %q\nas %q\nwhich is kept as %q\nand not as %q", tc.Markup, read[i].Markup, kept.Markup(), tc.Kept)
			}

			if shown(read[i].Markup) != shown(tc.Kept) {
				t.Errorf("the page read %q\nand shows %q\nuntil it is kept as %q", tc.Markup, shown(read[i].Markup), shown(tc.Kept))
			}

			if read[i].Plain != kept.Plain() {
				t.Errorf("%q is plain to the page: %t; and to the server: %t", read[i].Markup, read[i].Plain, kept.Plain())
			}

			if len(read[i].More) > 0 {
				t.Errorf("of %q the page takes over %s", tc.Markup, strings.Join(read[i].More, ", "))
			}
		})
	}
}

// PageChanges fails for each change of Changed that leaves something else than
// said there, the selection included, or a text out of shape. The changes are
// written into what the page is asked as they stand, because a page's policy may
// refuse to read one from a string.
func PageChanges(t *testing.T, ask func(expression string, into any)) {
	t.Helper()

	var asked strings.Builder

	for _, tc := range Changed {
		before, err := json.Marshal(tc.Before)
		if err != nil {
			t.Fatal(err)
		}

		fmt.Fprintf(&asked, "\t[%s, (text, from, to) => %s],\n", before, tc.Change)
	}

	var made []struct {
		After string `json:"after"`
		Sound bool   `json:"sound"`
	}

	ask("JSON.stringify([\n"+asked.String()+"].map("+changeInPage+"))", &made)

	for i, tc := range Changed {
		t.Run(tc.Name, func(t *testing.T) {
			if made[i].After != tc.After {
				t.Errorf("%s\nof   %s\nmade %s\nwant %s", tc.Change, tc.Before, made[i].After, tc.After)
			}

			if !made[i].Sound {
				t.Errorf("%s\nof   %s\nleft the text out of shape", tc.Change, tc.Before)
			}
		})
	}
}

// selectionInPage takes the signs of a selection out of a text, as the tables here
// write them, and puts them into one: a bar at the cursor, or brackets around what
// is selected, each under the marks of the sign it stands at.
const selectionInPage = `
	const take = (text) => {
		const at = {};

		for (const [sign, names] of [['|', ['from', 'to']], ['[', ['from']], [']', ['to']]]) {
			for (const line of linesIn(text)) {
				const runs = runsOf(line);
				const found = runs.map(({ said }) => said).join('').indexOf(sign);
				if (found < 0) continue;

				const [{ marks }] = cutRuns(runs, found, found + 1);

				writeRuns(line, [...cutRuns(runs, 0, found), ...cutRuns(runs, found + 1)]);
				for (const name of names) at[name] = { line, at: found, marks };
			}
		}

		return at;
	};

	const put = ({ from, to }) => {
		const mark = ({ line, at }, sign, marks) => {
			const runs = runsOf(line);
			writeRuns(line, [...cutRuns(runs, 0, at), { said: sign, marks }, ...cutRuns(runs, at)]);
		};
		const beside = ({ line, at }, ahead) => cutRuns(runsOf(line), at - 1 + ahead, at + ahead)[0]?.marks ?? {};

		if (from.line === to.line && from.at === to.at) {
			mark(from, '|', beside(from, 0));
		} else {
			mark(to, ']', beside(to, 0));
			mark(from, '[', beside(from, 1));
		}
	};
`

// changeInPage makes one change and answers what it leaves, or what it threw, so
// that one that breaks says so by itself.
const changeInPage = `(() => {` + selectionInPage + `
	const make = ([before, change]) => {
		const text = document.createElement('div');
		text.innerHTML = before;

		const at = take(text);
		const left = change(text, at.from, at.to);
		settleText(text, left.from, left.to);

		const sound = isSound(text);
		put(left);

		return { after: text.innerHTML, sound };
	};

	return (one) => {
		try {
			return make(one);
		} catch (err) {
			return { after: String(err), sound: true };
		}
	};
})()`

// PictureAddress is where the one picture is shown from that a text written by
// EditorTakes may have, by the id 1.
const PictureAddress = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"

// EditorTakes is what a page is asked to put a text into one of its editors, the
// first a selector finds, with the selection marked in it. A cursor marked at the
// start of a run of words is put into that run, as a press on it may leave it, and
// not at the end of the one before. A picture in the text is one the editor is given
// first, so that it is drawn, which decides how a browser moves and deletes around
// it. The time stands still from then on, which is what the editor tells one step of
// typing from the next by: a slow machine would otherwise make two of one.
func EditorTakes(selector, marked string) string {
	return fmt.Sprintf(`(() => {`+selectionInPage+`
		const editor = document.querySelector(%q);
		const text = document.createElement('div');
		text.innerHTML = %q;

		const { from, to } = take(text);
		const [first, last] = [from, to].map(({ line }) => linesIn(text).indexOf(line));
		const now = Date.now();

		Date.now = () => now;
		editor.write('', '', new Map([['1', { address: '`+PictureAddress+`' }]]));
		for (const picture of text.querySelectorAll('img')) picture.src = editor.pictures.get(picture.dataset.cid).address;
		editor.surface.replaceChildren(...text.childNodes);
		editor.focus();

		const lines = linesIn(editor.surface);
		editor.select({ line: lines[first], at: from.at }, { line: lines[last], at: to.at });

		const [behind] = cutRuns(runsOf(lines[first]), from.at, from.at + 1);
		if (isBare(from, to) && behind && sameMarks(from.marks, behind.marks) && !sameMarks(from.marks, marksAt(editor.places().from))) {
			const [node, offset] = pointAt({ line: lines[first], at: from.at + 1 });
			getSelection().collapse(node, offset - 1);
		}

		return JSON.stringify(true);
	})()`, selector, marked)
}

// EditorHolds is what a page is asked for what stands in one of its editors, the
// selection marked in it, and whether the text is in shape.
func EditorHolds(selector string) string {
	return fmt.Sprintf(`(() => {`+selectionInPage+`
		const editor = document.querySelector(%q);
		const { from, to } = editor.places();
		const text = editor.surface.cloneNode(true);
		const lines = linesIn(editor.surface);
		const copied = ({ line, at }) => ({ line: linesIn(text)[lines.indexOf(line)], at });

		put({ from: copied(from), to: copied(to) });

		return JSON.stringify({ text: markupOf(text), sound: isSound(editor.surface) });
	})()`, selector)
}

// PageTypes fails for each of Typed that leaves something else in an editor than
// is said there. The keys are pressed in the suite's own browser, because one made
// up in the page changes nothing.
func PageTypes(t *testing.T, selector string, ask func(expression string, into any), press func(Press)) {
	t.Helper()

	made := func(t *testing.T, keys, before string) string {
		t.Helper()

		var (
			ready bool
			held  struct {
				Text  string `json:"text"`
				Sound bool   `json:"sound"`
			}
		)

		ask(EditorTakes(selector, before), &ready)

		for _, key := range Presses(keys) {
			press(key)
		}

		ask(EditorHolds(selector), &held)

		if !held.Sound {
			t.Errorf("typing %s\ninto %s\nleft the text out of shape", keys, before)
		}

		return held.Text
	}

	for _, tc := range Typed {
		t.Run(tc.Name, func(t *testing.T) {
			if after := made(t, tc.Keys, tc.Before); after != tc.After {
				t.Errorf("typing %s\ninto %s\nmade %s\nwant %s", tc.Keys, tc.Before, after, tc.After)
			}
		})
	}

	// To a browser a picture the words go on beside is a block of its own, which it neither
	// deletes nor sees the spaces beside. To whoever writes it is a sign among the others.
	t.Run("a picture with words beside it is one among them to every key", func(t *testing.T) {
		const among, beside = `<img data-cid="1" alt="x">`, `<img data-cid="1" alt="x" class="align-right">`

		for _, keys := range []string{"d", " ", "<Backspace>", "<Delete>"} {
			for at, signs := 0, "a# b #c ##"; at <= len(signs); at++ {
				text := "<p>" + signs[:at] + "|" + signs[at:] + "</p>"
				want := made(t, keys, strings.ReplaceAll(text, "#", among))
				got := made(t, keys, strings.ReplaceAll(text, "#", beside))

				if plain := strings.NewReplacer(` class="align-right"`, "", "&nbsp;", " "); plain.Replace(got) != plain.Replace(want) {
					t.Errorf("typing %s\ninto %s\nmade %s\nand with the pictures among the words %s", keys, text, got, want)
				}
			}
		}
	})
}
