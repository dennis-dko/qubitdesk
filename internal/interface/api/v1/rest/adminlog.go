package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// administrativeChanges is every change the administration log records: the route
// it arrives on, the code the log names it by, and the one field of the request
// worth keeping beside it. test/adminlog_test.go holds this list against the
// router, so a new route that changes accounts, roles or settings is either here
// or named there as one that changes nothing.
//
// A field is kept only where it says what the change was and names no person: the
// role an account was given, a role's own name, whether maintenance went on.
var administrativeChanges = []struct {
	method, route, action, keeps string
}{
	{http.MethodPost, "/api/v1/users", "user.created", ""},
	{http.MethodPut, "/api/v1/users/{id}", "user.updated", ""},
	{http.MethodDelete, "/api/v1/users/{id}", "user.deleted", ""},
	{http.MethodPut, "/api/v1/users/{id}/role", "user.role", "role"},
	{http.MethodPut, "/api/v1/users/{id}/password", "user.password", ""},
	{http.MethodDelete, "/api/v1/users/{id}/second-factor", "user.secondFactor", ""},
	{http.MethodPut, "/api/v1/users/{id}/access", "user.access", "access"},
	{http.MethodPut, "/api/v1/users/{id}/out-of-office", "user.outOfOffice", ""},
	{http.MethodDelete, "/api/v1/users/{id}/out-of-office", "user.outOfOfficeCleared", ""},
	{http.MethodPost, "/api/v1/settings/backups", "installation.backup", ""},
	{http.MethodGet, "/api/v1/settings/backups/{name}", "installation.backupDownloaded", ""},
	{http.MethodDelete, "/api/v1/settings/backups/{name}", "installation.backupDeleted", ""},
	{http.MethodPut, "/api/v1/settings/backups/plan", "settings.backup", ""},
	{http.MethodPost, "/api/v1/users/import", "users.imported", ""},
	{http.MethodPut, "/api/v1/contacts/{id}/portal-access", "contact.portalGiven", ""},
	{http.MethodDelete, "/api/v1/contacts/{id}/portal-access", "contact.portalTaken", ""},
	{http.MethodPost, "/api/v1/roles", "role.created", "name"},
	{http.MethodPut, "/api/v1/roles/{id}", "role.updated", "name"},
	{http.MethodDelete, "/api/v1/roles/{id}", "role.deleted", ""},
	{http.MethodPut, "/api/v1/roles/{id}/dashboard", "role.dashboardOffered", ""},
	{http.MethodDelete, "/api/v1/roles/{id}/dashboard", "role.dashboardCleared", ""},
	{http.MethodPost, "/api/v1/roles/import", "roles.imported", ""},
	{http.MethodPost, "/api/v1/general-catalog", "catalog.created", "name"},
	{http.MethodPut, "/api/v1/general-catalog/{id}", "catalog.updated", "name"},
	{http.MethodPost, "/api/v1/cmdb/classes/{id}/definitions", "classDefinition.created", ""},
	{http.MethodPost, "/api/v1/queues", "queue.created", "name"},
	{http.MethodPut, "/api/v1/queues/{id}", "queue.updated", "name"},
	{http.MethodDelete, "/api/v1/queues/{id}", "queue.deleted", ""},
	{http.MethodPost, "/api/v1/ticket-states", "state.created", "name"},
	{http.MethodPut, "/api/v1/ticket-states/{id}", "state.updated", "name"},
	{http.MethodDelete, "/api/v1/ticket-states/{id}", "state.deleted", ""},
	{http.MethodPost, "/api/v1/ticket-priorities", "priority.created", "name"},
	{http.MethodPut, "/api/v1/ticket-priorities/{id}", "priority.updated", "name"},
	{http.MethodDelete, "/api/v1/ticket-priorities/{id}", "priority.deleted", ""},
	{http.MethodPost, "/api/v1/ticket-types", "type.created", "name"},
	{http.MethodPut, "/api/v1/ticket-types/{id}", "type.updated", "name"},
	{http.MethodDelete, "/api/v1/ticket-types/{id}", "type.deleted", ""},
	{http.MethodPut, "/api/v1/settings/maintenance", "settings.maintenance", "enabled"},
	{http.MethodPut, "/api/v1/settings/branding", "settings.branding", ""},
	{http.MethodPut, "/api/v1/settings/ldap", "settings.ldap", ""},
	{http.MethodPut, "/api/v1/settings/openid", "settings.openid", ""},
	{http.MethodPost, "/api/v1/settings/ldap/sync", "directory.synchronised", ""},
	{http.MethodPut, "/api/v1/settings/operational", "settings.operational", ""},
	{http.MethodPut, "/api/v1/settings/timezone", "settings.timezone", ""},
	{http.MethodPut, "/api/v1/settings/holidays", "settings.holidays", ""},
	{http.MethodPut, "/api/v1/settings/datasource", "settings.datasource", ""},
	{http.MethodPut, "/api/v1/settings/telemetry", "settings.telemetry", ""},
	{http.MethodPut, "/api/v1/settings/push", "settings.push", "enabled"},
	{http.MethodPost, "/api/v1/settings/restart", "installation.restart", ""},
	{http.MethodPost, "/api/v1/settings/update", "installation.update", ""},
	{http.MethodPost, "/api/v1/setup/complete", "installation.setup", ""},
	{http.MethodPost, "/api/v1/calendars", "calendar.created", "name"},
	{http.MethodPut, "/api/v1/calendars/{id}", "calendar.updated", "name"},
	{http.MethodDelete, "/api/v1/calendars/{id}", "calendar.deleted", ""},
	{http.MethodPost, "/api/v1/service-levels", "serviceLevel.created", "name"},
	{http.MethodPut, "/api/v1/service-levels/{id}", "serviceLevel.updated", "name"},
	{http.MethodDelete, "/api/v1/service-levels/{id}", "serviceLevel.deleted", ""},
	{http.MethodPut, "/api/v1/unlock-state-types", "unlockStateTypes.changed", ""},
	{http.MethodPost, "/api/v1/macros", "macro.created", "name"},
	{http.MethodPut, "/api/v1/macros/{id}", "macro.updated", "name"},
	{http.MethodDelete, "/api/v1/macros/{id}", "macro.deleted", ""},
	{http.MethodPost, "/api/v1/exec-plans", "execPlan.created", "name"},
	{http.MethodPut, "/api/v1/exec-plans/{id}", "execPlan.updated", "name"},
	{http.MethodDelete, "/api/v1/exec-plans/{id}", "execPlan.deleted", ""},
	{http.MethodPost, "/api/v1/jobs", "job.created", "name"},
	{http.MethodPut, "/api/v1/jobs/{id}", "job.updated", "name"},
	{http.MethodDelete, "/api/v1/jobs/{id}", "job.deleted", ""},
	{http.MethodPost, "/api/v1/jobs/{id}/run", "job.run", ""},
	{http.MethodPost, "/api/v1/mail-accounts", "mailbox.created", "name"},
	{http.MethodPut, "/api/v1/mail-accounts/{id}", "mailbox.updated", "name"},
	{http.MethodDelete, "/api/v1/mail-accounts/{id}", "mailbox.deleted", ""},
	{http.MethodPost, "/api/v1/mail-filters", "mailFilter.created", "name"},
	{http.MethodPut, "/api/v1/mail-filters/{id}", "mailFilter.updated", "name"},
	{http.MethodDelete, "/api/v1/mail-filters/{id}", "mailFilter.deleted", ""},
	{http.MethodPost, "/api/v1/mail-oauth-profiles", "mailOAuth.created", "name"},
	{http.MethodPut, "/api/v1/mail-oauth-profiles/{id}", "mailOAuth.updated", "name"},
	{http.MethodDelete, "/api/v1/mail-oauth-profiles/{id}", "mailOAuth.deleted", ""},
	{http.MethodPost, "/api/v1/mail-oauth-profiles/{id}/finish", "mailOAuth.authorized", ""},
	{http.MethodPut, "/api/v1/mail-server", "mailServer.saved", ""},
	{http.MethodPost, "/api/v1/dynamic-fields", "field.created", "name"},
	{http.MethodPut, "/api/v1/dynamic-fields/{id}", "field.updated", "label"},
	{http.MethodDelete, "/api/v1/dynamic-fields/{id}", "field.deleted", ""},
	{http.MethodPost, "/api/v1/system-addresses", "systemAddress.created", "email"},
	{http.MethodPut, "/api/v1/system-addresses/{id}", "systemAddress.updated", "email"},
	{http.MethodDelete, "/api/v1/system-addresses/{id}", "systemAddress.deleted", ""},
	{http.MethodPost, "/api/v1/response-templates", "template.created", "name"},
	{http.MethodPut, "/api/v1/response-templates/{id}", "template.updated", "name"},
	{http.MethodDelete, "/api/v1/response-templates/{id}", "template.deleted", ""},
	{http.MethodPost, "/api/v1/notification-definitions", "notification.created", "name"},
	{http.MethodPost, "/api/v1/notification-definitions/usual", "notification.usualSetUp", ""},
	{http.MethodPut, "/api/v1/notification-definitions/{id}", "notification.updated", "name"},
	{http.MethodDelete, "/api/v1/notification-definitions/{id}", "notification.deleted", ""},
	{http.MethodPut, "/api/v1/settings/sysconfig/{name}", "sysconfig.set", ""},
	{http.MethodDelete, "/api/v1/settings/sysconfig/{name}", "sysconfig.reset", ""},
}

