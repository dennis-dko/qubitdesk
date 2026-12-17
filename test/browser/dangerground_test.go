//go:build browser

package browser

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// The solid delete button's words can be read on it, in every theme and under
// the pointer. The dark theme drew it as white on the coral the dark card
// writes its warnings in: 3.2:1, where words of this size need 4.5:1. Found by
// measuring the selection bar's delete button on 2026-12-06 while it was being
// redrawn, and corrected on the maintainer's word the next day.
//
// Measured on a button of the class rather than on one of the screens: a solid
// delete button only appears once rows are ticked or a dialog asks, and what
// decides its colours is the class, wherever it stands.
func TestTheSolidDeleteButtonIsReadableInEveryTheme(t *testing.T) {
	t.Parallel()

	// With a mouse, whatever the machine: the hover look is for a pointer that
	// hovers, and on Linux without a display the browser reports none.
	p := openWithBrowser(t, []chromedp.ExecAllocatorOption{aMouse})
	p.readyAdmin()
	p.atRest()

	// measure puts a solid delete button in the first card on screen, under the
	// theme named - none for the one the system prefers - and answers its words'
	// colour and its own. Done in one script, so nothing that answers a change of
	// theme can run between choosing it and reading it.
	measure := func(theme string) (words, ground string) {
		var got struct{ Words, Ground string }

		p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
			const root = document.documentElement;
			const kept = root.getAttribute('data-theme');
			const theme = %q;
			if (theme === '') root.removeAttribute('data-theme');
			else root.setAttribute('data-theme', theme);

			const card = [...document.querySelectorAll('.card')].find((c) => c.offsetParent !== null);
			const probe = document.createElement('button');
			probe.type = 'button';
			probe.className = 'danger';
			probe.textContent = 'Delete selected';
			card.append(probe);

			const style = getComputedStyle(probe);
			const answer = { Words: style.color, Ground: style.backgroundColor };

			probe.remove();
			if (kept === null) root.removeAttribute('data-theme');
			else root.setAttribute('data-theme', kept);

			return answer;
		})())`, theme), &got)

		return got.Words, got.Ground
	}

	check := func(where, words, ground string, brightness float64) {
		ratio, err := contrastOf(words, ground, brightness)
		if err != nil {
			t.Fatalf("%s: %v", where, err)
		}

		if ratio < 4.5 {
			t.Errorf("%s the delete button writes %s on %s: %.2f:1, want at least 4.5:1", where, words, ground, ratio)
		}
	}

	words, ground := measure("light")
	check("in the light theme", words, ground, 1)

	words, ground = measure("dark")
	check("in the dark theme", words, ground, 1)

	// The dark theme a system asks for is a rule of its own in app.css, for the
	// moment before a choice has been read, so it is measured on its own.
	p.run("prefer dark", emulation.SetEmulatedMedia().WithFeatures([]*emulation.MediaFeature{
		{Name: "prefers-color-scheme", Value: "dark"},
	}))

	words, ground = measure("")
	check("in the dark theme the system asks for", words, ground, 1)

	// Under the pointer a button grows lighter, which takes contrast away from
	// white words. Measured with the filter the pointer actually brings rather
	// than a factor copied from app.css.
	var hovered struct {
		X, Y          float64
		Words, Ground string
	}

	p.evalJSON(`JSON.stringify((() => {
		document.documentElement.setAttribute('data-theme', 'dark');
		const card = [...document.querySelectorAll('.card')].find((c) => c.offsetParent !== null);
		const probe = document.createElement('button');
		probe.type = 'button';
		probe.className = 'danger';
		probe.id = 'danger-probe';
		probe.textContent = 'Delete selected';
		card.append(probe);
		probe.scrollIntoView({ block: 'center' });

		const box = probe.getBoundingClientRect();
		const style = getComputedStyle(probe);
		return { X: box.left + box.width / 2, Y: box.top + box.height / 2, Words: style.color, Ground: style.backgroundColor };
	})())`, &hovered)

	p.run("point at it", chromedp.MouseEvent(input.MouseMoved, hovered.X, hovered.Y))
	time.Sleep(400 * time.Millisecond)

	var filter string

	p.evalJSON(`JSON.stringify(getComputedStyle(document.querySelector('#danger-probe')).filter)`, &filter)

	brightness, err := brightnessOf(filter)
	if err != nil {
		t.Fatal(err)
	}

	check("under the pointer in the dark theme", hovered.Words, hovered.Ground, brightness)
}

// contrastOf is the WCAG contrast ratio of two computed colours, after both
// are made brighter by the factor a CSS brightness() filter would apply.
func contrastOf(words, ground string, brightness float64) (float64, error) {
	a, err := luminanceOf(words, brightness)
	if err != nil {
		return 0, err
	}

	b, err := luminanceOf(ground, brightness)
	if err != nil {
		return 0, err
	}

	return (math.Max(a, b) + 0.05) / (math.Min(a, b) + 0.05), nil
}

// luminanceOf is the relative luminance of a computed colour, "rgb(r, g, b)"
// or "rgba(r, g, b, a)", its channels first multiplied by brightness.
func luminanceOf(color string, brightness float64) (float64, error) {
	inner, ok := strings.CutPrefix(color, "rgba(")
	if !ok {
		inner, ok = strings.CutPrefix(color, "rgb(")
	}

	parts := strings.Split(strings.TrimSuffix(inner, ")"), ",")
	if !ok || len(parts) < 3 {
		return 0, fmt.Errorf("%q is not a colour this test can read", color)
	}

	weights := []float64{0.2126, 0.7152, 0.0722}
	luminance := 0.0

	for i, weight := range weights {
		value, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a colour this test can read: %w", color, err)
		}

		channel := math.Min(value*brightness, 255) / 255
		if channel <= 0.04045 {
			channel /= 12.92
		} else {
			channel = math.Pow((channel+0.055)/1.055, 2.4)
		}

		luminance += weight * channel
	}

	return luminance, nil
}

// brightnessOf reads the factor out of a computed filter: "brightness(1.08)"
// is 1.08, and no filter at all is 1.
func brightnessOf(filter string) (float64, error) {
	if filter == "none" || filter == "" {
		return 1, nil
	}

	inner, ok := strings.CutPrefix(filter, "brightness(")
	if !ok {
		return 0, fmt.Errorf("the delete button's filter under the pointer is %q, which this test cannot read", filter)
	}

	return strconv.ParseFloat(strings.TrimSuffix(inner, ")"), 64)
}
