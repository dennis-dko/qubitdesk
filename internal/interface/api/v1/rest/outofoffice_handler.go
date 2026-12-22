package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	domainservice "github.com/dennis-dko/qubitdesk/internal/domain/service"
)

// OutOfOfficeHandler serves an agent's absence: when they are away and who
// covers for them meanwhile - their own under /me, and anybody's under /users
// for whoever keeps the accounts.
//
// Their own is guarded by tickets:read, the right to work with tickets at all.
// An absence changes who hears about tickets and what becomes of the ones an
// agent holds, which means nothing to an account that holds none; and the list
// of who can cover names the staff, which is not a customer's to read.
// Anybody's is guarded by users:write, which already takes an account out of
// use - an agent off sick cannot say so themselves, and somebody has to.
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

// SetFor handles PUT /api/v1/users/{id}/out-of-office: when an account is away
// and who covers for it, in place of what it said before.
func (h *OutOfOfficeHandler) SetFor(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermUserWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req OutOfOfficeRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	timezone := h.timezone.resolve(c)

	user, err := h.domain.SetOutOfOffice(c, id, req.period(), timezone)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newUserResponseFromModel(user, timezone), nil
}

// ClearFor handles DELETE /api/v1/users/{id}/out-of-office: the account is not
// away, whatever was said before.
func (h *OutOfOfficeHandler) ClearFor(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermUserWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if _, err := h.domain.SetOutOfOffice(c, id, nil, h.timezone.resolve(c)); err != nil {
		return nil, toHTTPError(err)
	}

	return nil, nil
}

// SubstitutesFor handles GET /api/v1/users/{id}/substitutes: who can cover for
// the account - the colleagues in use, by name, the account itself left out.
func (h *OutOfOfficeHandler) SubstitutesFor(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermUserWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.substitutes(c, id)
}

// Substitutes handles GET /api/v1/me/substitutes: who can cover for the caller -
// the colleagues in use, by name.
func (h *OutOfOfficeHandler) Substitutes(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	return h.substitutes(c, principal.User.ID)
}

func (h *OutOfOfficeHandler) substitutes(c *gofr.Context, userID uint) (any, error) {
	people, err := h.domain.Substitutes(c, userID)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(people, func(user *model.User) SubstituteResponse {
		return SubstituteResponse{ID: user.ID, Name: user.Name}
	}), nil
}
