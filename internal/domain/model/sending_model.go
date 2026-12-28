package model

import "time"

// ArticleSending is how an article written to go out by mail goes out: to whom
// beside the addresses it names - its blind copies, which no header carries -
// and how far its sending has come. The message is put together from the
// article when it is sent, so that a file it carries is kept once.
type ArticleSending struct {
	// Bcc are the blind copies' addresses, comma separated, handed to the
	// server and written into no header.
	Bcc string

	// Attempts is how often the server was tried, NextAttemptAt when it is
	// tried next - none once it took the message or refused it for good -
	// LastError what the last attempt failed on, and SentAt when it was taken.
	Attempts      int
	NextAttemptAt *time.Time
	LastError     string
	SentAt        *time.Time
}

// SendingState is where an article's sending stands.
type SendingState string

// The states of a sending: waiting for its next attempt, taken by the server,
// or refused for good.
const (
	SendingWaiting SendingState = "waiting"
	SendingSent    SendingState = "sent"
	SendingFailed  SendingState = "failed"
)

// State says where the sending stands: sent once the server took it, waiting
// while another attempt is due, and failed once none is.
func (s *ArticleSending) State() SendingState {
	return sendingState(s.SentAt, s.NextAttemptAt)
}

// NotSent says whether the article was to go out by mail and will not: the outgoing
// server turned it away for good, so it never reached whom it was written to. One
// that still waits is not meant.
func (a *Article) NotSent() bool {
	return a.Sending != nil && a.Sending.State() == SendingFailed
}

// UnsentArticle is an article that was not sent, as far as somebody is told of it
// away from its ticket: where it is, when it was written and why it did not go.
type UnsentArticle struct {
	ID          uint
	TicketID    uint
	TicketTitle string
	LastError   string
	CreatedAt   time.Time
}

// sendingState is where a sending stands, for an answer by mail and a
// notification by mail alike.
func sendingState(sentAt, nextAttemptAt *time.Time) SendingState {
	switch {
	case sentAt != nil:
		return SendingSent
	case nextAttemptAt != nil:
		return SendingWaiting
	default:
		return SendingFailed
	}
}
