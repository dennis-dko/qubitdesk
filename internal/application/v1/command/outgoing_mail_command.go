package command

// OutgoingMailCommand is the outgoing server as its card sets it up, all of it
// at once. A password left empty keeps the one stored; a username left empty
// signs in to nothing and keeps no password; a host left empty sends nothing.
type OutgoingMailCommand struct {
	Host     string
	Port     int
	Security string
	Username string
	Password string
	From     string
}
