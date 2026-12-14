package common

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// Version is a short fingerprint of what a record says in the fields a form
// changes. A form sends back the version it was opened on, and a save whose
// record says something else by then is refused as changedMeanwhile rather than
// written over what changed in between; a save that sends none is made as it
// always was, which is what every other caller of the API relies on.
//
// A fingerprint rather than a counter or a moment: no table needs a column for
// it, an edit that is undone again leaves nothing to refuse, and a database that
// keeps a moment only to the second cannot make two versions look alike.
func Version(fields ...any) string {
	encoded, err := json.Marshal(fields)
	if err != nil {
		return ""
	}

	sum := sha256.Sum256(encoded)

	return hex.EncodeToString(sum[:8])
}

// RequireUnchanged refuses a change sent with a version the record no longer
// has, as changedMeanwhile, and lets one sent with none through. The caller
// holds whatever keeps the record's other writers out from reading current to
// writing, or two changes sent with the same version would both pass.
func RequireUnchanged(sent, current string) error {
	if sent == "" || sent == current {
		return nil
	}

	return ChangedMeanwhile()
}

// ChangedMeanwhile is the refusal of a change made to a record as it was read,
// when the record says something else by now.
func ChangedMeanwhile() error {
	return apperror.Conflictf("this was saved somewhere else after it was read").
		WithCode("changedMeanwhile")
}

// TimesheetVersion is the Version of an entry: whose it is, its project, its day,
// its hours and its description.
func TimesheetVersion(entry *model.Timesheet) string {
	return Version(entry.UserID, entry.ProjectID, entry.Date.UTC().Format(time.DateOnly),
		entry.DurationHours, entry.Description)
}

// ProjectVersion is the Version of a project: everything its form changes.
// Not the hours booked on it, which change with every booking and are nothing
// anybody edits there.
func ProjectVersion(project *model.Project) string {
	return Version(project.Name, project.Description, project.StartDate.UTC().Format(time.DateOnly),
		dayOf(project.EndDate), project.Status, project.BudgetHours, project.Billable,
		project.HourlyRate, project.Currency)
}

// AccountVersion is the Version of an account as its form changes it: the name
// and the address. The role is changed from the account's row, and the rest by
// whoever it belongs to.
func AccountVersion(user *model.User) string {
	return Version(user.Name, user.Email)
}

// RoleVersion is the Version of a role: its name, its description and its
// rights, in either order.
func RoleVersion(role *model.Role) string {
	permissions := slices.Clone(role.Permissions)
	slices.Sort(permissions)

	return Version(role.Name, role.Description, permissions)
}

func dayOf(moment *time.Time) *string {
	if moment == nil {
		return nil
	}

	day := moment.UTC().Format(time.DateOnly)

	return &day
}
