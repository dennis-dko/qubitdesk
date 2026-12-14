package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// takeOutOfUse deactivates an account from an hour ago, until lockedUntil where
// that is set - written straight to the store, as SetAccess would.
func takeOutOfUse(t *testing.T, f *fixture, id uint, lockedUntil *time.Time) {
	t.Helper()

	since := time.Now().Add(-time.Hour)

	if err := f.userRepo.SetAccess(context.Background(), &model.User{
		ID: id, DeactivatedAt: &since, LockedUntil: lockedUntil,
	}); err != nil {
		t.Fatalf("take account %d out of use: %v", id, err)
	}
}

// refusalOf is the code and the values a refusal carries, or nothing.
func refusalOf(err error) (string, []any) {
	detail, ok := apperror.Detail(err)
	if !ok {
		return "", nil
	}

	return detail.Code, detail.Values
}

// An account out of use is told how it stands once its password has matched -
// deactivated, or locked to the end of a day - and only then: a wrong password
// is refused as any wrong password is, so nobody guessing learns that the
// account exists, let alone how it stands. A lock whose day is over lets its
// owner in again without anybody having to lift it.
func TestAnAccountOutOfUseIsToldSoOnceItsPasswordMatches(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := localUserWithRole(t, f, "leaver@example.com", model.RoleUser)

	takeOutOfUse(t, f, id, nil)

	if _, err := f.sessions.Login(ctx, "leaver@example.com", "a-password-of-their-own", ""); err == nil {
		t.Fatal("a deactivated account signed in")
	} else if code, _ := refusalOf(err); code != "accountDeactivated" {
		t.Errorf("a deactivated account with its password was answered %v, want accountDeactivated", err)
	}

	if _, err := f.sessions.Login(ctx, "leaver@example.com", "not-the-password", ""); err == nil {
		t.Fatal("a wrong password signed in")
	} else if code, _ := refusalOf(err); code != "invalidCredentials" {
		t.Errorf("a wrong password for a deactivated account was answered %v, want invalidCredentials", err)
	}

	lastDay := model.CalendarDay(time.Now().UTC().AddDate(0, 0, 5))
	end := model.LockEnd(lastDay, time.UTC)

	takeOutOfUse(t, f, id, &end)

	_, err := f.sessions.Login(ctx, "leaver@example.com", "a-password-of-their-own", "")
	if code, values := refusalOf(err); code != "accountLocked" || len(values) != 1 ||
		values[0] != lastDay.Format(time.DateOnly) {
		t.Errorf("a locked account with its password was answered %q %v, want accountLocked to %s",
			code, values, lastDay.Format(time.DateOnly))
	}

	over := time.Now().Add(-time.Minute)

	takeOutOfUse(t, f, id, &over)

	if _, err := f.sessions.Login(ctx, "leaver@example.com", "a-password-of-their-own", ""); err != nil {
		t.Errorf("an account whose lock is over could not sign in: %v", err)
	}
}

// An account with a second factor is told so straight after its password, not
// asked first for a code that could only lead to the same refusal.
func TestAnAccountOutOfUseIsNotAskedForItsSecondFactor(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := localUserWithRole(t, f, "guarded@example.com", model.RoleUser)

	if err := f.userRepo.SetTOTP(ctx, id, "JBSWY3DPEHPK3PXP", true); err != nil {
		t.Fatalf("enrol a second factor: %v", err)
	}

	takeOutOfUse(t, f, id, nil)

	_, err := f.sessions.Login(ctx, "guarded@example.com", "a-password-of-their-own", "")
	if code, _ := refusalOf(err); code != "accountDeactivated" {
		t.Errorf("a deactivated account with a second factor was answered %v, want accountDeactivated "+
			"before any code is asked for", err)
	}
}

// A session opened while the account was in use opens nothing once it is out of
// use: every request asks again, so nothing has to find and end the session for
// the account to be shut.
func TestASessionOfAnAccountTakenOutOfUseOpensNothing(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := localUserWithRole(t, f, "worker@example.com", model.RoleUser)

	signedIn, err := f.sessions.Login(ctx, "worker@example.com", "a-password-of-their-own", "")
	if err != nil {
		t.Fatalf("sign in: %v", err)
	}

	takeOutOfUse(t, f, id, nil)

	if _, err := f.sessions.Resolve(ctx, signedIn.Token); err == nil {
		t.Error("a session went on working after its account was deactivated")
	}
}

