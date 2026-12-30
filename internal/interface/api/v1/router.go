package v1

import (
	"net/http"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/interface/api/v1/rest"
	"github.com/dennis-dko/qubitdesk/internal/interface/mcp"
)

// Handlers bundles the handlers a route registration needs.
type Handlers struct {
	Auth    *rest.AuthHandler
	Users   *rest.UserHandler
	Roles   *rest.RoleHandler
	Catalog *rest.TicketCatalogHandler
	Queues  *rest.QueueHandler
	Tickets *rest.TicketHandler

	// TicketSearches are the searches an agent saved.
	TicketSearches *rest.TicketSearchHandler

	// MailAccounts are the mailboxes tickets arrive through, MailServer the
	// server mail goes out through, MailFilters the rules deciding what becomes
	// of a message that arrives, and MailOAuth the profiles the installation
	// signs in to a mail provider with.
	MailAccounts *rest.MailAccountHandler
	MailServer   *rest.MailServerHandler
	MailFilters  *rest.MailFilterHandler
	MailOAuth    *rest.MailOAuthHandler
	Customer     *rest.CustomerHandler
	Me           *rest.MeHandler
	Settings     *rest.SettingsHandler
	Tokens       *rest.APITokenHandler
	LDAPSync     *rest.LDAPSyncHandler
	Setup        *rest.SetupHandler
	Passkeys     *rest.PasskeyHandler
	Logs         *rest.LogHandler
	Restart      *rest.RestartHandler
	Update       *rest.UpdateHandler
	Backups      *rest.BackupHandler
	Holidays     *rest.HolidayHandler
	OpenID       *rest.OpenIDHandler
	Sheets       *rest.SheetHandler
	Exports      *rest.ExportHandler
	AdminLog     *rest.AdminLogHandler
	Push         *rest.PushHandler
	Pictures     *rest.PictureHandler
	OutOfOffice  *rest.OutOfOfficeHandler

	SysConfig *rest.SysConfigHandler
	Calendars *rest.CalendarHandler
	Levels    *rest.ServiceLevelHandler
	Macros    *rest.MacroHandler
	Plans     *rest.ExecPlanHandler
	Jobs      *rest.JobHandler

	Notifications  *rest.NotificationDefinitionHandler
	Told           *rest.NotificationHandler
	Templates      *rest.ResponseTemplateHandler
	Prints         *rest.PrintHandler
	Addresses      *rest.SystemAddressHandler
	Widgets        *rest.DashboardWidgetHandler
	Fields         *rest.DynamicFieldHandler
	FAQ            *rest.FAQHandler
	Portal         *rest.PortalHandler
	GeneralCatalog *rest.GeneralCatalogHandler

	ClassDefinitions *rest.ClassDefinitionHandler
	ConfigItems      *rest.ConfigItemHandler
	Links            *rest.LinkHandler
	Changes          *rest.ChangeHandler
}

