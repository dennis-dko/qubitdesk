package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// refusedWith reports whether err is a refusal carrying code.
func refusedWith(err error, code string) bool {
	detail, ok := apperror.Detail(err)

	return ok && detail.Code == code
}

// An account taken out of use keeps standing so until somebody puts it back:
// deactivated, then locked to the end of a day, then active again - and the
// moment it first left use is kept through the change from one to the other.
func TestAnAccountCanBeDeactivatedLockedAndActivatedAgain(t *testing.T) {
	f := newFixture(t)
	everyday := f.role(t, "user", model.PermTimesheetWriteOwn)
	admin := f.user(t, "chief@example.com", everyday.ID, false)
	user := f.user(t, "leaver@example.com", everyday.ID, false)
	ctx := context.Background()

	deactivated, err := f.userDomain.SetAccess(ctx, admin, user.ID, model.AccessDeactivated, nil, "UTC")
	if err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	if got := deactivated.AccessAt(time.Now()); got != model.AccessDeactivated || deactivated.DeactivatedAt == nil {
		t.Fatalf("the account stands %q since %v, want deactivated since now", got, deactivated.DeactivatedAt)
	}

	since := *deactivated.DeactivatedAt
	lastDay := model.CalendarDay(time.Now().AddDate(0, 0, 10))

	locked, err := f.userDomain.SetAccess(ctx, admin, user.ID, model.AccessLocked, &lastDay, "Europe/Berlin")
	if err != nil {
		t.Fatalf("lock: %v", err)
	}

	berlin, _ := time.LoadLocation("Europe/Berlin")

	if locked.AccessAt(time.Now()) != model.AccessLocked || locked.LockedUntil == nil ||
		!locked.LockedUntil.Equal(model.LockEnd(lastDay, berlin)) {
		t.Errorf("the account is %q until %v, want locked to the end of %v in Berlin",
			locked.AccessAt(time.Now()), locked.LockedUntil, lastDay)
	}

	if !locked.DeactivatedAt.Equal(since) {
		t.Errorf("turning the deactivation into a lock dated it to %v, want %v as before", locked.DeactivatedAt, since)
	}

	active, err := f.userDomain.SetAccess(ctx, admin, user.ID, model.AccessActive, nil, "UTC")
	if err != nil {
		t.Fatalf("activate: %v", err)
	}

	if active.AccessAt(time.Now()) != model.AccessActive || active.DeactivatedAt != nil || active.LockedUntil != nil {
		t.Errorf("the account activated again stands %q, deactivated %v until %v",
			active.AccessAt(time.Now()), active.DeactivatedAt, active.LockedUntil)
	}
}

// The built-in administrator is the guaranteed way back into an installation,
// and nobody takes their own account out of use.
func TestTheBuiltInAdministratorAndOnesOwnAccountStayInUse(t *testing.T) {
	f := newFixture(t)
	admin := f.role(t, "admin", model.AllPermissions()...)
	system := f.user(t, "admin@local", admin.ID, true)
	chief := f.user(t, "chief@example.com", admin.ID, false)
	ctx := context.Background()

	for _, c := range []struct {
		name   string
		actor  *model.User
		target *model.User
		code   string
	}{
		{"the built-in administrator", chief, system, "cannotDeactivateBuiltInAdmin"},
		{"one's own account", chief, chief, "cannotDeactivateOwnAccount"},
	} {
		_, err := f.userDomain.SetAccess(ctx, c.actor, c.target.ID, model.AccessDeactivated, nil, "UTC")
		if !refusedWith(err, c.code) {
			t.Errorf("%s: taking it out of use answered %v, want %s", c.name, err, c.code)
		}

		after, err := f.users.GetByID(ctx, c.target.ID)
		if err != nil {
			t.Fatalf("read %s: %v", c.name, err)
		}

		if after.AccessAt(time.Now()) != model.AccessActive {
			t.Errorf("%s stands %q after the refusal", c.name, after.AccessAt(time.Now()))
		}
	}
}

