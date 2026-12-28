package migration

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"gofr.dev/pkg/gofr/migration"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// Versions is every migration this binary carries, oldest first. The chain is
// the same for every dialect; only what each step runs differs.
func Versions() []int64 {
	versions := slices.Collect(maps.Keys(All(sqldb.DialectSQLite)))
	slices.Sort(versions)

	return versions
}

// All returns the migration set for the given dialect, keyed by version.
//
// The dialect is passed in rather than detected because GoFr's
// migration.Datasource exposes only query methods, not the dialect, and the
// DDL for auto-increment keys and timestamps genuinely differs per engine.
//
// Every entry is one call, and what it calls runs one schema statement or
// changes rows, never both: MySQL commits each schema statement by itself, so a
// migration holding two of them, or one and a change to the data, is not rolled
// back as a unit there. That is why an index is a migration of its own rather
// than a second statement beside its table.
func All(dialect string) map[int64]migration.Migrate {
	return everyStepRecorded(map[int64]migration.Migrate{
		// Who may sign in, and what each may do.
		20261112010000: {UP: func(d migration.Datasource) error { return createRoles(d, dialect) }},
		20261112010100: {UP: func(d migration.Datasource) error { return createRolePermissions(d, dialect) }},
		20261112010200: {UP: func(d migration.Datasource) error { return seedRoles(d, dialect) }},
		20261112010300: {UP: func(d migration.Datasource) error { return createUsers(d, dialect) }},
		20261112010400: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_users_external_id", "users", "external_id")
		}},
		20261112010450: {UP: func(d migration.Datasource) error { return createUserPictures(d, dialect) }},
		20261112010500: {UP: func(d migration.Datasource) error { return createSessions(d, dialect) }},
		20261112010600: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_sessions_user", "sessions", "user_id")
		}},
		20261112010700: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_sessions_expiry", "sessions", "expires_at")
		}},
		20261112010800: {UP: func(d migration.Datasource) error { return createAPITokens(d, dialect) }},
		20261112010900: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_api_tokens_user", "api_tokens", "user_id")
		}},
		20261112011000: {UP: func(d migration.Datasource) error { return createPasskeys(d, dialect) }},
		20261112011100: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_passkeys_user", "passkeys", "user_id")
		}},
		20261112011200: {UP: func(d migration.Datasource) error { return createOpenIDIdentities(d, dialect) }},
		20261112011300: {UP: func(d migration.Datasource) error { return createPushSubscriptions(d, dialect) }},

		// How the installation is run.
		20261112011400: {UP: func(d migration.Datasource) error { return createSettings(d, dialect) }},
		20261112011500: {UP: func(d migration.Datasource) error { return createAdminEvents(d, dialect) }},
		20261112011600: {UP: func(d migration.Datasource) error { return createDirectoryRuns(d, dialect) }},

		// What a ticket can be: the states, priorities and types an installation
		// sorts its tickets by, each shipped with the values a service desk starts
		// from.
		20261112011700: {UP: func(d migration.Datasource) error { return createTicketStates(d, dialect) }},
		20261112011800: {UP: func(d migration.Datasource) error { return seedTicketStates(d, dialect) }},
		20261112011900: {UP: func(d migration.Datasource) error { return createTicketPriorities(d, dialect) }},
		20261112012000: {UP: func(d migration.Datasource) error { return seedTicketPriorities(d, dialect) }},
		20261112012100: {UP: func(d migration.Datasource) error { return createTicketTypes(d, dialect) }},
		20261112012200: {UP: func(d migration.Datasource) error { return seedTicketTypes(d, dialect) }},

		// Where tickets go and how fast they are owed an answer.
		20261112012300: {UP: func(d migration.Datasource) error { return createServiceLevels(d, dialect) }},
		20261112012400: {UP: func(d migration.Datasource) error { return createQueues(d, dialect) }},
		20261112012500: {UP: func(d migration.Datasource) error { return createQueueRoles(d, dialect) }},
		20261112012600: {UP: func(d migration.Datasource) error { return seedTheFirstQueue(d, dialect) }},
		20261112012700: {UP: func(d migration.Datasource) error { return createUserQueues(d, dialect) }},

		// Who tickets come from.
		20261112012800: {UP: func(d migration.Datasource) error { return createOrganisations(d, dialect) }},
		20261112012900: {UP: func(d migration.Datasource) error { return createContacts(d, dialect) }},
		20261112013000: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_contacts_organisation", "contacts", "organisation_id")
		}},

		// The tickets, and everything written in them.
		20261112013100: {UP: func(d migration.Datasource) error { return createTickets(d, dialect) }},
		20261112013200: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_tickets_queue_state", "tickets", "queue_id, state_id")
		}},
		20261112013300: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_tickets_owner", "tickets", "owner_id")
		}},
		20261112013400: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_tickets_contact", "tickets", "contact_id")
		}},
		20261112013500: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_tickets_organisation", "tickets", "organisation_id")
		}},
		20261112013600: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_tickets_updated", "tickets", "updated_at")
		}},
		20261112013700: {UP: func(d migration.Datasource) error { return createArticles(d, dialect) }},
		20261112013800: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_articles_ticket", "articles", "ticket_id")
		}},
		20261112013900: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_articles_message", "articles", "message_id")
		}},
		20261112014000: {UP: func(d migration.Datasource) error { return createAttachments(d, dialect) }},
		20261112014100: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_attachments_article", "attachments", "article_id")
		}},
		20261112014200: {UP: func(d migration.Datasource) error { return createTimeAccounting(d, dialect) }},
		20261112014300: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_time_accounting_ticket", "time_accounting", "ticket_id")
		}},
		20261112014400: {UP: func(d migration.Datasource) error { return createTicketHistory(d, dialect) }},
		20261112014500: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_ticket_history_ticket", "ticket_history", "ticket_id")
		}},
		20261112014600: {UP: func(d migration.Datasource) error { return createLinks(d, dialect) }},
		20261112014700: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_links_target", "links", "target_object, target_id")
		}},
		20261112014800: {UP: func(d migration.Datasource) error { return createTicketWatchers(d, dialect) }},
		20261112014900: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_ticket_watchers_user", "ticket_watchers", "user_id")
		}},
		20261112015000: {UP: func(d migration.Datasource) error { return createNotifications(d, dialect) }},
		20261112015100: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_notifications_user", "notifications", "user_id, read_at")
		}},

		// What an answer is written from, and how it leaves and arrives.
		20261112015200: {UP: func(d migration.Datasource) error { return createResponseTemplates(d, dialect) }},
		20261112015300: {UP: func(d migration.Datasource) error { return createMailAccounts(d, dialect) }},

		// The knowledge base.
		20261112015400: {UP: func(d migration.Datasource) error { return createFAQCategories(d, dialect) }},
		20261112015500: {UP: func(d migration.Datasource) error { return createFAQArticles(d, dialect) }},
		20261112015600: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_faq_articles_category", "faq_articles", "category_id")
		}},

		// When a service is given, which a service level's minutes are counted in.
		20261116010000: {UP: func(d migration.Datasource) error { return createCalendars(d, dialect) }},
		20261116010100: {UP: func(d migration.Datasource) error { return createCalendarHours(d, dialect) }},
		20261116010200: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_calendar_hours_calendar", "calendar_hours", "calendar_id")
		}},
		20261116010300: {UP: func(d migration.Datasource) error { return createCalendarFreeDays(d, dialect) }},
		20261116010400: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_calendar_free_days_calendar", "calendar_free_days", "calendar_id")
		}},

		// Which calendar a service level's minutes are counted in, and whether it
		// is still offered.
		20261116010500: {UP: func(d migration.Datasource) error { return addServiceLevelCalendar(d, dialect) }},
		20261116010600: {UP: func(d migration.Datasource) error { return addServiceLevelValidity(d, dialect) }},

		// What the automation does to a ticket: macros and their steps.
		20261116020000: {UP: func(d migration.Datasource) error { return createMacros(d, dialect) }},
		20261116020100: {UP: func(d migration.Datasource) error { return createMacroActions(d, dialect) }},
		20261116020200: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_macro_actions_macro", "macro_actions", "macro_id")
		}},

		// When the automation runs: execution plans.
		20261116020300: {UP: func(d migration.Datasource) error { return createExecPlans(d, dialect) }},

		// The state types a lock runs out in, new and open as shipped.
		20261117010000: {UP: func(d migration.Datasource) error { return createUnlockStateTypes(d, dialect) }},
		20261117010100: {UP: func(d migration.Datasource) error { return seedUnlockStateTypes(d, dialect) }},

		// The state a waiting state moves a ticket on to, closed for the one that
		// ships.
		20261117010200: {UP: func(d migration.Datasource) error { return addStateNextState(d, dialect) }},
		20261117010300: {UP: func(d migration.Datasource) error { return seedPendingCloseNextState(d, dialect) }},

		// What the automation runs: jobs, the macros each runs in order, and the
		// plans that say when.
		20261117020000: {UP: func(d migration.Datasource) error { return createJobs(d, dialect) }},
		20261117020100: {UP: func(d migration.Datasource) error { return createJobMacros(d, dialect) }},
		20261117020200: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_job_macros_job", "job_macros", "job_id")
		}},
		20261117020300: {UP: func(d migration.Datasource) error { return createJobPlans(d, dialect) }},

		// What each run of a job did.
		20261117030000: {UP: func(d migration.Datasource) error { return createJobRuns(d, dialect) }},
		20261117030100: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_job_runs_job", "job_runs", "job_id")
		}},
		20261117030200: {UP: func(d migration.Datasource) error { return createJobRunLines(d, dialect) }},
		20261117030300: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_job_run_lines_run", "job_run_lines", "run_id")
		}},

		// What the installation tells the agents around a ticket, and in which
		// words.
		20261117040000: {UP: func(d migration.Datasource) error { return createNotificationDefinitions(d, dialect) }},
		20261117040100: {UP: func(d migration.Datasource) error { return createNotificationMessages(d, dialect) }},
		20261117040200: {UP: func(d migration.Datasource) error { return createNotificationOptOuts(d, dialect) }},

		// The general catalog, the lists the configuration items and the
		// changes pick from.
		20261118010000: {UP: func(d migration.Datasource) error { return createGeneralCatalog(d, dialect) }},
		20261118010100: {UP: func(d migration.Datasource) error { return seedGeneralCatalog(d, dialect) }},

		// What a configuration item of each class holds, versioned, as QubitDesk
		// ships the definitions of its classes.
		20261121010000: {UP: func(d migration.Datasource) error { return createClassDefinitions(d, dialect) }},
		20261121010100: {UP: func(d migration.Datasource) error { return seedClassDefinitions(d, dialect) }},

		// The configuration items, each in versions written under its class's
		// definition.
		20261121020000: {UP: func(d migration.Datasource) error { return createConfigItems(d, dialect) }},
		20261121020100: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_config_items_class", "config_items", "class_id")
		}},
		20261121020200: {UP: func(d migration.Datasource) error { return createConfigItemVersions(d, dialect) }},
		20261121020300: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_config_item_versions_item", "config_item_versions", "item_id")
		}},

		// The lists a change and its work orders pick from.
		20261121030000: {UP: func(d migration.Datasource) error { return seedChangeCatalog(d, dialect) }},

		// The changes, the state machine for them, and the matrix of category
		// and impact.
		20261121030100: {UP: func(d migration.Datasource) error { return createChanges(d, dialect) }},
		20261121030200: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_changes_state", "changes", "state_id")
		}},
		20261121030300: {UP: func(d migration.Datasource) error { return createChangeTransitions(d, dialect) }},
		20261121030400: {UP: func(d migration.Datasource) error { return seedChangeTransitions(d, dialect) }},
		20261121030500: {UP: func(d migration.Datasource) error { return createChangeCIP(d, dialect) }},
		20261121030600: {UP: func(d migration.Datasource) error { return seedChangeCIP(d, dialect) }},

		// The work orders a change is carried out in, and the state machine for
		// them.
		20261121040100: {UP: func(d migration.Datasource) error { return createWorkOrders(d, dialect) }},
		20261121040200: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_work_orders_change", "work_orders", "change_id")
		}},
		20261121040300: {UP: func(d migration.Datasource) error { return createWorkOrderTransitions(d, dialect) }},
		20261121040400: {UP: func(d migration.Datasource) error { return seedWorkOrderTransitions(d, dialect) }},
		20261123010000: {UP: func(d migration.Datasource) error { return createTicketSearches(d, dialect) }},

		// What waits to go out by mail.
		20261218010000: {UP: func(d migration.Datasource) error { return createMailOutbox(d, dialect) }},
		20261218010100: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_mail_outbox_due", "mail_outbox", "next_attempt_at")
		}},

		// What the sender of an answer a queue takes no more is told.
		20261218020000: {UP: addQueueFollowUpRejection},

		// Notifications on their way by mail.
		20261218030000: {UP: func(d migration.Datasource) error { return createNotificationMails(d, dialect) }},
		20261218030100: {UP: func(d migration.Datasource) error {
			return createIndex(d, "idx_notification_mails_due", "notification_mails", "next_attempt_at")
		}},

		// The mail domains an organisation is recognised by.
		20261218040000: {UP: func(d migration.Datasource) error { return createOrganisationDomains(d, dialect) }},

		// What becomes of a message that arrives, before anything of it is written.
		20261219010000: {UP: func(d migration.Datasource) error { return createMailFilters(d, dialect) }},

		// How the installation signs in to a mail provider that takes no password.
		20261219020000: {UP: func(d migration.Datasource) error { return createMailOAuthProfiles(d, dialect) }},

		// The profile a mailbox signs in through instead of its password.
		20261219030000: {UP: func(d migration.Datasource) error { return addMailAccountProfile(d, dialect) }},

		// When a ticket waiting for a reminder was last reminded of.
		20261220010000: {UP: func(d migration.Datasource) error { return addTicketRemindedAt(d, dialect) }},

		// What a service level warns at, and which of its warnings and overruns
		// the agents around a ticket were told of.
		20261220020000: {UP: func(d migration.Datasource) error { return addServiceLevelWarnPercent(d) }},
		20261220030000: {UP: func(d migration.Datasource) error { return addTicketEscalations(d) }},

		// A notification an agent switched off by mail alone.
		20261220040000: {UP: func(d migration.Datasource) error { return addNotificationOptOutMailOnly(d, dialect) }},

		// The installation's own addresses, which a queue sends from in place of
		// an address of its own, and the queues' addresses moved into them.
		20261220050000: {UP: func(d migration.Datasource) error { return createSystemAddresses(d, dialect) }},
		20261220060000: {UP: func(d migration.Datasource) error { return addQueueSystemAddress(d, dialect) }},
		20261220070000: {UP: func(d migration.Datasource) error { return moveQueueAddresses(d) }},

		// A saved search offered to every agent, to run as themselves.
		20261220080000: {UP: func(d migration.Datasource) error { return addTicketSearchShared(d, dialect) }},

		// What an agent put on their overview from a saved search.
		20261220090000: {UP: func(d migration.Datasource) error { return createDashboardWidgets(d, dialect) }},

		// The dashboard each role starts its agents with.
		20261220100000: {UP: func(d migration.Datasource) error { return createRoleDashboardWidgets(d, dialect) }},

		// The fields an installation adds to its records, and their values.
		20261221010000: {UP: func(d migration.Datasource) error { return createDynamicFields(d, dialect) }},
		20261221020000: {UP: func(d migration.Datasource) error { return createDynamicFieldValues(d, dialect) }},
		20261221030000: {UP: func(d migration.Datasource) error { return indexDynamicFieldValues(d) }},

		// The shipped priorities under the names they ship with now.
		20261221040000: {UP: func(d migration.Datasource) error { return renameShippedPriorities(d, dialect) }},

		// The fields the installation ships because the code relies on them.
		20261221050000: {UP: func(d migration.Datasource) error { return addDynamicFieldInternal(d, dialect) }},
		20261221060000: {UP: func(d migration.Datasource) error { return seedShippedDynamicFields(d, dialect) }},

		// The teams a help desk ships beside the Service Desk.
		20261221070000: {UP: func(d migration.Datasource) error { return seedHelpDeskQueues(d, dialect) }},

		// Every role an account holds, not only its main one.
		20261221080000: {UP: func(d migration.Datasource) error { return createUserRoles(d, dialect) }},
		20261221090000: {UP: func(d migration.Datasource) error { return copyUserRoles(d) }},

		// Where each role is used, the agents' or the customers'.
		20261221100000: {UP: func(d migration.Datasource) error { return addRoleUsageContext(d) }},
		20261221110000: {UP: func(d migration.Datasource) error { return markTheCustomersRole(d) }},

		// How far a role reaches into every team, beyond each team's own access.
		20261221120000: {UP: func(d migration.Datasource) error { return addRoleAllTeams(d) }},

		// How far a role reaches into the asset classes, every one or one by one.
		20261221130000: {UP: func(d migration.Datasource) error { return addRoleAllClasses(d) }},
		20261221140000: {UP: func(d migration.Datasource) error { return createRoleClasses(d, dialect) }},
		20261221150000: {UP: func(d migration.Datasource) error { return giveTheAssetRolesEveryClass(d) }},

		// The text modules and the knowledge base's categories, rights of their own.
		20261221160000: {UP: func(d migration.Datasource) error { return giveTheNewRightsToTheirHolders(d, dialect) }},

		// The roles QubitDesk ships, as the help desk it follows ships them.
		20261221170000: {UP: func(d migration.Datasource) error { return shipTheHelpDeskRoles(d, dialect) }},

		// A contact's name in parts, its other telephones and its address, as the
		// help desk QubitDesk follows keeps a person; then the names kept whole
		// until now, divided.
		20261222010000: {UP: func(d migration.Datasource) error { return addContactTitle(d) }},
		20261222020000: {UP: func(d migration.Datasource) error { return addContactFirstName(d) }},
		20261222030000: {UP: func(d migration.Datasource) error { return addContactLastName(d) }},
		20261222040000: {UP: func(d migration.Datasource) error { return addContactMobile(d) }},
		20261222050000: {UP: func(d migration.Datasource) error { return addContactFax(d) }},
		20261222060000: {UP: func(d migration.Datasource) error { return addContactStreet(d) }},
		20261222070000: {UP: func(d migration.Datasource) error { return addContactPostalCode(d) }},
		20261222080000: {UP: func(d migration.Datasource) error { return addContactCity(d) }},
		20261222090000: {UP: func(d migration.Datasource) error { return addContactCountry(d) }},
		20261222100000: {UP: func(d migration.Datasource) error { return splitTheContactsNames(d, dialect) }},

		// Every address a contact is found by, its own and five more, in one table
		// that keeps each unique; then the addresses contacts had, moved in.
		20261222110000: {UP: func(d migration.Datasource) error { return createContactEmails(d, dialect) }},
		20261222120000: {UP: func(d migration.Datasource) error { return copyTheContactsAddresses(d) }},

		// Every organisation a contact belongs to; then the one each belonged to.
		20261222130000: {UP: func(d migration.Datasource) error { return createContactOrganisations(d, dialect) }},
		20261222140000: {UP: func(d migration.Datasource) error { return copyTheContactsOrganisations(d) }},

		// An organisation's address in the parts a contact's has; then the one line
		// each had, kept as its street.
		20261222150000: {UP: func(d migration.Datasource) error { return addOrganisationStreet(d) }},
		20261222160000: {UP: func(d migration.Datasource) error { return addOrganisationPostalCode(d) }},
		20261222170000: {UP: func(d migration.Datasource) error { return addOrganisationCity(d) }},
		20261222180000: {UP: func(d migration.Datasource) error { return addOrganisationCountry(d) }},
		20261222190000: {UP: func(d migration.Datasource) error { return keepTheOrganisationsAddressAsItsStreet(d) }},

		// The contact every account hangs on, as every account made from now on
		// does; then every account an installation has, hung on one.
		20261222200000: {UP: func(d migration.Datasource) error { return addUserContact(d, dialect) }},
		20261222210000: {UP: func(d migration.Datasource) error { return indexUserContact(d) }},
		20261222220000: {UP: func(d migration.Datasource) error { return giveEveryAccountItsContact(d, dialect) }},

		// The third validity, invalid for a while, beside the valid every entry
		// that is offered or withdrawn already keeps.
		20261223010000: {UP: func(d migration.Datasource) error { return addInvalidForNowToCalendars(d, dialect) }},
		20261223020000: {UP: func(d migration.Datasource) error { return addInvalidForNowToContacts(d, dialect) }},
		20261223030000: {UP: func(d migration.Datasource) error { return addInvalidForNowToDynamicFields(d, dialect) }},
		20261223040000: {UP: func(d migration.Datasource) error { return addInvalidForNowToExecPlans(d, dialect) }},
		20261223050000: {UP: func(d migration.Datasource) error { return addInvalidForNowToFaqArticles(d, dialect) }},
		20261223060000: {UP: func(d migration.Datasource) error { return addInvalidForNowToFaqCategories(d, dialect) }},
		20261223070000: {UP: func(d migration.Datasource) error { return addInvalidForNowToGeneralCatalog(d, dialect) }},
		20261223080000: {UP: func(d migration.Datasource) error { return addInvalidForNowToJobs(d, dialect) }},
		20261223090000: {UP: func(d migration.Datasource) error { return addInvalidForNowToMacros(d, dialect) }},
		20261223100000: {UP: func(d migration.Datasource) error { return addInvalidForNowToMailFilters(d, dialect) }},
		20261223110000: {UP: func(d migration.Datasource) error { return addInvalidForNowToMailOauthProfiles(d, dialect) }},
		20261223120000: {UP: func(d migration.Datasource) error { return addInvalidForNowToNotificationDefinitions(d, dialect) }},
		20261223130000: {UP: func(d migration.Datasource) error { return addInvalidForNowToOrganisations(d, dialect) }},
		20261223140000: {UP: func(d migration.Datasource) error { return addInvalidForNowToQueues(d, dialect) }},
		20261223150000: {UP: func(d migration.Datasource) error { return addInvalidForNowToResponseTemplates(d, dialect) }},
		20261223160000: {UP: func(d migration.Datasource) error { return addInvalidForNowToServiceLevels(d, dialect) }},
		20261223170000: {UP: func(d migration.Datasource) error { return addInvalidForNowToSystemAddresses(d, dialect) }},
		20261223180000: {UP: func(d migration.Datasource) error { return addInvalidForNowToTicketPriorities(d, dialect) }},
		20261223190000: {UP: func(d migration.Datasource) error { return addInvalidForNowToTicketStates(d, dialect) }},
		20261223200000: {UP: func(d migration.Datasource) error { return addInvalidForNowToTicketTypes(d, dialect) }},
		20261224010000: {UP: func(d migration.Datasource) error { return addUserOutOfOfficeStart(d, dialect) }},
		20261224020000: {UP: func(d migration.Datasource) error { return addUserOutOfOfficeEnd(d, dialect) }},
		20261224030000: {UP: func(d migration.Datasource) error { return addUserOutOfOfficeSubstitute(d, dialect) }},
		20261224040000: {UP: func(d migration.Datasource) error { return shipTheOwnerAwayJob(d, dialect) }},
		20261225010000: {UP: addResponseTemplateComment},
		20261225020000: {UP: func(d migration.Datasource) error { return shipTheTextModules(d, dialect) }},
		20261225030000: {UP: func(d migration.Datasource) error { return shipTheMiscFAQCategory(d, dialect) }},
		20261226010000: {UP: func(d migration.Datasource) error { return addQueueFollowUpLock(d, dialect) }},
		20261227010000: {UP: func(d migration.Datasource) error { return addResponseTemplateMarkup(d, dialect) }},
		20261227020000: {UP: func(d migration.Datasource) error { return addArticleMarkup(d, dialect) }},
		20261227030000: {UP: func(d migration.Datasource) error { return addQueueSignatureMarkup(d, dialect) }},
		20261227040000: {UP: func(d migration.Datasource) error { return addQueueReceiptMarkup(d, dialect) }},
		20261227050000: {UP: func(d migration.Datasource) error { return addQueueRejectionMarkup(d, dialect) }},
		20261227060000: {UP: func(d migration.Datasource) error { return addNotificationMessageMarkup(d, dialect) }},
		20261227070000: {UP: func(d migration.Datasource) error { return addNotificationMarkup(d, dialect) }},
		20261227080000: {UP: func(d migration.Datasource) error { return addFAQArticleMarkup(d, dialect) }},
		20261228010000: {UP: func(d migration.Datasource) error { return addTicketStateIcon(d, dialect) }},
		20261228020000: {UP: func(d migration.Datasource) error { return addTicketPriorityIcon(d, dialect) }},
		20261228030000: {UP: func(d migration.Datasource) error { return addTicketTypeIcon(d, dialect) }},
		20261228040000: {UP: func(d migration.Datasource) error { return addQueueIcon(d, dialect) }},
		20261228050000: {UP: func(d migration.Datasource) error { return addFAQCategoryIcon(d, dialect) }},
		20261228060000: {UP: func(d migration.Datasource) error { return addCatalogItemIcon(d, dialect) }},
		20261228070000: {UP: func(d migration.Datasource) error { return shipTheIcons(d, dialect) }},
		20261229010000: {UP: addMailAccountComment},
		20261229020000: {UP: addDynamicFieldComment},
		20261230010000: {UP: func(d migration.Datasource) error { return addUserReadUntil(d, dialect) }},
		20261230020000: {UP: func(d migration.Datasource) error { return countAsReadSoFar(d, dialect) }},
		20261230030000: {UP: func(d migration.Datasource) error { return createArticleReads(d, dialect) }},
		20261231010000: {UP: addAttachmentContentID},
		20261231020000: {UP: func(d migration.Datasource) error {
			// What was not sent has neither moment, and is asked for with every
			// agent's notifications: found by next_attempt_at alone, it is read out
			// of every message that ever went.
			return createIndex(d, "idx_mail_outbox_not_sent", "mail_outbox", "sent_at, next_attempt_at")
		}},
	})
}

