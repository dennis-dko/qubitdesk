package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A role can reach every team, reading or working in it, beyond what each team
// gives it: a team no role is named in is reached too, a team that gives a
// role beside it more is reached as far as that, and the tickets of every team
// are listed for it. A reach there is not is refused, a correction saying
// nothing of it keeps it, and a fixed role keeps the reach it ships with.
func TestARoleReachesEveryTeamItSaysItDoes(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	readers, err := f.roles.Save(ctx, &model.Role{
		Name: "Every team's reader", AllTeams: model.AccessRead, Permissions: []string{model.PermTicketRead},
	})
	if err != nil {
		t.Fatal(err)
	}

	agentRole, _ := f.roles.GetByName(ctx, model.RoleTicketAgentBase)
	reader := &service.Principal{Role: readers, Roles: []*model.Role{readers}, Permissions: readers.Permissions}
	both := &service.Principal{
		Role: agentRole, Roles: []*model.Role{agentRole, readers},
		Permissions: append(slices.Clone(agentRole.Permissions), readers.Permissions...),
	}

	for _, tc := range []struct {
		caller *service.Principal
		queue  *model.Queue
		want   model.AccessLevel
	}{
		{reader, f.hidden, model.AccessRead},
		{reader, f.desk, model.AccessRead},
		{both, f.desk, model.AccessWrite},
		{both, f.hidden, model.AccessRead},
	} {
		if level, reached := service.Reach(tc.caller, tc.queue); !reached || level != tc.want {
			t.Errorf("%s is reached at %q, %v; want %q", tc.queue.Name, level, reached, tc.want)
		}
	}

	f.open(t, f.admin, f.hidden, "Board business")

	listed, _, err := f.tickets.ListTickets(ctx, reader, service.TicketListFilter{})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(listed, func(ticket *model.Ticket) bool { return ticket.Title == "Board business" }) {
		t.Errorf("a role reading every team is listed %d ticket(s), none of them the Board's", len(listed))
	}
}

// The reach into every team is set up with the role, and checked as the role
// is saved.
func TestTheReachIntoEveryTeamIsKeptWithTheRole(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	_, err := f.roles.CreateRole(ctx, command.CreateRoleCommand{
		Name: "Everywhere", AllTeams: "everything", Permissions: []string{model.PermTicketRead},
	})
	requireKind(t, err, apperror.KindInvalid)

	role, err := f.roles.CreateRole(ctx, command.CreateRoleCommand{
		Name: "Everywhere", AllTeams: model.AccessRead, Permissions: []string{model.PermTicketRead},
	})
	if err != nil || role.AllTeams != model.AccessRead {
		t.Fatalf("made reading every team, the role reaches %v, %v", role, err)
	}

	write := model.AccessWrite

	if changed, err := f.roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: role.ID, AllTeams: &write}); err != nil ||
		changed.AllTeams != write {
		t.Fatalf("given work in every team, the role reaches %v, %v", changed, err)
	}

	description := "Works everywhere"

	if kept, err := f.roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: role.ID, Description: &description}); err != nil ||
		kept.AllTeams != write {
		t.Errorf("a correction saying nothing of the reach left it %v, %v; want it kept", kept, err)
	}

	agent, err := f.roleRepo.GetByName(ctx, model.RoleAgentUser)
	if err != nil {
		t.Fatal(err)
	}

	_, err = f.roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: agent.ID, AllTeams: &write})
	requireKind(t, err, apperror.KindConflict)
}

// An account is offered as somebody to give a ticket to where its roles
// together let it work in the team - the right to work on tickets from one role
// and the team from another, as the help desk QubitDesk follows splits them
// between a base permission and a team's own role.
func TestAnAccountWorksInATeamThroughItsRolesTogether(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	base, _ := f.roles.GetByName(ctx, model.RoleTicketAgentBase)

	team, err := f.roles.Save(ctx, &model.Role{Name: "Board team", Description: "Works in the Board"})
	if err != nil {
		t.Fatal(err)
	}

	board := *f.hidden
	board.Access = []model.QueueAccess{{RoleID: team.ID, Level: model.AccessWrite}}

	if _, err := f.queues.Update(ctx, &board); err != nil {
		t.Fatal(err)
	}

	worker, err := f.users.Save(ctx, &model.User{
		Name: "Bo Board", Email: "bo@example.com", RoleID: base.ID, RoleIDs: []uint{base.ID, team.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	people, err := f.tickets.Assignees(ctx, f.admin, f.hidden.ID)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(people, func(user *model.User) bool { return user.ID == worker.ID }) {
		t.Errorf("the Board offers %d people to give a ticket to, not Bo, who works there through two roles", len(people))
	}
}
