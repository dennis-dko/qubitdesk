package service_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// These tests all guard one property: an account is recognised by the
// identifier the directory assigned it, not by its mail address. Matching on
// the address means a rename reads as "this person left and a stranger
// arrived" - and the departure half of that deletes their recorded hours.

// externalUserWithID creates a directory-backed account that already carries
// the directory's identifier.
func externalUserWithID(t *testing.T, f *fixture, email, externalID string) uint {
	t.Helper()

	id := externalUser(t, f, email)

	user, err := f.userRepo.GetByID(context.Background(), id)
	if err != nil {
		t.Fatalf("read back %s: %v", email, err)
	}

	user.ExternalID = externalID

	if err := f.userRepo.SetDirectoryEntry(context.Background(), user); err != nil {
		t.Fatalf("store identifier for %s: %v", email, err)
	}

	return id
}

// The whole point of the identifier: the address changed upstream, the person
// did not.
func TestSyncFollowsARenamedMailbox(t *testing.T) {
	f := newSyncFixture(t, 0.5)
	id := externalUserWithID(t, f.fixture, "maiden.name@example.com", "uuid-1")

	// Same entry, new address.
	f.directory.users = []service.ExternalUser{
		{ID: "uuid-1", Email: "married.name@example.com", Name: "Sam Taylor"},
	}

	report, err := f.sync.Sync(context.Background())
	if err != nil {
		t.Fatalf("sync: %v", err)
	}

	if len(report.Candidates) != 0 {
		t.Fatalf("a rename is not a departure, but %+v was marked for deletion", report.Candidates)
	}

	if len(f.purger.purged) != 0 {
		t.Error("a rename must not delete the account or its recorded hours")
	}

	if _, err := f.userRepo.GetByID(context.Background(), id); err != nil {
		t.Errorf("the account must survive a rename: %v", err)
	}
}

// The rename must not create a second account under the new address either -
// that would split one person's hours across two logins.
func TestSyncDoesNotDuplicateARenamedAccount(t *testing.T) {
	f := newSyncFixture(t, 0.5)
	externalUserWithID(t, f.fixture, "maiden.name@example.com", "uuid-1")

	f.directory.users = []service.ExternalUser{
		{ID: "uuid-1", Email: "married.name@example.com"},
	}

	report, err := f.sync.Sync(context.Background())
	if err != nil {
		t.Fatalf("sync: %v", err)
	}

	if len(report.Created) != 0 {
		t.Errorf("the renamed entry is already known, but %+v was created", report.Created)
	}
}

// Losing the identifier is the dangerous direction: an account that has one
// must not silently fall back to the address, or a reused mailbox would keep a
// departed person's account alive.
func TestSyncDeletesWhenTheIdentifierIsGoneEvenIfTheAddressRemains(t *testing.T) {
	f := newSyncFixture(t, 1.0)
	left := externalUserWithID(t, f.fixture, "shared@example.com", "uuid-departed")

	// The address is still in the directory, but it now belongs to a different
	// entry - a successor who inherited the mailbox.
	f.directory.users = []service.ExternalUser{
		{ID: "uuid-successor", Email: "shared@example.com"},
	}

	report, err := f.sync.Sync(context.Background())
	if err != nil {
		t.Fatalf("sync: %v", err)
	}

	if len(report.Deleted) != 1 || report.Deleted[0].UserID != left {
		t.Fatalf("the departed account should be removed, got %+v", report.Deleted)
	}
}

// Installations that predate the identifier have accounts without one. They
// must keep working on the mail address until a sign-in adopts an identifier.
func TestSyncStillMatchesAccountsWithoutAnIdentifier(t *testing.T) {
	f := newSyncFixture(t, 0.5)
	legacy := externalUser(t, f.fixture, "legacy@example.com")

	f.directory.users = []service.ExternalUser{
		{ID: "uuid-1", Email: "legacy@example.com"},
	}

	report, err := f.sync.Sync(context.Background())
	if err != nil {
		t.Fatalf("sync: %v", err)
	}

	if len(report.Candidates) != 0 {
		t.Fatalf("an account without an identifier must match on its address, got %+v", report.Candidates)
	}

	if len(report.Created) != 0 {
		t.Errorf("the account already exists, but %+v was created", report.Created)
	}

	if _, err := f.userRepo.GetByID(context.Background(), legacy); err != nil {
		t.Errorf("the legacy account must survive: %v", err)
	}
}

