package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// ErrTOTPRequired tells the caller that the password was right but a
// second factor is still missing, so the UI can ask for the code instead of
// reporting a failed sign-in.
var ErrTOTPRequired = apperror.Conflictf("a two-factor code is required").WithCode("twoFactorRequired")

// ExternalAuthenticator checks credentials against a directory such as LDAP.
// It is an interface so the session service does not depend on the LDAP
// client, and so tests can substitute it.
type ExternalAuthenticator interface {
	// Enabled reports whether an external directory is configured at all.
	Enabled() bool

	// Authenticate verifies the credentials and returns the directory's view
	// of the user. A false result means "not this directory's user", which
	// lets the caller fall back to a local password.
	Authenticate(ctx context.Context, email, password string) (*ExternalUser, bool, error)
}

// ExternalUser is what a directory knows about someone.
type ExternalUser struct {
	// ID is the directory-side identifier that never changes. It is what
	// accounts are matched on, so a renamed mailbox does not read as a
	// departure followed by an arrival.
	ID string

	Email string
	Name  string

	// Role is the role an account this directory brings in starts with - the
	// directory settings' default role, carried on each entry by the client
	// that holds those settings. It travels with the entry because the settings
	// change while the application runs, and both ways an account arrives, a
	// first sign-in and a synchronisation, have to read what was saved rather
	// than what was true at start-up. Empty means the service's own default.
	Role string

	// Disabled says the directory has switched the account off - Active
	// Directory's own flag, or a day it expired on. A password sign-in learns
	// this from the bind failing; a sign-in proved by a ticket has only the entry
	// to go on, and the ticket stays valid for hours after the account is off.
	Disabled bool
}

// SessionService signs users in and out.
type SessionService struct {
	users    repository.UserRepository
	roles    repository.RoleRepository
	sessions repository.SessionRepository
	auth     *AuthService

	external ExternalAuthenticator

	lifetime time.Duration

	// limits, when set, supplies the session lifetime an administrator has
	// configured, so a change applies without a restart. It falls back to
	// lifetime when absent, which is what the tests rely on.
	limits *LimitsProvider

	// defaultRoles are given to an account provisioned from the directory when
	// the directory settings name no role that may be given; see rolesForArrival.
	defaultRoles []string

	// spent is the time step of the last second-factor code each account had
	// accepted; see spendTOTP.
	spentMu sync.Mutex
	spent   map[uint]int64

	metrics
}

// WithMetrics attaches the recorder. Optional: without it sign-in works and
// records nothing.
func (s *SessionService) WithMetrics(recorder Recorder) *SessionService {
	s.recorder = recorder

	return s
}

// NewSessionService signs in for lifetime, the length the environment
// configured. WithLimits lets the Settings screen override it, and
// WithExternalAuth adds the directory as a second place to check a password.
func NewSessionService(
	users repository.UserRepository,
	roles repository.RoleRepository,
	sessions repository.SessionRepository,
	auth *AuthService,
	lifetime time.Duration,
) *SessionService {
	return &SessionService{
		users:        users,
		roles:        roles,
		sessions:     sessions,
		auth:         auth,
		lifetime:     lifetime,
		defaultRoles: model.NewAccountRoles(),
		spent:        map[uint]int64{},
	}
}

// spendTOTP accepts a second-factor code for an account once, and never again.
//
// A code is good for its own thirty seconds and the step either side, and it
// was good for all of them however often it was used: somebody who saw it typed
// together with the password could sign in with it after its owner had. RFC
// 6238 says a verifier must not accept the same code a second time once it has
// accepted it (section 5.2). So the step each account last used is kept, and a
// code has to be from a later one - a person who has just signed in waits at
// most thirty seconds for the next.
//
// Kept in this process rather than in the database, which is the trade: no
// schema change for a window of ninety seconds, and a restart inside that
// window forgets it. The lock makes the check and the record one step, so two
// sign-ins racing with the same code cannot both pass.
func (s *SessionService) spendTOTP(user *model.User, code string) error {
	step, ok := security.MatchTOTP(user.TOTPSecret, code)
	if !ok {
		return apperror.Invalidf("the two-factor code is not valid").WithCode("twoFactorCodeInvalid")
	}

	s.spentMu.Lock()
	defer s.spentMu.Unlock()

	if step <= s.spent[user.ID] {
		return apperror.Invalidf("this two-factor code has already been used").
			WithCode("twoFactorCodeUsed")
	}

	s.spent[user.ID] = step

	return nil
}

