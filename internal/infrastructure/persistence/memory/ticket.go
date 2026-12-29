package memory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// TicketRepository keeps tickets, their articles, the time noted on them, their
// history, who watches them and, by article, who has opened it in memory, for the
// service tests.
type TicketRepository struct {
	mu sync.Mutex

	tickets  map[uint]model.Ticket
	articles []model.Article
	history  []model.HistoryEntry
	time     []model.TimeEntry
	watchers map[uint]map[uint]bool
	opened   map[uint]map[uint]bool

	attachments []model.Attachment

	nextTicket, nextArticle, nextHistory, nextAttachment uint
}

// NewTicketRepository creates an empty ticket repository.
func NewTicketRepository() *TicketRepository {
	return &TicketRepository{
		tickets: map[uint]model.Ticket{}, watchers: map[uint]map[uint]bool{}, opened: map[uint]map[uint]bool{},
		nextTicket: 1, nextArticle: 1, nextHistory: 1, nextAttachment: 1,
	}
}

var _ repository.TicketRepository = (*TicketRepository)(nil)

func (r *TicketRepository) Create(
	_ context.Context,
	ticket *model.Ticket,
	first *model.Article,
	numberOf func(id uint) string,
) (*model.Ticket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	stored := *ticket
	stored.ID = r.nextTicket
	stored.Number = numberOf(stored.ID)
	stored.Fields, stored.FieldChanges = withFieldChanges(nil, ticket.FieldChanges), nil
	r.nextTicket++
	r.tickets[stored.ID] = stored

	article := *first
	article.TicketID = stored.ID
	r.addArticle(&article)

	r.addHistory(model.OpeningHistory(stored.ID, ticket, first))

	out := stored

	return &out, nil
}

func (r *TicketRepository) GetByNumber(_ context.Context, number string) (*model.Ticket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, ticket := range r.tickets {
		if ticket.Number == number {
			found := ticket
			return &found, nil
		}
	}

	return nil, apperror.NotFound("ticket", number)
}

func (r *TicketRepository) GetByID(_ context.Context, id uint) (*model.Ticket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	ticket, ok := r.tickets[id]
	if !ok {
		return nil, apperror.NotFound("ticket", strconv.FormatUint(uint64(id), 10))
	}

	return &ticket, nil
}

func (r *TicketRepository) List(_ context.Context, filter repository.TicketFilter) ([]*model.Ticket, uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	compare, known := ticketOrders[filter.Sort.By]
	if !known {
		return nil, 0, apperror.Internal(fmt.Errorf("the in-memory tickets cannot be ordered by %q", filter.Sort.By))
	}

	matching := r.matching(filter)

	slices.SortFunc(matching, func(a, b *model.Ticket) int {
		c := cmp.Or(compare(filter.Sort, a, b), cmp.Compare(a.ID, b.ID))
		if filter.Sort.Ascending {
			return c
		}

		return -c
	})

	total := uint(len(matching))
	start := (max(filter.Page, 1) - 1) * filter.Limit

	if start >= len(matching) {
		return []*model.Ticket{}, total, nil
	}

	return matching[start:min(start+filter.Limit, len(matching))], total, nil
}

// ticketOrders compare two tickets by what a listing can be ordered by here. The
// others are ordered by what another repository holds - a priority's level, a
// person's name - which this one does not, and answering in some other order
// would pass for the right one.
var ticketOrders = map[repository.TicketSortKey]func(sort repository.TicketSort, a, b *model.Ticket) int{
	repository.SortByChanged: func(_ repository.TicketSort, a, b *model.Ticket) int { return a.UpdatedAt.Compare(b.UpdatedAt) },
	repository.SortByCreated: func(_ repository.TicketSort, a, b *model.Ticket) int { return a.CreatedAt.Compare(b.CreatedAt) },
	repository.SortByState: func(sort repository.TicketSort, a, b *model.Ticket) int {
		return cmp.Compare(slices.Index(sort.Order, a.StateID), slices.Index(sort.Order, b.StateID))
	},
	repository.SortByType: func(sort repository.TicketSort, a, b *model.Ticket) int {
		return cmp.Compare(slices.Index(sort.Order, a.TypeID), slices.Index(sort.Order, b.TypeID))
	},
	repository.SortByQueue: func(sort repository.TicketSort, a, b *model.Ticket) int {
		return cmp.Compare(slices.Index(sort.Order, a.QueueID), slices.Index(sort.Order, b.QueueID))
	},
}

