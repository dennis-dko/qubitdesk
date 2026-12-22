package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// SystemAddressHandler serves the installation's own mail addresses under
// /system-addresses: set up beside the mailboxes with communication:write, and
// read as well with queues:write, because a queue is set up to send from one.
type SystemAddressHandler struct {
	addresses *service.SystemAddressApplicationService
	authz     *Authorizer
}

// NewSystemAddressHandler wires the handler.
func NewSystemAddressHandler(
	addresses *service.SystemAddressApplicationService,
	authz *Authorizer,
) *SystemAddressHandler {
	return &SystemAddressHandler{addresses: addresses, authz: authz}
}

// SystemAddressResponse is a system address as the API hands it out; one with
// no queue leaves a message written to it to the mailbox that fetched it.
type SystemAddressResponse struct {
	ID          uint   `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	QueueID     *uint  `json:"queueId"`
	Comment     string `json:"comment"`
	Valid       bool   `json:"valid"`
	ValidityResponse
}

// SystemAddressRequest creates or changes a system address. On a change an
// absent field stays as it was; ClearQueue leaves its mail to the mailbox
// again, which an absent QueueID cannot say.
type SystemAddressRequest struct {
	Email       *string `json:"email"`
	DisplayName *string `json:"displayName"`
	QueueID     *uint   `json:"queueId"`
	ClearQueue  bool    `json:"clearQueue"`
	Comment     *string `json:"comment"`
	Valid       *bool   `json:"valid"`
	ValidityRequest
}

func (r SystemAddressRequest) command() command.SystemAddressCommand {
	return command.SystemAddressCommand{
		Email: r.Email, DisplayName: r.DisplayName, QueueID: r.QueueID, ClearQueue: r.ClearQueue,
		Comment: r.Comment, Valid: r.Valid, Validity: r.validity(),
	}
}

func newSystemAddressResponse(address model.SystemAddress) SystemAddressResponse {
	return SystemAddressResponse{
		ID: address.ID, Email: address.Address, DisplayName: address.DisplayName, QueueID: address.QueueID,
		Comment: address.Comment, Valid: address.Valid, ValidityResponse: validityResponse(address.Valid, address.InvalidForNow),
	}
}

// List handles GET /api/v1/system-addresses.
func (h *SystemAddressHandler) List(c *gofr.Context) (any, error) {
	if _, err := h.authz.RequireAny(c, model.PermCommunicationWrite, model.PermQueueWrite); err != nil {
		return nil, err
	}

	addresses, err := h.addresses.List(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(addresses, func(a *model.SystemAddress) SystemAddressResponse {
		return newSystemAddressResponse(*a)
	}), nil
}

// Get handles GET /api/v1/system-addresses/{id}.
func (h *SystemAddressHandler) Get(c *gofr.Context) (any, error) {
	if _, err := h.authz.RequireAny(c, model.PermCommunicationWrite, model.PermQueueWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	address, err := h.addresses.Get(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newSystemAddressResponse(*address), nil
}

// Create handles POST /api/v1/system-addresses.
func (h *SystemAddressHandler) Create(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	var req SystemAddressRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	address, err := h.addresses.Create(c, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newSystemAddressResponse(*address), nil
}

// Update handles PUT /api/v1/system-addresses/{id}.
func (h *SystemAddressHandler) Update(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req SystemAddressRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	address, err := h.addresses.Update(c, id, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newSystemAddressResponse(*address), nil
}

// Delete handles DELETE /api/v1/system-addresses/{id}.
func (h *SystemAddressHandler) Delete(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.addresses.Delete(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}
