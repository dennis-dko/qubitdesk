package sqldb_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// What an agent was told leaves for the browsers once: the unsent ones are
// handed out the oldest first, and once marked sent they are not handed out
// again, while what was told stays for the agent to read.
func TestANotificationLeavesOnce(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	agent, _ := twoAccounts(t, db)
	printer := ticket(t, db, "2026111700000001", model.StateNew, nil, nil)
	sent := sqldb.NewNotificationRepository(db, sqldb.DialectSQLite)
	now := time.Now().UTC()

	if err := sent.Add(ctx, []model.Notification{
		{UserID: agent.ID, TicketID: printer, DefinitionID: 1, Subject: "New", Body: "Opened.", CreatedAt: now},
		{UserID: agent.ID, TicketID: printer, DefinitionID: 1, Subject: "Again", Body: "Changed.", CreatedAt: now},
	}); err != nil {
		t.Fatal(err)
	}

	unsent, err := sent.Unsent(ctx, 10)
	if err != nil || len(unsent) != 2 || unsent[0].Subject != "New" {
		t.Fatalf("the unsent read %+v, %v; want both, the oldest first", unsent, err)
	}

	if err := sent.MarkSent(ctx, []uint{unsent[0].ID, unsent[1].ID}); err != nil {
		t.Fatal(err)
	}

	if again, err := sent.Unsent(ctx, 10); err != nil || len(again) != 0 {
		t.Errorf("after both left the unsent read %+v, %v", again, err)
	}

	if mine, unread, err := sent.ForUser(ctx, agent.ID, 10); err != nil || len(mine) != 2 || unread != 2 {
		t.Errorf("the agent reads %d, %d unread, %v; want both still there to read", len(mine), unread, err)
	}
}

// A notification sent by mail as well waits with its address until the server
// takes it, as an answer by mail does: due once written, tried again later,
// sent or given up for good. It goes with its notification - when the ticket
// is deleted and when the agent is erased - on connections that hold the
// foreign keys, as PostgreSQL always does.
func TestANotificationByMailWaitsUntilItIsSent(t *testing.T) {
	ctx := context.Background()
	db := newTestDBWithKeys(t)
	agent, other := twoAccounts(t, db)
	printer := ticket(t, db, "2026111700000001", model.StateNew, nil, nil)
	scanner := ticket(t, db, "2026111700000002", model.StateNew, nil, nil)
	told := sqldb.NewNotificationRepository(db, sqldb.DialectSQLite)
	mails := sqldb.NewNotificationMailRepository(db, sqldb.DialectSQLite)
	now := time.Now().UTC().Truncate(time.Second)

	if err := told.Add(ctx, []model.Notification{
		{UserID: agent.ID, TicketID: printer, DefinitionID: 1, Subject: "New", Body: "Opened.", CreatedAt: now,
			MailTo: "agent@example.com"},
		{UserID: agent.ID, TicketID: printer, DefinitionID: 1, Subject: "Quiet", Body: "On screen.", CreatedAt: now},
		{UserID: other.ID, TicketID: scanner, DefinitionID: 1, Subject: "Scanner", Body: "Opened.", CreatedAt: now,
			MailTo: "other@example.com"},
	}); err != nil {
		t.Fatal(err)
	}

	due, err := mails.Due(ctx, now.Add(time.Second), 10)
	if err != nil || len(due) != 2 || due[0].To != "agent@example.com" || due[0].Notification.Subject != "New" ||
		due[1].Notification.Subject != "Scanner" || due[0].State() != model.SendingWaiting {
		t.Fatalf("due by mail: %+v (%v); want the two written with an address, the first first", due, err)
	}

	if err := mails.Retry(ctx, due[0].Notification.ID, 1, now.Add(time.Minute), "421 busy"); err != nil {
		t.Fatal(err)
	}

	if err := mails.Sent(ctx, due[1].Notification.ID, 1, now); err != nil {
		t.Fatal(err)
	}

	if again, _ := mails.Due(ctx, now.Add(time.Second), 10); len(again) != 0 {
		t.Errorf("a mail tried again later and one sent are due at once: %+v", again)
	}

	later, _ := mails.Due(ctx, now.Add(2*time.Minute), 10)
	if len(later) != 1 || later[0].Attempts != 1 || later[0].LastError != "421 busy" {
		t.Fatalf("due once its time came: %+v; want the agent's with its attempt and reason", later)
	}

	if err := mails.GiveUp(ctx, later[0].Notification.ID, 2, "550 no such user"); err != nil {
		t.Fatal(err)
	}

	if after, _ := mails.Due(ctx, now.Add(time.Hour), 10); len(after) != 0 {
		t.Errorf("a mail given up is due again: %+v", after)
	}

	if err := sqldb.NewTicketRepository(db, sqldb.DialectSQLite).Delete(ctx, scanner); err != nil {
		t.Fatalf("delete the scanner's ticket: %v", err)
	}

	if err := sqldb.NewUserRepository(db, sqldb.DialectSQLite).PurgeUser(ctx, agent.ID); err != nil {
		t.Fatalf("erase the agent: %v", err)
	}

	var left int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM notification_mails").Scan(&left); err != nil || left != 0 {
		t.Errorf("%d notifications by mail outlived their notifications (%v)", left, err)
	}
}
