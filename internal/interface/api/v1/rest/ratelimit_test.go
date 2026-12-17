package rest_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/interface/api/v1/rest"
)

// limited drives count sign-in attempts through the limiter and reports how
// many were refused.
//
// The path is /auth/login because that is one of the few the limiter guards at
// all; anything else is waved through and would prove nothing.
func limited(t *testing.T, handler http.Handler, count int, remoteAddr string, forwarded func(int) string) int {
	t.Helper()

	refused := 0

	for i := range count {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		r.RemoteAddr = remoteAddr

		if forwarded != nil {
			r.Header.Set("X-Forwarded-For", forwarded(i))
		}

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)

		if w.Code == http.StatusTooManyRequests {
			refused++
		}
	}

	return refused
}

// passes is a handler that records nothing and answers 200.
func passes() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

// The regression this file exists for.
//
// X-Forwarded-For was believed whoever sent it, so a caller inventing a fresh
// one per attempt was given a fresh budget per attempt and never met the limit
// at all. That is the whole of the brute-force defence on signing in: there is
// no account lockout behind it.
func TestAForgedForwardedHeaderDoesNotBuyAFreshBudget(t *testing.T) {
	t.Parallel()

	limiter := rest.NewRateLimiter(3, time.Minute).Middleware()(passes())

	// Ten attempts from one address off the network, each naming a different
	// client. Only the connection they arrived on is worth believing.
	refused := limited(t, limiter, 10, "203.0.113.9:5555", func(i int) string {
		return "198.51.100." + strconv.Itoa(i)
	})

	if refused != 7 {
		t.Errorf("a forged X-Forwarded-For bought %d extra attempts past the limit of 3: "+
			"want 7 of 10 refused, got %d", 7-refused, refused)
	}
}

// The other half of the same rule: a proxy this process actually put in front
// of itself has to keep working.
//
// The built-in HTTPS front end dials the plain port over loopback, so a request
// from loopback carrying X-Forwarded-For is the one case where the header is
// the only way to tell two clients apart.
func TestTheForwardedAddressIsBelievedFromTheFrontEnd(t *testing.T) {
	t.Parallel()

	limiter := rest.NewRateLimiter(3, time.Minute).Middleware()(passes())

	refused := limited(t, limiter, 10, "127.0.0.1:5555", func(i int) string {
		return "198.51.100." + strconv.Itoa(i)
	})

	if refused != 0 {
		t.Errorf("ten different clients behind the front end share one budget: "+
			"want none refused, got %d", refused)
	}
}

// And a proxy somewhere else on the network, which is what a container
// deployment looks like: believed once the operator has said where it is.
func TestATrustedProxyIsBelieved(t *testing.T) {
	t.Parallel()

	limiter := rest.NewRateLimiter(3, time.Minute).
		WithTrustedProxies([]string{"10.0.0.0/8"}).
		Middleware()(passes())

	refused := limited(t, limiter, 10, "10.1.2.3:5555", func(i int) string {
		return "198.51.100." + strconv.Itoa(i)
	})

	if refused != 0 {
		t.Errorf("a configured proxy was not believed: want none refused, got %d", refused)
	}
}

// Naming a proxy does not make every other address trustworthy.
func TestNamingAProxyDoesNotBelieveEverybodyElse(t *testing.T) {
	t.Parallel()

	limiter := rest.NewRateLimiter(3, time.Minute).
		WithTrustedProxies([]string{"10.0.0.0/8"}).
		Middleware()(passes())

	refused := limited(t, limiter, 10, "203.0.113.9:5555", func(i int) string {
		return "198.51.100." + strconv.Itoa(i)
	})

	if refused != 7 {
		t.Errorf("an address outside the trusted range was believed: want 7 refused, got %d", refused)
	}
}

// Without any header the connection is all there is, and one client still gets
// one budget.
func TestWithoutAForwardedHeaderTheConnectionIsTheClient(t *testing.T) {
	t.Parallel()

	limiter := rest.NewRateLimiter(3, time.Minute).Middleware()(passes())

	if refused := limited(t, limiter, 10, "203.0.113.9:5555", nil); refused != 7 {
		t.Errorf("want 7 of 10 refused, got %d", refused)
	}
}

// The ticket sign-in is limited as the password one is, since a second factor is
// guessed through either. Asking whether it is on offer is not: every sign-in
// screen asks, and a budget spent on that is one a person no longer has.
func TestATicketSignInIsLimitedAndAskingAboutOneIsNot(t *testing.T) {
	t.Parallel()

	limiter := rest.NewRateLimiter(3, time.Minute).Middleware()(passes())

	refused := func(method string) int {
		count := 0

		for range 10 {
			r := httptest.NewRequest(method, "/api/v1/auth/kerberos", nil)
			r.RemoteAddr = "192.0.2.10:4000"

			w := httptest.NewRecorder()
			limiter.ServeHTTP(w, r)

			if w.Code == http.StatusTooManyRequests {
				count++
			}
		}

		return count
	}

	if n := refused(http.MethodGet); n != 0 {
		t.Errorf("asking whether a ticket sign-in is on offer was refused %d times in 10", n)
	}

	if n := refused(http.MethodPost); n != 7 {
		t.Errorf("10 ticket sign-ins against a limit of 3 were refused %d times, want 7", n)
	}
}

