package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// ServiceLevelHandler serves the service levels: read by whoever works tickets,
// which will carry one, and administered by whoever sets up queues.
type ServiceLevelHandler struct {
	levels *service.SLAApplicationService
	authz  *Authorizer
}

// NewServiceLevelHandler wires the handler.
func NewServiceLevelHandler(levels *service.SLAApplicationService, authz *Authorizer) *ServiceLevelHandler {
	return &ServiceLevelHandler{levels: levels, authz: authz}
}

// ServiceLevelResponse is a service level. A calendarId of null counts around
// the clock; a minute count of zero makes no promise, and a warnPercent of
// zero warns of nothing.
type ServiceLevelResponse struct {
	ID                   uint   `json:"id"`
	Name                 string `json:"name"`
	Description          string `json:"description"`
	CalendarID           *uint  `json:"calendarId"`
	FirstResponseMinutes int    `json:"firstResponseMinutes"`
	UpdateMinutes        int    `json:"updateMinutes"`
	SolutionMinutes      int    `json:"solutionMinutes"`
	WarnPercent          int    `json:"warnPercent"`
	Valid                bool   `json:"valid"`
	ValidityResponse
}

// ServiceLevelRequest creates or changes a service level; on a change an absent
// field stays as it was, and ClearCalendar takes the calendar off.
type ServiceLevelRequest struct {
	Name                 *string `json:"name"`
	Description          *string `json:"description"`
	CalendarID           *uint   `json:"calendarId"`
	ClearCalendar        bool    `json:"clearCalendar"`
	FirstResponseMinutes *int    `json:"firstResponseMinutes"`
	UpdateMinutes        *int    `json:"updateMinutes"`
	SolutionMinutes      *int    `json:"solutionMinutes"`
	WarnPercent          *int    `json:"warnPercent"`
	Valid                *bool   `json:"valid"`
	ValidityRequest
}

func newServiceLevelResponse(level *model.ServiceLevel) ServiceLevelResponse {
	return ServiceLevelResponse{
		ID: level.ID, Name: level.Name, Description: level.Description, CalendarID: level.CalendarID,
		FirstResponseMinutes: level.FirstResponseMinutes, UpdateMinutes: level.UpdateMinutes,
		SolutionMinutes: level.SolutionMinutes, WarnPercent: level.WarnPercent, Valid: level.Valid, ValidityResponse: validityResponse(level.Valid, level.InvalidForNow),
	}
}

func (r ServiceLevelRequest) command() command.ServiceLevelCommand {
	return command.ServiceLevelCommand{
		Name: r.Name, Description: r.Description, CalendarID: r.CalendarID, ClearCalendar: r.ClearCalendar,
		FirstResponseMinutes: r.FirstResponseMinutes, UpdateMinutes: r.UpdateMinutes,
		SolutionMinutes: r.SolutionMinutes, WarnPercent: r.WarnPercent, Valid: r.Valid, Validity: r.validity(),
	}
}

// List handles GET /api/v1/service-levels.
func (h *ServiceLevelHandler) List(c *gofr.Context) (any, error) {
	if _, err := h.authz.RequireAny(c, model.PermTicketRead, model.PermQueueWrite); err != nil {
		return nil, err
	}

	levels, err := h.levels.List(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(levels, newServiceLevelResponse), nil
}

// Get handles GET /api/v1/service-levels/{id}.
func (h *ServiceLevelHandler) Get(c *gofr.Context) (any, error) {
	if _, err := h.authz.RequireAny(c, model.PermTicketRead, model.PermQueueWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	level, err := h.levels.Get(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newServiceLevelResponse(level), nil
}

// Create handles POST /api/v1/service-levels.
func (h *ServiceLevelHandler) Create(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermQueueWrite); err != nil {
		return nil, err
	}

	var req ServiceLevelRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	level, err := h.levels.Create(c, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newServiceLevelResponse(level), nil
}

// Update handles PUT /api/v1/service-levels/{id}.
func (h *ServiceLevelHandler) Update(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermQueueWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req ServiceLevelRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	level, err := h.levels.Update(c, id, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newServiceLevelResponse(level), nil
}

// Delete handles DELETE /api/v1/service-levels/{id}.
func (h *ServiceLevelHandler) Delete(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermQueueWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.levels.Delete(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}
