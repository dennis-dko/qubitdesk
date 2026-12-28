package memory

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// The ticket repository keeps the outbox as well: a sending hangs on the
// article it sends, as its row hangs on the article's in the database.

var _ repository.MailOutboxRepository = (*TicketRepository)(nil)

func (r *TicketRepository) Due(_ context.Context, now time.Time, limit int) ([]*model.Article, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	due := make([]*model.Article, 0)

	for _, article := range r.articles {
		if article.Sending == nil || article.Sending.NextAttemptAt == nil || article.Sending.NextAttemptAt.After(now) {
			continue
		}

		found := article
		found.Sending = copySending(article.Sending)
		due = append(due, &found)
	}

	slices.SortStableFunc(due, func(a, b *model.Article) int {
		return cmp.Or(a.Sending.NextAttemptAt.Compare(*b.Sending.NextAttemptAt), cmp.Compare(a.ID, b.ID))
	})

	if len(due) > limit {
		due = due[:limit]
	}

	return due, nil
}

func (r *TicketRepository) Files(_ context.Context, articleID uint) ([]*model.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	files := make([]*model.Attachment, 0)

	for _, stored := range r.attachments {
		if stored.ArticleID == articleID {
			file := stored
			file.Content = append([]byte(nil), stored.Content...)
			files = append(files, &file)
		}
	}

	return files, nil
}

func (r *TicketRepository) Sent(_ context.Context, articleID uint, attempts int, at time.Time) error {
	return r.changeSending(articleID, func(sending *model.ArticleSending) {
		sent := at

		sending.Attempts, sending.NextAttemptAt, sending.LastError, sending.SentAt = attempts, nil, "", &sent
	})
}

func (r *TicketRepository) Retry(_ context.Context, articleID uint, attempts int, next time.Time, reason string) error {
	return r.changeSending(articleID, func(sending *model.ArticleSending) {
		due := next

		sending.Attempts, sending.NextAttemptAt, sending.LastError = attempts, &due, reason
	})
}

func (r *TicketRepository) GiveUp(_ context.Context, articleID uint, attempts int, reason string) error {
	return r.changeSending(articleID, func(sending *model.ArticleSending) {
		sending.Attempts, sending.NextAttemptAt, sending.LastError = attempts, nil, reason
		delete(r.opened, articleID)
	})
}

// changeSending changes the sending of an article, and answers "not found" for
// one that waits for nothing.
func (r *TicketRepository) changeSending(articleID uint, change func(*model.ArticleSending)) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.articles {
		if r.articles[i].ID == articleID && r.articles[i].Sending != nil {
			change(r.articles[i].Sending)

			return nil
		}
	}

	return apperror.NotFound("article", strconv.FormatUint(uint64(articleID), 10))
}

// copySending is a sending of its own, so that nothing handed out shares the
// one kept.
func copySending(sending *model.ArticleSending) *model.ArticleSending {
	if sending == nil {
		return nil
	}

	kept := *sending

	if sending.NextAttemptAt != nil {
		next := *sending.NextAttemptAt
		kept.NextAttemptAt = &next
	}

	if sending.SentAt != nil {
		sent := *sending.SentAt
		kept.SentAt = &sent
	}

	return &kept
}
