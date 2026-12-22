package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// openForCustomer opens a ticket in the queue for the contact, with the article
// as its first. chosen is what the mail filters chose for it - nothing for any
// other customer's ticket - and a choice no longer offered when the ticket opens
// is left out for what any ticket starts with, because a message is not to be
// lost to a filter gone stale.
func (s *TicketApplicationService) openForCustomer(
	ctx context.Context,
	caller *Principal,
	contact *model.Contact,
	queue *model.Queue,
	article *model.Article,
	title string,
	chosen model.MailFilterSet,
) (*model.Ticket, error) {
	now := article.CreatedAt
	ticket := &model.Ticket{
		Title: title, QueueID: queue.ID, Channel: article.Channel,
		CreatedBy: callerID(caller), CreatedAt: now, UpdatedAt: now,
	}

	state, err := s.startingState(ctx, ticket, chosen, now)
	if err != nil {
		return nil, err
	}

	if ticket.PriorityID, err = s.chosenPriority(ctx, chosen.PriorityID); refusedChoice(err) {
		ticket.PriorityID, err = s.chosenPriority(ctx, nil)
	}

	if err != nil {
		return nil, err
	}

	if ticket.TypeID, err = s.chosenType(ctx, chosen.TypeID); refusedChoice(err) {
		ticket.TypeID, err = s.chosenType(ctx, nil)
	}

	if err != nil {
		return nil, err
	}

	for _, agent := range []struct{ to, chosen **uint }{
		{&ticket.OwnerID, &chosen.OwnerID}, {&ticket.ResponsibleID, &chosen.ResponsibleID},
	} {
		if *agent.to, err = s.staff(ctx, *agent.chosen, ticket.QueueID, now); refusedChoice(err) {
			*agent.to, err = nil, nil
		}

		if err != nil {
			return nil, err
		}
	}

	if contact != nil || chosen.OrganisationID != nil {
		customer := customerChoice{organisationID: chosen.OrganisationID}
		if contact != nil {
			customer.contactID = &contact.ID
		}

		err := s.chooseCustomer(ctx, ticket, customer, nil)
		if refusedChoice(err) && customer.organisationID != nil {
			customer.organisationID = nil
			err = s.chooseCustomer(ctx, ticket, customer, nil)
		}

		if err != nil {
			return nil, err
		}
	}

	if err := s.openOwed(ctx, ticket, chosen.ServiceLevelID, queue); refusedChoice(err) {
		if err := s.openOwed(ctx, ticket, nil, queue); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}

	if ticket.UpdateDue, err = s.updateOwed(ctx, ticket, []*model.Article{article}, state.Type); err != nil {
		return nil, err
	}

	opened, err := s.tickets.Create(ctx, ticket, article, 0, s.numbered(ctx, now))
	if err != nil {
		return nil, err
	}

	s.count(ctx, MetricTicketsOpened, "channel", string(opened.Channel))
	s.raiseWritten(ctx, caller, opened.ID, []model.TicketEvent{model.EventTicketCreate, model.EventArticleCreate}, article)

	return opened, nil
}

// startingState places a ticket opened for a customer in the state chosen for
// it, waiting as long as chosen says where that state waits - or else in new.
func (s *TicketApplicationService) startingState(
	ctx context.Context,
	ticket *model.Ticket,
	chosen model.MailFilterSet,
	now time.Time,
) (*model.TicketState, error) {
	if chosen.StateID != nil {
		state, err := s.chosenState(ctx, chosen.StateID, model.StateNew)
		if err == nil {
			var until *time.Time

			if chosen.PendingMinutes > 0 {
				waited := now.Add(time.Duration(chosen.PendingMinutes) * time.Minute)
				until = &waited
			}

			err = s.placeInState(ticket, state, until, now)
		}

		if err == nil {
			return state, nil
		}

		if !refusedChoice(err) {
			return nil, err
		}
	}

	state, err := s.stateNamed(ctx, model.StateNew)
	if err != nil {
		return nil, err
	}

	return state, s.placeInState(ticket, state, nil, now)
}

// refusedChoice reports whether err refuses a choice rather than failing - a
// record gone, retired or not on the staff side - so that the choice can be
// left out and the default taken.
func refusedChoice(err error) bool {
	if errors.Is(err, errNotStaff) {
		return true
	}

	switch apperror.KindOf(err) {
	case apperror.KindNotFound, apperror.KindInvalid, apperror.KindConflict:
		return err != nil
	}

	return false
}

// numbered numbers a ticket opened at the moment: the day in the installation's
// zone, then the id.
func (s *TicketApplicationService) numbered(ctx context.Context, now time.Time) func(id uint) string {
	zone, err := time.LoadLocation(s.zone(ctx))
	if err != nil {
		zone = time.UTC
	}

	day := now.In(zone).Format("20060102")

	return func(id uint) string { return fmt.Sprintf("%s%08d", day, id) }
}
