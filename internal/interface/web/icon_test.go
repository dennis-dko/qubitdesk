package web_test

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// An entry keeps the name of a drawing and the page draws the symbol of that
// name, so the two lists are one: a name without a symbol would be an entry with
// a hole before its name, and a symbol without a name one nobody can choose. In
// one order as well, because the drawings are offered as they stand in the file.
func TestEveryDrawingAnIconNamesIsInTheFile(t *testing.T) {
	var drawings []string

	for _, id := range idsOf(t, asset(t, "/icon.svg"), "symbol") {
		drawing, isOne := strings.CutPrefix(id, "sign-")
		if !isOne {
			t.Errorf("the symbol %q does not begin with sign-, so it could take the place of one of the page's own", id)
		}

		drawings = append(drawings, drawing)
	}

	if want := model.IconNames(); !slices.Equal(drawings, want) {
		t.Errorf("icon.svg holds %v\nwant %v", drawings, want)
	}
}

// A drawing is chosen by what it looks like and told by its name: in English in
// the file, and in every other language in its dictionary.
func TestEveryDrawingSaysWhatItIs(t *testing.T) {
	file := asset(t, "/icon.svg")
	named := map[string]string{}

	for _, symbol := range regexp.MustCompile(`<symbol [^>]*id="sign-([^"]+)" data-name="([^"]+)"`).FindAllStringSubmatch(file, -1) {
		drawing, name := symbol[1], symbol[2]

		for other, taken := range named {
			if taken == name {
				t.Errorf("%s and %s are both called %q, so somebody who hears their names cannot tell them apart", other, drawing, name)
			}
		}

		named[drawing] = name
	}

	for _, drawing := range model.IconNames() {
		if named[drawing] == "" {
			t.Errorf("the drawing %s has no name, so an English page calls it by its identifier", drawing)
		}

		for language, dictionary := range dictionaries(t) {
			if dictionary["drawing."+drawing] == "" {
				t.Errorf("the drawing %s has no name in %s", drawing, language)
			}
		}
	}
}

// The page offers the colours the server keeps, in the server's order, and says
// and shows each: one the stylesheet does not know would be a choice that changes
// nothing.
func TestThePageKnowsEveryColourAnIconCanHave(t *testing.T) {
	js, css := pageScript(t), asset(t, "/app.css")

	offered := regexp.MustCompile(`const ICON_TONES = \[([^\]]*)\];`).FindStringSubmatch(js)
	if offered == nil {
		t.Fatal("the page has no ICON_TONES, so this test is reading nothing")
	}

	if got, want := offered[1], "'"+strings.Join(model.IconTones(), "', '")+"'"; got != want {
		t.Errorf("the page offers the colours %s, want %s", got, want)
	}

	names := regexp.MustCompile(`(?s)const TONE_NAMES = \{.*?\n\};`).FindString(js)

	for _, tone := range model.IconTones() {
		if !strings.Contains(names, "\n  "+tone+": () => t('editor."+tone+"', ") {
			t.Errorf("TONE_NAMES has no name for %s, so choosing it is an error", tone)
		}

		if !strings.Contains(css, "\n  --icon-"+tone+": light-dark(#") {
			t.Errorf("app.css has no colour --icon-%s for the light and the dark theme", tone)
		}

		if !strings.Contains(css, "\n[data-tone=\""+tone+"\"] { --tone: var(--icon-"+tone+"); }") {
			t.Errorf("app.css draws nothing in %s, so an icon in it looks like one in no colour", tone)
		}
	}
}

// What a shape of a drawing is masked with or takes from elsewhere has to be in
// the file, or the browser leaves the shape out.
func TestADrawingRefersToWhatIsThere(t *testing.T) {
	file := asset(t, "/icon.svg")
	ids := idsOf(t, file, "")

	named := regexp.MustCompile(`url\(#([^)]+)\)|href="#([^"]+)"`).FindAllStringSubmatch(file, -1)
	if len(named) == 0 {
		t.Fatal("no drawing refers to anything, so this test is reading nothing")
	}

	for _, reference := range named {
		if id := reference[1] + reference[2]; !slices.Contains(ids, id) {
			t.Errorf("a drawing refers to %q, which the file does not hold", id)
		}
	}
}

// The description of the API lists the drawings and the colours one by one, so
// a caller reads there what a name may be.
func TestTheAPIListsTheDrawingsThereAre(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Enum []string `json:"enum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatalf("the served openapi.json is not valid JSON: %v", err)
	}

	icon := document.Components.Schemas["Icon"].Properties

	if got, want := icon["name"].Enum, model.IconNames(); !slices.Equal(got, want) {
		t.Errorf("openapi.json lists the drawings %v\nwant %v", got, want)
	}

	if got, want := icon["tone"].Enum, model.IconTones(); !slices.Equal(got, want) {
		t.Errorf("openapi.json lists the colours %v, want %v", got, want)
	}
}

// idsOf reads the ids in an SVG file, of the elements called element or, where
// that is empty, of all of them.
func idsOf(t *testing.T, file, element string) []string {
	t.Helper()

	var ids []string

	for decoder := xml.NewDecoder(strings.NewReader(file)); ; {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			t.Fatalf("the drawings are no XML: %v", err)
		}

		start, isStart := token.(xml.StartElement)
		if !isStart || element != "" && start.Name.Local != element {
			continue
		}

		for _, attribute := range start.Attr {
			if attribute.Name.Local == "id" {
				ids = append(ids, attribute.Value)
			}
		}
	}

	if len(ids) == 0 {
		t.Fatal("no id was found in the drawings, so this test is reading nothing")
	}

	return ids
}
