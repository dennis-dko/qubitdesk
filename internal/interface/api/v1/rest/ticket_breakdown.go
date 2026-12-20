package rest

import (
	"cmp"
	"slices"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// TicketBreakdownResponse is one value of the field tickets were counted by,
// and how many of the tickets found have it: its id - none for the tickets
// nobody owns or answers for - and, for an owner or a responsible agent, the
// name the page cannot look up itself.
type TicketBreakdownResponse struct {
	ID    *uint  `json:"id"`
	Name  string `json:"name,omitempty"`
	Count uint   `json:"count"`
}

// Breakdown handles GET /api/v1/tickets/breakdown: how many tickets the
// listing's query finds for each value of the field `by` names, the most
// first, for a chart of a saved search. It finds what the listing finds for
// the caller.
func (h *TicketHandler) Breakdown(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	filter, err := ticketListFilter(c, caller)
	if err != nil {
		return nil, toHTTPError(err)
	}

	by := repository.TicketBreakdown(c.Param("by"))

	counted, err := h.tickets.Breakdown(c, caller, filter, by)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var names map[uint]string

	if by == repository.BreakdownOwner || by == repository.BreakdownResponsible {
		people := make([]uint, 0, len(counted))
		for id := range counted {
			if id != 0 {
				people = append(people, id)
			}
		}

		if names, err = h.tickets.Names(c, people); err != nil {
			return nil, toHTTPError(err)
		}
	}

	items := make([]TicketBreakdownResponse, 0, len(counted))

	for id, count := range counted {
		item := TicketBreakdownResponse{Count: count, Name: names[id]}
		if id != 0 {
			item.ID = &id
		}

		items = append(items, item)
	}

	slices.SortFunc(items, func(a, b TicketBreakdownResponse) int {
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}

		return cmp.Compare(idOf(a.ID), idOf(b.ID))
	})

	return listResponse[TicketBreakdownResponse]{Items: items, TotalCount: uint(len(items))}, nil
}

// idOf is an id that may be missing, 0 where it is.
func idOf(id *uint) uint {
	if id == nil {
		return 0
	}

	return *id
}
