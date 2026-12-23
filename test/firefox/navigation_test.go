//go:build firefox

package firefox

import (
	"testing"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// What is asked after going to a page is asked of that page, although the one being left
// writes its own address on the way out: Firefox takes that for the arrival, and a case
// went on with the page it had just left.
func TestAPageGoneToIsTheOneAskedNext(t *testing.T) {
	app := harness.Start(t)
	b := openBrowser(t)

	b.goTo(app.BaseURL())
	b.eval(`(() => {
		addEventListener('beforeunload', () => history.replaceState(null, '', '#left'));
		return true;
	})()`)
	b.goTo(app.BaseURL() + "/api-docs")

	if at, _ := b.eval(`location.pathname`).(string); at != "/api-docs" {
		t.Errorf("having gone to /api-docs, the page asked is the one at %q", at)
	}
}