// WithLimits attaches the administered limits, so the session lifetime follows
// the Settings screen rather than only the environment.
func (s *SessionService) WithLimits(limits *LimitsProvider) *SessionService {
	s.limits = limits

	return s
}

// sessionLifetime is the administered value, or the one configured at start-up.
func (s *SessionService) sessionLifetime(ctx context.Context) time.Duration {
	if s.limits == nil {
		return s.lifetime
	}

	return s.limits.SessionLifetime(ctx)
}

// WithExternalAuth attaches a directory to authenticate against.
func (s *SessionService) WithExternalAuth(external ExternalAuthenticator, defaultRoles []string) *SessionService {
	s.external = external

	if len(defaultRoles) > 0 {
		s.defaultRoles = defaultRoles
	}

	return s
}

// LoginResult carries the token to hand to the client.
type LoginResult struct {
	Token     string
	ExpiresAt time.Time
	Principal *Principal
}

// Login verifies credentials and opens a session.
//
// A wrong password and an unknown account fail identically, so the response
// cannot be used to discover which addresses exist. A missing second factor is
// the one distinguishable case, because the client has to be told to ask for
// the code.
func (s *SessionService) Login(ctx context.Context, email, password, totpCode string) (*LoginResult, error) {
	user, err := s.resolveUser(ctx, email, password)
	if err != nil {
		s.count(ctx, MetricSignInFailures, "reason", signInFailureOf(err))

		return nil, err
	}

	// Before the second factor: the password has proved who this is, and asking
	// an account that cannot be used for a code would only put a step in front
	// of the same refusal. Not counted as a failed sign-in, which is a password,
	// a directory or a database failing, and this is none of them.
	if err := s.auth.refuseOutOfUse(ctx, user); err != nil {
		return nil, err
	}

	if err := s.secondFactor(ctx, user, totpCode); err != nil {
		return nil, err
	}

	result, err := s.OpenSession(ctx, user)
	if err != nil {
		return nil, err
	}

	// Asked again once the session is written. A password change puts the new
	// password in place and then ends the account's other sessions, and this
	// sign-in checked the old one - slowly, by design - before writing its own:
	// written after the change had ended the others, it kept a session opened
	// with a password that no longer worked. Whichever of the two lands last now
	// ends it, and so does an account removed in between.
	if current, err := s.users.GetByID(ctx, user.ID); err != nil || current.PasswordHash != user.PasswordHash {
		// Best effort: the refusal below is what matters, and a session left
		// behind by a failed delete is one nobody was handed.
		_ = s.sessions.Delete(ctx, security.HashToken(result.Token))

		invalid := apperror.Invalidf("invalid credentials").WithCode("invalidCredentials")
		if err != nil {
			return nil, missingOr(err, invalid)
		}

		return nil, invalid
	}

	return result, nil
}

// secondFactor asks an account that holds one for its code, whatever proved the
// rest - a password or a Kerberos ticket. One place, so the two sign-ins cannot
// come to ask it differently.
func (s *SessionService) secondFactor(ctx context.Context, user *model.User, code string) error {
	if !user.TOTPEnabled {
		return nil
	}

	// Not a failure: the rest was proved and the client is being asked for the
	// second factor it was always going to be asked for.
	if code == "" {
		return ErrTOTPRequired
	}

	if err := s.spendTOTP(user, code); err != nil {
		s.count(ctx, MetricSignInFailures, "reason", SignInFailureTOTP)

		return err
	}

	return nil
}

// OpenFirstSession issues the session the installer earned, or refuses.
//
// Whoever answered the installer proved more than a password does. The setup
// token is printed to this process's log, so they can already read the process,
// and what they decided with it is where every account and ticket will be kept. Sending them on to find the documented initial password and type it into
// a sign-in form establishes nothing that has not just been established - and it
// is the step that puts "changeme123" in front of a person as something to
// remember.
//
// So this is a third caller of OpenSession, beside a password and a passkey, and
// the identity it establishes is established by the caller: the handler checks
// the setup token, and this checks that the installation has never been taken
// into use.
//
// That second condition is the whole of the safety here, and it is deliberately
// the one the documented password already turns on: while that password opens
// the account, and opens it alone, the account is reachable by anybody who has
// read the README - so a token that opens it as well grants nothing new. The
// moment a real password is chosen or a second factor enrolled, both doors close
// together, and a reset to another password does not open this one again.
func (s *SessionService) OpenFirstSession(ctx context.Context) (*LoginResult, error) {
	user, err := s.users.GetByEmail(ctx, SystemUserEmail)
	if err != nil {
		return nil, apperror.Conflictf("this installation has no built-in administrator").
			WithCode("noBuiltInAdmin")
	}

	// Asked of the password itself and of the second factor, not of the flag that
	// says a password is still to be chosen: an administrator resetting the
	// built-in password sets that flag again, and the token - which the log shows
	// - then opened the account without the password just set and past the second
	// factor its owner had enrolled.
	opensAlone := user.MustChangePassword && !user.TOTPEnabled &&
		security.VerifyPassword(user.PasswordHash, SystemUserPassword)

	if !opensAlone {
		return nil, apperror.Conflictf(
			"this installation has already been taken into use; sign in with the " +
				"password that was chosen for it").
			WithCode("installationAlreadyInUse")
	}

	return s.OpenSession(ctx, user)
}

