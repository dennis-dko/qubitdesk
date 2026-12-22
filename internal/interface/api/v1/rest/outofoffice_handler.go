package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	domainservice "github.com/dennis-dko/qubitdesk/internal/domain/service"
)

// OutOfOfficeHandler serves an agent's absence: when they are away and who
// covers for them meanwhile.
//
// Guarded by tickets:read, the right to work with tickets at all. An absence
// changes who hears about tickets and what becomes of the ones an agent holds,
// which means nothing to an account that holds none; and the list of who can
// cover names the staff, which is not a customer's to read.
type OutOfOfficeHandler struct {
	domain   *domainservice.UserDomainService
	authz    *Authorizer
	timezone InstanceTimezoneFunc
}

// NewOutOfOfficeHandler creates the handler.
func NewOutOfOfficeHandler(
	domain *domainservice.UserDomainService,
	authz *Authorizer,
	timezone InstanceTimezoneFunc,
) *OutOfOfficeHandler {
	return &OutOfOfficeHandler{domain: domain, authz: authz, timezone: timezone}
}

// SetMine handles PUT /api/v1/me/out-of-office: when the caller is away and who
// covers for them, in place of what they said before.
func (h *OutOfOfficeHandler) SetMine(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	var req OutOfOfficeRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	timezone := h.timezone.resolve(c)

	user, err := h.domain.SetOutOfOffice(c, principal.User.ID, req.period(), timezone)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newUserResponseFromModel(user, timezone), nil
}

// ClearMine handles DELETE /api/v1/me/out-of-office: the caller is not away,
// whatever they said before - back early, or a holiday called off. Answered with
// nothing, as GoFr answers every DELETE.
func (h *OutOfOfficeHandler) ClearMine(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	if _, err := h.domain.SetOutOfOffice(c, principal.User.ID, nil, h.timezone.resolve(c)); err != nil {
		return nil, toHTTPError(err)
	}

	return nil, nil
}

// Substitutes handles GET /api/v1/me/substitutes: who can cover for the caller -
// the colleagues in use, by name.
func (h *OutOfOfficeHandler) Substitutes(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	people, err := h.domain.Substitutes(c, principal.User.ID)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(people, func(user *model.User) SubstituteResponse {
		return SubstituteResponse{ID: user.ID, Name: user.Name}
	}), nil
}