// RegisterRoutes registers all v1 routes.
//
// The routes are declared explicitly rather than with GoFr's AddRESTHandlers:
// that helper generates CRUD straight against a database table by reflecting
// over a struct, which would bypass the domain and application layers this
// project is built around.
//
// Authorization is likewise not attached here but inside each handler, because
// several rules depend on the resource rather than the route: a ticket is
// reached through the queue it is in, and which queue that is is not known
// until the ticket has been read.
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

	// Whether notifications are pushed to browsers at all - shipped off, because
	// every push leaves through the push service of the browser's maker.
	app.GET(base+"/settings/push", h.Push.Switch)
	app.PUT(base+"/settings/push", h.Push.SaveSwitch)

	// The system configuration: options with defaults, an installation storing
	// only what it changed. Under /settings/ because its card is on that screen,
	// which maintenance mode leaves reachable; the list is read by every account
	// signed in, which is handed the external options alone.
	app.GET(base+"/settings/sysconfig", h.SysConfig.List)
	app.PUT(base+"/settings/sysconfig/{name}", h.SysConfig.Set)
	app.DELETE(base+"/settings/sysconfig/{name}", h.SysConfig.Reset)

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
	// nothing - and behind whoever administers the installation, because it
	// carries everything the process has written.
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
	app.PUT(base+"/me/tour", h.Auth.SetTourSeen)

	// When the caller is away, and who covers for them meanwhile.
	app.PUT(base+"/me/out-of-office", h.OutOfOffice.SetMine)
	app.DELETE(base+"/me/out-of-office", h.OutOfOffice.ClearMine)
	app.GET(base+"/me/substitutes", h.OutOfOffice.Substitutes)

	// The picture somebody is shown by, in place of their name on the bar.
	app.GET(base+"/me/picture", h.Pictures.Get)
	app.PUT(base+"/me/picture", h.Pictures.Save)
	app.GET(base+"/me/picture/source", h.Pictures.Source)
	app.DELETE(base+"/me/picture", h.Pictures.Delete)

	// Everything held about one's own account, for handing over.
	app.GET(base+"/me/export", h.Exports.Account)

	app.GET(base+"/me/push", h.Push.State)
	app.POST(base+"/me/push", h.Push.Subscribe)
	app.DELETE(base+"/me/push", h.Push.Unsubscribe)

	app.GET(base+"/me/notifications", h.Told.Mine)
	app.GET(base+"/mail-accounts", h.MailAccounts.List)
	app.POST(base+"/mail-accounts/check", h.MailAccounts.Check)
	app.GET(base+"/mail-accounts/{id}", h.MailAccounts.Get)
	app.POST(base+"/mail-accounts/{id}/read", h.MailAccounts.Read)
	app.POST(base+"/mail-accounts/{id}/reread", h.MailAccounts.Reread)
	app.POST(base+"/mail-accounts", h.MailAccounts.Create)
	app.PUT(base+"/mail-accounts/{id}", h.MailAccounts.Update)
	app.DELETE(base+"/mail-accounts/{id}", h.MailAccounts.Delete)
	app.GET(base+"/mail-filters", h.MailFilters.List)
	app.GET(base+"/mail-filters/{id}", h.MailFilters.Get)
	app.POST(base+"/mail-filters", h.MailFilters.Create)
	app.PUT(base+"/mail-filters/{id}", h.MailFilters.Update)
	app.DELETE(base+"/mail-filters/{id}", h.MailFilters.Delete)
	app.GET(base+"/mail-oauth-profiles", h.MailOAuth.List)
	app.GET(base+"/mail-oauth-profiles/{id}", h.MailOAuth.Get)
	app.POST(base+"/mail-oauth-profiles", h.MailOAuth.Create)
	app.PUT(base+"/mail-oauth-profiles/{id}", h.MailOAuth.Update)
	app.DELETE(base+"/mail-oauth-profiles/{id}", h.MailOAuth.Delete)
	app.POST(base+"/mail-oauth-profiles/{id}/authorize", h.MailOAuth.Authorize)
	app.POST(base+"/mail-oauth-profiles/{id}/finish", h.MailOAuth.Finish)
	app.GET(base+"/mail-server", h.MailServer.Get)
	app.PUT(base+"/mail-server", h.MailServer.Save)
	app.POST(base+"/mail-server/check", h.MailServer.Check)
	app.GET(base+"/me/ticket-searches", h.TicketSearches.Mine)
	app.POST(base+"/me/ticket-searches", h.TicketSearches.Save)
	app.PUT(base+"/me/ticket-searches/{id}", h.TicketSearches.Change)

	// The widgets an agent put on their overview. order is read before {id},
	// for the reason assignees is among the tickets.
	app.GET(base+"/me/dashboard-widgets", h.Widgets.Mine)
	app.POST(base+"/me/dashboard-widgets", h.Widgets.Create)
	app.DELETE(base+"/me/dashboard-widgets", h.Widgets.Reset)
	app.POST(base+"/me/dashboard-widgets/adopt", h.Widgets.Adopt)
	app.PUT(base+"/me/dashboard-widgets/order", h.Widgets.Arrange)
	app.PUT(base+"/me/dashboard-widgets/{id}", h.Widgets.Update)
	app.DELETE(base+"/me/dashboard-widgets/{id}", h.Widgets.Delete)

	// The dashboard a role starts its agents with: an administrator offers the
	// one they arranged as their own.
	app.GET(base+"/roles/{id}/dashboard", h.Widgets.RoleDashboard)
	app.PUT(base+"/roles/{id}/dashboard", h.Widgets.OfferToRole)
	app.DELETE(base+"/roles/{id}/dashboard", h.Widgets.ClearRole)
	app.DELETE(base+"/me/ticket-searches/{id}", h.TicketSearches.Delete)
	app.GET(base+"/me/notifications/{id}", h.Told.Get)
	app.PUT(base+"/me/notifications/read", h.Told.MarkAllRead)
	app.PUT(base+"/me/notifications/{id}/read", h.Told.MarkRead)
	app.GET(base+"/me/notification-choices", h.Told.Choices)
	app.PUT(base+"/me/notification-choices", h.Told.Choose)

	app.GET(base+"/me/address", h.Auth.Address)

	// Where the Android app of this installation's release is downloaded, and the
	// same as a code for a phone's camera.
	app.GET(base+"/me/android", h.Update.Android)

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

	// Ahead of the {id} routes: "export" is not an id, and this router matches
	// the first pattern that fits.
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
	app.PUT(base+"/users/{id}/out-of-office", h.OutOfOffice.SetFor)
	app.DELETE(base+"/users/{id}/out-of-office", h.OutOfOffice.ClearFor)
	app.GET(base+"/users/{id}/substitutes", h.OutOfOffice.SubstitutesFor)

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

	// The tickets, reached through their queues. assignees, overview and
	// breakdown are read before {id}, as the export routes are: the router
	// matches the first pattern that fits, and "assignees" read as an id is the
	// failure to avoid.
	app.GET(base+"/tickets", h.Tickets.List)
	app.POST(base+"/tickets/{id}/articles/{article}/attachments", h.Tickets.UploadAttachment)
	app.GET(base+"/tickets/{id}/attachments/{attachment}", h.Tickets.DownloadAttachment)
	app.GET(base+"/tickets/{id}/attachments/{attachment}/{name}", h.Tickets.ShowAttachment)
	app.GET(base+"/tickets/{id}/print", h.Prints.Ticket)
	app.GET(base+"/tickets/{id}/articles/{article}/print", h.Prints.TicketArticle)

	// The customer's side, reached with portal:use: the tickets of the contact
	// the account signs in as, whatever queue they are in.
	app.GET(base+"/portal/tickets", h.Portal.Tickets)
	app.POST(base+"/portal/tickets", h.Portal.Open)
	app.GET(base+"/portal/tickets/{id}", h.Portal.Ticket)
	app.GET(base+"/portal/tickets/{id}/articles", h.Portal.Articles)
	app.POST(base+"/portal/tickets/{id}/articles", h.Portal.Answer)
	app.POST(base+"/portal/tickets/{id}/articles/{article}/attachments", h.Portal.Upload)
	app.GET(base+"/portal/tickets/{id}/attachments/{attachment}", h.Portal.Download)
	app.GET(base+"/portal/tickets/{id}/attachments/{attachment}/{name}", h.Portal.Show)
	app.GET(base+"/portal/queues", h.Portal.Queues)
	app.GET(base+"/tickets/assignees", h.Tickets.Assignees)
	app.GET(base+"/tickets/overview", h.Tickets.Overview)
	app.GET(base+"/tickets/counters", h.Tickets.Counters)
	app.GET(base+"/tickets/queues", h.Tickets.QueueCounts)
	app.GET(base+"/tickets/customers", h.Tickets.CustomerCounts)
	app.GET(base+"/tickets/breakdown", h.Tickets.Breakdown)
	app.GET(base+"/reports/tickets", h.Tickets.Report)
	app.POST(base+"/tickets", h.Tickets.Create)
	app.GET(base+"/tickets/{id}", h.Tickets.Get)
	app.PUT(base+"/tickets/{id}", h.Tickets.Update)
	app.POST(base+"/tickets/{id}/merge", h.Tickets.Merge)
	app.DELETE(base+"/tickets/{id}", h.Tickets.Delete)
	app.GET(base+"/tickets/{id}/articles", h.Tickets.Articles)
	app.POST(base+"/tickets/{id}/articles", h.Tickets.AddArticle)
	app.GET(base+"/tickets/{id}/history", h.Tickets.History)
	app.PUT(base+"/tickets/{id}/watch", h.Tickets.Watch)
	app.DELETE(base+"/tickets/{id}/watch", h.Tickets.Unwatch)
	app.PUT(base+"/tickets/{id}/read", h.Tickets.MarkRead)

	// Who tickets come from.
	app.GET(base+"/organisations", h.Customer.ListOrganisations)
	app.GET(base+"/organisations/{id}", h.Customer.GetOrganisation)
	app.POST(base+"/organisations", h.Customer.CreateOrganisation)
	app.PUT(base+"/organisations/{id}", h.Customer.UpdateOrganisation)
	app.DELETE(base+"/organisations/{id}", h.Customer.DeleteOrganisation)
	app.GET(base+"/contacts", h.Customer.ListContacts)
	app.GET(base+"/contacts/{id}", h.Customer.GetContact)
	app.POST(base+"/contacts", h.Customer.CreateContact)
	app.PUT(base+"/contacts/{id}", h.Customer.UpdateContact)
	app.DELETE(base+"/contacts/{id}", h.Customer.DeleteContact)
	app.PUT(base+"/contacts/{id}/portal-access", h.Customer.GivePortalAccess)
	app.DELETE(base+"/contacts/{id}/portal-access", h.Customer.TakePortalAccess)

	// Where tickets are sorted to, and which role reaches each queue.
	app.GET(base+"/queues", h.Queues.List)
	app.GET(base+"/queues/{id}", h.Queues.Get)
	app.POST(base+"/queues", h.Queues.Create)
	app.PUT(base+"/queues/{id}", h.Queues.Update)
	app.DELETE(base+"/queues/{id}", h.Queues.Delete)

	// What tickets are sorted by: the states, the priorities and the types, each
	// shipped with values a service desk starts from.
	app.GET(base+"/ticket-states", h.Catalog.ListStates)
	app.GET(base+"/ticket-states/{id}", h.Catalog.GetState)
	app.POST(base+"/ticket-states", h.Catalog.CreateState)
	app.PUT(base+"/ticket-states/{id}", h.Catalog.UpdateState)
	app.DELETE(base+"/ticket-states/{id}", h.Catalog.DeleteState)
	app.GET(base+"/ticket-priorities", h.Catalog.ListPriorities)
	app.GET(base+"/ticket-priorities/{id}", h.Catalog.GetPriority)
	app.POST(base+"/ticket-priorities", h.Catalog.CreatePriority)
	app.PUT(base+"/ticket-priorities/{id}", h.Catalog.UpdatePriority)
	app.DELETE(base+"/ticket-priorities/{id}", h.Catalog.DeletePriority)
	app.GET(base+"/calendars", h.Calendars.List)
	app.GET(base+"/calendars/{id}", h.Calendars.Get)
	app.POST(base+"/calendars", h.Calendars.Create)
	app.PUT(base+"/calendars/{id}", h.Calendars.Update)
	app.DELETE(base+"/calendars/{id}", h.Calendars.Delete)

	app.GET(base+"/service-levels", h.Levels.List)
	app.GET(base+"/service-levels/{id}", h.Levels.Get)
	app.POST(base+"/service-levels", h.Levels.Create)
	app.PUT(base+"/service-levels/{id}", h.Levels.Update)
	app.DELETE(base+"/service-levels/{id}", h.Levels.Delete)

	app.GET(base+"/unlock-state-types", h.Catalog.ListUnlockStateTypes)
	app.PUT(base+"/unlock-state-types", h.Catalog.SetUnlockStateTypes)

	app.GET(base+"/automation/choices", h.Macros.Choices)
	app.GET(base+"/automation/contacts", h.Macros.Contacts)
	app.GET(base+"/automation/organisations", h.Macros.Organisations)
	app.GET(base+"/macros", h.Macros.List)
	app.GET(base+"/macros/{id}", h.Macros.Get)
	app.POST(base+"/macros", h.Macros.Create)
	app.PUT(base+"/macros/{id}", h.Macros.Update)
	app.DELETE(base+"/macros/{id}", h.Macros.Delete)

	app.GET(base+"/exec-plans", h.Plans.List)
	app.GET(base+"/exec-plans/{id}", h.Plans.Get)
	app.POST(base+"/exec-plans", h.Plans.Create)
	app.PUT(base+"/exec-plans/{id}", h.Plans.Update)
	app.DELETE(base+"/exec-plans/{id}", h.Plans.Delete)

	app.GET(base+"/jobs", h.Jobs.List)
	app.GET(base+"/jobs/{id}", h.Jobs.Get)
	app.POST(base+"/jobs", h.Jobs.Create)
	app.PUT(base+"/jobs/{id}", h.Jobs.Update)
	app.DELETE(base+"/jobs/{id}", h.Jobs.Delete)
	app.POST(base+"/jobs/{id}/run", h.Jobs.Run)
	app.GET(base+"/jobs/{id}/runs", h.Jobs.Runs)

	app.GET(base+"/faq/categories", h.FAQ.Categories)
	app.POST(base+"/faq/categories", h.FAQ.CreateCategory)
	app.PUT(base+"/faq/categories/{id}", h.FAQ.UpdateCategory)
	app.DELETE(base+"/faq/categories/{id}", h.FAQ.DeleteCategory)
	app.GET(base+"/faq/articles", h.FAQ.Articles)
	app.GET(base+"/faq/articles/breakdown", h.FAQ.Breakdown)
	app.GET(base+"/faq/articles/{id}", h.FAQ.Article)
	app.POST(base+"/faq/articles", h.FAQ.CreateArticle)
	app.PUT(base+"/faq/articles/{id}", h.FAQ.UpdateArticle)
	app.DELETE(base+"/faq/articles/{id}", h.FAQ.DeleteArticle)
	app.GET(base+"/faq/suggestions", h.FAQ.Suggestions)

	// What is published of the knowledge base, to anybody who asks: a customer
	// signed in to the portal reads what is meant for customers, and everybody
	// else what is public. No right is asked, so none refuses.
	app.GET(base+"/portal/faq/articles", h.FAQ.PublishedArticles)
	app.GET(base+"/portal/faq/articles/{id}", h.FAQ.PublishedArticle)
	app.GET(base+"/portal/faq/categories", h.FAQ.PublishedCategories)

	// The general catalog, read by everybody signed in and changed with
	// catalog:write. No DELETE: a value is retired.
	app.GET(base+"/general-catalog", h.GeneralCatalog.Items)
	app.GET(base+"/general-catalog/classes", h.GeneralCatalog.Classes)
	app.POST(base+"/general-catalog", h.GeneralCatalog.Create)
	app.PUT(base+"/general-catalog/{id}", h.GeneralCatalog.Update)

	// What a configuration item of each class holds, read by everybody signed in
	// and written with catalog:write. No PUT and no DELETE: a definition changes
	// by a new version, because an item is read under the one it was written with.
	app.GET(base+"/cmdb/classes", h.ClassDefinitions.Classes)
	app.GET(base+"/cmdb/classes/{id}/definitions", h.ClassDefinitions.Definitions)
	app.POST(base+"/cmdb/classes/{id}/definitions", h.ClassDefinitions.AddDefinition)

	// The configuration items, read with assets:read and written with
	// assets:write. No PUT: a change to an item is its next version.
	app.GET(base+"/cmdb/items", h.ConfigItems.List)
	app.GET(base+"/cmdb/items/breakdown", h.ConfigItems.Breakdown)
	app.GET(base+"/cmdb/items/{id}", h.ConfigItems.Get)
	app.GET(base+"/cmdb/items/{id}/versions", h.ConfigItems.Versions)
	app.POST(base+"/cmdb/items", h.ConfigItems.Create)
	app.POST(base+"/cmdb/items/{id}/versions", h.ConfigItems.AddVersion)
	app.DELETE(base+"/cmdb/items/{id}", h.ConfigItems.Delete)

	// The links between records, each asking the rights of the ends it names.
	app.GET(base+"/links", h.Links.List)
	app.POST(base+"/links", h.Links.Create)
	app.DELETE(base+"/links/{id}", h.Links.Delete)

	// The changes, read with changes:read and written with changes:write.
	app.GET(base+"/changes", h.Changes.List)
	app.GET(base+"/changes/breakdown", h.Changes.Breakdown)
	app.GET(base+"/changes/people", h.Changes.People)
	app.GET(base+"/changes/{id}", h.Changes.Get)
	app.POST(base+"/changes", h.Changes.Create)
	app.PUT(base+"/changes/{id}", h.Changes.Update)
	app.DELETE(base+"/changes/{id}", h.Changes.Delete)

	// The work orders a change is carried out in: read with changes:read,
	// written with changes:write, and reported on by their agent.
	app.GET(base+"/changes/{id}/work-orders", h.Changes.WorkOrders)
	app.POST(base+"/changes/{id}/work-orders", h.Changes.CreateWorkOrder)
	app.GET(base+"/work-orders/{id}", h.Changes.WorkOrder)
	app.PUT(base+"/work-orders/{id}", h.Changes.UpdateWorkOrder)
	app.DELETE(base+"/work-orders/{id}", h.Changes.DeleteWorkOrder)

	// The fields an installation adds to its records: read by whoever works on
	// those records, set up with settings:manage.
	app.GET(base+"/dynamic-fields", h.Fields.List)
	app.POST(base+"/dynamic-fields", h.Fields.Create)
	app.PUT(base+"/dynamic-fields/{id}", h.Fields.Update)
	app.DELETE(base+"/dynamic-fields/{id}", h.Fields.Delete)

	// The installation's own addresses: set up with communication:write, read
	// with queues:write as well, because a queue is set up to send from one.
	app.GET(base+"/system-addresses", h.Addresses.List)
	app.GET(base+"/system-addresses/{id}", h.Addresses.Get)
	app.POST(base+"/system-addresses", h.Addresses.Create)
	app.PUT(base+"/system-addresses/{id}", h.Addresses.Update)
	app.DELETE(base+"/system-addresses/{id}", h.Addresses.Delete)

	app.GET(base+"/response-templates", h.Templates.List)
	app.GET(base+"/response-templates/{id}", h.Templates.Get)
	app.POST(base+"/response-templates", h.Templates.Create)
	app.PUT(base+"/response-templates/{id}", h.Templates.Update)
	app.DELETE(base+"/response-templates/{id}", h.Templates.Delete)
	app.GET(base+"/tickets/{id}/templates", h.Templates.ForTicket)
	app.GET(base+"/tickets/{id}/signature", h.Templates.Signature)

	app.GET(base+"/notification-definitions", h.Notifications.List)
	app.GET(base+"/notification-definitions/{id}", h.Notifications.Get)
	app.POST(base+"/notification-definitions", h.Notifications.Create)
	app.POST(base+"/notification-definitions/usual", h.Notifications.SetUpUsual)
	app.PUT(base+"/notification-definitions/{id}", h.Notifications.Update)
	app.DELETE(base+"/notification-definitions/{id}", h.Notifications.Delete)

	app.GET(base+"/ticket-types", h.Catalog.ListTypes)
	app.GET(base+"/ticket-types/{id}", h.Catalog.GetType)
	app.POST(base+"/ticket-types", h.Catalog.CreateType)
	app.PUT(base+"/ticket-types/{id}", h.Catalog.UpdateType)
	app.DELETE(base+"/ticket-types/{id}", h.Catalog.DeleteType)
}