// OpenSession issues a session for a user whose identity has already been
// established.
//
// Split out of Login because a password is not the only way to establish it: a
// passkey signature does the same, and the session that follows has to be
// identical in every respect - same lifetime, same storage, same principal.
// Two code paths building sessions would eventually build two different ones.
//
// It performs no authentication of its own, so every caller has to have done
// that first.
func (s *SessionService) OpenSession(ctx context.Context, user *model.User) (*LoginResult, error) {
	return s.open(ctx, user, nil)
}

// OpenSessionForToken issues a session in exchange for one of the user's personal
// tokens, which is how the Android app signs in. It is OpenSession's session in
// every respect but two, and both make it end with the token: it is recorded as
// the token's, so taking the token back ends it, and it lasts no longer than the
// token does. Like OpenSession it authenticates nothing - the caller resolved the
// token.
func (s *SessionService) OpenSessionForToken(
	ctx context.Context,
	user *model.User,
	apiToken *model.APIToken,
) (*LoginResult, error) {
	return s.open(ctx, user, apiToken)
}

// open builds every session there is, for the reason OpenSession gives; apiToken
// is nil for every sign-in but a token's.
func (s *SessionService) open(ctx context.Context, user *model.User, apiToken *model.APIToken) (*LoginResult, error) {
	// Before anything is written: an account out of use is refused here however
	// its owner proved who they are, and leaves no session behind.
	principal, err := s.auth.principalFor(ctx, user)
	if err != nil {
		return nil, err
	}

	token, err := security.NewSessionToken()
	if err != nil {
		return nil, apperror.Internal(err)
	}

	now := time.Now()
	session := &model.Session{
		TokenHash: security.HashToken(token),
		UserID:    user.ID,
		CreatedAt: now,
		ExpiresAt: now.Add(s.sessionLifetime(ctx)),

		// A session nobody ever uses is as idle as one abandoned after a day's
		// work, so the clock starts here rather than at the first request.
		LastSeenAt: now,
	}

	if apiToken != nil {
		session.APITokenID = apiToken.ID

		if apiToken.ExpiresAt != nil && apiToken.ExpiresAt.Before(session.ExpiresAt) {
			session.ExpiresAt = *apiToken.ExpiresAt
		}
	}

	if err := s.sessions.Save(ctx, session); err != nil {
		return nil, err
	}

	return &LoginResult{Token: token, ExpiresAt: session.ExpiresAt, Principal: principal}, nil
}

// errDirectoryUnanswered marks a sign-in the directory could not answer, so it
// is counted apart from one the database could not.
var errDirectoryUnanswered = errors.New("the directory did not answer")

// signInFailureOf says why a sign-in was refused, for the metric.
//
// Counted apart, because they mean different things to whoever is looking: a
// rising "credentials" is somebody working through a password list, a rising
// "directory" a directory that has stopped answering, and a rising "database"
// this installation's own database - the last two turn away people whose
// passwords are perfectly good.
func signInFailureOf(err error) string {
	switch {
	case errors.Is(err, errDirectoryUnanswered):
		return SignInFailureDirectory
	case apperror.KindOf(err) == apperror.KindInternal:
		return SignInFailureDatabase
	default:
		return SignInFailureCredentials
	}
}

