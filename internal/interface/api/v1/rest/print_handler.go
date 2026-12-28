package rest

import (
	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/http/response"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// PrintHandler hands out what is printed, as PDF files, in the language the page asks
// for as it does for a workbook.
type PrintHandler struct {
	prints *service.PrintService
	authz  *Authorizer
}

// NewPrintHandler wires the handler.
func NewPrintHandler(prints *service.PrintService, authz *Authorizer) *PrintHandler {
	return &PrintHandler{prints: prints, authz: authz}
}

// Ticket handles GET /api/v1/tickets/{id}/print: a ticket with everything written in it.
func (h *PrintHandler) Ticket(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return printed(h.prints.Ticket(c, caller, id, language(c)))
}

// TicketArticle handles GET /api/v1/tickets/{id}/articles/{article}/print: one article
// of a ticket.
func (h *PrintHandler) TicketArticle(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	article, err := parseUint(c.PathParam("article"), "article")
	if err != nil {
		return nil, toHTTPError(err)
	}

	return printed(h.prints.TicketArticle(c, caller, id, article, language(c)))
}

// printed answers with a print. The page names the file when it saves it, for the reason
// toBeSaved gives.
func printed(content []byte, err error) (any, error) {
	if err != nil {
		return nil, toHTTPError(err)
	}

	return response.File{Content: content, ContentType: typeOfPDF}, nil
}
