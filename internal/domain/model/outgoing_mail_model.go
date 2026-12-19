package model

// SettingOutgoingMail keeps the outgoing server, as JSON, its password sealed.
const SettingOutgoingMail = "mail.outgoing"

// MaxAutomaticMailsPerDay is how many messages no person wrote go to one
// address in a day: enough for the receipts of a customer opening tickets all
// day, few enough that two help desks answering each other stop within it.
const MaxAutomaticMailsPerDay = 40

// OutgoingMail is the server every message the installation sends goes out
// through - one for the installation rather than one per queue: a relay or a
// mailbox provider's submission server sends for every address it is allowed
// to, and a queue says which address that is. An installation without a host
// sends nothing.
type OutgoingMail struct {
	Host     string
	Port     int
	Security MailSecurity

	// Username and Password sign in to the server; an empty username sends
	// without signing in, as a relay that knows this machine takes it. The
	// password is sealed where it is stored and never handed out.
	Username string
	Password string

	// OAuthProfileID names the sign-in profile the server is signed in to
	// through instead of a password - XOAUTH2 with the access token the profile
	// gets - for a provider that takes no password, as Microsoft 365 does not.
	OAuthProfileID *uint

	// From is the address a message goes out from where its queue has none.
	From string
}

// Sends reports whether the installation sends mail at all.
func (o OutgoingMail) Sends() bool {
	return o.Host != ""
}
