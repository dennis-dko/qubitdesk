//go:build browser

package browser

import "testing"

// A detail card waits under its list until something is opened in it: signed
// in, neither the assets' card nor the changes' stands open, adding opens one
// without offering to delete anything, and a change that exists, opened, offers
// to delete it to whoever may. Both cards stood open from the first sign-in,
// empty and with a delete button, because the right they named showed them.
func TestADetailCardWaitsUntilSomethingIsOpenedInIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/changes', { title: 'Replace the VPN gateway' });`)

	for _, screen := range []struct{ view, card, add, remove string }{
		{"assets", "#configitem-detail", "#configitem-new", "#configitem-delete"},
		{"changes", "#itsmchange-detail", "#itsmchange-new", "#itsmchange-delete"},
	} {
		p.showView(screen.view)

		if p.visible(screen.card) {
			t.Errorf("%s stands open on %s before anything is opened in it", screen.card, screen.view)
		}

		p.run("add one on "+screen.view, p.click(screen.add))
		p.waitShown(screen.card)

		if p.visible(screen.remove) {
			t.Errorf("adding on %s offers to delete a record that is not there", screen.view)
		}
	}

	p.pressRowOf("#table-itsmchange", "Replace the VPN gateway")
	p.waitShown("#itsmchange-delete")
}
