package service

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

func (s *TicketApplicationService) Articles(ctx context.Context, caller *Principal, id uint) ([]*model.Article, error) {
	if _, _, err := s.reached(ctx, caller, id, false); err != nil {
		return nil, err
	}

	return s.tickets.Articles(ctx, id)
}

func (s *TicketApplicationService) History(ctx context.Context, caller *Principal, id uint) ([]model.HistoryEntry, error) {
	if _, _, err := s.reached(ctx, caller, id, false); err != nil {
		return nil, err
	}

	return s.tickets.History(ctx, id)
}

func (s *TicketApplicationService) AccountedMinutes(ctx context.Context, caller *Principal, id uint) (int, error) {
	if _, _, err := s.reached(ctx, caller, id, false); err != nil {
		return 0, err
	}

	return s.tickets.AccountedMinutes(ctx, id)
}

func (s *TicketApplicationService) SetWatching(ctx context.Context, caller *Principal, id uint, watching bool) error {
	if _, _, err := s.reached(ctx, caller, id, false); err != nil {
		return err
	}

	user := callerID(caller)
	if user == nil {
		return apperror.Invalidf("watching a ticket needs somebody signed in").WithCode("watchNeedsAccount")
	}

	return s.tickets.SetWatching(ctx, id, *user, watching)
}

// TicketMarks is what a ticket is to one reader rather than to everybody: how
// many of its articles they have yet to read, and whether they watch it.
type TicketMarks struct {
	Unread   uint
	Watching bool
}

// Marks are the caller's marks on tickets they were handed, by the ticket's id.
// Where nobody is signed in there are none.
func (s *TicketApplicationService) Marks(
	ctx context.Context,
	caller *Principal,
	tickets ...*model.Ticket,
) (map[uint]TicketMarks, error) {
	marks := make(map[uint]TicketMarks, len(tickets))

	reader := readerOf(caller)
	if reader == nil {
		return marks, nil
	}

	ids := make([]uint, 0, len(tickets))
	for _, ticket := range tickets {
		ids = append(ids, ticket.ID)
	}

	unread, err := s.tickets.CountUnread(ctx, *reader, ids)
	if err != nil {
		return nil, err
	}

	watched, err := s.tickets.WatchedOf(ctx, reader.UserID, ids)
	if err != nil {
		return nil, err
	}

	for _, id := range ids {
		marks[id] = TicketMarks{Unread: unread[id], Watching: slices.Contains(watched, id)}
	}

	return marks, nil
}

// UnreadArticles are the articles of a ticket the caller has yet to read, the
// oldest first.
func (s *TicketApplicationService) UnreadArticles(ctx context.Context, caller *Principal, id uint) ([]uint, error) {
	if _, _, err := s.reached(ctx, caller, id, false); err != nil {
		return nil, err
	}

	reader := readerOf(caller)
	if reader == nil {
		return []uint{}, nil
	}

	return s.tickets.UnreadArticles(ctx, *reader, id)
}

// MarkRead records that the caller has read articles of a ticket, or all of
// them where none is named, and answers how many they have yet to read. Reading
// changes nothing of the ticket, so nobody is told and nothing is written into
// its history.
//
// A page names the articles it has shown: one that arrived since is unread
// still. Of the articles named only the ticket's own count, because one may
// have gone to another ticket meanwhile.
func (s *TicketApplicationService) MarkRead(
	ctx context.Context,
	caller *Principal,
	id uint,
	articles []uint,
) (uint, error) {
	unread, err := s.UnreadArticles(ctx, caller, id)
	if err != nil || len(unread) == 0 {
		return 0, err
	}

	read := unread
	if articles != nil {
		read = slices.DeleteFunc(slices.Clone(unread), func(article uint) bool {
			return !slices.Contains(articles, article)
		})
	}

	if err := s.tickets.MarkRead(ctx, caller.User.ID, read, s.now()); err != nil {
		return 0, err
	}

	return uint(len(unread) - len(read)), nil
}

// NotSent are the answers by mail that were not sent which the caller is told of,
// the latest first: those they wrote and those in the tickets they own, in the queues
// they reach, each until they have read it in its ticket.
func (s *TicketApplicationService) NotSent(ctx context.Context, caller *Principal) ([]model.UnsentArticle, error) {
	reader := readerOf(caller)
	if reader == nil {
		return []model.UnsentArticle{}, nil
	}

	queues, err := s.queues.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	return s.tickets.NotSent(ctx, *reader, reachedIn(caller, queues), model.MaxNotificationsListed)
}

// readerOf is the caller as the reader of tickets, or nobody where no account
// stands behind the request.
func readerOf(caller *Principal) *model.Reader {
	id := callerID(caller)
	if id == nil {
		return nil
	}

	return &model.Reader{UserID: *id, ReadUntil: caller.User.ReadUntil}
}

func (s *TicketApplicationService) Names(ctx context.Context, ids []uint) (map[uint]string, error) {
	names := map[uint]string{}
	if len(ids) == 0 {
		return names, nil
	}

	users, err := s.users.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	for _, user := range users {
		if slices.Contains(ids, user.ID) {
			names[user.ID] = user.Name
		}
	}

	return names, nil
}

// Assignees answers for a queue the caller reaches at all, and is not found for
// one they do not, as the queue itself is not. An account out of use is given
// no ticket, so it is not offered.
func (s *TicketApplicationService) Assignees(
	ctx context.Context,
	caller *Principal,
	queueID uint,
) ([]*model.User, error) {
	queue, err := s.queues.GetByID(ctx, queueID)
	if err != nil {
		return nil, err
	}

	if _, ok := Reach(caller, queue); !ok {
		return nil, apperror.NotFound("queue", strconv.FormatUint(uint64(queueID), 10))
	}

	roles, err := s.roles.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	byID := make(map[uint]*model.Role, len(roles))
	for _, role := range roles {
		byID[role.ID] = role
	}

	users, err := s.users.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	assignees := make([]*model.User, 0)
	now := s.now()

	// Asked of each account's roles together, not of each role: the right to work
	// on tickets can come from one role and the team from another, as a base
	// permission and a team's own role divide them.
	for _, user := range users {
		if user.AccessAt(now) != model.AccessActive {
			continue
		}

		held := make([]*model.Role, 0, len(user.Roles()))
		for _, id := range user.Roles() {
			if role := byID[id]; role != nil {
				held = append(held, role)
			}
		}

		worker := principalOf(user, held)
		if level, reached := Reach(worker, queue); worker.Can(model.PermTicketWrite) && reached && level == model.AccessWrite {
			assignees = append(assignees, user)
		}
	}

	slices.SortFunc(assignees, func(a, b *model.User) int { return strings.Compare(a.Name, b.Name) })

	return assignees, nil
}