// resolveUser finds the account behind the credentials, consulting the
// directory first when one is configured.
func (s *SessionService) resolveUser(ctx context.Context, email, password string) (*model.User, error) {
	invalid := apperror.Invalidf("invalid credentials").WithCode("invalidCredentials")

	local, localErr := s.users.GetByEmail(ctx, normalizeEmail(email))

	// A lookup that failed is not an address nobody holds. Read as one, it was
	// refused as a wrong password - unlogged, and counted where a password list
	// is - while the database had simply stopped answering.
	if localErr != nil && apperror.KindOf(localErr) != apperror.KindNotFound {
		return nil, localErr
	}

	// The built-in administrator is authenticated locally and only locally. It
	// exists so an installation always has a way back in, which it would not be
	// if whoever controls the directory could take it over by creating an entry
	// with this address.
	systemAccount := localErr == nil && local.IsSystem

	if !systemAccount && s.external != nil && s.external.Enabled() {
		directoryUser, ok, err := s.external.Authenticate(ctx, email, password)
		if err != nil {
			return nil, apperror.Internal(fmt.Errorf("%w: %w", errDirectoryUnanswered, err))
		}

		if ok {
			return s.provisionExternal(ctx, directoryUser)
		}
	}

	// What there is to check against, which is nothing at all in three of the
	// four cases: no such address, an account the directory owns and this holds
	// no usable password for, or an account with no password set.
	//
	// Nothing is still checked. VerifyPassword spends the same time on an empty
	// hash as on a real one, and that time is the entire cost of a sign-in -
	// bcrypt is tens of milliseconds and everything around it is one. Returning
	// before it, as this did, refused an address nobody holds in a millisecond
	// and a real one in sixty. Same status, same sentence, and a gap wide enough
	// to read a staff list out of with one request per guess.
	//
	// A directory-backed account was the same tell in a quieter form: it says
	// which of the addresses that do exist are managed elsewhere.
	stored := ""
	if localErr == nil && !local.IsExternal {
		stored = local.PasswordHash
	}

	matches := security.VerifyPassword(stored, password)

	// Judged after, in the order that keeps the dereference safe: IsExternal is
	// only read when there is a local account to read it from.
	if localErr != nil || local.IsExternal || !matches {
		return nil, invalid
	}

	return local, nil
}

// Resolve turns a session token from a cookie into its principal, and counts the
// request as the session being used.
func (s *SessionService) Resolve(ctx context.Context, token string) (*Principal, error) {
	return s.resolve(ctx, token, true)
}

// ResolveUnattended is Resolve for a request the page made by itself - a check
// on a timer, a stream reconnecting: held to the session's bounds like any other
// request, and not counted as anybody being there.
//
// Counted, those kept every session that had a page open and in view, so the
// idle timeout never ended the one it is for: a screen left open at lunch.
func (s *SessionService) ResolveUnattended(ctx context.Context, token string) (*Principal, error) {
	return s.resolve(ctx, token, false)
}

func (s *SessionService) resolve(ctx context.Context, token string, inUse bool) (*Principal, error) {
	noSession := apperror.Invalidf("no session").WithCode("noSession")

	if token == "" {
		return nil, noSession
	}

	session, err := s.sessions.Get(ctx, security.HashToken(token))
	if err != nil {
		return nil, missingOr(err, noSession)
	}

	now := time.Now()

	// Two different questions, and both end the session.
	//
	// The lifetime is absolute and starts at the sign-in: a bound on how long one
	// act of proving who you are is worth. Idleness is measured from the last use
	// and asks whether anybody is still there - a person working all morning keeps
	// their session, and the same person going home at noon loses it.
	idle := s.idleTimeout(ctx)

	if session.Expired(now) || session.Idle(now, idle) {
		// Clean up on the way past, so expired rows do not need the sweep to
		// disappear the moment someone tries to use them.
		_ = s.sessions.Delete(ctx, session.TokenHash)

		return nil, apperror.Invalidf("session expired").WithCode("sessionExpired")
	}

	if inUse {
		s.touch(ctx, session, now, idle)
	}

	user, err := s.users.GetByID(ctx, session.UserID)
	if err != nil {
		return nil, missingOr(err, noSession)
	}

	principal, err := s.auth.principalFor(ctx, user)
	if err != nil {
		return nil, err
	}

	principal.SignedInAt = session.CreatedAt

	return principal, nil
}

// idleTimeout is how long a session may go unused, or zero for no limit.
func (s *SessionService) idleTimeout(ctx context.Context) time.Duration {
	if s.limits == nil {
		return 0
	}

	return s.limits.SessionIdle(ctx)
}

// maxTouchInterval is the coarsest the recorded last-use is ever allowed to get.
//
// Not every request. Resolve runs on all of them, and a write per request turns
// reading a screen into a stream of updates to one row - the contention alone
// would cost more than the feature.
const maxTouchInterval = time.Minute

