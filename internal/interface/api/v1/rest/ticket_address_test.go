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
	var read []string

	if _, err := listingFilter(func(name string) string {
		read = append(read, name)

		return ""
	}, &service.Principal{}); err != nil {
		t.Fatalf("a listing asked for nothing is refused: %v", err)
	}

	read = slices.DeleteFunc(read, func(name string) bool { return name == "limit" || name == "page" })

	asset := func(name string) string {
		content, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "asset", name))
		if err != nil {
			t.Fatal(err)
		}

		return string(content)
	}

	_, search, _ := strings.Cut(asset("index.html"), `id="form-ticket-filter"`)
	search, _, _ = strings.Cut(search, "</form>")

	var taken []string
	for _, field := range regexp.MustCompile(`name="(\w+)"`).FindAllStringSubmatch(search, -1) {
		taken = append(taken, field[1])
	}

	beside := regexp.MustCompile(`const ASKED_WITHOUT_A_FIELD = \[(.*?)\];`).FindStringSubmatch(asset("ticketlist.js"))
	if len(taken) == 0 || beside == nil {
		t.Fatal("the fields of the ticket search, or what the list is asked for without one, are no longer where this test reads them")
	}

	for _, name := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(beside[1], -1) {
		taken = append(taken, name[1])
	}

	slices.Sort(read)
	slices.Sort(taken)

	if read, taken := slices.Compact(read), slices.Compact(taken); !slices.Equal(read, taken) {
		t.Errorf("the listing is asked for %v, and its address on the page takes %v", read, taken)
	}
}