// everyStepRecorded has every step ask the database a question before it runs,
// so that GoFr writes the step down whatever it does.
//
// GoFr records a migration only in the datasources it touched, and a step that
// is nothing on one dialect touches none: it runs, commits and is never written
// down, and every later start reports it at ERROR as a migration below the last
// applied one that will never run. Had it been the newest step, the database
// card would also read the installation as older than it is, and a backup
// would name the version before it. Asking is what GoFr counts as touching, and
// asked by every step, the next step that is nothing somewhere needs nobody to
// know this.
func everyStepRecorded(steps map[int64]migration.Migrate) map[int64]migration.Migrate {
	for version, step := range steps {
		up := step.UP

		step.UP = func(d migration.Datasource) error {
			var one int
			if err := d.SQL.QueryRow("SELECT 1").Scan(&one); err != nil {
				return fmt.Errorf("reaching the database for migration %d: %w", version, err)
			}

			return up(d)
		}

		steps[version] = step
	}

	return steps
}

// createTicketSearches keeps the searches of the ticket list an agent saved
// under names of their own, as current help desks keep views. A name is the
// agent's alone, so it is unique per account and not across them.
func createTicketSearches(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE ticket_searches (
		%[1]s,
		user_id %[2]s NOT NULL REFERENCES users(id),
		name VARCHAR(120) NOT NULL,
		query VARCHAR(2000) NOT NULL,
		created_at %[3]s NOT NULL,
		UNIQUE (user_id, name)
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// seedChangeCatalog adds the lists change management picks from to the general
// catalog: a change's category, impact and priority on one scale, its states
// and its work orders' states and types. Under identifiers the interface
// translates, as every shipped value; the scale keeps its number in front,
// which is what keeps it in order wherever values are sorted by name. Which
// state may follow which is behaviour, kept beside the changes rather than
// here.
func seedChangeCatalog(d migration.Datasource, dialect string) error {
	insert := sqldb.Rebind(dialect, "INSERT INTO general_catalog (catalog_class, name, functionality) VALUES (?, ?, '')")

	for _, item := range []struct{ class, name string }{
		{"ITSM::ChangeManagement::Category", "1-very-low"},
		{"ITSM::ChangeManagement::Category", "2-low"},
		{"ITSM::ChangeManagement::Category", "3-normal"},
		{"ITSM::ChangeManagement::Category", "4-high"},
		{"ITSM::ChangeManagement::Category", "5-very-high"},
		{"ITSM::ChangeManagement::Impact", "1-very-low"},
		{"ITSM::ChangeManagement::Impact", "2-low"},
		{"ITSM::ChangeManagement::Impact", "3-normal"},
		{"ITSM::ChangeManagement::Impact", "4-high"},
		{"ITSM::ChangeManagement::Impact", "5-very-high"},
		{"ITSM::ChangeManagement::Priority", "1-very-low"},
		{"ITSM::ChangeManagement::Priority", "2-low"},
		{"ITSM::ChangeManagement::Priority", "3-normal"},
		{"ITSM::ChangeManagement::Priority", "4-high"},
		{"ITSM::ChangeManagement::Priority", "5-very-high"},
		{"ITSM::ChangeManagement::Change::State", "requested"},
		{"ITSM::ChangeManagement::Change::State", "pending-approval"},
		{"ITSM::ChangeManagement::Change::State", "rejected"},
		{"ITSM::ChangeManagement::Change::State", "approved"},
		{"ITSM::ChangeManagement::Change::State", "in-progress"},
		{"ITSM::ChangeManagement::Change::State", "pending-pir"},
		{"ITSM::ChangeManagement::Change::State", "successful"},
		{"ITSM::ChangeManagement::Change::State", "failed"},
		{"ITSM::ChangeManagement::Change::State", "canceled"},
		{"ITSM::ChangeManagement::Change::State", "retracted"},
		{"ITSM::ChangeManagement::WorkOrder::State", "created"},
		{"ITSM::ChangeManagement::WorkOrder::State", "accepted"},
		{"ITSM::ChangeManagement::WorkOrder::State", "ready"},
		{"ITSM::ChangeManagement::WorkOrder::State", "in-progress"},
		{"ITSM::ChangeManagement::WorkOrder::State", "closed"},
		{"ITSM::ChangeManagement::WorkOrder::State", "canceled"},
		{"ITSM::ChangeManagement::WorkOrder::Type", "approval"},
		{"ITSM::ChangeManagement::WorkOrder::Type", "workorder"},
		{"ITSM::ChangeManagement::WorkOrder::Type", "backout"},
		{"ITSM::ChangeManagement::WorkOrder::Type", "decision"},
		{"ITSM::ChangeManagement::WorkOrder::Type", "pir"},
	} {
		if _, err := d.SQL.Exec(insert, item.class, item.name); err != nil {
			return fmt.Errorf("seeding the change catalog's %s %s: %w", item.class, item.name, err)
		}
	}

	return nil
}

// createChanges keeps the changes. The number is written in the transaction
// that makes the row, as a
// ticket's is, and is nullable for that moment. The manager and the builder are
// accounts and lose them when they are erased; created_by and changed_by are ids
// without a key, read as names when shown.
func createChanges(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE changes (
		%[1]s,
		number VARCHAR(40) UNIQUE,
		title VARCHAR(250) NOT NULL,
		description %[4]s NOT NULL,
		justification %[4]s NOT NULL,
		manager_id %[2]s REFERENCES users(id),
		builder_id %[2]s REFERENCES users(id),
		category_id %[2]s NOT NULL REFERENCES general_catalog(id),
		impact_id %[2]s NOT NULL REFERENCES general_catalog(id),
		priority_id %[2]s NOT NULL REFERENCES general_catalog(id),
		state_id %[2]s NOT NULL REFERENCES general_catalog(id),
		requested_at %[3]s,
		created_at %[3]s NOT NULL,
		changed_at %[3]s NOT NULL,
		created_by INT NOT NULL DEFAULT 0,
		changed_by INT NOT NULL DEFAULT 0
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect), longText(dialect)))
}

// createChangeTransitions keeps the change state machine: which state may
// follow which, a state a change starts in having no state before it, and a
// state nothing leads out of ending a change. Data rather than code, because
// the states are the installation's.
func createChangeTransitions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE change_transitions (
		from_state_id %[1]s REFERENCES general_catalog(id),
		to_state_id %[1]s NOT NULL REFERENCES general_catalog(id),
		UNIQUE (from_state_id, to_state_id)
	)`, foreignKeyID(dialect)))
}

// seedChangeTransitions writes the change state machine an installation starts
// with: a change is requested, may wait for approval, is approved, is in
// progress, may wait for its review, and ends rejected, retracted, failed,
// successful or canceled.
func seedChangeTransitions(d migration.Datasource, dialect string) error {
	insert := sqldb.Rebind(dialect, "INSERT INTO change_transitions (from_state_id, to_state_id) VALUES (?, ?)")

	for _, step := range []struct{ from, to string }{
		{"", "requested"},
		{"requested", "rejected"}, {"requested", "retracted"}, {"requested", "pending-approval"},
		{"requested", "in-progress"},
		{"pending-approval", "rejected"}, {"pending-approval", "retracted"}, {"pending-approval", "approved"},
		{"approved", "retracted"}, {"approved", "in-progress"},
		{"in-progress", "pending-pir"}, {"in-progress", "retracted"}, {"in-progress", "failed"},
		{"in-progress", "successful"}, {"in-progress", "canceled"},
		{"pending-pir", "failed"}, {"pending-pir", "successful"},
	} {
		var from any

		if step.from != "" {
			id, err := catalogID(d, dialect, "ITSM::ChangeManagement::Change::State", step.from)
			if err != nil {
				return err
			}

			from = id
		}

		to, err := catalogID(d, dialect, "ITSM::ChangeManagement::Change::State", step.to)
		if err != nil {
			return err
		}

		if _, err := d.SQL.Exec(insert, from, to); err != nil {
			return fmt.Errorf("seeding the change state machine's %s -> %s: %w", step.from, step.to, err)
		}
	}

	return nil
}

// createWorkOrders keeps the work orders a change is carried out in. Their
// number is not kept: it is a work order's place in
// its change's plan, worked out whenever they are read. The agent is an account
// and loses them when erased; created_by and changed_by are ids without a key,
// read as names when shown. A moment nobody has given is NULL rather than a
// date far ahead standing in for none.
func createWorkOrders(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE work_orders (
		%[1]s,
		change_id %[2]s NOT NULL REFERENCES changes(id),
		title VARCHAR(250) NOT NULL,
		instruction %[4]s NOT NULL,
		report %[4]s NOT NULL,
		state_id %[2]s NOT NULL REFERENCES general_catalog(id),
		type_id %[2]s NOT NULL REFERENCES general_catalog(id),
		agent_id %[2]s REFERENCES users(id),
		planned_start_at %[3]s,
		planned_end_at %[3]s,
		actual_start_at %[3]s,
		actual_end_at %[3]s,
		planned_minutes INT NOT NULL DEFAULT 0,
		accounted_minutes INT NOT NULL DEFAULT 0,
		created_at %[3]s NOT NULL,
		changed_at %[3]s NOT NULL,
		created_by INT NOT NULL DEFAULT 0,
		changed_by INT NOT NULL DEFAULT 0
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect), longText(dialect)))
}

// createWorkOrderTransitions keeps the work order state machine, shaped as
// the change's is and kept apart from it, so that each machine has one state to
// start in.
func createWorkOrderTransitions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE work_order_transitions (
		from_state_id %[1]s REFERENCES general_catalog(id),
		to_state_id %[1]s NOT NULL REFERENCES general_catalog(id),
		UNIQUE (from_state_id, to_state_id)
	)`, foreignKeyID(dialect)))
}

// seedWorkOrderTransitions writes the work order state machine an installation
// starts with: a work order is created, accepted, ready and in progress, and
// ends closed - or canceled from any of those.
func seedWorkOrderTransitions(d migration.Datasource, dialect string) error {
	insert := sqldb.Rebind(dialect, "INSERT INTO work_order_transitions (from_state_id, to_state_id) VALUES (?, ?)")

	for _, step := range []struct{ from, to string }{
		{"", "created"},
		{"created", "accepted"}, {"created", "canceled"},
		{"accepted", "ready"}, {"accepted", "canceled"},
		{"ready", "in-progress"}, {"ready", "canceled"},
		{"in-progress", "closed"}, {"in-progress", "canceled"},
	} {
		var from any

		if step.from != "" {
			id, err := catalogID(d, dialect, "ITSM::ChangeManagement::WorkOrder::State", step.from)
			if err != nil {
				return err
			}

			from = id
		}

		to, err := catalogID(d, dialect, "ITSM::ChangeManagement::WorkOrder::State", step.to)
		if err != nil {
			return err
		}

		if _, err := d.SQL.Exec(insert, from, to); err != nil {
			return fmt.Errorf("seeding the work order state machine's %s -> %s: %w", step.from, step.to, err)
		}
	}

	return nil
}

// createChangeCIP keeps the matrix of category and impact: the priority a
// change of each is given unless it is given another.
func createChangeCIP(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE change_cip (
		category_id %[1]s NOT NULL REFERENCES general_catalog(id),
		impact_id %[1]s NOT NULL REFERENCES general_catalog(id),
		priority_id %[1]s NOT NULL REFERENCES general_catalog(id),
		PRIMARY KEY (category_id, impact_id)
	)`, foreignKeyID(dialect)))
}

// seedChangeCIP writes the matrix an installation starts with: a row an
// impact, a column a category, each cell the priority on the same scale.
func seedChangeCIP(d migration.Datasource, dialect string) error {
	scale := []string{"1-very-low", "2-low", "3-normal", "4-high", "5-very-high"}
	matrix := [5][5]int{
		{0, 0, 1, 1, 2},
		{0, 1, 1, 2, 3},
		{1, 1, 2, 3, 3},
		{1, 2, 3, 3, 4},
		{2, 3, 3, 4, 4},
	}
	insert := sqldb.Rebind(dialect, "INSERT INTO change_cip (category_id, impact_id, priority_id) VALUES (?, ?, ?)")

	for impact, row := range matrix {
		for category, priority := range row {
			ids := make([]any, 3)

			for i, lookup := range []struct{ class, name string }{
				{"ITSM::ChangeManagement::Category", scale[category]},
				{"ITSM::ChangeManagement::Impact", scale[impact]},
				{"ITSM::ChangeManagement::Priority", scale[priority]},
			} {
				id, err := catalogID(d, dialect, lookup.class, lookup.name)
				if err != nil {
					return err
				}

				ids[i] = id
			}

			if _, err := d.SQL.Exec(insert, ids...); err != nil {
				return fmt.Errorf("seeding the change matrix: %w", err)
			}
		}
	}

	return nil
}

// catalogID is the id of a value the general catalog ships.
func catalogID(d migration.Datasource, dialect, class, name string) (int64, error) {
	var id int64

	if err := d.SQL.QueryRow(sqldb.Rebind(dialect,
		"SELECT id FROM general_catalog WHERE catalog_class = ? AND name = ?"), class, name).Scan(&id); err != nil {
		return 0, fmt.Errorf("finding the catalog's %s %s: %w", class, name, err)
	}

	return id, nil
}

// createGeneralCatalog keeps the general catalog, with what a value means to
// the code as a column: a class's name, a value's name in it, what the value
// means to the code where its class means something, and whether it is still
// offered. A class holds a name once. Nothing is deleted from it.
func createGeneralCatalog(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE general_catalog (
		%[1]s,
		catalog_class VARCHAR(100) NOT NULL,
		name VARCHAR(255) NOT NULL,
		functionality VARCHAR(32) NOT NULL DEFAULT '',
		comment VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s,
		UNIQUE (catalog_class, name)
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect)))
}

// seedGeneralCatalog gives a new installation QubitDesk's general catalog: the
// classes a configuration item can be of, the deployment and incident states
// with the functionality QubitDesk gives each - an expired item counts as
// productive there, and so it does here - and the lists the classes' attributes
// pick from. Under identifiers the interface translates, as the ticket states
// are.
//
// The names are written out rather than taken from the model: a finished
// migration says what it did, and must not change with a constant that is
// allowed to.
func seedGeneralCatalog(d migration.Datasource, dialect string) error {
	insert := sqldb.Rebind(dialect,
		"INSERT INTO general_catalog (catalog_class, name, functionality) VALUES (?, ?, ?)")

	for _, item := range []struct{ class, name, functionality string }{
		{"ITSM::Core::IncidentState", "operational", "operational"},
		{"ITSM::Core::IncidentState", "warning", "warning"},
		{"ITSM::Core::IncidentState", "incident", "incident"},
		{"ITSM::ConfigItem::Class", "computer", ""},
		{"ITSM::ConfigItem::Class", "hardware", ""},
		{"ITSM::ConfigItem::Class", "location", ""},
		{"ITSM::ConfigItem::Class", "building", ""},
		{"ITSM::ConfigItem::Class", "room", ""},
		{"ITSM::ConfigItem::Class", "network", ""},
		{"ITSM::ConfigItem::Class", "software", ""},
		{"ITSM::ConfigItem::DeploymentState", "expired", "productive"},
		{"ITSM::ConfigItem::DeploymentState", "inactive", "postproductive"},
		{"ITSM::ConfigItem::DeploymentState", "maintenance", "productive"},
		{"ITSM::ConfigItem::DeploymentState", "pilot", "productive"},
		{"ITSM::ConfigItem::DeploymentState", "planned", "preproductive"},
		{"ITSM::ConfigItem::DeploymentState", "production", "productive"},
		{"ITSM::ConfigItem::DeploymentState", "repair", "productive"},
		{"ITSM::ConfigItem::DeploymentState", "retired", "postproductive"},
		{"ITSM::ConfigItem::DeploymentState", "review", "productive"},
		{"ITSM::ConfigItem::DeploymentState", "test-qa", "preproductive"},
		{"ITSM::ConfigItem::YesNo", "yes", ""},
		{"ITSM::ConfigItem::YesNo", "no", ""},
		{"ITSM::ConfigItem::Computer::Type", "desktop", ""},
		{"ITSM::ConfigItem::Computer::Type", "phone", ""},
		{"ITSM::ConfigItem::Computer::Type", "server", ""},
		{"ITSM::ConfigItem::Computer::Type", "other", ""},
		{"ITSM::ConfigItem::Computer::Type", "laptop", ""},
		{"ITSM::ConfigItem::Hardware::Type", "monitor", ""},
		{"ITSM::ConfigItem::Hardware::Type", "printer", ""},
		{"ITSM::ConfigItem::Hardware::Type", "switch", ""},
		{"ITSM::ConfigItem::Hardware::Type", "router", ""},
		{"ITSM::ConfigItem::Hardware::Type", "wlan-access-point", ""},
		{"ITSM::ConfigItem::Hardware::Type", "security-device", ""},
		{"ITSM::ConfigItem::Hardware::Type", "backup-device", ""},
		{"ITSM::ConfigItem::Hardware::Type", "mouse", ""},
		{"ITSM::ConfigItem::Hardware::Type", "keyboard", ""},
		{"ITSM::ConfigItem::Hardware::Type", "camera", ""},
		{"ITSM::ConfigItem::Hardware::Type", "beamer", ""},
		{"ITSM::ConfigItem::Hardware::Type", "modem", ""},
		{"ITSM::ConfigItem::Hardware::Type", "usb-device", ""},
		{"ITSM::ConfigItem::Hardware::Type", "docking-station", ""},
		{"ITSM::ConfigItem::Hardware::Type", "scanner", ""},
		{"ITSM::ConfigItem::Hardware::Type", "other", ""},
		{"ITSM::ConfigItem::Location::Type", "building", ""},
		{"ITSM::ConfigItem::Location::Type", "office", ""},
		{"ITSM::ConfigItem::Location::Type", "floor", ""},
		{"ITSM::ConfigItem::Location::Type", "room", ""},
		{"ITSM::ConfigItem::Location::Type", "rack", ""},
		{"ITSM::ConfigItem::Location::Type", "workplace", ""},
		{"ITSM::ConfigItem::Location::Type", "outlet", ""},
		{"ITSM::ConfigItem::Location::Type", "it-facility", ""},
		{"ITSM::ConfigItem::Location::Type", "other", ""},
		{"ITSM::ConfigItem::Network::Type", "lan", ""},
		{"ITSM::ConfigItem::Network::Type", "wlan", ""},
		{"ITSM::ConfigItem::Network::Type", "telco", ""},
		{"ITSM::ConfigItem::Network::Type", "gsm", ""},
		{"ITSM::ConfigItem::Network::Type", "other", ""},
		{"ITSM::ConfigItem::Software::Type", "client-application", ""},
		{"ITSM::ConfigItem::Software::Type", "middleware", ""},
		{"ITSM::ConfigItem::Software::Type", "server-application", ""},
		{"ITSM::ConfigItem::Software::Type", "client-os", ""},
		{"ITSM::ConfigItem::Software::Type", "server-os", ""},
		{"ITSM::ConfigItem::Software::Type", "admin-tool", ""},
		{"ITSM::ConfigItem::Software::Type", "user-tool", ""},
		{"ITSM::ConfigItem::Software::Type", "embedded", ""},
		{"ITSM::ConfigItem::Software::Type", "other", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "single-licence", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "per-user", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "concurrent-users", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "per-processor", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "per-server", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "per-node", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "volume-licence", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "enterprise-licence", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "developer-licence", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "demo", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "time-restricted", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "freeware", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "unlimited", ""},
		{"ITSM::ConfigItem::Software::LicenceType", "open-source", ""},
	} {
		if _, err := d.SQL.Exec(insert, item.class, item.name, item.functionality); err != nil {
			return fmt.Errorf("seeding %s %s: %w", item.class, item.name, err)
		}
	}

	return nil
}

// createNotificationOptOuts keeps the notifications each agent switched off for
// themselves, where a notification lets them. Both ends are keys, so the table
// is on the erasure's list and in the account's export.
func createNotificationOptOuts(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE notification_opt_outs (
		user_id %[1]s NOT NULL REFERENCES users(id),
		definition_id %[1]s NOT NULL REFERENCES notification_definitions(id),
		PRIMARY KEY (user_id, definition_id)
	)`, foreignKeyID(dialect)))
}

