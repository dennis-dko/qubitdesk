package sqldb

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// customerTable is the table a listing of organisations or of contacts reads: a row of
// it, and what its rows can be ordered by.
type customerTable[T any] struct {
	name    string
	columns string
	scan    func(scanner) (*T, error)
	orders  map[repository.CustomerSortKey]customerOrder
}

// customerOrder is what the rows of a listing are compared by, and what puts one at the
// end whichever way the rest runs, "" where nothing does.
type customerOrder struct {
	compared string
	last     string
}

// byText compares rows by a text, case aside, one that has none coming last.
func byText(column string) customerOrder {
	return customerOrder{compared: "LOWER(" + column + ")", last: "COALESCE(" + column + ", '') = ''"}
}

// byValidity compares rows by whether they are offered, one withdrawn for a while coming
// between those that are and those withdrawn for good.
var byValidity = customerOrder{compared: "CASE WHEN valid THEN 0 WHEN invalid_for_now THEN 1 ELSE 2 END"}

var organisationTable = customerTable[model.Organisation]{
	name: "organisations", columns: organisationColumns, scan: scanOrganisation,
	orders: map[repository.CustomerSortKey]customerOrder{
		repository.CustomersByName:     byText("name"),
		repository.CustomersByNumber:   byText("number"),
		repository.CustomersByCountry:  byText("country"),
		repository.CustomersByCity:     byText("city"),
		repository.CustomersByStreet:   byText("street"),
		repository.CustomersByValidity: byValidity,
	},
}

var contactTable = customerTable[model.Contact]{
	name: "contacts", columns: contactColumns, scan: scanContact,
	orders: map[repository.CustomerSortKey]customerOrder{
		repository.CustomersByName:         byText("name"),
		repository.CustomersByFirstName:    byText("first_name"),
		repository.CustomersByLastName:     byText("last_name"),
		repository.CustomersByEmail:        byText("email"),
		repository.CustomersByOrganisation: byText("(SELECT o.name FROM organisations o WHERE o.id = contacts.organisation_id)"),
		repository.CustomersByPortal:       {compared: "CASE WHEN user_id IS NULL THEN 1 ELSE 0 END"},
		repository.CustomersByAgent:        {compared: "CASE WHEN " + worksHere + " THEN 0 ELSE 1 END"},
		repository.CustomersByPhone:        byText("phone"),
		repository.CustomersByCountry:      byText("country"),
		repository.CustomersByCity:         byText("city"),
		repository.CustomersByStreet:       byText("street"),
		repository.CustomersByValidity:     byValidity,
	},
}

func (r *OrganisationRepository) List(
	ctx context.Context,
	filter repository.CustomerFilter,
) ([]*model.Organisation, uint, error) {
	var asked conditions

	if filter.NamesOnly {
		asked.say(filter.Words, saysOne("name", "number"))
	} else {
		asked.say(filter.Words, organisationSays(""))
	}

	if filter.ContactID != nil {
		asked.meet("id IN (SELECT organisation_id FROM contact_organisations WHERE contact_id = ?)", *filter.ContactID)
	}

	organisations, total, err := listCustomers(ctx, r.base, organisationTable, asked, filter)
	if err != nil {
		return nil, 0, err
	}

	if err := r.readDomains(ctx, organisations...); err != nil {
		return nil, 0, err
	}

	return organisations, total, nil
}

func (r *ContactRepository) List(ctx context.Context, filter repository.CustomerFilter) ([]*model.Contact, uint, error) {
	var asked conditions

	if filter.NamesOnly {
		asked.say(filter.Words, saysOne("name")+" OR "+writesFrom)
	} else {
		asked.say(filter.Words, contactSays)
	}

	if ids := filter.OrganisationIDs; len(ids) > 0 {
		asked.meet("id IN (SELECT contact_id FROM contact_organisations WHERE organisation_id IN "+marks(len(ids))+")",
			arguments(ids)...)
	}

	if len(filter.OrganisationWords) > 0 {
		var theirs conditions

		theirs.say(filter.OrganisationWords, organisationSays("o."))
		asked.meet(belongsToOne(theirs.together()), theirs.args...)
	}

	contacts, total, err := listCustomers(ctx, r.base, contactTable, asked, filter)
	if err != nil {
		return nil, 0, err
	}

	if err := r.readEmails(ctx, contacts...); err != nil {
		return nil, 0, err
	}

	if err := r.readOrganisations(ctx, contacts...); err != nil {
		return nil, 0, err
	}

	return contacts, total, nil
}

