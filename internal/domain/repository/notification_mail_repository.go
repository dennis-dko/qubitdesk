package repository

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// NotificationMailRepository keeps the notifications going out by mail until
// the server has taken them. A notification is put into it when it is written,
// by the notification repository in the same transaction, as an answer by mail
// is put into the outbox.
type NotificationMailRepository interface {
	// Due answers the notifications whose next attempt has come by now, the
	// oldest first and at most limit of them.
	Due(ctx context.Context, now time.Time, limit int) ([]model.NotificationMail, error)

	// Sent records that the server took a notification's message at the moment
	// given, after the attempts counted.
	Sent(ctx context.Context, notificationID uint, attempts int, at time.Time) error

	// Retry records an attempt that failed in a way trying again can mend, and
	// when the next one is due.
	Retry(ctx context.Context, notificationID uint, attempts int, next time.Time, reason string) error

	// GiveUp records an attempt the server refused for good.
	GiveUp(ctx context.Context, notificationID uint, attempts int, reason string) error
}
