package rest

import (
	"regexp"
	"slices"
	"testing"
)

// TestTheAssetListsAddressTakesWhateverTheListingIsAskedFor holds what the page
// takes out of the assets' address to what their listing reads, as the ticket
// list's is held to its own: a parameter added to the listing alone would be lost
// with every reload.
func TestTheAssetListsAddressTakesWhateverTheListingIsAskedFor(t *testing.T) {
	read := askedOfAListing(t, func(param func(string) string) error {
		if _, err := itemsAskedFor(param); err != nil {
			return err
		}

		_, err := itemSortAskedFor(param)

		return err
	})

	takes := regexp.MustCompile(`takes: \[(.*?)\],`).FindStringSubmatch(pageAsset(t, "assetlist.js"))
	if takes == nil {
		t.Fatal("what the asset list takes out of its address is no longer where this test reads it")
	}

	var taken []string
	for _, name := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(takes[1], -1) {
		taken = append(taken, name[1])
	}

	if taken := namesOnce(taken); !slices.Equal(read, taken) {
		t.Errorf("the listing of assets is asked for %v, and its address on the page takes %v", read, taken)
	}
}
