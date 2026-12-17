package rest

import (
	"errors"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/qrcode"
)

// AuthHandler serves sign-in, sign-out and two-factor enrolment.
type AuthHandler struct {
	sessions *service.SessionService
	authz    *Authorizer
	issuer   func(c *gofr.Context) string
	timezone InstanceTimezoneFunc

	// kerberos says whether a sign-in with a Kerberos ticket can succeed here;
	// nil where none is set up. See WithKerberos.
	kerberos func() bool

	// maintenance is what the installation is doing, if anything. Nil on an
	// installation that has no maintenance state to read, which is the same as
	// not being out of service.
	maintenance MaintenanceState

	// tokens resolves a personal token for a sign-in with one; nil where none is
	// allowed. See WithTokens.
	tokens *service.APITokenService
}

// WithMaintenance lets sign-in know the installation is out of service.
//
// The middleware in front of this cannot decide it. Maintenance mode turns away
// everybody except whoever may administer the installation, and which of those
// two a request is cannot be known until the credentials in it have been
// checked - which is what this handler does. So /auth/login is exempt from the
// middleware, and the decision is made here instead, once there is somebody to
// make it about.
func (h *AuthHandler) WithMaintenance(state MaintenanceState) *AuthHandler {
	h.maintenance = state

	return h
}

// NewAuthHandler creates the handler. issuer is the name authenticator apps
// display next to the account, asked per enrolment so that it is the name the
// installation has at the time rather than the one it started with.
func NewAuthHandler(
	sessions *service.SessionService,
	authz *Authorizer,
	issuer func(c *gofr.Context) string,
	timezone InstanceTimezoneFunc,
) *AuthHandler {
	return &AuthHandler{sessions: sessions, authz: authz, issuer: issuer, timezone: timezone}
}

// LoginRequest is the sign-in payload.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`

	// TOTP is only needed when the account has a second factor.
	TOTP string `json:"totp"`
}

// LoginResponse reports the outcome of a sign-in attempt.
type LoginResponse struct {
	// Pointers so a challenge response carries no hollow user object that a
	// client could mistake for a real account.
	User        *UserResponse `json:"user,omitempty"`
	Permissions []string      `json:"permissions,omitempty"`

	// TOTPRequired tells the client to ask for the code and retry, rather
	// than reporting the sign-in as failed.
	TOTPRequired bool `json:"totpRequired"`

	// AppContracts is the range of contracts with the Android app this
	// installation serves, answered only to a sign-in with a token, which is how
	// the app signs in.
	AppContracts *AppContracts `json:"appContracts,omitempty"`
}

// Login handles POST /api/v1/auth/login.
func (h *AuthHandler) Login(c *gofr.Context) (any, error) {
	var req LoginRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	result, err := h.sessions.Login(c, req.Email, req.Password, req.TOTP)
	if err != nil {
		// A missing second factor is not a failure; the client has to be told
		// to collect the code.
		if errors.Is(err, service.ErrTOTPRequired) {
			return LoginResponse{TOTPRequired: true}, nil
		}

		// Said rather than left vague: only a password that matched is ever told
		// how its account stands - see AuthService.refuseOutOfUse.
		if service.OutOfUse(err) {
			return nil, toHTTPError(err)
		}

		// The answer stays deliberately vague - somebody who is not signed in
		// learns nothing about why - but the reason must not vanish with it.
		// Without this line an unreachable directory, a database that has gone
		// away and a mistyped password are the same event to whoever has to work
		// out why nobody can sign in: a 401 and nothing else.
		//
		// Not wrong credentials or a mistyped code, which are the ordinary case
		// and would bury the rest under every typo anybody makes. What else
		// refuses a sign-in is the installation's to settle - the directory
		// accepted the password, and the address belongs here to the account of
		// another entry - and is said at WARN, as a refused ticket is.
		switch {
		case apperror.KindOf(err) == apperror.KindInternal:
			c.Logger.Errorf("sign-in for %q could not be completed: %v", req.Email, err)
		case !mistypedCredentials(err):
			c.Logger.Warnf("sign-in for %q refused: %v", req.Email, err)
		}

		return nil, unauthorizedError{}
	}

	return completeSignIn(c, h.sessions, h.maintenance, result, h.timezone.resolve(c))
}

// mistypedCredentials is mistypedSecondFactor for a password sign-in, where the
// password itself can be the typo; a ticket cannot.
func mistypedCredentials(err error) bool {
	detail, coded := apperror.Detail(err)

	return mistypedSecondFactor(err) || (coded && detail.Code == "invalidCredentials")
}

// Logout handles POST /api/v1/auth/logout.
func (h *AuthHandler) Logout(c *gofr.Context) (any, error) {
	req := requestOf(c)

	if cookie, err := req.Cookie(SessionCookieName); err == nil {
		if err := h.sessions.Logout(c, cookie.Value); err != nil {
			return nil, toHTTPError(err)
		}
	}

	setCookie(c, expiredCookie(req))

	return map[string]string{"status": "signed out"}, nil
}