// createNotificationDefinitions keeps the notifications the installation sends:
// the events, the tickets and the recipients in data, a JSON object, beside the
// name.
func createNotificationDefinitions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE notification_definitions (
		%[1]s,
		name VARCHAR(120) NOT NULL UNIQUE,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s,
		data %[4]s NOT NULL
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect), longText(dialect)))
}

// createNotificationMessages keeps what each notification says, a subject and
// a text for each language it speaks. The key on both columns is what finds a
// notification's messages, so it needs no index of its own.
func createNotificationMessages(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE notification_messages (
		%[1]s,
		definition_id %[2]s NOT NULL REFERENCES notification_definitions(id),
		language VARCHAR(16) NOT NULL,
		subject VARCHAR(255) NOT NULL,
		body %[3]s NOT NULL,
		UNIQUE (definition_id, language)
	)`, primaryKey(dialect), foreignKeyID(dialect), longText(dialect)))
}

// createJobRuns keeps what each run of a job did.
func createJobRuns(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE job_runs (
		%[1]s,
		job_id %[2]s NOT NULL REFERENCES jobs(id),
		run_trigger VARCHAR(16) NOT NULL,
		started_at %[3]s NOT NULL,
		finished_at %[3]s NOT NULL,
		tickets INT NOT NULL,
		changed INT NOT NULL,
		failed INT NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createJobRunLines keeps what a run said about a ticket and a step. The ticket
// and the macro are ids without a key: the ticket may be one the run itself
// deleted.
func createJobRunLines(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE job_run_lines (
		%[1]s,
		run_id %[2]s NOT NULL REFERENCES job_runs(id),
		ticket_id INT,
		macro_id INT,
		step INT NOT NULL,
		code VARCHAR(64) NOT NULL DEFAULT '',
		refusal_values VARCHAR(1000) NOT NULL DEFAULT '[]',
		message VARCHAR(1000) NOT NULL DEFAULT '',
		at %[3]s NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createJobs keeps what the automation does by itself: the criteria a ticket
// has to meet, as a JSON object, and when the job last ran, which a time-based
// plan counts from.
func createJobs(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE jobs (
		%[1]s,
		name VARCHAR(120) NOT NULL UNIQUE,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s,
		criteria %[4]s NOT NULL,
		last_run_at %[5]s
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect), longText(dialect), timestamp(dialect)))
}

// createJobMacros keeps the macros a job runs, in the order it runs them; one
// may come twice.
func createJobMacros(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE job_macros (
		%[1]s,
		job_id %[2]s NOT NULL REFERENCES jobs(id),
		macro_id %[2]s NOT NULL REFERENCES macros(id),
		position INT NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect)))
}

// createJobPlans keeps the plans that say when a job runs, each once.
func createJobPlans(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE job_plans (
		job_id %[1]s NOT NULL REFERENCES jobs(id),
		plan_id %[1]s NOT NULL REFERENCES exec_plans(id),
		PRIMARY KEY (job_id, plan_id)
	)`, foreignKeyID(dialect)))
}

// addStateNextState names, for a state that waits to move a ticket on by
// itself, the state it moves it on to - by id, so that renaming either leaves
// it standing, where a map naming both by name would leave the ticket waiting
// for ever after a rename.
func addStateNextState(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE ticket_states ADD COLUMN next_state_id %s REFERENCES ticket_states(id)`,
		foreignKeyID(dialect)))
}

// seedPendingCloseNextState moves the shipped waiting state on to closed. Read
// first and written second, because MySQL refuses an UPDATE that reads the
// table it writes.
func seedPendingCloseNextState(d migration.Datasource, dialect string) error {
	var closed uint
	if err := d.SQL.QueryRow(sqldb.Rebind(dialect, "SELECT id FROM ticket_states WHERE name = ?"), "closed").
		Scan(&closed); err != nil {
		return fmt.Errorf("reading the closed state: %w", err)
	}

	if _, err := d.SQL.Exec(sqldb.Rebind(dialect, "UPDATE ticket_states SET next_state_id = ? WHERE name = ?"),
		closed, "pending-auto-close"); err != nil {
		return fmt.Errorf("moving the shipped waiting state on to closed: %w", err)
	}

	return nil
}

// createUnlockStateTypes keeps the state types a queue's unlock time frees a
// lock in - in the database rather than in the code, so that an installation
// can add to them.
func createUnlockStateTypes(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE unlock_state_types (
		state_type VARCHAR(32) NOT NULL PRIMARY KEY,
		is_system %[1]s NOT NULL DEFAULT %[2]s
	)`, boolean(dialect), falseLiteral(dialect)))
}

// seedUnlockStateTypes ships new and open, marked as the installation's own: a
// lock that could never run out on a ticket somebody is working on would make a
// queue's unlock time mean nothing. Written out rather than taken from the
// model, as every seed is.
func seedUnlockStateTypes(d migration.Datasource, dialect string) error {
	insert := sqldb.Rebind(dialect, "INSERT INTO unlock_state_types (state_type, is_system) VALUES (?, ?)")

	for _, kind := range []string{"new", "open"} {
		if _, err := d.SQL.Exec(insert, kind, true); err != nil {
			return fmt.Errorf("seeding the unlock state type %q: %w", kind, err)
		}
	}

	return nil
}

// createExecPlans keeps when the jobs that name a plan run: the weekdays, times
// or events in parameters, a JSON object, so that the two kinds of plan share
// one table.
func createExecPlans(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE exec_plans (
		%[1]s,
		name VARCHAR(120) NOT NULL UNIQUE,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s,
		type VARCHAR(32) NOT NULL,
		parameters %[4]s NOT NULL
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect), longText(dialect)))
}

// createMacros keeps the named runs of steps the automation takes on a ticket.
func createMacros(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE macros (
		%[1]s,
		name VARCHAR(120) NOT NULL UNIQUE,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect)))
}

// createMacroActions keeps a macro's steps in the order they are taken, each
// with its parameters as a JSON object of the names its type defines.
func createMacroActions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE macro_actions (
		%[1]s,
		macro_id %[2]s NOT NULL REFERENCES macros(id),
		position INT NOT NULL,
		type VARCHAR(64) NOT NULL,
		parameters %[3]s NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), longText(dialect)))
}

// createCalendars keeps when a service is given. An empty zone or place for
// public holidays follows the installation's own.
func createCalendars(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE calendars (
		%[1]s,
		name VARCHAR(255) NOT NULL UNIQUE,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		zone VARCHAR(64) NOT NULL DEFAULT '',
		holiday_place VARCHAR(16) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect)))
}

// createCalendarHours keeps the stretches of a weekday a calendar's service is
// given in, in minutes after midnight in its zone - two for a day with a break.
func createCalendarHours(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE calendar_hours (
		%[1]s,
		calendar_id %[2]s NOT NULL REFERENCES calendars(id),
		weekday INT NOT NULL,
		from_minute INT NOT NULL,
		to_minute INT NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect)))
}

// createCalendarFreeDays keeps the days a calendar's service is not given
// beyond the public holidays, once or every year on that date; a day is
// midnight UTC of the calendar day, as every stored date is.
func createCalendarFreeDays(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE calendar_free_days (
		%[1]s,
		calendar_id %[2]s NOT NULL REFERENCES calendars(id),
		day %[3]s NOT NULL,
		recurring %[4]s NOT NULL DEFAULT %[5]s,
		name VARCHAR(255) NOT NULL DEFAULT ''
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect), boolean(dialect), falseLiteral(dialect)))
}

// addServiceLevelCalendar names the calendar a service level's minutes are
// counted in. Added rather than written into the table, because the calendars
// arrived after it and a key must point at a table that exists; a service
// level without one counts around the clock.
func addServiceLevelCalendar(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE service_levels ADD COLUMN calendar_id %s REFERENCES calendars(id)`,
		foreignKeyID(dialect)))
}

// addServiceLevelValidity says whether a service level is still offered: one
// tickets carry is retired rather than deleted, as every value they carry is.
func addServiceLevelValidity(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE service_levels ADD COLUMN valid %s NOT NULL DEFAULT %s`,
		boolean(dialect), trueLiteral(dialect)))
}

// createRoles keeps the named sets of rights. A role is a row because an
// installation makes its own; what a right means is code, which is why the
// rights themselves are not.
func createRoles(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE roles (
		%s,
		name VARCHAR(64) NOT NULL UNIQUE,
		description VARCHAR(255) NOT NULL DEFAULT '',
		is_system %s NOT NULL DEFAULT %s
	)`, primaryKey(dialect), boolean(dialect), falseLiteral(dialect)))
}

// createRolePermissions keeps which rights each role holds, the pair being the
// key and the one index the table needs.
func createRolePermissions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE role_permissions (
		role_id %s NOT NULL REFERENCES roles(id),
		permission VARCHAR(64) NOT NULL,
		PRIMARY KEY (role_id, permission)
	)`, foreignKeyID(dialect)))
}

// seedRoles inserts the roles an installation starts with, and their rights.
//
// From the model rather than written out: the roles shipped and the roles
// seeded are one list, and the migration that seeds them is the only one there
// has ever been, so there is no applied history for a later change to the model
// to contradict. A role added to the model after a release is a migration of
// its own, written out, at the end of this chain.
func seedRoles(d migration.Datasource, dialect string) error {
	insertRole := sqldb.Rebind(dialect,
		"INSERT INTO roles (name, description, is_system) VALUES (?, ?, ?)")

	grant := sqldb.Rebind(dialect,
		"INSERT INTO role_permissions (role_id, permission) SELECT id, ? FROM roles WHERE name = ?")

	for _, role := range model.DefaultRoles() {
		if _, err := d.SQL.Exec(insertRole, role.Name, role.Description, role.IsSystem); err != nil {
			return fmt.Errorf("seeding role %q: %w", role.Name, err)
		}

		for _, permission := range role.Permissions {
			if _, err := d.SQL.Exec(grant, permission, role.Name); err != nil {
				return fmt.Errorf("granting %q to %q: %w", permission, role.Name, err)
			}
		}
	}

	return nil
}

// createUsers keeps the accounts: the people on the staff side, and the
// customers who were given access to the portal.
//
// The second factor's column is 255 wide although a seed is 32 characters,
// because it is stored encrypted where a key is configured, and the ciphertext
// is a nonce, the seed, a tag and a marker in base64. SQLite does not enforce a
// width and the servers do, so a column cut to the plain value works everywhere
// it is tried and fails only where it matters.
//
// An empty timezone, language and theme mean "follow the installation", "the
// default" and "the time of day". Stored empty rather than resolved, so changing
// the installation's choice moves everybody who never made their own.
//
// dashboard is the order of the account's tiles on the overview, empty for the
// order the screen ships with - on the account rather than in the browser,
// because the arrangement is somebody's, and the phone they work on should show
// the order they chose at their desk. deactivated_at is when an administrator
// took the account out of use and locked_until when that ends by itself, empty
// for until somebody puts it back; deactivated_by_directory says a directory run
// took it out of use because the directory switched it off, which a later run
// may undo, where an administrator's taking it out of use stays.
func createUsers(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE users (
		%[1]s,
		name VARCHAR(255) NOT NULL,
		email VARCHAR(255) NOT NULL UNIQUE,
		role_id %[2]s NOT NULL REFERENCES roles(id),
		password_hash VARCHAR(255) NOT NULL DEFAULT '',
		must_change_password %[3]s NOT NULL DEFAULT %[4]s,
		is_system %[3]s NOT NULL DEFAULT %[4]s,
		totp_secret VARCHAR(255) NOT NULL DEFAULT '',
		totp_enabled %[3]s NOT NULL DEFAULT %[4]s,
		language VARCHAR(8) NOT NULL DEFAULT '',
		theme VARCHAR(8) NOT NULL DEFAULT '',
		timezone VARCHAR(64) NOT NULL DEFAULT '',
		tour_seen %[3]s NOT NULL DEFAULT %[4]s,
		is_external %[3]s NOT NULL DEFAULT %[4]s,
		external_id VARCHAR(128) NOT NULL DEFAULT '',
		dashboard VARCHAR(255) NOT NULL DEFAULT '',
		deactivated_at %[5]s NULL,
		locked_until %[5]s NULL,
		deactivated_by_directory %[3]s NOT NULL DEFAULT %[4]s
	)`, primaryKey(dialect), foreignKeyID(dialect), boolean(dialect), falseLiteral(dialect), timestamp(dialect)))
}

// createUserPictures keeps the picture each account chose to be shown by: one at
// most, so the account is the key. image is the PNG data URI the interface
// draws, the copy scaled to fit 192 pixels; source the picture its part was cut
// from, written out again no larger than 1,024 pixels so that a camera's notes
// are not kept with it, and so that another part can be chosen later as another
// part of a logo can; crop the part the copy shows, written as a logo's part is,
// empty for the whole. In a table of its own rather than on users, because every
// request reads the account it comes from and a picture on the row would be read
// with it.
func createUserPictures(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE user_pictures (
		user_id %[1]s PRIMARY KEY REFERENCES users(id),
		image %[2]s NOT NULL,
		source %[2]s NULL,
		crop VARCHAR(64) NOT NULL DEFAULT '',
		updated_at %[3]s NOT NULL
	)`, foreignKeyID(dialect), longText(dialect), timestamp(dialect)))
}

// createSessions keeps who is signed in. The token's hash is the primary key:
// lookups happen on every request, by that and nothing else.
//
// last_seen_at is what an idle timeout measures against, and api_token_id the
// personal token a session was exchanged for, so that taking the token back
// ends the session with it. That one is no foreign key: a session goes with its
// token rather than holding it, and the erasure deletes an account's tokens
// before its sessions.
func createSessions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE sessions (
		token_hash VARCHAR(64) PRIMARY KEY,
		user_id %[1]s NOT NULL REFERENCES users(id),
		created_at %[2]s NOT NULL,
		expires_at %[2]s NOT NULL,
		last_seen_at %[2]s,
		api_token_id %[1]s
	)`, foreignKeyID(dialect), timestamp(dialect)))
}

// createAPITokens keeps the personal tokens used for API access.
//
// A token stores only a hash, plus a short readable prefix so its owner can
// tell their tokens apart in a list without the secret being present.
func createAPITokens(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE api_tokens (
		%[1]s,
		user_id %[2]s NOT NULL REFERENCES users(id),
		name VARCHAR(120) NOT NULL,
		token_hash VARCHAR(64) NOT NULL UNIQUE,
		prefix VARCHAR(32) NOT NULL,
		created_at %[3]s NOT NULL,
		expires_at %[3]s,
		last_used_at %[3]s
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createPasskeys stores the WebAuthn credentials users register for signing in.
//
// Nothing here is worth stealing: a passkey's private half never leaves the
// device, so what is kept is the public key and the counters needed to verify a
// signature.
//
// credential_id is unique across the installation because it is what a sign-in
// arrives with: the browser sends the credential, and the credential names its
// owner. That is what allows signing in without typing a username.
func createPasskeys(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE passkeys (
		%[1]s,
		user_id %[2]s NOT NULL REFERENCES users(id),
		name VARCHAR(120) NOT NULL,
		credential_id %[3]s NOT NULL UNIQUE,
		public_key %[4]s NOT NULL,
		attestation_type VARCHAR(32) NOT NULL DEFAULT '',
		transports VARCHAR(120) NOT NULL DEFAULT '',
		sign_count BIGINT NOT NULL DEFAULT 0,
		backup_eligible %[5]s NOT NULL DEFAULT %[6]s,
		backed_up %[5]s NOT NULL DEFAULT %[6]s,
		created_at %[7]s NOT NULL,
		last_used_at %[7]s
	)`, primaryKey(dialect), foreignKeyID(dialect), credentialID(dialect), blob(dialect),
		boolean(dialect), falseLiteral(dialect), timestamp(dialect)))
}

