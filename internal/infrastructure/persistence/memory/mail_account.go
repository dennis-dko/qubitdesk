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

// MailAccountRepository keeps mailboxes in memory.
type MailAccountRepository struct {
	mu       sync.Mutex
	accounts map[uint]model.MailAccount
	next     uint
}

// NewMailAccountRepository creates an empty repository.
func NewMailAccountRepository() *MailAccountRepository {
	return &MailAccountRepository{accounts: map[uint]model.MailAccount{}, next: 1}
}

var _ repository.MailAccountRepository = (*MailAccountRepository)(nil)

func (r *MailAccountRepository) GetAll(_ context.Context) ([]*model.MailAccount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	accounts := make([]*model.MailAccount, 0, len(r.accounts))
	for _, account := range r.accounts {
		found := account
		accounts = append(accounts, &found)
	}

	slices.SortFunc(accounts, func(a, b *model.MailAccount) int { return cmp.Compare(a.Name, b.Name) })

	return accounts, nil
}

func (r *MailAccountRepository) GetByID(_ context.Context, id uint) (*model.MailAccount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	account, ok := r.accounts[id]
	if !ok {
		return nil, apperror.NotFound("mailbox", strconv.FormatUint(uint64(id), 10))
	}

	return &account, nil
}

func (r *MailAccountRepository) Save(_ context.Context, account *model.MailAccount) (*model.MailAccount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	saved := *account
	saved.ID = r.next
	r.next++
	r.accounts[saved.ID] = saved

	return &saved, nil
}

func (r *MailAccountRepository) Update(_ context.Context, account *model.MailAccount) (*model.MailAccount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	stored, ok := r.accounts[account.ID]
	if !ok {
		return nil, apperror.NotFound("mailbox", strconv.FormatUint(uint64(account.ID), 10))
	}

	updated := *account
	updated.LastFetchAt, updated.LastError = stored.LastFetchAt, stored.LastError
	r.accounts[account.ID] = updated

	return &updated, nil
}

func (r *MailAccountRepository) Delete(_ context.Context, id uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.accounts[id]; !ok {
		return apperror.NotFound("mailbox", strconv.FormatUint(uint64(id), 10))
	}

	delete(r.accounts, id)

	return nil
}

func (r *MailAccountRepository) RecordFetch(_ context.Context, id uint, at time.Time, failure string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	account, ok := r.accounts[id]
	if !ok {
		return apperror.NotFound("mailbox", strconv.FormatUint(uint64(id), 10))
	}

	account.LastFetchAt, account.LastError = &at, failure
	r.accounts[id] = account

	return nil
}
