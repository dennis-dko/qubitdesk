package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// OutgoingChecker signs in to an outgoing server with the password given and
// offers it the address mail goes out from, sending nothing.
type OutgoingChecker func(ctx context.Context, server model.OutgoingMail, password string) error

// OutgoingMailApplicationService keeps the server the installation's mail goes
// out through, and tries it. Its password is sealed where the installation has
// a key and never handed out, and it is reached in the clear only on the
// loopback address, as a mailbox is.
type OutgoingMailApplicationService struct {
	settings repository.SettingsRepository
	secrets  *security.Sealer
	check    OutgoingChecker
	profiles *MailOAuthApplicationService
}

// NewOutgoingMailApplicationService wires the outgoing server. secrets may be
// nil, which stores the password as it is, as an installation without a key
// stores every secret.
func NewOutgoingMailApplicationService(
	settings repository.SettingsRepository,
	secrets *security.Sealer,
	check OutgoingChecker,
) *OutgoingMailApplicationService {
	return &OutgoingMailApplicationService{settings: settings, secrets: secrets, check: check}
}

// WithSignInProfiles attaches the profiles the server can sign in through
// instead of a password. Without them a server naming one is refused.
func (s *OutgoingMailApplicationService) WithSignInProfiles(
	profiles *MailOAuthApplicationService,
) *OutgoingMailApplicationService {
	s.profiles = profiles

	return s
}

// OutgoingMail is the outgoing server with its password opened, for whatever
// sends; nothing hands the password out. An entry that cannot be read is no
// server and a password that cannot be opened is none, as a corrupt directory
// entry is no directory, so that the card that repairs either still opens.
func (s *OutgoingMailApplicationService) OutgoingMail(ctx context.Context) (model.OutgoingMail, error) {
	raw, err := s.settings.Get(ctx, model.SettingOutgoingMail)
	if err != nil || raw == "" {
		return model.OutgoingMail{}, err
	}

	var server model.OutgoingMail
	if err := json.Unmarshal([]byte(raw), &server); err != nil {
		return model.OutgoingMail{}, nil
	}

	password, err := s.secrets.Open(server.Password)
	if err != nil {
		password = ""
	}

	server.Password = password

	return server, nil
}

// ForSending is the outgoing server as a message is handed to it: with what it
// signs in with in place of its password, which is the access token its
// sign-in profile gets where it names one. A token that cannot be had fails
// the sending before anything is tried, so that no message counts an attempt
// for a sign-in nobody can make.
func (s *OutgoingMailApplicationService) ForSending(ctx context.Context) (model.OutgoingMail, error) {
	server, err := s.OutgoingMail(ctx)
	if err != nil || !server.Sends() {
		return server, err
	}

	if server.Password, err = s.secretOf(ctx, server); err != nil {
		return model.OutgoingMail{}, err
	}

	return server, nil
}

// secretOf is what the server signs in with: the access token its sign-in
// profile gets, or else its password.
func (s *OutgoingMailApplicationService) secretOf(ctx context.Context, server model.OutgoingMail) (string, error) {
	if server.OAuthProfileID == nil {
		return server.Password, nil
	}

	if s.profiles == nil {
		return "", apperror.Internal(errors.New("no sign-in profiles are attached"))
	}

	return s.profiles.AccessToken(ctx, *server.OAuthProfileID)
}

// Save checks the outgoing server whole and keeps it.
func (s *OutgoingMailApplicationService) Save(
	ctx context.Context,
	cmd command.OutgoingMailCommand,
) (model.OutgoingMail, error) {
	server, err := s.apply(ctx, cmd)
	if err != nil {
		return model.OutgoingMail{}, err
	}

	stored := server
	if stored.Password, err = s.secrets.Seal(server.Password); err != nil {
		return model.OutgoingMail{}, apperror.Internal(err)
	}

	raw, err := json.Marshal(stored)
	if err != nil {
		return model.OutgoingMail{}, apperror.Internal(err)
	}

	if err := s.settings.Set(ctx, model.SettingOutgoingMail, string(raw)); err != nil {
		return model.OutgoingMail{}, err
	}

	return server, nil
}

// Check tries the outgoing server as the command has it, with the stored
// password where none is typed, and keeps nothing.
func (s *OutgoingMailApplicationService) Check(ctx context.Context, cmd command.OutgoingMailCommand) error {
	server, err := s.apply(ctx, cmd)
	if err != nil {
		return err
	}

	if !server.Sends() {
		return apperror.InvalidFields("host")
	}

	secret, err := s.secretOf(ctx, server)
	if err != nil {
		return err
	}

	return s.check(ctx, server, secret)
}

// apply turns what the card says into an outgoing server and checks it whole:
// with a host, a port that is a port, a way of reaching it that exists - in the
// clear only on the loopback address - an address to send from, and one way of
// signing in: a password, or a sign-in profile that can be chosen, which keeps
// no password and needs the name to sign in as. Without a host it sends
// nothing, and the rest is kept as it was typed.
func (s *OutgoingMailApplicationService) apply(
	ctx context.Context,
	cmd command.OutgoingMailCommand,
) (model.OutgoingMail, error) {
	server := model.OutgoingMail{
		Host: strings.TrimSpace(cmd.Host), Port: cmd.Port, Security: model.MailSecurity(strings.TrimSpace(cmd.Security)),
		Username: strings.TrimSpace(cmd.Username), Password: cmd.Password, From: normalizeEmail(cmd.From),
		OAuthProfileID: cmd.OAuthProfileID,
	}

	switch {
	case server.Username == "" || server.OAuthProfileID != nil:
		server.Password = ""
	case server.Password == "":
		stored, err := s.OutgoingMail(ctx)
		if err != nil {
			return model.OutgoingMail{}, err
		}

		server.Password = stored.Password
	}

	if !server.Sends() {
		return server, nil
	}

	var invalid []string

	if model.TooLong(server.Host, model.MaxMailField) {
		invalid = append(invalid, "host")
	}

	if server.Port < 1 || server.Port > model.MaxPort {
		invalid = append(invalid, "port")
	}

	if !slices.Contains([]model.MailSecurity{model.MailSecurityTLS, model.MailSecurityStartTLS,
		model.MailSecurityNone}, server.Security) {
		invalid = append(invalid, "security")
	}

	if model.TooLong(server.Username, model.MaxMailField) {
		invalid = append(invalid, "username")
	}

	if model.TooLong(server.Password, model.MaxMailPassword) || (server.OAuthProfileID != nil && cmd.Password != "") {
		invalid = append(invalid, "password")
	}

	if server.OAuthProfileID != nil && server.Username == "" {
		invalid = append(invalid, "username")
	}

	if !validEmail(server.From) || model.TooLong(server.From, model.MaxEmailLength) {
		invalid = append(invalid, "from")
	}

	if len(invalid) > 0 {
		return model.OutgoingMail{}, apperror.InvalidFields(invalid...)
	}

	if server.Security == model.MailSecurityNone && !model.Loopback(server.Host) {
		return model.OutgoingMail{}, apperror.Invalidf("a mail server on %s is reached in the clear only from this "+
			"machine", server.Host).WithCode("mailPlainNotLocal", server.Host)
	}

	if server.OAuthProfileID != nil {
		stored, err := s.OutgoingMail(ctx)
		if err != nil {
			return model.OutgoingMail{}, err
		}

		if err := choosableProfile(ctx, s.profiles, *server.OAuthProfileID, stored.OAuthProfileID); err != nil {
			return model.OutgoingMail{}, err
		}
	}

	return server, nil
}
