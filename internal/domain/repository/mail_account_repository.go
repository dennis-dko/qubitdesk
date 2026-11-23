package repository

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// MailAccountRepository keeps the mailboxes tickets arrive through. A password
// passes through it as it is stored - sealed where a key is configured - and
// opening it is for whoever signs in to the mailbox.
type MailAccountRepository interface {
	GetAll(ctx context.Context) ([]*model.MailAccount, error)
	GetByID(ctx context.Context, id uint) (*model.MailAccount, error)
	Save(ctx context.Context, account *model.MailAccount) (*model.MailAccount, error)
	Update(ctx context.Context, account *model.MailAccount) (*model.MailAccount, error)
	Delete(ctx context.Context, id uint) error

	// RecordFetch notes when a mailbox was last read and what that failed on,
	// empty where it worked.
	RecordFetch(ctx context.Context, id uint, at time.Time, failure string) error
}
