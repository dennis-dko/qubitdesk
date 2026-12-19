package sqldb_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A mail filter is kept whole over the real table - its conditions in order
// and every choice of its set - and written again whole; its name is its
// alone; and once deleted it is not found.
func TestAMailFilterIsKeptWholeInItsTable(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	filters := sqldb.NewMailFilterRepository(db, sqldb.DialectSQLite)
	queue, state, owner := uint(3), uint(5), uint(7)

	made, err := filters.Save(ctx, &model.MailFilter{
		Name: "Alerts", Comment: "From the monitoring", Valid: true, StopAfterMatch: true,
		Conditions: []model.MailCondition{
			{Header: "From", Pattern: "alerts@monitor.example", Address: true},
			{Header: "X-Spam-Flag", Pattern: "yes", Negate: true},
		},
		Set: model.MailFilterSet{QueueID: &queue, StateID: &state, PendingMinutes: 90, OwnerID: &owner},
	})
	if err != nil {
		t.Fatalf("save the filter: %v", err)
	}

	read, err := filters.GetByID(ctx, made.ID)
	if err != nil {
		t.Fatalf("read the filter back: %v", err)
	}

	if read.Name != "Alerts" || read.Comment != "From the monitoring" || !read.Valid || !read.StopAfterMatch ||
		len(read.Conditions) != 2 ||
		read.Conditions[0] != (model.MailCondition{Header: "From", Pattern: "alerts@monitor.example", Address: true}) ||
		read.Conditions[1] != (model.MailCondition{Header: "X-Spam-Flag", Pattern: "yes", Negate: true}) ||
		read.Set.QueueID == nil || *read.Set.QueueID != queue || read.Set.StateID == nil || *read.Set.StateID != state ||
		read.Set.PendingMinutes != 90 || read.Set.OwnerID == nil || *read.Set.OwnerID != owner ||
		read.Set.PriorityID != nil || read.Set.Ignore {
		t.Fatalf("the filter was read back as %+v", read)
	}

	read.Set = model.MailFilterSet{Ignore: true}
	read.Conditions = read.Conditions[:1]

	if _, err := filters.Update(ctx, read); err != nil {
		t.Fatalf("write the filter again: %v", err)
	}

	again, err := filters.GetByID(ctx, made.ID)
	if err != nil || len(again.Conditions) != 1 || !again.Set.Ignore || again.Set.QueueID != nil {
		t.Errorf("the filter written again reads %+v, %v", again, err)
	}

	_, err = filters.Save(ctx, &model.MailFilter{Name: "Alerts", Conditions: read.Conditions, Set: read.Set})
	if detail, ok := apperror.Detail(err); !ok || detail.Code != "mailFilterNameTaken" {
		t.Errorf("a second filter named Alerts answered %v, want mailFilterNameTaken", err)
	}

	if err := filters.Delete(ctx, made.ID); err != nil {
		t.Fatalf("delete the filter: %v", err)
	}

	if _, err := filters.GetByID(ctx, made.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("a deleted filter answered %v, want it not found", err)
	}

	listed, err := filters.List(ctx)
	if err != nil || len(listed) != 0 {
		t.Errorf("after the deletion the filters are %d, %v", len(listed), err)
	}
}
