package model

import "time"

// Reader is an account as the reader of what is written in tickets.
type Reader struct {
	UserID uint

	// ReadUntil is User.ReadUntil: what was written before it counts as read.
	ReadUntil time.Time
}

// Misses says whether the reader has yet to read an article: one that somebody
// else wrote, no earlier than ReadUntil, and that they have not opened. What
// somebody writes they have read, so nobody finds their own answer unread, unless
// it was not sent: that nobody knew as they wrote it. What the application writes
// is unread to everybody, because nobody saw it written.
func (r Reader) Misses(article *Article, opened bool) bool {
	return !opened && !article.CreatedAt.Before(r.ReadUntil) &&
		(article.AuthorID == nil || *article.AuthorID != r.UserID || article.NotSent())
}
