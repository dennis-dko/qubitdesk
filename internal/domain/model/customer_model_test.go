package model

import "testing"

func TestAnAddressIsGivenTheOrganisationItsDomainNames(t *testing.T) {
	owners := map[string]uint{
		"example.com":        1,
		"*.example.com":      2,
		"*.dept.example.com": 3,
		"shop.example.com":   4,
	}

	for address, want := range map[string]uint{
		"ann@example.com":              1,
		"ann@EXAMPLE.com":              1,
		"bob@mail.example.com":         2,
		"cy@shop.example.com":          4,
		"di@team.dept.example.com":     3,
		"ed@a.b.dept.example.com":      3,
		"fay@dept.example.com":         2,
		"gus@example.org":              0,
		"hal@notexample.com":           0,
		"no address":                   0,
		"ivy@com":                      0,
		"jo@xn--mller-kva.example.com": 2,
	} {
		got, found := OrganisationOfDomain(owners, DomainOf(address))
		if got != want || found != (want != 0) {
			t.Errorf("%s: got organisation %d (found %v), want %d", address, got, found, want)
		}
	}
}

// A name given whole is divided at its last space; one without a space is a
// last name alone, and a run of spaces goes.
func TestANameGivenWholeIsDividedAtItsLastSpace(t *testing.T) {
	for whole, want := range map[string][2]string{
		"Ada King Lovelace":    {"Ada King", "Lovelace"},
		"Grace Hopper":         {"Grace", "Hopper"},
		"  Grace \t  Hopper  ": {"Grace", "Hopper"},
		"Madonna":              {"", "Madonna"},
		"jana@example.com":     {"", "jana@example.com"},
		"":                     {"", ""},
	} {
		if first, last := SplitName(whole); first != want[0] || last != want[1] {
			t.Errorf("%q divides into %q and %q, want %q and %q", whole, first, last, want[0], want[1])
		}
	}

	var contact Contact

	contact.Rename("  Ada   King Lovelace ")

	if contact.FirstName != "Ada King" || contact.LastName != "Lovelace" || contact.Name != "Ada King Lovelace" {
		t.Errorf("renamed, the contact is %q, %q and %q", contact.FirstName, contact.LastName, contact.Name)
	}
}
