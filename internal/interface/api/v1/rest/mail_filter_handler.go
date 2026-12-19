package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MailFilterHandler serves the mail filters, set up with communication:write
// beside the mailboxes whose messages they decide on.
type MailFilterHandler struct {
	filters *service.MailFilterApplicationService
	authz   *Authorizer
}

// NewMailFilterHandler creates the mail filters' handler.
func NewMailFilterHandler(filters *service.MailFilterApplicationService, authz *Authorizer) *MailFilterHandler {
	return &MailFilterHandler{filters: filters, authz: authz}
}

// MailConditionBody is one condition of a mail filter, as it travels both
// ways.
type MailConditionBody struct {
	Header  string `json:"header"`
	Pattern string `json:"pattern"`
	Address bool   `json:"address"`
	Negate  bool   `json:"negate"`
}

// MailFilterSetBody is what a mail filter gives a message, as it travels both
// ways: an absent choice gives nothing.
type MailFilterSetBody struct {
	Ignore         bool  `json:"ignore"`
	QueueID        *uint `json:"queueId"`
	StateID        *uint `json:"stateId"`
	PendingMinutes int   `json:"pendingMinutes"`
	PriorityID     *uint `json:"priorityId"`
	TypeID         *uint `json:"typeId"`
	OwnerID        *uint `json:"ownerId"`
	ResponsibleID  *uint `json:"responsibleId"`
	ContactID      *uint `json:"contactId"`
	OrganisationID *uint `json:"organisationId"`
	ServiceLevelID *uint `json:"serviceLevelId"`
}

// MailFilterResponse is a mail filter as the API hands it out, naming the
// contact and the organisation it chooses as well as numbering them.
type MailFilterResponse struct {
	ID               uint                `json:"id"`
	Name             string              `json:"name"`
	Comment          string              `json:"comment"`
	Valid            bool                `json:"valid"`
	StopAfterMatch   bool                `json:"stopAfterMatch"`
	Conditions       []MailConditionBody `json:"conditions"`
	Set              MailFilterSetBody   `json:"set"`
	ContactName      string              `json:"contactName"`
	OrganisationName string              `json:"organisationName"`
}

// SaveMailFilterRequest creates or changes a mail filter; on a change an absent
// field is left as it was, and conditions or a set given are written whole.
type SaveMailFilterRequest struct {
	Name           *string              `json:"name"`
	Comment        *string              `json:"comment"`
	Valid          *bool                `json:"valid"`
	StopAfterMatch *bool                `json:"stopAfterMatch"`
	Conditions     *[]MailConditionBody `json:"conditions"`
	Set            *MailFilterSetBody   `json:"set"`
}

func (r SaveMailFilterRequest) command() command.MailFilterCommand {
	cmd := command.MailFilterCommand{
		Name: r.Name, Comment: r.Comment, Valid: r.Valid, StopAfterMatch: r.StopAfterMatch,
	}

	if r.Conditions != nil {
		conditions := make([]command.MailConditionCommand, 0, len(*r.Conditions))
		for _, c := range *r.Conditions {
			conditions = append(conditions, command.MailConditionCommand{
				Header: c.Header, Pattern: c.Pattern, Address: c.Address, Negate: c.Negate,
			})
		}

		cmd.Conditions = &conditions
	}

	if r.Set != nil {
		set := r.Set
		cmd.Set = &command.MailFilterSetCommand{
			Ignore: set.Ignore, QueueID: set.QueueID, StateID: set.StateID, PendingMinutes: set.PendingMinutes,
			PriorityID: set.PriorityID, TypeID: set.TypeID, OwnerID: set.OwnerID, ResponsibleID: set.ResponsibleID,
			ContactID: set.ContactID, OrganisationID: set.OrganisationID, ServiceLevelID: set.ServiceLevelID,
		}
	}

	return cmd
}

func newMailFilterResponse(filter *model.MailFilter, contacts, organisations map[uint]string) MailFilterResponse {
	conditions := make([]MailConditionBody, 0, len(filter.Conditions))
	for _, c := range filter.Conditions {
		conditions = append(conditions, MailConditionBody{
			Header: c.Header, Pattern: c.Pattern, Address: c.Address, Negate: c.Negate,
		})
	}

	set := filter.Set

	return MailFilterResponse{
		ID: filter.ID, Name: filter.Name, Comment: filter.Comment, Valid: filter.Valid,
		StopAfterMatch: filter.StopAfterMatch, Conditions: conditions,
		Set: MailFilterSetBody{
			Ignore: set.Ignore, QueueID: set.QueueID, StateID: set.StateID, PendingMinutes: set.PendingMinutes,
			PriorityID: set.PriorityID, TypeID: set.TypeID, OwnerID: set.OwnerID, ResponsibleID: set.ResponsibleID,
			ContactID: set.ContactID, OrganisationID: set.OrganisationID, ServiceLevelID: set.ServiceLevelID,
		},
		ContactName: nameIn(contacts, set.ContactID), OrganisationName: nameIn(organisations, set.OrganisationID),
	}
}

// named is a filter as the API hands it out, with the names of what it
// chooses.
func (h *MailFilterHandler) named(c *gofr.Context, filter *model.MailFilter) (any, error) {
	contacts, organisations, err := h.filters.ChoiceNames(c, []*model.MailFilter{filter})
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailFilterResponse(filter, contacts, organisations), nil
}

// List handles GET /api/v1/mail-filters: every filter, in the order they run
// in.
func (h *MailFilterHandler) List(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	filters, err := h.filters.List(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	contacts, organisations, err := h.filters.ChoiceNames(c, filters)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]MailFilterResponse, 0, len(filters))
	for _, filter := range filters {
		items = append(items, newMailFilterResponse(filter, contacts, organisations))
	}

	return listResponse[MailFilterResponse]{Items: items, TotalCount: uint(len(items))}, nil
}

// Get handles GET /api/v1/mail-filters/{id}.
func (h *MailFilterHandler) Get(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	filter, err := h.filters.Get(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.named(c, filter)
}

// Create handles POST /api/v1/mail-filters.
func (h *MailFilterHandler) Create(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	var request SaveMailFilterRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	filter, err := h.filters.Create(c, request.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.named(c, filter)
}

// Update handles PUT /api/v1/mail-filters/{id}.
func (h *MailFilterHandler) Update(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var request SaveMailFilterRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	filter, err := h.filters.Update(c, id, request.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.named(c, filter)
}

// Delete handles DELETE /api/v1/mail-filters/{id}.
func (h *MailFilterHandler) Delete(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.filters.Delete(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return nil, nil
}
