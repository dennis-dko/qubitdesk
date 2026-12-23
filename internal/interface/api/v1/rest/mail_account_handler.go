package rest

import (
	"context"
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MailAccountHandler serves the mailboxes tickets arrive through, set up with
// communication:write.
type MailAccountHandler struct {
	accounts *service.MailAccountApplicationService
	intake   *service.MailIntakeApplicationService
	authz    *Authorizer
}

// NewMailAccountHandler creates the mailboxes' handler.
func NewMailAccountHandler(
	accounts *service.MailAccountApplicationService,
	intake *service.MailIntakeApplicationService,
	authz *Authorizer,
) *MailAccountHandler {
	return &MailAccountHandler{accounts: accounts, intake: intake, authz: authz}
}

// MailReadingResponse is what reading a mailbox did.
type MailReadingResponse struct {
	Opened   int      `json:"opened"`
	Answered int      `json:"answered"`
	Known    int      `json:"known"`
	Own      int      `json:"own"`
	Ignored  int      `json:"ignored"`
	Failed   []string `json:"failed"`
}

// Read handles POST /api/v1/mail-accounts/{id}/read: reads the mailbox now,
// as the minute's reading would.
func (h *MailAccountHandler) Read(c *gofr.Context) (any, error) {
	return h.readNow(c, h.intake.ReadOne)
}

// Reread handles POST /api/v1/mail-accounts/{id}/reread: reads again the
// messages a reading could not take in.
func (h *MailAccountHandler) Reread(c *gofr.Context) (any, error) {
	return h.readNow(c, h.intake.RereadOne)
}

// readNow reads the mailbox the path names the way read does, and says what
// came of it.
func (h *MailAccountHandler) readNow(
	c *gofr.Context,
	read func(ctx context.Context, id uint) (service.MailboxReading, error),
) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	reading, err := read(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if reading.Err != nil {
		return nil, toHTTPError(reading.Err)
	}

	failed := reading.Failed
	if failed == nil {
		failed = []string{}
	}

	return MailReadingResponse{
		Opened: reading.Opened, Answered: reading.Answered, Known: reading.Known, Own: reading.Own,
		Ignored: reading.Ignored, Failed: failed,
	}, nil
}

// MailAccountResponse is a mailbox as the API hands it out: whether it has a
// password, and never the password.
type MailAccountResponse struct {
	ID          uint       `json:"id"`
	Name        string     `json:"name"`
	Host        string     `json:"host"`
	Port        int        `json:"port"`
	Username    string     `json:"username"`
	PasswordSet bool       `json:"passwordSet"`
	Security    string     `json:"security"`
	Folder      string     `json:"folder"`
	QueueID     uint       `json:"queueId"`
	Active      bool       `json:"active"`
	LastFetchAt *time.Time `json:"lastFetchAt"`
	LastError   string     `json:"lastError"`
	Comment     string     `json:"comment"`

	OAuthProfileID *uint `json:"oauthProfileId"`
}

// SaveMailAccountRequest is a mailbox to make, or what to change about one.
// ClearOAuthProfile takes its sign-in profile away, which an absent
// OAuthProfileID cannot say.
type SaveMailAccountRequest struct {
	Name     *string `json:"name"`
	Host     *string `json:"host"`
	Port     *int    `json:"port"`
	Username *string `json:"username"`
	Password *string `json:"password"`
	Security *string `json:"security"`
	Folder   *string `json:"folder"`
	QueueID  *uint   `json:"queueId"`
	Active   *bool   `json:"active"`
	Comment  *string `json:"comment"`

	OAuthProfileID    *uint `json:"oauthProfileId"`
	ClearOAuthProfile bool  `json:"clearOAuthProfile"`
}

// CheckMailAccountRequest is a mailbox to try, and the one it would replace.
type CheckMailAccountRequest struct {
	ID *uint `json:"id"`
	SaveMailAccountRequest
}

// MailCheckResponse is what trying a mailbox found: how many messages its
// folder holds.
type MailCheckResponse struct {
	Messages uint32 `json:"messages"`
}

func (r SaveMailAccountRequest) command() command.SaveMailAccountCommand {
	return command.SaveMailAccountCommand{
		Name: r.Name, Host: r.Host, Port: r.Port, Username: r.Username, Password: r.Password,
		Security: r.Security, Folder: r.Folder, QueueID: r.QueueID, Active: r.Active, Comment: r.Comment,
		OAuthProfileID: r.OAuthProfileID, ClearOAuthProfile: r.ClearOAuthProfile,
	}
}

func newMailAccountResponse(account *model.MailAccount) MailAccountResponse {
	return MailAccountResponse{
		ID: account.ID, Name: account.Name, Host: account.Host, Port: account.Port, Username: account.Username,
		PasswordSet: account.Password != "", Security: string(account.Security), Folder: account.Folder,
		QueueID: account.QueueID, Active: account.Active, LastFetchAt: account.LastFetchAt,
		LastError: account.LastError, Comment: account.Comment, OAuthProfileID: account.OAuthProfileID,
	}
}

// List handles GET /api/v1/mail-accounts.
func (h *MailAccountHandler) List(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	accounts, err := h.accounts.List(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]MailAccountResponse, 0, len(accounts))
	for _, account := range accounts {
		items = append(items, newMailAccountResponse(account))
	}

	return listResponse[MailAccountResponse]{Items: items, TotalCount: uint(len(items))}, nil
}

// Get handles GET /api/v1/mail-accounts/{id}.
func (h *MailAccountHandler) Get(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	account, err := h.accounts.Get(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailAccountResponse(account), nil
}

// Create handles POST /api/v1/mail-accounts.
func (h *MailAccountHandler) Create(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	var request SaveMailAccountRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	account, err := h.accounts.Create(c, request.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailAccountResponse(account), nil
}

// Update handles PUT /api/v1/mail-accounts/{id}.
func (h *MailAccountHandler) Update(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var request SaveMailAccountRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	account, err := h.accounts.Update(c, id, request.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailAccountResponse(account), nil
}

// Delete handles DELETE /api/v1/mail-accounts/{id}.
func (h *MailAccountHandler) Delete(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.accounts.Delete(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return nil, nil
}

// Check handles POST /api/v1/mail-accounts/check: signs in to a mailbox as it
// would be saved, and keeps nothing.
func (h *MailAccountHandler) Check(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	var request CheckMailAccountRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	messages, err := h.accounts.Check(c, command.CheckMailAccountCommand{
		ID: request.ID, Account: request.command(),
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	return MailCheckResponse{Messages: messages}, nil
}
