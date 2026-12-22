package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// NotificationDefinitionHandler serves the notifications the installation
// sends, read and administered by whoever sets up how tickets are sorted and
// answered.
type NotificationDefinitionHandler struct {
	definitions *service.NotificationDefinitionApplicationService
	authz       *Authorizer
}

// NewNotificationDefinitionHandler wires the handler.
func NewNotificationDefinitionHandler(
	definitions *service.NotificationDefinitionApplicationService,
	authz *Authorizer,
) *NotificationDefinitionHandler {
	return &NotificationDefinitionHandler{definitions: definitions, authz: authz}
}

// NotificationMessageBody is what a notification says in one language. BodyHTML
// is the text as it is formatted; empty where it is words alone.
type NotificationMessageBody struct {
	Language string `json:"language"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	BodyHTML string `json:"bodyHtml"`
}

// ArticleCriteriaBody is the articles a notification is about: senders and
// channels by name - any where none are named - and whether the customer sees
// them, null for either way. A notification naming any is told only of a change
// that wrote an article they take.
type ArticleCriteriaBody struct {
	Senders         []string `json:"senders"`
	Channels        []string `json:"channels"`
	CustomerVisible *bool    `json:"customerVisible"`
}

// namesOf is a list of named values as the API names them, empty rather than
// null where there are none.
func namesOf[T ~string](values []T) []string {
	names := make([]string, 0, len(values))
	for _, value := range values {
		names = append(names, string(value))
	}

	return names
}

// NotificationDefinitionResponse is a notification as the API hands it out.
type NotificationDefinitionResponse struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Valid       bool   `json:"valid"`
	ValidityResponse
	Events     []string                  `json:"events"`
	Filter     TicketFilterBody          `json:"filter"`
	Articles   ArticleCriteriaBody       `json:"articles"`
	Recipients []string                  `json:"recipients"`
	OncePerDay bool                      `json:"oncePerDay"`
	Optional   bool                      `json:"optional"`
	ByMail     bool                      `json:"byMail"`
	Messages   []NotificationMessageBody `json:"messages"`

	DespiteOutOfOffice bool `json:"despiteOutOfOffice"`
}

// NotificationDefinitionListResponse is every notification, with the events
// and the recipients one can name, the languages one can speak and how long a
// subject and a text may be, so a form offers what the server takes.
type NotificationDefinitionListResponse struct {
	Items        []NotificationDefinitionResponse `json:"items"`
	TotalCount   uint                             `json:"totalCount"`
	Events       []string                         `json:"events"`
	Recipients   []string                         `json:"recipients"`
	Languages    []string                         `json:"languages"`
	Senders      []string                         `json:"senders"`
	Channels     []string                         `json:"channels"`
	SubjectLimit int                              `json:"subjectLimit"`
	BodyLimit    int                              `json:"bodyLimit"`
}

// NotificationDefinitionRequest creates or changes a notification. On a change
// an absent field stays as it was, and a list sent takes the place of the one
// the notification had.
type NotificationDefinitionRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Valid       *bool   `json:"valid"`
	ValidityRequest
	Events     *[]string                  `json:"events"`
	Filter     *TicketFilterBody          `json:"filter"`
	Articles   *ArticleCriteriaBody       `json:"articles"`
	Recipients *[]string                  `json:"recipients"`
	OncePerDay *bool                      `json:"oncePerDay"`
	Optional   *bool                      `json:"optional"`
	ByMail     *bool                      `json:"byMail"`
	Messages   *[]NotificationMessageBody `json:"messages"`

	DespiteOutOfOffice *bool `json:"despiteOutOfOffice"`
}

func (r NotificationDefinitionRequest) command() command.NotificationDefinitionCommand {
	cmd := command.NotificationDefinitionCommand{
		Name: r.Name, Description: r.Description, Valid: r.Valid, Validity: r.validity(), Events: r.Events, Recipients: r.Recipients,
		OncePerDay: r.OncePerDay, Optional: r.Optional, ByMail: r.ByMail, DespiteOutOfOffice: r.DespiteOutOfOffice,
	}

	if r.Filter != nil {
		cmd.Filter = r.Filter.command()
	}

	if r.Articles != nil {
		cmd.Articles = &command.ArticleCriteriaCommand{
			Senders: r.Articles.Senders, Channels: r.Articles.Channels, CustomerVisible: r.Articles.CustomerVisible,
		}
	}

	if r.Messages != nil {
		messages := make([]command.NotificationMessageCommand, 0, len(*r.Messages))
		for _, message := range *r.Messages {
			messages = append(messages, command.NotificationMessageCommand{
				Language: message.Language, Subject: message.Subject, Body: message.Body, BodyHTML: message.BodyHTML,
			})
		}

		cmd.Messages = &messages
	}

	return cmd
}

func newNotificationDefinitionResponse(definition *model.NotificationDefinition) NotificationDefinitionResponse {
	response := NotificationDefinitionResponse{
		ID: definition.ID, Name: definition.Name, Description: definition.Description, Valid: definition.Valid, ValidityResponse: validityResponse(definition.Valid, definition.InvalidForNow),
		Events: make([]string, 0, len(definition.Events)), Filter: newTicketFilterBody(definition.Filter),
		Articles: ArticleCriteriaBody{
			Senders: namesOf(definition.Articles.Senders), Channels: namesOf(definition.Articles.Channels),
			CustomerVisible: definition.Articles.CustomerVisible,
		},
		Recipients: make([]string, 0, len(definition.Recipients)), OncePerDay: definition.OncePerDay,
		Optional: definition.Optional, ByMail: definition.ByMail, DespiteOutOfOffice: definition.DespiteOutOfOffice,
		Messages: make([]NotificationMessageBody, 0, len(definition.Messages)),
	}

	for _, event := range definition.Events {
		response.Events = append(response.Events, string(event))
	}

	for _, recipient := range definition.Recipients {
		response.Recipients = append(response.Recipients, string(recipient))
	}

	for _, message := range definition.Messages {
		response.Messages = append(response.Messages, NotificationMessageBody{
			Language: message.Language, Subject: message.Subject, Body: message.Body, BodyHTML: message.BodyHTML,
		})
	}

	return response
}

// List handles GET /api/v1/notification-definitions.
func (h *NotificationDefinitionHandler) List(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	definitions, err := h.definitions.List(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	page := listOf(definitions, newNotificationDefinitionResponse)
	recipients := make([]string, 0)

	for _, recipient := range model.NotificationRecipients() {
		recipients = append(recipients, string(recipient))
	}

	return NotificationDefinitionListResponse{
		Items: page.Items, TotalCount: page.TotalCount, Events: notificationEvents(), Recipients: recipients,
		Senders: namesOf(model.Senders()), Channels: namesOf(model.Channels()),
		Languages: model.SupportedLanguages(), SubjectLimit: model.MaxTicketTitleLength,
		BodyLimit: model.MaxNotificationBodyLength,
	}, nil
}

// Get handles GET /api/v1/notification-definitions/{id}.
func (h *NotificationDefinitionHandler) Get(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	definition, err := h.definitions.Get(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newNotificationDefinitionResponse(definition), nil
}

// Create handles POST /api/v1/notification-definitions.
func (h *NotificationDefinitionHandler) Create(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	var req NotificationDefinitionRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	definition, err := h.definitions.Create(c, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newNotificationDefinitionResponse(definition), nil
}

// SetUpUsual handles POST /api/v1/notification-definitions/usual: the
// notifications a help desk's agents are told from their first day, set up
// where their names are not taken yet and named in the caller's language.
func (h *NotificationDefinitionHandler) SetUpUsual(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermCommunicationWrite)
	if err != nil {
		return nil, err
	}

	language := model.LanguageEnglish
	if caller.User != nil && caller.User.Language != "" {
		language = caller.User.Language
	}

	made, err := h.definitions.SetUpUsual(c, language)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(made, newNotificationDefinitionResponse), nil
}

// Update handles PUT /api/v1/notification-definitions/{id}.
func (h *NotificationDefinitionHandler) Update(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req NotificationDefinitionRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	definition, err := h.definitions.Update(c, id, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newNotificationDefinitionResponse(definition), nil
}

// Delete handles DELETE /api/v1/notification-definitions/{id}.
func (h *NotificationDefinitionHandler) Delete(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.definitions.Delete(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}