// touchInterval is how stale the recorded last-use may get before it is written
// again.
//
// Half the timeout, capped at a minute. The cap alone was the first attempt and
// it was wrong: with a timeout shorter than the interval, a session in constant
// use is never written down at all, so it goes on looking untouched since the
// sign-in and is ended while somebody is working in it. Which is not a
// theoretical shortness - it is what the case for this uses, and what an
// installation trying the feature out would set first.
//
// Half rather than the whole, so a request arriving just before the deadline
// still leaves a written record on the near side of it.
func touchInterval(idle time.Duration) time.Duration {
	if idle <= 0 || idle/2 > maxTouchInterval {
		return maxTouchInterval
	}

	return idle / 2
}

// touch records that the session is in use, without writing on every request.
//
// Failures are ignored on purpose. This is bookkeeping for a timeout, not the
// request somebody made: refusing to serve a screen because a timestamp could
// not be updated would turn a slow database into an outage.
func (s *SessionService) touch(
	ctx context.Context, session *model.Session, now time.Time, idle time.Duration,
) {
	if now.Sub(session.LastSeenAt) < touchInterval(idle) {
		return
	}

	_ = s.sessions.Touch(ctx, session.TokenHash, now)
}

// Logout ends one session.
func (s *SessionService) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}

	return s.sessions.Delete(ctx, security.HashToken(token))
}

// LogoutOthers ends every session of a user but the one the token belongs to.
//
// For somebody changing their own password: the other devices lose access, which
// is the point, and the one they are holding does not - it just proved it knows
// the old password, and signing it out mid-wizard achieves nothing but a second
// sign-in.
func (s *SessionService) LogoutOthers(ctx context.Context, userID uint, token string) error {
	if token == "" {
		// No session to keep - a token client, say - so every one of them goes.
		return s.sessions.DeleteForUser(ctx, userID)
	}

	return s.sessions.DeleteForUserExcept(ctx, userID, security.HashToken(token))
}

// PruneExpired removes timed-out sessions.
func (s *SessionService) PruneExpired(ctx context.Context) (int64, error) {
	return s.sessions.DeleteExpired(ctx)
}

// BeginTOTPEnrolment generates a secret and returns what the user needs to add
// the account to an authenticator app.
//
// The secret is stored but not activated: only ConfirmTOTP switches it on,
// after the user has proven they can produce a code from it.
func (s *SessionService) BeginTOTPEnrolment(
	ctx context.Context,
	userID uint,
	issuer string,
) (secret, uri string, err error) {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return "", "", err
	}

	if user.TOTPEnabled {
		return "", "", apperror.Conflictf("two-factor authentication is already enabled").
			WithCode("twoFactorAlreadyOn")
	}

	secret, err = security.NewTOTPSecret()
	if err != nil {
		return "", "", apperror.Internal(err)
	}

	// The secret alone, with the flag left off: an enrolment that is pending, not
	// one that is in force. Only these two columns, so a preference somebody
	// changes while enrolling is not reverted by this.
	if err := s.users.SetTOTP(ctx, user.ID, secret, false); err != nil {
		return "", "", err
	}

	// A new secret starts a new count: the step spent under the old one says
	// nothing about the codes of this one, and keeping it would refuse the first
	// code of an enrolment made in the same half minute as switching off.
	s.spentMu.Lock()
	delete(s.spent, user.ID)
	s.spentMu.Unlock()

	return secret, security.TOTPURI(issuer, user.Email, secret), nil
}

// ConfirmTOTP activates two-factor authentication once the user proves they
// can generate a valid code.
func (s *SessionService) ConfirmTOTP(ctx context.Context, userID uint, code string) error {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}

	if user.TOTPSecret == "" {
		return apperror.Conflictf("start the two-factor setup first").WithCode("twoFactorNotStarted")
	}

	if err := s.spendTOTP(user, code); err != nil {
		return err
	}

	// The same secret, now in force.
	return s.users.SetTOTP(ctx, user.ID, user.TOTPSecret, true)
}

// DisableTOTP turns two-factor authentication off again. The current code is
// required, so someone at an unlocked screen cannot silently remove it.
func (s *SessionService) DisableTOTP(ctx context.Context, userID uint, code string) error {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}

	if !user.TOTPEnabled {
		return apperror.Conflictf("two-factor authentication is not enabled").WithCode("twoFactorNotOn")
	}

	if err := s.spendTOTP(user, code); err != nil {
		return err
	}

	// Off, and the secret gone with it: a secret left behind would sign somebody
	// in again the moment the flag was flipped back.
	return s.users.SetTOTP(ctx, user.ID, "", false)
}
