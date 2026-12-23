package sqldb

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// userSelect reads a user with their role's name and their substitute's joined
// in, so callers can display either without a second query.
const userSelect = `SELECT u.id, u.name, u.email, u.role_id, COALESCE(r.name, ''),
	u.password_hash, u.must_change_password, u.is_system,
	u.totp_secret, u.totp_enabled, u.language, u.is_external, u.external_id, u.timezone,
	u.tour_seen, u.theme, u.dashboard, u.deactivated_at, u.locked_until, u.deactivated_by_directory,
	u.out_of_office_start, u.out_of_office_end, u.out_of_office_substitute, COALESCE(s.name, ''), u.read_until
	FROM users u LEFT JOIN roles r ON r.id = u.role_id LEFT JOIN users s ON s.id = u.out_of_office_substitute`

// UserRepository stores users in a SQL database.
type UserRepository struct {
	base

	// secrets encrypts the one column here that is a secret the application has
	// to read back rather than only compare against: the TOTP seed. A password
	// is bcrypt and needs nothing from this.
	//
	// Never nil - a repository built without one gets a sealer that stores what
	// it is given, which is what an installation with no key configured wants.
	secrets *security.Sealer
}

// NewUserRepository creates a user repository for the given dialect.
func NewUserRepository(db DB, dialect string) *UserRepository {
	empty, _ := security.NewSealer("")

	return &UserRepository{base: base{db: db, dialect: dialect}, secrets: empty}
}

// WithSecrets attaches the key that encrypts what a database dump must not give
// away. Without it the repository stores those values as it always did.
func (r *UserRepository) WithSecrets(secrets *security.Sealer) *UserRepository {
	if secrets != nil {
		r.secrets = secrets
	}

	return r
}

// compile-time check that the domain contract stays satisfied.
var _ repository.UserRepository = (*UserRepository)(nil)

var _ repository.AccountExporter = (*UserRepository)(nil)

func (r *UserRepository) Save(ctx context.Context, user *model.User) (*model.User, error) {
	secret, err := r.secrets.Seal(user.TOTPSecret)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	if !user.RolesInOrder() {
		return nil, rolesOutOfOrder(user)
	}

	readUntil := user.ReadUntil
	if readUntil.IsZero() {
		readUntil = time.Now()
	}

	var id uint

	err = r.withTx(ctx, func(tx base) error {
		var err error

		id, err = tx.insert(ctx,
			"INSERT INTO users (name, email, role_id, password_hash, must_change_password, "+
				"is_system, totp_secret, totp_enabled, "+
				"language, is_external, external_id, timezone, tour_seen, theme, read_until) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			user.Name, user.Email, user.RoleID, user.PasswordHash, user.MustChangePassword,
			user.IsSystem,
			secret, user.TOTPEnabled, user.Language, user.IsExternal, user.ExternalID,
			user.Timezone, user.TourSeen, user.Theme, readUntil.UTC())
		if err != nil {
			return err
		}

		if err := writeRoles(ctx, tx, id, user.Roles()); err != nil {
			return err
		}

		hung := *user
		hung.ID = id

		return hangOnAContact(ctx, tx, &hung)
	})
	if err != nil {
		return nil, translateUserErr(err, user.Email)
	}

	// Read back so the caller receives the joined role name.
	return r.GetByID(ctx, id)
}

func (r *UserRepository) GetByID(ctx context.Context, id uint) (*model.User, error) {
	row := r.db.QueryRowContext(ctx, r.rebind(userSelect+" WHERE u.id = ?"), id)

	user, err := r.scanUser(row)
	if problem := problemReading(err, "user", strconv.FormatUint(uint64(id), 10)); problem != nil {
		return nil, problem
	}

	return user, r.withRoles(ctx, user)
}

// GetByExternalID resolves a directory-backed account by the identifier the
// directory assigned it, which never changes for the life of that account.
func (r *UserRepository) GetByExternalID(ctx context.Context, externalID string) (*model.User, error) {
	if externalID == "" {
		return nil, apperror.NotFound("user", "")
	}

	row := r.db.QueryRowContext(ctx, r.rebind(userSelect+" WHERE u.external_id = ?"), externalID)

	user, err := r.scanUser(row)
	if problem := problemReading(err, "user", externalID); problem != nil {
		return nil, problem
	}

	return user, r.withRoles(ctx, user)
}

