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

// A listing of items is narrowed by their class, by either of their states and by
// words, counted as it is narrowed, and ordered by what the list shows of them.
// Whatever it runs by and whichever way, items alike in that come by name, so that
// no page shuffles; an item of an account that is gone comes last by who changed
// it, both ways round. The database and the store the service's own cases read are
// held to the same answers, but for whose name is another store's to say.
func TestItemsAreNarrowedOrderedAndCounted(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	leaving, staying := twoAccounts(t, db)
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

	// Values no installation has, so that what ships has no part in the answers.
	const (
		computers, places   = uint(9001), uint(9002)
		inProduction, sold  = uint(9101), uint(9102)
		working, broken     = uint(9201), uint(9202)
		anAccountThatIsGone = uint(9301)
	)

	stores := map[string]repository.ConfigItemRepository{
		"the database": sqldb.NewConfigItemRepository(db, sqldb.DialectSQLite),
		"memory":       memory.NewConfigItemRepository(memory.NewClassDefinitionRepository()),
	}

	for name, items := range stores {
		t.Run(name, func(t *testing.T) {
			ids := map[string]uint{}

			for _, made := range []struct {
				name                        string
				class, deployment, incident uint
				hour                        int
				by                          uint
			}{
				{"beta", computers, inProduction, working, 3, leaving.ID},
				{"Alpha", places, inProduction, broken, 1, staying.ID},
				{"gamma", computers, sold, working, 2, anAccountThatIsGone},
				{"Delta", computers, inProduction, broken, 4, leaving.ID},
			} {
				then := at.Add(time.Duration(made.hour) * time.Hour)

				kept, err := items.Create(ctx, &model.ConfigItem{ClassID: made.class, CreatedAt: then, CreatedBy: made.by},
					&model.ConfigItemVersion{Name: made.name, DeploymentStateID: made.deployment, IncidentStateID: made.incident,
						CreatedAt: then, CreatedBy: made.by},
					func(id uint) string { return fmt.Sprintf("%08d", id) })
				if err != nil {
					t.Fatalf("make %s: %v", made.name, err)
				}

				ids[made.name] = kept.ID
			}

			expect := func(says string, filter repository.ConfigItemFilter, total uint, want ...string) {
				t.Helper()

				filter.Limit = cmp.Or(filter.Limit, 50)

				listed, found, err := items.List(ctx, filter)
				if err != nil {
					t.Fatalf("%s: %v", says, err)
				}

				var names []string
				for _, item := range listed {
					names = append(names, item.Name)
				}

				if !slices.Equal(names, want) || found != total {
					t.Errorf("%s lists %q of %d, want %q of %d", says, names, found, want, total)
				}
			}

			narrowed := func(says string, filter repository.ConfigItemFilter, want ...string) {
				t.Helper()

				expect(says, filter, uint(len(want)), want...)

				counts, err := items.Breakdown(ctx, filter)
				if err != nil {
					t.Fatalf("%s, counted: %v", says, err)
				}

				var counted uint
				for _, count := range counts {
					counted += count.Items
				}

				if counted != uint(len(want)) {
					t.Errorf("%s are counted as %d, want %d: %+v", says, counted, len(want), counts)
				}
			}

			narrowed("everything", repository.ConfigItemFilter{}, "Alpha", "beta", "Delta", "gamma")
			narrowed("the computers", repository.ConfigItemFilter{ClassIDs: []uint{computers}}, "beta", "Delta", "gamma")
			narrowed("what is in production", repository.ConfigItemFilter{DeploymentStateIDs: []uint{inProduction}},
				"Alpha", "beta", "Delta")
			narrowed("what is broken", repository.ConfigItemFilter{IncidentStateIDs: []uint{broken}}, "Alpha", "Delta")
			narrowed("what is in either state", repository.ConfigItemFilter{IncidentStateIDs: []uint{broken, working}},
				"Alpha", "beta", "Delta", "gamma")
			narrowed("a broken computer with an E", repository.ConfigItemFilter{ClassIDs: []uint{computers},
				DeploymentStateIDs: []uint{inProduction}, IncidentStateIDs: []uint{broken}, Words: []string{"E"}}, "Delta")
			narrowed("what holds two words, the last first", repository.ConfigItemFilter{Words: []string{"TA", "de"}}, "Delta")
			narrowed("a word of its name and one of its number", repository.ConfigItemFilter{Words: []string{"000", "bet"}}, "beta")
			narrowed("what holds one of two words", repository.ConfigItemFilter{Words: []string{"delta", "beta"}})
			narrowed("anything between two parts", repository.ConfigItemFilter{Words: []string{"a*a"}}, "Alpha", "gamma")
			narrowed("a sign that means anything to a database", repository.ConfigItemFilter{Words: []string{"_"}})
			narrowed("a sold computer that is broken", repository.ConfigItemFilter{DeploymentStateIDs: []uint{sold},
				IncidentStateIDs: []uint{broken}})
			narrowed("two by their ids", repository.ConfigItemFilter{IDs: []uint{ids["gamma"], ids["Alpha"]}}, "Alpha", "gamma")
			narrowed("by its id one of another class", repository.ConfigItemFilter{IDs: []uint{ids["Alpha"]}, ClassIDs: []uint{computers}})

			counts, err := items.Breakdown(ctx, repository.ConfigItemFilter{})
			if err != nil {
				t.Fatal(err)
			}

			if want := []model.ConfigItemCount{
				{ClassID: computers, DeploymentStateID: inProduction, IncidentStateID: working, Items: 1},
				{ClassID: computers, DeploymentStateID: inProduction, IncidentStateID: broken, Items: 1},
				{ClassID: computers, DeploymentStateID: sold, IncidentStateID: working, Items: 1},
				{ClassID: places, DeploymentStateID: inProduction, IncidentStateID: broken, Items: 1},
			}; !slices.Equal(counts, want) {
				t.Errorf("the items are counted as %+v, want %+v", counts, want)
			}

			for _, sort := range []struct {
				by          repository.ConfigItemSortKey
				order       []uint
				first, last []string
			}{
				{repository.ItemsByName, nil,
					[]string{"Alpha", "beta", "Delta", "gamma"}, []string{"gamma", "Delta", "beta", "Alpha"}},
				{repository.ItemsByNumber, nil,
					[]string{"beta", "Alpha", "gamma", "Delta"}, []string{"Delta", "gamma", "Alpha", "beta"}},
				{repository.ItemsByClass, []uint{places, computers},
					[]string{"Alpha", "beta", "Delta", "gamma"}, []string{"beta", "Delta", "gamma", "Alpha"}},
				{repository.ItemsByDeploymentState, []uint{sold, inProduction},
					[]string{"gamma", "Alpha", "beta", "Delta"}, []string{"Alpha", "beta", "Delta", "gamma"}},
				{repository.ItemsByIncidentState, []uint{working, broken},
					[]string{"beta", "gamma", "Alpha", "Delta"}, []string{"Alpha", "Delta", "beta", "gamma"}},
				{repository.ItemsByChanged, nil,
					[]string{"Alpha", "gamma", "beta", "Delta"}, []string{"Delta", "beta", "gamma", "Alpha"}},
				{repository.ItemsByChangedBy, nil,
					[]string{"beta", "Delta", "Alpha", "gamma"}, []string{"Alpha", "beta", "Delta", "gamma"}},
			} {
				asked := repository.ConfigItemFilter{Sort: repository.ConfigItemSort{By: sort.by, Order: sort.order}}

				if sort.by == repository.ItemsByChangedBy && name == "memory" {
					if _, _, err := items.List(ctx, asked); err == nil {
						t.Error("the store in memory orders items by a name it does not hold")
					}

					continue
				}

				expect(fmt.Sprintf("by %q", sort.by), asked, 4, sort.first...)

				asked.Limit, asked.Page = 2, 2
				expect(fmt.Sprintf("the second page by %q", sort.by), asked, 4, sort.first[2:]...)

				asked.Limit, asked.Page, asked.Sort.Descending = 0, 0, true
				expect(fmt.Sprintf("by %q turned round", sort.by), asked, 4, sort.last...)
			}
		})
	}
}
