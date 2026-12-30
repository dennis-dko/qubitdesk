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

// AccountVersion is the Version of an account as its form changes it: the name
// and the address. The role is changed from the account's row, and the rest by
// whoever it belongs to.
func AccountVersion(user *model.User) string {
	return Version(user.Name, user.Email)
}

// FAQArticleVersion is the Version of an article of the knowledge base: everything
// its form changes.
func FAQArticleVersion(article *model.FAQArticle) string {
	return Version(article.CategoryID, article.Title, article.Body, article.BodyHTML, article.Keywords,
		article.Visibility, article.Language, article.Valid, article.InvalidForNow)
}

// OrganisationVersion is the Version of an organisation: everything its form changes.
func OrganisationVersion(o *model.Organisation) string {
	return Version(o.Name, o.Number, o.Street, o.PostalCode, o.City, o.Country, o.URL, o.Note, o.Domains,
		o.Valid, o.InvalidForNow, o.Fields)
}

// ContactVersion is the Version of a contact: everything its form changes, which is not
// the account it signs in with.
func ContactVersion(c *model.Contact) string {
	return Version(c.Title, c.FirstName, c.LastName, c.Email, c.OtherEmails, c.Phone, c.Mobile, c.Fax,
		c.Street, c.PostalCode, c.City, c.Country, c.Note, c.OrganisationID, c.OrganisationIDs,
		c.Valid, c.InvalidForNow, c.SeesOrganisation, c.Fields)
}

// ChangeVersion is the Version of a change: everything its form changes, which is not
// the state it is in. The moment it is asked for is read in one zone, because the same
// one comes back from a database in its server's.
func ChangeVersion(c *model.Change) string {
	requested := ""
	if c.RequestedAt != nil {
		requested = c.RequestedAt.UTC().Format(time.RFC3339Nano)
	}

	return Version(c.Title, c.Description, c.Justification, c.ManagerID, c.BuilderID, c.CategoryID, c.ImpactID,
		c.PriorityID, requested)
}

// RoleVersion is the Version of a role: its name, its description and its
// rights, in either order.
func RoleVersion(role *model.Role) string {
	permissions := slices.Clone(role.Permissions)
	slices.Sort(permissions)

	return Version(role.Name, role.Description, permissions)
}
