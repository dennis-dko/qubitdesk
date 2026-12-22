//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// The page says it is loaded once its newest reload has filled every screen,
// and an older one that ends in between says nothing.
//
// Every save reloads the screens, so a second save made while the first one's
// reload is on its way has two of them running. The first to end marked the
// page as loaded, with the rows the second save had changed still to be drawn:
// a team opened from its row then held what it had said before the save. The
// order is forced here, by holding the older reload on one of its last
// questions and the newer one on one of its first.
func TestAnOlderReloadDoesNotSayThePageIsLoaded(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var said struct {
		Meanwhile string `json:"meanwhile"`
		After     string `json:"after"`
	}

	p.run("end an older reload while a newer one is on its way", chromedp.Evaluate(`(async () => {
		const real = window.fetch;
		const awaited = [];
		const holdTheNext = (path) => new Promise((asked) => { awaited.push({ path, asked }); });

		window.fetch = async (url, options) => {
			const at = awaited.findIndex((one) => String(url).includes(one.path));
			if (at >= 0) {
				const [one] = awaited.splice(at, 1);
				await new Promise((letGo) => { one.asked(letGo); });
			}

			return real(url, options);
		};

		const late = holdTheNext('/api/v1/me/tokens');
		const older = refreshAll();
		const endTheOlder = await late;

		const early = holdTheNext('/api/v1/queues');
		const newer = refreshAll();
		const endTheNewer = await early;

		endTheOlder();
		await older;
		const meanwhile = document.documentElement.dataset.loaded;

		endTheNewer();
		await newer;
		window.fetch = real;

		return { meanwhile, after: document.documentElement.dataset.loaded };
	})()`, &said, awaitPromise))

	if said.Meanwhile != "no" {
		t.Errorf("with the newest reload still on its way the page said loaded = %q, want no", said.Meanwhile)
	}

	if said.After != "yes" {
		t.Errorf("once the newest reload had ended the page said loaded = %q, want yes", said.After)
	}
}
