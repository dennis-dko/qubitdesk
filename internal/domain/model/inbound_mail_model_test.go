package model

import (
	"net/mail"
	"testing"
)

// An address is kept as somebody reads it - a name in its own letters, quoted
// only where a header has to quote it - and parses back as the same address,
// which is what an answer to it will be addressed with.
func TestAnAddressIsWrittenAsItReads(t *testing.T) {
	for _, tc := range []struct {
		address MailAddress
		want    string
	}{
		{MailAddress{Address: "carl@example.com"}, "carl@example.com"},
		{MailAddress{Name: "Carl Customer", Address: "carl@example.com"}, "Carl Customer <carl@example.com>"},
		{MailAddress{Name: "Jörg Müller", Address: "joerg@example.com"}, "Jörg Müller <joerg@example.com>"},
		{MailAddress{Name: "Doe, John", Address: "john@example.com"}, `"Doe, John" <john@example.com>`},
		{MailAddress{Name: "John Q. Public", Address: "john@example.com"}, `"John Q. Public" <john@example.com>`},
		{MailAddress{Name: `Say "hi" \ bye`, Address: "say@example.com"}, `"Say \"hi\" \\ bye" <say@example.com>`},
	} {
		got := tc.address.String()
		if got != tc.want {
			t.Errorf("%q at %s is written %s, want %s", tc.address.Name, tc.address.Address, got, tc.want)
		}

		back, err := mail.ParseAddress(got)
		if err != nil {
			t.Errorf("%s does not parse back: %v", got, err)
		} else if back.Name != tc.address.Name || back.Address != tc.address.Address {
			t.Errorf("%s parses back as %q at %s", got, back.Name, back.Address)
		}
	}

	folded := MailAddress{Name: "Carl\r\nCustomer", Address: "carl@example.com"}.String()
	if back, err := mail.ParseAddress(folded); err != nil || back.Name != "Carl Customer" {
		t.Errorf("a name with a line break is written %q, which parses back as %+v (%v)", folded, back, err)
	}

	if none := (MailAddress{}).String(); none != "" {
		t.Errorf("a message that names no sender is written as from %q", none)
	}
}
