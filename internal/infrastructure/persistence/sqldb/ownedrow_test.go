package sqldb_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A saved search and a widget are there to be changed by the account they
// belong to alone, a shared search included, which everybody finds by its id:
// saving another's changes nothing, and saying it was saved would hide that.
func TestARowThatIsSomebodyElsesIsNotThereToChange(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	other, owner := twoAccounts(t, db)
	searches := sqldb.NewTicketSearchRepository(db, sqldb.DialectSQLite)
	widgets := sqldb.NewDashboardWidgetRepository(db, sqldb.DialectSQLite)

	search, err := searches.Save(ctx, &model.TicketSearch{UserID: owner.ID, Name: "Overdue", Shared: true})
	if err != nil {
		t.Fatalf("keep the search: %v", err)
	}

	widget, err := widgets.Save(ctx, &model.DashboardWidget{UserID: owner.ID, SearchID: search.ID, Title: "Too late"})
	if err != nil {
		t.Fatalf("keep the widget: %v", err)
	}

	search.UserID, search.Name = other.ID, "Mine now"
	if _, err := searches.Update(ctx, search); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("another account's shared search was saved and answered %v", err)
	}

	widget.UserID, widget.Title = other.ID, "Mine now"
	if _, err := widgets.Update(ctx, widget); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("another account's widget was saved and answered %v", err)
	}
}
