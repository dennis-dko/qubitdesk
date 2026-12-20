package service_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A saved search is its agent's own: kept under a name they have not used,
// listed for them alone, deleted by them alone, and no more of them than an
// account keeps.
func TestASavedSearchIsItsAgentsOwn(t *testing.T) {
	ctx := context.Background()
	searches := service.NewTicketSearchApplicationService(memory.NewTicketSearchRepository())
	agnes := &service.Principal{User: &model.User{ID: 1, Name: "Agnes"}}
	bert := &service.Principal{User: &model.User{ID: 2, Name: "Bert"}}

	printers, err := searches.Save(ctx, agnes, "  Printers  ", "text=printer", false)
	if err != nil {
		t.Fatal(err)
	}

	if printers.Name != "Printers" || printers.Query != "text=printer" || printers.UserID != 1 {
		t.Errorf("the search was kept as %+v", printers)
	}

	if _, err := searches.Save(ctx, agnes, "PRINTERS", "text=toner", false); errorCode(err) != "ticketSearchNameTaken" {
		t.Errorf("a second search called the same answered %v, want the name refused", err)
	}

	if _, err := searches.Save(ctx, bert, "Printers", "text=printer", false); err != nil {
		t.Errorf("another agent could not use the same name: %v", err)
	}

	for name, query := range map[string]string{"": "text=x", strings.Repeat("n", model.MaxTicketSearchName+1): "text=x"} {
		_, err := searches.Save(ctx, agnes, name, query, false)
		if detail, ok := apperror.Detail(err); !ok || detail.Kind != apperror.KindInvalid {
			t.Errorf("a search named %d characters answered %v, want it refused", len(name), err)
		}
	}

	if mine, _ := searches.Mine(ctx, agnes); len(mine) != 1 || mine[0].ID != printers.ID {
		t.Errorf("Agnes keeps %+v, want her printers alone", mine)
	}

	if err := searches.Delete(ctx, bert, printers.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("Bert deleting Agnes's search answered %v, want it not found", err)
	}

	if err := searches.Delete(ctx, agnes, printers.ID); err != nil {
		t.Errorf("Agnes could not delete her own search: %v", err)
	}

	for i := 0; i < model.MaxTicketSearches; i++ {
		if _, err := searches.Save(ctx, agnes, fmt.Sprintf("Search %d", i), "text=x", false); err != nil {
			t.Fatalf("search %d was refused: %v", i, err)
		}
	}

	if _, err := searches.Save(ctx, agnes, "One too many", "text=x", false); errorCode(err) != "ticketSearchLimit" {
		t.Errorf("a search past the most an account keeps answered %v, want it refused", err)
	}

	if mine, err := searches.Mine(ctx, &service.Principal{System: true}); err != nil || len(mine) != 0 {
		t.Errorf("the application keeps %+v, %v; want no searches, being no account", mine, err)
	}
}

// A search an agent shares is offered to the other agents with its owner's
// name, read and run by them but changed and deleted by its owner alone; one
// not shared is nobody else's to find. Stopping sharing it takes it away from
// the others again, and a search renamed keeps its name its owner's own.
func TestASharedSearchIsOfferedToTheOtherAgents(t *testing.T) {
	ctx := context.Background()
	repo := memory.NewTicketSearchRepository()
	searches := service.NewTicketSearchApplicationService(repo)
	agnes := &service.Principal{User: &model.User{ID: 1, Name: "Agnes"}}
	bert := &service.Principal{User: &model.User{ID: 2, Name: "Bert"}}

	repo.Owner(1, "Agnes")

	overdue, err := searches.Save(ctx, agnes, "Overdue", "overdue=true", true)
	if err != nil {
		t.Fatal(err)
	}

	private, err := searches.Save(ctx, agnes, "Mine", "owner=me", false)
	if err != nil {
		t.Fatal(err)
	}

	offered, err := searches.Offered(ctx, bert)
	if err != nil {
		t.Fatal(err)
	}

	if len(offered) != 1 || offered[0].ID != overdue.ID || offered[0].OwnerName != "Agnes" {
		t.Fatalf("Bert is offered %+v; want Agnes's shared search alone, named as hers", offered)
	}

	if got, err := searches.Get(ctx, bert, overdue.ID); err != nil || got.Query != "overdue=true" {
		t.Errorf("Bert reading the shared search answered %+v, %v", got, err)
	}

	if _, err := searches.Get(ctx, bert, private.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("Bert reading Agnes's own search answered %v; want it not found", err)
	}

	renamed := "Late"
	if _, err := searches.Change(ctx, bert, overdue.ID, command.TicketSearchCommand{Name: &renamed}); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("Bert renaming Agnes's shared search answered %v; want it not found", err)
	}

	if err := searches.Delete(ctx, bert, overdue.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("Bert deleting Agnes's shared search answered %v; want it not found", err)
	}

	taken := "Mine"
	if _, err := searches.Change(ctx, agnes, overdue.ID, command.TicketSearchCommand{Name: &taken}); errorCode(err) != "ticketSearchNameTaken" {
		t.Errorf("renaming a search to the name of another of hers answered %v; want the name refused", err)
	}

	unshared := false

	changed, err := searches.Change(ctx, agnes, overdue.ID, command.TicketSearchCommand{Name: &renamed, Shared: &unshared})
	if err != nil || changed.Name != "Late" || changed.Shared {
		t.Fatalf("Agnes changing her search answered %+v, %v", changed, err)
	}

	if offered, _ := searches.Offered(ctx, bert); len(offered) != 0 {
		t.Errorf("Bert is still offered %+v once Agnes stopped sharing it", offered)
	}
}

// errorCode is the code a refusal carries, empty where it carries none.
func errorCode(err error) string {
	if detail, ok := apperror.Detail(err); ok {
		return detail.Code
	}

	return ""
}
