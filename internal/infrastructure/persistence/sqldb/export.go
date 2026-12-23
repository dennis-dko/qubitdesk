package sqldb

import (
	"context"
	"fmt"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// accountExport is what an account's export reads: a statement for every table
// PurgeUser erases from or takes the account's name off, and for what the
// account wrote - test/export_test.go holds it to the erasure's list.
//
// Every column is named rather than taken with *, because what is left out is the
// point as much as what is put in: a password hash, a second factor's seed, the
// hashes of tokens and sessions, and a passkey's key material are the account's,
// and a file of them lying in somebody's downloads folder is a way in. What is
// handed over about each of those is that it exists, when it was made and when
// it was last used.
//
// The administration log keeps what an account did to how the installation runs
// after the account is gone, which is a reason not to erase it and none not to
// hand it over: the export says when the account did what, and leaves out to
// whom and with which detail, because those name other accounts, roles and
// settings.
//
// What the account wrote in tickets is handed over as where and when, not as the
// text: an answer quotes the customer it answers, and the export of one person
// is not the place for another's words. A line of a ticket's history says what
// kind of thing the account did and leaves out from what to what, because those
// values name other people as often as states.
var accountExport = []struct {
	file  string
	query string
}{
	{"account", "SELECT u.id, u.name, u.email, COALESCE(r.name, '') AS role, u.language, u.theme, " +
		"u.timezone, u.is_external, u.external_id, u.totp_enabled, u.must_change_password, u.tour_seen, u.dashboard, " +
		"u.deactivated_at, u.locked_until, u.deactivated_by_directory, " +
		"u.out_of_office_start, u.out_of_office_end, COALESCE(s.name, '') AS out_of_office_substitute, u.read_until " +
		"FROM users u LEFT JOIN roles r ON r.id = u.role_id LEFT JOIN users s ON s.id = u.out_of_office_substitute " +
		"WHERE u.id = ?"},
	{"owned-tickets", "SELECT t.id, t.number, t.title, s.name AS state, t.created_at " +
		"FROM tickets t LEFT JOIN ticket_states s ON s.id = t.state_id WHERE t.owner_id = ? ORDER BY t.id"},
	{"tickets-responsible-for", "SELECT t.id, t.number, t.title, s.name AS state, t.created_at " +
		"FROM tickets t LEFT JOIN ticket_states s ON s.id = t.state_id WHERE t.responsible_id = ? ORDER BY t.id"},
	{"tickets-opened", "SELECT id, number, title, created_at FROM tickets WHERE created_by = ? ORDER BY id"},
	{"contact", "SELECT id, organisation_id, title, first_name, last_name, name, email, phone, mobile, fax, " +
		"street, postal_code, city, country, created_at FROM contacts WHERE id IN (SELECT contact_id FROM users WHERE id = ?)"},
	{"contact-emails", "SELECT email FROM contact_emails WHERE position > 0 " +
		"AND contact_id IN (SELECT contact_id FROM users WHERE id = ?) ORDER BY position"},
	{"contact-organisations", "SELECT organisation_id FROM contact_organisations WHERE " +
		"contact_id IN (SELECT contact_id FROM users WHERE id = ?) ORDER BY organisation_id"},
	{"contact-fields", "SELECT f.name AS field, v.value " +
		"FROM dynamic_field_values v LEFT JOIN dynamic_fields f ON f.id = v.field_id WHERE f.object = 'contact' " +
		"AND v.object_id IN (SELECT contact_id FROM users WHERE id = ?) ORDER BY f.name, v.position"},
	{"roles", "SELECT r.name FROM user_roles u LEFT JOIN roles r ON r.id = u.role_id WHERE u.user_id = ? ORDER BY r.name"},
	{"watched-tickets", "SELECT ticket_id FROM ticket_watchers WHERE user_id = ? ORDER BY ticket_id"},
	{"articles-read", "SELECT a.ticket_id, r.article_id, r.read_at " +
		"FROM article_reads r LEFT JOIN articles a ON a.id = r.article_id WHERE r.user_id = ? ORDER BY r.article_id"},
	{"notifications", "SELECT ticket_id, definition_id, created_at, read_at " +
		"FROM notifications WHERE user_id = ? ORDER BY id"},
	{"notifications-by-mail", "SELECT n.ticket_id, m.to_address, m.sent_at " +
		"FROM notification_mails m LEFT JOIN notifications n ON n.id = m.notification_id WHERE n.user_id = ? ORDER BY m.id"},
	{"queues-told-about", "SELECT queue_id FROM user_queues WHERE user_id = ? ORDER BY queue_id"},
	{"saved-searches", "SELECT name, query, shared, created_at FROM ticket_searches WHERE user_id = ? ORDER BY name"},
	{"widgets", "SELECT search_id, kind, title, rows_shown, breakdown, refresh_seconds, position " +
		"FROM dashboard_widgets WHERE user_id = ? ORDER BY position, id"},
	{"searches-on-roles-dashboards", "SELECT role_id, search_id, kind, title " +
		"FROM role_dashboard_widgets WHERE search_id IN (SELECT id FROM ticket_searches WHERE user_id = ?) " +
		"ORDER BY role_id, position"},
	{"notifications-switched-off", "SELECT definition_id, mail_only FROM notification_opt_outs WHERE user_id = ? " +
		"ORDER BY definition_id"},
	{"faq-articles-written", "SELECT id, title, updated_at FROM faq_articles WHERE updated_by = ? ORDER BY id"},
	{"api-tokens", "SELECT id, name, prefix, created_at, expires_at, last_used_at " +
		"FROM api_tokens WHERE user_id = ? ORDER BY id"},
	{"passkeys", "SELECT id, name, attestation_type, transports, sign_count, backup_eligible, backed_up, " +
		"created_at, last_used_at FROM passkeys WHERE user_id = ? ORDER BY id"},
	{"sessions", "SELECT created_at, expires_at, last_seen_at, api_token_id " +
		"FROM sessions WHERE user_id = ? ORDER BY created_at"},
	{"push-subscriptions", "SELECT origin, created_at FROM push_subscriptions WHERE user_id = ? ORDER BY id"},
	{"picture", "SELECT image, source, crop, updated_at FROM user_pictures WHERE user_id = ?"},
	{"openid-links", "SELECT issuer, subject, created_at FROM openid_identities WHERE user_id = ? ORDER BY id"},
	{"written-articles", "SELECT id, ticket_id, channel, subject, created_at " +
		"FROM articles WHERE sender = 'agent' AND author_id = ? ORDER BY id"},
	{"accounted-time", "SELECT ticket_id, article_id, minutes, created_at " +
		"FROM time_accounting WHERE created_by = ? ORDER BY id"},
	{"ticket-history-made", "SELECT ticket_id, at, actor_kind, event " +
		"FROM ticket_history WHERE actor_id = ? ORDER BY id"},
	{"config-item-versions-written", "SELECT id, item_id, name, created_at " +
		"FROM config_item_versions WHERE created_by = ? ORDER BY id"},
	{"config-items-made", "SELECT id, number, name, created_at FROM config_items WHERE created_by = ? ORDER BY id"},
	{"config-items-last-changed", "SELECT id, number, name, changed_at " +
		"FROM config_items WHERE changed_by = ? ORDER BY id"},
	{"class-definitions-written", "SELECT class_id, version, created_at " +
		"FROM ci_class_definitions WHERE created_by = ? ORDER BY id"},
	{"links-made", "SELECT id, source_object, source_id, target_object, target_id, type, created_at " +
		"FROM links WHERE created_by = ? ORDER BY id"},
	{"administration-log", "SELECT at, action FROM admin_events WHERE actor_id = ? ORDER BY id"},
	{"changes-managed", "SELECT id, number, title, created_at FROM changes WHERE manager_id = ? ORDER BY id"},
	{"changes-built", "SELECT id, number, title, created_at FROM changes WHERE builder_id = ? ORDER BY id"},
	{"changes-made", "SELECT id, number, title, created_at FROM changes WHERE created_by = ? ORDER BY id"},
	{"changes-last-changed", "SELECT id, number, title, changed_at FROM changes WHERE changed_by = ? ORDER BY id"},
	{"work-orders-assigned", "SELECT id, change_id, title, created_at FROM work_orders WHERE agent_id = ? " +
		"ORDER BY id"},
	{"work-orders-made", "SELECT id, change_id, title, created_at FROM work_orders WHERE created_by = ? " +
		"ORDER BY id"},
	{"work-orders-last-changed", "SELECT id, change_id, title, changed_at FROM work_orders WHERE changed_by = ? " +
		"ORDER BY id"},
}

// ExportUser reads everything held about an account, a part per table, each row
// as its columns.
//
// Columns as they are stored rather than as a model would put them: an export is
// an answer to "what do you keep about me", and the stored column is the honest
// answer to it. Only the shapes a driver hands back are evened out - bytes become
// text, a moment becomes RFC 3339 - so the same installation answers the same way
// on all three databases.
func (r *UserRepository) ExportUser(ctx context.Context, userID uint) ([]repository.ExportedPart, error) {
	parts := make([]repository.ExportedPart, 0, len(accountExport))

	for _, part := range accountExport {
		rows, err := r.exportRows(ctx, part.query, userID)
		if err != nil {
			return nil, apperror.Internal(fmt.Errorf("exporting the %s of user %d: %w", part.file, userID, err))
		}

		parts = append(parts, repository.ExportedPart{Name: part.file, Rows: rows})
	}

	return parts, nil
}

// exportRows runs one export statement and reads every row as column and value.
func (r *UserRepository) exportRows(ctx context.Context, query string, userID uint) ([]map[string]any, error) {
	rows, err := r.db.QueryContext(ctx, r.rebind(query), userID)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	read := []map[string]any{}

	for rows.Next() {
		values := make([]any, len(columns))
		into := make([]any, len(columns))

		for i := range values {
			into[i] = &values[i]
		}

		if err := rows.Scan(into...); err != nil {
			return nil, err
		}

		row := make(map[string]any, len(columns))

		for i, column := range columns {
			switch value := values[i].(type) {
			case []byte:
				row[column] = string(value)
			case time.Time:
				row[column] = value.UTC().Format(time.RFC3339)
			default:
				row[column] = value
			}
		}

		read = append(read, row)
	}

	return read, rows.Err()
}
