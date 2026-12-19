package service

import (
	"context"
	"errors"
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
	profiles *MailOAuthApplicationService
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

// WithSignInProfiles attaches the profiles a mailbox can sign in through
// instead of a password. Without them a mailbox naming one is refused.
func (s *MailAccountApplicationService) WithSignInProfiles(
	profiles *MailOAuthApplicationService,
) *MailAccountApplicationService {
	s.profiles = profiles

	return s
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
// again is the stored one's, and a mailbox naming a sign-in profile signs in
// with the access token the profile gets.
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

	secret, err := mailboxSecret(ctx, *account, s.secrets, s.profiles)
	if err != nil {
		return 0, err
	}

	return s.check(ctx, *account, secret)
}

// mailboxSecret is what a mailbox signs in with: the access token its sign-in
// profile gets, or else its own password.
func mailboxSecret(
	ctx context.Context,
	account model.MailAccount,
	secrets *security.Sealer,
	profiles *MailOAuthApplicationService,
) (string, error) {
	if account.OAuthProfileID == nil {
		password, err := secrets.Open(account.Password)
		if err != nil {
			return "", apperror.Internal(err)
		}

		return password, nil
	}

	if profiles == nil {
		return "", apperror.Internal(errors.New("no sign-in profiles are attached"))
	}

	return profiles.AccessToken(ctx, *account.OAuthProfileID)
}

// apply writes what a command says onto a mailbox and checks the result whole:
// every field present and within its column, a port a port, a way of reaching
// it that exists - in the clear only on the loopback address - a queue that is
// there and still offered, and one way of signing in: a password, or a sign-in
// profile that is there and still offered unless the mailbox names it already.
// A mailbox signing in through a profile keeps no password, because a secret
// nothing uses is one more to lose. making says every field must be given.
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

	throughProfile := cmd.OAuthProfileID != nil || (account.OAuthProfileID != nil && !cmd.ClearOAuthProfile)

	if cmd.OAuthProfileID != nil && cmd.ClearOAuthProfile {
		invalid = append(invalid, "oauthProfileId")
	}

	switch {
	case throughProfile && cmd.Password != nil:
		invalid = append(invalid, "password")
	case throughProfile:
	case cmd.Password == nil && account.Password == "":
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

	if cmd.ClearOAuthProfile {
		account.OAuthProfileID = nil
	}

	if cmd.OAuthProfileID != nil {
		if err := s.signInThrough(ctx, account, *cmd.OAuthProfileID); err != nil {
			return err
		}
	}

	if err := s.nameIsFree(ctx, account); err != nil {
		return err
	}

	switch {
	case throughProfile:
		account.Password = ""
	case cmd.Password != nil:
		sealed, err := s.secrets.Seal(*cmd.Password)
		if err != nil {
			return apperror.Internal(err)
		}

		account.Password = sealed
	}

	return nil
}

// signInThrough names the profile given as the one the mailbox signs in
// through: one that is there and still offered, or the one it names already,
// which a profile retired since does not take from it.
func (s *MailAccountApplicationService) signInThrough(ctx context.Context, account *model.MailAccount, id uint) error {
	if s.profiles == nil {
		return apperror.InvalidFields("oauthProfileId")
	}

	profile, err := s.profiles.Get(ctx, id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return apperror.InvalidFields("oauthProfileId")
	}

	if err != nil {
		return err
	}

	named := account.OAuthProfileID != nil && *account.OAuthProfileID == profile.ID
	if !profile.Valid && !named {
		return apperror.InvalidFields("oauthProfileId")
	}

	account.OAuthProfileID = &profile.ID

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