// matching is every ticket a filter allows, in no order. The caller holds the
// lock.
func (r *TicketRepository) matching(filter repository.TicketFilter) []*model.Ticket {
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	matching := make([]*model.Ticket, 0)

	for _, ticket := range r.tickets {
		switch {
		case !slices.Contains(filter.QueueIDs, ticket.QueueID):
		case len(filter.StateIDs) > 0 && !slices.Contains(filter.StateIDs, ticket.StateID):
		case filter.OwnerID != nil && (ticket.OwnerID == nil || *ticket.OwnerID != *filter.OwnerID):
		case filter.WithoutOwner && ticket.OwnerID != nil, filter.WithoutResponsible && ticket.ResponsibleID != nil:
		case filter.Follower != nil && !follows(filter.Follower, &ticket):
		case search != "" && !strings.Contains(strings.ToLower(ticket.Title), search) &&
			!strings.Contains(ticket.Number, search):
		case !r.narrowedFurther(filter, &ticket):
		default:
			found := ticket
			matching = append(matching, &found)
		}
	}

	return matching
}

func (r *TicketRepository) Count(_ context.Context, filter repository.TicketFilter) (uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return uint(len(r.matching(filter))), nil
}

func (r *TicketRepository) CountByQueue(_ context.Context, filter repository.TicketFilter) (map[uint]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	counted := map[uint]uint{}
	for _, ticket := range r.matching(filter) {
		counted[ticket.QueueID]++
	}

	return counted, nil
}

func (r *TicketRepository) CountBy(
	_ context.Context,
	filter repository.TicketFilter,
	by repository.TicketBreakdown,
) (map[uint]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	valueOf := map[repository.TicketBreakdown]func(*model.Ticket) uint{
		repository.BreakdownQueue:        func(t *model.Ticket) uint { return t.QueueID },
		repository.BreakdownState:        func(t *model.Ticket) uint { return t.StateID },
		repository.BreakdownPriority:     func(t *model.Ticket) uint { return t.PriorityID },
		repository.BreakdownType:         func(t *model.Ticket) uint { return t.TypeID },
		repository.BreakdownOwner:        func(t *model.Ticket) uint { return idOr0(t.OwnerID) },
		repository.BreakdownResponsible:  func(t *model.Ticket) uint { return idOr0(t.ResponsibleID) },
		repository.BreakdownContact:      func(t *model.Ticket) uint { return idOr0(t.ContactID) },
		repository.BreakdownOrganisation: func(t *model.Ticket) uint { return idOr0(t.OrganisationID) },
	}[by]
	if valueOf == nil {
		return nil, apperror.InvalidFields("by")
	}

	counted := map[uint]uint{}
	for _, ticket := range r.matching(filter) {
		counted[valueOf(ticket)]++
	}

	return counted, nil
}

// idOr0 is an id that may be missing, 0 where it is.
func idOr0(id *uint) uint {
	if id == nil {
		return 0
	}

	return *id
}

func (r *TicketRepository) Moments(
	_ context.Context,
	filter repository.TicketFilter,
	moment repository.TicketMoment,
) ([]time.Time, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	moments := []time.Time{}

	for _, ticket := range r.matching(filter) {
		switch {
		case moment == repository.MomentOpened:
			moments = append(moments, ticket.CreatedAt)
		case ticket.ClosedAt != nil:
			moments = append(moments, *ticket.ClosedAt)
		}
	}

	return moments, nil
}

