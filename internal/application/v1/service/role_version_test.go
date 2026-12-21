package service_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/common"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// heldRoleReads holds every read of one role until a second such read has come
// or a moment has passed, so two changes at once each start from the role as it
// was before either wrote.
type heldRoleReads struct {
	repository.RoleRepository

	id    uint
	reads atomic.Int32
	both  chan struct{}
}

func (r *heldRoleReads) GetByID(ctx context.Context, id uint) (*model.Role, error) {
	role, err := r.RoleRepository.GetByID(ctx, id)

	if id != r.id {
		return role, err
	}

	if r.reads.Add(1) == 2 {
		close(r.both)
	}

	select {
	case <-r.both:
	case <-time.After(300 * time.Millisecond):
	}

	return role, err
}

func anAuditor(t *testing.T, f *fixture) *model.Role {
	t.Helper()

	role, err := f.roles.CreateRole(context.Background(), command.CreateRoleCommand{Name: "auditor", Permissions: []string{model.PermTicketRead}})
	if err != nil {
		t.Fatalf("create a role: %v", err)
	}

	return role
}

// A change made to an older version of a role is refused; sent with no
// version, it is made.
func TestAChangeMadeToAnOlderVersionOfTheRoleIsRefused(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	auditor := anAuditor(t, f)
	opened := common.RoleVersion(auditor)

	name := "reviewer"
	if _, err := f.roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: auditor.ID, Name: &name, Version: opened}); err != nil {
		t.Fatalf("the first change: %v", err)
	}

	description := "Reads the hours"
	_, err := f.roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: auditor.ID, Description: &description, Version: opened})
	if !hasCode(err, "changedMeanwhile") {
		t.Fatalf("a change of the version the first one replaced answered %v, want changedMeanwhile", err)
	}

	if _, err := f.roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: auditor.ID, Description: &description}); err != nil {
		t.Fatalf("the same change sent with no version: %v", err)
	}
}

// Two changes at once of one version of a role: one is made and the other
// refused.
func TestTwoChangesAtOnceOfOneVersionOfARoleMakeOne(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	auditor := anAuditor(t, f)
	opened := common.RoleVersion(auditor)

	roles := service.NewRoleApplicationService(
		&heldRoleReads{RoleRepository: f.roleRepo, id: auditor.ID, both: make(chan struct{})}, f.contactRepo)

	var turn atomic.Int32

	answers := atOnce(func() error {
		description := "First"
		if turn.Add(1) == 2 {
			description = "Second"
		}

		_, err := roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: auditor.ID, Description: &description, Version: opened})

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
