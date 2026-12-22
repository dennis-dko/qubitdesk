package model

// Validity is whether an entry is offered for new use, in the three states the
// help desk QubitDesk follows keeps: valid; invalid, withdrawn for good; and
// invalid for a while, withdrawn as well and expected back. The two invalid
// states are offered nowhere alike - nothing new chooses either, and what has
// one already keeps it - so every rule asks the entry's Valid; the difference
// is for whoever reads the entry and wonders whether it is coming back.
//
// An entry keeps it in two columns, valid and invalid_for_now, the second
// meaningless while the first is true: every query asking what is offered goes
// on asking valid alone.
type Validity string

// The three validities.
const (
	ValidityValid         Validity = "valid"
	ValidityInvalid       Validity = "invalid"
	ValidityInvalidForNow Validity = "invalid-temporarily"
)

// ValidityOf is the validity an entry's two columns say.
func ValidityOf(valid, invalidForNow bool) Validity {
	switch {
	case valid:
		return ValidityValid
	case invalidForNow:
		return ValidityInvalidForNow
	default:
		return ValidityInvalid
	}
}

// Known reports whether v is one of the three.
func (v Validity) Known() bool {
	return v == ValidityValid || v == ValidityInvalid || v == ValidityInvalidForNow
}

// Columns is what v keeps in an entry's two columns.
func (v Validity) Columns() (valid, invalidForNow bool) {
	return v == ValidityValid, v == ValidityInvalidForNow
}
