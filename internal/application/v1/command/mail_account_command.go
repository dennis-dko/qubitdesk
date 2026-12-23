package command

// SaveMailAccountCommand makes a mailbox, or changes one: a field left nil is
// left as it is when changing, and must be given when making. Password nil
// keeps the stored one, which is never handed out to be sent back.
// OAuthProfileID names the sign-in profile the mailbox signs in through instead
// of a password, and ClearOAuthProfile takes it away again, which a nil
// OAuthProfileID cannot say.
type SaveMailAccountCommand struct {
	Name     *string
	Host     *string
	Port     *int
	Username *string
	Password *string
	Security *string
	Folder   *string
	QueueID  *uint
	Active   *bool
	Comment  *string

	OAuthProfileID    *uint
	ClearOAuthProfile bool
}

// CheckMailAccountCommand is a mailbox to try: as it would be saved, and the
// one it would replace where ID names it, whose stored password stands in for
// one not typed again.
type CheckMailAccountCommand struct {
	ID      *uint
	Account SaveMailAccountCommand
}