// ForgetExternalIDs clears every recorded directory identifier in one statement.
func (r *UserRepository) ForgetExternalIDs(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, "UPDATE users SET external_id = '' WHERE external_id <> ''")

	return err
}

// GetByEmail looks a user up by their login identifier.
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	row := r.db.QueryRowContext(ctx, r.rebind(userSelect+" WHERE u.email = ?"), strings.ToLower(email))

	user, err := r.scanUser(row)
	if problem := problemReading(err, "user", email); problem != nil {
		return nil, problem
	}

	return user, r.withRoles(ctx, user)
}

func (r *UserRepository) GetAll(ctx context.Context) ([]*model.User, error) {
	rows, err := r.db.QueryContext(ctx, userSelect+" ORDER BY u.id")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	users := make([]*model.User, 0)

	for rows.Next() {
		user, scanErr := r.scanUser(rows)
		if scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return users, r.withRoles(ctx, users...)
}

// SetIdentity writes an account's name and address, and its contact's with
// them, in one transaction.
func (r *UserRepository) SetIdentity(ctx context.Context, user *model.User) error {
	return r.setWithContact(ctx, user, "UPDATE users SET name = ?, email = ? WHERE id = ?", user.Name, user.Email)
}

// SetRole writes the roles an account holds, its main one into users.role_id
// beside them, in one transaction.
func (r *UserRepository) SetRole(ctx context.Context, user *model.User) error {
	if !user.RolesInOrder() {
		return rolesOutOfOrder(user)
	}

	return r.withTx(ctx, func(tx base) error {
		found, err := tx.update(ctx, "users", "UPDATE users SET role_id = ? WHERE id = ?", user.ID,
			user.RoleID, user.ID)
		if err != nil {
			return translateUserErr(err, "")
		}

		if !found {
			return apperror.NotFound("user", strconv.FormatUint(uint64(user.ID), 10))
		}

		return writeRoles(ctx, tx, user.ID, user.Roles())
	})
}

// rolesOutOfOrder refuses to keep roles the account's main role does not lead.
func rolesOutOfOrder(user *model.User) error {
	return apperror.Internal(fmt.Errorf("the main role %d does not lead the roles %v", user.RoleID, user.Roles()))
}

// writeRoles replaces the roles an account holds with these, each once.
func writeRoles(ctx context.Context, tx base, userID uint, roles []uint) error {
	if _, err := tx.exec(ctx, "DELETE FROM user_roles WHERE user_id = ?", userID); err != nil {
		return err
	}

	written := map[uint]bool{}

	for _, roleID := range roles {
		if written[roleID] {
			continue
		}

		written[roleID] = true

		if _, err := tx.exec(ctx, "INSERT INTO user_roles (user_id, role_id) VALUES (?, ?)", userID, roleID); err != nil {
			return err
		}
	}

	return nil
}

// withRoles reads the roles the accounts hold into them, each account's main
// role first and the rest in the order they were made.
func (r *UserRepository) withRoles(ctx context.Context, users ...*model.User) error {
	if len(users) == 0 {
		return nil
	}

	byID := make(map[uint]*model.User, len(users))
	for _, user := range users {
		byID[user.ID] = user
		user.RoleIDs, user.RoleNames = []uint{user.RoleID}, []string{user.RoleName}
	}

	const held = "SELECT u.user_id, u.role_id, COALESCE(r.name, '') FROM user_roles u LEFT JOIN roles r ON r.id = u.role_id"

	query, args := held+" ORDER BY u.user_id, u.role_id", []any(nil)
	if len(users) == 1 {
		query, args = held+" WHERE u.user_id = ? ORDER BY u.role_id", []any{users[0].ID}
	}

	rows, err := r.db.QueryContext(ctx, r.rebind(query), args...)
	if err != nil {
		return apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			userID, roleID uint
			name           string
		)

		if err := rows.Scan(&userID, &roleID, &name); err != nil {
			return apperror.Internal(err)
		}

		if user := byID[userID]; user != nil && roleID != user.RoleID {
			user.RoleIDs, user.RoleNames = append(user.RoleIDs, roleID), append(user.RoleNames, name)
		}
	}

	if err := rows.Err(); err != nil {
		return apperror.Internal(err)
	}

	return nil
}

