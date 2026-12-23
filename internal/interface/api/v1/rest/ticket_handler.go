package rest

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// TicketHandler serves the tickets under /tickets.
//
// Each route asks for its right first - tickets:read, tickets:create,
// tickets:write or tickets:delete - and refuses without it, because that says
// something about the caller and nothing about any ticket. Which tickets the
// caller reaches is the service's to decide, and a ticket out of reach is not
// found.
type TicketHandler struct {
	tickets service.TicketService
	authz   *Authorizer
}

// NewTicketHandler creates the ticket handler.
func NewTicketHandler(tickets service.TicketService, authz *Authorizer) *TicketHandler {
	return &TicketHandler{tickets: tickets, authz: authz}
}

// TicketResponse is a ticket as the API hands it out, with the names of the
// people it names - a reader who may not list the accounts still has to see who
// owns a ticket.
type TicketResponse struct {
	ID               uint       `json:"id"`
	Number           string     `json:"number"`
	Title            string     `json:"title"`
	QueueID          uint       `json:"queueId"`
	StateID          uint       `json:"stateId"`
	PriorityID       uint       `json:"priorityId"`
	TypeID           uint       `json:"typeId"`
	OwnerID          *uint      `json:"ownerId"`
	OwnerName        string     `json:"ownerName"`
	ResponsibleID    *uint      `json:"responsibleId"`
	ResponsibleName  string     `json:"responsibleName"`
	ContactID        *uint      `json:"contactId"`
	ContactName      string     `json:"contactName"`
	OrganisationID   *uint      `json:"organisationId"`
	OrganisationName string     `json:"organisationName"`
	Locked           bool       `json:"locked"`
	LockedAt         *time.Time `json:"lockedAt"`
	Channel          string     `json:"channel"`
	CreatedBy        *uint      `json:"createdBy"`
	CreatedByName    string     `json:"createdByName"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	ClosedAt         *time.Time `json:"closedAt"`
	PendingUntil     *time.Time `json:"pendingUntil"`

	// MergedInto is the ticket this one was merged into, once it was.
	MergedInto *uint `json:"mergedInto"`

	// ServiceLevelID is the service level the ticket is owed; the moments are
	// empty for a promise it does not make, and Escalated says one has run out
	// unkept.
	ServiceLevelID   *uint      `json:"serviceLevelId"`
	FirstResponseDue *time.Time `json:"firstResponseDue"`
	FirstResponseAt  *time.Time `json:"firstResponseAt"`
	SolutionDue      *time.Time `json:"solutionDue"`
	UpdateDue        *time.Time `json:"updateDue"`
	Escalated        bool       `json:"escalated"`

	// Unread is how many of its articles the caller has yet to read, and Watching
	// whether they watch it.
	Unread   uint `json:"unread"`
	Watching bool `json:"watching"`
}

// TicketDetailResponse is one ticket with what is read about it beside: the
// time noted on it, where an answer by mail goes and its dynamic fields.
type TicketDetailResponse struct {
	TicketResponse

	AccountedMinutes int `json:"accountedMinutes"`

	// ContactAddress is the contact's address, which an answer by mail is
	// offered to where the customer has not written by mail. Read with one
	// ticket rather than with a list, which has no answer to write.
	ContactAddress string `json:"contactAddress,omitempty"`

	// Fields are the values of the ticket's dynamic fields, by field name, as
	// they are kept; read with one ticket rather than with a list.
	Fields map[string][]string `json:"fields"`
}

// CreateTicketRequest opens a ticket with the article it starts from.
type CreateTicketRequest struct {
	Title           *string    `json:"title"`
	QueueID         *uint      `json:"queueId"`
	StateID         *uint      `json:"stateId"`
	PriorityID      *uint      `json:"priorityId"`
	TypeID          *uint      `json:"typeId"`
	PendingUntil    *time.Time `json:"pendingUntil"`
	OwnerID         *uint      `json:"ownerId"`
	ResponsibleID   *uint      `json:"responsibleId"`
	ContactID       *uint      `json:"contactId"`
	OrganisationID  *uint      `json:"organisationId"`
	ServiceLevelID  *uint      `json:"serviceLevelId"`
	Channel         *string    `json:"channel"`
	CustomerVisible bool       `json:"customerVisible"`
	Subject         *string    `json:"subject"`
	Body            *string    `json:"body"`
	BodyHTML        *string    `json:"bodyHtml"`
	Minutes         int        `json:"minutes"`

	// Fields are the values of the ticket's dynamic fields, by field name.
	Fields map[string][]string `json:"fields"`
}

// UpdateTicketRequest changes a ticket; an absent field is left as it was, and
// ClearOwner and ClearResponsible take the person off, because an id sent as
// null cannot be told apart from one that was not sent.
type UpdateTicketRequest struct {
	Title             *string    `json:"title"`
	QueueID           *uint      `json:"queueId"`
	StateID           *uint      `json:"stateId"`
	PriorityID        *uint      `json:"priorityId"`
	TypeID            *uint      `json:"typeId"`
	PendingUntil      *time.Time `json:"pendingUntil"`
	OwnerID           *uint      `json:"ownerId"`
	ClearOwner        bool       `json:"clearOwner"`
	ResponsibleID     *uint      `json:"responsibleId"`
	ClearResponsible  bool       `json:"clearResponsible"`
	ContactID         *uint      `json:"contactId"`
	ClearContact      bool       `json:"clearContact"`
	OrganisationID    *uint      `json:"organisationId"`
	ClearOrganisation bool       `json:"clearOrganisation"`
	ServiceLevelID    *uint      `json:"serviceLevelId"`
	ClearServiceLevel bool       `json:"clearServiceLevel"`
	Locked            *bool      `json:"locked"`

	// Fields changes the dynamic fields it names, by field name; an empty list
	// clears one, and a field it does not name stays as it was.
	Fields map[string][]string `json:"fields"`
}

// ArticleRequest writes an article in a ticket, with the time worked for it and
// the files it is written with - and, for an answer by mail, whom it goes to.
type ArticleRequest struct {
	Channel         *string              `json:"channel"`
	CustomerVisible bool                 `json:"customerVisible"`
	Subject         *string              `json:"subject"`
	Body            *string              `json:"body"`
	BodyHTML        *string              `json:"bodyHtml"`
	Minutes         int                  `json:"minutes"`
	To              *string              `json:"to"`
	Cc              *string              `json:"cc"`
	Bcc             *string              `json:"bcc"`
	Attachments     []ArticleFileRequest `json:"attachments"`
	Forwards        *uint                `json:"forwards"`
}

// ArticleFileRequest is a file an article is written with, its content in
// base64, so that an article and its files are one request and one transaction.
type ArticleFileRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Content     []byte `json:"content"`
}

// ArticleResponse is an article as the API hands it out: BodyHTML is its body as
// it is formatted, empty where it is words alone.
type ArticleResponse struct {
	ID              uint      `json:"id"`
	Sender          string    `json:"sender"`
	Channel         string    `json:"channel"`
	CustomerVisible bool      `json:"customerVisible"`
	Subject         string    `json:"subject"`
	Body            string    `json:"body"`
	BodyHTML        string    `json:"bodyHtml"`
	AuthorID        *uint     `json:"authorId"`
	AuthorName      string    `json:"authorName"`
	CreatedAt       time.Time `json:"createdAt"`

	// From is the sender a message that arrived by mail named, which is who
	// wrote an article no account wrote, or the address an answer by mail goes
	// out from; empty for one that went nowhere. To and Cc are whom a message
	// was written and copied to.
	From string `json:"from"`
	To   string `json:"to"`
	Cc   string `json:"cc"`

	// Sending is how an answer by mail goes out; none for an article that goes
	// nowhere.
	Sending *ArticleSendingResponse `json:"sending"`

	// Attachments are the files that came with the article, never null.
	Attachments []AttachmentResponse `json:"attachments"`

	// Unread says that the caller has yet to read the article.
	Unread bool `json:"unread"`
}

// ArticleSendingResponse is how far an answer by mail has come: waiting for an
// attempt, sent, or failed for good with what the server said - and its blind
// copies, which the staff are shown and the customer never is.
type ArticleSendingResponse struct {
	State         string     `json:"state"`
	Bcc           string     `json:"bcc"`
	Attempts      int        `json:"attempts"`
	LastError     string     `json:"lastError"`
	NextAttemptAt *time.Time `json:"nextAttemptAt"`
	SentAt        *time.Time `json:"sentAt"`
}

// HistoryResponse is one line of a ticket's history.
type HistoryResponse struct {
	At        time.Time `json:"at"`
	Actor     string    `json:"actor"`
	ActorID   *uint     `json:"actorId"`
	ActorName string    `json:"actorName"`
	Event     string    `json:"event"`
	OldValue  string    `json:"oldValue"`
	NewValue  string    `json:"newValue"`
}

// AssigneeResponse is somebody a ticket in a queue can be given to.
type AssigneeResponse struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// List handles GET /api/v1/tickets.
func (h *TicketHandler) List(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	filter, err := ticketListFilter(c, caller)
	if err != nil {
		return nil, toHTTPError(err)
	}

	tickets, total, err := h.tickets.ListTickets(c, caller, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	names, err := h.names(c, tickets...)
	if err != nil {
		return nil, toHTTPError(err)
	}

	marks, err := h.tickets.Marks(c, caller, tickets...)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]TicketResponse, 0, len(tickets))
	for _, ticket := range tickets {
		items = append(items, newTicketResponse(ticket, names, marks[ticket.ID]))
	}

	return listResponse[TicketResponse]{Items: items, TotalCount: total}, nil
}

// Get handles GET /api/v1/tickets/{id}.
func (h *TicketHandler) Get(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.detail(c, caller, id)
}

// Create handles POST /api/v1/tickets.
func (h *TicketHandler) Create(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketCreate)
	if err != nil {
		return nil, err
	}

	var req CreateTicketRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	ticket, err := h.tickets.CreateTicket(c, caller, command.CreateTicketCommand{
		Title: req.Title, QueueID: req.QueueID, StateID: req.StateID, PriorityID: req.PriorityID,
		TypeID: req.TypeID, PendingUntil: req.PendingUntil, OwnerID: req.OwnerID, ResponsibleID: req.ResponsibleID,
		ContactID: req.ContactID, OrganisationID: req.OrganisationID, ServiceLevelID: req.ServiceLevelID,
		Channel: req.Channel, CustomerVisible: req.CustomerVisible, Subject: req.Subject, Body: req.Body,
		BodyHTML: req.BodyHTML, Minutes: req.Minutes, Fields: req.Fields,
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.detail(c, caller, ticket.ID)
}

// Update handles PUT /api/v1/tickets/{id}.
func (h *TicketHandler) Update(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req UpdateTicketRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	if _, err := h.tickets.UpdateTicket(c, caller, id, command.UpdateTicketCommand{
		Title: req.Title, QueueID: req.QueueID, StateID: req.StateID, PriorityID: req.PriorityID,
		TypeID: req.TypeID, PendingUntil: req.PendingUntil, OwnerID: req.OwnerID, ClearOwner: req.ClearOwner,
		ResponsibleID: req.ResponsibleID, ClearResponsible: req.ClearResponsible,
		ContactID: req.ContactID, ClearContact: req.ClearContact,
		OrganisationID: req.OrganisationID, ClearOrganisation: req.ClearOrganisation,
		ServiceLevelID: req.ServiceLevelID, ClearServiceLevel: req.ClearServiceLevel, Locked: req.Locked,
		Fields: req.Fields,
	}); err != nil {
		return nil, toHTTPError(err)
	}

	return h.detail(c, caller, id)
}

// MergeRequest names the ticket a ticket is merged into.
type MergeRequest struct {
	IntoID uint `json:"intoId"`
}

// Merge handles POST /api/v1/tickets/{id}/merge: the ticket folded into the
// one the request names, and answered as it stands merged.
func (h *TicketHandler) Merge(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req MergeRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	if _, err := h.tickets.MergeTicket(c, caller, id, command.MergeTicketCommand{IntoID: req.IntoID}); err != nil {
		return nil, toHTTPError(err)
	}

	return h.detail(c, caller, id)
}

// Delete handles DELETE /api/v1/tickets/{id}.
func (h *TicketHandler) Delete(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketDelete)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.tickets.DeleteTicket(c, caller, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}

// Articles handles GET /api/v1/tickets/{id}/articles.
func (h *TicketHandler) Articles(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	articles, err := h.tickets.Articles(c, caller, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	authors := make([]uint, 0, len(articles))
	for _, article := range articles {
		if article.AuthorID != nil {
			authors = append(authors, *article.AuthorID)
		}
	}

	names, err := h.tickets.Names(c, authors)
	if err != nil {
		return nil, toHTTPError(err)
	}

	attachments, err := h.tickets.Attachments(c, caller, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	unread, err := h.tickets.UnreadArticles(c, caller, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	byArticle := attachmentsByArticle(attachments)

	return listOf(articles, func(article *model.Article) ArticleResponse {
		response := newArticleResponse(article, names)
		response.Unread = slices.Contains(unread, article.ID)

		if files, ok := byArticle[article.ID]; ok {
			response.Attachments = files
		}

		return response
	}), nil
}

// AddArticle handles POST /api/v1/tickets/{id}/articles.
func (h *TicketHandler) AddArticle(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req ArticleRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	files := make([]command.AttachedFile, 0, len(req.Attachments))
	for _, file := range req.Attachments {
		files = append(files, command.AttachedFile{Name: file.Filename, Type: file.ContentType, Content: file.Content})
	}

	article, err := h.tickets.AddArticle(c, caller, id, command.AddArticleCommand{
		Channel: req.Channel, CustomerVisible: req.CustomerVisible, Subject: req.Subject, Body: req.Body,
		BodyHTML: req.BodyHTML, Minutes: req.Minutes, To: req.To, Cc: req.Cc, Bcc: req.Bcc, Files: files,
		Forwards: req.Forwards,
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	names, err := h.tickets.Names(c, peopleIDs(article.AuthorID))
	if err != nil {
		return nil, toHTTPError(err)
	}

	response := newArticleResponse(article, names)
	for _, file := range article.Files {
		response.Attachments = append(response.Attachments, newAttachmentResponse(file))
	}

	return response, nil
}

// History handles GET /api/v1/tickets/{id}/history.
func (h *TicketHandler) History(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	history, err := h.tickets.History(c, caller, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	actors := make([]uint, 0, len(history))
	for _, entry := range history {
		if entry.ActorID != nil {
			actors = append(actors, *entry.ActorID)
		}
	}

	names, err := h.tickets.Names(c, actors)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]HistoryResponse, 0, len(history))
	for _, entry := range history {
		items = append(items, HistoryResponse{
			At: entry.At, Actor: string(entry.Actor), ActorID: entry.ActorID, ActorName: nameIn(names, entry.ActorID),
			Event: string(entry.Event), OldValue: entry.OldValue, NewValue: entry.NewValue,
		})
	}

	return listResponse[HistoryResponse]{Items: items, TotalCount: uint(len(items))}, nil
}

// Watch handles PUT /api/v1/tickets/{id}/watch.
func (h *TicketHandler) Watch(c *gofr.Context) (any, error) {
	return h.watch(c, true)
}

// Unwatch handles DELETE /api/v1/tickets/{id}/watch.
func (h *TicketHandler) Unwatch(c *gofr.Context) (any, error) {
	return h.watch(c, false)
}

// MarkReadRequest names the articles somebody has read; without any it is every
// article of the ticket.
type MarkReadRequest struct {
	Articles []uint `json:"articles"`
}

// MarkRead handles PUT /api/v1/tickets/{id}/read, and answers how many of the
// ticket's articles the caller has yet to read.
func (h *TicketHandler) MarkRead(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req MarkReadRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	unread, err := h.tickets.MarkRead(c, caller, id, req.Articles)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]uint{"unread": unread}, nil
}

// Assignees handles GET /api/v1/tickets/assignees?queue=: who a ticket in the
// queue can be given to - everybody whose role works in it, whatever else they
// may do.
func (h *TicketHandler) Assignees(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	queue, err := queryUint(c, "queue")
	if err != nil {
		return nil, toHTTPError(err)
	}

	if queue == 0 {
		return nil, toHTTPError(apperror.InvalidFields("queue"))
	}

	people, err := h.tickets.Assignees(c, caller, queue)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(people, func(user *model.User) AssigneeResponse {
		return AssigneeResponse{ID: user.ID, Name: user.Name}
	}), nil
}

func (h *TicketHandler) watch(c *gofr.Context, watching bool) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.tickets.SetWatching(c, caller, id, watching); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]bool{"watching": watching}, nil
}

// detail reads a ticket the way a reader opens it, with what a list leaves out.
func (h *TicketHandler) detail(c *gofr.Context, caller *service.Principal, id uint) (any, error) {
	ticket, err := h.tickets.GetTicket(c, caller, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	minutes, err := h.tickets.AccountedMinutes(c, caller, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	marks, err := h.tickets.Marks(c, caller, ticket)
	if err != nil {
		return nil, toHTTPError(err)
	}

	names, err := h.names(c, ticket)
	if err != nil {
		return nil, toHTTPError(err)
	}

	address, err := h.tickets.ContactAddress(c, ticket)
	if err != nil {
		return nil, toHTTPError(err)
	}

	fields, err := h.tickets.NamedFields(c, ticket)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return TicketDetailResponse{
		TicketResponse: newTicketResponse(ticket, names, marks[id]), AccountedMinutes: minutes,
		ContactAddress: address, Fields: fields,
	}, nil
}

// strictInt reads a number a listing was given, refusing one that is not a
// number rather than reading it as none: a page that is not what was asked for
// is worse than a plain no.
func strictInt(raw, field string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, apperror.InvalidFields(field)
	}

	return value, nil
}

// ticketNames are the names a ticket response carries: of the accounts, the
// contacts and the organisations the tickets name.
type ticketNames struct {
	people, contacts, organisations map[uint]string
}

// names reads every name the tickets name, so a reader who may list neither the
// accounts nor the customers still sees who owns a ticket and who it is for.
func (h *TicketHandler) names(c *gofr.Context, tickets ...*model.Ticket) (ticketNames, error) {
	people, err := h.tickets.Names(c, peopleOf(tickets...))
	if err != nil {
		return ticketNames{}, err
	}

	contacts, organisations, err := h.tickets.CustomerNames(c, tickets)
	if err != nil {
		return ticketNames{}, err
	}

	return ticketNames{people: people, contacts: contacts, organisations: organisations}, nil
}

func newTicketResponse(ticket *model.Ticket, names ticketNames, marks service.TicketMarks) TicketResponse {
	return TicketResponse{
		ID: ticket.ID, Number: ticket.Number, Title: ticket.Title, QueueID: ticket.QueueID,
		StateID: ticket.StateID, PriorityID: ticket.PriorityID, TypeID: ticket.TypeID,
		OwnerID: ticket.OwnerID, OwnerName: nameIn(names.people, ticket.OwnerID),
		ResponsibleID: ticket.ResponsibleID, ResponsibleName: nameIn(names.people, ticket.ResponsibleID),
		ContactID: ticket.ContactID, ContactName: nameIn(names.contacts, ticket.ContactID),
		OrganisationID: ticket.OrganisationID, OrganisationName: nameIn(names.organisations, ticket.OrganisationID),
		Locked: ticket.Locked, LockedAt: ticket.LockedAt, Channel: string(ticket.Channel),
		CreatedBy: ticket.CreatedBy, CreatedByName: nameIn(names.people, ticket.CreatedBy),
		CreatedAt: ticket.CreatedAt, UpdatedAt: ticket.UpdatedAt, ClosedAt: ticket.ClosedAt,
		PendingUntil: ticket.PendingUntil, MergedInto: ticket.MergedInto,
		ServiceLevelID: ticket.ServiceLevelID, FirstResponseDue: ticket.FirstResponseDue,
		FirstResponseAt: ticket.FirstResponseAt, SolutionDue: ticket.SolutionDue, UpdateDue: ticket.UpdateDue,
		Escalated: ticket.Escalated(time.Now()), Unread: marks.Unread, Watching: marks.Watching,
	}
}

func newArticleResponse(article *model.Article, names map[uint]string) ArticleResponse {
	return ArticleResponse{
		ID: article.ID, Sender: string(article.Sender), Channel: string(article.Channel),
		CustomerVisible: article.CustomerVisible, Subject: article.Subject, Body: article.Body, BodyHTML: article.BodyHTML,
		AuthorID: article.AuthorID, AuthorName: nameIn(names, article.AuthorID), From: article.From,
		To: article.To, Cc: article.Cc, Sending: newArticleSendingResponse(article.Sending),
		CreatedAt: article.CreatedAt, Attachments: []AttachmentResponse{},
	}
}

func newArticleSendingResponse(sending *model.ArticleSending) *ArticleSendingResponse {
	if sending == nil {
		return nil
	}

	return &ArticleSendingResponse{
		State: string(sending.State()), Bcc: sending.Bcc, Attempts: sending.Attempts, LastError: sending.LastError,
		NextAttemptAt: sending.NextAttemptAt, SentAt: sending.SentAt,
	}
}

// peopleOf is every account a set of tickets names.
func peopleOf(tickets ...*model.Ticket) []uint {
	ids := make([]uint, 0, 3*len(tickets))
	for _, ticket := range tickets {
		ids = append(ids, peopleIDs(ticket.OwnerID, ticket.ResponsibleID, ticket.CreatedBy)...)
	}

	return ids
}

func peopleIDs(ids ...*uint) []uint {
	out := make([]uint, 0, len(ids))

	for _, id := range ids {
		if id != nil {
			out = append(out, *id)
		}
	}

	return out
}

// nameIn is an account's name, or nothing for nobody and for one that is gone -
// which is what an erased account leaves a ticket naming.
func nameIn(names map[uint]string, id *uint) string {
	if id == nil {
		return ""
	}

	return names[*id]
}
