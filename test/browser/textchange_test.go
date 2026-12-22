//go:build browser

package browser

import (
	"testing"

	"github.com/dennis-dko/qubitdesk/test/markuptest"
)

// Every change the editor makes to a text is made by the page's own code, and this
// is what each of them does, the selection included: a list that forgot where the
// cursor stood is a list somebody types into the wrong end of.
func TestATextIsChangedAsItsEditorSays(t *testing.T) {
	t.Parallel()

	markuptest.PageChanges(t, open(t).evalJSON)
}