// A directory that answers without identifiers is matched on the address, even
// for an account that already has one.
//
// Clearing the identifier attribute on the settings screen - whose placeholder
// reads "entryUUID", so an empty box looks like the default - makes every entry
// arrive with no identifier, and the setting says the synchronisation then
// matches on the mail address. It did so only for accounts that had never had an
// identifier. One that had was looked up by it alone, found nowhere, and marked
// as departed with its hours, while its entry was in the answer under the same
// address: with half the accounts older than identifiers, the ratio guard let
// the other half go. An entry that carries no identifier cannot be a successor
// who inherited the mailbox, because nothing says it is a different entry.
func TestSyncMatchesOnTheAddressWhenTheDirectorySendsNoIdentifier(t *testing.T) {
	f := newSyncFixture(t, 0.5)
	identified := externalUserWithID(t, f.fixture, "identified@example.com", "uuid-1")
	externalUser(t, f.fixture, "legacy@example.com")

	f.directory.users = []service.ExternalUser{
		{Email: "identified@example.com"},
		{Email: "legacy@example.com"},
	}

	report, err := f.sync.Sync(context.Background())
	if err != nil {
		t.Fatalf("sync: %v", err)
	}

	if len(report.Candidates) != 0 {
		t.Errorf("both accounts are in the directory, but %+v was marked for deletion",
			report.Candidates)
	}

	if _, err := f.userRepo.GetByID(context.Background(), identified); err != nil {
		t.Errorf("the account the directory still holds was deleted: %v", err)
	}
}

// ---------------------------------------------------------------- sign-in

// stubSessions is enough of a session store for a sign-in to complete; the
// tests below care about the account it resolves to, not about the session.
type stubSessions struct {
	mu    sync.Mutex
	items map[string]*model.Session
}

func newStubSessions() *stubSessions {
	return &stubSessions{items: make(map[string]*model.Session)}
}

func (s *stubSessions) Save(_ context.Context, session *model.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.items[session.TokenHash] = session

	return nil
}

func (s *stubSessions) Get(_ context.Context, tokenHash string) (*model.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.items[tokenHash]
	if !ok {
		return nil, apperror.NotFound("session", tokenHash)
	}

	return session, nil
}

// Touch records that the session was used, which is what the idle timeout
// measures against.
func (s *stubSessions) Touch(_ context.Context, tokenHash string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if session, ok := s.items[tokenHash]; ok {
		session.LastSeenAt = at
	}

	return nil
}

func (s *stubSessions) Delete(_ context.Context, tokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.items, tokenHash)

	return nil
}

// DeleteForUserExcept keeps one session and drops the rest, which is what a
// self-initiated password change does.
func (s *stubSessions) DeleteForUserExcept(
	_ context.Context,
	userID uint,
	keepTokenHash string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for hash, session := range s.items {
		if session.UserID == userID && hash != keepTokenHash {
			delete(s.items, hash)
		}
	}

	return nil
}

func (s *stubSessions) DeleteOpenedBy(_ context.Context, tokenID, userID uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for hash, session := range s.items {
		if session.APITokenID == tokenID && session.UserID == userID {
			delete(s.items, hash)
		}
	}

	return nil
}

func (s *stubSessions) DeleteForUser(_ context.Context, userID uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for hash, session := range s.items {
		if session.UserID == userID {
			delete(s.items, hash)
		}
	}

	return nil
}

func (s *stubSessions) DeleteExpired(context.Context) (int64, error) { return 0, nil }

// fakeAuthenticator answers a sign-in with a fixed directory entry.
type fakeAuthenticator struct{ user *service.ExternalUser }

func (a *fakeAuthenticator) Enabled() bool { return true }

func (a *fakeAuthenticator) Authenticate(
	context.Context, string, string,
) (*service.ExternalUser, bool, error) {
	return a.user, true, nil
}

// newSessionFixture wires a session service that authenticates against the
// given directory entry.
func newSessionFixture(t *testing.T, directoryUser *service.ExternalUser) (*fixture, *service.SessionService) {
	t.Helper()

	f := newFixture(t)
	sessions := service.NewSessionService(f.userRepo, f.roleRepo, newStubSessions(),
		f.auth, time.Hour).
		WithExternalAuth(&fakeAuthenticator{user: directoryUser}, []string{model.RoleTicketAgentBase})

	return f, sessions
}

