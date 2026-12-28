package memory

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// NotificationRepository keeps what each agent was told in memory, for the
// service tests.
type NotificationRepository struct {
	mu     sync.Mutex
	sent   []model.Notification
	pushed map[uint]bool
	off    map[uint][]uint
	next   uint

	// mailOff are the notifications each agent switched off by mail alone.
	mailOff map[uint][]uint

	// mails are the notifications going out by mail, by notification.
	mails map[uint]*model.NotificationMail
}

// NewNotificationRepository creates an empty notification repository.
func NewNotificationRepository() *NotificationRepository {
	return &NotificationRepository{
		pushed: map[uint]bool{}, off: map[uint][]uint{}, mailOff: map[uint][]uint{}, next: 1,
		mails: map[uint]*model.NotificationMail{},
	}
}

func (r *NotificationRepository) SwitchedOff(_ context.Context, userID uint) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.off[userID]), nil
}

func (r *NotificationRepository) SetSwitchedOff(_ context.Context, userID uint, definitionIDs []uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.off[userID] = slices.Clone(definitionIDs)
	r.mailOff[userID] = slices.DeleteFunc(r.mailOff[userID], func(id uint) bool {
		return slices.Contains(definitionIDs, id)
	})

	return nil
}

func (r *NotificationRepository) MailOff(_ context.Context, userID uint) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.mailOff[userID]), nil
}

func (r *NotificationRepository) SetMailOff(_ context.Context, userID uint, definitionIDs []uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.mailOff[userID] = slices.DeleteFunc(slices.Clone(definitionIDs), func(id uint) bool {
		return slices.Contains(r.off[userID], id)
	})

	return nil
}

func (r *NotificationRepository) MailOffBy(_ context.Context, definitionID uint) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	users := make([]uint, 0)

	for user, ids := range r.mailOff {
		if slices.Contains(ids, definitionID) {
			users = append(users, user)
		}
	}

	slices.Sort(users)

	return users, nil
}

func (r *NotificationRepository) SwitchedOffBy(_ context.Context, definitionID uint) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	users := make([]uint, 0)

	for userID, off := range r.off {
		if slices.Contains(off, definitionID) {
			users = append(users, userID)
		}
	}

	slices.Sort(users)

	return users, nil
}

var _ repository.NotificationRepository = (*NotificationRepository)(nil)

func (r *NotificationRepository) Add(_ context.Context, notifications []model.Notification) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, n := range notifications {
		n.ID = r.next
		r.next++
		r.sent = append(r.sent, n)

		if n.MailTo != "" {
			due := n.CreatedAt
			r.mails[n.ID] = &model.NotificationMail{Notification: n, To: n.MailTo, NextAttemptAt: &due}
		}
	}

	return nil
}

func (r *NotificationRepository) ForUser(_ context.Context, userID uint, limit int) ([]model.Notification, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	listed := make([]model.Notification, 0)
	unread := 0

	for _, n := range slices.Backward(r.sent) {
		if n.UserID != userID {
			continue
		}

		if n.ReadAt == nil {
			unread++
		}

		if len(listed) < limit {
			listed = append(listed, n)
		}
	}

	return listed, unread, nil
}

func (r *NotificationRepository) MarkRead(_ context.Context, userID, id uint, at time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, n := range r.sent {
		if n.ID == id && n.UserID == userID {
			if n.ReadAt == nil {
				r.sent[i].ReadAt = &at
			}

			return true, nil
		}
	}

	return false, nil
}

func (r *NotificationRepository) MarkAllRead(_ context.Context, userID, ticketID uint, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, n := range r.sent {
		if n.UserID == userID && n.ReadAt == nil && (ticketID == 0 || n.TicketID == ticketID) {
			r.sent[i].ReadAt = &at
		}
	}

	return nil
}

func (r *NotificationRepository) Get(_ context.Context, userID, id uint) (*model.Notification, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, n := range r.sent {
		if n.ID == id && n.UserID == userID {
			return &n, nil
		}
	}

	return nil, apperror.NotFound("notification", strconv.FormatUint(uint64(id), 10))
}

func (r *NotificationRepository) Unsent(_ context.Context, limit int) ([]model.Notification, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	unsent := make([]model.Notification, 0)

	for _, n := range r.sent {
		if !r.pushed[n.ID] && len(unsent) < limit {
			unsent = append(unsent, n)
		}
	}

	return unsent, nil
}

func (r *NotificationRepository) MarkSent(_ context.Context, ids []uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, id := range ids {
		r.pushed[id] = true
	}

	return nil
}

func (r *NotificationRepository) SentSince(
	_ context.Context,
	definitionID, ticketID, userID uint,
	since time.Time,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.ContainsFunc(r.sent, func(n model.Notification) bool {
		return n.DefinitionID == definitionID && n.TicketID == ticketID && n.UserID == userID &&
			!n.CreatedAt.Before(since)
	}), nil
}

var _ repository.NotificationMailRepository = (*NotificationRepository)(nil)

func (r *NotificationRepository) Due(_ context.Context, now time.Time, limit int) ([]model.NotificationMail, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	due := make([]model.NotificationMail, 0)

	for _, mail := range r.mails {
		if mail.NextAttemptAt != nil && !mail.NextAttemptAt.After(now) {
			due = append(due, *mail)
		}
	}

	slices.SortFunc(due, func(a, b model.NotificationMail) int {
		return cmp.Or(a.NextAttemptAt.Compare(*b.NextAttemptAt), cmp.Compare(a.Notification.ID, b.Notification.ID))
	})

	if len(due) > limit {
		due = due[:limit]
	}

	return due, nil
}

func (r *NotificationRepository) Sent(_ context.Context, notificationID uint, attempts int, at time.Time) error {
	return r.changeMail(notificationID, func(mail *model.NotificationMail) {
		sent := at
		mail.Attempts, mail.NextAttemptAt, mail.LastError, mail.SentAt = attempts, nil, "", &sent
	})
}

func (r *NotificationRepository) Retry(
	_ context.Context,
	notificationID uint,
	attempts int,
	next time.Time,
	reason string,
) error {
	return r.changeMail(notificationID, func(mail *model.NotificationMail) {
		mail.Attempts, mail.NextAttemptAt, mail.LastError = attempts, &next, reason
	})
}

func (r *NotificationRepository) GiveUp(_ context.Context, notificationID uint, attempts int, reason string) error {
	return r.changeMail(notificationID, func(mail *model.NotificationMail) {
		mail.Attempts, mail.NextAttemptAt, mail.LastError = attempts, nil, reason
	})
}

// changeMail changes what waits to go out by mail for a notification, under the
// repository's lock.
func (r *NotificationRepository) changeMail(notificationID uint, change func(*model.NotificationMail)) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	mail, ok := r.mails[notificationID]
	if !ok {
		return apperror.NotFound("notification", strconv.FormatUint(uint64(notificationID), 10))
	}

	change(mail)

	return nil
}
