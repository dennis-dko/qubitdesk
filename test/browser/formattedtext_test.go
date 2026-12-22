//go:build browser

package browser

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
	"github.com/dennis-dko/qubitdesk/test/markuptest"
)

// The page trusts a text's markup no more than the server does, and reads it by the
// server's rules: what it makes of each of these is, to the server, the text it
// would have made of it itself.
func TestThePageReadsMarkupAsTheServerDoes(t *testing.T) {
	t.Parallel()

	p := open(t)

	markups := make([]string, 0, len(markuptest.Written))
	for _, tc := range markuptest.Written {
		markups = append(markups, tc.Markup)
	}

	asked, err := json.Marshal(markups)
	if err != nil {
		t.Fatal(err)
	}

	var read []struct {
		Markup string   `json:"markup"`
		More   []string `json:"more"`
	}

	quietBefore := len(p.complaints())

	p.evalJSON(`JSON.stringify(`+string(asked)+`.map((markup) => {
		const text = formattedText(markup);

		const more = [...text.querySelectorAll('*')].flatMap((node) => [...node.attributes]
			.filter(({ name, value }) => !/^(href|colspan|rowspan)$/.test(name)
				&& !(name === 'class' && /^(tone|align)-[a-z]+$/.test(value)))
			.map(({ name, value }) => node.localName + ' ' + name + '=' + value));

		// The line break a listing starts with is none of its own to whoever reads markup.
		const box = el('div', {}, text);
		box.querySelectorAll('pre').forEach((node) => node.textContent.startsWith('\n') && node.prepend('\n'));

		return { markup: box.innerHTML, more };
	}))`, &read)

	for i, tc := range markuptest.Written {
		t.Run(tc.Name, func(t *testing.T) {
			if kept := richtext.Parse(read[i].Markup).Markup(); kept != tc.Kept {
				t.Errorf("the page read %q\nas %q\nwhich is kept as %q\nand not as %q", tc.Markup, read[i].Markup, kept, tc.Kept)
			}

			if len(read[i].More) > 0 {
				t.Errorf("of %q the page takes over %s", tc.Markup, strings.Join(read[i].More, ", "))
			}
		})
	}

	// Reading a style attribute is no use of it, which the page's own policy
	// would refuse, a line in the console for each.
	if said := p.complaints()[quietBefore:]; len(said) > 0 {
		t.Errorf("reading made the browser complain:\n%s", strings.Join(said, "\n"))
	}
}