func (r *UserRepository) SetPassword(ctx context.Context, id uint, hash string, mustChange bool) error {
	return r.set(ctx, "", id,
		"UPDATE users SET password_hash = ?, must_change_password = ? WHERE id = ?", hash, mustChange)
}

// SetDirectoryEntry writes what the directory says about an account, its name
// and address onto its contact as well, in one transaction.
func (r *UserRepository) SetDirectoryEntry(ctx context.Context, user *model.User) error {
	return r.setWithContact(ctx, user,
		"UPDATE users SET name = ?, email = ?, is_external = ?, external_id = ?, "+
			"password_hash = ?, must_change_password = ? WHERE id = ?",
		user.Name, user.Email, user.IsExternal, user.ExternalID, user.PasswordHash, user.MustChangePassword)
}

// setWithContact runs a writer's statement that writes the account's name and
// address, whose last placeholder is the account's id, and has the contact the
// account hangs on follow them, in one transaction.
func (r *UserRepository) setWithContact(ctx context.Context, user *model.User, query string, args ...any) error {
	err := r.withTx(ctx, func(tx base) error {
		found, err := tx.update(ctx, "users", query, user.ID, append(args, user.ID)...)
		if err != nil {
			return translateUserErr(err, user.Email)
		}

		if !found {
			return apperror.NotFound("user", strconv.FormatUint(uint64(user.ID), 10))
		}

		return followTheAccount(ctx, tx, user)
	})

	return err
}

func (r *UserRepository) RestoreSystemUser(ctx context.Context, id uint) error {
	return r.set(ctx, "", id,
		"UPDATE users SET is_system = ?, is_external = ?, external_id = '' WHERE id = ?", true, false)
}

