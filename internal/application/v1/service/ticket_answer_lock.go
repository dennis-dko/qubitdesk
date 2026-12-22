package service

import (
	"context"
	"strconv"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// lockOnAnswer is what a customer's answer does to the lock of the ticket it
// lands in, nil where nothing.
//
// A lock says somebody is on the ticket. An answer does not wait under one
// where nobody is, so it frees the ticket whose owner nobody stands behind -
// see attended - and the owner stays on it, because the answer says nothing
// about whose case it is. A finished ticket the answer opens again is locked
// for the owner it had where again says so, which is what its team asked for
// (model.Queue.FollowUpLock) - and not for one nobody stands behind either.
//
// The help desk QubitDesk follows frees the lock of every owner who is away,
// covered or not. Here a colleague covering is told of the answer in the
// owner's place, and the shipped job that frees what an absent owner holds
// passes over a covered one, so both ask the one question.
func (s *TicketApplicationService) lockOnAnswer(
	ctx context.Context,
	caller *Principal,
	ticket *model.Ticket,
	again bool,
	now time.Time,
) (*model.Relocking, error) {
	if ticket.OwnerID == nil || (!ticket.Locked && !again) {
		return nil, nil
	}

	attended, err := s.attended(ctx, *ticket.OwnerID, ticket.QueueID, now)
	if err != nil || attended == ticket.Locked {
		return nil, err
	}

	change := historyByCustomer(ticket.ID, now, caller)
	change.add(model.HistoryLock, strconv.FormatBool(ticket.Locked), strconv.FormatBool(attended))

	return &model.Relocking{OwnerID: *ticket.OwnerID, Locked: attended, History: change.entries[0]}, nil
}

// attended reports whether somebody stands behind what an account holds in a
// queue: the account itself, in use and working there, or - while it is away -
// whoever covers for it, asked the same and at work themselves.
func (s *TicketApplicationService) attended(ctx context.Context, accountID, queueID uint, now time.Time) (bool, error) {
	zone := s.zone(ctx)

	owner, err := s.worker(ctx, accountID, queueID, now)
	if err != nil || owner == nil || !owner.AwayAt(now, zone) {
		return owner != nil, err
	}

	if owner.OutOfOffice.SubstituteID == nil {
		return false, nil
	}

	cover, err := s.worker(ctx, *owner.OutOfOffice.SubstituteID, queueID, now)

	return cover != nil && !cover.AwayAt(now, zone), err
}

// worker is the account where it is there, in use and may work on the queue's
// tickets, and nil where not.
func (s *TicketApplicationService) worker(
	ctx context.Context,
	accountID, queueID uint,
	now time.Time,
) (*model.User, error) {
	user, err := s.users.GetByID(ctx, accountID)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return nil, nil
	}

	if err != nil || user.AccessAt(now) != model.AccessActive {
		return nil, err
	}

	held, err := rolesOf(ctx, s.roles, user)
	if err != nil {
		return nil, err
	}

	works, err := s.worksIn(ctx, user, held, queueID)
	if err != nil || !works {
		return nil, err
	}

	return user, nil
}