// Starting a passkey sign-in asks for nothing and leaves a challenge behind for
// minutes, so it is counted; finishing one is not, because a ceremony begun
// within the budget must not be refused halfway, and asking whether passkeys are
// on offer is what every sign-in screen does.
func TestStartingAPasskeySignInIsLimitedAndFinishingOneIsNot(t *testing.T) {
	t.Parallel()

	refused := func(method, path string) int {
		limiter := rest.NewRateLimiter(3, time.Minute).Middleware()(passes())
		count := 0

		for range 10 {
			r := httptest.NewRequest(method, path, nil)
			r.RemoteAddr = "192.0.2.11:4000"

			w := httptest.NewRecorder()
			limiter.ServeHTTP(w, r)

			if w.Code == http.StatusTooManyRequests {
				count++
			}
		}

		return count
	}

	if n := refused(http.MethodPost, "/api/v1/auth/passkey/login"); n != 7 {
		t.Errorf("10 passkey sign-ins started against a limit of 3 were refused %d times, want 7", n)
	}

	if n := refused(http.MethodPut, "/api/v1/auth/passkey/login"); n != 0 {
		t.Errorf("finishing a passkey sign-in was refused %d times in 10", n)
	}

	if n := refused(http.MethodGet, "/api/v1/auth/passkey"); n != 0 {
		t.Errorf("asking whether passkeys are on offer was refused %d times in 10", n)
	}
}

// Starting a sign-in through a provider is counted, for the passkey start's
// reason: it asks for nothing and leaves a round behind for ten minutes, holding
// the address the browser named, so without a budget one client could start them
// faster than they expire and fill the memory with them. Finishing one is not
// counted, so a round begun within the budget is not refused halfway, and asking
// whether a provider is on offer is what every sign-in screen does.
func TestStartingAProviderSignInIsLimitedAndFinishingOneIsNot(t *testing.T) {
	t.Parallel()

	refused := func(method, path string) int {
		limiter := rest.NewRateLimiter(3, time.Minute).Middleware()(passes())
		count := 0

		for range 10 {
			r := httptest.NewRequest(method, path, nil)
			r.RemoteAddr = "192.0.2.12:4000"

			w := httptest.NewRecorder()
			limiter.ServeHTTP(w, r)

			if w.Code == http.StatusTooManyRequests {
				count++
			}
		}

		return count
	}

	if n := refused(http.MethodPost, "/api/v1/auth/openid"); n != 7 {
		t.Errorf("10 provider sign-ins started against a limit of 3 were refused %d times, want 7", n)
	}

	if n := refused(http.MethodPost, "/api/v1/auth/openid/finish"); n != 0 {
		t.Errorf("finishing a provider sign-in was refused %d times in 10", n)
	}

	if n := refused(http.MethodGet, "/api/v1/auth/openid"); n != 0 {
		t.Errorf("asking whether a provider is on offer was refused %d times in 10", n)
	}
}

// Every address in one IPv6 network of a /64 is one client, as an IPv4 address
// is. That is what one connection is given - a household, a server, a phone's
// tethering - and its owner can send from any of its addresses without forging
// anything, so keyed on the whole address a caller had a fresh budget for every
// attempt, which is the failure the forwarded header's rule above was written to
// end. Another network is still another client.
func TestAnotherAddressInTheSameNetworkBuysNoFreshBudget(t *testing.T) {
	t.Parallel()

	limiter := rest.NewRateLimiter(3, time.Minute).Middleware()(passes())

	refused := 0

	for i := range 10 {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		r.RemoteAddr = "[2001:db8:1:2::" + strconv.FormatInt(int64(i+1), 16) + "]:4000"

		w := httptest.NewRecorder()
		limiter.ServeHTTP(w, r)

		if w.Code == http.StatusTooManyRequests {
			refused++
		}
	}

	if refused != 7 {
		t.Errorf("ten addresses of one /64 against a limit of 3: want 7 refused, got %d", refused)
	}

	if n := limited(t, limiter, 1, "[2001:db8:1:3::1]:4000", nil); n != 0 {
		t.Error("an address in another /64 was refused for the first network's attempts")
	}

	// Through a proxy the same, since the address it names is the client's.
	proxied := rest.NewRateLimiter(3, time.Minute).
		WithTrustedProxies([]string{"10.0.0.0/8"}).
		Middleware()(passes())

	if n := limited(t, proxied, 10, "10.1.2.3:5555", func(i int) string {
		return "2001:db8:1:2::" + strconv.FormatInt(int64(i+1), 16)
	}); n != 7 {
		t.Errorf("ten addresses of one /64 named by a trusted proxy: want 7 refused, got %d", n)
	}

	// And an IPv4 client written as an IPv6 address is still its own client:
	// gathered by the first 64 bits, every one of them would share one budget.
	mapped := rest.NewRateLimiter(3, time.Minute).Middleware()(passes())

	for i := range 10 {
		if n := limited(t, mapped, 1, "[::ffff:192.0.2."+strconv.Itoa(i+1)+"]:4000", nil); n != 0 {
			t.Fatalf("IPv4 client %d of 10, written as IPv6, was refused for the others' attempts", i+1)
		}
	}
}
