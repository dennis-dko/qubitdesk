package rest

import (
	"regexp"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
)

// TestTheAssetListsAddressTakesWhateverTheListingIsAskedFor holds what the page
// takes out of the assets' address to what their listing reads, as the ticket
// list's is held to its own: a parameter added to the listing alone would be lost
// with every reload.
func TestTheAssetListsAddressTakesWhateverTheListingIsAskedFor(t *testing.T) {
	theAddressTakes(t, "assetlist.js", func(param func(string) string) error {
		if _, err := itemsAskedFor(param); err != nil {
			return err
		}

		_, err := itemSortAskedFor(param)

		return err
	})
}

// TestTheFAQListsAddressTakesWhateverTheListingIsAskedFor holds the address of the
// knowledge base's articles to their listing in the same way.
func TestTheFAQListsAddressTakesWhateverTheListingIsAskedFor(t *testing.T) {
	theAddressTakes(t, "faqlist.js", func(param func(string) string) error {
		_, err := articlePageAskedFor(param)

		return err
	})
}

// TestTheChangeListsAddressTakesWhateverTheListingIsAskedFor holds the address of the
// changes to their listing in the same way.
func TestTheChangeListsAddressTakesWhateverTheListingIsAskedFor(t *testing.T) {
	theAddressTakes(t, "changelist.js", func(param func(string) string) error {
		_, err := changePageAskedFor(param, &service.Principal{})

		return err
	})
}

// theAddressTakes holds what the list a script makes takes out of its address to
// what its listing reads.
func theAddressTakes(t *testing.T, script string, listing func(param func(string) string) error) {
	t.Helper()

	takes := regexp.MustCompile(`takes: \[(.*?)\],`).FindStringSubmatch(pageAsset(t, script))
	if takes == nil {
		t.Fatalf("what the list in %s takes out of its address is no longer where this test reads it", script)
	}

	var taken []string
	for _, name := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(takes[1], -1) {
		taken = append(taken, name[1])
	}

	if read, taken := askedOfAListing(t, listing), namesOnce(taken); !slices.Equal(read, taken) {
		t.Errorf("a listing is asked for %v, and the address of its list in %s takes %v", read, script, taken)
	}
}
