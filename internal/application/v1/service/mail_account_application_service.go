package service

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// MailChecker signs in to a mailbox with the password given and opens its
// folder, answering how many messages it holds.
type MailChecker func(ctx context.Context, account model.MailAccount, password string) (uint32, error)

// MailAccountApplicationService sets up the mailboxes tickets arrive through.
// The passwords are sealed where the installation has a key and never handed
// out; a mailbox is reached in the clear only on the loopback address.
type MailAccountApplicationService struct {
	accounts repository.MailAccountRepository
	queues   repository.QueueRepository
	secrets  *security.Sealer
	check    MailChecker
}

// NewMailAccountApplicationService wires the mailboxes. secrets may be nil,
// which stores the passwords as they are, as an installation without a key
// stores every secret.
func NewMailAccountApplicationService(
	accounts repository.MailAccountRepository,
	queues repository.QueueRepository,
	secrets *security.Sealer,
	check MailChecker,
) *MailAccountApplicationService {
	return &MailAccountApplicationService{accounts: accounts, queues: queues, secrets: secrets, check: check}
}

// List reads every mailbox, by name.
func (s *MailAccountApplicationService) List(ctx context.Context) ([]*model.MailAccount, error) {
	return s.accounts.GetAll(ctx)
}

// Get reads one mailbox.
func (s *MailAccountApplicationService) Get(ctx context.Context, id uint) (*model.MailAccount, error) {
	return s.accounts.GetByID(ctx, id)
}

// Create makes a mailbox, its password sealed.
func (s *MailAccountApplicationService) Create(
	ctx context.Context,
	cmd command.SaveMailAccountCommand,
) (*model.MailAccount, error) {
	account := &model.MailAccount{Active: true, Folder: "INBOX", Security: model.MailSecurityTLS}

	if err := s.apply(ctx, account, cmd, true); err != nil {
		return nil, err
	}

	return s.accounts.Save(ctx, account)
}

// Update changes a mailbox, keeping its password where none is given.
func (s *MailAccountApplicationService) Update(
	ctx context.Context,
	id uint,
	cmd command.SaveMailAccountCommand,
) (*model.MailAccount, error) {
	account, err := s.accounts.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.apply(ctx, account, cmd, false); err != nil {
		return nil, err
	}

	return s.accounts.Update(ctx, account)
}

// Delete removes a mailbox. Nothing points at one: what arrived through it is
// tickets, which name a queue rather than the mailbox.
func (s *MailAccountApplicationService) Delete(ctx context.Context, id uint) error {
	return s.accounts.Delete(ctx, id)
}

// Check signs in to a mailbox as it would be saved, without saving it: the one
// ID names with what the command changes, or a new one. A password not typed
// again is the stored one's.
func (s *MailAccountApplicationService) Check(ctx context.Context, cmd command.CheckMailAccountCommand) (uint32, error) {
	account := &model.MailAccount{Active: true, Folder: "INBOX", Security: model.MailSecurityTLS}

	if cmd.ID != nil {
		stored, err := s.accounts.GetByID(ctx, *cmd.ID)
		if err != nil {
			return 0, err
		}

		account = stored
	}

	if err := s.apply(ctx, account, cmd.Account, cmd.ID == nil); err != nil {
		return 0, err
	}

	password, err := s.secrets.Open(account.Password)
	if err != nil {
		return 0, apperror.Internal(err)
	}

	return s.check(ctx, *account, password)
}

// apply writes what a command says onto a mailbox and checks the result whole:
// every field present and within its column, a port a port, a way of reaching
// it that exists - in the clear only on the loopback address - and a queue that
// is there and still offered. making says every field must be given.
func (s *MailAccountApplicationService) apply(
	ctx context.Context,
	account *model.MailAccount,
	cmd command.SaveMailAccountCommand,
	making bool,
) error {
	var invalid []string

	// text writes a field given, trimmed, and says whether it may stand: given
	// where it has to be, and neither empty nor longer than its column. The
	// refusals are written out at each field, so that every name a refusal can
	// carry is in the source to be found.
	text := func(given *string, into *string, required bool) bool {
		if given == nil {
			return !required
		}

		*into = strings.TrimSpace(*given)

		return *into != "" && !model.TooLong(*into, model.MaxMailField)
	}

	if !text(cmd.Name, &account.Name, making) {
		invalid = append(invalid, "name")
	}

	if !text(cmd.Host, &account.Host, making) {
		invalid = append(invalid, "host")
	}

	if !text(cmd.Username, &account.Username, making) {
		invalid = append(invalid, "username")
	}

	if !text(cmd.Folder, &account.Folder, false) {
		invalid = append(invalid, "folder")
	}

	switch {
	case cmd.Port == nil && making:
		invalid = append(invalid, "port")
	case cmd.Port != nil && (*cmd.Port < 1 || *cmd.Port > model.MaxPort):
		invalid = append(invalid, "port")
	case cmd.Port != nil:
		account.Port = *cmd.Port
	}

	if cmd.Security != nil {
		security := model.MailSecurity(*cmd.Security)
		if !slices.Contains([]model.MailSecurity{model.MailSecurityTLS, model.MailSecurityStartTLS,
			model.MailSecurityNone}, security) {
			invalid = append(invalid, "security")
		}

		account.Security = security
	}

	switch {
	case cmd.Password == nil && making:
		invalid = append(invalid, "password")
	case cmd.Password != nil && (*cmd.Password == "" || model.TooLong(*cmd.Password, model.MaxMailPassword)):
		invalid = append(invalid, "password")
	}

	if cmd.QueueID == nil && making {
		invalid = append(invalid, "queueId")
	}

	if cmd.Active != nil {
		account.Active = *cmd.Active
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	if account.Security == model.MailSecurityNone && !model.Loopback(account.Host) {
		return apperror.Invalidf("a mailbox on %s is reached in the clear only from this machine", account.Host).
			WithCode("mailPlainNotLocal", account.Host)
	}

	if cmd.QueueID != nil {
		queue, err := s.queues.GetByID(ctx, *cmd.QueueID)
		if apperror.KindOf(err) == apperror.KindNotFound || (err == nil && !queue.Valid) {
			return apperror.InvalidFields("queueId")
		}

		if err != nil {
			return err
		}

		account.QueueID = queue.ID
	}

	if err := s.nameIsFree(ctx, account); err != nil {
		return err
	}

	if cmd.Password != nil {
		sealed, err := s.secrets.Seal(*cmd.Password)
		if err != nil {
			return apperror.Internal(err)
		}

		account.Password = sealed
	}

	return nil
}

// nameIsFree refuses a name another mailbox has, case aside.
func (s *MailAccountApplicationService) nameIsFree(ctx context.Context, account *model.MailAccount) error {
	all, err := s.accounts.GetAll(ctx)
	if err != nil {
		return err
	}

	for _, other := range all {
		if other.ID != account.ID && strings.EqualFold(other.Name, account.Name) {
			return apperror.Conflictf("a mailbox called %q exists already", account.Name).
				WithCode("mailboxNameTaken", account.Name)
		}
	}

	return nil
}
