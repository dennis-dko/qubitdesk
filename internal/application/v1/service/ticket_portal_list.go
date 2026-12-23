package service

import (
	"context"
	"slices"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// PortalTicketFilter is what a customer's listing asks for: a page, and what
// narrows and orders it.
type PortalTicketFilter struct {
	// Finished narrows it to the finished tickets, or to those still being
	// worked on, when given.
	Finished *bool

	// Own narrows it to the tickets for the contact, where they see those of
	// their organisations as well.
	Own bool

	// Text is words every ticket listed says somewhere the customer is shown: in
	// its title or number, or in an article meant for them.
	Text string

	// Sort orders the listing by one of portalSortKeys; its zero value puts the
	// ticket changed last first.
	Sort repository.TicketSort

	Limit int
	Page  int
}

// portalSortKeys are what a customer's listing can be ordered by: what they are
// shown of a ticket. By anything else the order alone would tell them what they
// are not - which of their tickets the same agent has, or the same team.
var portalSortKeys = []repository.TicketSortKey{
	repository.SortByChanged, repository.SortByCreated, repository.SortByNumber, repository.SortByTitle,
	repository.SortByState, repository.SortByPriority, repository.SortByContact,
}

// PortalTickets lists the tickets the caller follows: those for their contact,
// and their organisations' where the contact sees them.
func (s *TicketApplicationService) PortalTickets(
	ctx context.Context,
	caller *Principal,
	filter PortalTicketFilter,
) ([]PortalTicket, uint, error) {
	narrowed, err := s.portalSearched(ctx, caller, filter)
	if err != nil {
		return nil, 0, err
	}

	contact, err := s.contactOf(ctx, caller)
	if err != nil || contact == nil {
		return []PortalTicket{}, 0, err
	}

	narrowed.Follower = &repository.Follower{ContactID: contact.ID}
	if contact.SeesOrganisation && !filter.Own {
		narrowed.Follower.OrganisationIDs = contact.OrganisationIDs
	}

	queues, err := s.queues.GetAll(ctx)
	if err != nil {
		return nil, 0, err
	}

	for _, queue := range queues {
		narrowed.QueueIDs = append(narrowed.QueueIDs, queue.ID)
	}

	states, err := s.states.GetAll(ctx)
	if err != nil {
		return nil, 0, err
	}

	if filter.Finished != nil {
		for _, state := range states {
			if slices.Contains(model.FinishedStateTypes(), state.Type) == *filter.Finished {
				narrowed.StateIDs = append(narrowed.StateIDs, state.ID)
			}
		}

		if len(narrowed.StateIDs) == 0 {
			return []PortalTicket{}, 0, nil
		}
	}

	tickets, total, err := s.tickets.List(ctx, narrowed)
	if err != nil {
		return nil, 0, err
	}

	shown, err := s.asPortalTickets(ctx, contact, tickets, states)
	if err != nil {
		return nil, 0, err
	}

	return shown, total, nil
}

// portalSearched is a customer's page, words and order as the repository's
// filter, refused where they cannot be answered.
func (s *TicketApplicationService) portalSearched(
	ctx context.Context,
	caller *Principal,
	filter PortalTicketFilter,
) (repository.TicketFilter, error) {
	narrowed := repository.TicketFilter{Limit: filter.Limit, Page: filter.Page}

	if narrowed.Limit == 0 {
		narrowed.Limit = DefaultTicketPage
	}

	if narrowed.Limit < 0 || narrowed.Limit > MaxTicketPage {
		return narrowed, apperror.InvalidFields("limit")
	}

	if narrowed.Page < 0 {
		return narrowed, apperror.InvalidFields("page")
	}

	if !slices.Contains(portalSortKeys, filter.Sort.By) {
		return narrowed, apperror.InvalidFields("sort")
	}

	var err error

	if narrowed.Sort, err = s.sorted(ctx, caller, filter.Sort); err != nil {
		return narrowed, err
	}

	if narrowed.Text, err = searchedText(filter.Text); err != nil {
		return narrowed, err
	}

	if narrowed.Text != nil {
		narrowed.Text.CustomerArticlesOnly = true
	}

	return narrowed, nil
}
