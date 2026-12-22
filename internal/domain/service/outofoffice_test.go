package service_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// An agent says when they will be away and who covers, reads it back as said -
// planned, not yet away - and takes it back again.
func TestAnAgentIsAwayForTheDaysItSaysAndCoveredByAColleague(t *testing.T) {
	f := newFixture(t)
	agents := f.role(t, "agent", model.PermTicketWrite)
	away := f.user(t, "away@example.com", agents.ID, false)
	colleague := f.user(t, "colleague@example.com", agents.ID, false)
	ctx := context.Background()

	start := model.CalendarDay(time.Now().AddDate(0, 0, 3))
	end := start.AddDate(0, 0, 7)

	user, err := f.userDomain.SetOutOfOffice(ctx, away.ID,
		&model.OutOfOffice{Start: start, End: end, SubstituteID: &colleague.ID}, "UTC")
	if err != nil {
		t.Fatalf("set the absence: %v", err)
	}

	period := user.OutOfOffice
	if period == nil || !period.Start.Equal(start) || !period.End.Equal(end) ||
		period.SubstituteID == nil || *period.SubstituteID != colleague.ID || period.SubstituteName != colleague.Name {
		t.Fatalf("the absence reads back as %+v, want %v to %v covered by %s", period, start, end, colleague.Name)
	}

	if user.AwayAt(time.Now(), "UTC") || user.OutOfOfficeAt(time.Now(), "UTC") == nil {
		t.Errorf("an absence three days ahead reads as away %v, standing %v; want planned: not away, standing",
			user.AwayAt(time.Now(), "UTC"), user.OutOfOfficeAt(time.Now(), "UTC"))
	}

	if !user.AwayAt(start.Add(12*time.Hour), "UTC") || !user.AwayAt(end.Add(12*time.Hour), "UTC") {
		t.Errorf("the account is not away on its first and its last day")
	}

	cleared, err := f.userDomain.SetOutOfOffice(ctx, away.ID, nil, "UTC")
	if err != nil {
		t.Fatalf("take the absence back: %v", err)
	}

	if cleared.OutOfOffice != nil {
		t.Errorf("the absence taken back still reads %+v", cleared.OutOfOffice)
	}
}

// What cannot hold is refused, and leaves the absence the account had as it was.
func TestAnAbsenceIsRefusedWhereItCannotHold(t *testing.T) {
	f := newFixture(t)
	agents := f.role(t, "agent", model.PermTicketWrite)
	portal := f.role(t, "portal", model.PermPortalUse)
	portal.UsageContext = model.UsageCustomer

	if _, err := f.roles.Update(context.Background(), portal); err != nil {
		t.Fatalf("make the portal role the customers': %v", err)
	}

	away := f.user(t, "away@example.com", agents.ID, false)
	customer := f.user(t, "customer@example.com", portal.ID, false)
	leaver := f.user(t, "leaver@example.com", agents.ID, false)
	colleague := f.user(t, "colleague@example.com", agents.ID, false)
	builtIn := f.user(t, "admin@local", agents.ID, true)
	ctx := context.Background()

	if _, err := f.userDomain.SetAccess(ctx, nil, leaver.ID, model.AccessDeactivated, nil, "UTC"); err != nil {
		t.Fatalf("take the leaver out of use: %v", err)
	}

	// The day in the zone the accounts keep here: for an hour or two after midnight
	// in Berlin it is not the machine's, and yesterday's was not over yet.
	today := model.CalendarDay(time.Now().UTC())
	standing := &model.OutOfOffice{Start: today, End: today.AddDate(0, 0, 2), SubstituteID: &colleague.ID}

	if _, err := f.userDomain.SetOutOfOffice(ctx, away.ID, standing, "UTC"); err != nil {
		t.Fatalf("set the standing absence: %v", err)
	}

	missing := uint(9999)

	for _, c := range []struct {
		name   string
		period model.OutOfOffice
		code   string
		field  string
	}{
		{"no first day", model.OutOfOffice{End: today}, "", "start"},
		{"no last day", model.OutOfOffice{Start: today}, "", "end"},
		{"ending before it begins", model.OutOfOffice{Start: today.AddDate(0, 0, 3), End: today.AddDate(0, 0, 2)},
			"outOfOfficeEndsBeforeItStarts", ""},
		{"over already", model.OutOfOffice{Start: today.AddDate(0, 0, -5), End: today.AddDate(0, 0, -1)},
			"outOfOfficeEndsInThePast", ""},
		{"covering for itself", model.OutOfOffice{Start: today, End: today, SubstituteID: &away.ID},
			"substituteIsTheAccount", ""},
		{"covered by nobody there is", model.OutOfOffice{Start: today, End: today, SubstituteID: &missing},
			"", "substituteId"},
		{"covered by a customer", model.OutOfOffice{Start: today, End: today, SubstituteID: &customer.ID},
			"substituteNotStaff", ""},
		{"covered by somebody out of use", model.OutOfOffice{Start: today, End: today, SubstituteID: &leaver.ID},
			"accountOutOfUse", ""},
		{"covered by the built-in administrator", model.OutOfOffice{Start: today, End: today, SubstituteID: &builtIn.ID},
			"substituteBuiltIn", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			period := c.period

			_, err := f.userDomain.SetOutOfOffice(ctx, away.ID, &period, "UTC")

			detail, ok := apperror.Detail(err)
			if !ok || detail.Code != c.code || (c.field != "" && !slices.Equal(detail.Fields, []string{c.field})) {
				t.Fatalf("got %v, want the refusal %q naming %q", err, c.code, c.field)
			}

			kept, err := f.users.GetByID(ctx, away.ID)
			if err != nil {
				t.Fatalf("read the account: %v", err)
			}

			if kept.OutOfOffice == nil || !kept.OutOfOffice.End.Equal(standing.End) {
				t.Errorf("the refused absence left %+v, want the standing one", kept.OutOfOffice)
			}
		})
	}
}