// createOpenIDIdentities keeps which account each identity at a sign-in provider
// is linked to: the provider's issuer and the subject it gives that person.
//
// One identity an account, and one account an identity - both unique, so the
// table's two lookups have their indexes from the constraints. The issuer is
// bounded at 255 like the subject the specification bounds, so that the pair
// stays inside MySQL's index key length in four-byte characters.
func createOpenIDIdentities(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE openid_identities (
		%s,
		user_id %s NOT NULL UNIQUE REFERENCES users(id),
		issuer VARCHAR(255) NOT NULL,
		subject VARCHAR(255) NOT NULL,
		created_at %s NOT NULL,
		UNIQUE (issuer, subject)
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createPushSubscriptions keeps the browsers each person asked for notifications
// to be pushed to: the push service's address, the two keys a message is
// encrypted for, and the address the browser reached the installation at.
//
// The endpoint is unique, because a browser's push channel is one subscription
// and is what one is replaced and forgotten by. It is bounded at 700 so that
// MySQL can index it in four-byte characters, which a push service's address -
// some two hundred and fifty characters - comes nowhere near. Not unique per
// person: somebody with two browsers has two.
func createPushSubscriptions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE push_subscriptions (
		%s,
		user_id %s NOT NULL REFERENCES users(id),
		endpoint VARCHAR(700) NOT NULL UNIQUE,
		p256dh VARCHAR(100) NOT NULL,
		auth VARCHAR(50) NOT NULL,
		origin VARCHAR(255) NOT NULL,
		created_at %s NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createSettings adds the key/value table behind the administration screen.
//
// The database connection itself is deliberately *not* stored here - it would
// live in the very database it configures - and goes to a file instead.
//
// The value is the long kind of text. An uploaded logo is kept here whole, as a
// data URI of a few hundred kilobytes, and MySQL's TEXT ends at 64 of them.
func createSettings(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE settings (
		key_name VARCHAR(64) PRIMARY KEY,
		value %s NOT NULL,
		updated_at %s NOT NULL
	)`, longText(dialect), timestamp(dialect)))
}

// createAdminEvents keeps who changed how the installation is run, and when:
// accounts, roles, settings, queues, a restart.
//
// The actor and the target are ids without a foreign key, on purpose. A key would
// put the table on the erasure's list, and erasing an account would then erase the
// record of what that account did to everybody else's - the one thing a log of
// administration exists to keep. An id is never handed out twice, so once its
// account is gone it names nobody, and the names are read when the log is shown.
func createAdminEvents(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE admin_events (
		%[1]s,
		at %[2]s NOT NULL,
		actor_id %[3]s NOT NULL,
		action VARCHAR(64) NOT NULL,
		target_id %[3]s,
		detail VARCHAR(255) NOT NULL DEFAULT ''
	)`, primaryKey(dialect), timestamp(dialect), foreignKeyID(dialect)))
}

// createDirectoryRuns keeps a row for every directory run that changed
// something: when, whether somebody confirmed it against a preview, how many
// accounts it removed or added, and how many tickets were left without an owner
// by the removals.
//
// Nothing about whom, and that is the point rather than an omission. The people
// a run removed are the people the erasure exists to erase, so a table naming
// them would keep exactly what the deletion was for; the log names them, for as
// long as the log lasts.
//
// No key to users: the rows outlive the accounts they counted.
func createDirectoryRuns(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE directory_runs (
		%s,
		ran_at %s NOT NULL,
		confirmed %s NOT NULL,
		deleted INT NOT NULL,
		tickets_released INT NOT NULL,
		created INT NOT NULL
	)`, primaryKey(dialect), timestamp(dialect), boolean(dialect)))
}

// createTicketStates keeps the states a ticket can be in. A state is a row
// because an installation names its own - waiting for the customer is a pending
// state as much as the shipped one is - and what a state does is its type, which
// is code (model.StateType): a type the code did not know would be a word with
// no behaviour behind it.
//
// valid says whether the state is offered for a ticket from now on; one that is
// not stays on the tickets already in it. is_system marks a state the code moves
// tickets into by itself, which is neither renamed, retyped, made invalid nor
// deleted.
func createTicketStates(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE ticket_states (
		%[1]s,
		name VARCHAR(120) NOT NULL UNIQUE,
		state_type VARCHAR(32) NOT NULL,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s,
		is_system %[2]s NOT NULL DEFAULT %[4]s
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect), falseLiteral(dialect)))
}

// seedTicketStates gives a new installation the states QubitDesk ships, named by
// identifiers the interface translates, and with no description: one stored in
// English would be shown in English to every reader, and the type says what each
// is for. Four are the code's own - a ticket
// starts new, an answer from its customer opens it again, a pending close ends
// closed, a merge leaves it merged - and are marked is_system; the other three
// are an installation's to rename, retire or delete.
//
// Written out rather than taken from the model: a finished migration says what
// it did, and must not change with a constant that is allowed to.
func seedTicketStates(d migration.Datasource, dialect string) error {
	insert := sqldb.Rebind(dialect,
		"INSERT INTO ticket_states (name, state_type, is_system) VALUES (?, ?, ?)")

	for _, state := range []struct {
		name, kind string
		system     bool
	}{
		{"new", "new", true},
		{"open", "open", true},
		{"pending-reminder", "pending-reminder", false},
		{"pending-auto-close", "pending-auto", false},
		{"closed", "closed", true},
		{"removed", "removed", false},
		{"merged", "merged", true},
	} {
		if _, err := d.SQL.Exec(insert, state.name, state.kind, state.system); err != nil {
			return fmt.Errorf("seeding the ticket state %q: %w", state.name, err)
		}
	}

	return nil
}

// createTicketPriorities keeps how urgent a ticket can be. level orders them,
// the most urgent first, because a name an installation gives says nothing
// about where it belongs. valid and is_system mean what they mean for a state.
func createTicketPriorities(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE ticket_priorities (
		%[1]s,
		name VARCHAR(120) NOT NULL UNIQUE,
		level INT NOT NULL,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s,
		is_system %[2]s NOT NULL DEFAULT %[4]s
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect), falseLiteral(dialect)))
}

// seedTicketPriorities gives a new installation QubitDesk's five priorities,
// named as a help desk names them, with their rank in front: 1 very high to 5
// very low. 3 normal is what a ticket starts with when nobody says otherwise,
// so it is the code's own and marked is_system; the others are the
// installation's.
func seedTicketPriorities(d migration.Datasource, dialect string) error {
	insert := sqldb.Rebind(dialect,
		"INSERT INTO ticket_priorities (name, level, is_system) VALUES (?, ?, ?)")

	for level, name := range []string{"1-very-high", "2-high", "3-normal", "4-low", "5-very-low"} {
		if _, err := d.SQL.Exec(insert, name, level+1, name == model.PriorityNormal); err != nil {
			return fmt.Errorf("seeding the ticket priority %q: %w", name, err)
		}
	}

	return nil
}

// createServiceLevels keeps what a ticket is owed: how long until the first
// answer, how long between answers, how long until it is solved - each in
// minutes of the installation's service hours, and zero where that promise is
// not made.
//
// Before the queues, which name the one their tickets start with.
func createServiceLevels(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE service_levels (
		%s,
		name VARCHAR(255) NOT NULL UNIQUE,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		first_response_minutes INT NOT NULL DEFAULT 0,
		update_minutes INT NOT NULL DEFAULT 0,
		solution_minutes INT NOT NULL DEFAULT 0
	)`, primaryKey(dialect)))
}

// createQueues keeps where tickets are sorted to, and what a queue decides for
// the tickets in it: the address its answers are sent from, the signature under
// them, what a new ticket's sender is told, the service level a ticket starts
// with, what an answer to a closed ticket does, and after how many minutes
// without its owner doing anything a ticket is free for somebody else again.
//
// parent_id puts a queue under another; the tree is for finding a queue, and a
// queue's access is its own rather than its parent's. valid says whether a
// ticket may still be moved into it.
//
// email is unique where it is given and NULL where it is not, because every
// database counts two empty strings as one value: a message written to the
// address is sorted into the queue, and two queues with one address would
// leave it two homes.
//
// The two texts have no default because MySQL allows none on a text column;
// they are written with every row, empty where there is nothing to say.
func createQueues(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE queues (
		%[1]s,
		name VARCHAR(255) NOT NULL UNIQUE,
		parent_id %[3]s REFERENCES queues(id),
		description VARCHAR(2000) NOT NULL DEFAULT '',
		email VARCHAR(255) UNIQUE,
		signature %[2]s NOT NULL,
		auto_reply %[2]s NOT NULL,
		service_level_id %[3]s REFERENCES service_levels(id),
		follow_up VARCHAR(16) NOT NULL,
		unlock_minutes INT NOT NULL DEFAULT 0,
		portal %[4]s NOT NULL DEFAULT %[6]s,
		valid %[4]s NOT NULL DEFAULT %[5]s
	)`, primaryKey(dialect), longText(dialect), foreignKeyID(dialect), boolean(dialect), trueLiteral(dialect),
		falseLiteral(dialect)))
}

// createQueueRoles keeps which role reaches which queue, and how far: to read
// its tickets, or to work in it. A role with no row for a queue does not reach
// it at all - the queue's tickets are not there for it.
func createQueueRoles(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE queue_roles (
		queue_id %[1]s NOT NULL REFERENCES queues(id),
		role_id %[1]s NOT NULL REFERENCES roles(id),
		access VARCHAR(8) NOT NULL,
		PRIMARY KEY (queue_id, role_id)
	)`, foreignKeyID(dialect)))
}

// createTicketTypes keeps the kinds of ticket an installation tells apart. Rows
// rather than constants, because nothing here behaves differently by type: a
// type is a word to filter and count by, and which words is the installation's
// to say. valid and is_system mean what they mean for a state.
func createTicketTypes(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE ticket_types (
		%[1]s,
		name VARCHAR(120) NOT NULL UNIQUE,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s,
		is_system %[2]s NOT NULL DEFAULT %[4]s
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect), falseLiteral(dialect)))
}

// seedTheFirstQueue gives a new installation one queue its agents can work in,
// so that the first ticket has somewhere to go before anybody has set anything
// up. An answer to a closed ticket opens it again, which is what somebody
// answering expects, and customers open their tickets in it from the portal.
//
// The names are written out rather than taken from the model: a finished
// migration says what it did, and must not change with a constant that is
// allowed to.
func seedTheFirstQueue(d migration.Datasource, dialect string) error {
	insertQueue := sqldb.Rebind(dialect,
		"INSERT INTO queues (name, description, signature, auto_reply, follow_up, portal) VALUES (?, ?, ?, ?, ?, ?)")

	if _, err := d.SQL.Exec(insertQueue, "Service Desk",
		"Where tickets arrive until an installation sorts them further", "", "", "reopen", true); err != nil {
		return fmt.Errorf("seeding the first queue: %w", err)
	}

	grant := sqldb.Rebind(dialect,
		"INSERT INTO queue_roles (queue_id, role_id, access) "+
			"SELECT q.id, r.id, ? FROM queues q, roles r WHERE q.name = ? AND r.name = ?")

	if _, err := d.SQL.Exec(grant, "write", "Service Desk", "agent"); err != nil {
		return fmt.Errorf("letting agents work in the first queue: %w", err)
	}

	return nil
}

// seedTicketTypes gives a new installation QubitDesk's three types. unclassified is
// what a ticket is when nobody has said what it is, so it is the code's own and
// marked is_system; the other two are the installation's to rename, retire or
// delete.
func seedTicketTypes(d migration.Datasource, dialect string) error {
	insert := sqldb.Rebind(dialect, "INSERT INTO ticket_types (name, is_system) VALUES (?, ?)")

	for _, name := range []string{"unclassified", "incident", "service-request"} {
		if _, err := d.SQL.Exec(insert, name, name == "unclassified"); err != nil {
			return fmt.Errorf("seeding the ticket type %q: %w", name, err)
		}
	}

	return nil
}

// createUserQueues keeps the queues each agent asked to be told about: a new
// ticket in one of them is news for that agent, and one in a queue they merely
// reach is not. Both ends are keys, so the table is on the erasure's list.
func createUserQueues(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE user_queues (
		user_id %[1]s NOT NULL REFERENCES users(id),
		queue_id %[1]s NOT NULL REFERENCES queues(id),
		PRIMARY KEY (user_id, queue_id)
	)`, foreignKeyID(dialect)))
}

// createOrganisations keeps the companies tickets come from. The name is not
// unique: two customers may well be called the same, and the number an
// installation gives each - its customer number - is what tells them apart.
// That number is unique and may be absent, which is why it is nullable rather
// than empty: every database counts two empty strings as the same value where
// it counts two NULLs as different.
//
// valid says whether the organisation is offered for a ticket or a contact from
// now on; one that is not keeps the tickets and contacts it has.
func createOrganisations(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE organisations (
		%[1]s,
		name VARCHAR(255) NOT NULL,
		number VARCHAR(64) UNIQUE,
		address VARCHAR(1000) NOT NULL DEFAULT '',
		url VARCHAR(255) NOT NULL DEFAULT '',
		note VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s,
		created_at %[4]s NOT NULL
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect), timestamp(dialect)))
}

// createContacts keeps the people tickets come from.
//
// The address is unique and may be absent, which is why it is nullable rather
// than empty: an arriving message finds its sender by it, so no two contacts
// may share one, and every database counts two empty strings as the same value
// where it counts two NULLs as different.
//
// user_id is the account a contact signs in to the portal with, absent for the
// many who never do. Unique, because the portal shows an account its contact's
// tickets, and an account that were two contacts would have no answer to whose.
//
// valid means what it means for an organisation.
func createContacts(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE contacts (
		%[1]s,
		organisation_id %[2]s REFERENCES organisations(id),
		name VARCHAR(255) NOT NULL,
		email VARCHAR(255) UNIQUE,
		phone VARCHAR(64) NOT NULL DEFAULT '',
		note VARCHAR(2000) NOT NULL DEFAULT '',
		user_id %[2]s UNIQUE REFERENCES users(id),
		sees_organisation %[3]s NOT NULL DEFAULT %[4]s,
		valid %[3]s NOT NULL DEFAULT %[6]s,
		created_at %[5]s NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), boolean(dialect), falseLiteral(dialect), timestamp(dialect),
		trueLiteral(dialect)))
}

// createTickets keeps the tickets.
//
// The number is unique and absent for the moment between a ticket's row being
// written and its number being worked out from the id that row was given - both
// inside one transaction, so nobody ever reads a ticket without one.
//
// owner_id and responsible_id are keys to accounts and still not erased with
// one: a ticket outlives the agent who owned it, and the erasure takes the
// agent's name off it rather than the ticket away. created_by is an id without a
// key for the reason the administration log's are - it says who opened a ticket
// for as long as that account exists, and names nobody afterwards.
//
// merged_into is the ticket this one was folded into, without a key: a ticket
// pointing at itself or at one deleted since is a question for the code that
// reads it, not a reason to refuse a deletion.
func createTickets(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE tickets (
		%[1]s,
		number VARCHAR(32) UNIQUE,
		title VARCHAR(255) NOT NULL,
		queue_id %[2]s NOT NULL REFERENCES queues(id),
		state_id %[2]s NOT NULL REFERENCES ticket_states(id),
		priority_id %[2]s NOT NULL REFERENCES ticket_priorities(id),
		type_id %[2]s NOT NULL REFERENCES ticket_types(id),
		owner_id %[2]s REFERENCES users(id),
		responsible_id %[2]s REFERENCES users(id),
		locked %[3]s NOT NULL DEFAULT %[4]s,
		locked_at %[5]s,
		contact_id %[2]s REFERENCES contacts(id),
		organisation_id %[2]s REFERENCES organisations(id),
		service_level_id %[2]s REFERENCES service_levels(id),
		channel VARCHAR(16) NOT NULL,
		created_by %[2]s,
		created_at %[5]s NOT NULL,
		updated_at %[5]s NOT NULL,
		closed_at %[5]s,
		pending_until %[5]s,
		first_response_due %[5]s,
		first_response_at %[5]s,
		update_due %[5]s,
		solution_due %[5]s,
		merged_into %[2]s
	)`, primaryKey(dialect), foreignKeyID(dialect), boolean(dialect), falseLiteral(dialect), timestamp(dialect)))
}

// createArticles keeps what is written in a ticket: an answer, a note, a call,
// a message that arrived.
//
// author_id and contact_id are ids without a key, like a ticket's created_by: an
// article outlives whoever wrote it, and is then signed by nobody.
//
// message_id and in_reply_to are a message's own, kept so that an answer
// arriving weeks later finds the ticket it answers, and so that the same
// message fetched twice is not written twice.
func createArticles(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE articles (
		%[1]s,
		ticket_id %[2]s NOT NULL REFERENCES tickets(id),
		sender VARCHAR(16) NOT NULL,
		channel VARCHAR(16) NOT NULL,
		customer_visible %[3]s NOT NULL,
		subject VARCHAR(255) NOT NULL DEFAULT '',
		body %[4]s NOT NULL,
		from_address VARCHAR(500) NOT NULL DEFAULT '',
		to_addresses VARCHAR(2000) NOT NULL DEFAULT '',
		cc_addresses VARCHAR(2000) NOT NULL DEFAULT '',
		message_id VARCHAR(255) NOT NULL DEFAULT '',
		in_reply_to VARCHAR(255) NOT NULL DEFAULT '',
		author_id %[2]s,
		contact_id %[2]s,
		created_at %[5]s NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), boolean(dialect), longText(dialect), timestamp(dialect)))
}

// createAttachments keeps the files that came with an article, in the database
// rather than beside it: the installation is one binary and one database, and a
// directory of uploads would be a third thing to back up, move and lose.
func createAttachments(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE attachments (
		%s,
		article_id %s NOT NULL REFERENCES articles(id),
		filename VARCHAR(255) NOT NULL,
		content_type VARCHAR(255) NOT NULL,
		size INT NOT NULL,
		content %s NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), largeBlob(dialect)))
}

// createTimeAccounting keeps the time worked on tickets, a line each time
// somebody notes some, with the article it was noted with where there was one -
// so a ticket's total is a sum rather than a figure anybody keeps and could get
// wrong.
//
// created_by is an id without a key, like an article's author: the time stays
// the organisation's record after the account that noted it is gone.
func createTimeAccounting(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE time_accounting (
		%[1]s,
		ticket_id %[2]s NOT NULL REFERENCES tickets(id),
		article_id %[2]s REFERENCES articles(id),
		minutes INT NOT NULL,
		created_by %[2]s,
		created_at %[3]s NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createTicketHistory keeps what happened to a ticket, a line at a time: who
// did it, what changed, from what to what. The actor is an id without a key,
// for the reason an article's author is.
func createTicketHistory(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE ticket_history (
		%[1]s,
		ticket_id %[2]s NOT NULL REFERENCES tickets(id),
		at %[3]s NOT NULL,
		actor_kind VARCHAR(16) NOT NULL,
		actor_id %[2]s,
		event VARCHAR(32) NOT NULL,
		old_value VARCHAR(255) NOT NULL DEFAULT '',
		new_value VARCHAR(255) NOT NULL DEFAULT ''
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createLinks keeps the links between records: each end by its kind and id, so
// that a ticket, a configuration item, a change and the kinds still to come are
// joined through one table and shown by one part of the screen. No key can
// follow an end named that way, so a record's repository deletes its links in
// the transaction that deletes the record. A link is found from its source
// through the unique index and from its target through an index of its own.
// created_by is an id without a key, read as a name when shown, as an article's
// author is.
func createLinks(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE links (
		%[1]s,
		source_object VARCHAR(20) NOT NULL,
		source_id INT NOT NULL,
		target_object VARCHAR(20) NOT NULL,
		target_id INT NOT NULL,
		type VARCHAR(40) NOT NULL,
		created_at %[2]s NOT NULL,
		created_by INT NOT NULL DEFAULT 0,
		UNIQUE (source_object, source_id, target_object, target_id)
	)`, primaryKey(dialect), timestamp(dialect)))
}

// createTicketWatchers keeps who asked to be told about a ticket that is not
// theirs. Erased with the account: a watch is the person's own choice, and
// means nothing without them.
func createTicketWatchers(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE ticket_watchers (
		ticket_id %[1]s NOT NULL REFERENCES tickets(id),
		user_id %[1]s NOT NULL REFERENCES users(id),
		PRIMARY KEY (ticket_id, user_id)
	)`, foreignKeyID(dialect)))
}

// createNotifications keeps what each agent was told about a ticket, in the
// words the notification had for them then, and whether they have read it.
// definition_id names the notification that told them and has no key: what was
// told stays told when the notification is changed or deleted. sent says whether
// it has left for the browsers and the address that asked for it, so that the
// job which sends them sends each once.
func createNotifications(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE notifications (
		%[1]s,
		user_id %[2]s NOT NULL REFERENCES users(id),
		ticket_id %[2]s NOT NULL REFERENCES tickets(id),
		definition_id INT NOT NULL,
		subject VARCHAR(255) NOT NULL,
		body %[6]s NOT NULL,
		created_at %[3]s NOT NULL,
		read_at %[3]s,
		sent %[4]s NOT NULL DEFAULT %[5]s
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect), boolean(dialect), falseLiteral(dialect),
		longText(dialect)))
}