// set runs one writer's statement, whose last placeholder is the account's id.
// email is the address the statement writes, if it writes one, for naming it
// when another account has it already.
func (r *UserRepository) set(ctx context.Context, email string, id uint, query string, args ...any) error {
	found, err := r.update(ctx, "users", query, id, append(args, id)...)
	if err != nil {
		return translateUserErr(err, email)
	}

	if !found {
		return apperror.NotFound("user", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

func (r *UserRepository) SetAccess(ctx context.Context, user *model.User) error {
	found, err := r.update(ctx, "users",
		"UPDATE users SET deactivated_at = ?, locked_until = ?, deactivated_by_directory = ? WHERE id = ?",
		user.ID, user.DeactivatedAt, user.LockedUntil, user.DeactivatedByDirectory, user.ID)
	if err != nil {
		return apperror.Internal(err)
	}

	if !found {
		return apperror.NotFound("user", strconv.FormatUint(uint64(user.ID), 10))
	}

	return nil
}

func (r *UserRepository) SetOutOfOffice(ctx context.Context, id uint, period *model.OutOfOffice) error {
	var (
		start, end any
		substitute any
	)

	if period != nil {
		start, end = model.CalendarDay(period.Start), model.CalendarDay(period.End)

		if period.SubstituteID != nil {
			substitute = *period.SubstituteID
		}
	}

	found, err := r.update(ctx, "users",
		"UPDATE users SET out_of_office_start = ?, out_of_office_end = ?, out_of_office_substitute = ? WHERE id = ?",
		id, start, end, substitute, id)
	if err != nil {
		return apperror.Internal(err)
	}

	if !found {
		return apperror.NotFound("user", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

func (r *UserRepository) Delete(ctx context.Context, id uint) error {
	var affected int64

	err := r.withTx(ctx, func(tx base) error {
		if _, err := tx.exec(ctx, "DELETE FROM user_roles WHERE user_id = ?", id); err != nil {
			return err
		}

		var err error

		affected, err = tx.exec(ctx, "DELETE FROM users WHERE id = ?", id)

		return err
	})
	if err != nil {
		return apperror.Internal(err)
	}

	if affected == 0 {
		return apperror.NotFound("user", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

// scanUser reads one row, and decrypts the column that is stored encrypted.
//
// A method rather than a function, which is the whole reason it changed: it has
// to reach the key. Every read of a user goes through here, so there is one place
// where a TOTP seed turns back into itself and no way to add a fifth read that
// forgets to.
func (r *UserRepository) scanUser(s scanner) (*model.User, error) {
	var (
		user        model.User
		dashboard   string
		deactivated dateTime
		lockedUntil dateTime
		awayFrom    dateTime
		awayUntil   dateTime
		substitute  sql.NullInt64
		covering    string
		readUntil   dateTime
	)

	err := s.Scan(&user.ID, &user.Name, &user.Email, &user.RoleID, &user.RoleName,
		&user.PasswordHash, &user.MustChangePassword, &user.IsSystem,
		&user.TOTPSecret, &user.TOTPEnabled, &user.Language, &user.IsExternal, &user.ExternalID,
		&user.Timezone, &user.TourSeen, &user.Theme, &dashboard,
		&deactivated, &lockedUntil, &user.DeactivatedByDirectory,
		&awayFrom, &awayUntil, &substitute, &covering, &readUntil)
	if err != nil {
		return nil, err
	}

	if awayFrom.Valid && awayUntil.Valid {
		user.OutOfOffice = &model.OutOfOffice{
			Start:          model.CalendarDay(awayFrom.Time.UTC()),
			End:            model.CalendarDay(awayUntil.Time.UTC()),
			SubstituteID:   optionalID(substitute),
			SubstituteName: covering,
		}
	}

	user.Dashboard = model.DashboardOf(dashboard)
	user.DeactivatedAt = ptr(deactivated)
	user.LockedUntil = ptr(lockedUntil)
	user.ReadUntil = readUntil.Time

	secret, err := r.secrets.Open(user.TOTPSecret)
	if err != nil {
		return nil, apperror.Internal(fmt.Errorf("the second factor of %s cannot be read: %w",
			user.Email, err))
	}

	user.TOTPSecret = secret

	return &user, nil
}

// translateUserErr converts a driver-level unique violation into a conflict,
// so a duplicate email surfaces as a client error rather than a 500.
func translateUserErr(err error, email string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("a user with email %q already exists", email).
			WithCode("emailTaken", email)
	}

	return apperror.Internal(err)
}

// isUniqueViolation reports whether err is a driver-level unique constraint
// violation. The dialects report this differently and none of the supported
// drivers expose a shared typed error, so the check is on the message text.
func isUniqueViolation(err error) bool {
	msg := strings.ToLower(err.Error())

	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}

// SetPreference writes one column, leaving every other one as it is.
//
// See repository.UserRepository.SetPreference for why this exists rather than a
// read, a change and an Update.
func (r *UserRepository) SetPreference(
	ctx context.Context,
	id uint,
	field repository.Preference,
	value string,
) error {
	var query string

	switch field {
	case repository.PreferenceTourSeen:
		// Stored as a boolean, so the string is turned back into one here rather
		// than the caller having to know how the column is typed.
		_, err := r.db.ExecContext(ctx,
			r.rebind("UPDATE users SET tour_seen = ? WHERE id = ?"), value == "true", id)

		return err
	case repository.PreferenceLanguage:
		query = "UPDATE users SET language = ? WHERE id = ?"
	case repository.PreferenceTimezone:
		query = "UPDATE users SET timezone = ? WHERE id = ?"
	case repository.PreferenceTheme:
		query = "UPDATE users SET theme = ? WHERE id = ?"
	case repository.PreferenceDashboard:
		query = "UPDATE users SET dashboard = ? WHERE id = ?"
	default:
		return fmt.Errorf("unknown user preference %d", field)
	}

	_, err := r.db.ExecContext(ctx, r.rebind(query), value, id)

	return err
}

// SetTOTP writes the second factor's two columns and leaves the rest alone.
//
// See repository.UserRepository.SetTOTP for why they go together, and
// SetPreference for why neither goes through Update.
func (r *UserRepository) SetTOTP(ctx context.Context, id uint, secret string, enabled bool) error {
	sealed, err := r.secrets.Seal(secret)
	if err != nil {
		return apperror.Internal(err)
	}

	_, err = r.db.ExecContext(ctx,
		r.rebind("UPDATE users SET totp_secret = ?, totp_enabled = ? WHERE id = ?"),
		sealed, enabled, id)

	return err
}
