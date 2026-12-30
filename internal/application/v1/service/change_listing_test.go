package service_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// writtenChange makes a change of nothing but a title and what the command adds, and
// moves it along the states named.
func (w changeWorld) writtenChange(t *testing.T, title string, cmd service.ChangeCommand, steps ...string) *model.Change {
	t.Helper()

	cmd.Title = &title

	change, err := w.changes.Create(context.Background(), w.adminCaller, cmd)
	if err != nil {
		t.Fatalf("making %s: %v", title, err)
	}

	for _, step := range steps {
		if change, err = w.changes.Update(context.Background(), w.adminCaller, change.ID,
			service.ChangeCommand{StateID: ptr(w.value(model.CatalogChangeState, step))}); err != nil {
			t.Fatalf("moving %s to %s: %v", title, step, err)
		}
	}

	return change
}

// A listing of changes asks for what its reader has to see to: what is still open, what
// they manage or build, and what has a work order they still have to do - one they have
// done is not, however long the change it is in goes on, nor is any of a change that is
// over. Every state there is is counted, and says whether it ends a change.
func TestChangesAreListedByWhatTheirReaderHasToSeeTo(t *testing.T) {
	ctx := context.Background()
	w := newWorkOrderWorld(t)

	admin := &w.admin.ID
	firewall := w.writtenChange(t, "Patch the firewall", service.ChangeCommand{ManagerID: admin}, "in-progress", "successful")
	w.writtenChange(t, "Move the server room", service.ChangeCommand{BuilderID: admin}, "in-progress")
	certificates := w.writtenChange(t, "Renew the certificates", service.ChangeCommand{})

	given := func(change *model.Change) *model.WorkOrder {
		t.Helper()

		order, err := w.orders.Create(ctx, w.adminCaller, change.ID,
			service.WorkOrderCommand{Title: ptr("Do it"), AgentID: &w.agent.ID})
		if err != nil {
			t.Fatal(err)
		}

		return order
	}

	given(w.change)
	given(firewall)
	w.moved(t, given(certificates), "accepted", "ready", "in-progress", "closed")

	state := func(name string) uint { return w.value(model.CatalogChangeState, name) }
	nobody := &service.Principal{Permissions: model.AdminPermissions()}

	for says, asked := range map[string]struct {
		by     *service.Principal
		filter service.ChangeListFilter
		want   []string
	}{
		"everything": {w.adminCaller, service.ChangeListFilter{},
			[]string{"Move the server room", "Patch the firewall", "Renew the certificates", "Replace the core switch"}},
		"what is still open": {w.adminCaller, service.ChangeListFilter{Unfinished: true},
			[]string{"Move the server room", "Renew the certificates", "Replace the core switch"}},
		"what is still open of what was asked for or is done": {w.adminCaller, service.ChangeListFilter{Unfinished: true,
			StateIDs: []uint{state("requested"), state("successful")}},
			[]string{"Renew the certificates", "Replace the core switch"}},
		"what is still open of what is done": {w.adminCaller, service.ChangeListFilter{Unfinished: true,
			StateIDs: []uint{state("successful")}}, nil},
		"what the administrator manages or builds": {w.adminCaller, service.ChangeListFilter{Mine: true},
			[]string{"Move the server room", "Patch the firewall"}},
		"what the administrator still manages or builds": {w.adminCaller, service.ChangeListFilter{Mine: true, Unfinished: true},
			[]string{"Move the server room"}},
		"what is an agent's who manages none":  {w.caller(w.agent), service.ChangeListFilter{Mine: true}, nil},
		"what is a caller's who is no account": {nobody, service.ChangeListFilter{Mine: true}, nil},
		"what the agent has a work order in": {w.adminCaller, service.ChangeListFilter{AgentID: w.agent.ID},
			[]string{"Patch the firewall", "Renew the certificates", "Replace the core switch"}},
		"what the agent still has a work order to do in": {w.adminCaller,
			service.ChangeListFilter{AgentID: w.agent.ID, Unfinished: true}, []string{"Replace the core switch"}},
	} {
		changes, total, err := w.changes.List(ctx, asked.by, asked.filter)
		if err != nil {
			t.Fatalf("%s: %v", says, err)
		}

		var titles []string
		for _, change := range changes {
			titles = append(titles, change.Title)
		}

		slices.Sort(titles)

		if !slices.Equal(titles, asked.want) || total != uint(len(asked.want)) {
			t.Errorf("%s lists %q of %d, want %q", says, titles, total, asked.want)
		}

		standings, err := w.changes.Breakdown(ctx, asked.by, asked.filter)
		if err != nil {
			t.Fatalf("%s, counted: %v", says, err)
		}

		var counted uint
		for _, standing := range standings {
			counted += standing.Changes
		}

		if len(standings) != 10 || counted != total {
			t.Errorf("%s is counted as %d over %d state(s), want %d over the ten there are", says, counted, len(standings), total)
		}
	}

	standings, err := w.changes.Breakdown(ctx, w.adminCaller, service.ChangeListFilter{})
	if err != nil {
		t.Fatal(err)
	}

	said := map[uint]string{}
	for _, standing := range standings {
		said[standing.StateID] = fmt.Sprintf("%d %t", standing.Changes, standing.Ends)
	}

	for name, want := range map[string]string{
		"requested": "2 false", "pending-approval": "0 false", "approved": "0 false", "in-progress": "1 false",
		"pending-pir": "0 false", "successful": "1 true", "failed": "0 true", "canceled": "0 true", "retracted": "0 true",
		"rejected": "0 true",
	} {
		if said[state(name)] != want {
			t.Errorf("of the changes %s it says %q, want %q", name, said[state(name)], want)
		}
	}
}

