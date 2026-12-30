package service_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/common"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// A correction made to a change as it was before another one is refused, whichever part
// of it that one was; sent with no version it is made, and so it is where the change has
// only been moved on, which is no part of what a form holds.
func TestACorrectionMadeToAnOlderVersionOfAChangeIsRefused(t *testing.T) {
	ctx := context.Background()
	w := newChangeWorld(t)
	very := func(class string) *uint { return ptr(w.value(class, "5-very-high")) }

	for part, meanwhile := range map[string]service.ChangeCommand{
		"the title":             {Title: ptr("Renew every certificate")},
		"the description":       {Description: ptr("Two servers.")},
		"the justification":     {Justification: ptr("They run out.")},
		"the manager":           {ManagerID: &w.admin.ID},
		"the builder":           {ClearBuilder: true},
		"the category":          {CategoryID: very(model.CatalogChangeCategory), PriorityID: ptr(w.value(model.CatalogChangePriority, "3-normal"))},
		"the impact":            {ImpactID: very(model.CatalogChangeImpact), PriorityID: ptr(w.value(model.CatalogChangePriority, "3-normal"))},
		"the priority":          {PriorityID: very(model.CatalogChangePriority)},
		"when it is wanted for": {RequestedAt: ptr(time.Date(2027, 1, 5, 8, 0, 0, 0, time.UTC))},
	} {
		change := w.writtenChange(t, "Renew the certificates", service.ChangeCommand{BuilderID: &w.admin.ID})
		opened := common.ChangeVersion(change)

		meanwhile.Version = opened
		if _, err := w.changes.Update(ctx, w.adminCaller, change.ID, meanwhile); err != nil {
			t.Fatalf("change %s: %v", part, err)
		}

		mine := service.ChangeCommand{Title: ptr("Renew the web server's certificate"), Version: opened}
		if _, err := w.changes.Update(ctx, w.adminCaller, change.ID, mine); !hasCode(err, "changedMeanwhile") {
			t.Errorf("once %s was changed, a correction of what it was before answered %v, want changedMeanwhile", part, err)
		}

		mine.Version = ""
		if corrected, err := w.changes.Update(ctx, w.adminCaller, change.ID, mine); err != nil || corrected.Title != *mine.Title {
			t.Errorf("the same correction sent with no version answered %+v, %v", corrected, err)
		}
	}

	change := w.writtenChange(t, "Renew the certificates", service.ChangeCommand{})
	opened := common.ChangeVersion(change)

	if _, err := w.changes.Update(ctx, w.adminCaller, change.ID,
		service.ChangeCommand{StateID: ptr(w.state("in-progress"))}); err != nil {
		t.Fatal(err)
	}

	if _, err := w.changes.Update(ctx, w.adminCaller, change.ID,
		service.ChangeCommand{Title: ptr("Renew one of them"), Version: opened}); err != nil {
		t.Errorf("a correction of a change that was only moved on answered %v, want it made", err)
	}
}

// The version of a change is one in whichever zone its moment is read: the answer to what
// made it holds the moment as it was sent, and a database hands it back in another.
func TestAChangeHasOneVersionInWhicheverZoneItIsRead(t *testing.T) {
	wanted := time.Date(2027, 1, 5, 8, 0, 0, 0, time.UTC)
	sent, read := &model.Change{Title: "Renew the certificates", RequestedAt: &wanted},
		&model.Change{Title: "Renew the certificates", RequestedAt: ptr(wanted.In(time.FixedZone("", 3600)))}

	if common.ChangeVersion(sent) != common.ChangeVersion(read) {
		t.Error("a change wanted for one moment has another version where the moment is read in another zone")
	}
}

// A correction that says nothing a change does not say already leaves it as it is: last
// changed when it was, and by whom.
func TestACorrectionThatChangesNothingLeavesTheChangeAsItWas(t *testing.T) {
	ctx := context.Background()
	w := newChangeWorld(t)
	wanted := time.Date(2027, 1, 5, 8, 0, 0, 0, time.UTC)
	change := w.writtenChange(t, "Renew the certificates", service.ChangeCommand{ManagerID: &w.admin.ID, RequestedAt: &wanted})

	later := change.ChangedAt.Add(time.Hour)
	w.changes.WithClock(func() time.Time { return later })

	same, err := w.changes.Update(ctx, w.adminCaller, change.ID, service.ChangeCommand{Title: ptr(" Renew the certificates "),
		ManagerID: &w.admin.ID, CategoryID: &change.CategoryID, StateID: &change.StateID,
		RequestedAt: ptr(wanted.In(time.FixedZone("", 3600)))})
	if err != nil || !same.ChangedAt.Equal(change.ChangedAt) {
		t.Errorf("saying the same again answered %+v (%v), want it last changed at %s", same, err, change.ChangedAt)
	}

	moved, err := w.changes.Update(ctx, w.adminCaller, change.ID, service.ChangeCommand{StateID: ptr(w.state("in-progress"))})
	if err != nil || !moved.ChangedAt.Equal(later) {
		t.Errorf("moving it on answered %+v (%v), want it last changed at %s", moved, err, later)
	}
}

// heldChangeReads holds every read of a change until a second one has come or a moment
// has passed; see heldRoleReads.
type heldChangeReads struct {
	repository.ChangeRepository

	reads atomic.Int32
	both  chan struct{}
}

func (r *heldChangeReads) GetByID(ctx context.Context, id uint) (*model.Change, error) {
	change, err := r.ChangeRepository.GetByID(ctx, id)

	if r.reads.Add(1) == 2 {
		close(r.both)
	}

	select {
	case <-r.both:
	case <-time.After(300 * time.Millisecond):
	}

	return change, err
}

// Two corrections at once of one version of a change: one is made and the other refused.
func TestTwoCorrectionsAtOnceOfOneVersionOfAChangeMakeOne(t *testing.T) {
	ctx := context.Background()
	w := newChangeWorld(t)
	change := w.writtenChange(t, "Renew the certificates", service.ChangeCommand{})
	opened := common.ChangeVersion(change)

	held := service.NewChangeApplicationService(&heldChangeReads{ChangeRepository: w.repo, both: make(chan struct{})},
		w.plans, w.catalog, w.users, w.roles, func(context.Context) string { return "UTC" })

	answers := make(chan error, 2)

	for _, title := range []string{"Renew one certificate", "Renew every certificate"} {
		go func() {
			_, err := held.Update(ctx, w.adminCaller, change.ID, service.ChangeCommand{Title: &title, Version: opened})
			answers <- err
		}()
	}

	first, second := <-answers, <-answers
	if (first == nil) == (second == nil) || (!hasCode(first, "changedMeanwhile") && !hasCode(second, "changedMeanwhile")) {
		t.Errorf("two corrections at once answered %v and %v, want one made and one refused as changedMeanwhile", first, second)
	}
}