// The day an absence ends is the account's own: somebody in Los Angeles away
// until the 24th is still away while Berlin has the 25th, and somebody in Berlin
// is away from the first minute of their first day, while UTC has the day before.
func TestAnAbsenceIsReadInTheDaysTheAccountKeeps(t *testing.T) {
	period := &model.OutOfOffice{
		Start: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
	}

	for _, c := range []struct {
		zone string
		at   time.Time
		away bool
	}{
		{"America/Los_Angeles", time.Date(2026, 12, 25, 5, 0, 0, 0, time.UTC), true},
		{"UTC", time.Date(2026, 12, 25, 5, 0, 0, 0, time.UTC), false},
		{"Europe/Berlin", time.Date(2026, 12, 23, 23, 30, 0, 0, time.UTC), true},
		{"UTC", time.Date(2026, 12, 23, 23, 30, 0, 0, time.UTC), false},
	} {
		user := &model.User{Timezone: c.zone, OutOfOffice: period}

		if got := user.AwayAt(c.at, "UTC"); got != c.away {
			t.Errorf("in %s at %v the account is away %v, want %v", c.zone, c.at, got, c.away)
		}

		if standing := user.OutOfOfficeAt(c.at, "UTC") != nil; standing != (c.away || c.at.Before(period.Start)) {
			t.Errorf("in %s at %v the absence stands %v", c.zone, c.at, standing)
		}
	}
}

// Whoever covers is one of the staff in use, never the account itself, and
// never the built-in administrator, which is told nothing to cover for.
func TestOnlyColleaguesInUseCanCover(t *testing.T) {
	f := newFixture(t)
	agents := f.role(t, "agent", model.PermTicketWrite)
	portal := f.role(t, "portal", model.PermPortalUse)
	portal.UsageContext = model.UsageCustomer

	if _, err := f.roles.Update(context.Background(), portal); err != nil {
		t.Fatalf("make the portal role the customers': %v", err)
	}

	away := f.user(t, "away@example.com", agents.ID, false)
	f.user(t, "customer@example.com", portal.ID, false)
	leaver := f.user(t, "leaver@example.com", agents.ID, false)
	zoe := f.user(t, "zoe@example.com", agents.ID, false)
	adam := f.user(t, "adam@example.com", agents.ID, false)
	f.user(t, "admin@local", agents.ID, true)
	ctx := context.Background()

	if _, err := f.userDomain.SetAccess(ctx, nil, leaver.ID, model.AccessDeactivated, nil, "UTC"); err != nil {
		t.Fatalf("take the leaver out of use: %v", err)
	}

	substitutes, err := f.userDomain.Substitutes(ctx, away.ID)
	if err != nil {
		t.Fatalf("list the substitutes: %v", err)
	}

	got := make([]uint, 0, len(substitutes))
	for _, user := range substitutes {
		got = append(got, user.ID)
	}

	if want := []uint{adam.ID, zoe.ID}; !slices.Equal(got, want) {
		t.Errorf("the substitutes are %v, want %v: the colleagues in use by name", got, want)
	}
}

// A colleague taken out of use after being named stays named while the absence
// stands - moving its last day keeps them - and is not named afresh for one that
// is over.
func TestASubstituteNamedBeforeStaysWhereTheyWereNamed(t *testing.T) {
	f := newFixture(t)
	agents := f.role(t, "agent", model.PermTicketWrite)
	away := f.user(t, "away@example.com", agents.ID, false)
	colleague := f.user(t, "colleague@example.com", agents.ID, false)
	ctx := context.Background()

	today := model.CalendarDay(time.Now())

	if _, err := f.userDomain.SetOutOfOffice(ctx, away.ID,
		&model.OutOfOffice{Start: today, End: today.AddDate(0, 0, 2), SubstituteID: &colleague.ID}, "UTC"); err != nil {
		t.Fatalf("set the absence: %v", err)
	}

	if _, err := f.userDomain.SetAccess(ctx, nil, colleague.ID, model.AccessDeactivated, nil, "UTC"); err != nil {
		t.Fatalf("take the colleague out of use: %v", err)
	}

	moved, err := f.userDomain.SetOutOfOffice(ctx, away.ID,
		&model.OutOfOffice{Start: today, End: today.AddDate(0, 0, 4), SubstituteID: &colleague.ID}, "UTC")
	if err != nil {
		t.Fatalf("moving the last day with the substitute named before is refused: %v", err)
	}

	if moved.OutOfOffice == nil || moved.OutOfOffice.SubstituteID == nil || *moved.OutOfOffice.SubstituteID != colleague.ID {
		t.Errorf("the absence moved reads %+v, want the colleague still covering", moved.OutOfOffice)
	}

	if err := f.users.SetOutOfOffice(ctx, away.ID, &model.OutOfOffice{
		Start: today.AddDate(0, 0, -9), End: today.AddDate(0, 0, -7), SubstituteID: &colleague.ID,
	}); err != nil {
		t.Fatalf("leave an absence that is over: %v", err)
	}

	_, err = f.userDomain.SetOutOfOffice(ctx, away.ID,
		&model.OutOfOffice{Start: today, End: today, SubstituteID: &colleague.ID}, "UTC")
	if !refusedWith(err, "accountOutOfUse") {
		t.Errorf("naming the colleague for a new absence is answered %v, want accountOutOfUse", err)
	}
}