// What a change picks from the general catalog is ordered by the word its reader is
// shown for it, which is another order in another language.
func TestChangesAreOrderedByTheWordsTheirReaderIsShown(t *testing.T) {
	ctx := context.Background()
	w := newChangeWorld(t)

	w.writtenChange(t, "asked for", service.ChangeCommand{})
	w.writtenChange(t, "under way", service.ChangeCommand{}, "in-progress")
	w.writtenChange(t, "done", service.ChangeCommand{}, "in-progress", "successful")

	for language, want := range map[string][]string{
		model.LanguageGerman:  {"asked for", "done", "under way"},
		model.LanguageEnglish: {"under way", "asked for", "done"},
	} {
		reader := &service.Principal{User: &model.User{ID: w.admin.ID, Language: language}, Permissions: model.AdminPermissions()}

		changes, _, err := w.changes.List(ctx, reader, service.ChangeListFilter{
			Sort: repository.ChangeSort{By: repository.ChangesByState, Ascending: true}})
		if err != nil {
			t.Fatal(err)
		}

		var titles []string
		for _, change := range changes {
			titles = append(titles, change.Title)
		}

		if !slices.Equal(titles, want) {
			t.Errorf("read in %s the changes come as %q by their state, want %q", language, titles, want)
		}
	}
}

// A change is looked for by the words it says and by its number, as the installation
// writes one; what a listing cannot be asked for is refused by the name it was asked by.
func TestAChangeIsFoundByItsWordsAndItsNumber(t *testing.T) {
	ctx := context.Background()
	w := newChangeWorld(t)

	w.writtenChange(t, "Patch the firewall", service.ChangeCommand{Justification: ptr("A hole was found.")})
	room := w.writtenChange(t, "Move the server room", service.ChangeCommand{Description: ptr("Down to the cellar.")})

	found := func(search string) []string {
		t.Helper()

		changes, _, err := w.changes.List(ctx, w.adminCaller, service.ChangeListFilter{Search: search})
		if err != nil {
			t.Fatalf("looking for %q: %v", search, err)
		}

		var titles []string
		for _, change := range changes {
			titles = append(titles, change.Title)
		}

		return titles
	}

	for search, want := range map[string][]string{
		"firewall hole": {"Patch the firewall"}, "CELLAR": {"Move the server room"}, "firewall cellar": nil,
		"Change#" + room.Number: {"Move the server room"}, "  ": {"Move the server room", "Patch the firewall"},
	} {
		if titles := found(search); !slices.Equal(titles, want) {
			t.Errorf("looking for %q finds %q, want %q", search, titles, want)
		}
	}

	_, _, err := w.changes.List(ctx, w.adminCaller, service.ChangeListFilter{Search: strings.Repeat("word ", 11)})
	invalidFields(t, err, "q")

	_, _, err = w.changes.List(ctx, w.adminCaller, service.ChangeListFilter{Sort: repository.ChangeSort{By: "colour"}})
	invalidFields(t, err, "sort")

	_, _, err = w.changes.List(ctx, w.adminCaller, service.ChangeListFilter{Limit: 201})
	invalidFields(t, err, "limit")

	_, err = w.changes.Breakdown(ctx, w.adminCaller, service.ChangeListFilter{Search: strings.Repeat("word ", 11)})
	invalidFields(t, err, "q")
}
