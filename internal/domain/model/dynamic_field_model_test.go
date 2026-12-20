package model

import (
	"slices"
	"strings"
	"testing"
)

// A field's name is an identifier a placeholder can carry: ASCII letters and
// digits, beginning with a letter, and no longer than its column.
func TestAFieldsNameIsAnIdentifier(t *testing.T) {
	for name, want := range map[string]bool{
		"AssetTag": true, "a1": true, "X": true,
		"": false, "1Tag": false, "Asset Tag": false, "Asset_Tag": false, "Gerät": false,
		strings.Repeat("a", MaxFieldNameLength+1): false,
	} {
		if got := ValidFieldName(name); got != want {
			t.Errorf("ValidFieldName(%q) = %v, want %v", name, got, want)
		}
	}
}

// What a field keeps is checked by its type: a text on one line and within
// its bound, a selection among its options or among what the record has
// already, a date and a moment in their one form, a box ticked or not - and
// nothing clears it.
func TestAFieldKeepsWhatItsTypeHolds(t *testing.T) {
	options := []FieldOption{{Key: "laptop", Label: "Laptop"}, {Key: "desktop", Label: "Desktop"}}

	for _, tc := range []struct {
		name    string
		field   DynamicField
		values  []string
		current []string
		want    []string
		ok      bool
	}{
		{"a text", DynamicField{Type: DynamicText}, []string{"  A-17  "}, nil, []string{"A-17"}, true},
		{"a text over two lines", DynamicField{Type: DynamicText}, []string{"one\ntwo"}, nil, nil, false},
		{"a text past its bound", DynamicField{Type: DynamicText, MaxLength: 3}, []string{"abcd"}, nil, nil, false},
		{"lines of a textarea", DynamicField{Type: DynamicTextarea}, []string{"one\ntwo"}, nil, []string{"one\ntwo"}, true},
		{"two texts", DynamicField{Type: DynamicText}, []string{"a", "b"}, nil, nil, false},
		{"nothing", DynamicField{Type: DynamicText}, []string{" "}, nil, []string{}, true},
		{"an option", DynamicField{Type: DynamicSelection, Options: options}, []string{"laptop"}, nil, []string{"laptop"}, true},
		{"no option", DynamicField{Type: DynamicSelection, Options: options}, []string{"tablet"}, nil, nil, false},
		{"an option taken away but kept", DynamicField{Type: DynamicSelection, Options: options},
			[]string{"tablet"}, []string{"tablet"}, []string{"tablet"}, true},
		{"options", DynamicField{Type: DynamicMultiselect, Options: options},
			[]string{"laptop", "desktop"}, nil, []string{"laptop", "desktop"}, true},
		{"an option twice", DynamicField{Type: DynamicMultiselect, Options: options},
			[]string{"laptop", "laptop"}, nil, nil, false},
		{"a day", DynamicField{Type: DynamicDate}, []string{"2026-12-20"}, nil, []string{"2026-12-20"}, true},
		{"no day", DynamicField{Type: DynamicDate}, []string{"20.12.2026"}, nil, nil, false},
		{"a moment", DynamicField{Type: DynamicDateTime}, []string{"2026-12-20T10:00:00+01:00"}, nil,
			[]string{"2026-12-20T09:00:00Z"}, true},
		{"a box ticked", DynamicField{Type: DynamicCheckbox}, []string{"true"}, nil, []string{"1"}, true},
		{"a box half ticked", DynamicField{Type: DynamicCheckbox}, []string{"maybe"}, nil, nil, false},
	} {
		got, ok := tc.field.Normalized(tc.values, tc.current)
		if ok != tc.ok || (ok && !slices.Equal(got, tc.want)) {
			t.Errorf("%s: kept %q, %v; want %q, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}
