package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// DashboardWidgetHandler serves the widgets an agent put on their overview,
// under /me because each is the caller's own. What a widget shows is asked
// through the ticket list and its counting, as the caller.
type DashboardWidgetHandler struct {
	widgets *service.DashboardWidgetApplicationService
	authz   *Authorizer
}

// NewDashboardWidgetHandler wires the handler.
func NewDashboardWidgetHandler(
	widgets *service.DashboardWidgetApplicationService,
	authz *Authorizer,
) *DashboardWidgetHandler {
	return &DashboardWidgetHandler{widgets: widgets, authz: authz}
}

// DashboardWidgetResponse is a widget as the API hands it out, with the search
// it shows - null where the caller may no longer run it.
type DashboardWidgetResponse struct {
	ID             uint                  `json:"id"`
	Kind           string                `json:"kind"`
	Title          string                `json:"title"`
	SearchID       uint                  `json:"searchId"`
	Search         *TicketSearchResponse `json:"search"`
	Rows           int                   `json:"rows"`
	Breakdown      string                `json:"breakdown"`
	RefreshSeconds int                   `json:"refreshSeconds"`
	Position       int                   `json:"position"`

	// Inherited says it is one of the caller's role's widgets, shown while
	// they have none of their own; it is changed by making the role's
	// dashboard theirs first.
	Inherited bool `json:"inherited"`
}

// DashboardWidgetRequest puts a widget up or changes one; an absent field
// stays as it was.
type DashboardWidgetRequest struct {
	SearchID       *uint   `json:"searchId"`
	Kind           *string `json:"kind"`
	Title          *string `json:"title"`
	Rows           *int    `json:"rows"`
	Breakdown      *string `json:"breakdown"`
	RefreshSeconds *int    `json:"refreshSeconds"`
}

// ArrangeWidgetsRequest is the order the caller's widgets stand in, each named
// once.
type ArrangeWidgetsRequest struct {
	IDs []uint `json:"ids"`
}

func (r DashboardWidgetRequest) command() command.DashboardWidgetCommand {
	return command.DashboardWidgetCommand{
		SearchID: r.SearchID, Kind: r.Kind, Title: r.Title, Rows: r.Rows, Breakdown: r.Breakdown,
		RefreshSeconds: r.RefreshSeconds,
	}
}

func newDashboardWidgetResponse(view service.WidgetView, caller *service.Principal) DashboardWidgetResponse {
	widget := view.Widget
	response := DashboardWidgetResponse{
		ID: widget.ID, Kind: string(widget.Kind), Title: widget.Title, SearchID: widget.SearchID, Rows: widget.Rows,
		Breakdown: widget.Breakdown, RefreshSeconds: widget.RefreshSeconds, Position: widget.Position,
		Inherited: view.Inherited,
	}

	if view.Search != nil {
		search := newTicketSearchResponse(view.Search, caller)
		response.Search = &search
	}

	return response
}

// Mine handles GET /api/v1/me/dashboard-widgets.
func (h *DashboardWidgetHandler) Mine(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	views, err := h.widgets.List(c, caller)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]DashboardWidgetResponse, 0, len(views))
	for _, view := range views {
		items = append(items, newDashboardWidgetResponse(view, caller))
	}

	return listResponse[DashboardWidgetResponse]{Items: items, TotalCount: uint(len(items))}, nil
}

// Create handles POST /api/v1/me/dashboard-widgets.
func (h *DashboardWidgetHandler) Create(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	var req DashboardWidgetRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	view, err := h.widgets.Create(c, caller, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newDashboardWidgetResponse(view, caller), nil
}

// Update handles PUT /api/v1/me/dashboard-widgets/{id}.
func (h *DashboardWidgetHandler) Update(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req DashboardWidgetRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	view, err := h.widgets.Update(c, caller, id, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newDashboardWidgetResponse(view, caller), nil
}

// Delete handles DELETE /api/v1/me/dashboard-widgets/{id}.
func (h *DashboardWidgetHandler) Delete(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.widgets.Delete(c, caller, id); err != nil {
		return nil, toHTTPError(err)
	}

	return nil, nil
}

// Adopt handles POST /api/v1/me/dashboard-widgets/adopt: the caller's role's
// dashboard made theirs, while they have no widgets of their own.
func (h *DashboardWidgetHandler) Adopt(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	if err := h.widgets.Adopt(c, caller); err != nil {
		return nil, toHTTPError(err)
	}

	return h.Mine(c)
}

// Reset handles DELETE /api/v1/me/dashboard-widgets: every widget of the
// caller's own taken away, so that their role's dashboard is shown again.
func (h *DashboardWidgetHandler) Reset(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	if err := h.widgets.Reset(c, caller); err != nil {
		return nil, toHTTPError(err)
	}

	return nil, nil
}

// RoleDashboard handles GET /api/v1/roles/{id}/dashboard: the widgets a role
// starts its agents with, for whoever reads the roles.
func (h *DashboardWidgetHandler) RoleDashboard(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermRoleRead); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	widgets, err := h.widgets.RoleDashboard(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]DashboardWidgetResponse, 0, len(widgets))
	for _, widget := range widgets {
		items = append(items, DashboardWidgetResponse{
			ID: widget.ID, Kind: string(widget.Kind), Title: widget.Title, SearchID: widget.SearchID, Rows: widget.Rows,
			Breakdown: widget.Breakdown, RefreshSeconds: widget.RefreshSeconds, Position: widget.Position,
		})
	}

	return listResponse[DashboardWidgetResponse]{Items: items, TotalCount: uint(len(items))}, nil
}

// OfferToRole handles PUT /api/v1/roles/{id}/dashboard: the caller's own
// dashboard made the one the role starts its agents with.
func (h *DashboardWidgetHandler) OfferToRole(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermRoleWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.widgets.OfferToRole(c, caller, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "offered"}, nil
}

// ClearRole handles DELETE /api/v1/roles/{id}/dashboard: the role left
// offering no dashboard.
func (h *DashboardWidgetHandler) ClearRole(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermRoleWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.widgets.ClearRole(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return nil, nil
}

// Arrange handles PUT /api/v1/me/dashboard-widgets/order.
func (h *DashboardWidgetHandler) Arrange(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	var req ArrangeWidgetsRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.widgets.Arrange(c, caller, req.IDs); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "arranged"}, nil
}
