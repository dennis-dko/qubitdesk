package test

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestEverySignInScreenDrawsTheSameBackdrop holds the backdrop behind the
// sign-in card and the one behind the installer to one drawing. The two pages
// carry a copy each of the script and the rules, because the installer is one
// self-contained file served before there is anything else to load. This test
// is what keeps the copies one: the same palettes, the same places, the same
// beat, the same drawing and the same rules.
//
// Two copies of one picture drift apart a number at a time, and a clock that
// stands upper right on one screen and somewhere else on the next is a mistake
// nobody would think to report.
func TestEverySignInScreenDrawsTheSameBackdrop(t *testing.T) {
	app := read(t, "../internal/interface/web/asset/app.js")
	page := read(t, "../internal/interface/web/asset/index.html")
	style := read(t, "../internal/interface/web/asset/app.css")
	installer := read(t, "../internal/interface/installer/asset/install.html")

	for _, name := range []string{"BACKDROP", "backdropBeat", "backdropPlaces", "backdropScene", "drawBackdrop"} {
		if want, got := scriptDeclaration(t, app, name), scriptDeclaration(t, installer, name); got != want {
			t.Errorf("the installer's %s is not the sign-in screen's:\n  sign-in:   %s\n  installer: %s", name, want, got)
		}
	}

	// The rules both pages share: the backdrop itself, and its dark drawing hidden
	// until a dark theme shows it. Which theme is in force is decided differently
	// - app.css by data-theme, the installer by the system's alone - so the rules
	// that show the dark drawing are each page's own.
	for _, selector := range []string{".backdrop", ".backdrop .backdrop-dark"} {
		want, got := ruleBody(t, style, selector), ruleBody(t, installer, selector)
		if declarations(want) != declarations(got) {
			t.Errorf("the installer's %s is not the sign-in screen's: app.css %q, the installer %q", selector, want, got)
		}
	}

	for _, svg := range []struct{ source, id, class string }{
		{page, "login-backdrop", "backdrop"},
		{page, "page-backdrop", "backdrop calm"},
		{installer, "install-backdrop", "backdrop"},
	} {
		if !strings.Contains(svg.source, `<svg class="`+svg.class+`" id="`+svg.id+`"`) {
			t.Errorf("there is no svg.%s with the id %s to draw into", strings.ReplaceAll(svg.class, " ", "."), svg.id)
		}
	}
}

// TestTheConnectScreenDrawsTheSignInBackdrop holds the Android app's connect
// screen to the same backdrop. Kotlin draws it on a canvas rather than from an
// svg, so what is compared is what the drawing is made of: each theme's
// colours, where the clock and the pulse stand, and the shape of a beat.
func TestTheConnectScreenDrawsTheSignInBackdrop(t *testing.T) {
	app := read(t, "../internal/interface/web/asset/app.js")
	kotlin := read(t, "../internal/interface/mobile/src/main/kotlin/io/github/dennisdko/qubitdesk/Backdrop.kt")

	backdrop := scriptDeclaration(t, app, "BACKDROP")

	for _, theme := range []string{"dark", "light"} {
		web := jsPalette(t, backdrop, theme)
		phone := kotlinPalette(t, kotlin, theme)

		compared := 0

		for key, value := range web {
			switch {
			// The calm drawing is the one behind the pages, which the app does not have.
			case strings.HasPrefix(key, "calm"):
				continue
			// One core for every line of light on the dark ground.
			case key == "core":
				for _, each := range []string{"pulseCore", "beatCore", "clockCore", "handsCore"} {
					if phone[each] != value {
						t.Errorf("the app's dark %s is %s where the sign-in screen's core is %s", each, phone[each], value)
					}
				}
			default:
				if phone[key] != value {
					t.Errorf("the app's %s %s is %s where the sign-in screen's is %s", theme, key, phone[key], value)
				}
			}

			compared++
		}

		if compared < 10 {
			t.Fatalf("compared %d of the %s palette's values, so this compares too little", compared, theme)
		}
	}

	for _, same := range []struct{ web, kotlin string }{
		{"backdropPlaces", "places"},
		{"backdropBeat", "beat"},
	} {
		web := figures(scriptDeclaration(t, app, same.web))
		phone := figures(kotlinFunction(t, kotlin, same.kotlin))

		if len(web) < 8 || strings.Join(web, " ") != strings.Join(phone, " ") {
			t.Errorf("the app's %s is not the sign-in screen's %s:\n  sign-in: %v\n  app:     %v", same.kotlin, same.web, web, phone)
		}
	}
}