// loggedRoute is one of administrativeChanges, ready to be matched. A named
// route is one whose path names what it changes rather than numbering it - an
// option of the system configuration, a backup's file - and the name is what
// the log keeps.
type loggedRoute struct {
	method, action, keeps string
	path                  *regexp.Regexp
	named                 bool
}

// loggedRoutes compiles the table once: "{id}" becomes the number it stands
// for, "{name}" the name a path gives instead - an option of the system
// configuration, a backup's file.
func loggedRoutes() []loggedRoute {
	routes := make([]loggedRoute, 0, len(administrativeChanges))

	for _, change := range administrativeChanges {
		pattern := regexp.QuoteMeta(change.route)
		pattern = strings.ReplaceAll(pattern, `\{id\}`, `(\d+)`)
		pattern = strings.ReplaceAll(pattern, `\{name\}`, `([^/]+)`)

		routes = append(routes, loggedRoute{
			method: change.method, action: change.action, keeps: change.keeps,
			path: regexp.MustCompile("^" + pattern + "$"), named: strings.Contains(change.route, "{name}"),
		})
	}

	return routes
}

// errorLogger is the part of a logger the administration log needs.
type errorLogger interface {
	Errorf(format string, args ...any)
}

// AdministrationLog records every administrative change that succeeded, with who
// made it - a middleware rather than a call in each handler, so a handler cannot
// forget it, and after authentication, which is what says who is asking.
//
// A refused request changes nothing and is not recorded, and neither is one its
// handler said changed nothing (see changedNothing); a change that went through
// and could not be recorded is logged as an error and still answered as the
// success it was, because the change has happened either way.
func AdministrationLog(log *service.AdminLogService, logger errorLogger) func(http.Handler) http.Handler {
	routes := loggedRoutes()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route, target, name, logged := matchLogged(routes, r)
			principal, signedIn := principalFromContext(r.Context())

			if !logged || !signedIn || principal.User == nil {
				next.ServeHTTP(w, r)

				return
			}

			var sent []byte

			if route.keeps != "" && r.Body != nil {
				read, err := io.ReadAll(r.Body)
				if err != nil {
					http.Error(w, "the request could not be read", http.StatusBadRequest)

					return
				}

				sent = read
				r.Body = io.NopCloser(bytes.NewReader(read))
			}

			unchanged := false
			r = r.WithContext(context.WithValue(r.Context(), unchangedKey{}, &unchanged))

			// The answer is kept only where it is read: a creation's, for the id it
			// made. Kept for every change without an id, a downloaded backup would be
			// held in memory twice over.
			created := target == 0 && strings.Contains(route.action, ".created")
			answer := &answerRecorder{ResponseWriter: w, status: http.StatusOK, keep: created}
			next.ServeHTTP(answer, r)

			if unchanged || answer.status < http.StatusOK || answer.status >= http.StatusMultipleChoices {
				return
			}

			if created {
				target = createdID(answer.body.Bytes())
			}

			kept := keptValue(sent, route.keeps)
			if route.named {
				kept = name
			}

			err := log.Record(r.Context(), principal.User.ID, route.action, target, kept)
			if err != nil {
				logger.Errorf("the administration log could not keep %s by account %d: %v",
					route.action, principal.User.ID, err)
			}
		})
	}
}

