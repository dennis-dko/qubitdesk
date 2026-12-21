package service_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/query"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	domainservice "github.com/dennis-dko/qubitdesk/internal/domain/service"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// heldAccountReads holds every read of one account until a second such read
// has come or a moment has passed, so two changes at once each start from the
// account as it was before either wrote.
type heldAccountReads struct {
	repository.UserRepository

	id    uint
	reads atomic.Int32
	both  chan struct{}
}

func holdAccountReadsOf(f *fixture) *heldAccountReads {
	return &heldAccountReads{UserRepository: f.userRepo, id: f.userID, both: make(chan struct{})}
}

func (r *heldAccountReads) GetByID(ctx context.Context, id uint) (*model.User, error) {
	user, err := r.UserRepository.GetByID(ctx, id)

	if id != r.id {
		return user, err
	}

	if r.reads.Add(1) == 2 {
		close(r.both)
	}

	select {
	case <-r.both:
	case <-time.After(300 * time.Millisecond):
	}

	return user, err
}

// A new role and a new password given to one account at the same moment are
// both what the account has afterwards.
//
// Each was written as the whole account read before either had landed, so the
// second write put the first one's field back as it had been: a demotion undone
// by its owner changing their password, or a password that went on opening the
// account after it had been replaced.
func TestARoleAndAPasswordChangedAtOnceKeepBoth(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	if err := f.auth.SetPassword(ctx, f.userID, "the-old-password-1"); err != nil {
		t.Fatalf("give the account a password: %v", err)
	}

	held := holdAccountReadsOf(f)
	roles := domainservice.NewUserDomainService(held, f.roleRepo, f.contactRepo)
	auth := service.NewAuthService(held, f.roleRepo)

	var turn atomic.Int32

	answers := atOnce(func() error {
		if turn.Add(1) == 1 {
			_, err := roles.AssignRoleToUser(ctx, f.userID, model.RoleSuperuser)

			return err
		}

		return auth.ChangePassword(ctx, f.userID, "the-old-password-1", "the-new-password-2")
	})

	for _, err := range answers {
		if err != nil {
			t.Fatalf("change the account: %v", err)
		}
	}

	user, err := f.userRepo.GetByID(ctx, f.userID)
	if err != nil {
		t.Fatalf("read the account: %v", err)
	}

	if user.RoleName != model.RoleSuperuser {
		t.Errorf("the account's role is %q, want %q", user.RoleName, model.RoleSuperuser)
	}

	if !security.VerifyPassword(user.PasswordHash, "the-new-password-2") {
		t.Error("the new password does not open the account")
	}

	if security.VerifyPassword(user.PasswordHash, "the-old-password-1") {
		t.Error("the replaced password still opens the account")
	}
}

// heldRoleMove holds an account's move to a role between finding the role and
// writing the account, until the role's deletion has finished or a moment has
// passed - the gap in which a deletion left the account pointing at a role that
// was gone.
type heldRoleMove struct {
	repository.UserRepository

	found, deleted chan struct{}
}

func (r *heldRoleMove) SetRole(ctx context.Context, user *model.User) error {
	close(r.found)

	select {
	case <-r.deleted:
	case <-time.After(300 * time.Millisecond):
	}

	return r.UserRepository.SetRole(ctx, user)
}

