package model

import "time"

// Notification is what one agent was told about one ticket: the words a
// notification had for them in their language when it was sent - a
// notification changed or deleted later does not change what somebody was
// told - and whether they have read it.
type Notification struct {
	ID           uint
	UserID       uint
	TicketID     uint
	DefinitionID uint
	Subject      string
	Body         string
	// BodyHTML is Body as the notification is formatted, in the markup richtext
	// writes; empty where words are all there is to it.
	BodyHTML  string
	CreatedAt time.Time
	ReadAt    *time.Time

	// MailTo is the address the notification goes out to by mail as well,
	// written with it; empty where it goes to the screen and the browsers alone.
	MailTo string
}

// NotificationMail is a notification on its way to the agent by mail: the
// address it goes to and how far its sending has come, as an answer by mail
// says it. The message is put together from the notification when it is sent.
type NotificationMail struct {
	Notification  Notification
	To            string
	Attempts      int
	NextAttemptAt *time.Time
	LastError     string
	SentAt        *time.Time
}

// State says where the sending stands, as an answer by mail's does.
func (m NotificationMail) State() SendingState {
	return sendingState(m.SentAt, m.NextAttemptAt)
}

// MaxNotificationsListed bounds how many of an agent's notifications a listing
// hands out, and how many of the answers that were not sent, the latest first.
// Chosen rather than derived: what somebody was told longer ago than the last
// hundred times is in the tickets' history.
const MaxNotificationsListed = 100