// unchangedKey carries, on a request the administration log is watching, the
// place its handler says it changed nothing after all.
type unchangedKey struct{}

// changedNothing tells the administration log that this request, answered as a
// success, changed nothing.
//
// Said by the handler because only the handler knows: an import's check is the
// import's own request with dryRun set, the same route and the same success, and
// the log took every check for an import that never happened. A request the log
// is not watching carries no place to say it, and this does nothing.
func changedNothing(c *gofr.Context) {
	if unchanged, ok := c.Request.Context().Value(unchangedKey{}).(*bool); ok {
		*unchanged = true
	}
}

// matchLogged finds the logged route a request arrived on, and the id or the
// name in its path.
func matchLogged(routes []loggedRoute, r *http.Request) (loggedRoute, uint, string, bool) {
	for _, route := range routes {
		if route.method != r.Method {
			continue
		}

		found := route.path.FindStringSubmatch(r.URL.Path)
		if found == nil {
			continue
		}

		if route.named {
			return route, 0, found[1], true
		}

		var target uint

		// Read by the package's own reader, at the destination's width - see
		// parseUint for what reading at sixty-four bits does to a uint.
		if len(found) > 1 {
			id, err := parseUint(found[1], "id")
			if err != nil {
				return route, 0, "", false
			}

			target = id
		}

		return route, target, "", true
	}

	return loggedRoute{}, 0, "", false
}

