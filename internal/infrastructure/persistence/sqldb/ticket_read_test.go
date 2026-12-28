package sqldb_test

import (
	"context"
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// The database answers what model.Reader.Misses answers, asked of every kind of
// article there is - for one ticket, for many at once and as a search - and the
// reader's moment is the same one in whichever zone it is written. What is
// marked read is read once, at the moment it was read first, and is one
// reader's alone.
func TestTheDatabaseCountsAsUnreadWhatTheRuleMisses(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	reader, colleague := twoAccounts(t, tables.db)

	since := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	reading := model.Reader{UserID: reader.ID, ReadUntil: since.In(time.FixedZone("east", 5*60*60))}

	quiet := tables.create(t, "Nothing new", since.Add(-time.Hour), 0)
	busy := tables.create(t, "Much written", since.Add(-time.Hour), 0)

	var missed []uint

	later := since.Add(24 * time.Hour)
	waiting := &model.ArticleSending{Attempts: 1, NextAttemptAt: &later, LastError: "421 try again later"}
	sent := &model.ArticleSending{Attempts: 1, SentAt: &later}
	turnedAway := &model.ArticleSending{Attempts: 1, LastError: "550 no such recipient"}

	for _, written := range []struct {
		what    string
		author  *uint
		at      time.Duration
		sending *model.ArticleSending
		opened  []uint
		missed  bool
	}{
		{"the reader's own", &reader.ID, time.Hour, nil, nil, false},
		{"the reader's own that waits to go out", &reader.ID, time.Hour, waiting, nil, false},
		{"the reader's own that went out", &reader.ID, time.Hour, sent, nil, false},
		{"the reader's own that was turned away", &reader.ID, time.Hour, turnedAway, nil, true},
		{"the reader's own, turned away and opened", &reader.ID, time.Hour, turnedAway, []uint{reader.ID}, false},
		{"a colleague's", &colleague.ID, 2 * time.Hour, nil, nil, true},
		{"nobody's", nil, 3 * time.Hour, nil, nil, true},
		{"one at the moment itself", &colleague.ID, 0, nil, nil, true},
		{"one from before", &colleague.ID, -time.Minute, nil, nil, false},
		{"one the reader opened", &colleague.ID, 4 * time.Hour, nil, []uint{reader.ID}, false},
		{"one the colleague opened", nil, 5 * time.Hour, nil, []uint{colleague.ID}, true},
	} {
		article := &model.Article{
			TicketID: busy.ID, Sender: model.SenderAgent, Channel: model.ChannelNote, Body: written.what,
			AuthorID: written.author, CreatedAt: since.Add(written.at), Sending: written.sending,
		}

		stored, err := tables.tickets.AddArticle(ctx, article, nil, nil, false, nil)
		if err != nil {
			t.Fatalf("write %s: %v", written.what, err)
		}

		for _, id := range written.opened {
			if err := tables.tickets.MarkRead(ctx, id, []uint{stored.ID}, since); err != nil {
				t.Fatalf("open %s: %v", written.what, err)
			}
		}

		if got := reading.Misses(stored, slices.Contains(written.opened, reader.ID)); got != written.missed {
			t.Errorf("the rule says %v of %s, want %v", got, written.what, written.missed)
		}

		if written.missed {
			missed = append(missed, stored.ID)
		}
	}

	if got, err := tables.tickets.UnreadArticles(ctx, reading, busy.ID); err != nil || !slices.Equal(got, missed) {
		t.Errorf("the ticket's unread articles are %v (%v), want %v", got, err, missed)
	}

	counted, err := tables.tickets.CountUnread(ctx, reading, []uint{quiet.ID, busy.ID})
	if err != nil || len(counted) != 1 || counted[busy.ID] != uint(len(missed)) {
		t.Errorf("the tickets hold %v unread articles (%v), want %d in the busy one alone", counted, err, len(missed))
	}

	found := func() []string {
		t.Helper()

		return searchTables{ticketTables: tables}.listed(t, repository.TicketFilter{UnreadBy: &reading})
	}

	if got := found(); !slices.Equal(got, []string{"Much written"}) {
		t.Errorf("the tickets with something unread are %q, want the busy one alone", got)
	}

	first := since.Add(24 * time.Hour)
	for _, at := range []time.Time{first, first.Add(time.Hour)} {
		if err := tables.tickets.MarkRead(ctx, reader.ID, append(slices.Clone(missed), 9999), at); err != nil {
			t.Fatalf("read them: %v", err)
		}
	}

	if got := found(); len(got) != 0 {
		t.Errorf("read to the end, %q still hold something unread", got)
	}

	if at := readAt(t, tables.db, missed[0], reader.ID); !at.Equal(first) {
		t.Errorf("an article read twice was read at %v, want the first time, %v", at, first)
	}

	others := model.Reader{UserID: colleague.ID, ReadUntil: since}
	if got, _ := tables.tickets.CountUnread(ctx, others, []uint{busy.ID}); got[busy.ID] != 6 {
		t.Errorf("the colleague has %d unread, want the reader's own five articles and nobody's", got[busy.ID])
	}
}

func readAt(t *testing.T, db *sql.DB, article, user uint) time.Time {
	t.Helper()

	var at time.Time
	if err := db.QueryRow("SELECT read_at FROM article_reads WHERE article_id = ? AND user_id = ?",
		article, user).Scan(&at); err != nil {
		t.Fatalf("read when article %d was read: %v", article, err)
	}

	return at
}

// What somebody has read goes with them, and what of a ticket has been read
// with the ticket: a row left behind would count for whoever is given the same
// id later.
func TestWhatWasReadGoesWithItsReaderAndItsTicket(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	leaving, staying := twoAccounts(t, tables.db)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	kept, deleted := tables.create(t, "Kept", at, 0), tables.create(t, "Deleted", at, 0)

	for _, ticket := range []*model.Ticket{kept, deleted} {
		articles, err := tables.tickets.Articles(ctx, ticket.ID)
		if err != nil {
			t.Fatal(err)
		}

		for _, user := range []*model.User{leaving, staying} {
			if err := tables.tickets.MarkRead(ctx, user.ID, []uint{articles[0].ID}, at); err != nil {
				t.Fatal(err)
			}
		}
	}

	read := func() (rows int) {
		t.Helper()

		if err := tables.db.QueryRow("SELECT COUNT(*) FROM article_reads").Scan(&rows); err != nil {
			t.Fatal(err)
		}

		return rows
	}

	if got := read(); got != 4 {
		t.Fatalf("%d reads are kept, want two tickets' by two accounts", got)
	}

	if err := tables.tickets.Delete(ctx, deleted.ID); err != nil {
		t.Fatal(err)
	}

	if got := read(); got != 2 {
		t.Errorf("%d reads are kept once a ticket is deleted, want the other ticket's two", got)
	}

	if err := sqldb.NewUserRepository(tables.db, sqldb.DialectSQLite).PurgeUser(ctx, leaving.ID); err != nil {
		t.Fatal(err)
	}

	if got := read(); got != 1 {
		t.Errorf("%d reads are kept once an account is erased, want the other account's one", got)
	}
}

// An account starts from the moment it is made, unless it is said where it
// starts, and reads back with that moment.
func TestAnAccountHasReadEverythingFromBeforeItWasMade(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)
	before := time.Now().Add(-time.Second)

	made, _ := twoAccounts(t, db)
	if made.ReadUntil.Before(before) || made.ReadUntil.After(time.Now().Add(time.Second)) {
		t.Errorf("an account made now starts reading at %v", made.ReadUntil)
	}

	earlier := time.Date(2026, 11, 30, 23, 30, 0, 0, time.FixedZone("west", -5*60*60))

	said, err := users.Save(ctx, &model.User{
		Name: "Said", Email: "said@example.com", RoleID: made.RoleID, ReadUntil: earlier,
	})
	if err != nil || !said.ReadUntil.Equal(earlier) {
		t.Errorf("an account said to start at %v starts at %v (%v)", earlier, said.ReadUntil, err)
	}
}

// An account from before anybody was asked what they had read starts at the
// update that asks: everything its installation holds counts as read.
func TestAnAccountFromBeforeStartsReadingAtTheUpdate(t *testing.T) {
	ctx := context.Background()
	db, before, after := splitChain(t, 20261230010000)

	before()

	if _, err := db.Exec("INSERT INTO users (name, email, role_id, password_hash) " +
		"SELECT 'Older', 'older@example.com', MIN(id), '' FROM roles"); err != nil {
		t.Fatal(err)
	}

	updated := time.Now()

	after()

	older, err := sqldb.NewUserRepository(db, sqldb.DialectSQLite).GetByEmail(ctx, "older@example.com")
	if err != nil || older.ReadUntil.Before(updated.Add(-time.Second)) || older.ReadUntil.After(time.Now()) {
		t.Errorf("the account starts reading at %+v (%v), want the update at %v", older, err, updated)
	}
}
