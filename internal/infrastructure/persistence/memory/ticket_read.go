package memory

import (
	"context"
	"slices"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

func (r *TicketRepository) UnreadArticles(_ context.Context, reader model.Reader, ticketID uint) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.unread(reader, ticketID), nil
}

func (r *TicketRepository) CountUnread(
	_ context.Context,
	reader model.Reader,
	ticketIDs []uint,
) (map[uint]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	counted := map[uint]uint{}

	for _, id := range ticketIDs {
		if missed := len(r.unread(reader, id)); missed > 0 {
			counted[id] = uint(missed)
		}
	}

	return counted, nil
}

func (r *TicketRepository) NotSent(
	_ context.Context,
	reader model.Reader,
	queueIDs []uint,
	limit int,
) ([]model.UnsentArticle, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	unsent := make([]model.UnsentArticle, 0)

	for i := len(r.articles) - 1; i >= 0 && len(unsent) < limit; i-- {
		article := &r.articles[i]
		ticket := r.tickets[article.TicketID]
		theirs := idOr0(article.AuthorID) == reader.UserID || idOr0(ticket.OwnerID) == reader.UserID

		if !theirs || !article.NotSent() || !slices.Contains(queueIDs, ticket.QueueID) ||
			!reader.Misses(article, r.opened[article.ID][reader.UserID]) {
			continue
		}

		unsent = append(unsent, model.UnsentArticle{
			ID: article.ID, TicketID: ticket.ID, TicketTitle: ticket.Title,
			LastError: article.Sending.LastError, CreatedAt: article.CreatedAt,
		})
	}

	return unsent, nil
}

func (r *TicketRepository) MarkRead(_ context.Context, userID uint, articleIDs []uint, _ time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.articles {
		id := r.articles[i].ID
		if !slices.Contains(articleIDs, id) {
			continue
		}

		if r.opened[id] == nil {
			r.opened[id] = map[uint]bool{}
		}

		r.opened[id][userID] = true
	}

	return nil
}

func (r *TicketRepository) WatchedOf(_ context.Context, userID uint, ticketIDs []uint) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.DeleteFunc(slices.Clone(ticketIDs), func(id uint) bool { return !r.watchers[id][userID] }), nil
}

// unread are the articles of a ticket the reader has yet to read, the oldest
// first. The caller holds the lock.
func (r *TicketRepository) unread(reader model.Reader, ticketID uint) []uint {
	missed := make([]uint, 0)

	for i := range r.articles {
		article := &r.articles[i]
		if article.TicketID == ticketID && reader.Misses(article, r.opened[article.ID][reader.UserID]) {
			missed = append(missed, article.ID)
		}
	}

	return missed
}
