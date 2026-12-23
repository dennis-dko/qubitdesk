package rest

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
)

// TestTheTicketListsAddressTakesWhateverTheListingIsAskedFor holds what the page
// takes out of the ticket list's address to what the listing reads: the fields of
// its search and what it names beside them are every parameter but the page and its
// size, which are where somebody was rather than what they looked for. The page
// leaves a name it does not know out of an address, one it wrote itself included,
// and a parameter added to the listing alone would be lost with every reload.
func TestTheTicketListsAddressTakesWhateverTheListingIsAskedFor(t *testing.T) {
	read := askedOfAListing(t, func(param func(string) string) error {
		_, err := listingFilter(param, &service.Principal{})

		return err
	})

	_, search, _ := strings.Cut(pageAsset(t, "index.html"), `id="form-ticket-filter"`)
	search, _, _ = strings.Cut(search, "</form>")

	var taken []string
	for _, field := range regexp.MustCompile(`name="(\w+)"`).FindAllStringSubmatch(search, -1) {
		taken = append(taken, field[1])
	}

	beside := regexp.MustCompile(`const ASKED_WITHOUT_A_FIELD = \[(.*?)\];`).FindStringSubmatch(pageAsset(t, "ticketlist.js"))
	if len(taken) == 0 || beside == nil {
		t.Fatal("the fields of the ticket search, or what the list is asked for without one, are no longer where this test reads them")
	}

	for _, name := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(beside[1], -1) {
		taken = append(taken, name[1])
	}

	if taken := namesOnce(taken); !slices.Equal(read, taken) {
		t.Errorf("the listing is asked for %v, and its address on the page takes %v", read, taken)
	}
}

// TestTheCustomersListsAddressTakesWhateverTheirListingIsAskedFor holds the
// portal's address to the customers' listing in the same way: what the page reads
// out of the address is every parameter but the page and its size.
func TestTheCustomersListsAddressTakesWhateverTheirListingIsAskedFor(t *testing.T) {
	read := askedOfAListing(t, func(param func(string) string) error {
		_, err := portalListFilter(param)

		return err
	})

	_, shown, _ := strings.Cut(pageAsset(t, "portal.js"), "async function showPortalAt(")
	shown, _, _ = strings.Cut(shown, "\n}")

	var taken []string
	for _, name := range regexp.MustCompile(`asked\.get\('(\w+)'\)`).FindAllStringSubmatch(shown, -1) {
		taken = append(taken, name[1])
	}

	if len(taken) == 0 {
		t.Fatal("what the portal's list is asked for by its address is no longer where this test reads it")
	}

	if taken := namesOnce(taken); !slices.Equal(read, taken) {
		t.Errorf("a customer's listing is asked for %v, and its address on the page takes %v", read, taken)
	}
}

// askedOfAListing is every parameter a listing reads, but the page and its size.
func askedOfAListing(t *testing.T, filter func(param func(string) string) error) []string {
	t.Helper()

	var read []string

	if err := filter(func(name string) string {
		read = append(read, name)

		return ""
	}); err != nil {
		t.Fatalf("a listing asked for nothing is refused: %v", err)
	}

	return namesOnce(slices.DeleteFunc(read, func(name string) bool { return name == "limit" || name == "page" }))
}

// pageAsset is one of the files the page is made of.
func pageAsset(t *testing.T, name string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "asset", name))
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

// namesOnce is names in order, each once.
func namesOnce(names []string) []string {
	slices.Sort(names)

	return slices.Compact(names)
}
