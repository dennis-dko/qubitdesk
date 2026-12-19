package command

// OutgoingMailCommand is the outgoing server as its card sets it up, all of it
// at once. A password left empty keeps the one stored; a username left empty
// signs in to nothing and keeps no password; a host left empty sends nothing.
// OAuthProfileID names the sign-in profile it signs in through instead of a
// password, and nil none.
type OutgoingMailCommand struct {
	Host     string
	Port     int
	Security string
	Username string
	Password string
	From     string

	OAuthProfileID *uint
}
