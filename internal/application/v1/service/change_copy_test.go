package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A change made after another begins with that one's work orders in the order of its
// plan: what is to be done, of which type, by whom and at what effort, and nothing of
// how it went. They are planned for no moment, or from the moment named, each as long
// after it as it was; one planned for no moment stays so.
func TestAChangeMadeAfterAnotherBeginsWithItsWorkOrders(t *testing.T) {
	ctx := context.Background()
	w := newWorkOrderWorld(t)

	at := func(day, hour int) *time.Time { return ptr(time.Date(2027, 1, day, hour, 0, 0, 0, time.UTC)) }

	add := func(cmd service.WorkOrderCommand) *model.WorkOrder {
		t.Helper()

		order, err := w.orders.Create(ctx, w.adminCaller, w.change.ID, cmd)
		if err != nil {
			t.Fatal(err)
		}

		return order
	}

	add(service.WorkOrderCommand{Title: ptr("Check it"), PlannedStartAt: at(3, 6), PlannedEndAt: at(3, 7)})
	add(service.WorkOrderCommand{Title: ptr("Tidy up"), AgentID: &w.colleague.ID})
	w.moved(t, add(service.WorkOrderCommand{Title: ptr("Swap it"), Instruction: ptr("One uplink at a time."),
		TypeID: ptr(w.kind("approval")), AgentID: &w.agent.ID, PlannedStartAt: at(1, 20), PlannedEndAt: at(1, 22),
		PlannedMinutes: ptr(90), Report: ptr("Swapped."), Minutes: 75}), "accepted", "ready", "in-progress", "closed")

	// Somebody else makes it than whoever planned the first one.
	like := func(cmd service.ChangeCommand) []*model.WorkOrder {
		t.Helper()

		cmd.Title, cmd.WorkOrdersOf = ptr("Replace the other switch"), &w.change.ID

		made, err := w.changes.Create(ctx, w.caller(w.colleague), cmd)
		if err != nil {
			t.Fatalf("making a change after another: %v", err)
		}

		orders, err := w.orders.Of(ctx, made.ID)
		if err != nil || len(orders) != 3 {
			t.Fatalf("the change begins with %d work order(s) (%v), want three", len(orders), err)
		}

		return orders
	}

	orders := like(service.ChangeCommand{})

	for i, title := range []string{"Swap it", "Check it", "Tidy up"} {
		if orders[i].Title != title || orders[i].PlannedStartAt != nil || orders[i].PlannedEndAt != nil {
			t.Errorf("the change begins with %+v as number %d, want %s planned for no moment", orders[i], i+1, title)
		}
	}

	if swap := orders[0]; swap.Instruction != "One uplink at a time." || swap.TypeID != w.kind("approval") ||
		swap.AgentID == nil || *swap.AgentID != w.agent.ID || swap.PlannedMinutes != 90 {
		t.Errorf("the work order was taken over as %+v, want what is to be done, its type, its agent and its effort", swap)
	}

	if swap := orders[0]; swap.StateID != w.state("created") || swap.Report != "" || swap.AccountedMinutes != 0 ||
		swap.ActualStartAt != nil || swap.ActualEndAt != nil || swap.CreatedBy != w.colleague.ID ||
		swap.ChangedBy != w.colleague.ID {
		t.Errorf("the work order was taken over as %+v, want nothing of how the other one went", swap)
	}

	// Asked for in another zone, and kept as the moment it is.
	begins := time.Date(2027, 2, 5, 23, 30, 0, 0, time.FixedZone("", 3600))
	orders = like(service.ChangeCommand{PlannedStartAt: &begins})

	for i, want := range [][2]*time.Time{
		{&begins, ptr(begins.Add(2 * time.Hour))}, {ptr(begins.Add(34 * time.Hour)), ptr(begins.Add(35 * time.Hour))}, {nil, nil},
	} {
		if !sameMoment(orders[i].PlannedStartAt, want[0]) || !sameMoment(orders[i].PlannedEndAt, want[1]) {
			t.Errorf("%s is planned from %v to %v, want %v to %v", orders[i].Title, orders[i].PlannedStartAt,
				orders[i].PlannedEndAt, want[0], want[1])
		}
	}
}

// sameMoment says whether two moments are one, or both none.
func sameMoment(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}