// A first sign-in records the identifier, so the next rename can be followed.
func TestFirstSignInRecordsTheIdentifier(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		ID: "uuid-1", Email: "new.hire@example.com", Name: "New Hire",
	})

	if _, err := sessions.Login(context.Background(), "new.hire@example.com", "anything", ""); err != nil {
		t.Fatalf("login: %v", err)
	}

	created, err := f.userRepo.GetByEmail(context.Background(), "new.hire@example.com")
	if err != nil {
		t.Fatalf("the account should have been provisioned: %v", err)
	}

	if created.ExternalID != "uuid-1" {
		t.Errorf("expected the identifier to be stored, got %q", created.ExternalID)
	}
}

// An account created before identifiers were recorded adopts one on the next
// sign-in, without becoming a second account.
func TestSignInAdoptsTheIdentifierForAnOlderAccount(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		ID: "uuid-1", Email: "legacy@example.com",
	})

	existing := externalUser(t, f, "legacy@example.com")

	if _, err := sessions.Login(context.Background(), "legacy@example.com", "anything", ""); err != nil {
		t.Fatalf("login: %v", err)
	}

	adopted, err := f.userRepo.GetByID(context.Background(), existing)
	if err != nil {
		t.Fatalf("the account must still exist: %v", err)
	}

	if adopted.ExternalID != "uuid-1" {
		t.Errorf("expected the identifier to be adopted, got %q", adopted.ExternalID)
	}

	all, err := f.userRepo.GetAll(context.Background())
	if err != nil {
		t.Fatalf("list users: %v", err)
	}

	if count := countWithEmail(all, "legacy@example.com"); count != 1 {
		t.Errorf("expected one account for the address, found %d", count)
	}
}

// Signing in after a rename lands on the same account, and the stored address
// follows the directory rather than staying stale.
func TestSignInAfterARenameKeepsTheSameAccount(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		ID: "uuid-1", Email: "married.name@example.com", Name: "Sam Taylor",
	})

	existing := externalUserWithID(t, f, "maiden.name@example.com", "uuid-1")

	result, err := sessions.Login(context.Background(), "married.name@example.com", "anything", "")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	if result.Principal.User.ID != existing {
		t.Fatalf("expected to sign in as the existing account %d, got %d",
			existing, result.Principal.User.ID)
	}

	updated, err := f.userRepo.GetByID(context.Background(), existing)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	if updated.Email != "married.name@example.com" {
		t.Errorf("expected the stored address to follow the directory, got %q", updated.Email)
	}

	if updated.Name != "Sam Taylor" {
		t.Errorf("expected the stored name to follow the directory, got %q", updated.Name)
	}
}

// Whoever is given a mailbox somebody had before them is not given that person's
// account with it.
//
// The address found an account recording another entry's identifier, and the
// sign-in took it over and wrote the newcomer's identifier into it: measured with
// a probe against a real directory, the successor landed in the predecessor's
// account and everything it had done. A run reads the same pair as a departure
// and an arrival.
// The refusal covers anybody who can write an entry with somebody else's address
// into the directory as well, which is the same act done on purpose.
func TestAMailboxPassedOnDoesNotPassTheAccountOnWithIt(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		ID: "uuid-successor", Email: "office@example.com", Name: "New Person",
	})

	predecessor := externalUserWithID(t, f, "office@example.com", "uuid-predecessor")

	_, err := sessions.Login(context.Background(), "office@example.com", "anything", "")
	if !hasCode(err, "accountOfAnotherEntry") {
		t.Fatalf("the successor's sign-in answered %v, want a refusal naming the other entry", err)
	}

	unchanged, err := f.userRepo.GetByID(context.Background(), predecessor)
	if err != nil {
		t.Fatalf("the predecessor's account must still exist: %v", err)
	}

	if unchanged.ExternalID != "uuid-predecessor" || unchanged.Name == "New Person" {
		t.Errorf("the refused sign-in still rewrote the account: identifier %q, name %q",
			unchanged.ExternalID, unchanged.Name)
	}
}

// An entry that carries no identifier still signs in by its address, as a run
// still finds it by its address: with the identifier attribute cleared, every
// entry arrives that way, and its silence says nothing about who it is.
func TestAnEntryWithoutAnIdentifierStillSignsInByItsAddress(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		Email: "office@example.com",
	})

	existing := externalUserWithID(t, f, "office@example.com", "uuid-recorded")

	result, err := sessions.Login(context.Background(), "office@example.com", "anything", "")
	if err != nil {
		t.Fatalf("an entry without an identifier was refused its account: %v", err)
	}

	if result.Principal.User.ID != existing {
		t.Errorf("signed in as %d, want the account under the address, %d",
			result.Principal.User.ID, existing)
	}
}