// createResponseTemplates keeps the answers written once and sent often: a
// subject and a text, offered in the queue named or, without one, in every
// queue, while valid.
func createResponseTemplates(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE response_templates (
		%[1]s,
		name VARCHAR(255) NOT NULL UNIQUE,
		subject VARCHAR(255) NOT NULL DEFAULT '',
		body %[2]s NOT NULL,
		queue_id %[3]s REFERENCES queues(id),
		valid %[4]s NOT NULL DEFAULT %[5]s
	)`, primaryKey(dialect), longText(dialect), foreignKeyID(dialect), boolean(dialect), trueLiteral(dialect)))
}

// createMailAccounts keeps the mailboxes tickets arrive through: where each is,
// how it is signed in to, and the queue what arrives in it goes to. The
// password is stored encrypted where a key is configured, which is why its
// column is wider than any password.
//
// last_error is what the last fetch failed on, empty after one that worked - a
// mailbox that stopped being read looks exactly like one nobody writes to,
// unless something says so.
func createMailAccounts(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE mail_accounts (
		%[1]s,
		name VARCHAR(255) NOT NULL UNIQUE,
		host VARCHAR(255) NOT NULL,
		port INT NOT NULL,
		username VARCHAR(255) NOT NULL,
		password VARCHAR(1000) NOT NULL DEFAULT '',
		security VARCHAR(16) NOT NULL,
		folder VARCHAR(255) NOT NULL,
		queue_id %[2]s NOT NULL REFERENCES queues(id),
		active %[3]s NOT NULL DEFAULT %[4]s,
		last_fetch_at %[5]s,
		last_error VARCHAR(500) NOT NULL DEFAULT ''
	)`, primaryKey(dialect), foreignKeyID(dialect), boolean(dialect), trueLiteral(dialect), timestamp(dialect)))
}

// createMailOutbox keeps the articles written to go out by mail until the server
// has taken them: whom else they go to - the blind copies, which no header
// carries - and how far their sending has come. A message is put together from
// its article when it is sent, so that a file it carries is kept once; one the
// server refused for good keeps the reason, for somebody to read on the article.
//
// next_attempt_at is when the server is tried next, NULL once it took the
// message or refused it for good, which is what the minute's sending looks for.
// article_id is unique: an article goes out once.
func createMailOutbox(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE mail_outbox (
		%[1]s,
		article_id %[2]s NOT NULL UNIQUE REFERENCES articles(id),
		bcc_addresses VARCHAR(2000) NOT NULL DEFAULT '',
		attempts INT NOT NULL DEFAULT 0,
		next_attempt_at %[3]s,
		last_error VARCHAR(500) NOT NULL DEFAULT '',
		sent_at %[3]s,
		created_at %[3]s NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createNotificationMails keeps the notifications going out by mail until the
// server has taken them, as the outbox keeps the answers: the address each goes
// to, written with the notification, and how far its sending has come. The
// message is put together from the notification when it is sent.
// notification_id is unique: a notification goes out by mail once.
func createNotificationMails(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE notification_mails (
		%[1]s,
		notification_id %[2]s NOT NULL UNIQUE REFERENCES notifications(id),
		to_address VARCHAR(255) NOT NULL,
		attempts INT NOT NULL DEFAULT 0,
		next_attempt_at %[3]s,
		last_error VARCHAR(500) NOT NULL DEFAULT '',
		sent_at %[3]s,
		created_at %[3]s NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createOrganisationDomains keeps the mail domains each organisation is
// recognised by. A domain is unique across them, because two organisations
// naming one would claim the same people; the key is the pair, so an
// organisation's own are read by its index.
func createOrganisationDomains(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE organisation_domains (
		organisation_id %s NOT NULL REFERENCES organisations(id),
		domain VARCHAR(255) NOT NULL UNIQUE,
		PRIMARY KEY (organisation_id, domain)
	)`, foreignKeyID(dialect)))
}

// createMailFilters keeps the mail filters: each one's name, which orders the
// run, whether it ends the run, and in data what it tests and what it gives a
// message - kept together because they are one rule and always read whole.
func createMailFilters(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE mail_filters (
		%[1]s,
		name VARCHAR(120) NOT NULL UNIQUE,
		comment VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[2]s NOT NULL DEFAULT %[3]s,
		stop_after_match %[2]s NOT NULL DEFAULT %[4]s,
		data %[5]s NOT NULL
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect), falseLiteral(dialect), longText(dialect)))
}

// createMailOAuthProfiles keeps how the installation signs in to a mail
// provider through OAuth 2: the provider's addresses, the application it is
// registered as, what it asks for, and the refresh token a sign-in at the
// provider left. The client secret and the refresh token are stored sealed,
// which makes them longer than they were typed or given - a refresh token from
// some providers runs past a thousand characters before it is sealed.
func createMailOAuthProfiles(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE mail_oauth_profiles (
		%[1]s,
		name VARCHAR(120) NOT NULL UNIQUE,
		auth_url VARCHAR(500) NOT NULL,
		token_url VARCHAR(500) NOT NULL,
		client_id VARCHAR(255) NOT NULL,
		client_secret VARCHAR(1000) NOT NULL DEFAULT '',
		scope VARCHAR(1000) NOT NULL DEFAULT '',
		pkce %[2]s NOT NULL DEFAULT %[3]s,
		valid %[2]s NOT NULL DEFAULT %[3]s,
		refresh_token VARCHAR(4000) NOT NULL DEFAULT '',
		authorized_at %[4]s
	)`, primaryKey(dialect), boolean(dialect), trueLiteral(dialect), timestamp(dialect)))
}

// addMailAccountProfile names the sign-in profile a mailbox is signed in to
// through instead of its password. Added rather than written into the table,
// because the profiles arrived after it and a key must point at a table that
// exists; a mailbox without one signs in with its password.
func addMailAccountProfile(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE mail_accounts ADD COLUMN oauth_profile_id %s REFERENCES mail_oauth_profiles(id)`,
		foreignKeyID(dialect)))
}

// addTicketRemindedAt keeps when a ticket waiting in a pending-reminder state was
// last reminded of, so that the minute's housekeeping reminds once when its
// moment comes and once a day after, rather than every minute.
func addTicketRemindedAt(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE tickets ADD COLUMN reminded_at %s`, timestamp(dialect)))
}

// addServiceLevelWarnPercent keeps how much of a promise's time has passed
// when a service level warns that it is about to run out; nought, which every
// level already there starts with, warns of nothing.
func addServiceLevelWarnPercent(d migration.Datasource) error {
	return exec(d, `ALTER TABLE service_levels ADD COLUMN warn_percent INT NOT NULL DEFAULT 0`)
}

// addNotificationOptOutMailOnly tells an agent's choice to take a notification
// on the screen and not by mail from switching it off whole, which every choice
// made before was.
func addNotificationOptOutMailOnly(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE notification_opt_outs ADD COLUMN mail_only %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// createDashboardWidgets keeps the widgets agents put on their overview, each
// showing what a saved search finds as a list, a count or a chart. A widget
// belongs to its account and goes with it; its search may be another
// account's, shared, and goes with that search - which is why the erasure and
// a search's deletion take the widgets naming it first. rows_shown and
// breakdown are named so because rows and by are words SQL keeps for itself.
func createDashboardWidgets(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE dashboard_widgets (
		%[1]s,
		user_id %[2]s NOT NULL REFERENCES users(id),
		search_id %[2]s NOT NULL REFERENCES ticket_searches(id),
		kind VARCHAR(16) NOT NULL,
		title VARCHAR(120) NOT NULL DEFAULT '',
		rows_shown INT NOT NULL DEFAULT 10,
		breakdown VARCHAR(16) NOT NULL DEFAULT '',
		refresh_seconds INT NOT NULL DEFAULT 0,
		position INT NOT NULL DEFAULT 0
	)`, primaryKey(dialect), foreignKeyID(dialect)))
}

// createDynamicFields keeps the fields an installation adds to a kind of
// record. name is the field's identifier, unique and never changed; options
// is the JSON list a selection offers, written with every row because MySQL
// keeps no default on a text column.
func createDynamicFields(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE dynamic_fields (
		%[1]s,
		name VARCHAR(64) NOT NULL UNIQUE,
		label VARCHAR(255) NOT NULL,
		object VARCHAR(16) NOT NULL,
		field_type VARCHAR(16) NOT NULL,
		options %[2]s NOT NULL,
		max_length INT NOT NULL DEFAULT 0,
		customer %[3]s NOT NULL DEFAULT %[4]s,
		valid %[3]s NOT NULL DEFAULT %[5]s,
		position INT NOT NULL DEFAULT 0
	)`, primaryKey(dialect), longText(dialect), boolean(dialect), falseLiteral(dialect), trueLiteral(dialect)))
}

// createDynamicFieldValues keeps the values of the dynamic fields, one row
// for each value - a selection of several has several - in the order they
// were given. object_id names the record by the id it has among its kind,
// which the field's object says; it has no key for that reason, and a
// record's own repository deletes its values in the transaction that deletes
// the record, as it deletes its links.
func createDynamicFieldValues(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE dynamic_field_values (
		%[1]s,
		field_id %[2]s NOT NULL REFERENCES dynamic_fields(id),
		object_id %[2]s NOT NULL,
		position INT NOT NULL DEFAULT 0,
		value VARCHAR(4000) NOT NULL
	)`, primaryKey(dialect), foreignKeyID(dialect)))
}

// indexDynamicFieldValues finds a record's values without reading every
// value there is.
func indexDynamicFieldValues(d migration.Datasource) error {
	return exec(d, `CREATE INDEX dynamic_field_values_object ON dynamic_field_values (object_id, field_id)`)
}

// createRoleDashboardWidgets keeps the dashboard each role starts its agents
// with: widgets as an agent's are, held by a role. A role's widget shows a
// search shared with every agent, and goes with that search, with its role,
// and with the account that keeps the search when that account is erased.
func createRoleDashboardWidgets(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE role_dashboard_widgets (
		%[1]s,
		role_id %[2]s NOT NULL REFERENCES roles(id),
		search_id %[2]s NOT NULL REFERENCES ticket_searches(id),
		kind VARCHAR(16) NOT NULL,
		title VARCHAR(120) NOT NULL DEFAULT '',
		rows_shown INT NOT NULL DEFAULT 10,
		breakdown VARCHAR(16) NOT NULL DEFAULT '',
		refresh_seconds INT NOT NULL DEFAULT 0,
		position INT NOT NULL DEFAULT 0
	)`, primaryKey(dialect), foreignKeyID(dialect)))
}

// addTicketSearchShared says whether a saved search is offered to every agent;
// a search kept before is the agent's alone, as it was.
func addTicketSearchShared(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE ticket_searches ADD COLUMN shared %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// createSystemAddresses keeps the installation's own mail addresses: what a
// queue's answers go out from, under the name beside it, and the queue a
// message written to one opens a ticket in. address is unique and kept in
// lower case.
//
// queue_id has no key: queues points at this table to say which address a
// queue sends from, and a key both ways would leave a restore no order to
// write the two tables in. A queue an address takes mail into is refused its
// deletion instead (queueHasSystemAddresses).
func createSystemAddresses(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE system_addresses (
		%[1]s,
		address VARCHAR(255) NOT NULL UNIQUE,
		display_name VARCHAR(255) NOT NULL DEFAULT '',
		queue_id %[2]s,
		comment VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[3]s NOT NULL DEFAULT %[4]s
	)`, primaryKey(dialect), foreignKeyID(dialect), boolean(dialect), trueLiteral(dialect)))
}

// addQueueSystemAddress names the system address a queue's answers go out
// from; none sends from the outgoing server's own address.
func addQueueSystemAddress(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE queues ADD COLUMN system_address_id %s REFERENCES system_addresses(id)`,
		foreignKeyID(dialect)))
}

// moveQueueAddresses makes every address a queue had of its own a system
// address under the queue's name, taking mail into that queue and sent from by
// it - which is what the address did - and empties the column the queue kept
// it in, which nothing reads any more. The addresses were unique among the
// queues, so no two become one; each is offered, as the column's default says.
func moveQueueAddresses(d migration.Datasource) error {
	statements := []string{
		`INSERT INTO system_addresses (address, display_name, queue_id, comment)
			SELECT LOWER(email), name, id, '' FROM queues WHERE email IS NOT NULL AND email <> ''`,
		`UPDATE queues SET system_address_id = (
			SELECT system_addresses.id FROM system_addresses WHERE system_addresses.address = LOWER(queues.email)
		) WHERE email IS NOT NULL AND email <> ''`,
		`UPDATE queues SET email = NULL`,
	}

	for _, statement := range statements {
		if err := exec(d, statement); err != nil {
			return err
		}
	}

	return nil
}

// addTicketEscalations keeps which of its service level's warnings and
// overruns the agents around a ticket were told of, and for which moment, so
// that the minute's housekeeping tells each once for every moment a promise
// falls due. A short text, read and written whole by the housekeeping alone.
func addTicketEscalations(d migration.Datasource) error {
	return exec(d, `ALTER TABLE tickets ADD COLUMN escalations TEXT`)
}

// addQueueFollowUpRejection keeps what the sender of an answer to a finished
// ticket is told where the queue takes no answer to it. A VARCHAR with a
// default rather than a text column: the column comes to queues that are there
// already, PostgreSQL refuses NOT NULL without a default over a single row, and
// MySQL allows no default on a text column.
func addQueueFollowUpRejection(d migration.Datasource) error {
	return exec(d, `ALTER TABLE queues ADD COLUMN follow_up_rejection VARCHAR(2000) NOT NULL DEFAULT ''`)
}

// createFAQCategories keeps the headings the knowledge base is sorted under.
func createFAQCategories(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE faq_categories (
		%[1]s,
		parent_id %[2]s REFERENCES faq_categories(id),
		name VARCHAR(255) NOT NULL UNIQUE,
		description VARCHAR(2000) NOT NULL DEFAULT '',
		valid %[3]s NOT NULL DEFAULT %[4]s
	)`, primaryKey(dialect), foreignKeyID(dialect), boolean(dialect), trueLiteral(dialect)))
}

// createFAQArticles keeps the knowledge base: what each article says, and who
// may read it - the staff alone, customers who are signed in, or anybody.
// updated_by is an id without a key, like an article's author in a ticket.
func createFAQArticles(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE faq_articles (
		%[1]s,
		category_id %[2]s NOT NULL REFERENCES faq_categories(id),
		title VARCHAR(255) NOT NULL,
		body %[3]s NOT NULL,
		keywords VARCHAR(255) NOT NULL DEFAULT '',
		visibility VARCHAR(16) NOT NULL,
		language VARCHAR(8) NOT NULL DEFAULT '',
		valid %[5]s NOT NULL DEFAULT %[6]s,
		created_at %[4]s NOT NULL,
		updated_at %[4]s NOT NULL,
		updated_by INT
	)`, primaryKey(dialect), foreignKeyID(dialect), longText(dialect), timestamp(dialect), boolean(dialect),
		trueLiteral(dialect)))
}

// createClassDefinitions keeps the versions of each configuration item class's
// definition: the attributes an item of the class holds, as JSON, a row a
// version. A version is never changed, because an item is read under the one
// it was written with; the pair of class and version is therefore unique.
//
// created_by is an id without a key, read as a name when shown, so that the
// versions an erased account wrote remain - and 0 for the shipped ones.
func createClassDefinitions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE ci_class_definitions (
		%[1]s,
		class_id %[2]s NOT NULL REFERENCES general_catalog(id),
		version INT NOT NULL,
		attributes %[3]s NOT NULL,
		created_at %[4]s NOT NULL,
		created_by INT NOT NULL DEFAULT 0,
		UNIQUE (class_id, version)
	)`, primaryKey(dialect), foreignKeyID(dialect), longText(dialect), timestamp(dialect)))
}

// createConfigItems keeps the configuration items: numbered, of a class, and
// carrying what their newest version says - its name and its two states - so a
// listing reads a row an item. The number is written in the transaction that
// makes the row, as a ticket's is, and is nullable for that moment.
//
// version_id names the newest version without a key: a version points at its
// item, and a key both ways round would make neither insertable first.
// created_by and changed_by are ids without a key, read as names when shown.
func createConfigItems(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE config_items (
		%[1]s,
		number VARCHAR(40) UNIQUE,
		class_id %[2]s NOT NULL REFERENCES general_catalog(id),
		name VARCHAR(255) NOT NULL,
		deployment_state_id %[2]s NOT NULL REFERENCES general_catalog(id),
		incident_state_id %[2]s NOT NULL REFERENCES general_catalog(id),
		version_id INT NOT NULL DEFAULT 0,
		version_count INT NOT NULL DEFAULT 0,
		created_at %[3]s NOT NULL,
		changed_at %[3]s NOT NULL,
		created_by INT NOT NULL DEFAULT 0,
		changed_by INT NOT NULL DEFAULT 0
	)`, primaryKey(dialect), foreignKeyID(dialect), timestamp(dialect)))
}