// narrowedFurther says whether a ticket meets the conditions of a search beyond
// the queues, states, people and words a plain listing knows. The caller holds
// the lock.
func (r *TicketRepository) narrowedFurther(filter repository.TicketFilter, ticket *model.Ticket) bool {
	is := func(want, got *uint) bool { return want == nil || (got != nil && *got == *want) }

	switch {
	case len(filter.PriorityIDs) > 0 && !slices.Contains(filter.PriorityIDs, ticket.PriorityID):
	case len(filter.TypeIDs) > 0 && !slices.Contains(filter.TypeIDs, ticket.TypeID):
	case len(filter.ContactIDs) > 0 && !slices.Contains(filter.ContactIDs, idOr0(ticket.ContactID)):
	case len(filter.OrganisationIDs) > 0 && !slices.Contains(filter.OrganisationIDs, idOr0(ticket.OrganisationID)):
	case !is(filter.ResponsibleID, ticket.ResponsibleID), !is(filter.ServiceLevelID, ticket.ServiceLevelID):
	case filter.WatcherID != nil && !r.watchers[ticket.ID][*filter.WatcherID]:
	case filter.UnreadBy != nil && len(r.unread(*filter.UnreadBy, ticket.ID)) == 0:
	case filter.HeldBy != nil && !heldBy(*filter.HeldBy, ticket.OwnerID) && !heldBy(*filter.HeldBy, ticket.ResponsibleID):
	case filter.Locked != nil && ticket.Locked != *filter.Locked:
	case !within(filter.Created, ticket.CreatedAt), !within(filter.Changed, ticket.UpdatedAt),
		filter.Closed != nil && (ticket.ClosedAt == nil || !within(filter.Closed, *ticket.ClosedAt)):
	case filter.Text != nil && !r.says(ticket, filter.Text):
	case filter.OverdueAt != nil && !ticket.Escalated(*filter.OverdueAt):
	default:
		return true
	}

	return false
}

// within says whether a moment lies in a span; no span holds every moment.
func within(span *repository.Span, at time.Time) bool {
	return span == nil ||
		(span.From == nil || !at.Before(*span.From)) && (span.Before == nil || at.Before(*span.Before))
}

// says reports whether every word of a text search is found in the ticket's
// title or number or in an article it may be searched in. The caller holds the
// lock.
func (r *TicketRepository) says(ticket *model.Ticket, text *repository.TicketText) bool {
	for _, word := range text.Words {
		word = strings.ToLower(word)

		found := holds(ticket.Title, word) || holds(ticket.Number, word)

		for i := 0; !found && i < len(r.articles); i++ {
			article := &r.articles[i]
			if article.TicketID != ticket.ID || text.CustomerArticlesOnly && !article.CustomerVisible {
				continue
			}

			found = holds(article.Subject, word) || holds(article.Body, word) || !text.CustomerArticlesOnly &&
				(holds(article.From, word) || holds(article.To, word) || holds(article.Cc, word))
		}

		if !found {
			return false
		}
	}

	return true
}

// holds reports whether a text says a word in lower case, whatever stands for
// the asterisks in it.
func holds(text, word string) bool {
	rest := strings.ToLower(text)

	for part := range strings.SplitSeq(word, "*") {
		var found bool

		if _, rest, found = strings.Cut(rest, part); !found {
			return false
		}
	}

	return true
}

func (r *TicketRepository) Update(
	_ context.Context,
	ticket *model.Ticket,
	history []model.HistoryEntry,
) (*model.Ticket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	stored, ok := r.tickets[ticket.ID]
	if !ok {
		return nil, apperror.NotFound("ticket", strconv.FormatUint(uint64(ticket.ID), 10))
	}

	// What the housekeeping alone writes stays as it wrote it, as the database's
	// update writes no such column: a change carrying a ticket read before would
	// otherwise put the older value back.
	updated := *ticket
	updated.RemindedAt, updated.Escalations = stored.RemindedAt, stored.Escalations
	updated.Fields, updated.FieldChanges = withFieldChanges(stored.Fields, ticket.FieldChanges), nil

	r.tickets[ticket.ID] = updated
	r.addHistory(history)

	out := updated

	return &out, nil
}