// A role deleted while an account is moved to it leaves no account pointing at
// a role that is gone: the deletion is refused, because by the time it counts
// the role's accounts the account holds it.
//
// The deletion counted the role's accounts and then deleted it, with nothing
// keeping a move out of the gap between finding the role and writing the
// account, so the account was counted as nobody and kept a role that no longer
// existed. PostgreSQL refuses that delete for the key; SQLite and MySQL let it
// through, and the account had no rights at all.
func TestARoleDeletedWhileAnAccountIsMovedToItLeavesNoAccountWithoutOne(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	auditor, err := f.roles.CreateRole(ctx, command.CreateRoleCommand{Name: "auditor", Permissions: []string{model.PermTicketRead}})
	if err != nil {
		t.Fatalf("create a role: %v", err)
	}

	found, deleted := make(chan struct{}), make(chan struct{})
	move := domainservice.NewUserDomainService(
		&heldRoleMove{UserRepository: f.userRepo, found: found, deleted: deleted}, f.roleRepo, f.contactRepo)

	var turn atomic.Int32

	answers := atOnce(func() error {
		if turn.Add(1) == 1 {
			_, err := move.AssignRoleToUser(ctx, f.userID, "auditor")

			return err
		}

		select {
		case <-found:
		case <-time.After(time.Second):
		}

		defer close(deleted)

		return f.roles.DeleteRole(ctx, auditor.ID)
	})

	for _, err := range answers {
		if err != nil && !hasCode(err, "roleStillAssigned") {
			t.Errorf("a deletion or a move failed for another reason: %v", err)
		}
	}

	user, err := f.userRepo.GetByID(ctx, f.userID)
	if err != nil {
		t.Fatalf("read the account: %v", err)
	}

	if _, err := f.roleRepo.GetByID(ctx, user.RoleID); err != nil {
		t.Errorf("the account points at role %d, which is gone: %v", user.RoleID, err)
	}
}

// A change of an account's name or address made to an older version of it is
// refused; sent with no version, it is made.
func TestAChangeMadeToAnOlderVersionOfTheAccountIsRefused(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	opened, err := f.users.GetUser(ctx, query.GetUserQuery{ID: f.userID})
	if err != nil {
		t.Fatalf("open the account: %v", err)
	}

	name := "Dennis K."
	if _, err := f.users.UpdateUser(ctx, command.UpdateUserCommand{
		ID: f.userID, Name: &name, Version: opened.Result.Version,
	}); err != nil {
		t.Fatalf("the first change: %v", err)
	}

	email := "dk@example.com"
	_, err = f.users.UpdateUser(ctx, command.UpdateUserCommand{
		ID: f.userID, Email: &email, Version: opened.Result.Version,
	})
	if !hasCode(err, "changedMeanwhile") {
		t.Fatalf("a change of the version the first one replaced answered %v, want changedMeanwhile", err)
	}

	if _, err := f.users.UpdateUser(ctx, command.UpdateUserCommand{ID: f.userID, Email: &email}); err != nil {
		t.Fatalf("the same change sent with no version: %v", err)
	}
}

// Two changes at once of one version of an account: one is made and the other
// refused.
func TestTwoChangesAtOnceOfOneVersionOfAnAccountMakeOne(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	opened, err := f.users.GetUser(ctx, query.GetUserQuery{ID: f.userID})
	if err != nil {
		t.Fatalf("open the account: %v", err)
	}

	users := service.NewUserApplicationService(holdAccountReadsOf(f), f.roleRepo, f.owned,
		&memoryPurger{users: f.userRepo, owned: f.owned, contacts: f.contactRepo}, f.contactRepo)

	var turn atomic.Int32

	answers := atOnce(func() error {
		name := "First"
		if turn.Add(1) == 2 {
			name = "Second"
		}

		_, err := users.UpdateUser(ctx, command.UpdateUserCommand{
			ID: f.userID, Name: &name, Version: opened.Result.Version,
		})

		return err
	})

	refused := 0

	for _, err := range answers {
		switch {
		case err == nil:
		case hasCode(err, "changedMeanwhile"):
			refused++
		default:
			t.Errorf("a change failed for another reason: %v", err)
		}
	}

	if refused != 1 {
		t.Errorf("two changes of one version at once: %d refused, want one", refused)
	}
}

// atOnce runs write twice at the same time and hands back what each answered.
func atOnce(write func() error) []error {
	var wg sync.WaitGroup

	answers := make([]error, 2)

	for i := range answers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			answers[i] = write()
		}()
	}

	wg.Wait()

	return answers
}
