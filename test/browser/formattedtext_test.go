//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
	"github.com/dennis-dko/qubitdesk/test/markuptest"
)

// What somebody pastes is read by the page before the server ever sees it, by the
// server's rules: what the page makes of each of these is, to the server, the
// text it would have made of it itself. Otherwise a text looks one way in the
// editor and another once it is saved.
func TestThePageReadsMarkupAsTheServerDoes(t *testing.T) {
	t.Parallel()

	p := open(t)
	quietBefore := len(p.complaints())

	markuptest.PageReads(t, p.evalJSON, func(markup string) markuptest.Document { return richtext.Parse(markup) })

	// Reading a style attribute is no use of it, which the page's own policy
	// would refuse, a line in the console for each.
	if said := p.complaints()[quietBefore:]; len(said) > 0 {
		t.Errorf("reading made the browser complain:\n%s", strings.Join(said, "\n"))
	}
}
