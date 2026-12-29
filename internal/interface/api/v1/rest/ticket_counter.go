package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// TicketCountersResponse is what the bar tells an agent, as the API hands it
// out.
type TicketCountersResponse struct {
	Owned   TicketCounterResponse `json:"owned"`
	Watched TicketCounterResponse `json:"watched"`
	Locked  TicketCounterResponse `json:"locked"`
}

// TicketCounterResponse is how many tickets there are, and in how many of them
// there is something the caller has yet to read.
type TicketCounterResponse struct {
	All    uint `json:"all"`
	Unread uint `json:"unread"`
}

// QueueCountResponse is a queue's tickets still to do, those of them that
// nobody holds locked, and whether the caller follows the queue.
type QueueCountResponse struct {
	QueueID  uint `json:"queueId"`
	Free     uint `json:"free"`
	All      uint `json:"all"`
	Followed bool `json:"followed"`
}

// CustomerCountResponse is the tickets for one contact or organisation that are
// new, being worked on, and waiting for a moment somebody is reminded of.
type CustomerCountResponse struct {
	ID       uint `json:"id"`
	New      uint `json:"new"`
	Open     uint `json:"open"`
	Reminder uint `json:"reminder"`
}

// Counters handles GET /api/v1/tickets/counters: the caller's own tickets still
// to do, counted for the bar.
func (h *TicketHandler) Counters(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	counters, err := h.tickets.Counters(c, caller)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return TicketCountersResponse{
		Owned:   TicketCounterResponse(counters.Owned),
		Watched: TicketCounterResponse(counters.Watched),
		Locked:  TicketCounterResponse(counters.Locked),
	}, nil
}

// QueueCounts handles GET /api/v1/tickets/queues: the tickets still to do in
// each queue the caller reaches.
func (h *TicketHandler) QueueCounts(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	counts, err := h.tickets.QueueCounts(c, caller)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]QueueCountResponse, 0, len(counts))
	for _, count := range counts {
		items = append(items, QueueCountResponse(count))
	}

	return listResponse[QueueCountResponse]{Items: items, TotalCount: uint(len(items))}, nil
}

// CustomerCounts handles GET /api/v1/tickets/customers: the tickets for each of
// the contacts, or of the organisations, the query names. One kind of them at a
// time, because an answer names a customer by its id alone.
func (h *TicketHandler) CustomerCounts(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	contacts, err := queryUints(c.Param, "contact")
	if err != nil {
		return nil, toHTTPError(err)
	}

	organisations, err := queryUints(c.Param, "organisation")
	if err != nil {
		return nil, toHTTPError(err)
	}

	by, ids := repository.BreakdownContact, contacts

	switch {
	case len(contacts) == 0 && len(organisations) == 0, len(contacts) > 0 && len(organisations) > 0:
		return nil, toHTTPError(apperror.InvalidFields("contact", "organisation"))
	case len(organisations) > 0:
		by, ids = repository.BreakdownOrganisation, organisations
	}

	counts, err := h.tickets.CustomerCounts(c, caller, by, ids)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]CustomerCountResponse, 0, len(counts))
	for _, count := range counts {
		items = append(items, CustomerCountResponse(count))
	}

	return listResponse[CustomerCountResponse]{Items: items, TotalCount: uint(len(items))}, nil
}
