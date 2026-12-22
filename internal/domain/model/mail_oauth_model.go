package model

import "time"

// MailOAuthProfile is how the installation signs in to a mail provider that
// takes no password - Microsoft 365, Google - through OAuth 2: the provider's
// two addresses, the application the installation is registered as there, what
// it asks for, and, once somebody has signed in at the provider through it, the
// refresh token it gets its access with from then on.
//
// ClientSecret and RefreshToken are stored sealed where the installation has a
// key, as a mailbox's password is, and never handed out: the first is typed by
// whoever registers the application, the second comes from the provider.
type MailOAuthProfile struct {
	ID           uint
	Name         string
	AuthURL      string
	TokenURL     string
	ClientID     string
	ClientSecret string

	// Scope is what the installation asks the provider for, separated by
	// spaces as OAuth 2 writes it - reading mail and sending it, and
	// offline_access, without which no refresh token comes back.
	Scope string

	// PKCE sends a code challenge with the sign-in, as a provider expecting a
	// public client asks for and every other allows.
	PKCE bool

	Valid bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool

	RefreshToken string
	AuthorizedAt *time.Time
}

// Authorized reports whether somebody has signed in at the provider through
// the profile, so that the installation can get access with it.
func (p *MailOAuthProfile) Authorized() bool { return p.RefreshToken != "" }

// MaxOAuthURLLength, MaxOAuthClientLength and MaxOAuthScopeLength bound what a
// profile holds, as its columns do.
const (
	MaxOAuthURLLength    = 500
	MaxOAuthClientLength = 255
	MaxOAuthScopeLength  = 1000
)