func countWithEmail(users []*model.User, email string) int {
	var count int

	for _, user := range users {
		if user.Email == email {
			count++
		}
	}

	return count
}

// localUserWithRole creates an ordinary local account - a password, no
// directory behind it - in the named role.
func localUserWithRole(t *testing.T, f *fixture, email, role string) uint {
	t.Helper()

	created, err := f.users.CreateUser(context.Background(), command.CreateUserCommand{
		Name: email, Email: email, Role: role, Password: "a-password-of-their-own",
	})
	if err != nil {
		t.Fatalf("create %s: %v", email, err)
	}

	return created.Result.ID
}

// A directory entry must not be able to become an administrator of this
// installation by naming one.
//
// Matching a directory entry to a local account by its mail address is how an
// installation moves from local passwords to a directory without anybody losing
// their hours, so it stays. What it must not carry with it is the installation
// itself: whoever can write to the directory - a helpdesk account in a company
// directory, say - could create an entry with an administrator's address and
// sign in as them, holding every right that account holds.
//
// The built-in administrator was already refused for exactly this reason. It is
// not the only account that administers, and the others were being adopted.
func TestADirectoryEntryCannotClaimAnAdministratorsAccount(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		ID: "uuid-intruder", Email: "chief@example.com", Name: "Not Them",
	})

	admin := localUserWithRole(t, f, "chief@example.com", model.RoleSuperuser)

	if _, err := sessions.Login(context.Background(), "chief@example.com", "anything", ""); err == nil {
		t.Fatal("the directory signed in as a local administrator")
	}

	unchanged, err := f.userRepo.GetByID(context.Background(), admin)
	if err != nil {
		t.Fatalf("the account must still exist: %v", err)
	}

	if unchanged.ExternalID != "" {
		t.Errorf("the directory stamped its identifier on an administrator: %q", unchanged.ExternalID)
	}
}

// The same for somebody who can edit roles, which is the installation by
// another route: tick settings:manage on a role and assign it to yourself.
func TestADirectoryEntryCannotClaimARoleEditorsAccount(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		ID: "uuid-intruder", Email: "editor@example.com",
	})

	customRole(t, f, "role-editor", model.PermRoleRead, model.PermRoleWrite)
	localUserWithRole(t, f, "editor@example.com", "role-editor")

	if _, err := sessions.Login(context.Background(), "editor@example.com", "anything", ""); err == nil {
		t.Fatal("the directory signed in as somebody who can grant themselves the installation")
	}
}

// And for somebody who can change accounts, which is the installation by a third
// route: give yourself the admin role.
func TestADirectoryEntryCannotClaimAnAccountEditorsAccount(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		ID: "uuid-intruder", Email: "accounts@example.com",
	})

	customRole(t, f, "account-editor", model.PermUserRead, model.PermUserWrite)
	localUserWithRole(t, f, "accounts@example.com", "account-editor")

	if _, err := sessions.Login(context.Background(), "accounts@example.com", "anything", ""); err == nil {
		t.Fatal("the directory signed in as somebody who can hand themselves the admin role")
	}
}

// Nor an account holding any other right beyond an agent's work, each on its
// own: every right of model.AllPermissions that model.AgentPermissions does not
// hold, so that a right added later is asked about without anybody remembering
// to.
//
// Reading every account, reading the roles and deleting an account are not the
// installation, but they are not the work either - the six rights of the
// administration, decided by the maintainer on 2026-12-03 for the time
// recording this was cloned from, whose managers' team rights followed the same
// day. Here the rights that set up how every ticket is worked on are that kind
// of right: whoever writes an entry naming such an account's address would hold
// the automation, the queues' access or the mailboxes' passwords.
func TestADirectoryEntryCannotClaimAnAccountHoldingARightBeyondItsOwnWork(t *testing.T) {
	refused := func(t *testing.T, what, role string, permissions ...string) {
		t.Helper()

		f, sessions := newSessionFixture(t, &service.ExternalUser{
			ID: "uuid-intruder", Email: "holder@example.com",
		})

		if len(permissions) > 0 {
			customRole(t, f, role, permissions...)
		}

		holder := localUserWithRole(t, f, "holder@example.com", role)

		if _, err := sessions.Login(context.Background(), "holder@example.com", "anything", ""); err == nil {
			t.Errorf("the directory signed in as a local account %s", what)
		}

		unchanged, err := f.userRepo.GetByID(context.Background(), holder)
		if err != nil {
			t.Fatalf("the account must still exist: %v", err)
		}

		if unchanged.IsExternal || unchanged.ExternalID != "" {
			t.Errorf("the directory took over a local account %s", what)
		}
	}

	for _, right := range model.AllPermissions() {
		if slices.Contains(model.AgentPermissions(), right) {
			continue
		}

		t.Run(right, func(t *testing.T) {
			refused(t, "holding "+right, "holder", right)
		})
	}
}