// answerRecorder notes the status a handler answered with, and keeps the body of
// an answer that carries the id of what it created.
type answerRecorder struct {
	http.ResponseWriter

	status int
	keep   bool
	body   bytes.Buffer
}

func (a *answerRecorder) WriteHeader(status int) {
	a.status = status
	a.ResponseWriter.WriteHeader(status)
}

func (a *answerRecorder) Write(p []byte) (int, error) {
	if a.keep && a.body.Len() < 1<<16 {
		a.body.Write(p)
	}

	return a.ResponseWriter.Write(p)
}

// createdID reads the id out of an answer that created something.
func createdID(answer []byte) uint {
	var created struct {
		Data struct {
			ID uint `json:"id"`
		} `json:"data"`
	}

	if json.Unmarshal(answer, &created) != nil {
		return 0
	}

	return created.Data.ID
}

// keptValue reads one top-level field of a request as text, or nothing.
func keptValue(sent []byte, field string) string {
	if field == "" || len(sent) == 0 {
		return ""
	}

	var fields map[string]any
	if json.Unmarshal(sent, &fields) != nil {
		return ""
	}

	value, found := fields[field]
	if !found || value == nil {
		return ""
	}

	kept := fmt.Sprint(value)
	if len(kept) > 255 {
		kept = kept[:255]
	}

	return kept
}

// AdminLogHandler serves the administration log.
type AdminLogHandler struct {
	log   *service.AdminLogService
	authz *Authorizer
}

// NewAdminLogHandler creates the handler.
func NewAdminLogHandler(log *service.AdminLogService, authz *Authorizer) *AdminLogHandler {
	return &AdminLogHandler{log: log, authz: authz}
}

// adminLogPage is how many changes the log answers at a time to a request that
// names no limit.
const adminLogPage = 50

