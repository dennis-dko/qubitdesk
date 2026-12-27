package rest

import (
	"slices"
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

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
// base64, so that an article and its files are one request and one transaction. A
// picture standing in the text says what the text calls it.
type ArticleFileRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	ContentID   string `json:"contentId"`
	Content     []byte `json:"content"`
}

// attachedFiles are the files a request writes an article with.
func attachedFiles(sent []ArticleFileRequest) []command.AttachedFile {
	files := make([]command.AttachedFile, 0, len(sent))
	for _, file := range sent {
		files = append(files, command.AttachedFile{
			Name: file.Filename, Type: file.ContentType, ContentID: file.ContentID, Content: file.Content,
		})
	}

	return files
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
	Minutes         int       `json:"minutes"`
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

	article, err := h.tickets.AddArticle(c, caller, id, command.AddArticleCommand{
		Channel: req.Channel, CustomerVisible: req.CustomerVisible, Subject: req.Subject, Body: req.Body,
		BodyHTML: req.BodyHTML, Minutes: req.Minutes, To: req.To, Cc: req.Cc, Bcc: req.Bcc,
		Files: attachedFiles(req.Attachments), Forwards: req.Forwards,
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	names, err := h.tickets.Names(c, peopleIDs(article.AuthorID))
	if err != nil {
		return nil, toHTTPError(err)
	}

	response := newArticleResponse(article, names)
	response.Attachments = attachmentResponses(article.Files)

	return response, nil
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

func newArticleResponse(article *model.Article, names map[uint]string) ArticleResponse {
	return ArticleResponse{
		ID: article.ID, Sender: string(article.Sender), Channel: string(article.Channel),
		CustomerVisible: article.CustomerVisible, Subject: article.Subject, Body: article.Body, BodyHTML: article.BodyHTML,
		AuthorID: article.AuthorID, AuthorName: nameIn(names, article.AuthorID), Minutes: article.Minutes,
		From: article.From, To: article.To, Cc: article.Cc, Sending: newArticleSendingResponse(article.Sending),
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
