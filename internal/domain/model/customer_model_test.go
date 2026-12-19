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
