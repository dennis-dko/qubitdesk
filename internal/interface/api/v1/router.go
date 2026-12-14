package v1

import (
	"net/http"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/timepulse/internal/interface/api/v1/rest"
	"github.com/dennis-dko/qubitdesk/internal/interface/mcp"
)

// Handlers bundles the handlers a route registration needs.
type Handlers struct {
	Auth       *rest.AuthHandler
	Users      *rest.UserHandler
	Roles      *rest.RoleHandler
	Projects   *rest.ProjectHandler
	Timesheets *rest.TimesheetHandler
	Me         *rest.MeHandler
	Settings   *rest.SettingsHandler
	Tokens     *rest.APITokenHandler
	LDAPSync   *rest.LDAPSyncHandler
	Setup      *rest.SetupHandler
	Passkeys   *rest.PasskeyHandler
	Logs       *rest.LogHandler
	Restart    *rest.RestartHandler
	Update     *rest.UpdateHandler
	Backups    *rest.BackupHandler
	Timers     *rest.TimerHandler
	Schedules  *rest.ScheduleHandler
	Templates  *rest.TemplateHandler
	Pictures   *rest.PictureHandler
	Absences   *rest.AbsenceHandler
	Holidays   *rest.HolidayHandler
	Vacation   *rest.VacationHandler
	Calendar   *rest.CalendarFeedHandler
	OpenID     *rest.OpenIDHandler
	WorkDays   *rest.WorkDayHandler
	Statistics *rest.StatisticsHandler
	Workbook   *rest.WorkbookHandler
	Sheets     *rest.SheetHandler
	Documents  *rest.DocumentHandler
	Exports    *rest.ExportHandler
	AdminLog   *rest.AdminLogHandler
	Team       *rest.TeamHandler
	Push       *rest.PushHandler
	Statements *rest.StatementHandler
}