// createConfigItemVersions keeps what an item said at each moment, under the
// definition its class had then; its values as JSON, by the definition's keys.
// A version is never changed: a change to an item is its next version.
func createConfigItemVersions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE config_item_versions (
		%[1]s,
		item_id %[2]s NOT NULL REFERENCES config_items(id),
		definition_id %[2]s NOT NULL REFERENCES ci_class_definitions(id),
		name VARCHAR(255) NOT NULL,
		deployment_state_id %[2]s NOT NULL REFERENCES general_catalog(id),
		incident_state_id %[2]s NOT NULL REFERENCES general_catalog(id),
		data %[3]s NOT NULL,
		created_at %[4]s NOT NULL,
		created_by INT NOT NULL DEFAULT 0
	)`, primaryKey(dialect), foreignKeyID(dialect), longText(dialect), timestamp(dialect)))
}

// seedAttribute is one attribute of a shipped definition, written with the
// JSON names the definitions are kept under. A type of the migration's own,
// so that what was seeded stays what it was whatever the model becomes.
type seedAttribute struct {
	Key          string          `json:"key"`
	Name         string          `json:"name"`
	Type         string          `json:"type"`
	CountMin     int             `json:"countMin"`
	CountMax     int             `json:"countMax"`
	CountDefault int             `json:"countDefault"`
	Required     bool            `json:"required,omitempty"`
	Searchable   bool            `json:"searchable,omitempty"`
	MaxLength    int             `json:"maxLength,omitempty"`
	Catalog      string          `json:"catalog,omitempty"`
	Classes      []string        `json:"classes,omitempty"`
	Sub          []seedAttribute `json:"sub,omitempty"`
}

// counted gives an attribute QubitDesk's counts: at least, at most, and where a new
// item begins.
func (a seedAttribute) counted(least, most, begin int) seedAttribute {
	a.CountMin, a.CountMax, a.CountDefault = least, most, begin

	return a
}

// required marks a value given as one that may not be empty.
func (a seedAttribute) required() seedAttribute {
	a.Required = true

	return a
}

// with gives an attribute its sub-attributes.
func (a seedAttribute) with(sub ...seedAttribute) seedAttribute {
	a.Sub = sub

	return a
}

// seedSection is a heading over the attributes given, occurring once. Like
// every shipped attribute below it occurs once in an item unless counted says
// otherwise, and the others are searchable unless quiet is said.
func seedSection(key, name string, sub ...seedAttribute) seedAttribute {
	return seedAttribute{Key: key, Name: name, Type: "Section", CountMin: 1, CountMax: 1, CountDefault: 1, Sub: sub}
}

// seedOf is an attribute of the type given.
func seedOf(kind, key, name string) seedAttribute {
	return seedAttribute{Key: key, Name: name, Type: kind, CountMin: 1, CountMax: 1, CountDefault: 1, Searchable: true}
}

// seedText is a text of up to the length given.
func seedText(key, name string, length int) seedAttribute {
	a := seedOf("Text", key, name)
	a.MaxLength = length

	return a
}

// seedCatalog picks a value of the general catalog class given.
func seedCatalog(key, name, class string) seedAttribute {
	a := seedOf("GeneralCatalog", key, name)
	a.Catalog = class

	return a
}

// seedReference points at an item of one of the classes given.
func seedReference(key, name string, classes ...string) seedAttribute {
	a := seedOf("CIClassReference", key, name)
	a.Classes = classes

	return a
}

// quiet leaves an attribute out of a search for items.
func quiet(a seedAttribute) seedAttribute {
	a.Searchable = false

	return a
}

// seedClassDefinitions gives each shipped class the definition it ships with, as
// version 1, following the function plan's definitions of a help desk's CMDB.
// Two things are left out: the Attachment attributes, until an item can hold
// files, and the patterns that plan checks some texts against, which nothing
// here reads yet. A class an installation adds has no
// definition until somebody writes one.
func seedClassDefinitions(d migration.Datasource, dialect string) error {
	note := seedOf("TextArea", "Note", "Note").counted(0, 1, 0).required()
	owner := seedSection("SectionOwner", "Owner",
		seedOf("Organisation", "OwnerOrganisation", "Owner organisation"),
		seedOf("Contact", "OwnerContact", "Owner contact").counted(0, 25, 1),
	)
	warranty := seedSection("SectionWarranty", "Warranty",
		seedOf("Date", "WarrantyExpirationDate", "Warranty expiration date"),
		seedOf("Date", "FirstUsageDate", "First usage date").required(),
	)
	network := func(interfaceName string, begin int) seedAttribute {
		return seedSection("SectionNetwork", "Network",
			seedText("FQDN", "FQDN", 100).counted(1, 8, 1),
			quiet(seedText("NIC", interfaceName, 100)).counted(0, 10, begin).required().with(
				seedCatalog("IPoverDHCP", "IP over DHCP", "ITSM::ConfigItem::YesNo").required(),
				seedText("IPAddress", "IP address", 40).counted(0, 20, 0).required(),
				seedReference("Network", "Network", "network").counted(0, 1, 0),
			),
		)
	}
	contacts := seedSection("SectionContacts", "Contacts",
		seedText("ContactRole", "Contact role", 255).counted(0, 25, 1).required().with(
			seedOf("Contact", "Contact", "Contact"),
		),
	)
	address := func(countryRequired bool) seedAttribute {
		country := seedText("Country", "Country", 255).counted(0, 1, 0)
		if countryRequired {
			country = country.required()
		}

		return seedSection("SectionAddress", "Address",
			seedText("Street", "Street", 255),
			seedText("Street2", "Street 2", 255).counted(0, 1, 0),
			seedText("City", "City", 255),
			seedText("ZIP", "ZIP", 255),
			seedText("Region", "Region", 255).counted(0, 1, 0),
			country,
		)
	}

	definitions := map[string][]seedAttribute{
		"computer": {
			seedSection("SectionGeneral", "General",
				seedCatalog("Type", "Type", "ITSM::ConfigItem::Computer::Type"),
				seedText("Vendor", "Vendor", 50),
				seedText("Model", "Model", 50),
				seedReference("Location", "Location", "location", "building", "room"),
				seedOf("TextArea", "Description", "Description").counted(0, 1, 0),
				note,
			),
			owner,
			network("Network interface", 0),
			seedSection("SectionHardware", "Hardware",
				seedText("SerialNumber", "Serial number", 100),
				quiet(seedText("CPU", "CPU", 100)).counted(0, 16, 1),
				quiet(seedText("RAM", "RAM", 100)).counted(1, 8, 1),
				quiet(seedText("HardDisk", "Hard disk", 100)).counted(1, 8, 1).with(
					quiet(seedText("Capacity", "Capacity", 10)),
				),
				// The plan's definition writes CountMin twice here, 0 and then 1, beside
				// a default of 0; read as a hash the 1 wins and the default lies below
				// it, which no item could begin with. The 0 is what the default says
				// was meant.
				quiet(seedText("GraphicAdapter", "Graphic adapter", 100)).counted(0, 1, 0),
				quiet(seedOf("TextArea", "OtherEquipment", "Other equipment")).counted(0, 1, 0).required(),
			),
			seedSection("SectionSoftware", "Software",
				quiet(seedText("OperatingSystem", "Operating system", 100)),
				seedReference("InstalledSoftware", "Installed software", "software").counted(0, 25, 1),
			),
			warranty,
		},
		"hardware": {
			seedSection("SectionGeneral", "General",
				seedCatalog("Type", "Type", "ITSM::ConfigItem::Hardware::Type"),
				seedText("Vendor", "Vendor", 50),
				seedText("Model", "Model", 50),
				seedReference("Location", "Location", "location", "building", "room"),
				seedOf("TextArea", "Description", "Description").counted(0, 1, 0),
				note,
			),
			owner,
			network("Network adapter", 1),
			seedSection("SectionHardware", "Hardware",
				seedText("SerialNumber", "Serial number", 100),
				quiet(seedText("FirmwareVersion", "Firmware version", 100)).counted(0, 1, 1).required(),
			),
			warranty,
		},
		"location": {
			seedSection("SectionGeneral", "General",
				seedText("GLN", "GLN", 13),
				note,
			),
			address(true),
			contacts,
		},
		"building": {
			seedSection("SectionGeneral", "General",
				seedReference("ParentLocation", "Location", "location").counted(0, 1, 0).required(),
				seedText("GLN", "GLN", 13),
				note,
			),
			address(false).counted(0, 1, 0),
			contacts,
		},
		"room": {
			seedSection("SectionGeneral", "General",
				seedReference("ParentLocation", "Building", "building").counted(0, 1, 0).required(),
				seedText("RoomType", "Room type", 50),
				seedText("Floor", "Floor", 50),
				seedText("RoomLabel", "Room label", 50),
				note,
			),
			contacts.counted(0, 1, 0),
		},
		"network": {
			seedCatalog("Type", "Type", "ITSM::ConfigItem::Network::Type"),
			seedOf("TextArea", "Description", "Description"),
			seedText("NetworkAddress", "Network address", 20).counted(0, 100, 1).required().with(
				quiet(seedText("SubnetMask", "Subnet mask", 20)).counted(0, 1, 0).required(),
				quiet(seedText("Gateway", "Gateway", 20)).counted(0, 10, 0).required(),
			),
			note,
		},
		"software": {
			seedSection("SectionGeneral", "General",
				seedCatalog("Type", "Type", "ITSM::ConfigItem::Software::Type"),
				seedText("Vendor", "Vendor", 50),
				seedText("Product", "Product", 50).with(
					seedText("Version", "Version", 50).counted(0, 1, 0),
				),
				seedOf("TextArea", "Description", "Description").counted(0, 1, 0),
			),
			owner,
			seedSection("SectionLicence", "Licence",
				seedCatalog("LicenceType", "Licence type", "ITSM::ConfigItem::Software::LicenceType"),
				seedText("LicenceKey", "Licence key", 50).counted(0, 20, 0).required().with(
					quiet(seedText("Quantity", "Quantity", 20)).counted(0, 1, 0).required(),
					quiet(seedOf("Date", "ExpirationDate", "Expiration date")).counted(0, 1, 0).required(),
				),
			),
			note,
		},
	}

	insert := sqldb.Rebind(dialect, "INSERT INTO ci_class_definitions (class_id, version, attributes, created_at) "+
		"SELECT id, 1, ?, ? FROM general_catalog WHERE catalog_class = 'ITSM::ConfigItem::Class' AND name = ?")

	for _, class := range []string{"computer", "hardware", "location", "building", "room", "network", "software"} {
		encoded, err := json.Marshal(definitions[class])
		if err != nil {
			return fmt.Errorf("writing the %s definition: %w", class, err)
		}

		if _, err := d.SQL.Exec(insert, string(encoded), time.Now().UTC(), class); err != nil {
			return fmt.Errorf("seeding the %s definition: %w", class, err)
		}
	}

	return nil
}

// createIndex adds one index, as a migration of its own - see All for why it is
// not a second statement beside its table.
//
// The three names are written in All and nowhere else, so nothing a request
// carries reaches this statement.
func createIndex(d migration.Datasource, name, table, columns string) error {
	return exec(d, "CREATE INDEX "+name+" ON "+table+" ("+columns+")")
}

// exec runs one statement of a migration and says which one failed.
func exec(d migration.Datasource, statement string) error {
	if _, err := d.SQL.Exec(statement); err != nil {
		return fmt.Errorf("migration statement failed (%s): %w", statement, err)
	}

	return nil
}

// primaryKey returns the dialect's auto-incrementing primary key declaration.
func primaryKey(dialect string) string {
	switch dialect {
	case sqldb.DialectPostgres:
		return "id SERIAL PRIMARY KEY"
	case sqldb.DialectMySQL:
		return "id INT AUTO_INCREMENT PRIMARY KEY"
	default: // sqlite
		return "id INTEGER PRIMARY KEY AUTOINCREMENT"
	}
}

// timestamp returns the dialect's type for a point in time.
func timestamp(dialect string) string {
	switch dialect {
	case sqldb.DialectPostgres:
		return "TIMESTAMPTZ"
	case sqldb.DialectMySQL:
		return "DATETIME"
	default: // sqlite
		return "TIMESTAMP"
	}
}

// foreignKeyID returns the column type for a foreign key, which must match the
// referenced primary key's type exactly on MySQL.
func foreignKeyID(dialect string) string {
	if dialect == sqldb.DialectMySQL {
		return "INT"
	}

	return "INTEGER"
}

// boolean returns the dialect's boolean type.
func boolean(dialect string) string {
	if dialect == sqldb.DialectSQLite {
		// SQLite has no real boolean type; the declaration is documentation
		// and the values are stored as 0/1.
		return "INTEGER"
	}

	return "BOOLEAN"
}

// falseLiteral returns how the dialect spells false in a DEFAULT clause.
func falseLiteral(dialect string) string {
	if dialect == sqldb.DialectSQLite {
		return "0"
	}

	return "FALSE"
}

// trueLiteral returns how the dialect spells true in a DEFAULT clause.
func trueLiteral(dialect string) string {
	if dialect == sqldb.DialectSQLite {
		return "1"
	}

	return "TRUE"
}

// longText is the type for text with no sensible bound: what somebody wrote in
// a ticket, a message as it arrived. TEXT everywhere but MySQL, whose TEXT ends
// at 64 kilobytes - less than one long message with its quoted history.
func longText(dialect string) string {
	if dialect == sqldb.DialectMySQL {
		return "MEDIUMTEXT"
	}

	return "TEXT"
}

// credentialID is the type for a passkey's lookup key.
//
// MySQL cannot index a BLOB without a prefix length, so the identifier is
// stored as VARBINARY there - long enough for anything an authenticator
// produces, and indexable whole.
func credentialID(dialect string) string {
	if dialect == sqldb.DialectMySQL {
		return "VARBINARY(255)"
	}

	return blob(dialect)
}

// blob is the dialect's binary column type.
func blob(dialect string) string {
	if dialect == sqldb.DialectPostgres {
		return "BYTEA"
	}

	return "BLOB"
}

// largeBlob is the type for a file. MySQL's BLOB ends at 64 kilobytes, which is
// smaller than most things anybody attaches; LONGBLOB is the one without a
// bound worth naming, and the bound that matters is the one the upload is held
// to before it gets here.
func largeBlob(dialect string) string {
	if dialect == sqldb.DialectMySQL {
		return "LONGBLOB"
	}

	return blob(dialect)
}

// renameShippedPriorities gives the priorities an installation was seeded with
// before they carried their rank the names they ship under now, because the
// screen, the notifications and the code find a shipped priority by its name.
// A priority the installation renamed is left as it is, and so is one whose new
// name is taken already, which the unique name would refuse.
func renameShippedPriorities(d migration.Datasource, dialect string) error {
	taken := sqldb.Rebind(dialect, "SELECT COUNT(*) FROM ticket_priorities WHERE name = ?")
	rename := sqldb.Rebind(dialect, "UPDATE ticket_priorities SET name = ? WHERE name = ?")

	for _, shipped := range [][2]string{
		{"very-high", "1-very-high"}, {"high", "2-high"}, {"normal", model.PriorityNormal},
		{"low", "4-low"}, {"very-low", "5-very-low"},
	} {
		var count int

		if err := d.SQL.QueryRow(taken, shipped[1]).Scan(&count); err != nil {
			return fmt.Errorf("asking whether the priority %q is there: %w", shipped[1], err)
		}

		if count > 0 {
			continue
		}

		if _, err := d.SQL.Exec(rename, shipped[1], shipped[0]); err != nil {
			return fmt.Errorf("renaming the priority %q: %w", shipped[0], err)
		}
	}

	return nil
}

// addDynamicFieldInternal marks the fields the installation ships because the
// code relies on them, which are never deleted. A boolean with a default, as
// the column comes to fields that are there already.
func addDynamicFieldInternal(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE dynamic_fields ADD COLUMN internal %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// seedShippedDynamicFields gives an installation the fields a help desk ships
// with: a work order and a risk remark on tickets, the planned start and end a
// ticket calendar reads - internal, because the code relies on them - where a
// contact came from and what kind of organisation one is. The labels are the
// English the screen translates while they stay as shipped. A name an
// installation has taken already is left to it.
func seedShippedDynamicFields(d migration.Datasource, dialect string) error {
	taken := sqldb.Rebind(dialect, "SELECT COUNT(*) FROM dynamic_fields WHERE name = ?")
	insert := sqldb.Rebind(dialect, "INSERT INTO dynamic_fields "+
		"(name, label, object, field_type, options, internal, position) VALUES (?, ?, ?, ?, ?, ?, ?)")

	for position, field := range []struct {
		name, label, object, kind, options string
		internal                           bool
	}{
		{"WorkOrder", "Work Order", "ticket", "textarea", "[]", false},
		{"RiskAssumptionRemark", "Risk Assumption Remark", "ticket", "textarea", "[]", false},
		{"PlanBegin", "Plan Begin", "ticket", "datetime", "[]", true},
		{"PlanEnd", "Plan End", "ticket", "datetime", "[]", true},
		{"Source", "Source", "contact", "text", "[]", false},
		{"Type", "Type", "organisation", "multiselect", `[{"key":"customer","label":"customer"},` +
			`{"key":"supplier-partner-external","label":"supplier/partner (external)"},` +
			`{"key":"supplier-partner-internal","label":"supplier/partner (internal)"},` +
			`{"key":"service-provider","label":"service provider"}]`, false},
	} {
		var count int

		if err := d.SQL.QueryRow(taken, field.name).Scan(&count); err != nil {
			return fmt.Errorf("asking whether the field %q is there: %w", field.name, err)
		}

		if count > 0 {
			continue
		}

		if _, err := d.SQL.Exec(insert, field.name, field.label, field.object, field.kind, field.options,
			field.internal, position+1); err != nil {
			return fmt.Errorf("seeding the field %q: %w", field.name, err)
		}
	}

	return nil
}

// seedHelpDeskQueues gives an installation the two teams a help desk ships
// beside the Service Desk: Monitoring under it, where the messages of a
// monitoring system arrive, and Junk, where unwanted mail is put. Agents work
// in both, as in the Service Desk; neither is offered in the portal. A name an
// installation has taken already is left to it.
func seedHelpDeskQueues(d migration.Datasource, dialect string) error {
	// The parent's id is read on its own: MySQL refuses an insert that reads the
	// table it writes, and COUNT with MAX answers a row even where there is none.
	named := sqldb.Rebind(dialect, "SELECT COUNT(*), COALESCE(MAX(id), 0) FROM queues WHERE name = ?")
	insert := sqldb.Rebind(dialect, "INSERT INTO queues (name, parent_id, description, signature, auto_reply, "+
		"follow_up, portal) VALUES (?, ?, ?, '', '', 'reopen', ?)")
	grant := sqldb.Rebind(dialect,
		"INSERT INTO queue_roles (queue_id, role_id, access) "+
			"SELECT q.id, r.id, ? FROM queues q, roles r WHERE q.name = ? AND r.name = ?")

	for _, queue := range []struct{ name, parent, description string }{
		{"Monitoring", "Service Desk", "Where the messages of a monitoring system arrive"},
		{"Junk", "", "Where unwanted mail is put"},
	} {
		var count, id int64

		if err := d.SQL.QueryRow(named, queue.name).Scan(&count, &id); err != nil {
			return fmt.Errorf("asking whether the team %q is there: %w", queue.name, err)
		}

		if count > 0 {
			continue
		}

		var parent any

		if queue.parent != "" {
			if err := d.SQL.QueryRow(named, queue.parent).Scan(&count, &id); err != nil {
				return fmt.Errorf("finding the team %q is under: %w", queue.name, err)
			}

			if count > 0 {
				parent = id
			}
		}

		if _, err := d.SQL.Exec(insert, queue.name, parent, queue.description, false); err != nil {
			return fmt.Errorf("seeding the team %q: %w", queue.name, err)
		}

		if _, err := d.SQL.Exec(grant, "write", queue.name, "agent"); err != nil {
			return fmt.Errorf("letting agents work in the team %q: %w", queue.name, err)
		}
	}

	return nil
}

// createUserRoles keeps every role an account holds, as the help desk QubitDesk
// follows hands out several roles to one account and adds up what they grant.
// users.role_id stays the main role - the one whose dashboard the account
// starts with - and is written beside this table, so a version reading only it
// still finds a role there.
func createUserRoles(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE user_roles (
		user_id %[1]s NOT NULL REFERENCES users(id),
		role_id %[1]s NOT NULL REFERENCES roles(id),
		PRIMARY KEY (user_id, role_id)
	)`, foreignKeyID(dialect)))
}

// copyUserRoles gives every account the role it held as the one it holds now.
func copyUserRoles(d migration.Datasource) error {
	return exec(d, `INSERT INTO user_roles (user_id, role_id) SELECT id, role_id FROM users`)
}

// addRoleUsageContext keeps where each role is used: by the agents, by
// customers, or by both. Every role is the agents' until it says otherwise.
func addRoleUsageContext(d migration.Datasource) error {
	return exec(d, `ALTER TABLE roles ADD COLUMN usage_context VARCHAR(8) NOT NULL DEFAULT 'agent'`)
}

// markTheCustomersRole has the shipped customer role used by the customers.
func markTheCustomersRole(d migration.Datasource) error {
	return exec(d, `UPDATE roles SET usage_context = 'customer' WHERE name = 'customer'`)
}

// addRoleAllTeams keeps how far each role reaches into every team: not at all,
// reading or working in them. No role does until somebody says so, which leaves
// every installation reaching exactly what its teams gave it.
func addRoleAllTeams(d migration.Datasource) error {
	return exec(d, `ALTER TABLE roles ADD COLUMN all_teams VARCHAR(8) NOT NULL DEFAULT ''`)
}

// addRoleAllClasses keeps how far each role reaches into every asset class.
func addRoleAllClasses(d migration.Datasource) error {
	return exec(d, `ALTER TABLE roles ADD COLUMN all_classes VARCHAR(8) NOT NULL DEFAULT ''`)
}

