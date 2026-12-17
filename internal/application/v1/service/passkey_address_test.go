package service

import (
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A passkey ceremony asked for over an address rather than a name is refused by
// name, and passkeys are not offered there.
//
// A browser will not make or use a passkey for an IP address, and the WebAuthn
// library refuses to be configured with one; that refusal reached the caller as
// an internal error, and the log as one at ERROR, for a condition the server
// knows and says itself when asked whether passkeys are on offer. The bracketed
// form is the one the relying party carries for an IPv6 address with a port.
func TestAPasskeyOverAnAddressIsRefusedByName(t *testing.T) {
	passkeys := NewPasskeyService(nil, nil)

	for _, rp := range []RelyingParty{
		{ID: "192.0.2.10", Origin: "https://192.0.2.10:8443"},
		{ID: "[2001:db8::1]:8443", Origin: "https://[2001:db8::1]:8443"},
	} {
		if passkeys.Available(rp) {
			t.Errorf("passkeys are offered over %s, where no browser will use one", rp.ID)
		}

		_, _, err := passkeys.BeginLogin(rp)

		detail, coded := apperror.Detail(err)
		if !coded || detail.Code != "passkeyNeedsAName" || detail.Kind != apperror.KindConflict {
			t.Errorf("starting a passkey sign-in over %s answered %v, want the conflict passkeyNeedsAName",
				rp.ID, err)
		}
	}

	if _, _, err := passkeys.BeginLogin(RelyingParty{ID: "localhost", Origin: "http://localhost:8080"}); err != nil {
		t.Errorf("starting a passkey sign-in on localhost was refused: %v", err)
	}
}