func (r *TicketRepository) AddArticle(
	_ context.Context,
	article *model.Article,
	history []model.HistoryEntry,
	firstResponse *time.Time,
	renewsLock bool,
	updateDue *time.Time,
) (*model.Article, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	ticket, ok := r.tickets[article.TicketID]
	if !ok {
		return nil, apperror.NotFound("ticket", strconv.FormatUint(uint64(article.TicketID), 10))
	}

	ticket.UpdatedAt = article.CreatedAt
	if ticket.FirstResponseAt == nil && firstResponse != nil {
		answered := *firstResponse
		ticket.FirstResponseAt = &answered
	}

	if renewsLock && ticket.Locked {
		renewed := article.CreatedAt
		ticket.LockedAt = &renewed
	}

	ticket.UpdateDue = updateDue
	r.tickets[ticket.ID] = ticket

	stored := *article
	r.addArticle(&stored)
	r.addHistory(history)

	return &stored, nil
}

// follows says whether the ticket is one the follower is shown: for them, or
// for an organisation they follow.
func follows(follower *repository.Follower, ticket *model.Ticket) bool {
	if ticket.ContactID != nil && *ticket.ContactID == follower.ContactID {
		return true
	}

	return ticket.OrganisationID != nil && slices.Contains(follower.OrganisationIDs, *ticket.OrganisationID)
}

func (r *TicketRepository) AddFollowUp(
	_ context.Context,
	article *model.Article,
	history []model.HistoryEntry,
	reopen *model.Reopening,
	lock *model.Relocking,
	updateDue *time.Time,
) (*model.Article, []model.HistoryEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	ticket, ok := r.tickets[article.TicketID]
	if !ok {
		return nil, nil, apperror.NotFound("ticket", strconv.FormatUint(uint64(article.TicketID), 10))
	}

	ticket.UpdatedAt = article.CreatedAt
	entries := slices.Clone(history)
	asMeant := reopen == nil

	if reopen != nil && ticket.StateID == reopen.From {
		asMeant = true
		ticket.StateID = reopen.To
		ticket.PendingUntil = nil
		ticket.ClosedAt = nil
		entries = append(entries, reopen.History)
	}

	if asMeant {
		ticket.UpdateDue = updateDue
	}

	if asMeant && lock != nil && ticket.OwnerID != nil && *ticket.OwnerID == lock.OwnerID && ticket.Locked != lock.Locked {
		ticket.Locked, ticket.LockedAt = lock.Locked, nil

		if lock.Locked {
			since := article.CreatedAt
			ticket.LockedAt = &since
		}

		entries = append(entries, lock.History)
	}

	r.tickets[ticket.ID] = ticket

	stored := *article
	r.addArticle(&stored)
	r.addHistory(entries)

	return &stored, entries, nil
}

func (r *TicketRepository) Articles(_ context.Context, ticketID uint) ([]*model.Article, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	articles := make([]*model.Article, 0)

	for _, article := range r.articles {
		if article.TicketID == ticketID {
			found := article
			found.Sending = copySending(article.Sending)
			articles = append(articles, &found)
		}
	}

	return articles, nil
}

func (r *TicketRepository) AutomaticMailsTo(_ context.Context, address string, since time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	count := 0

	for _, article := range r.articles {
		if article.Sender == model.SenderSystem && article.Sending != nil && article.To == address &&
			!article.CreatedAt.Before(since) {
			count++
		}
	}

	return count, nil
}

func (r *TicketRepository) ArticleByMessageID(_ context.Context, messageID string) (*model.Article, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, article := range r.articles {
		if article.MessageID != "" && article.MessageID == messageID {
			found := article
			found.Sending = copySending(article.Sending)

			return &found, nil
		}
	}

	return nil, apperror.NotFound("article", messageID)
}

