package model

import (
	"slices"
	"testing"
)

// An icon is one thing: nothing, a drawing there is in a colour there is, or a
// picture. Whatever else is said beside it would be kept and never shown.
func TestAnIconIsADrawingOrAPictureOrNothing(t *testing.T) {
	const picture = "data:image/png;base64,iVBORw0KGgo="

	for _, each := range []struct {
		icon Icon
		kept bool
	}{
		{Icon{}, true},
		{Icon{Name: "dot"}, true},
		{Icon{Name: "dot", Tone: "red"}, true},
		{Icon{Picture: picture}, true},
		{Icon{Name: "dragon"}, false},
		{Icon{Name: "dot", Tone: "pink"}, false},
		{Icon{Tone: "red"}, false},
		{Icon{Name: "dot", Picture: picture}, false},
		{Icon{Tone: "red", Picture: picture}, false},
	} {
		if each.icon.Kept() != each.kept {
			t.Errorf("%+v is kept: %t, want %t", each.icon, each.icon.Kept(), each.kept)
		}
	}
}

// A drawing is chosen by its name, so no two have one name.
func TestNoTwoDrawingsHaveOneName(t *testing.T) {
	names := IconNames()
	slices.Sort(names)

	if len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Errorf("a name is given twice among %v", names)
	}
}