// createRoleClasses keeps the asset classes a role reaches one by one.
func createRoleClasses(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE role_classes (
		role_id %[1]s NOT NULL REFERENCES roles(id),
		class_id %[1]s NOT NULL REFERENCES general_catalog(id),
		access VARCHAR(8) NOT NULL,
		PRIMARY KEY (role_id, class_id)
	)`, foreignKeyID(dialect)))
}

// giveTheAssetRolesEveryClass has every role that reads or maintains the assets
// reach every class as far, which is what assets:read and assets:write meant
// before a class could be reached on its own - so an installation reads and
// maintains exactly what it did.
func giveTheAssetRolesEveryClass(d migration.Datasource) error {
	if err := exec(d, `UPDATE roles SET all_classes = 'read' WHERE id IN `+
		`(SELECT role_id FROM role_permissions WHERE permission = 'assets:read')`); err != nil {
		return err
	}

	return exec(d, `UPDATE roles SET all_classes = 'write' WHERE id IN `+
		`(SELECT role_id FROM role_permissions WHERE permission = 'assets:write')`)
}

// giveTheNewRightsToTheirHolders hands textmodules:write to every role that set
// the text modules up with communication:write, and faqcategories:write to every
// role that kept the categories with faq:write, so an installation does exactly
// what it did. The roles are read first and written after: MySQL refuses an
// insert reading the table it writes in some shapes, and a role seeded with the
// new right already is left as it is.
func giveTheNewRightsToTheirHolders(d migration.Datasource, dialect string) error {
	insert := sqldb.Rebind(dialect, "INSERT INTO role_permissions (role_id, permission) VALUES (?, ?)")

	for _, move := range []struct{ from, to string }{
		{"communication:write", "textmodules:write"},
		{"faq:write", "faqcategories:write"},
	} {
		rows, err := d.SQL.Query(sqldb.Rebind(dialect, "SELECT role_id FROM role_permissions WHERE permission = ? "+
			"AND role_id NOT IN (SELECT role_id FROM role_permissions WHERE permission = ?)"), move.from, move.to)
		if err != nil {
			return fmt.Errorf("finding the roles holding %s: %w", move.from, err)
		}

		var roles []int64

		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()

				return err
			}

			roles = append(roles, id)
		}

		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}

		for _, id := range roles {
			if _, err := d.SQL.Exec(insert, id, move.to); err != nil {
				return fmt.Errorf("giving role %d %s: %w", id, move.to, err)
			}
		}
	}

	return nil
}

// roleNamed and queueNamed find a role and a team by name: how many there are,
// and the id of the one there is.
const (
	roleNamed  = "SELECT COUNT(*), COALESCE(MAX(id), 0) FROM roles WHERE name = ?"
	queueNamed = "SELECT COUNT(*), COALESCE(MAX(id), 0) FROM queues WHERE name = ?"
)

// shipTheHelpDeskRoles brings an installation to the roles QubitDesk ships, as
// the help desk it follows ships them, whatever this chain seeded it with.
//
// Written as a reconciliation rather than as steps, because the seed earlier in
// the chain reads model.DefaultRoles() as it runs: a fresh installation was
// seeded with these roles already, and one seeded before holds the three roles
// that shipped then. Those three are renamed rather than replaced - admin to
// Superuser, customer to Customer, agent to Ticket Agent - so that every
// account, every team's access and every dashboard they had stays theirs; then
// every shipped role is set as it ships, the Service Desk's ticket role is given
// its teams, and an account that held the agent's role is given the rest of the
// roles a new account starts with.
func shipTheHelpDeskRoles(d migration.Datasource, dialect string) error {
	query := func(statement string) string { return sqldb.Rebind(dialect, statement) }

	idOf := func(named, name string) (int64, error) {
		var count, id int64

		err := d.SQL.QueryRow(query(named), name).Scan(&count, &id)

		return id, err
	}

	for _, rename := range [][2]string{
		{"admin", model.RoleSuperuser}, {"customer", model.RoleCustomer}, {"agent", model.RoleTicketAgent},
	} {
		if taken, err := idOf(roleNamed, rename[1]); err != nil || taken != 0 {
			if err != nil {
				return fmt.Errorf("asking whether %q is there: %w", rename[1], err)
			}

			continue
		}

		if _, err := d.SQL.Exec(query("UPDATE roles SET name = ? WHERE name = ?"), rename[1], rename[0]); err != nil {
			return fmt.Errorf("renaming %q to %q: %w", rename[0], rename[1], err)
		}
	}

	for _, role := range model.DefaultRoles() {
		if err := shipRole(d, query, idOf, role); err != nil {
			return err
		}
	}

	desk, err := idOf(roleNamed, model.RoleTicketAgentServiceDesk)
	if err != nil {
		return err
	}

	for _, team := range model.ServiceDeskTeams() {
		queue, err := idOf(queueNamed, team)
		if err != nil || queue == 0 {
			if err != nil {
				return err
			}

			continue
		}

		var granted int64
		if err := d.SQL.QueryRow(query("SELECT COUNT(*) FROM queue_roles WHERE queue_id = ? AND role_id = ?"),
			queue, desk).Scan(&granted); err != nil {
			return err
		}

		if granted == 0 {
			if _, err := d.SQL.Exec(query("INSERT INTO queue_roles (queue_id, role_id, access) VALUES (?, ?, 'write')"),
				queue, desk); err != nil {
				return fmt.Errorf("letting the Service Desk's ticket role work in %q: %w", team, err)
			}
		}
	}

	return giveTheAgentsTheirRoles(d, query, idOf)
}

// shipRole sets one shipped role as it ships: added where it is missing, its
// description, context and reach as shipped, and its rights replaced by those it
// ships with.
func shipRole(
	d migration.Datasource,
	query func(string) string,
	idOf func(named, name string) (int64, error),
	role model.Role,
) error {
	id, err := idOf(roleNamed, role.Name)
	if err != nil {
		return err
	}

	columns := []any{role.Description, role.IsSystem, string(role.UsedBy()), string(role.AllTeams), string(role.AllClasses)}

	if id == 0 {
		if _, err := d.SQL.Exec(query("INSERT INTO roles (description, is_system, usage_context, all_teams, all_classes, name) "+
			"VALUES (?, ?, ?, ?, ?, ?)"), append(columns, role.Name)...); err != nil {
			return fmt.Errorf("adding the role %q: %w", role.Name, err)
		}

		if id, err = idOf(roleNamed, role.Name); err != nil {
			return err
		}
	} else if _, err := d.SQL.Exec(query("UPDATE roles SET description = ?, is_system = ?, usage_context = ?, "+
		"all_teams = ?, all_classes = ? WHERE id = ?"), append(columns, id)...); err != nil {
		return fmt.Errorf("setting the role %q as it ships: %w", role.Name, err)
	}

	for _, statement := range []string{"DELETE FROM role_permissions WHERE role_id = ?", "DELETE FROM role_classes WHERE role_id = ?"} {
		if _, err := d.SQL.Exec(query(statement), id); err != nil {
			return fmt.Errorf("clearing what %q grants: %w", role.Name, err)
		}
	}

	for _, permission := range role.Permissions {
		if _, err := d.SQL.Exec(query("INSERT INTO role_permissions (role_id, permission) VALUES (?, ?)"),
			id, permission); err != nil {
			return fmt.Errorf("granting %q to %q: %w", permission, role.Name, err)
		}
	}

	return nil
}

// giveTheAgentsTheirRoles gives every account holding Ticket Agent - the
// agent's role, renamed - the rest of the roles a new account starts with.
func giveTheAgentsTheirRoles(
	d migration.Datasource,
	query func(string) string,
	idOf func(named, name string) (int64, error),
) error {
	agent, err := idOf(roleNamed, model.RoleTicketAgent)
	if err != nil || agent == 0 {
		return err
	}

	rows, err := d.SQL.Query(query("SELECT user_id FROM user_roles WHERE role_id = ?"), agent)
	if err != nil {
		return err
	}

	var agents []int64

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()

			return err
		}

		agents = append(agents, id)
	}

	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}

	for _, name := range model.NewAccountRoles()[1:] {
		role, err := idOf(roleNamed, name)
		if err != nil {
			return err
		}

		for _, user := range agents {
			var held int64
			if err := d.SQL.QueryRow(query("SELECT COUNT(*) FROM user_roles WHERE user_id = ? AND role_id = ?"),
				user, role).Scan(&held); err != nil {
				return err
			}

			if held == 0 {
				if _, err := d.SQL.Exec(query("INSERT INTO user_roles (user_id, role_id) VALUES (?, ?)"), user, role); err != nil {
					return fmt.Errorf("giving account %d the role %q: %w", user, name, err)
				}
			}
		}
	}

	return nil
}

// addContactTitle keeps the title in front of a contact's name - a Dr., a
// Prof.
func addContactTitle(d migration.Datasource) error {
	return exec(d, `ALTER TABLE contacts ADD COLUMN title VARCHAR(64) NOT NULL DEFAULT ''`)
}

// addContactFirstName keeps a contact's first name. Its width is the name's,
// so that the name kept whole until now always fits, divided.
func addContactFirstName(d migration.Datasource) error {
	return exec(d, `ALTER TABLE contacts ADD COLUMN first_name VARCHAR(255) NOT NULL DEFAULT ''`)
}

// addContactLastName keeps a contact's last name.
func addContactLastName(d migration.Datasource) error {
	return exec(d, `ALTER TABLE contacts ADD COLUMN last_name VARCHAR(255) NOT NULL DEFAULT ''`)
}

// addContactMobile keeps a contact's mobile number.
func addContactMobile(d migration.Datasource) error {
	return exec(d, `ALTER TABLE contacts ADD COLUMN mobile VARCHAR(64) NOT NULL DEFAULT ''`)
}

// addContactFax keeps a contact's fax number.
func addContactFax(d migration.Datasource) error {
	return exec(d, `ALTER TABLE contacts ADD COLUMN fax VARCHAR(64) NOT NULL DEFAULT ''`)
}

// addContactStreet keeps the street a contact is written to at.
func addContactStreet(d migration.Datasource) error {
	return exec(d, `ALTER TABLE contacts ADD COLUMN street VARCHAR(255) NOT NULL DEFAULT ''`)
}

// addContactPostalCode keeps a contact's postal code.
func addContactPostalCode(d migration.Datasource) error {
	return exec(d, `ALTER TABLE contacts ADD COLUMN postal_code VARCHAR(32) NOT NULL DEFAULT ''`)
}

// addContactCity keeps a contact's city.
func addContactCity(d migration.Datasource) error {
	return exec(d, `ALTER TABLE contacts ADD COLUMN city VARCHAR(255) NOT NULL DEFAULT ''`)
}

// addContactCountry keeps a contact's country.
func addContactCountry(d migration.Datasource) error {
	return exec(d, `ALTER TABLE contacts ADD COLUMN country VARCHAR(255) NOT NULL DEFAULT ''`)
}

// splitTheContactsNames divides every contact's name, kept whole until now, at
// its last space into a first and a last name, and a name without a space into
// a last name alone; the name is written again as the two joined, which only
// ever takes out a run of spaces.
//
// The rule is written out here rather than taken from model.SplitName, because a
// migration has to go on doing what it did on the day it was written, whatever
// the model's rule becomes.
func splitTheContactsNames(d migration.Datasource, dialect string) error {
	rows, err := d.SQL.Query(`SELECT id, name FROM contacts`)
	if err != nil {
		return err
	}

	type named struct {
		id   int64
		name string
	}

	var contacts []named

	for rows.Next() {
		var contact named
		if err := rows.Scan(&contact.id, &contact.name); err != nil {
			_ = rows.Close()

			return err
		}

		contacts = append(contacts, contact)
	}

	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}

	for _, contact := range contacts {
		whole := strings.Join(strings.Fields(contact.name), " ")
		first, last := "", whole

		if at := strings.LastIndexByte(whole, ' '); at >= 0 {
			first, last = whole[:at], whole[at+1:]
		}

		if _, err := d.SQL.Exec(sqldb.Rebind(dialect,
			"UPDATE contacts SET first_name = ?, last_name = ?, name = ? WHERE id = ?"),
			first, last, whole, contact.id); err != nil {
			return fmt.Errorf("dividing the name of contact %d: %w", contact.id, err)
		}
	}

	return nil
}

// createContactEmails keeps every address a contact is found by: its own at
// position 0, written beside contacts.email, and the others after it. The one
// unique index across all of them is the point: an arriving message finds its
// sender by any of them, so no two contacts may share one, and a check across
// two columns or two tables could be raced past where an index cannot.
func createContactEmails(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE contact_emails (
		contact_id %[1]s NOT NULL REFERENCES contacts(id),
		position INT NOT NULL,
		email VARCHAR(255) NOT NULL UNIQUE,
		PRIMARY KEY (contact_id, position)
	)`, foreignKeyID(dialect)))
}

// copyTheContactsAddresses puts the address every contact had where its
// addresses are kept now.
func copyTheContactsAddresses(d migration.Datasource) error {
	return exec(d, `INSERT INTO contact_emails (contact_id, position, email)
		SELECT id, 0, email FROM contacts WHERE email IS NOT NULL`)
}

// createContactOrganisations keeps every organisation a contact belongs to, the
// primary among them; contacts.organisation_id goes on naming the primary,
// which a ticket for the contact is for unless it says otherwise.
func createContactOrganisations(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE contact_organisations (
		contact_id %[1]s NOT NULL REFERENCES contacts(id),
		organisation_id %[1]s NOT NULL REFERENCES organisations(id),
		PRIMARY KEY (contact_id, organisation_id)
	)`, foreignKeyID(dialect)))
}

// copyTheContactsOrganisations puts the organisation every contact belonged to
// among the organisations it belongs to now.
func copyTheContactsOrganisations(d migration.Datasource) error {
	return exec(d, `INSERT INTO contact_organisations (contact_id, organisation_id)
		SELECT id, organisation_id FROM contacts WHERE organisation_id IS NOT NULL`)
}

// addOrganisationStreet keeps the street an organisation is written to at.
func addOrganisationStreet(d migration.Datasource) error {
	return exec(d, `ALTER TABLE organisations ADD COLUMN street VARCHAR(255) NOT NULL DEFAULT ''`)
}

// addOrganisationPostalCode keeps an organisation's postal code.
func addOrganisationPostalCode(d migration.Datasource) error {
	return exec(d, `ALTER TABLE organisations ADD COLUMN postal_code VARCHAR(32) NOT NULL DEFAULT ''`)
}

// addOrganisationCity keeps an organisation's city.
func addOrganisationCity(d migration.Datasource) error {
	return exec(d, `ALTER TABLE organisations ADD COLUMN city VARCHAR(255) NOT NULL DEFAULT ''`)
}

// addOrganisationCountry keeps an organisation's country.
func addOrganisationCountry(d migration.Datasource) error {
	return exec(d, `ALTER TABLE organisations ADD COLUMN country VARCHAR(255) NOT NULL DEFAULT ''`)
}

// keepTheOrganisationsAddressAsItsStreet moves the address every organisation
// had, written as one line, into its street, where somebody can divide it: a
// line of free text cannot be taken apart into a city and a country without
// guessing. organisations.address stays, read by nothing, as a column dropped in
// the release that brings the parts would break the release before it.
func keepTheOrganisationsAddressAsItsStreet(d migration.Datasource) error {
	return exec(d, `UPDATE organisations SET street = SUBSTR(address, 1, 255) WHERE address <> ''`)
}

// addUserContact keeps the contact an account hangs on: the person's record,
// which keeps their name and address as the account has them, and their
// telephones, address and organisations besides. It is not contacts.user_id,
// which is the account a contact signs in to the portal with and stays the one
// whose password whoever keeps the contacts sets - every rule keeping the
// installation's rights from such an account asks that column, and an account
// of the staff hangs on a contact without becoming one.
//
// No key: contacts.user_id points the other way, and a key both ways would
// leave a restore no order to write the two tables in, as queues and system
// addresses would. Deleting a contact an account hangs on is refused by the
// code instead.
func addUserContact(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE users ADD COLUMN contact_id %s`, foreignKeyID(dialect)))
}

// indexUserContact keeps a contact to one account: two accounts hanging on one
// person would be one person signing in twice.
func indexUserContact(d migration.Datasource) error {
	return exec(d, `CREATE UNIQUE INDEX users_contact_id ON users (contact_id)`)
}

// giveEveryAccountItsContact hangs every account on a contact, as every account
// made from now on is hung on one: the contact it signs in to the portal as,
// where it has one; else the contact no account hangs on yet that has its
// address among its own - the same person, written down before they had an
// account; else a new one under its name and address, the name divided at its
// last space. An address another contact has is left off a new one, as no two
// contacts share an address. A contact found keeps its own name until the
// account's next change of name or address, which it follows from then on.
//
// The rule is written out here rather than taken from the repository, for the
// reason splitTheContactsNames gives.
func giveEveryAccountItsContact(d migration.Datasource, dialect string) error {
	query := func(statement string) string { return sqldb.Rebind(dialect, statement) }

	if err := exec(d, `UPDATE users SET contact_id = (SELECT c.id FROM contacts c WHERE c.user_id = users.id)
		WHERE id IN (SELECT user_id FROM contacts WHERE user_id IS NOT NULL)`); err != nil {
		return err
	}

	rows, err := d.SQL.Query(`SELECT id, name, email FROM users WHERE contact_id IS NULL`)
	if err != nil {
		return err
	}

	type account struct {
		id          int64
		name, email string
	}

	var accounts []account

	for rows.Next() {
		var each account
		if err := rows.Scan(&each.id, &each.name, &each.email); err != nil {
			_ = rows.Close()

			return err
		}

		accounts = append(accounts, each)
	}

	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}

	hang := func(account, contact int64) error {
		_, err := d.SQL.Exec(query("UPDATE users SET contact_id = ? WHERE id = ?"), contact, account)

		return err
	}

	for _, each := range accounts {
		email := strings.ToLower(strings.TrimSpace(each.email))

		if email != "" {
			var unclaimed, claimed int64

			if err := d.SQL.QueryRow(query("SELECT COALESCE(MIN(e.contact_id), 0) FROM contact_emails e "+
				"WHERE e.email = ? AND e.contact_id NOT IN (SELECT contact_id FROM users WHERE contact_id IS NOT NULL)"),
				email).Scan(&unclaimed); err != nil {
				return err
			}

			if unclaimed != 0 {
				if err := hang(each.id, unclaimed); err != nil {
					return fmt.Errorf("hanging account %d on contact %d: %w", each.id, unclaimed, err)
				}

				continue
			}

			if err := d.SQL.QueryRow(query("SELECT COUNT(*) FROM contact_emails WHERE email = ?"), email).
				Scan(&claimed); err != nil {
				return err
			}

			if claimed != 0 {
				email = ""
			}
		}

		whole := strings.Join(strings.Fields(each.name), " ")
		first, last := "", whole

		if at := strings.LastIndexByte(whole, ' '); at >= 0 {
			first, last = whole[:at], whole[at+1:]
		}

		var address any
		if email != "" {
			address = email
		}

		if _, err := d.SQL.Exec(query("INSERT INTO contacts (first_name, last_name, name, email, valid, created_at) "+
			"VALUES (?, ?, ?, ?, ?, ?)"), first, last, whole, address, true, time.Now().UTC()); err != nil {
			return fmt.Errorf("making account %d its contact: %w", each.id, err)
		}

		// The migration runs alone, inside its transaction, so the contact just
		// written is the newest there is.
		var made int64
		if err := d.SQL.QueryRow(`SELECT MAX(id) FROM contacts`).Scan(&made); err != nil {
			return err
		}

		if err := hang(each.id, made); err != nil {
			return fmt.Errorf("hanging account %d on its contact: %w", each.id, err)
		}

		if email == "" {
			continue
		}

		if _, err := d.SQL.Exec(query("INSERT INTO contact_emails (contact_id, position, email) VALUES (?, 0, ?)"),
			made, email); err != nil {
			return fmt.Errorf("keeping the address of account %d: %w", each.id, err)
		}
	}

	return nil
}

// addInvalidForNowToCalendars keeps whether a withdrawn entry of calendars is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToCalendars(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE calendars ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToContacts keeps whether a withdrawn entry of contacts is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToContacts(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE contacts ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToDynamicFields keeps whether a withdrawn entry of dynamic_fields is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToDynamicFields(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE dynamic_fields ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToExecPlans keeps whether a withdrawn entry of exec_plans is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToExecPlans(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE exec_plans ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToFaqArticles keeps whether a withdrawn entry of faq_articles is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToFaqArticles(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE faq_articles ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToFaqCategories keeps whether a withdrawn entry of faq_categories is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToFaqCategories(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE faq_categories ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToGeneralCatalog keeps whether a withdrawn entry of general_catalog is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToGeneralCatalog(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE general_catalog ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToJobs keeps whether a withdrawn entry of jobs is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToJobs(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE jobs ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToMacros keeps whether a withdrawn entry of macros is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToMacros(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE macros ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToMailFilters keeps whether a withdrawn entry of mail_filters is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToMailFilters(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE mail_filters ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToMailOauthProfiles keeps whether a withdrawn entry of mail_oauth_profiles is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToMailOauthProfiles(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE mail_oauth_profiles ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToNotificationDefinitions keeps whether a withdrawn entry of notification_definitions is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToNotificationDefinitions(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE notification_definitions ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToOrganisations keeps whether a withdrawn entry of organisations is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToOrganisations(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE organisations ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToQueues keeps whether a withdrawn entry of queues is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToQueues(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE queues ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToResponseTemplates keeps whether a withdrawn entry of response_templates is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToResponseTemplates(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE response_templates ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToServiceLevels keeps whether a withdrawn entry of service_levels is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToServiceLevels(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE service_levels ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToSystemAddresses keeps whether a withdrawn entry of system_addresses is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToSystemAddresses(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE system_addresses ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToTicketPriorities keeps whether a withdrawn entry of ticket_priorities is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToTicketPriorities(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE ticket_priorities ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToTicketStates keeps whether a withdrawn entry of ticket_states is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToTicketStates(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE ticket_states ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addInvalidForNowToTicketTypes keeps whether a withdrawn entry of ticket_types is withdrawn for a while; see
// model.Validity.
func addInvalidForNowToTicketTypes(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE ticket_types ADD COLUMN invalid_for_now %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addUserOutOfOfficeStart keeps the first day an account is away, which the help
// desk QubitDesk follows keeps on the account; see model.OutOfOffice. A day is
// midnight UTC of the calendar day, as every stored date is.
func addUserOutOfOfficeStart(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE users ADD COLUMN out_of_office_start %s NULL`, timestamp(dialect)))
}

// addUserOutOfOfficeEnd keeps the last day an account is away.
func addUserOutOfOfficeEnd(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE users ADD COLUMN out_of_office_end %s NULL`, timestamp(dialect)))
}