func (r *TicketRepository) History(_ context.Context, ticketID uint) ([]model.HistoryEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	history := make([]model.HistoryEntry, 0)

	for _, entry := range r.history {
		if entry.TicketID == ticketID {
			history = append(history, entry)
		}
	}

	return history, nil
}

func (r *TicketRepository) AccountedMinutes(_ context.Context, ticketID uint) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	minutes := 0

	for _, entry := range r.time {
		if entry.TicketID == ticketID {
			minutes += entry.Minutes
		}
	}

	return minutes, nil
}

func (r *TicketRepository) Delete(_ context.Context, id uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.tickets[id]; !ok {
		return apperror.NotFound("ticket", strconv.FormatUint(uint64(id), 10))
	}

	delete(r.tickets, id)
	delete(r.watchers, id)

	r.articles = slices.DeleteFunc(r.articles, func(a model.Article) bool { return a.TicketID == id })
	r.history = slices.DeleteFunc(r.history, func(h model.HistoryEntry) bool { return h.TicketID == id })
	r.time = slices.DeleteFunc(r.time, func(e model.TimeEntry) bool { return e.TicketID == id })
	r.attachments = slices.DeleteFunc(r.attachments, func(a model.Attachment) bool { return a.TicketID == id })

	return nil
}

func (r *TicketRepository) SetWatching(_ context.Context, ticketID, userID uint, watching bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.watchers[ticketID] == nil {
		r.watchers[ticketID] = map[uint]bool{}
	}

	if watching {
		r.watchers[ticketID][userID] = true
	} else {
		delete(r.watchers[ticketID], userID)
	}

	return nil
}

func (r *TicketRepository) Watchers(_ context.Context, ticketID uint) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	watchers := make([]uint, 0, len(r.watchers[ticketID]))
	for id := range r.watchers[ticketID] {
		watchers = append(watchers, id)
	}

	slices.Sort(watchers)

	return watchers, nil
}

// addArticle stores an article and the time noted with it; the caller holds the
// lock.
func (r *TicketRepository) addArticle(article *model.Article) {
	article.ID = r.nextArticle
	r.nextArticle++

	kept := *article
	kept.Sending = copySending(article.Sending)
	kept.Files = nil
	r.articles = append(r.articles, kept)

	for _, file := range article.Files {
		file.ID = r.nextAttachment
		file.ArticleID = article.ID
		r.nextAttachment++

		stored := *file
		stored.TicketID = article.TicketID
		stored.Content = append([]byte(nil), file.Content...)
		r.attachments = append(r.attachments, stored)
	}

	if article.Minutes > 0 {
		id := article.ID
		r.time = append(r.time, model.TimeEntry{
			TicketID: article.TicketID, ArticleID: &id, Minutes: article.Minutes,
			CreatedBy: article.AuthorID, CreatedAt: article.CreatedAt,
		})
	}
}

// addHistory stores history lines; the caller holds the lock.
func (r *TicketRepository) addHistory(history []model.HistoryEntry) {
	for _, entry := range history {
		entry.ID = r.nextHistory
		r.nextHistory++
		r.history = append(r.history, entry)
	}
}

// withFieldChanges is a record's field values with the changes put in place:
// a field changed to nothing is held no more. The map is a copy, so that the
// ticket a caller holds does not change under it.
func withFieldChanges(fields, changes map[uint][]string) map[uint][]string {
	kept := map[uint][]string{}

	for field, values := range fields {
		kept[field] = slices.Clone(values)
	}

	for field, values := range changes {
		if len(values) == 0 {
			delete(kept, field)
		} else {
			kept[field] = slices.Clone(values)
		}
	}

	return kept
}

// heldBy says whether an account a ticket names is one of the accounts.
func heldBy(accounts []uint, id *uint) bool {
	return id != nil && slices.Contains(accounts, *id)
}
