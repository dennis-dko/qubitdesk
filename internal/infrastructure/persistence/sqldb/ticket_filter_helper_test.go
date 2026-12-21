package sqldb_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// asked is a filter of one group asking every condition given.
func asked(conditions ...model.TicketCondition) model.TicketFilter {
	return model.TicketFilter{Groups: []model.TicketConditionGroup{{Conditions: conditions}}}
}

// idsIn is a condition taking a ticket naming one of the ids in field.
func idsIn(field model.TicketField, ids ...uint) model.TicketCondition {
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, strconv.FormatUint(uint64(id), 10))
	}

	return model.TicketCondition{Field: field, Operator: model.OperatorIn, Values: values}
}

// agent makes an account holding the shipped agent role, and answers its id.
func (tables ticketTables) agent(t *testing.T) uint {
	t.Helper()

	ctx := context.Background()

	role, err := sqldb.NewRoleRepository(tables.db, sqldb.DialectSQLite).GetByName(ctx, model.RoleTicketAgentBase)
	if err != nil {
		t.Fatal(err)
	}

	user, err := sqldb.NewUserRepository(tables.db, sqldb.DialectSQLite).Save(ctx,
		&model.User{Name: "Agnes", Email: "agnes@example.com", RoleID: role.ID})
	if err != nil {
		t.Fatal(err)
	}

	return user.ID
}

// yesNo is a condition asking whether field is so.
func yesNo(field model.TicketField, yes bool) model.TicketCondition {
	return model.TicketCondition{Field: field, Operator: model.OperatorIs, Values: []string{strconv.FormatBool(yes)}}
}