// What can no longer be chosen is not taken over: a retired type gives way to the
// default one, and an agent who is out of use or may not see changes any more to
// nobody.
func TestAWorkOrderTakenOverLetsGoOfWhatIsNoLongerOffered(t *testing.T) {
	ctx := context.Background()
	w := newWorkOrderWorld(t)

	for _, order := range []service.WorkOrderCommand{
		{Title: ptr("Approve it"), TypeID: ptr(w.kind("approval")), AgentID: &w.agent.ID},
		{Title: ptr("Swap it"), TypeID: ptr(w.kind("backout")), AgentID: &w.colleague.ID},
	} {
		if _, err := w.orders.Create(ctx, w.adminCaller, w.change.ID, order); err != nil {
			t.Fatal(err)
		}
	}

	retired, err := w.catalog.GetByID(ctx, w.kind("approval"))
	if err != nil {
		t.Fatal(err)
	}

	retired.Valid = false
	if _, err := w.catalog.Update(ctx, retired); err != nil {
		t.Fatal(err)
	}

	if err := w.users.SetAccess(ctx, &model.User{ID: w.agent.ID, DeactivatedAt: w.clock}); err != nil {
		t.Fatal(err)
	}

	customerRole, _ := w.roles.GetByName(ctx, model.RoleCustomer)
	w.colleague.HoldRoles([]uint{customerRole.ID})

	if err := w.users.SetRole(ctx, w.colleague); err != nil {
		t.Fatal(err)
	}

	made, err := w.changes.Create(ctx, w.adminCaller, service.ChangeCommand{Title: ptr("Replace the other switch"),
		WorkOrdersOf: &w.change.ID})
	if err != nil {
		t.Fatal(err)
	}

	orders, err := w.orders.Of(ctx, made.ID)
	if err != nil || len(orders) != 2 {
		t.Fatalf("the change begins with %d work order(s) (%v), want two", len(orders), err)
	}

	if orders[0].TypeID != w.kind("workorder") || orders[1].TypeID != w.kind("backout") {
		t.Errorf("the work orders are of the types %d and %d, want the default one for the retired one and the other as it was",
			orders[0].TypeID, orders[1].TypeID)
	}

	for _, order := range orders {
		if order.AgentID != nil {
			t.Errorf("%s is given to %d, who may not work on it any more", order.Title, *order.AgentID)
		}
	}
}

// A plan is taken over from a change there is, as a new change is made, and moved to a
// start where it has one; anything else is refused by the field that asked for it.
func TestAPlanIsTakenOverOnlyWhereThereIsOne(t *testing.T) {
	ctx := context.Background()
	w := newWorkOrderWorld(t)
	soon, title := ptr(time.Date(2027, 1, 5, 20, 0, 0, 0, time.UTC)), ptr("Replace the other switch")

	_, err := w.changes.Create(ctx, w.adminCaller, service.ChangeCommand{Title: title, WorkOrdersOf: ptr(uint(4711))})
	invalidFields(t, err, "workOrdersOf")

	_, err = w.changes.Create(ctx, w.adminCaller, service.ChangeCommand{Title: title, PlannedStartAt: soon})
	invalidFields(t, err, "plannedStartAt")

	_, err = w.changes.Create(ctx, w.adminCaller, service.ChangeCommand{Title: title, WorkOrdersOf: &w.change.ID,
		PlannedStartAt: soon})
	invalidFields(t, err, "plannedStartAt")

	w.create(t, "Tidy up")

	_, err = w.changes.Create(ctx, w.adminCaller, service.ChangeCommand{Title: title, WorkOrdersOf: &w.change.ID,
		PlannedStartAt: soon})
	invalidFields(t, err, "plannedStartAt")

	_, err = w.changes.Update(ctx, w.adminCaller, w.change.ID, service.ChangeCommand{WorkOrdersOf: &w.change.ID})
	invalidFields(t, err, "workOrdersOf")

	_, err = w.changes.Update(ctx, w.adminCaller, w.change.ID, service.ChangeCommand{PlannedStartAt: soon})
	invalidFields(t, err, "plannedStartAt")

	if _, total, err := w.changes.List(ctx, w.adminCaller, service.ChangeListFilter{}); err != nil || total != 1 {
		t.Errorf("%d change(s) are there (%v) after every other one was refused, want the one", total, err)
	}
}
