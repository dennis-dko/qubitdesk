package repository

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// MailOutboxRepository keeps the articles written to go out by mail until the
// server has taken them. An article is put into it when it is written, by the
// ticket repository in the same transaction, so that no article waits for a
// sending nobody recorded and no sending names an article that was never kept.
type MailOutboxRepository interface {
	// Due answers the articles whose next attempt has come by now, the oldest
	// first and at most limit of them, each with its sending.
	Due(ctx context.Context, now time.Time, limit int) ([]*model.Article, error)

	// Files are the files an article goes out with, content and all, in the
	// order they were kept - read for one article at a time, because the files
	// of every article due together could be hundreds of megabytes.
	Files(ctx context.Context, articleID uint) ([]*model.Attachment, error)

	// Sent records that the server took an article's message at the moment
	// given, after the attempts counted.
	Sent(ctx context.Context, articleID uint, attempts int, at time.Time) error

	// Retry records an attempt that failed in a way trying again can mend, and
	// when the next one is due.
	Retry(ctx context.Context, articleID uint, attempts int, next time.Time, reason string) error

	// GiveUp records an attempt the server refused for good: nothing is tried
	// again, the reason stays with the article for somebody to read, and whoever
	// had read the article has it to read again.
	GiveUp(ctx context.Context, articleID uint, attempts int, reason string) error
}
