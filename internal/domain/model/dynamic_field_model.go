package model

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// FieldObject is the kind of record a dynamic field is kept on.
type FieldObject string

const (
	FieldOnTicket       FieldObject = "ticket"
	FieldOnContact      FieldObject = "contact"
	FieldOnOrganisation FieldObject = "organisation"
	FieldOnFAQ          FieldObject = "faq"
)

// FieldObjects lists the kinds of record a dynamic field can be kept on.
func FieldObjects() []FieldObject {
	return []FieldObject{FieldOnTicket, FieldOnContact, FieldOnOrganisation, FieldOnFAQ}
}

// DynamicFieldType is what a dynamic field holds, and so how it is entered.
type DynamicFieldType string

const (
	// DynamicText is one line of text.
	DynamicText DynamicFieldType = "text"

	// DynamicTextarea is text of several lines.
	DynamicTextarea DynamicFieldType = "textarea"

	// DynamicSelection is one of the field's options.
	DynamicSelection DynamicFieldType = "selection"

	// DynamicMultiselect is any of the field's options, each once.
	DynamicMultiselect DynamicFieldType = "multiselect"

	// DynamicDate is a calendar day, kept as 2006-01-02.
	DynamicDate DynamicFieldType = "date"

	// DynamicDateTime is a moment, kept in UTC as RFC 3339.
	DynamicDateTime DynamicFieldType = "datetime"

	// DynamicCheckbox is yes or nothing, kept as "1".
	DynamicCheckbox DynamicFieldType = "checkbox"
)

// DynamicFieldTypes lists what a dynamic field can hold.
func DynamicFieldTypes() []DynamicFieldType {
	return []DynamicFieldType{
		DynamicText, DynamicTextarea, DynamicSelection, DynamicMultiselect, DynamicDate, DynamicDateTime, DynamicCheckbox,
	}
}

// FieldOption is one value a selection offers: the key it is kept under and
// the words it is shown with.
type FieldOption struct {
	Key   string
	Label string
}

// DynamicField is a field an installation adds to a kind of record - an asset
// tag on a ticket, a customer number on a contact - as help desks let their
// administrators do. Name is its identifier, which placeholders, filters and
// macros name it by, and so it is never changed once the field exists; Label
// is what a reader is shown. A field no longer offered is not given to a
// record anew and stays where a record has it, as a retired value does
// everywhere else, and a field holding values is retired rather than deleted.
type DynamicField struct {
	ID     uint
	Name   string
	Label  string
	Object FieldObject
	Type   DynamicFieldType

	// Options are what a selection offers, in their order.
	Options []FieldOption

	// MaxLength bounds a text's characters; 0 bounds it by MaxFieldValueLength.
	MaxLength int

	// Customer shows the field to the customer in the portal, beside what the
	// record says to them already.
	Customer bool

	// Comment is a note for whoever keeps the fields, and no part of a record.
	Comment string

	// Internal marks a field the installation ships because the code relies on
	// it - the planned start and end a ticket calendar reads - so it is never
	// deleted, as a shipped state is not. No request sets it.
	Internal bool

	Valid bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool
	Position      int
}

// The bounds a dynamic field is kept within: its name as an identifier, a
// value as its column, as many options and values as a person picks from, and
// a place in its forms that a database's integer holds.
const (
	MaxFieldNameLength  = 64
	MaxFieldValueLength = 4000
	MaxFieldOptions     = 200
	MaxFieldValues      = 50
	MaxFieldPosition    = 9999
)

// ValidFieldName says whether name can identify a dynamic field: letters and
// digits of ASCII, beginning with a letter, as a placeholder can name it.
func ValidFieldName(name string) bool {
	if name == "" || len(name) > MaxFieldNameLength {
		return false
	}

	for i, r := range name {
		letter := r < utf8.RuneSelf && unicode.IsLetter(r)
		digit := r >= '0' && r <= '9'

		if !letter && (i == 0 || !digit) {
			return false
		}
	}

	return true
}

// FieldValues are the values a text names one per line, as a macro's step
// writes several of a list: each trimmed, and an empty line none.
func FieldValues(text string) []string {
	values := make([]string, 0)

	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			values = append(values, line)
		}
	}

	return values
}

// Offers says whether key is one of the field's options.
func (f DynamicField) Offers(key string) bool {
	return slices.ContainsFunc(f.Options, func(option FieldOption) bool { return option.Key == key })
}

// Shown is a value as a reader is shown it: an option by its words, anything
// else as it is kept.
func (f DynamicField) Shown(value string) string {
	for _, option := range f.Options {
		if option.Key == value {
			return option.Label
		}
	}

	return value
}

// Normalized is what values become as the field keeps them, and whether the
// field can keep them at all: trimmed, a date and a moment in their one form,
// a selection among its options - or among what the record has already, so
// that an option taken off the field stays where it was chosen - and none for
// nothing, which clears the field.
func (f DynamicField) Normalized(values, current []string) ([]string, bool) {
	kept := make([]string, 0, len(values))

	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			kept = append(kept, value)
		}
	}

	if len(kept) == 0 {
		return []string{}, true
	}

	if f.Type != DynamicMultiselect && len(kept) > 1 {
		return nil, false
	}

	switch f.Type {
	case DynamicText, DynamicTextarea:
		return kept, f.textFits(kept[0])
	case DynamicSelection, DynamicMultiselect:
		return kept, f.chosenFits(kept, current)
	case DynamicDate:
		day, err := time.Parse(time.DateOnly, kept[0])

		return []string{day.Format(time.DateOnly)}, err == nil
	case DynamicDateTime:
		moment, err := time.Parse(time.RFC3339, kept[0])

		return []string{moment.UTC().Format(time.RFC3339)}, err == nil
	case DynamicCheckbox:
		return []string{"1"}, kept[0] == "1" || kept[0] == "true"
	}

	return nil, false
}

// textFits says whether a text is within the field's bound, and one line where
// the field is.
func (f DynamicField) textFits(text string) bool {
	bound := f.MaxLength
	if bound <= 0 || bound > MaxFieldValueLength {
		bound = MaxFieldValueLength
	}

	if utf8.RuneCountInString(text) > bound {
		return false
	}

	return f.Type == DynamicTextarea || !strings.ContainsAny(text, "\r\n")
}

// chosenFits says whether what was chosen is among the field's options or the
// record's values already, each once, and no more of them than a person picks.
func (f DynamicField) chosenFits(chosen, current []string) bool {
	if len(chosen) > MaxFieldValues {
		return false
	}

	for i, key := range chosen {
		if slices.Contains(chosen[:i], key) || (!f.Offers(key) && !slices.Contains(current, key)) {
			return false
		}
	}

	return true
}