// And the migration this is all for still works: an ordinary member of staff
// with a local password is adopted by the directory, keeping their account.
func TestAnOrdinaryLocalAccountIsStillAdoptedByTheDirectory(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		ID: "uuid-staff", Email: "worker@example.com",
	})

	existing := localUserWithRole(t, f, "worker@example.com", model.RoleTicketAgentBase)

	if _, err := sessions.Login(context.Background(), "worker@example.com", "anything", ""); err != nil {
		t.Fatalf("an ordinary account should migrate to the directory: %v", err)
	}

	adopted, err := f.userRepo.GetByID(context.Background(), existing)
	if err != nil {
		t.Fatalf("the account must still exist: %v", err)
	}

	if adopted.ExternalID != "uuid-staff" {
		t.Errorf("expected the identifier to be adopted, got %q", adopted.ExternalID)
	}
}

// An administrator whose account is already directory-backed goes on signing in.
// The rule is about a directory claiming a local account, not about who may
// administer.
func TestAnExternalAdministratorStillSignsIn(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{
		ID: "uuid-admin", Email: "boss@example.com",
	})

	created, err := f.users.CreateUser(context.Background(), command.CreateUserCommand{
		Name: "boss", Email: "boss@example.com", Role: model.RoleSuperuser,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	user, err := f.userRepo.GetByID(context.Background(), created.Result.ID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	user.IsExternal = true
	user.ExternalID = "uuid-admin"

	if err := f.userRepo.SetDirectoryEntry(context.Background(), user); err != nil {
		t.Fatalf("mark external: %v", err)
	}

	if _, err := sessions.Login(context.Background(), "boss@example.com", "anything", ""); err != nil {
		t.Errorf("a directory-backed administrator was refused: %v", err)
	}
}

// Changing the attribute the directory's identifier is read from forgets every
// identifier recorded under the old one, so a run after the change finds the
// people it found before.
//
// The two attributes give the same people different values - an entryUUID is not
// an objectGUID - and kept, every recorded one read as somebody who had left: the
// next run proposed each account whose owner had not signed in since for
// deletion, with their hours, and only the ratio guard stood in the way.
// Forgotten, each account is matched by its address again and records the new
// identifier the next time its owner signs in.
func TestChangingTheIdentifierAttributeKeepsEveryAccountFound(t *testing.T) {
	f := newSyncFixture(t, 1.0)
	settings := service.NewSettingsService(newStubSettings(), f.roleRepo, f.userRepo)

	config := model.DefaultLDAPConfig()
	if err := settings.SaveLDAP(context.Background(), config); err != nil {
		t.Fatalf("store the directory settings: %v", err)
	}

	staying := externalUserWithID(t, f.fixture, "worker@example.com", "uuid-recorded")

	// Saved again unchanged, which the card does whenever anything else on it
	// changes.
	if err := settings.SaveLDAP(context.Background(), config); err != nil {
		t.Fatalf("store the same settings again: %v", err)
	}

	kept, err := f.userRepo.GetByID(context.Background(), staying)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	if kept.ExternalID != "uuid-recorded" {
		t.Errorf("saving the same attribute again forgot the identifier, %q is left", kept.ExternalID)
	}

	config.IDAttribute = "objectGUID"
	if err := settings.SaveLDAP(context.Background(), config); err != nil {
		t.Fatalf("change the identifier attribute: %v", err)
	}

	f.directory.users = []service.ExternalUser{
		{ID: "guid-under-the-new-attribute", Email: "worker@example.com"},
	}

	report, err := f.sync.Sync(context.Background())
	if err != nil {
		t.Fatalf("sync: %v", err)
	}

	if len(report.Deleted) != 0 || len(report.Candidates) != 0 {
		t.Fatalf("the run after the change deleted %+v and proposed %+v, for somebody still in the directory",
			report.Deleted, report.Candidates)
	}
}
