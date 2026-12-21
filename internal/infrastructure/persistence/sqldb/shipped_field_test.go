package sqldb_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// A new installation has the fields a help desk ships: a work order and a
// risk remark on tickets, a planned start and end that a ticket calendar reads
// and that are therefore internal, where a contact came from and what kind of
// organisation one is.
func TestANewInstallationHasTheShippedFields(t *testing.T) {
	ctx := context.Background()
	db := newTestDBWithKeys(t)

	fields, err := sqldb.NewDynamicFieldRepository(db, sqldb.DialectSQLite).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]*model.DynamicField{}
	for _, field := range fields {
		byName[field.Name] = field
	}

	for _, want := range []struct {
		name     string
		object   model.FieldObject
		kind     model.DynamicFieldType
		internal bool
	}{
		{"WorkOrder", model.FieldOnTicket, model.DynamicTextarea, false},
		{"RiskAssumptionRemark", model.FieldOnTicket, model.DynamicTextarea, false},
		{"PlanBegin", model.FieldOnTicket, model.DynamicDateTime, true},
		{"PlanEnd", model.FieldOnTicket, model.DynamicDateTime, true},
		{"Source", model.FieldOnContact, model.DynamicText, false},
		{"Type", model.FieldOnOrganisation, model.DynamicMultiselect, false},
	} {
		field := byName[want.name]
		if field == nil || field.Object != want.object || field.Type != want.kind || field.Internal != want.internal ||
			!field.Valid {
			t.Errorf("the shipped field %s is %+v; want a valid %s on %s, internal %v",
				want.name, field, want.kind, want.object, want.internal)
		}
	}

	if kinds := byName["Type"]; kinds == nil || len(kinds.Options) != 4 {
		t.Errorf("the organisation's type offers %+v; want the four kinds a help desk ships", kinds)
	}
}
