package rest

import (
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// PortalHandler serves the customer's side of the tickets under /portal, to an
// account holding portal:use. Which tickets it reaches is the contact's the
// account signs in as, and nothing about any queue - see service.PortalService.
type PortalHandler struct {
	portal service.PortalService
	authz  *Authorizer
}

// NewPortalHandler creates the portal handler.
func NewPortalHandler(portal service.PortalService, authz *Authorizer) *PortalHandler {
	return &PortalHandler{portal: portal, authz: authz}
}

// PortalTicketResponse is a ticket as its customer is shown it: what it is about
// and where it stands. The state is named as it is stored, with its type and its
// icon, so that the screen writes a shipped one in the reader's words.
type PortalTicketResponse struct {
	ID        uint   `json:"id"`
	Number    string `json:"number"`
	Title     string `json:"title"`
	State     string `json:"state"`
	StateType string `json:"stateType"`
	StateIcon *Icon  `json:"stateIcon"`

	// Priority is named as it is stored, with its icon, as the state is.
	Priority     string `json:"priority"`
	PriorityIcon *Icon  `json:"priorityIcon"`

	ContactName string     `json:"contactName"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	ClosedAt    *time.Time `json:"closedAt"`

	// Answerable says whether the ticket takes an answer of the caller's.
	Answerable bool `json:"answerable"`

	// Fields are the dynamic fields the customer is shown, and MergedInto the
	// ticket a merged one's conversation went on in where the caller follows
	// that one, on a ticket opened.
	Fields     []PortalFieldResponse `json:"fields,omitempty"`
	MergedInto *uint                 `json:"mergedInto,omitempty"`
}

// PortalFieldResponse is a dynamic field as the portal shows it: its label,
// what it holds, and its values, a list's in their words.
type PortalFieldResponse struct {
	Label  string   `json:"label"`
	Type   string   `json:"type"`
	Values []string `json:"values"`
}

// PortalArticleResponse is an article a customer is shown, with its files. Own
// says that the caller wrote it; AuthorName is who did on the customer's side,
// and empty for what the service desk wrote.
type PortalArticleResponse struct {
	ID          uint                 `json:"id"`
	TicketID    uint                 `json:"ticketId"`
	Sender      string               `json:"sender"`
	Channel     string               `json:"channel"`
	Own         bool                 `json:"own"`
	AuthorName  string               `json:"authorName"`
	Subject     string               `json:"subject"`
	Body        string               `json:"body"`
	BodyHTML    string               `json:"bodyHtml"`
	CreatedAt   time.Time            `json:"createdAt"`
	Attachments []AttachmentResponse `json:"attachments"`
}

// PortalQueueResponse is a queue a customer opens a ticket in.
type PortalQueueResponse struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// PortalTicketRequest opens a ticket from the portal.
type PortalTicketRequest struct {
	Title    *string `json:"title"`
	Body     *string `json:"body"`
	BodyHTML *string `json:"bodyHtml"`
	QueueID  *uint   `json:"queueId"`

	Attachments []ArticleFileRequest `json:"attachments"`
}

// PortalAnswerRequest answers a ticket from the portal.
type PortalAnswerRequest struct {
	Subject  *string `json:"subject"`
	Body     *string `json:"body"`
	BodyHTML *string `json:"bodyHtml"`

	Attachments []ArticleFileRequest `json:"attachments"`
}

func newPortalTicketResponse(ticket service.PortalTicket) PortalTicketResponse {
	answer := PortalTicketResponse{
		ID: ticket.ID, Number: ticket.Number, Title: ticket.Title, State: ticket.State,
		StateType: string(ticket.StateType), StateIcon: iconResponse(ticket.StateIcon),
		Priority: ticket.Priority, PriorityIcon: iconResponse(ticket.PriorityIcon), ContactName: ticket.ContactName,
		CreatedAt: ticket.CreatedAt, UpdatedAt: ticket.UpdatedAt, ClosedAt: ticket.ClosedAt,
		Answerable: ticket.Answerable, MergedInto: ticket.MergedInto,
	}

	for _, field := range ticket.Fields {
		answer.Fields = append(answer.Fields, PortalFieldResponse{
			Label: field.Label, Type: string(field.Type), Values: field.Values,
		})
	}

	return answer
}

// Tickets handles GET /api/v1/portal/tickets: a page of the tickets the caller
// follows.
func (h *PortalHandler) Tickets(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermPortalUse)
	if err != nil {
		return nil, err
	}

	filter, err := portalListFilter(c.Param)
	if err != nil {
		return nil, toHTTPError(err)
	}

	tickets, total, err := h.portal.PortalTickets(c, caller, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]PortalTicketResponse, 0, len(tickets))
	for _, ticket := range tickets {
		items = append(items, newPortalTicketResponse(ticket))
	}

	return listResponse[PortalTicketResponse]{Items: items, TotalCount: total}, nil
}

// portalListFilter reads what a customer's listing asks for. Without a word on
// it, that is the tickets still being worked on; ?finished=any asks for those
// and the finished ones.
func portalListFilter(param func(string) string) (service.PortalTicketFilter, error) {
	filter := service.PortalTicketFilter{Text: param("text")}

	switch finished := param("finished"); finished {
	case "any":
	case "", "false", "true":
		asked := finished == "true"
		filter.Finished = &asked
	default:
		return filter, apperror.InvalidFields("finished")
	}

	switch param("mine") {
	case "", "false":
	case "true":
		filter.Own = true
	default:
		return filter, apperror.InvalidFields("mine")
	}

	var err error

	if filter.Limit, err = strictInt(param("limit"), "limit"); err != nil {
		return filter, err
	}

	if filter.Page, err = strictInt(param("page"), "page"); err != nil {
		return filter, err
	}

	filter.Sort, err = querySort(param)

	return filter, err
}

// Ticket handles GET /api/v1/portal/tickets/{id}.
func (h *PortalHandler) Ticket(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermPortalUse)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	ticket, err := h.portal.PortalTicketOf(c, caller, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newPortalTicketResponse(*ticket), nil
}

// Articles handles GET /api/v1/portal/tickets/{id}/articles: what the customer
// is shown of the ticket, the oldest first.
func (h *PortalHandler) Articles(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermPortalUse)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	articles, err := h.portal.PortalArticles(c, caller, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]PortalArticleResponse, 0, len(articles))

	for _, article := range articles {
		items = append(items, PortalArticleResponse{
			ID: article.ID, TicketID: id, Sender: string(article.Sender), Channel: string(article.Channel),
			Own: article.Own, AuthorName: article.AuthorName, Subject: article.Subject, Body: article.Body,
			BodyHTML: article.BodyHTML, CreatedAt: article.CreatedAt,
			Attachments: attachmentResponses(article.Attachments),
		})
	}

	return listResponse[PortalArticleResponse]{Items: items, TotalCount: uint(len(items))}, nil
}

// Queues handles GET /api/v1/portal/queues: the queues a ticket is opened in
// from the portal.
func (h *PortalHandler) Queues(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermPortalUse)
	if err != nil {
		return nil, err
	}

	queues, err := h.portal.PortalQueues(c, caller)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(queues, func(queue *model.Queue) PortalQueueResponse {
		return PortalQueueResponse{ID: queue.ID, Name: queue.Name}
	}), nil
}

// Open handles POST /api/v1/portal/tickets: a ticket opened for the contact the
// caller signs in as.
func (h *PortalHandler) Open(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermPortalUse)
	if err != nil {
		return nil, err
	}

	var req PortalTicketRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	opened, err := h.portal.OpenFromPortal(c, caller, command.PortalTicketCommand{
		Title: req.Title, Body: req.Body, BodyHTML: req.BodyHTML, Files: attachedFiles(req.Attachments),
		QueueID: req.QueueID,
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	ticket, err := h.portal.PortalTicketOf(c, caller, opened.ID)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newPortalTicketResponse(*ticket), nil
}

// Answer handles POST /api/v1/portal/tickets/{id}/articles: the customer's
// answer, whose ticketId says which ticket it landed in - a new one, where the
// ticket was finished and its queue opens one for an answer.
func (h *PortalHandler) Answer(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermPortalUse)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req PortalAnswerRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	article, err := h.portal.AnswerFromPortal(c, caller, id, command.PortalAnswerCommand{
		Subject: req.Subject, Body: req.Body, BodyHTML: req.BodyHTML, Files: attachedFiles(req.Attachments),
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	return PortalArticleResponse{
		ID: article.ID, TicketID: article.TicketID, Sender: string(article.Sender), Channel: string(article.Channel),
		Own: true, AuthorName: caller.User.Name, Subject: article.Subject, Body: article.Body,
		BodyHTML: article.BodyHTML, CreatedAt: article.CreatedAt, Attachments: attachmentResponses(article.Files),
	}, nil
}

// Upload handles POST /api/v1/portal/tickets/{id}/articles/{article}/attachments:
// a file kept with an article the caller wrote.
func (h *PortalHandler) Upload(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermPortalUse)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	articleID, err := parseUint(c.PathParam("article"), "article")
	if err != nil {
		return nil, toHTTPError(err)
	}

	file, err := readUpload(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	attachment, err := h.portal.AttachFromPortal(c, caller, id, articleID, file)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newAttachmentResponse(attachment), nil
}

// Download handles GET /api/v1/portal/tickets/{id}/attachments/{attachment},
// see toBeSaved.
func (h *PortalHandler) Download(c *gofr.Context) (any, error) {
	return toBeSaved(h.attachment(c))
}

// Show handles GET /api/v1/portal/tickets/{id}/attachments/{attachment}/{name},
// see toBeShown.
func (h *PortalHandler) Show(c *gofr.Context) (any, error) {
	return toBeShown(h.attachment(c))
}

// attachment reads the file a request names, of an article the caller is shown.
func (h *PortalHandler) attachment(c *gofr.Context) (*model.Attachment, error) {
	caller, err := h.authz.Require(c, model.PermPortalUse)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	attachmentID, err := parseUint(c.PathParam("attachment"), "attachment")
	if err != nil {
		return nil, toHTTPError(err)
	}

	attachment, err := h.portal.PortalAttachment(c, caller, id, attachmentID)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return attachment, nil
}
