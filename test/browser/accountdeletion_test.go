//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// TestDeletingAnAccountAsksFirst holds the deletion of an account to the question
// every other deletion asks. An account owning no unfinished ticket went on the
// first press, though deleting it erases it for good - its tokens, its passkeys,
// the queues it follows, and its name on everything it wrote - where taking it
// out of use keeps somebody out and can be undone, which the question says. An
// account owning tickets is asked about once more, with how many, as before.
func TestDeletingAnAccountAsksFirst(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const queue = (await api('/queues')).items[0];
		await api('/users', { method: 'POST', body: JSON.stringify({
			name: 'Dora Idle', email: 'dora@example.com', role: 'Ticket Agent', password: 'dora-password-1' }) });
		const otto = await api('/users', { method: 'POST', body: JSON.stringify({
			name: 'Otto Owner', email: 'otto@example.com', role: 'Ticket Agent', password: 'otto-password-1' }) });
		await api('/tickets', { method: 'POST', body: JSON.stringify(
			{ title: 'Printer', queueId: queue.id, body: 'It jams.', ownerId: otto.id }) });
		await refreshAll();
		return true;
	})()`, &made)

	p.run("open the accounts", p.openScreen("users"),
		chromedp.WaitVisible("#table-users", chromedp.ByID))
	p.waitForText("#table-users tbody", "otto@example.com")

	// What a press on an account's delete leads to: a question, or the account
	// gone - bounded, so that neither arriving is a failure rather than a hang.
	pressDelete := func(email string) string {
		var outcome string

		p.awaitJSON(`(() => {
			const row = (email) => [...document.querySelectorAll('#table-users tbody tr')]
				.find((tr) => tr.textContent.includes(email));
			row('`+email+`').querySelector('button.danger').click();

			return new Promise((done) => {
				const until = Date.now() + 20000;
				const look = () => {
					if (document.querySelector('.confirm-overlay')) return done('asked');
					if (!row('`+email+`')) return done('deleted');
					if (Date.now() > until) return done('nothing');
					setTimeout(look, 100);
				};
				look();
			});
		})()`, &outcome)

		return outcome
	}

	if got := pressDelete("dora@example.com"); got != "asked" {
		t.Fatalf("pressing delete on an account owning nothing ended in %q rather than a question", got)
	}

	if question := p.text(".confirm-card"); !strings.Contains(question, "Dora Idle") ||
		!strings.Contains(question, "out of use") {
		t.Errorf("the question neither names the account nor offers taking it out of use instead:\n%s", question)
	}

	p.run("cancel", p.click(`.confirm-actions button.secondary`))
	p.waitGone(".confirm-overlay")

	if !strings.Contains(p.text("#table-users tbody"), "dora@example.com") {
		t.Fatal("cancelling the question deleted the account anyway")
	}

	pressDelete("dora@example.com")
	p.run("confirm", p.click(`.confirm-actions button.danger`))
	p.waitGone(".confirm-overlay")
	p.waitEvaluates("the account gone",
		`String([...document.querySelectorAll('#table-users tbody tr')].some((tr) => tr.textContent.includes('dora@example.com')))`,
		"false")

	// The account owning a ticket: the same question, then the count.
	if got := pressDelete("otto@example.com"); got != "asked" {
		t.Fatalf("pressing delete on an account owning a ticket ended in %q rather than a question", got)
	}

	p.run("confirm", p.click(`.confirm-actions button.danger`))
	p.waitEvaluates("the second question",
		`String(document.querySelector('.confirm-card')?.textContent.includes('without an owner') ?? false)`,
		"true")

	p.run("confirm again", p.click(`.confirm-actions button.danger`))
	p.waitGone(".confirm-overlay")
	p.waitEvaluates("the owner gone",
		`String([...document.querySelectorAll('#table-users tbody tr')].some((tr) => tr.textContent.includes('otto@example.com')))`,
		"false")
}