// AdminLogEntryResponse is one change as the log shows it; a name is empty for an
// account or a role that is gone.
type AdminLogEntryResponse struct {
	ID     uint                  `json:"id"`
	At     time.Time             `json:"at"`
	Actor  AdminLogNameResponse  `json:"actor"`
	Action string                `json:"action"`
	Target *AdminLogNameResponse `json:"target,omitempty"`
	Detail string                `json:"detail,omitempty"`
}

// AdminLogNameResponse is an id and the name it carries now.
type AdminLogNameResponse struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// AdminLogResponse is a page of the log, newest first, whether older changes
// remain, and how many changes match altogether.
type AdminLogResponse struct {
	Entries    []AdminLogEntryResponse `json:"entries"`
	More       bool                    `json:"more"`
	TotalCount uint                    `json:"totalCount"`
}

// adminLogSearchMax is the longest search the log takes: as long as a change's
// detail can be, since a longer text cannot be found in one.
const adminLogSearchMax = 255

// adminLogActionsMax bounds ?actions=: more than the log has kinds of change is
// not a list the screen sends.
const adminLogActionsMax = 64

// anAction says whether text has the shape of an action the log records -
// user.created, serviceLevel.updated - the only shape ?actions= takes. Written
// out rather than as a pattern, which would be one more Must... in production
// code.
func anAction(text string) bool {
	area, name, found := strings.Cut(text, ".")

	return found && actionWord(area) && actionWord(name)
}

// actionWord is one half of an action: letters, the first of them lower case.
func actionWord(text string) bool {
	return text != "" && text[0] >= 'a' && text[0] <= 'z' &&
		strings.Trim(text, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") == ""
}

// actionsOf reads ?actions=, the actions whose sentence on screen contains the
// search: the screen words the log in its reader's language and the server
// keeps codes, so only the screen can say which codes its words mean.
func actionsOf(c *gofr.Context) ([]string, error) {
	raw := strings.TrimSpace(c.Param("actions"))
	if raw == "" {
		return nil, nil
	}

	actions := strings.Split(raw, ",")
	if len(actions) > adminLogActionsMax {
		return nil, apperror.InvalidFields("actions")
	}

	for i, action := range actions {
		actions[i] = strings.TrimSpace(action)

		if !anAction(actions[i]) {
			return nil, apperror.InvalidFields("actions")
		}
	}

	return actions, nil
}

// Changes handles GET /api/v1/admin/changes, a page at a time: ?offset= and
// ?limit=, or ?before= the id of the oldest change already shown, narrowed by
// ?q= and ?area=.
func (h *AdminLogHandler) Changes(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermSettingsManage); err != nil {
		return nil, err
	}

	before, err := queryUint(c, "before")
	if err != nil {
		return nil, toHTTPError(err)
	}

	limit, offset, err := pageOf(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	// The page this endpoint answered before it took a limit, for a client that
	// still names none.
	if c.Param("limit") == "" {
		limit = adminLogPage
	}

	search := strings.TrimSpace(c.Param("q"))
	if model.TooLong(search, adminLogSearchMax) {
		return nil, toHTTPError(apperror.InvalidFields("q"))
	}

	ascending, err := ascendingOf(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	actions, err := actionsOf(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	page, err := h.log.Page(c, service.AdminLogQuery{
		Text: search, Actions: actions, Area: c.Param("area"), BeforeID: before, Offset: offset, Limit: limit,
		Ascending: ascending,
	})
	if err != nil {
		return nil, toHTTPError(err)
	}

	answer := AdminLogResponse{
		Entries:    make([]AdminLogEntryResponse, 0, len(page.Entries)),
		More:       page.More,
		TotalCount: page.Total,
	}

	for _, entry := range page.Entries {
		shown := AdminLogEntryResponse{
			ID: entry.ID, At: entry.At.UTC(), Action: entry.Action, Detail: entry.Detail,
			Actor: AdminLogNameResponse{ID: entry.ActorID, Name: entry.ActorName},
		}

		if entry.TargetID != 0 {
			shown.Target = &AdminLogNameResponse{ID: entry.TargetID, Name: entry.TargetName}
		}

		answer.Entries = append(answer.Entries, shown)
	}

	return answer, nil
}
