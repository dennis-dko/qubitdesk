package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// DynamicFieldHandler serves the dynamic fields under /dynamic-fields: read by
// whoever works on the records they are kept on, because their forms draw
// them, and set up with settings:manage.
type DynamicFieldHandler struct {
	fields *service.DynamicFieldApplicationService
	authz  *Authorizer
}

// NewDynamicFieldHandler wires the handler.
func NewDynamicFieldHandler(fields *service.DynamicFieldApplicationService, authz *Authorizer) *DynamicFieldHandler {
	return &DynamicFieldHandler{fields: fields, authz: authz}
}

// FieldOptionPayload is one value a selection offers.
type FieldOptionPayload struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// DynamicFieldResponse is a dynamic field as the API hands it out.
type DynamicFieldResponse struct {
	ID        uint                 `json:"id"`
	Name      string               `json:"name"`
	Label     string               `json:"label"`
	Object    string               `json:"object"`
	Type      string               `json:"type"`
	Options   []FieldOptionPayload `json:"options"`
	MaxLength int                  `json:"maxLength"`
	Customer  bool                 `json:"customer"`
	Comment   string               `json:"comment"`
	Internal  bool                 `json:"internal"`
	Valid     bool                 `json:"valid"`
	ValidityResponse
	Position int `json:"position"`
}

// DynamicFieldRequest adds a field or changes one; an absent field of the
// request stays as it was, and a name, an object or a type sent on a change
// has to be the one the field has.
type DynamicFieldRequest struct {
	Name      *string               `json:"name"`
	Label     *string               `json:"label"`
	Object    *string               `json:"object"`
	Type      *string               `json:"type"`
	Options   *[]FieldOptionPayload `json:"options"`
	MaxLength *int                  `json:"maxLength"`
	Customer  *bool                 `json:"customer"`
	Comment   *string               `json:"comment"`
	Valid     *bool                 `json:"valid"`
	ValidityRequest
	Position *int `json:"position"`
}

func (r DynamicFieldRequest) command() command.DynamicFieldCommand {
	cmd := command.DynamicFieldCommand{
		Name: r.Name, Label: r.Label, Object: r.Object, Type: r.Type, MaxLength: r.MaxLength,
		Customer: r.Customer, Comment: r.Comment, Valid: r.Valid, Validity: r.validity(), Position: r.Position,
	}

	if r.Options != nil {
		options := make([]command.FieldOptionCommand, 0, len(*r.Options))
		for _, option := range *r.Options {
			options = append(options, command.FieldOptionCommand{Key: option.Key, Label: option.Label})
		}

		cmd.Options = &options
	}

	return cmd
}

func newDynamicFieldResponse(field *model.DynamicField) DynamicFieldResponse {
	options := make([]FieldOptionPayload, 0, len(field.Options))
	for _, option := range field.Options {
		options = append(options, FieldOptionPayload{Key: option.Key, Label: option.Label})
	}

	return DynamicFieldResponse{
		ID: field.ID, Name: field.Name, Label: field.Label, Object: string(field.Object), Type: string(field.Type),
		Options: options, MaxLength: field.MaxLength, Customer: field.Customer, Comment: field.Comment,
		Internal: field.Internal, Valid: field.Valid, ValidityResponse: validityResponse(field.Valid, field.InvalidForNow),
		Position: field.Position,
	}
}

// List handles GET /api/v1/dynamic-fields.
func (h *DynamicFieldHandler) List(c *gofr.Context) (any, error) {
	if _, err := h.authz.RequireAny(c, model.PermTicketRead, model.PermCustomerRead, model.PermFAQRead,
		model.PermSettingsManage); err != nil {
		return nil, err
	}

	fields, err := h.fields.List(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(fields, newDynamicFieldResponse), nil
}

// Create handles POST /api/v1/dynamic-fields.
func (h *DynamicFieldHandler) Create(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermSettingsManage); err != nil {
		return nil, err
	}

	var req DynamicFieldRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	field, err := h.fields.Create(c, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newDynamicFieldResponse(field), nil
}

// Update handles PUT /api/v1/dynamic-fields/{id}.
func (h *DynamicFieldHandler) Update(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermSettingsManage); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req DynamicFieldRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	field, err := h.fields.Update(c, id, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newDynamicFieldResponse(field), nil
}

// Delete handles DELETE /api/v1/dynamic-fields/{id}.
func (h *DynamicFieldHandler) Delete(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermSettingsManage); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.fields.Delete(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}