// jsPalette is one theme's object in BACKDROP, as key and value: a colour as
// #rrggbb, a number as written.
func jsPalette(t *testing.T, backdrop, theme string) map[string]string {
	t.Helper()

	object := regexp.MustCompile(`(?s)` + theme + `: \{(.*?)\}`).FindStringSubmatch(backdrop)
	if object == nil {
		t.Fatalf("BACKDROP has no %s palette", theme)
	}

	palette := map[string]string{}

	for _, pair := range regexp.MustCompile(`(\w+): (?:'(#[0-9a-f]{6})'|([0-9.]+))`).FindAllStringSubmatch(object[1], -1) {
		palette[pair[1]] = pair[2] + pair[3]
	}

	return palette
}

// kotlinPalette is one theme's Palette in Backdrop.kt, written as the web
// writes it: a colour as #rrggbb, a number without its f.
func kotlinPalette(t *testing.T, kotlin, theme string) map[string]string {
	t.Helper()

	object := regexp.MustCompile(`(?s)val ` + theme + ` = Palette\((.*?)\n    \)`).FindStringSubmatch(kotlin)
	if object == nil {
		t.Fatalf("Backdrop.kt has no %s palette", theme)
	}

	palette := map[string]string{}

	for _, pair := range regexp.MustCompile(`(\w+) = (?:0xFF([0-9A-F]{6})|([0-9.]+)f)`).FindAllStringSubmatch(object[1], -1) {
		if pair[2] != "" {
			palette[pair[1]] = "#" + strings.ToLower(pair[2])
		} else {
			palette[pair[1]] = pair[3]
		}
	}

	return palette
}

// kotlinFunction is a function of a Kotlin source, from its name to the brace
// that closes its body, or to the end of its line where it is one expression.
func kotlinFunction(t *testing.T, source, name string) string {
	t.Helper()

	start := strings.Index(source, "fun "+name+"(")
	if start < 0 {
		t.Fatalf("Backdrop.kt declares no %s", name)
	}

	depth := 0

	for i := start; i < len(source); i++ {
		switch source[i] {
		case '{':
			depth++
		case '}':
			depth--

			if depth == 0 {
				return source[start : i+1]
			}
		}
	}

	t.Fatalf("%s is never closed", name)

	return ""
}

// figures are the numbers written in a body of code, in order, without a
// Kotlin float's f, so that two copies of one calculation can be compared.
func figures(body string) []string {
	var found []string

	for _, figure := range regexp.MustCompile(`\b\d+(?:\.\d+)?f?\b`).FindAllString(body, -1) {
		found = append(found, strings.TrimSuffix(figure, "f"))
	}

	return found
}

// ruleBody is the body of the first rule in a stylesheet whose selector is
// exactly the one given.
func ruleBody(t *testing.T, css, selector string) string {
	t.Helper()

	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")

	rule := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(selector) + `\s*\{([^}]*)\}`).FindStringSubmatch(css)
	if rule == nil {
		t.Fatalf("there is no rule for %s", selector)
	}

	return rule[1]
}

// scriptDeclaration is a const or a function of a script, with its spacing evened out:
// `const NAME = ...;` up to the semicolon that ends it, or `function NAME(...)`
// up to the brace that closes its body.
func scriptDeclaration(t *testing.T, source, name string) string {
	t.Helper()

	start := regexp.MustCompile(`(?m)^\s*(?:const ` + name + ` = |function ` + name + `\()`).FindStringIndex(source)
	if start == nil {
		t.Fatalf("%s is declared nowhere this test reads", name)
	}

	depth, opened := 0, false

	for i := start[0]; i < len(source); i++ {
		switch source[i] {
		case '{', '[', '(':
			depth++
			opened = opened || source[i] == '{'
		case '}', ']', ')':
			depth--

			if depth == 0 && opened && source[i] == '}' && strings.HasPrefix(strings.TrimSpace(source[start[0]:i]), "function") {
				return evened(source[start[0] : i+1])
			}
		case ';':
			if depth == 0 && !strings.HasPrefix(strings.TrimSpace(source[start[0]:i]), "function") {
				return evened(source[start[0] : i+1])
			}
		}
	}

	t.Fatalf("%s is never closed", name)

	return ""
}

// declarations is a rule's body with each declaration trimmed, in sorted order.
func declarations(body string) string {
	var each []string

	for _, declaration := range strings.Split(body, ";") {
		if declaration = evened(declaration); declaration != "" {
			each = append(each, declaration)
		}
	}

	sort.Strings(each)

	return strings.Join(each, "; ")
}

// evened is text with every run of spacing written as one space.
func evened(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
