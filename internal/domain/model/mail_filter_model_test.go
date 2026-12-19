package model

import "testing"

// A condition looks for its expression anywhere in a header's value whatever
// its case, in any of the values a header has, in the text under "Body", and
// in what was read out of a message put together without its header; with
// Address it compares the addresses a header lists exactly; negated it holds
// where that does not, a header the message lacks included - and an expression
// that does not compile holds nowhere, negated or not.
func TestAMailConditionTestsWhatTheMessageSays(t *testing.T) {
	message := &InboundMail{
		From:    MailAddress{Name: "Jo Anne", Address: "joanne@example.com"},
		To:      []MailAddress{{Address: "desk@example.com"}, {Name: "Sales", Address: "sales@example.com"}},
		Subject: "Printer JAMS again",
		Body:    "The printer on the second floor jams on every page.",
		Header: map[string][]string{
			"Received": {"from relay.example.net", "from mx.example.org"},
			"List-Id":  {"Announcements <news.example.org>"},
		},
	}

	for _, c := range []struct {
		condition MailCondition
		holds     bool
	}{
		{MailCondition{Header: "Subject", Pattern: "printer jams"}, true},
		{MailCondition{Header: "subject", Pattern: "^Re:"}, false},
		{MailCondition{Header: "Received", Pattern: `mx\.example\.org`}, true},
		{MailCondition{Header: "list-id", Pattern: "news"}, true},
		{MailCondition{Header: "Body", Pattern: "second floor"}, true},
		{MailCondition{Header: "To", Pattern: "sales@"}, true},
		{MailCondition{Header: "From", Pattern: "anne@example.com"}, true},
		{MailCondition{Header: "From", Pattern: "anne@example.com", Address: true}, false},
		{MailCondition{Header: "From", Pattern: "JoAnne@Example.com", Address: true}, true},
		{MailCondition{Header: "To", Pattern: "sales@example.com", Address: true}, true},
		{MailCondition{Header: "X-Spam-Flag", Pattern: "yes"}, false},
		{MailCondition{Header: "X-Spam-Flag", Pattern: "yes", Negate: true}, true},
		{MailCondition{Header: "Subject", Pattern: "printer", Negate: true}, false},
		{MailCondition{Header: "Subject", Pattern: "printer(", Negate: true}, false},
		{MailCondition{Header: "Subject", Pattern: "printer("}, false},
	} {
		if got := c.condition.Holds(message); got != c.holds {
			t.Errorf("%+v holds: %v, want %v", c.condition, got, c.holds)
		}
	}
}

// A filter takes a message only where every one of its conditions holds, and
// one naming no condition takes none.
func TestAMailFilterTakesAMessageWhereEveryConditionHolds(t *testing.T) {
	message := &InboundMail{From: MailAddress{Address: "alerts@monitor.example"}, Subject: "CRITICAL: disk full"}

	both := MailFilter{Conditions: []MailCondition{
		{Header: "From", Pattern: "alerts@monitor.example", Address: true},
		{Header: "Subject", Pattern: "^critical"},
	}}
	if !both.Matches(message) {
		t.Error("a filter both of whose conditions hold does not take the message")
	}

	both.Conditions[1].Pattern = "^warning"
	if both.Matches(message) {
		t.Error("a filter one of whose conditions fails takes the message")
	}

	if (&MailFilter{}).Matches(message) {
		t.Error("a filter naming no condition takes the message")
	}
}

// A later filter's set lies over an earlier one's: what it names wins, what it
// leaves alone stays, its state brings its own wait, and an Ignore once given
// stays.
func TestALaterFiltersSetLiesOverAnEarlierOnes(t *testing.T) {
	one, two, three := uint(1), uint(2), uint(3)

	earlier := MailFilterSet{QueueID: &one, PriorityID: &one, StateID: &one, PendingMinutes: 60}
	later := MailFilterSet{PriorityID: &two, StateID: &three}

	got := earlier.Over(later)
	if got.QueueID != &one || got.PriorityID != &two || got.StateID != &three || got.PendingMinutes != 0 {
		t.Errorf("the sets lay over each other as %+v", got)
	}

	if !(MailFilterSet{Ignore: true}).Over(later).Ignore {
		t.Error("an Ignore given earlier did not stay")
	}

	if !(MailFilterSet{}).Empty() || later.Empty() || !(MailFilterSet{PendingMinutes: 5}).Empty() {
		t.Error("a set says it gives nothing where it gives something, or the other way round")
	}
}
