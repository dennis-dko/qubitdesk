//go:build browser

package browser

import "testing"

// Whoever types into a choice of a customer types a name, so those called so are offered before those
// found by the rest of what they say - which the lists of the customers do not do, that go by the name
// whatever is looked for.
func TestAChoiceOfACustomerOffersWhoeverIsCalledSoFirst(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`await send('/contacts', { name: 'Tom Abel', note: 'Covers for Zander' });
		await send('/contacts', { name: 'Ann Zander' });
		await send('/organisations', { name: 'Abel & Sons', city: 'Zander' });
		await send('/organisations', { name: 'Zander Ltd' });`)

	offers := func(choice, want string) {
		t.Helper()

		p.waitEvaluates("what "+choice+" offers",
			`[...document.querySelector(`+jsString(choice)+`).options].map((option) => option.textContent).join(', ')`, want)
	}

	p.beginATicket()
	p.searchFor(`#form-ticket [name="contactSearch"]`, "zander")
	offers(`#form-ticket [name="contactId"]`, "nobody, Ann Zander, Tom Abel")
	p.searchFor(`#form-ticket [name="organisationSearch"]`, "zander")
	offers(`#form-ticket [name="organisationId"]`, "nobody, Zander Ltd, Abel & Sons")

	p.beginAnAsset("Computer")
	p.searchFor(`#form-asset [data-key="OwnerContact"] input[type="search"]`, "zander")
	offers(`#form-asset [data-key="OwnerContact"] select`, "–, Ann Zander, Tom Abel")
}