// RegisterRoutes registers all v1 routes.
//
// The routes are declared explicitly rather than with GoFr's AddRESTHandlers:
// that helper generates CRUD straight against a database table by reflecting
// over a struct, which would bypass the domain and application layers this
// project is built around.
//
// Authorization is likewise not attached here but inside each handler, because
// several rules depend on the resource rather than the route: a project is
// visible only to the person it belongs to, and an entry can be changed only by
// the account that recorded it - neither is known until the record is read.
func RegisterRoutes(app *gofr.App, h Handlers) {
	const base = "/api/v1"

	// Sign-in is the one endpoint that must work without a session.
	app.POST(base+"/auth/login", h.Auth.Login)

	// Reachable without a session, because this is how a session begins. The
	// support endpoint tells the interface whether to offer passkeys at all:
	// browsers expose WebAuthn only on HTTPS or localhost.
	app.GET(base+"/auth/passkey", h.Passkeys.Support)
	app.POST(base+"/auth/passkey/login", h.Passkeys.BeginLogin)
	app.PUT(base+"/auth/passkey/login", h.Passkeys.FinishLogin)
	app.POST(base+"/auth/logout", h.Auth.Logout)
	app.POST(base+"/auth/token", h.Auth.TokenSignIn)

	// Signing in through the provider the installation configured: whether it is
	// offered, going there, and finishing with the code it sends the browser back
	// with - all before there is a session, as a passkey sign-in is.
	app.GET(base+"/auth/openid", h.OpenID.Offer)
	app.POST(base+"/auth/openid", h.OpenID.BeginSignIn)
	app.POST(base+"/auth/openid/finish", h.OpenID.Finish)

	// And the caller's own link to their identity there.
	app.GET(base+"/me/openid", h.OpenID.Linked)
	app.POST(base+"/me/openid", h.OpenID.BeginLink)
	app.DELETE(base+"/me/openid", h.OpenID.Unlink)
	app.GET(base+"/auth/kerberos", h.Auth.KerberosSupport)
	app.POST(base+"/auth/kerberos", h.Auth.KerberosLogin)
	app.GET(base+"/languages", h.Auth.Languages)

	// Branding is readable without a session: the sign-in screen shows the
	// instance's own title and logo before anyone has authenticated.
	app.GET(base+"/branding", h.Settings.Branding)

	// Also readable without a session, so the sign-in screen can say why nothing
	// works rather than letting requests fail without explanation.
	app.GET(base+"/maintenance", h.Settings.Maintenance)
	app.PUT(base+"/settings/maintenance", h.Settings.SaveMaintenance)

	app.PUT(base+"/settings/branding", h.Settings.SaveBranding)
	app.GET(base+"/settings/ldap", h.Settings.LDAP)
	app.PUT(base+"/settings/ldap", h.Settings.SaveLDAP)
	app.POST(base+"/settings/ldap/test", h.Settings.TestLDAP)
	app.GET(base+"/settings/openid", h.Settings.OpenID)
	app.PUT(base+"/settings/openid", h.Settings.SaveOpenID)
	app.POST(base+"/settings/openid/test", h.Settings.TestOpenID)
	app.POST(base+"/settings/ldap/sync/preview", h.LDAPSync.Preview)
	app.POST(base+"/settings/ldap/sync", h.LDAPSync.Run)
	app.GET(base+"/settings/ldap/sync/runs", h.LDAPSync.Runs)
	app.GET(base+"/setup", h.Setup.State)
	app.POST(base+"/setup/complete", h.Setup.Complete)
	// Answered before anybody is signed in, which is the one thing that makes
	// it different from every other route here. See SetupHandler.Claim.
	app.POST(base+"/setup/claim", h.Setup.Claim)
	app.GET(base+"/settings/operational", h.Settings.Operational)
	app.PUT(base+"/settings/operational", h.Settings.SaveOperational)
	app.GET(base+"/settings/timezone", h.Settings.Timezone)
	app.PUT(base+"/settings/timezone", h.Settings.SaveTimezone)
	app.GET(base+"/settings/holidays", h.Holidays.Installation)
	app.PUT(base+"/settings/holidays", h.Holidays.SetInstallation)
	app.GET(base+"/settings/datasource", h.Settings.Datasource)
	app.PUT(base+"/settings/datasource", h.Settings.SaveDatasource)
	app.POST(base+"/settings/datasource/test", h.Settings.TestDatasource)
	app.GET(base+"/settings/telemetry", h.Settings.Telemetry)
	app.PUT(base+"/settings/telemetry", h.Settings.SaveTelemetry)

	// Whether anybody may look after somebody else's time at all - shipped off.
	app.GET(base+"/settings/managers", h.Team.Switch)
	app.PUT(base+"/settings/managers", h.Team.SaveSwitch)

	// Whether the reminders are pushed to browsers at all - shipped off, because
	// every push leaves through the push service of the browser's maker.
	app.GET(base+"/settings/push", h.Push.Switch)
	app.PUT(base+"/settings/push", h.Push.SaveSwitch)

	// What is waiting for a restart, and the restart itself. Under /settings/
	// like the rest, which also keeps it reachable during maintenance mode - the
	// settings that need a restart are exactly the ones somebody is likely to be
	// changing while the installation is out of service.
	app.GET(base+"/settings/restart", h.Restart.State)
	app.POST(base+"/settings/restart", h.Restart.Restart)

	// Guarded harder than the rest of Settings: this one replaces the bytes that
	// will be executed after the next start. See UpdateHandler.
	app.GET(base+"/settings/update", h.Update.State)
	app.POST(base+"/settings/update", h.Update.Apply)
	app.POST(base+"/settings/update/check", h.Update.Check)
	app.GET(base+"/settings/backups", h.Backups.State)
	app.POST(base+"/settings/backups", h.Backups.Make)
	app.PUT(base+"/settings/backups/plan", h.Backups.SavePlan)
	app.GET(base+"/settings/backups/{name}", h.Backups.Download)
	app.DELETE(base+"/settings/backups/{name}", h.Backups.Delete)

	// The process log. Under /admin rather than /settings because it changes
	// nothing - and behind the built-in administrator, because it carries
	// everything the process has written.
	app.GET(base+"/admin/logs", h.Logs.Logs)

	// Who changed how the installation is run. Under /admin for the same reason,
	// and for whoever administers it: a record of administration is theirs to read.
	app.GET(base+"/admin/changes", h.AdminLog.Changes)

	app.GET(base+"/me", h.Me.Me)
	app.PUT(base+"/me/password", h.Me.ChangePassword)
	app.PUT(base+"/me/language", h.Auth.SetLanguage)
	app.PUT(base+"/me/theme", h.Auth.SetTheme)
	app.PUT(base+"/me/dashboard", h.Auth.SetDashboard)
	app.PUT(base+"/me/timezone", h.Auth.SetTimezone)
	app.GET(base+"/me/holidays", h.Holidays.Mine)
	app.PUT(base+"/me/holidays", h.Holidays.SetMine)
	app.PUT(base+"/me/tour", h.Auth.SetTourSeen)
	app.PUT(base+"/me/reminders", h.Auth.SetReminders)
	// The clock, always the caller's own: starting somebody else's would record
	// time nobody asked them about, so there is no user id in these routes and no
	// permission for "other people's timers" to get wrong.
	// What your own time adds up to, for charting it. Keyed on the caller, so it
	// needs nothing beyond reading your own entries - unlike the project report,
	// which needs reports:read and is the built-in administrator's alone.
	app.GET(base+"/me/statistics", h.Statistics.Own)
	// The same, a day at a time and with what each day asked - the empty days
	// included, because a picture of a week has to show them.
	app.GET(base+"/me/days", h.Me.Days)
	// A week booked like another, into the days of it that have nothing on them.
	app.POST(base+"/me/weeks/copy", h.Timesheets.CopyWeek)

	app.GET(base+"/me/timer", h.Timers.Running)
	app.POST(base+"/me/timer", h.Timers.Start)
	app.PUT(base+"/me/timer", h.Timers.Adjust)
	app.POST(base+"/me/timer/stop", h.Timers.Stop)
	app.POST(base+"/me/timer/switch", h.Timers.Switch)
	app.DELETE(base+"/me/timer", h.Timers.Discard)

	// The weeks a balance is measured against, the caller's own like the clock.
	app.GET(base+"/me/schedules", h.Schedules.List)
	app.POST(base+"/me/schedules", h.Schedules.Save)
	app.DELETE(base+"/me/schedules/{validFrom}", h.Schedules.Delete)

	// The picture somebody is shown by, in place of their name on the bar.
	app.GET(base+"/me/picture", h.Pictures.Get)
	app.PUT(base+"/me/picture", h.Pictures.Save)
	app.GET(base+"/me/picture/source", h.Pictures.Source)
	app.DELETE(base+"/me/picture", h.Pictures.Delete)

	// The bookings somebody makes often, kept to fill the form with.
	app.GET(base+"/me/templates", h.Templates.List)
	app.POST(base+"/me/templates", h.Templates.Save)
	app.DELETE(base+"/me/templates/{id}", h.Templates.Delete)

	// The days somebody is away, and why - the caller's own, like their entries.
	app.GET(base+"/me/absences", h.Absences.List)
	app.POST(base+"/me/absences", h.Absences.Save)
	app.DELETE(base+"/me/absences/{day}", h.Absences.Delete)

	// Everything held about one's own account, for handing over.
	app.GET(base+"/me/export", h.Exports.Account)

	// The accounts the caller looks after as a manager, and who looks after the
	// caller - the second one always answered, so nobody has to wonder.
	app.GET(base+"/me/team", h.Team.Team)
	app.GET(base+"/me/managers", h.Team.MyManagers)

	// What about one's own time deserves a banner, worked out where the rules are.
	app.GET(base+"/me/notices", h.Me.Notices)
	app.GET(base+"/me/push", h.Push.State)
	app.POST(base+"/me/push", h.Push.Subscribe)
	app.DELETE(base+"/me/push", h.Push.Unsubscribe)
	app.PUT(base+"/me/balance-limits", h.Me.SetBalanceLimits)

	// When somebody worked, a day at a time - theirs, like their entries.
	app.GET(base+"/me/workdays", h.WorkDays.List)
	app.GET(base+"/me/workdays/export", h.WorkDays.Export)
	app.PUT(base+"/me/workdays/{date}", h.WorkDays.Record)
	app.DELETE(base+"/me/workdays/{date}", h.WorkDays.Remove)

	// A year's leave: what it gives, what was carried, taken and planned.
	app.GET(base+"/me/vacation", h.Vacation.Year)
	app.PUT(base+"/me/vacation", h.Vacation.Entitle)
	app.DELETE(base+"/me/vacation/{fromYear}", h.Vacation.Withdraw)

	app.GET(base+"/me/address", h.Auth.Address)

	// Where the Android app of this installation's release is downloaded, and the
	// same as a code for a phone's camera.
	app.GET(base+"/me/android", h.Update.Android)

	// The address somebody's calendar program reads their recorded days from: theirs
	// to make, see and take back, and read with the key in the path and nothing else,
	// because a calendar program has nothing else to send.
	app.GET(base+"/me/calendar-feed", h.Calendar.Get)
	app.POST(base+"/me/calendar-feed", h.Calendar.Create)
	app.DELETE(base+"/me/calendar-feed", h.Calendar.Remove)
	app.GET(base+"/calendar-feed/{key}", h.Calendar.Read)

	app.GET(base+"/me/passkeys", h.Passkeys.List)
	app.POST(base+"/me/passkeys/register", h.Passkeys.BeginRegistration)
	app.PUT(base+"/me/passkeys/register", h.Passkeys.FinishRegistration)
	app.DELETE(base+"/me/passkeys/{id}", h.Passkeys.Delete)
	app.POST(base+"/me/totp", h.Auth.BeginTOTP)
	app.PUT(base+"/me/totp", h.Auth.ConfirmTOTP)
	app.DELETE(base+"/me/totp", h.Auth.DisableTOTP)
	app.GET(base+"/me/tokens", h.Tokens.List)
	app.POST(base+"/me/tokens", h.Tokens.Create)
	app.DELETE(base+"/me/tokens/{id}", h.Tokens.Revoke)

	// Ahead of the {id} routes for the same reason the timesheet pair below is:
	// "export" is not an id, and this router matches the first pattern that fits.
	app.GET(base+"/users/export", h.Sheets.ExportUsers)
	app.POST(base+"/users/import", h.Sheets.ImportUsers)

	app.GET(base+"/users", h.Users.List)
	app.GET(base+"/users/{id}", h.Users.Get)
	app.POST(base+"/users", h.Users.Create)
	app.PUT(base+"/users/{id}", h.Users.Update)
	app.DELETE(base+"/users/{id}", h.Users.Delete)
	app.PUT(base+"/users/{id}/role", h.Users.AssignRole)
	app.PUT(base+"/users/{id}/password", h.Users.SetPassword)
	app.DELETE(base+"/users/{id}/second-factor", h.Users.RemoveSecondFactor)
	app.PUT(base+"/users/{id}/access", h.Users.SetAccess)
	app.PUT(base+"/users/{id}/working-times", h.Users.UpdateWorkingTimes)
	app.GET(base+"/users/{id}/overtime", h.Me.Overtime)

	// Who looks after an account: an administrator's to decide, never a manager's.
	app.GET(base+"/users/{id}/managers", h.Team.Managers)
	app.PUT(base+"/users/{id}/managers", h.Team.SetManagers)

	// Ahead of the {id} routes, for the same reason the others are: "export" is
	// not an id.
	app.GET(base+"/roles/export", h.Sheets.ExportRoles)
	app.POST(base+"/roles/import", h.Sheets.ImportRoles)

	app.GET(base+"/roles", h.Roles.List)
	app.GET(base+"/roles/{id}", h.Roles.Get)
	app.POST(base+"/roles", h.Roles.Create)
	app.PUT(base+"/roles/{id}", h.Roles.Update)
	app.DELETE(base+"/roles/{id}", h.Roles.Delete)
	app.GET(base+"/permissions", h.Roles.Permissions)

	app.GET(base+"/projects/export", h.Sheets.ExportProjects)
	app.POST(base+"/projects/import", h.Sheets.ImportProjects)

	app.GET(base+"/projects", h.Projects.List)
	app.GET(base+"/projects/{id}", h.Projects.Get)
	app.POST(base+"/projects", h.Projects.Create)
	app.PUT(base+"/projects/{id}", h.Projects.Update)
	app.DELETE(base+"/projects/{id}", h.Projects.Delete)
	app.POST(base+"/projects/{id}/archive", h.Projects.Archive)
	app.GET(base+"/projects/{id}/report", h.Timesheets.Report)

	// The evaluation that is not about one project: every project at once, or only
	// the hours that belong to none. Neither can be said with an id in a path, which
	// is why it is a route of its own rather than a parameter on the one above.
	app.GET(base+"/reports", h.Timesheets.OwnReport)

	// What the billable hours of a period come to, project by project - a statement
	// of work rather than an invoice - and the same as a workbook.
	app.GET(base+"/reports/statement", h.Statements.Statement)
	app.GET(base+"/reports/statement/export", h.Statements.Export)

	// The evaluations as a document, which is a POST because the charts travel
	// with it: they are drawn in the browser, and what leaves the screen is the
	// picture that was on it. One route for all three screens - a report, the
	// statistics and overtime - because by the time it gets here they are the
	// same thing: headings, pictures, figures.
	app.POST(base+"/exports/document", h.Documents.Export)

	// The same evaluations as a workbook, from the same request: the figures the
	// screen read as numbers are written as numbers, and the charts are left out.
	app.POST(base+"/exports/workbook", h.Documents.ExportWorkbook)

	// Ahead of the {id} routes, which this router would otherwise match first:
	// "export" is not an id, and the answer was 400 for a parameter nobody sent.
	app.GET(base+"/timesheets/export", h.Workbook.Export)
	app.POST(base+"/timesheets/import", h.Workbook.Import)

	app.GET(base+"/timesheets", h.Timesheets.List)
	app.GET(base+"/timesheets/{id}", h.Timesheets.Get)

	// What an entry said before each correction - its owner's to read, like the entry.
	app.GET(base+"/timesheets/{id}/revisions", h.Timesheets.Revisions)
	app.POST(base+"/timesheets", h.Timesheets.Create)
	app.PUT(base+"/timesheets/{id}", h.Timesheets.Update)
	app.DELETE(base+"/timesheets/{id}", h.Timesheets.Delete)
	app.POST(base+"/timesheets/{id}/transfer", h.Timesheets.Transfer)

}

