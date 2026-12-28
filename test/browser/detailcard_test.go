//go:build browser

package browser

import "testing"

// The changes' detail card waits under their list until something is opened in it:
// signed in, it does not stand open, adding a change opens it without offering to
// delete anything, and a change that exists, opened, offers to delete it to whoever
// may. It stood open from the first sign-in, empty and with a delete button, because
// the right it named showed it.
func TestADetailCardWaitsUntilSomethingIsOpenedInIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/changes', { title: 'Replace the VPN gateway' });`)
	p.showView("changes")

	if p.visible("#itsmchange-detail") {
		t.Error("the changes' detail card stands open before anything is opened in it")
	}

	p.run("add a change", p.click("#itsmchange-new"))
	p.waitShown("#itsmchange-detail")

	if p.visible("#itsmchange-delete") {
		t.Error("adding a change offers to delete a record that is not there")
	}

	p.pressRowOf("#table-itsmchange", "Replace the VPN gateway")
	p.waitShown("#itsmchange-delete")
}
