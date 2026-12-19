package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MailServerHandler serves the server the installation's mail goes out through,
// set up with communication:write beside the mailboxes it answers.
type MailServerHandler struct {
	outgoing *service.OutgoingMailApplicationService
	authz    *Authorizer
}

// NewMailServerHandler creates the outgoing server's handler.
func NewMailServerHandler(outgoing *service.OutgoingMailApplicationService, authz *Authorizer) *MailServerHandler {
	return &MailServerHandler{outgoing: outgoing, authz: authz}
}

// MailServerRequest is the outgoing server as its card sends it, all of it at
// once: a password left empty keeps the stored one, and a host left empty sends
// nothing.
type MailServerRequest struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`

	OAuthProfileID *uint `json:"oauthProfileId"`
}

// MailServerResponse is the outgoing server without its password, which is
// never handed out - only whether one is kept.
type MailServerResponse struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Security    string `json:"security"`
	Username    string `json:"username"`
	PasswordSet bool   `json:"passwordSet"`
	From        string `json:"from"`

	OAuthProfileID *uint `json:"oauthProfileId"`
}

// MailServerCheckResponse is what trying the outgoing server found: that it
// took the sign-in and the address mail goes out from.
type MailServerCheckResponse struct {
	Checked bool `json:"checked"`
}

func (r MailServerRequest) command() command.OutgoingMailCommand {
	return command.OutgoingMailCommand{
		Host: r.Host, Port: r.Port, Security: r.Security, Username: r.Username, Password: r.Password, From: r.From,
		OAuthProfileID: r.OAuthProfileID,
	}
}

func newMailServerResponse(server model.OutgoingMail) MailServerResponse {
	return MailServerResponse{
		Host: server.Host, Port: server.Port, Security: string(server.Security), Username: server.Username,
		PasswordSet: server.Password != "", From: server.From, OAuthProfileID: server.OAuthProfileID,
	}
}

// Get handles GET /api/v1/mail-server.
func (h *MailServerHandler) Get(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	server, err := h.outgoing.OutgoingMail(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailServerResponse(server), nil
}

// Save handles PUT /api/v1/mail-server: keeps the outgoing server whole.
func (h *MailServerHandler) Save(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	var request MailServerRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	server, err := h.outgoing.Save(c, request.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailServerResponse(server), nil
}

// Check handles POST /api/v1/mail-server/check: signs in to the outgoing
// server as the body has it and offers it the address mail goes out from,
// sending and keeping nothing.
func (h *MailServerHandler) Check(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	var request MailServerRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	if err := h.outgoing.Check(c, request.command()); err != nil {
		return nil, toHTTPError(err)
	}

	return MailServerCheckResponse{Checked: true}, nil
}
