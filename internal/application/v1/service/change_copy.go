package service

import (
	"context"
	"slices"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// workOrdersLike are the work orders of another change as a change made after it
// begins with them, in the order of that one's plan: what is to be done, of which type,
// by whom and at what effort. They start where a work order starts, for no moment, and
// say nothing of how the other ones went.
//
// Where the command names when the plan starts, the first of them is planned for then
// and every other as long after it as it was, so that what is done every month is
// planned by one moment rather than by two for every step. What no longer can be
// chosen is not: a type that is retired gives way to the default one, and an agent who
// may not see changes any more, or is out of use, to nobody.
func (s *ChangeApplicationService) workOrdersLike(
	ctx context.Context,
	caller *Principal,
	cmd ChangeCommand,
	now time.Time,
) ([]*model.WorkOrder, error) {
	if cmd.WorkOrdersOf == nil {
		if cmd.PlannedStartAt != nil {
			return nil, apperror.InvalidFields("plannedStartAt")
		}

		return nil, nil
	}

	if _, err := s.changes.GetByID(ctx, *cmd.WorkOrdersOf); err != nil {
		return nil, missingOr(err, apperror.InvalidFields("workOrdersOf"))
	}

	orders, err := s.orders.OfChanges(ctx, []uint{*cmd.WorkOrdersOf})
	if err != nil {
		return nil, err
	}

	model.NumberWorkOrders(orders)

	later, err := movedTo(orders, cmd.PlannedStartAt)
	if err != nil {
		return nil, err
	}

	transitions, err := s.orders.Transitions(ctx)
	if err != nil {
		return nil, err
	}

	start, err := startState(transitions, "work order")
	if err != nil {
		return nil, err
	}

	people, err := s.People(ctx)
	if err != nil {
		return nil, err
	}

	like := make([]*model.WorkOrder, 0, len(orders))

	for _, order := range orders {
		kind, err := s.typeLike(ctx, order.TypeID)
		if err != nil {
			return nil, err
		}

		agent := order.AgentID
		if agent != nil && !slices.ContainsFunc(people, func(p *ChangePerson) bool { return p.ID == *agent }) {
			agent = nil
		}

		like = append(like, &model.WorkOrder{Title: order.Title, Instruction: order.Instruction, StateID: start,
			TypeID: kind, AgentID: agent, PlannedStartAt: later(order.PlannedStartAt), PlannedEndAt: later(order.PlannedEndAt),
			PlannedMinutes: order.PlannedMinutes, CreatedAt: now, ChangedAt: now, CreatedBy: caller.User.ID,
			ChangedBy: caller.User.ID})
	}

	return like, nil
}

// movedTo moves the moments of a plan, given in its order, so that it starts at the
// moment given; without one every moment is none. A plan whose work orders are planned
// for no moment has none to move, and a start for it is refused rather than dropped.
func movedTo(orders []*model.WorkOrder, start *time.Time) (func(*time.Time) *time.Time, error) {
	if start == nil {
		return func(*time.Time) *time.Time { return nil }, nil
	}

	if len(orders) == 0 || orders[0].PlannedStartAt == nil {
		return nil, apperror.InvalidFields("plannedStartAt")
	}

	by := start.Sub(*orders[0].PlannedStartAt)

	return func(planned *time.Time) *time.Time {
		if planned == nil {
			return nil
		}

		moved := planned.Add(by).UTC()

		return &moved
	}, nil
}

// typeLike is a work order's type where it is still offered, and the default one where
// it is not.
func (s *ChangeApplicationService) typeLike(ctx context.Context, id uint) (uint, error) {
	entry, err := s.catalog.GetByID(ctx, id)
	if err != nil {
		return 0, err
	}

	if entry.Valid {
		return id, nil
	}

	return catalogNamed(ctx, s.catalog, model.CatalogWorkOrderType, model.WorkOrderDefaultType)
}
