package sqldb_test

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// A listing of changes is narrowed by what each picked, by who manages, builds or
// works on it and by words, counted as it is narrowed, and ordered by what the list
// shows of them. Whatever it runs by and whichever way, changes alike in that come the
// one changed last first, so that no page shuffles, and one that says nothing there
// comes last both ways round: unmanaged, asked for by no moment, or not planned in
// every one of its work orders. The database and the store the service's own cases read
// are held to the same answers, but for whose name is another store's to say.
func TestChangesAreNarrowedOrderedAndCounted(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	leaving, staying := twoAccounts(t, db)
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

	// Values no installation has, so that what ships has no part in the answers.
	const (
		requested, running, done = uint(9001), uint(9002), uint(9003)
		low, middling, high      = uint(9101), uint(9102), uint(9103)
		toDo, over               = uint(9201), uint(9202)
		anAccountThatIsGone      = uint(9301)
	)

	inMemory := memory.NewWorkOrderRepository(nil)

	stores := map[string]struct {
		changes repository.ChangeRepository
		orders  repository.WorkOrderRepository
	}{
		"the database": {sqldb.NewChangeRepository(db, sqldb.DialectSQLite), sqldb.NewWorkOrderRepository(db, sqldb.DialectSQLite)},
		"memory":       {memory.NewChangeRepository(inMemory, nil, nil), inMemory},
	}

	on := func(day int) *time.Time {
		moment := time.Date(2027, 1, day, 20, 0, 0, 0, time.UTC)

		return &moment
	}

	for name, store := range stores {
		t.Run(name, func(t *testing.T) {
			ids := map[string]uint{}
			gone := anAccountThatIsGone

			for _, written := range []struct {
				title, description, justification string
				state, category, impact, priority uint
				manager, builder                  *uint
				requested                         *time.Time
				hour                              int
				orders                            []*model.WorkOrder
			}{
				{"Switch", "Swap it, overnight.", "Two outages in a month.", running, high, low, middling,
					&leaving.ID, &staying.ID, on(3), 1, []*model.WorkOrder{
						{Title: "Unplug", AgentID: &leaving.ID, StateID: toDo, PlannedStartAt: on(12), PlannedEndAt: on(14)},
						{Title: "Order", AgentID: &staying.ID, StateID: over, PlannedStartAt: on(10), PlannedEndAt: on(11)},
					}},
				{"audit", "", "100% of the rooms.", requested, low, high, high, &staying.ID, nil, nil, 3, []*model.WorkOrder{
					{Title: "Walk", AgentID: &staying.ID, StateID: toDo, PlannedStartAt: on(2), PlannedEndAt: on(29)},
					{Title: "Write", StateID: toDo},
				}},
				{"VPN", "A current gateway.", "It drops connections.", done, middling, middling, low, nil, &leaving.ID, on(1), 2,
					[]*model.WorkOrder{
						{Title: "Install", AgentID: &leaving.ID, StateID: over, PlannedStartAt: on(11), PlannedEndAt: on(13)},
					}},
				{"Backup", "", "", running, low, low, low, &gone, &gone, on(2), 4, nil},
			} {
				then := at.Add(time.Duration(written.hour) * time.Hour)

				stored, err := store.changes.Create(ctx, &model.Change{Title: written.title, Description: written.description,
					Justification: written.justification, StateID: written.state, CategoryID: written.category,
					ImpactID: written.impact, PriorityID: written.priority, ManagerID: written.manager, BuilderID: written.builder,
					RequestedAt: written.requested, CreatedAt: at, ChangedAt: then}, nil,
					func(id uint) string { return fmt.Sprintf("20261201%08d", id) })
				if err != nil {
					t.Fatalf("write %s: %v", written.title, err)
				}

				ids[written.title] = stored.ID

				for _, order := range written.orders {
					order.ChangeID, order.TypeID, order.CreatedAt, order.ChangedAt = stored.ID, 1, at, at

					if _, err := store.orders.Create(ctx, order); err != nil {
						t.Fatalf("write %s of %s: %v", order.Title, written.title, err)
					}
				}
			}

			expect := func(says string, filter repository.ChangeFilter, total uint, want ...string) {
				t.Helper()

				filter.Limit = cmp.Or(filter.Limit, 50)

				listed, found, err := store.changes.List(ctx, filter)
				if err != nil {
					t.Fatalf("%s: %v", says, err)
				}

				var titles []string
				for _, change := range listed {
					titles = append(titles, change.Title)
				}

				if !slices.Equal(titles, want) || found != total {
					t.Errorf("%s lists %q of %d, want %q of %d", says, titles, found, want, total)
				}
			}

			narrowed := func(says string, filter repository.ChangeFilter, want ...string) {
				t.Helper()

				expect(says, filter, uint(len(want)), want...)

				counts, err := store.changes.Breakdown(ctx, filter)
				if err != nil {
					t.Fatalf("%s, counted: %v", says, err)
				}

				var counted uint
				for _, count := range counts {
					counted += count.Changes
				}

				if counted != uint(len(want)) {
					t.Errorf("%s are counted as %d, want %d: %+v", says, counted, len(want), counts)
				}
			}

			narrowed("everything", repository.ChangeFilter{}, "Backup", "audit", "VPN", "Switch")
			narrowed("what is running", repository.ChangeFilter{StateIDs: []uint{running}}, "Backup", "Switch")
			narrowed("either state", repository.ChangeFilter{StateIDs: []uint{done, requested}}, "audit", "VPN")
			narrowed("a category", repository.ChangeFilter{CategoryIDs: []uint{low}}, "Backup", "audit")
			narrowed("an impact", repository.ChangeFilter{ImpactIDs: []uint{low}}, "Backup", "Switch")
			narrowed("a priority", repository.ChangeFilter{PriorityIDs: []uint{low}}, "Backup", "VPN")
			narrowed("a category and an impact", repository.ChangeFilter{CategoryIDs: []uint{low}, ImpactIDs: []uint{low}}, "Backup")
			narrowed("two by their ids", repository.ChangeFilter{IDs: []uint{ids["VPN"], ids["Switch"]}}, "VPN", "Switch")

			narrowed("what an account manages", repository.ChangeFilter{ManagerID: staying.ID}, "audit")
			narrowed("what an account builds", repository.ChangeFilter{BuilderID: staying.ID}, "Switch")
			narrowed("what an account does either of", repository.ChangeFilter{ManagerOrBuilderID: staying.ID}, "audit", "Switch")
			narrowed("what an account works on", repository.ChangeFilter{AgentID: staying.ID}, "audit", "Switch")
			narrowed("what an account still has to do", repository.ChangeFilter{AgentID: staying.ID, AgentStateIDs: []uint{toDo}},
				"audit")
			narrowed("what an account has done", repository.ChangeFilter{AgentID: leaving.ID, AgentStateIDs: []uint{over}}, "VPN")

			narrowed("two words, in the title and in the reason", repository.ChangeFilter{Words: []string{"SWITCH", "outages"}},
				"Switch")
			narrowed("a word of the description", repository.ChangeFilter{Words: []string{"gateway"}}, "VPN")
			narrowed("one of two words", repository.ChangeFilter{Words: []string{"switch", "gateway"}})
			narrowed("anything between two parts", repository.ChangeFilter{Words: []string{"swap*overnight"}}, "Switch")
			narrowed("a sign that means anything to a database", repository.ChangeFilter{Words: []string{"_"}})
			narrowed("a sign a change says", repository.ChangeFilter{Words: []string{"100%"}}, "audit")
			narrowed("a number", repository.ChangeFilter{Words: []string{fmt.Sprintf("20261201%08d", ids["VPN"])}}, "VPN")
			narrowed("part of every number", repository.ChangeFilter{Words: []string{"20261201"}}, "Backup", "audit", "VPN", "Switch")

			counts, err := store.changes.Breakdown(ctx, repository.ChangeFilter{ImpactIDs: []uint{low, high}})
			if err != nil {
				t.Fatal(err)
			}

			if want := []model.ChangeCount{{StateID: requested, Changes: 1}, {StateID: running, Changes: 2}}; !slices.Equal(counts, want) {
				t.Errorf("the changes are counted as %+v, want %+v", counts, want)
			}

			scale := []uint{low, middling, high}

			for _, sort := range []struct {
				by            repository.ChangeSortKey
				order         []uint
				rising, other []string
			}{
				{repository.ChangesByChanged, nil,
					[]string{"Switch", "VPN", "audit", "Backup"}, []string{"Backup", "audit", "VPN", "Switch"}},
				{repository.ChangesByNumber, nil,
					[]string{"Switch", "audit", "VPN", "Backup"}, []string{"Backup", "VPN", "audit", "Switch"}},
				{repository.ChangesByTitle, nil,
					[]string{"audit", "Backup", "Switch", "VPN"}, []string{"VPN", "Switch", "Backup", "audit"}},
				{repository.ChangesByState, []uint{requested, running, done},
					[]string{"audit", "Backup", "Switch", "VPN"}, []string{"VPN", "Backup", "Switch", "audit"}},
				{repository.ChangesByPriority, scale,
					[]string{"Backup", "VPN", "Switch", "audit"}, []string{"audit", "Switch", "Backup", "VPN"}},
				{repository.ChangesByCategory, scale,
					[]string{"Backup", "audit", "VPN", "Switch"}, []string{"Switch", "VPN", "Backup", "audit"}},
				{repository.ChangesByImpact, scale,
					[]string{"Backup", "Switch", "VPN", "audit"}, []string{"audit", "VPN", "Backup", "Switch"}},
				{repository.ChangesByManager, nil,
					[]string{"Switch", "audit", "Backup", "VPN"}, []string{"audit", "Switch", "Backup", "VPN"}},
				{repository.ChangesByBuilder, nil,
					[]string{"VPN", "Switch", "Backup", "audit"}, []string{"Switch", "VPN", "Backup", "audit"}},
				{repository.ChangesByRequested, nil,
					[]string{"VPN", "Backup", "Switch", "audit"}, []string{"Switch", "Backup", "VPN", "audit"}},
				{repository.ChangesByPlannedStart, nil,
					[]string{"Switch", "VPN", "Backup", "audit"}, []string{"VPN", "Switch", "Backup", "audit"}},
				{repository.ChangesByPlannedEnd, nil,
					[]string{"VPN", "Switch", "Backup", "audit"}, []string{"Switch", "VPN", "Backup", "audit"}},
				{repository.ChangesByWorkOrders, nil,
					[]string{"Backup", "VPN", "audit", "Switch"}, []string{"audit", "Switch", "VPN", "Backup"}},
			} {
				asked := repository.ChangeFilter{Sort: repository.ChangeSort{By: sort.by, Order: sort.order, Ascending: true}}

				if name == "memory" && (sort.by == repository.ChangesByManager || sort.by == repository.ChangesByBuilder) {
					if _, _, err := store.changes.List(ctx, asked); err == nil {
						t.Errorf("the store in memory orders changes by %q, a name it does not hold", sort.by)
					}

					continue
				}

				expect(fmt.Sprintf("rising by %q", sort.by), asked, 4, sort.rising...)

				asked.Limit, asked.Page = 3, 2
				expect(fmt.Sprintf("the second page rising by %q", sort.by), asked, 4, sort.rising[3:]...)

				asked.Limit, asked.Page, asked.Sort.Ascending = 0, 0, false
				expect(fmt.Sprintf("by %q", sort.by), asked, 4, sort.other...)
			}

			if err := store.changes.Delete(ctx, ids["Switch"]); err != nil {
				t.Fatal(err)
			}

			if left, err := store.orders.OfChanges(ctx, []uint{ids["Switch"]}); err != nil || len(left) != 0 {
				t.Errorf("a deleted change leaves %d work order(s) (%v)", len(left), err)
			}
		})
	}
}