// ToolRoutes are the routes the MCP endpoint's tools call, with the handlers
// RegisterRoutes serves them with: a tool calls exactly what the router would
// have answered, and test/mcproute_test.go holds the two lists together.
//
// Only the caller's own time, which keeps every route here off the
// administration log's table - a log a call made in-process would pass round.
func ToolRoutes(h Handlers) []mcp.Route {
	const base = "/api/v1"

	return []mcp.Route{
		{Method: http.MethodGet, Path: base + "/me", Handler: h.Me.Me},
		{Method: http.MethodGet, Path: base + "/projects", Handler: h.Projects.List},
		{Method: http.MethodGet, Path: base + "/timesheets", Handler: h.Timesheets.List},
		{Method: http.MethodPost, Path: base + "/timesheets", Handler: h.Timesheets.Create},
		{Method: http.MethodPut, Path: base + "/timesheets/{id}", Handler: h.Timesheets.Update},
		{Method: http.MethodDelete, Path: base + "/timesheets/{id}", Handler: h.Timesheets.Delete},
		{Method: http.MethodGet, Path: base + "/me/statistics", Handler: h.Statistics.Own},
		{Method: http.MethodGet, Path: base + "/me/timer", Handler: h.Timers.Running},
		{Method: http.MethodPost, Path: base + "/me/timer", Handler: h.Timers.Start},
		{Method: http.MethodPost, Path: base + "/me/timer/stop", Handler: h.Timers.Stop},
		{Method: http.MethodGet, Path: base + "/me/notices", Handler: h.Me.Notices},
		{Method: http.MethodGet, Path: base + "/users/{id}/overtime", Handler: h.Me.Overtime},
		{Method: http.MethodGet, Path: base + "/me/vacation", Handler: h.Vacation.Year},
		{Method: http.MethodGet, Path: base + "/me/absences", Handler: h.Absences.List},
	}
}
