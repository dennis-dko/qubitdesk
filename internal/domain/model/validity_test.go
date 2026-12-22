package model

import "testing"

// An entry's validity is one of three, kept in two columns: valid, invalid,
// and invalid for a while, which is withdrawn as invalid is.
func TestAValidityIsOneOfThreeKeptInTwoColumns(t *testing.T) {
	for _, each := range []struct {
		validity       Validity
		valid, current bool
	}{
		{ValidityValid, true, false},
		{ValidityInvalid, false, false},
		{ValidityInvalidForNow, false, true},
	} {
		if !each.validity.Known() {
			t.Errorf("%q is not known", each.validity)
		}

		if valid, forNow := each.validity.Columns(); valid != each.valid || forNow != each.current {
			t.Errorf("%q keeps %v and %v", each.validity, valid, forNow)
		}

		if back := ValidityOf(each.valid, each.current); back != each.validity {
			t.Errorf("the columns of %q read back as %q", each.validity, back)
		}
	}

	if ValidityOf(true, true) != ValidityValid {
		t.Error("a valid entry marked invalid for now reads as anything but valid")
	}

	if Validity("paused").Known() {
		t.Error("a fourth validity is known")
	}
}
