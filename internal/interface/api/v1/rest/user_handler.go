package rest

import (
	"context"
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/query"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	domainservice "github.com/dennis-dko/qubitdesk/internal/domain/service"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// UserHandler serves the user endpoints.
type UserHandler struct {
	users    service.UserService
	domain   *domainservice.UserDomainService
	authz    *Authorizer
	auth     *service.AuthService
	timezone InstanceTimezoneFunc

	// sessions is what a password reset has to reach as well as the password.
	//
	// Whoever resets one does it because something is wrong, and a session still
	// running on a device somewhere is exactly what would be left of it - the
	// cookie goes on working, because a session is not re-checked against the
	// password that opened it.
	sessions *SessionEnder

	// recovery removes the second factor somebody lost with their phone.
	recovery *service.RecoveryService
}

// SessionEnder ends every session an account has open.
//
// An interface rather than the session service itself, because this handler
// needs one thing from it and taking the whole service would make a package that
// administers accounts depend on the one that opens them.
type SessionEnder struct {
	end func(ctx context.Context, userID uint) error
}

// NewSessionEnder wraps whatever can end an account's sessions.
func NewSessionEnder(end func(ctx context.Context, userID uint) error) *SessionEnder {
	return &SessionEnder{end: end}
}

// NewUserHandler creates a user handler.
func NewUserHandler(
	users service.UserService,
	domain *domainservice.UserDomainService,
	authz *Authorizer,
	auth *service.AuthService,
	timezone InstanceTimezoneFunc,
) *UserHandler {
	return &UserHandler{
		users: users, domain: domain, authz: authz, auth: auth, timezone: timezone,
	}
}

// WithSessionEnder gives the handler a way to end the sessions of an account
// whose password has just been reset.
func (h *UserHandler) WithSessionEnder(sessions *SessionEnder) *UserHandler {
	h.sessions = sessions

	return h
}

// WithRecovery gives the handler what removes a lost second factor.
func (h *UserHandler) WithRecovery(recovery *service.RecoveryService) *UserHandler {
	h.recovery = recovery

	return h
}

// List handles GET /api/v1/users
func (h *UserHandler) List(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermUserRead); err != nil {
		return nil, err
	}

	result, err := h.users.ListUsers(c, query.ListUsersQuery{
		Page:  queryInt(c, "page", 0),
		Limit: queryInt(c, "limit", 0),
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listResponse[UserResponse]{
		Items:      newUserResponses(result.Result, h.timezone.resolve(c)),
		TotalCount: result.TotalCount,
	}, nil
}

// Get handles GET /api/v1/users/{id}
func (h *UserHandler) Get(c *gofr.Context) (any, error) {
	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	// Anyone may look at their own account.
	if _, err := h.authz.RequireSelfOr(c, id, model.PermUserRead); err != nil {
		return nil, err
	}

	result, err := h.users.GetUser(c, query.GetUserQuery{ID: id})
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newUserResponse(result.Result, h.timezone.resolve(c)), nil
}

// Create handles POST /api/v1/users
func (h *UserHandler) Create(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermUserWrite); err != nil {
		return nil, err
	}

	var req CreateUserRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	result, err := h.users.CreateUser(c, command.CreateUserCommand{
		Name:     req.Name,
		Email:    req.Email,
		Role:     req.Role,
		Roles:    req.Roles,
		Password: req.Password,
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newUserResponse(result.Result, h.timezone.resolve(c)), nil
}

// Update handles PUT /api/v1/users/{id}
func (h *UserHandler) Update(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermUserWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req UpdateUserRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	result, err := h.users.UpdateUser(c, command.UpdateUserCommand{
		ID:      id,
		Name:    req.Name,
		Email:   req.Email,
		Role:    req.Role,
		Roles:   req.Roles,
		Version: req.Version,
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newUserResponse(result.Result, h.timezone.resolve(c)), nil
}

// Delete handles DELETE /api/v1/users/{id}
func (h *UserHandler) Delete(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermUserDelete)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	// Not the account doing the asking.
	//
	// Nothing about the permission stops it - somebody who may delete accounts may
	// delete every account, and theirs is one of them - and the result is a
	// request that succeeds and takes the session it arrived on with it. The
	// screen goes back to the sign-in form, the account it wants is gone, and
	// whatever else that person was in the middle of is gone with it.
	//
	// Refused rather than confirmed, because there is no version of this that is
	// what somebody meant to do from an administration screen. Somebody genuinely
	// leaving is deleted by a colleague, which is also the only way it gets
	// noticed.
	if principal.User != nil && principal.User.ID == id {
		return nil, toHTTPError(apperror.Conflictf(
			"you cannot delete the account you are signed in with").
			WithCode("cannotDeleteSelf"))
	}

	// ?confirm=true says that whoever asked knows the tickets the account owns
	// are left without an owner. Without it an account that owns unfinished
	// tickets is refused, and the refusal says how many - so the confirmation is
	// asked with the number in front of whoever is about to agree to it.
	//
	// A query parameter rather than a body, because DELETE with a body is
	// awkward for clients and proxies alike, and this is one boolean.
	confirmed := boolParam(c, "confirm")

	if err := h.users.DeleteUser(c, command.DeleteUserCommand{ID: id, Confirmed: confirmed}); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}

// AssignRole handles PUT /api/v1/users/{id}/role
func (h *UserHandler) AssignRole(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermUserWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req AssignRoleRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	names := req.Roles
	if names == nil {
		names = []string{req.Role}
	}

	user, err := h.domain.AssignRolesToUser(c, id, names)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newUserResponseFromModel(user, h.timezone.resolve(c)), nil
}

// SetPassword handles PUT /api/v1/users/{id}/password.
//
// Guarded by users:write, the same right that creates an account and moves it to
// another role. A narrower one was considered and is not worth its cost: anybody
// holding this can already give themselves any role there is, so a second
// permission would be a step rather than a wall, and every role, every
// translation and every test would have to learn about it.
//
// Not the caller's own account. /me/password is the way to that and it asks for
// the current password; a route that skipped the question would be a way round it
// for anybody who walked up to an unlocked screen. Refused rather than confirmed,
// because there is no version of this that somebody meant to do.
func (h *UserHandler) SetPassword(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermUserWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if principal.User != nil && principal.User.ID == id {
		return nil, toHTTPError(apperror.Conflictf(
			"use the password change under your own account, which asks for the " +
				"password you have now").
			WithCode("cannotResetOwnPassword"))
	}

	var req SetPasswordRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.auth.SetPassword(c, id, req.Password); err != nil {
		return nil, toHTTPError(err)
	}

	// After the password rather than before it. A failed reset that had already
	// signed somebody out would be the worst of both: they still cannot get in
	// with a new password, and they have lost the session they had.
	h.endSessionsOf(c, id, "given a new password")

	return map[string]string{"status": "reset"}, nil
}

// SetAccess handles PUT /api/v1/users/{id}/access: whether the account may be
// used - active, deactivated, or locked to the end of a day.
//
// Guarded by users:write, which already creates, moves and deletes accounts;
// taking one out of use is the least of those, the one that keeps the hours.
// Which accounts stay in use is the domain's to say. The open sessions end here,
// after the change, as they do after a password reset: they would be refused on
// their next request anyway, but one outliving the account's return to use
// would let somebody back in without signing in again.
func (h *UserHandler) SetAccess(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermUserWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req SetAccessRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	var lastDay *time.Time

	if req.Until != nil && !req.Until.IsZero() {
		day := req.Until.Time
		lastDay = &day
	}

	timezone := h.timezone.resolve(c)

	user, err := h.domain.SetAccess(c, principal.User, id, model.Access(req.Access), lastDay, timezone)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if user.AccessAt(time.Now()) != model.AccessActive {
		h.endSessionsOf(c, id, "taken out of use")
	}

	return newUserResponseFromModel(user, timezone), nil
}

// RemoveSecondFactor handles DELETE /api/v1/users/{id}/second-factor.
//
// For somebody who lost the phone their authenticator code was on: only they
// could turn it off, and only with a code from that phone. Guarded by
// users:write, which can already reset the same account's password, and refused
// for the caller's own account for the reason SetPassword gives - the account
// screen turns a second factor off there, asking for a code, and this would be
// a way round the question for anybody at an unlocked screen.
func (h *UserHandler) RemoveSecondFactor(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermUserWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if principal.User != nil && principal.User.ID == id {
		return nil, toHTTPError(apperror.Conflictf(
			"turn your own second factor off under your own account, which asks for a " +
				"code from it").
			WithCode("cannotRemoveOwnSecondFactor"))
	}

	if err := h.recovery.RemoveSecondFactor(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "removed"}, nil
}

// endSessionsOf ends the open sessions of an account whose password has just
// been reset, or which has just been taken out of use - what names which.
//
// A failure to end them is not a failure of the change. It is made, which is
// what was asked for, and reporting an error would say the opposite - so the
// answer stays what it is. But it is logged here: both changes exist to lock
// somebody out, sessions that survive them are exactly what they were meant to
// end, and nothing further along the path says so.
func (h *UserHandler) endSessionsOf(c *gofr.Context, id uint, what string) {
	h.sessions.after(c, id, what)
}

// after ends the open sessions of an account a change has just locked out -
// given a new password, or taken out of use - and logs rather than reports a
// failure to: see endSessionsOf. Nothing is ended without an ender.
func (e *SessionEnder) after(c *gofr.Context, id uint, what string) {
	if e == nil {
		return
	}

	if err := e.end(c.Context, id); err != nil {
		c.Logger.Errorf("account %d was %s, but its open sessions could not be ended "+
			"and are still signed in: %v", id, what, err)
	}
}