// A personal token, which the Android app signs in with too, opens nothing for an
// account out of use - and opens its account again once the account is back.
func TestATokenOfAnAccountOutOfUseOpensNothing(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	svc := service.NewAPITokenService(&stubTokens{byID: map[uint]*model.APIToken{}}, newStubSessions(), f.userRepo, f.auth)

	// Past the initial password, which a token is refused on.
	user, err := f.userRepo.GetByID(ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}

	if err := f.userRepo.SetPassword(ctx, user.ID, user.PasswordHash, false); err != nil {
		t.Fatal(err)
	}

	issued, err := svc.Create(ctx, f.userID, "ci", 0)
	if err != nil {
		t.Fatal(err)
	}

	takeOutOfUse(t, f, f.userID, nil)

	if _, err := svc.Resolve(ctx, issued.Secret); err == nil {
		t.Error("a token opened its account after the account was deactivated")
	}

	if err := f.userRepo.SetAccess(ctx, &model.User{ID: f.userID}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Resolve(ctx, issued.Secret); err != nil {
		t.Errorf("the token did not open its account once the account was active again: %v", err)
	}
}

// A sign-in through the directory is refused for a local account taken out of
// use, before the directory takes the account over: a refused sign-in leaves the
// account as it found it.
func TestADirectorySignInLeavesAnAccountOutOfUseAsItWas(t *testing.T) {
	f, sessions := newSessionFixture(t, &service.ExternalUser{ID: "uuid-leaver", Email: "leaver@example.com"})
	id := localUserWithRole(t, f, "leaver@example.com", model.RoleUser)

	takeOutOfUse(t, f, id, nil)

	_, err := sessions.Login(context.Background(), "leaver@example.com", "the-directory-password", "")
	if code, _ := refusalOf(err); code != "accountDeactivated" {
		t.Errorf("the directory's sign-in of a deactivated account was answered %v, want accountDeactivated", err)
	}

	after, err := f.userRepo.GetByID(context.Background(), id)
	if err != nil {
		t.Fatalf("the account must still exist: %v", err)
	}

	if after.IsExternal || after.ExternalID != "" {
		t.Error("the refused sign-in let the directory take the account over")
	}
}

// A run keeps an account out of use that its directory no longer holds: that is
// how somebody leaving keeps their hours, deactivated before their entry goes.
func TestTheSynchronisationKeepsAnAccountOutOfUseItsDirectoryNoLongerHolds(t *testing.T) {
	f := newSyncFixture(t, 1)
	leaver := externalUser(t, f.fixture, "leaver@example.com")
	gone := externalUser(t, f.fixture, "gone@example.com")

	takeOutOfUse(t, f.fixture, leaver, nil)

	f.directory.users = []service.ExternalUser{{ID: "kept", Email: "kept@example.com"}}

	report, err := f.sync.Sync(context.Background())
	if err != nil {
		t.Fatalf("sync: %v", err)
	}

	for _, deleted := range report.Deleted {
		if deleted.UserID == leaver {
			t.Error("the run purged a deactivated account its directory no longer holds")
		}
	}

	if _, err := f.userRepo.GetByID(context.Background(), leaver); err != nil {
		t.Errorf("the deactivated account is gone: %v", err)
	}

	if _, err := f.userRepo.GetByID(context.Background(), gone); err == nil {
		t.Error("an account in use that the directory no longer holds was kept, so this case proves nothing")
	}
}

// The address of the calendar of an account out of use is gone: a calendar has
// no screen to show a refusal on.
func TestTheCalendarOfAnAccountOutOfUseIsGone(t *testing.T) {
	f := newFeedFixture(t)
	key := f.subscribe(t)

	takeOutOfUse(t, f.fixture, f.userID, nil)

	f.unread(t, key+".ics", "the calendar of a deactivated account")
}
