package rest

import (
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MailOAuthCallbackPath is where a provider sends the browser back to after a
// sign-in for a mail profile. Not an API route but a page, as the OpenID
// sign-in's is: the interface hands what came back to Finish.
const MailOAuthCallbackPath = "/mail-oauth/done"

// MailOAuthHandler serves the profiles the installation signs in to a mail
// provider with, set up with communication:write beside the mailboxes and the
// outgoing server that sign in through them.
type MailOAuthHandler struct {
	profiles *service.MailOAuthApplicationService
	authz    *Authorizer
}

// NewMailOAuthHandler creates the profiles' handler.
func NewMailOAuthHandler(profiles *service.MailOAuthApplicationService, authz *Authorizer) *MailOAuthHandler {
	return &MailOAuthHandler{profiles: profiles, authz: authz}
}

// MailOAuthProfileResponse is a profile as the API hands it out: never its
// client secret or its refresh token, only whether there are any.
type MailOAuthProfileResponse struct {
	ID              uint   `json:"id"`
	Name            string `json:"name"`
	AuthURL         string `json:"authUrl"`
	TokenURL        string `json:"tokenUrl"`
	ClientID        string `json:"clientId"`
	ClientSecretSet bool   `json:"clientSecretSet"`
	Scope           string `json:"scope"`
	PKCE            bool   `json:"pkce"`
	Valid           bool   `json:"valid"`
	ValidityResponse
	Authorized   bool       `json:"authorized"`
	AuthorizedAt *time.Time `json:"authorizedAt"`
}

// SaveMailOAuthProfileRequest creates or changes a profile; on a change an
// absent field is left as it was, and a client secret not given is kept.
type SaveMailOAuthProfileRequest struct {
	Name         *string `json:"name"`
	AuthURL      *string `json:"authUrl"`
	TokenURL     *string `json:"tokenUrl"`
	ClientID     *string `json:"clientId"`
	ClientSecret *string `json:"clientSecret"`
	Scope        *string `json:"scope"`
	PKCE         *bool   `json:"pkce"`
	Valid        *bool   `json:"valid"`
	ValidityRequest
}

func (r SaveMailOAuthProfileRequest) command() command.MailOAuthProfileCommand {
	return command.MailOAuthProfileCommand{
		Name: r.Name, AuthURL: r.AuthURL, TokenURL: r.TokenURL, ClientID: r.ClientID, ClientSecret: r.ClientSecret,
		Scope: r.Scope, PKCE: r.PKCE, Valid: r.Valid, Validity: r.validity(),
	}
}

func newMailOAuthProfileResponse(profile *model.MailOAuthProfile) MailOAuthProfileResponse {
	return MailOAuthProfileResponse{
		ID: profile.ID, Name: profile.Name, AuthURL: profile.AuthURL, TokenURL: profile.TokenURL,
		ClientID: profile.ClientID, ClientSecretSet: profile.ClientSecret != "", Scope: profile.Scope,
		PKCE: profile.PKCE, Valid: profile.Valid, ValidityResponse: validityResponse(profile.Valid, profile.InvalidForNow), Authorized: profile.Authorized(), AuthorizedAt: profile.AuthorizedAt,
	}
}

// MailOAuthSignInResponse is where the browser goes to sign in at the
// provider, and the address the provider sends it back to, which is the one to
// register with the application there.
type MailOAuthSignInResponse struct {
	URL         string `json:"url"`
	RedirectURI string `json:"redirectUri"`
}

// FinishMailOAuthRequest is what the provider sent the browser back with.
type FinishMailOAuthRequest struct {
	State string `json:"state"`
	Code  string `json:"code"`
}

// Authorize handles POST /api/v1/mail-oauth-profiles/{id}/authorize: where the
// caller's browser goes to sign in at the provider through the profile.
func (h *MailOAuthHandler) Authorize(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermCommunicationWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	redirect := MailOAuthCallbackPath
	if request := requestOf(c); request != nil {
		redirect = requestOrigin(request) + MailOAuthCallbackPath
	}

	address, err := h.profiles.BeginSignIn(c, id, principal.User.ID, redirect)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return MailOAuthSignInResponse{URL: address, RedirectURI: redirect}, nil
}

// Finish handles POST /api/v1/mail-oauth-profiles/{id}/finish: the code the
// provider sent the caller's browser back with, traded for the refresh token
// the installation keeps.
func (h *MailOAuthHandler) Finish(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermCommunicationWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var request FinishMailOAuthRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	profile, err := h.profiles.FinishSignIn(c, id, principal.User.ID, request.State, request.Code)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailOAuthProfileResponse(profile), nil
}

// List handles GET /api/v1/mail-oauth-profiles.
func (h *MailOAuthHandler) List(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	profiles, err := h.profiles.List(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]MailOAuthProfileResponse, 0, len(profiles))
	for _, profile := range profiles {
		items = append(items, newMailOAuthProfileResponse(profile))
	}

	return listResponse[MailOAuthProfileResponse]{Items: items, TotalCount: uint(len(items))}, nil
}

// Get handles GET /api/v1/mail-oauth-profiles/{id}.
func (h *MailOAuthHandler) Get(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	profile, err := h.profiles.Get(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailOAuthProfileResponse(profile), nil
}

// Create handles POST /api/v1/mail-oauth-profiles.
func (h *MailOAuthHandler) Create(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	var request SaveMailOAuthProfileRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	profile, err := h.profiles.Create(c, request.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailOAuthProfileResponse(profile), nil
}

// Update handles PUT /api/v1/mail-oauth-profiles/{id}.
func (h *MailOAuthHandler) Update(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var request SaveMailOAuthProfileRequest
	if err := c.Bind(&request); err != nil {
		return nil, toHTTPError(apperror.Invalidf("invalid request body"))
	}

	profile, err := h.profiles.Update(c, id, request.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newMailOAuthProfileResponse(profile), nil
}

// Delete handles DELETE /api/v1/mail-oauth-profiles/{id}.
func (h *MailOAuthHandler) Delete(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCommunicationWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.profiles.Delete(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return nil, nil
}
