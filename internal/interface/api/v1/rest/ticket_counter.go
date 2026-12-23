package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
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