// BeginTOTP handles POST /api/v1/me/totp, starting two-factor enrolment.
func (h *AuthHandler) BeginTOTP(c *gofr.Context) (any, error) {
	principal, err := h.authz.Principal(c)
	if err != nil {
		return nil, err
	}

	secret, uri, err := h.sessions.BeginTOTPEnrolment(c, principal.User.ID, h.issuer(c))
	if err != nil {
		return nil, toHTTPError(err)
	}

	// The secret and the URI stay: an authenticator app takes a typed key, which is
	// the way in on a machine with no camera and the fallback when a code will not
	// scan. The QR code is what everybody else does - reading sixteen characters off
	// one screen into another is where enrolment goes wrong.
	//
	// Rendered here rather than in the browser because the alternative was a QR
	// encoder in JavaScript, and a picture whose only purpose is to be read by a
	// machine is not something to hand-roll on either side.
	response := map[string]string{"secret": secret, "uri": uri}

	// A code that failed to render must not stop the enrolment: the key is on
	// screen either way, and refusing the request would take the working path down
	// with the decorative one.
	if code, err := qrcode.SVGDataURI(uri); err == nil {
		response["qr"] = code
	} else {
		c.Logger.Errorf("could not render the two-factor QR code: %v", err)
	}

	return response, nil
}

// askingWith reads the account behind the request and fills req from the body,
// which is how every personal setting under /me begins.
//
// It was those six lines five times over, character for character - which is
// the state repeated code is in right before it stops being identical, and the
// point at which a fix reaches one copy and not the other four.
//
// The order is the reason this is a function rather than a note asking for it:
// who is asking is settled before the body is read, so a request from nobody is
// refused without decoding anything it sent.
func (h *AuthHandler) askingWith(c *gofr.Context, req any) (uint, error) {
	principal, err := h.authz.Principal(c)
	if err != nil {
		return 0, err
	}

	if err := bind(c, req); err != nil {
		return 0, toHTTPError(err)
	}

	return principal.User.ID, nil
}

// ConfirmTOTP handles PUT /api/v1/me/totp, activating the second factor.
func (h *AuthHandler) ConfirmTOTP(c *gofr.Context) (any, error) {
	var req struct {
		Code string `json:"code"`
	}

	id, err := h.askingWith(c, &req)
	if err != nil {
		return nil, err
	}

	if err := h.sessions.ConfirmTOTP(c, id, req.Code); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "two-factor authentication enabled"}, nil
}

// DisableTOTP handles DELETE /api/v1/me/totp.
func (h *AuthHandler) DisableTOTP(c *gofr.Context) (any, error) {
	principal, err := h.authz.Principal(c)
	if err != nil {
		return nil, err
	}

	// The code travels as a parameter because a DELETE body is not reliably
	// forwarded by proxies.
	code := c.Param("code")
	if code == "" {
		return nil, toHTTPError(apperror.InvalidFields("code"))
	}

	if err := h.sessions.DisableTOTP(c, principal.User.ID, code); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "two-factor authentication disabled"}, nil
}

// SetLanguage handles PUT /api/v1/me/language.
func (h *AuthHandler) SetLanguage(c *gofr.Context) (any, error) {
	var req struct {
		Language string `json:"language"`
	}

	id, err := h.askingWith(c, &req)
	if err != nil {
		return nil, err
	}

	if err := h.sessions.SetLanguage(c, id, req.Language); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "language saved"}, nil
}

// SetTheme handles PUT /api/v1/me/theme.
//
// An empty value is meaningful and not an omission: it clears the choice so the
// screen follows the time of day again.
func (h *AuthHandler) SetTheme(c *gofr.Context) (any, error) {
	var req struct {
		Theme string `json:"theme"`
	}

	id, err := h.askingWith(c, &req)
	if err != nil {
		return nil, err
	}

	if err := h.sessions.SetTheme(c, id, req.Theme); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "appearance saved"}, nil
}

// SetDashboard handles PUT /api/v1/me/dashboard: the order of the caller's tiles
// on the welcome screen, by the tiles' names, or none for the order the screen
// ships with.
func (h *AuthHandler) SetDashboard(c *gofr.Context) (any, error) {
	var req struct {
		Tiles []string `json:"tiles"`
	}

	id, err := h.askingWith(c, &req)
	if err != nil {
		return nil, err
	}

	if err := h.sessions.SetDashboard(c, id, req.Tiles); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]any{"tiles": append([]string{}, req.Tiles...)}, nil
}

// SetTimezone handles PUT /api/v1/me/timezone.
//
// An empty value is meaningful and not an omission: it clears the personal
// setting so the account follows the instance-wide zone again.
func (h *AuthHandler) SetTimezone(c *gofr.Context) (any, error) {
	var req struct {
		Timezone string `json:"timezone"`
	}

	id, err := h.askingWith(c, &req)
	if err != nil {
		return nil, err
	}

	if err := h.sessions.SetTimezone(c, id, req.Timezone); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "timezone saved"}, nil
}

// SetTourSeen handles PUT /api/v1/me/tour.
func (h *AuthHandler) SetTourSeen(c *gofr.Context) (any, error) {
	var req struct {
		Seen bool `json:"seen"`
	}

	id, err := h.askingWith(c, &req)
	if err != nil {
		return nil, err
	}

	if err := h.sessions.SetTourSeen(c, id, req.Seen); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]any{"tourSeen": req.Seen}, nil
}

// Languages handles GET /api/v1/languages, so the UI offers exactly the
// languages that have translations.
func (*AuthHandler) Languages(_ *gofr.Context) (any, error) {
	return map[string][]string{"languages": model.SupportedLanguages()}, nil
}

func permissionsOf(principal *service.Principal) []string {
	if principal.Permissions == nil {
		return []string{}
	}

	return principal.Permissions
}