// contactSays is the condition that a contact says a word: in its title and its name, in
// what it is reached by, in its note, in an address it writes from, or in the name or the
// number of an organisation it belongs to.
var contactSays = saysOne("title", "name", "phone", "mobile", "fax", "street", "postal_code", "city", "country", "note") +
	" OR " + writesFrom + " OR " + belongsToOne(saysOne("o.name", "o.number"))

// writesFrom is the condition that a contact writes from an address holding a word; they
// are kept in lower case.
const writesFrom = "id IN (SELECT contact_id FROM contact_emails WHERE email LIKE ? ESCAPE '!')"

// organisationSays is the condition that an organisation says a word, its table going by
// an alias where it has one.
func organisationSays(alias string) string {
	columns := []string{"name", "number", "url", "street", "postal_code", "city", "country"}
	for i, column := range columns {
		columns[i] = alias + column
	}

	return saysOne(columns...)
}

// belongsToOne is the condition that a contact belongs to an organisation, o, that meets
// another.
func belongsToOne(condition string) string {
	return "id IN (SELECT b.contact_id FROM contact_organisations b JOIN organisations o ON o.id = b.organisation_id WHERE " +
		condition + ")"
}

// saysOne is the condition that one of the columns holds a word, whose pattern stands for
// every mark in it.
func saysOne(columns ...string) string {
	holds := make([]string, 0, len(columns))
	for _, column := range columns {
		holds = append(holds, "LOWER("+column+") LIKE ? ESCAPE '!'")
	}

	return strings.Join(holds, " OR ")
}

// conditions are what the rows of a listing meet, with what their marks stand for.
type conditions struct {
	where []string
	args  []any
}

func (c *conditions) meet(condition string, args ...any) {
	c.where = append(c.where, condition)
	c.args = append(c.args, args...)
}

// say adds for each of the words the condition that a row says it.
func (c *conditions) say(words []string, says string) {
	for _, word := range words {
		c.meet("("+says+")", slices.Repeat([]any{likePattern(word)}, strings.Count(says, "?"))...)
	}
}

// together is the condition that every one of them holds.
func (c *conditions) together() string {
	return strings.Join(c.where, " AND ")
}

// listCustomers reads the page a filter asks for of what meets the conditions, and counts
// what does altogether.
func listCustomers[T any](
	ctx context.Context,
	db base,
	table customerTable[T],
	asked conditions,
	filter repository.CustomerFilter,
) ([]*T, uint, error) {
	if filter.ValidOnly {
		asked.meet("valid = ?", true)
	}

	if len(filter.IDs) > 0 {
		asked.meet("id IN "+marks(len(filter.IDs)), arguments(filter.IDs)...)
	}

	where := ""
	if len(asked.where) > 0 {
		where = " WHERE " + asked.together()
	}

	var total uint

	if err := db.db.QueryRowContext(ctx,
		db.rebind("SELECT COUNT(*) FROM "+table.name+where), asked.args...).Scan(&total); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	order, ordered := customersInOrder(filter, table.orders)

	rows, err := db.db.QueryContext(ctx, db.rebind(
		"SELECT "+table.columns+" FROM "+table.name+where+" ORDER BY "+order+" LIMIT ? OFFSET ?"),
		slices.Concat(asked.args, ordered, []any{filter.Limit, (max(filter.Page, 1) - 1) * filter.Limit})...)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	found := make([]*T, 0)

	for rows.Next() {
		entry, scanErr := table.scan(rows)
		if scanErr != nil {
			return nil, 0, apperror.Internal(scanErr)
		}

		found = append(found, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	return found, total, nil
}

// customersInOrder is the ORDER BY a listing asks for with its arguments, chosen from what
// its rows can be compared by rather than written from it. Those alike in that come by
// name and then by id, so that no page shuffles between two reads.
func customersInOrder(
	filter repository.CustomerFilter,
	orders map[repository.CustomerSortKey]customerOrder,
) (string, []any) {
	direction := " ASC"
	if filter.Sort.Descending {
		direction = " DESC"
	}

	order, asked := orders[filter.Sort.By]
	if asked {
		by := order.compared + direction + ", LOWER(name), id"
		if order.last != "" {
			by = "CASE WHEN " + order.last + " THEN 1 ELSE 0 END, " + by
		}

		return by, nil
	}

	byName := "LOWER(name)" + direction + ", id"
	if len(filter.Words) == 0 {
		return byName, nil
	}

	var named conditions

	named.say(filter.Words, saysOne("name"))

	return "CASE WHEN " + named.together() + " THEN 0 ELSE 1 END, " + byName, named.args
}