// A lock is set by the last day it lasts, which it needs and which may be today
// but not a day already over - and nothing but the three ways an account stands
// is taken.
func TestALockNeedsALastDayThatIsNotOver(t *testing.T) {
	f := newFixture(t)
	everyday := f.role(t, "user", model.PermTimesheetWriteOwn)
	admin := f.user(t, "chief@example.com", everyday.ID, false)
	user := f.user(t, "worker@example.com", everyday.ID, false)
	ctx := context.Background()

	past := model.CalendarDay(time.Now().AddDate(0, 0, -2))
	today := model.CalendarDay(time.Now().UTC())

	for _, c := range []struct {
		name    string
		access  model.Access
		lastDay *time.Time
		code    string
	}{
		{"a lock with no last day", model.AccessLocked, nil, "lockNeedsALastDay"},
		{"a lock that is already over", model.AccessLocked, &past, "lockEndsInThePast"},
		{"a way of standing there is none of", model.Access("suspended"), nil, "unknownAccess"},
	} {
		if _, err := f.userDomain.SetAccess(ctx, admin, user.ID, c.access, c.lastDay, "UTC"); !refusedWith(err, c.code) {
			t.Errorf("%s answered %v, want %s", c.name, err, c.code)
		}
	}

	locked, err := f.userDomain.SetAccess(ctx, admin, user.ID, model.AccessLocked, &today, "UTC")
	if err != nil {
		t.Fatalf("a lock until the end of today was refused: %v", err)
	}

	if locked.AccessAt(time.Now()) != model.AccessLocked {
		t.Errorf("a lock until the end of today stands %q", locked.AccessAt(time.Now()))
	}
}

// Taking an account out of use is SetAccess's alone: an update carrying the row
// read before it - a name corrected, a role moved - leaves it out of use.
func TestAnUpdateFromAnEarlierReadLeavesTheAccountOutOfUse(t *testing.T) {
	f := newFixture(t)
	everyday := f.role(t, "user", model.PermTimesheetWriteOwn)
	admin := f.user(t, "chief@example.com", everyday.ID, false)
	user := f.user(t, "leaver@example.com", everyday.ID, false)
	ctx := context.Background()

	earlier, err := f.users.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	if _, err := f.userDomain.SetAccess(ctx, admin, user.ID, model.AccessDeactivated, nil, "UTC"); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	earlier.Name = "Somebody Renamed"

	if err := f.users.SetIdentity(ctx, earlier); err != nil {
		t.Fatalf("rename: %v", err)
	}

	if err := f.users.SetRole(ctx, earlier); err != nil {
		t.Fatalf("move to a role: %v", err)
	}

	after, err := f.users.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	if after.AccessAt(time.Now()) != model.AccessDeactivated {
		t.Errorf("an update from the row read before the deactivation left the account %q", after.AccessAt(time.Now()))
	}
}

// What an administrator sets is theirs: an account the directory took out of use
// and an administrator then deactivates is no longer the directory's to put back.
func TestAnAdministratorsChoiceIsNotTheDirectorysToUndo(t *testing.T) {
	f := newFixture(t)
	everyday := f.role(t, "user", model.PermTimesheetWriteOwn)
	admin := f.user(t, "chief@example.com", everyday.ID, false)
	user := f.user(t, "switched.off@example.com", everyday.ID, false)
	ctx := context.Background()

	since := time.Now().Add(-time.Hour)

	if err := f.users.SetAccess(ctx, &model.User{ID: user.ID, DeactivatedAt: &since, DeactivatedByDirectory: true}); err != nil {
		t.Fatalf("switch it off as a run would: %v", err)
	}

	after, err := f.userDomain.SetAccess(ctx, admin, user.ID, model.AccessDeactivated, nil, "UTC")
	if err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	if after.DeactivatedByDirectory {
		t.Error("an administrator's deactivation is still marked as the directory's, which a run would undo")
	}
}
