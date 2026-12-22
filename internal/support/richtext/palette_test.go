package richtext

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// pageAsset reads one of the files the page is made of.
func pageAsset(t *testing.T, name string) []byte {
	t.Helper()

	content, err := os.ReadFile(filepath.Join("..", "..", "interface", "web", "asset", name))
	if err != nil {
		t.Fatal(err)
	}

	return content
}

// TestThePageKnowsThePalette holds the page's colours to the ones a text is kept
// under: the names and values its reader takes for them, the value each has in
// the light theme, which is what a mail is told, and a rule drawing it. A colour
// only one side knew would be dropped by the other, or shown as no colour at all.
func TestThePageKnowsThePalette(t *testing.T) {
	script, styles := pageAsset(t, "formattedtext.js"), pageAsset(t, "app.css")

	for _, tc := range []struct {
		table, variable, element string
		swatches                 []swatch
	}{
		{"TEXT_TONES", "tone", "span", tones},
		{"TEXT_GROUNDS", "ground", "mark", highlights},
	} {
		table := regexp.MustCompile(`const ` + tc.table + ` = \{([^}]*)\};`).FindSubmatch(script)
		if table == nil {
			t.Fatalf("the page's reader has no %s, so this test is reading nothing", tc.table)
		}

		known := regexp.MustCompile(`(\w+): '(#[0-9a-f]{6})'`).FindAllStringSubmatch(string(table[1]), -1)
		if len(known) != len(tc.swatches) {
			t.Fatalf("the page's %s has %d colours, and a text %d", tc.table, len(known), len(tc.swatches))
		}

		for i, each := range tc.swatches {
			if known[i][1] != each.name || known[i][2] != each.value {
				t.Errorf("the page's %s has %s as %s where a text has %s as %s", tc.table, known[i][1], known[i][2], each.name, each.value)
			}

			light := regexp.MustCompile(`--` + tc.variable + `-` + each.name + `: light-dark\((#[0-9a-f]{6}), #[0-9a-f]{6}\);`).FindSubmatch(styles)
			if light == nil || string(light[1]) != each.value {
				t.Errorf("the light theme's --%s-%s is %q, and a mail is told %s", tc.variable, each.name, light, each.value)
			}

			// The first highlight is a mark's own, whatever it is called.
			rule := `\.prose ` + tc.element + `\.` + tonePrefix + each.name + ` \{[^}]*var\(--` + tc.variable + `-` + each.name + `\)`
			if tc.element == "mark" && i == 0 {
				rule = `\.prose mark \{[^}]*var\(--ground-` + each.name + `\)`
			}

			if !regexp.MustCompile(rule).Match(styles) {
				t.Errorf("nothing in the stylesheet draws a %s of %s", tc.element, each.name)
			}
		}
	}
}

// TestAMailIsToldThePagesHeadings holds the size of each heading in a mail to the
// one the page draws, both against a text of fourteen pixels, so that whoever
// writes an answer sees how large its reader will.
func TestAMailIsToldThePagesHeadings(t *testing.T) {
	const text = 14

	styles := pageAsset(t, "app.css")

	for level := 1; level <= 6; level++ {
		heading := fmt.Sprintf("h%d", level)

		told := regexp.MustCompile(`font-size:(\d+)px`).FindStringSubmatch(mailLook[heading])
		drawn := regexp.MustCompile(`(?m)^\.prose ` + heading + ` \{[^}]*font-size: ([\d.]+)em;`).FindSubmatch(styles)

		if told == nil || drawn == nil {
			t.Fatalf("%s is told a mail as %q and drawn as %q, so this test is reading nothing", heading, told, drawn)
		}

		size, err := strconv.ParseFloat(string(drawn[1]), 64)
		if err != nil {
			t.Fatal(err)
		}

		if pixels := strconv.Itoa(int(math.Round(size * text))); pixels != told[1] {
			t.Errorf("the page draws %s %s pixels high, and a mail is told %s", heading, pixels, told[1])
		}
	}
}
