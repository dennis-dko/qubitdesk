package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A job asks whether a ticket's owner is away with nobody covering, as the
// owners stand when it runs: it takes the ticket of the owner who is, and
// neither the one of an owner a colleague covers for nor the one of an owner
// who is here.
func TestAJobFindsTheTicketsOfAnOwnerAwayWithNobodyCovering(t *testing.T) {
	ctx := context.Background()
	f := newAutomationFixture(t)

	colleague, err := f.users.Save(ctx, &model.User{
		Name: "Colin Colleague", Email: "colin@example.com", RoleID: f.agentUser.RoleID, RoleIDs: f.agentUser.RoleIDs,
	})
	if err != nil {
		t.Fatal(err)
	}

	printer := f.open(t, f.admin, f.desk, "Printer")
	scanner := f.open(t, f.admin, f.desk, "Scanner")
	monitor := f.open(t, f.admin, f.desk, "Monitor")

	for ticket, owner := range map[uint]uint{printer.ID: f.agentUser.ID, scanner.ID: colleague.ID, monitor.ID: f.admin.User.ID} {
		if _, err := f.tickets.UpdateTicket(ctx, f.admin, ticket, command.UpdateTicketCommand{OwnerID: &owner}); err != nil {
			t.Fatalf("give ticket %d to %d: %v", ticket, owner, err)
		}
	}

	today := model.CalendarDay(time.Now())

	for user, substitute := range map[uint]*uint{f.agentUser.ID: nil, colleague.ID: &f.admin.User.ID} {
		if err := f.users.SetOutOfOffice(ctx, user, &model.OutOfOffice{
			Start: today.AddDate(0, 0, -1), End: today.AddDate(0, 0, 1), SubstituteID: substitute,
		}); err != nil {
			t.Fatal(err)
		}
	}

	note := f.macro(t, "Note", true, model.MacroAction{
		Type: model.ActionArticleCreate, Parameters: map[string]string{"channel": "note", "body": "Nobody covers."},
	})

	job := f.job(t, model.TicketFilter{Groups: []model.TicketConditionGroup{{Conditions: []model.TicketCondition{
		{Field: model.FieldOwnerOutOfOffice, Operator: model.OperatorIs, Values: []string{"true"}},
		{Field: model.FieldOwnerSubstitute, Operator: model.OperatorEmpty},
	}}}}, note)

	run, err := f.automation.Run(ctx, job, model.RunManual)
	if err != nil {
		t.Fatal(err)
	}

	if run.Tickets != 1 || run.Changed != 1 {
		t.Fatalf("the run reads %+v; want the printer alone taken through", run)
	}

	articles, _ := f.tickets.Articles(ctx, f.admin, printer.ID)
	if last := articles[len(articles)-1]; last.Body != "Nobody covers." {
		t.Errorf("the printer's last article is %q; want the job's note", last.Body)
	}
}