// ToolRoutes are the routes the MCP endpoint's tools call, with the handlers
// RegisterRoutes serves them with: a tool calls exactly what the router would
// have answered, and test/mcproute_test.go holds the two lists together.
//
// Only the work on tickets, never how the installation is run, which keeps
// every route here off the administration log's table - a log a call made
// in-process would pass round.
func ToolRoutes(h Handlers) []mcp.Route {
	const base = "/api/v1"

	return []mcp.Route{
		{Method: http.MethodGet, Path: base + "/me", Handler: h.Me.Me},
		{Method: http.MethodGet, Path: base + "/queues", Handler: h.Queues.List},
		{Method: http.MethodGet, Path: base + "/tickets", Handler: h.Tickets.List},
		{Method: http.MethodGet, Path: base + "/tickets/overview", Handler: h.Tickets.Overview},
		{Method: http.MethodGet, Path: base + "/tickets/{id}", Handler: h.Tickets.Get},
		{Method: http.MethodGet, Path: base + "/tickets/{id}/articles", Handler: h.Tickets.Articles},
		{Method: http.MethodPost, Path: base + "/tickets", Handler: h.Tickets.Create},
		{Method: http.MethodPost, Path: base + "/tickets/{id}/articles", Handler: h.Tickets.AddArticle},
		{Method: http.MethodPut, Path: base + "/tickets/{id}", Handler: h.Tickets.Update},
		{Method: http.MethodGet, Path: base + "/faq/articles", Handler: h.FAQ.Articles},
		{Method: http.MethodGet, Path: base + "/ticket-states", Handler: h.Catalog.ListStates},
		{Method: http.MethodGet, Path: base + "/ticket-priorities", Handler: h.Catalog.ListPriorities},
		{Method: http.MethodGet, Path: base + "/ticket-types", Handler: h.Catalog.ListTypes},
		{Method: http.MethodGet, Path: base + "/tickets/assignees", Handler: h.Tickets.Assignees},
		{Method: http.MethodGet, Path: base + "/contacts", Handler: h.Customer.ListContacts},
	}
}