// addUserOutOfOfficeSubstitute keeps the account covering for one that is away.
// A key into its own table: erasing an account clears it wherever that account
// covers (sqldb.PurgeUser), and a restore writes it once every account is in
// (sqldb.SelfReferences).
func addUserOutOfOfficeSubstitute(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE users ADD COLUMN out_of_office_substitute %s REFERENCES users(id)`,
		foreignKeyID(dialect)))
}

// The job the help desk QubitDesk follows ships for an owner who is away with
// nobody covering, under its names, with its macro and its two plans.
const (
	ownerAwayJob       = "Owner Out Of Office - unlock ticket"
	ownerAwayMacro     = `Macro for Job "Owner Out Of Office - unlock ticket"`
	ownerAwayEventPlan = `Event based Execution Plan for Job "Owner Out Of Office - unlock ticket"`
	ownerAwayTimePlan  = `Time based Execution Plan for Job "Owner Out Of Office - unlock ticket"`
)

// shipTheOwnerAwayJob ships the job that frees what an owner who is away with
// nobody covering holds locked: a ticket new or open, or waiting for a reminder
// whose moment has come, is unlocked and its owner taken off it, so that the
// team can take it - when something is written to it, and four times a day for
// the rest. Shipped switched on, as the reference ships it: it does nothing
// until somebody is away with nobody named to cover.
//
// It is written as the repositories keep it, frozen as this version kept it,
// and only where none of its four names is taken: a macro, a plan or a job an
// installation named so is its own, and shipping beside it would fail on the
// name or run somebody else's steps.
func shipTheOwnerAwayJob(d migration.Datasource, dialect string) error {
	query := func(statement string) string { return sqldb.Rebind(dialect, statement) }

	idOf := func(table, name string) (int64, error) {
		var count, id int64

		err := d.SQL.QueryRow(query("SELECT COUNT(*), COALESCE(MAX(id), 0) FROM "+table+" WHERE name = ?"), name).
			Scan(&count, &id)

		return id, err
	}

	records := [][2]string{
		{"jobs", ownerAwayJob}, {"macros", ownerAwayMacro},
		{"exec_plans", ownerAwayEventPlan}, {"exec_plans", ownerAwayTimePlan},
	}

	for _, record := range records {
		if taken, err := idOf(record[0], record[1]); err != nil || taken != 0 {
			return err
		}
	}

	held := func(values ...string) map[string]any {
		return map[string]any{"field": values[0], "operator": values[1], "values": values[2:]}
	}

	awayAndHeld := []map[string]any{
		held("ownerOutOfOffice", "is", "true"), {"field": "ownerSubstitute", "operator": "empty"},
		held("locked", "is", "true"),
	}

	filter, err := json.Marshal(map[string]any{"groups": []map[string]any{
		{"conditions": append(slices.Clone(awayAndHeld),
			held("stateType", "in", "pending-reminder"), held("pendingOver", "is", "true"))},
		{"conditions": append(slices.Clone(awayAndHeld), held("stateType", "in", "new", "open"))},
	}})
	if err != nil {
		return err
	}

	statements := []struct {
		statement string
		args      []any
	}{
		{"INSERT INTO macros (name, description, valid) VALUES (?, ?, ?)",
			[]any{ownerAwayMacro, "Unlocks the ticket and takes its owner off it.", true}},
		{"INSERT INTO exec_plans (name, description, valid, type, parameters) VALUES (?, ?, ?, ?, ?)",
			[]any{ownerAwayEventPlan, "When something is written to the ticket.", true, "EventBased",
				`{"events":["ArticleCreate"]}`}},
		{"INSERT INTO exec_plans (name, description, valid, type, parameters) VALUES (?, ?, ?, ?, ?)",
			[]any{ownerAwayTimePlan, "Every day at midnight, six, noon and six in the evening.", true, "TimeBased",
				`{"weekdays":[0,1,2,3,4,5,6],"times":[0,360,720,1080]}`}},
		{"INSERT INTO jobs (name, description, valid, criteria) VALUES (?, ?, ?, ?)",
			[]any{ownerAwayJob, "Frees what an owner who is away with nobody covering holds locked - new or open, or " +
				"waiting for a reminder that has come - so that the team can take it.", true, string(filter)}},
	}

	for _, each := range statements {
		if _, err := d.SQL.Exec(query(each.statement), each.args...); err != nil {
			return fmt.Errorf("shipping %v: %w", each.args[0], err)
		}
	}

	ids := map[string]int64{}

	for _, record := range records {
		id, err := idOf(record[0], record[1])
		if err != nil {
			return err
		}

		ids[record[1]] = id
	}

	for _, each := range []struct {
		statement string
		args      []any
	}{
		{"INSERT INTO macro_actions (macro_id, position, type, parameters) VALUES (?, ?, ?, ?)",
			[]any{ids[ownerAwayMacro], 0, "LockSet", `{"locked":"false"}`}},
		{"INSERT INTO macro_actions (macro_id, position, type, parameters) VALUES (?, ?, ?, ?)",
			[]any{ids[ownerAwayMacro], 1, "OwnerSet", `{}`}},
		{"INSERT INTO job_macros (job_id, macro_id, position) VALUES (?, ?, ?)",
			[]any{ids[ownerAwayJob], ids[ownerAwayMacro], 0}},
		{"INSERT INTO job_plans (job_id, plan_id) VALUES (?, ?)", []any{ids[ownerAwayJob], ids[ownerAwayEventPlan]}},
		{"INSERT INTO job_plans (job_id, plan_id) VALUES (?, ?)", []any{ids[ownerAwayJob], ids[ownerAwayTimePlan]}},
	} {
		if _, err := d.SQL.Exec(query(each.statement), each.args...); err != nil {
			return fmt.Errorf("joining the job for an owner away: %w", err)
		}
	}

	return nil
}

// addResponseTemplateComment keeps a note on each text module for whoever
// keeps them, as the other entries of the administration carry one.
func addResponseTemplateComment(d migration.Datasource) error {
	return exec(d, `ALTER TABLE response_templates ADD COLUMN comment VARCHAR(2000) NOT NULL DEFAULT ''`)
}

// shipTheTextModules gives an installation the text modules the help desk
// QubitDesk follows ships: a salutation in English and one in German, offered
// in every queue, and an example kept retired, its comment saying what it is
// for. Each greets the ticket's contact by name, which is the contact's first
// and last name together. A name an installation has taken already is left to
// it.
func shipTheTextModules(d migration.Datasource, dialect string) error {
	named := sqldb.Rebind(dialect, "SELECT COUNT(*) FROM response_templates WHERE name = ?")
	insert := sqldb.Rebind(dialect, "INSERT INTO response_templates (name, subject, body, comment, valid) "+
		"VALUES (?, '', ?, ?, ?)")

	for _, template := range []struct {
		name, body, comment string
		valid               bool
	}{
		{"Salutation", "Dear <QBD_TICKET_Contact>,\n\nthank you for your message.", "", true},
		{"Anrede", "Sehr geehrte/r <QBD_TICKET_Contact>,\n\nvielen Dank für Ihre Nachricht.", "", true},
		{"Example", "Lorem ipsum dolor sit amet, vis an tibique adversarium, est error commodo atomorum ne, " +
			"veniam utamur iudicabit qui cu. Cu insolens tincidunt mea, sensibus repudiare eu per. Decore vivendum " +
			"reprimique mel cu, nemore vocibus cum ne. Ad invenire consequat nam. Mea vidit labores id, quando " +
			"consetetur mei eu.", "Just for demonstration purpose.", false},
	} {
		var count int64

		if err := d.SQL.QueryRow(named, template.name).Scan(&count); err != nil {
			return fmt.Errorf("asking whether the text module %q is there: %w", template.name, err)
		}

		if count > 0 {
			continue
		}

		if _, err := d.SQL.Exec(insert, template.name, template.body, template.comment, template.valid); err != nil {
			return fmt.Errorf("shipping the text module %q: %w", template.name, err)
		}
	}

	return nil
}

// shipTheMiscFAQCategory gives the knowledge base the category the help desk
// QubitDesk follows ships for whatever has no heading of its own. A name an
// installation has taken already is left to it.
func shipTheMiscFAQCategory(d migration.Datasource, dialect string) error {
	var count int64

	if err := d.SQL.QueryRow(sqldb.Rebind(dialect, "SELECT COUNT(*) FROM faq_categories WHERE name = ?"), "Misc").
		Scan(&count); err != nil {
		return fmt.Errorf("asking whether the category Misc is there: %w", err)
	}

	if count > 0 {
		return nil
	}

	if _, err := d.SQL.Exec(sqldb.Rebind(dialect, "INSERT INTO faq_categories (name, description, valid) VALUES (?, ?, ?)"),
		"Misc", "Misc articles", true); err != nil {
		return fmt.Errorf("shipping the category Misc: %w", err)
	}

	return nil
}

// addQueueFollowUpLock keeps whether a team's finished tickets are locked for
// their owner again where a customer's answer opens them. Off, as the help desk
// QubitDesk follows ships its teams.
func addQueueFollowUpLock(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE queues ADD COLUMN follow_up_lock %s NOT NULL DEFAULT %s`,
		boolean(dialect), falseLiteral(dialect)))
}

// addResponseTemplateMarkup keeps a text module as somebody formatted it, beside
// its words. NULL where nobody did, as in every row there is: MySQL gives a text
// column no default, so a column that is never NULL could not be added to rows.
func addResponseTemplateMarkup(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE response_templates ADD COLUMN body_html %s`, longText(dialect)))
}

// addArticleMarkup keeps an article as whoever wrote it formatted it, beside its
// words; NULL where nobody did, as a text module's is.
func addArticleMarkup(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE articles ADD COLUMN body_html %s`, longText(dialect)))
}

// addQueueSignatureMarkup keeps a queue's signature as somebody formatted it,
// beside its words; NULL where nobody did, as a text module's is.
func addQueueSignatureMarkup(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE queues ADD COLUMN signature_html %s`, longText(dialect)))
}

// addQueueReceiptMarkup keeps a queue's receipt as somebody formatted it, as its
// signature is kept.
func addQueueReceiptMarkup(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE queues ADD COLUMN auto_reply_html %s`, longText(dialect)))
}

// addQueueRejectionMarkup keeps what a queue tells the sender of an answer it
// does not take as somebody formatted it, as its signature is kept.
func addQueueRejectionMarkup(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE queues ADD COLUMN follow_up_rejection_html %s`, longText(dialect)))
}

// addNotificationMessageMarkup keeps what a notification says in a language as
// somebody formatted it, beside its words; NULL where nobody did, as a text
// module's is.
func addNotificationMessageMarkup(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE notification_messages ADD COLUMN body_html %s`, longText(dialect)))
}

// addNotificationMarkup keeps what an agent was told as it was formatted when
// they were told it, as its words are kept.
func addNotificationMarkup(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE notifications ADD COLUMN body_html %s`, longText(dialect)))
}

// addFAQArticleMarkup keeps what an article of the knowledge base says as
// somebody formatted it, beside its words; NULL where nobody did.
func addFAQArticleMarkup(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE faq_articles ADD COLUMN body_html %s`, longText(dialect)))
}

// addTicketStateIcon keeps what a ticket state is drawn with before its name, a
// JSON object as sqldb writes it; NULL where it has none. See model.Icon.
func addTicketStateIcon(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE ticket_states ADD COLUMN icon %s`, longText(dialect)))
}

// addTicketPriorityIcon keeps a priority's icon, as a ticket state's is kept.
func addTicketPriorityIcon(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE ticket_priorities ADD COLUMN icon %s`, longText(dialect)))
}

// addTicketTypeIcon keeps a ticket type's icon, as a ticket state's is kept.
func addTicketTypeIcon(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE ticket_types ADD COLUMN icon %s`, longText(dialect)))
}

// addQueueIcon keeps a team's icon, as a ticket state's is kept.
func addQueueIcon(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE queues ADD COLUMN icon %s`, longText(dialect)))
}

// addFAQCategoryIcon keeps the icon of a category of the knowledge base, as a
// ticket state's is kept.
func addFAQCategoryIcon(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE faq_categories ADD COLUMN icon %s`, longText(dialect)))
}

// addCatalogItemIcon keeps the icon of a value of the general catalog, as a
// ticket state's is kept.
func addCatalogItemIcon(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`ALTER TABLE general_catalog ADD COLUMN icon %s`, longText(dialect)))
}

// shipTheIcons draws what an installation ships with: what tickets are sorted
// by, the teams, the knowledge base's category and what the general catalog's
// lists are read for. An entry is found by the name it ships under, so one an
// installation has renamed is its own and goes without.
//
// Two of the lists carry a meaning in their colours. The priorities run from
// red over grey to blue, warm above the middle and cold below it, and the scale
// of the changes does the same the other way round, because its numbers do. A
// deployment state is green where the item is in use, yellow before and grey
// after, which is what its functionality says.
func shipTheIcons(d migration.Datasource, dialect string) error {
	const inTheCatalog = "UPDATE general_catalog SET icon = ? WHERE name = ? AND catalog_class = ?"

	entries := []struct {
		statement string
		within    []any
		drawn     [][3]string
	}{
		{"UPDATE ticket_states SET icon = ? WHERE name = ?", nil, [][3]string{
			{"new", "letter", "green"}, {"open", "letter-open", "blue"}, {"pending-reminder", "clock", "violet"},
			{"pending-auto-close", "hourglass", "violet"}, {"closed", "check", "grey"}, {"removed", "trash", "red"},
			{"merged", "merge", "grey"},
		}},
		{"UPDATE ticket_priorities SET icon = ? WHERE name = ?", nil, [][3]string{
			{"1-very-high", "dot", "red"}, {"2-high", "dot", "orange"}, {"3-normal", "dot", "grey"},
			{"4-low", "dot", "teal"}, {"5-very-low", "dot", "blue"},
		}},
		{"UPDATE ticket_types SET icon = ? WHERE name = ?", nil, [][3]string{
			{"unclassified", "question", "grey"}, {"incident", "exclamation", "orange"}, {"service-request", "phone", "blue"},
		}},
		{"UPDATE queues SET icon = ? WHERE name = ?", nil, [][3]string{
			{"Service Desk", "headset", "blue"}, {"Monitoring", "pulse", "teal"}, {"Junk", "trash", "grey"},
		}},
		{"UPDATE faq_categories SET icon = ? WHERE name = ?", nil, [][3]string{
			{"Misc", "bulb", "yellow"},
		}},
		{inTheCatalog, []any{"ITSM::Core::IncidentState"}, [][3]string{
			{"operational", "check", "green"}, {"warning", "warning", "orange"}, {"incident", "exclamation", "red"},
		}},
		{inTheCatalog, []any{"ITSM::ConfigItem::DeploymentState"}, [][3]string{
			{"planned", "calendar", "yellow"}, {"test-qa", "bug", "yellow"}, {"pilot", "flag", "green"},
			{"production", "play", "green"}, {"maintenance", "gear", "green"}, {"repair", "wrench", "green"},
			{"review", "eye", "green"}, {"expired", "hourglass", "green"}, {"inactive", "pause", "grey"},
			{"retired", "archive", "grey"},
		}},
		{inTheCatalog, []any{"ITSM::ConfigItem::Class"}, [][3]string{
			{"computer", "tower", ""}, {"hardware", "chip", ""}, {"location", "pin", ""}, {"building", "building", ""},
			{"room", "door", ""}, {"network", "network", ""}, {"software", "disc", ""},
		}},
		{inTheCatalog, []any{"ITSM::ConfigItem::YesNo"}, [][3]string{
			{"yes", "check", "green"}, {"no", "cross", "grey"},
		}},
		{inTheCatalog, []any{"ITSM::ConfigItem::Computer::Type"}, [][3]string{
			{"desktop", "screen", ""}, {"laptop", "laptop", ""}, {"phone", "mobile", ""}, {"server", "server", ""},
		}},
		{inTheCatalog, []any{"ITSM::ConfigItem::Hardware::Type"}, [][3]string{
			{"monitor", "screen", ""}, {"printer", "printer", ""}, {"switch", "exchange", ""}, {"router", "router", ""},
			{"wlan-access-point", "wireless", ""}, {"security-device", "shield", ""}, {"backup-device", "drive", ""},
			{"mouse", "mouse", ""}, {"keyboard", "keyboard", ""}, {"camera", "camera", ""}, {"modem", "router", ""},
			{"usb-device", "plug", ""}, {"scanner", "document", ""},
		}},
		{inTheCatalog, []any{"ITSM::ConfigItem::Location::Type"}, [][3]string{
			{"building", "building", ""}, {"office", "briefcase", ""}, {"room", "door", ""}, {"rack", "server", ""},
			{"workplace", "person", ""},
		}},
		{inTheCatalog, []any{"ITSM::ConfigItem::Network::Type"}, [][3]string{
			{"lan", "network", ""}, {"wlan", "wireless", ""}, {"telco", "phone", ""}, {"gsm", "mobile", ""},
		}},
		{inTheCatalog, []any{"ITSM::ConfigItem::Software::Type"}, [][3]string{
			{"client-application", "window", ""}, {"middleware", "exchange", ""}, {"server-application", "server", ""},
			{"client-os", "laptop", ""}, {"server-os", "tower", ""}, {"admin-tool", "wrench", ""},
			{"user-tool", "pencil", ""}, {"embedded", "chip", ""},
		}},
		{inTheCatalog, []any{"ITSM::ChangeManagement::Priority"}, [][3]string{
			{"1-very-low", "dot", "blue"}, {"2-low", "dot", "teal"}, {"3-normal", "dot", "grey"},
			{"4-high", "dot", "orange"}, {"5-very-high", "dot", "red"},
		}},
		{inTheCatalog, []any{"ITSM::ChangeManagement::Change::State"}, [][3]string{
			{"requested", "letter", "green"}, {"pending-approval", "clock", "violet"}, {"rejected", "forbidden", "red"},
			{"approved", "check", "blue"}, {"in-progress", "play", "blue"}, {"pending-pir", "eye", "violet"},
			{"successful", "check", "green"}, {"failed", "cross", "red"}, {"canceled", "forbidden", "grey"},
			{"retracted", "back", "grey"},
		}},
		{inTheCatalog, []any{"ITSM::ChangeManagement::WorkOrder::State"}, [][3]string{
			{"created", "letter", "green"}, {"accepted", "check", "blue"}, {"ready", "flag", "blue"},
			{"in-progress", "play", "blue"}, {"closed", "check", "grey"}, {"canceled", "forbidden", "grey"},
		}},
		{inTheCatalog, []any{"ITSM::ChangeManagement::WorkOrder::Type"}, [][3]string{
			{"approval", "check", ""}, {"workorder", "wrench", ""}, {"backout", "back", ""}, {"decision", "question", ""},
			{"pir", "eye", ""},
		}},
	}

	for _, list := range entries {
		statement := sqldb.Rebind(dialect, list.statement)

		for _, entry := range list.drawn {
			icon := map[string]string{"name": entry[1]}
			if entry[2] != "" {
				icon["tone"] = entry[2]
			}

			text, err := json.Marshal(icon)
			if err != nil {
				return err
			}

			if _, err := d.SQL.Exec(statement, append([]any{string(text), entry[0]}, list.within...)...); err != nil {
				return fmt.Errorf("drawing the shipped %q: %w", entry[0], err)
			}
		}
	}

	return nil
}

// addMailAccountComment keeps a note on each mailbox for whoever keeps them, as
// the other entries an installation is set up from carry one.
func addMailAccountComment(d migration.Datasource) error {
	return exec(d, `ALTER TABLE mail_accounts ADD COLUMN comment VARCHAR(2000) NOT NULL DEFAULT ''`)
}

// addDynamicFieldComment keeps one on each field of the installation's own.
func addDynamicFieldComment(d migration.Datasource) error {
	return exec(d, `ALTER TABLE dynamic_fields ADD COLUMN comment VARCHAR(2000) NOT NULL DEFAULT ''`)
}

// addUserReadUntil keeps the moment before which everything written in tickets
// counts as read by an account.
func addUserReadUntil(d migration.Datasource, dialect string) error {
	return exec(d, `ALTER TABLE users ADD COLUMN read_until `+timestamp(dialect)+` NULL`)
}

// countAsReadSoFar has every account start from now: nobody was asked until this
// version what they had read, and without a moment every ticket an installation
// ever had would be unread to everybody.
func countAsReadSoFar(d migration.Datasource, dialect string) error {
	if _, err := d.SQL.Exec(sqldb.Rebind(dialect, "UPDATE users SET read_until = ?"), time.Now().UTC()); err != nil {
		return fmt.Errorf("counting what was written so far as read: %w", err)
	}

	return nil
}

// createArticleReads keeps who has opened which article, and when. The article
// leads its key, because every question of it starts at a ticket's articles.
func createArticleReads(d migration.Datasource, dialect string) error {
	return exec(d, fmt.Sprintf(`CREATE TABLE article_reads (
		article_id %[1]s NOT NULL REFERENCES articles(id),
		user_id %[1]s NOT NULL REFERENCES users(id),
		read_at %[2]s NOT NULL,
		PRIMARY KEY (article_id, user_id)
	)`, foreignKeyID(dialect), timestamp(dialect)))
}

// addAttachmentContentID keeps what an article's text calls a file by, for a picture
// that stands in it. A file kept so far stands beside its article, which is what an
// empty one says.
func addAttachmentContentID(d migration.Datasource) error {
	return exec(d, `ALTER TABLE attachments ADD COLUMN content_id VARCHAR(255) NOT NULL DEFAULT ''`)
}
