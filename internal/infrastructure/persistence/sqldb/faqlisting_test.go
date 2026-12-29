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

// A listing of articles is narrowed by the category they are filed under, by who
// may read them and by words, counted as it is narrowed, and ordered by what the
// list shows of them. Whatever it runs by and whichever way, articles alike in that
// come the one written last first, so that no page shuffles; an article for every
// language comes last by language and one of an account that is gone last by who
// wrote it, both ways round. The database and the store the service's own cases
// read are held to the same answers, but for whose name is another store's to say.
func TestArticlesAreNarrowedOrderedAndCounted(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	leaving, staying := twoAccounts(t, db)
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

	// Values no installation has, so that what ships has no part in the answers.
	const (
		printers, network   = uint(9001), uint(9002)
		anAccountThatIsGone = uint(9301)
	)

	stores := map[string]repository.FAQArticleRepository{
		"the database": sqldb.NewFAQArticleRepository(db, sqldb.DialectSQLite),
		"memory":       memory.NewFAQRepository().Articles(),
	}

	everybody := model.FAQVisibilities()

	for name, articles := range stores {
		t.Run(name, func(t *testing.T) {
			numbers := map[string]uint{}

			for _, written := range []struct {
				title, keywords, body, language string
				category                        uint
				visibility                      model.FAQVisibility
				retired                         bool
				hour                            int
				by                              uint
			}{
				{"toner", "smudge", "Shake the cartridge.", "en", printers, model.VisibilityInternal, false, 3, leaving.ID},
				{"Paper jam", "", "Open the flap, then pull.", "", printers, model.VisibilityPublic, false, 1, staying.ID},
				{"VPN", "remote", "Open the client.", "de", network, model.VisibilityExternal, false, 2, anAccountThatIsGone},
				{"Old driver", "", "100% gone.", "de", printers, model.VisibilityPublic, true, 4, leaving.ID},
			} {
				then := at.Add(time.Duration(written.hour) * time.Hour)

				stored, err := articles.Save(ctx, &model.FAQArticle{Title: written.title, Keywords: written.keywords,
					Body: written.body, Language: written.language, CategoryID: written.category, Visibility: written.visibility,
					Valid: !written.retired, CreatedAt: at, UpdatedAt: then, UpdatedBy: &written.by})
				if err != nil {
					t.Fatalf("write %s: %v", written.title, err)
				}

				numbers[written.title] = stored.ID
			}

			expect := func(says string, filter repository.FAQFilter, total uint, want ...string) {
				t.Helper()

				filter.Limit = cmp.Or(filter.Limit, 50)

				listed, found, err := articles.List(ctx, filter)
				if err != nil {
					t.Fatalf("%s: %v", says, err)
				}

				var titles []string
				for _, article := range listed {
					titles = append(titles, article.Title)
				}

				if !slices.Equal(titles, want) || found != total {
					t.Errorf("%s lists %q of %d, want %q of %d", says, titles, found, want, total)
				}
			}

			narrowed := func(says string, filter repository.FAQFilter, want ...string) {
				t.Helper()

				if filter.Visibilities == nil {
					filter.Visibilities = everybody
				}

				expect(says, filter, uint(len(want)), want...)

				counts, err := articles.Breakdown(ctx, filter)
				if err != nil {
					t.Fatalf("%s, counted: %v", says, err)
				}

				var counted uint
				for _, count := range counts {
					counted += count.Articles
				}

				if counted != uint(len(want)) {
					t.Errorf("%s are counted as %d, want %d: %+v", says, counted, len(want), counts)
				}
			}

			narrowed("everything", repository.FAQFilter{}, "Old driver", "toner", "VPN", "Paper jam")
			narrowed("what is still offered", repository.FAQFilter{ValidOnly: true}, "toner", "VPN", "Paper jam")
			narrowed("the network's", repository.FAQFilter{CategoryIDs: []uint{network}}, "VPN")
			narrowed("either category's", repository.FAQFilter{CategoryIDs: []uint{network, printers}, ValidOnly: true},
				"toner", "VPN", "Paper jam")
			narrowed("what anybody reads", repository.FAQFilter{Visibilities: []model.FAQVisibility{model.VisibilityPublic}},
				"Old driver", "Paper jam")
			narrowed("what nobody reads", repository.FAQFilter{Visibilities: []model.FAQVisibility{}})
			narrowed("two words, in the title and in the text", repository.FAQFilter{Words: []string{"JAM", "flap"}}, "Paper jam")
			narrowed("two words, in the keywords and in the title", repository.FAQFilter{Words: []string{"remote", "vpn"}}, "VPN")
			narrowed("one of two words", repository.FAQFilter{Words: []string{"toner", "vpn"}})
			narrowed("anything between two parts", repository.FAQFilter{Words: []string{"open*pull"}}, "Paper jam")
			narrowed("a sign that means anything to a database", repository.FAQFilter{Words: []string{"_"}})
			narrowed("a sign an article says", repository.FAQFilter{Words: []string{"100%"}}, "Old driver")
			narrowed("a number", repository.FAQFilter{Words: []string{fmt.Sprintf("%08d", numbers["VPN"])}}, "VPN")
			narrowed("a number and a word of another article", repository.FAQFilter{
				Words: []string{fmt.Sprintf("%08d", numbers["VPN"]), "toner"}})
			narrowed("a number no article can have", repository.FAQFilter{Words: []string{"99999999999999999999"}})
			narrowed("part of a number", repository.FAQFilter{Words: []string{"0000"}})
			narrowed("two by their ids", repository.FAQFilter{IDs: []uint{numbers["VPN"], numbers["Old driver"]}}, "Old driver", "VPN")
			narrowed("by its id what is no longer offered", repository.FAQFilter{IDs: []uint{numbers["Old driver"]}, ValidOnly: true})
			narrowed("by its id what is not for its reader", repository.FAQFilter{IDs: []uint{numbers["toner"]},
				Visibilities: []model.FAQVisibility{model.VisibilityPublic}})

			counts, err := articles.Breakdown(ctx, repository.FAQFilter{Visibilities: everybody, ValidOnly: true})
			if err != nil {
				t.Fatal(err)
			}

			if want := []model.FAQArticleCount{
				{CategoryID: printers, Articles: 2}, {CategoryID: network, Articles: 1},
			}; !slices.Equal(counts, want) {
				t.Errorf("the articles are counted as %+v, want %+v", counts, want)
			}

			for _, sort := range []struct {
				by            repository.FAQSortKey
				order         []uint
				rising, other []string
			}{
				{repository.FAQByChanged, nil,
					[]string{"Paper jam", "VPN", "toner", "Old driver"}, []string{"Old driver", "toner", "VPN", "Paper jam"}},
				{repository.FAQByNumber, nil,
					[]string{"toner", "Paper jam", "VPN", "Old driver"}, []string{"Old driver", "VPN", "Paper jam", "toner"}},
				{repository.FAQByTitle, nil,
					[]string{"Old driver", "Paper jam", "toner", "VPN"}, []string{"VPN", "toner", "Paper jam", "Old driver"}},
				{repository.FAQByLanguage, nil,
					[]string{"Old driver", "VPN", "toner", "Paper jam"}, []string{"toner", "Old driver", "VPN", "Paper jam"}},
				{repository.FAQByVisibility, nil,
					[]string{"toner", "VPN", "Old driver", "Paper jam"}, []string{"Old driver", "Paper jam", "VPN", "toner"}},
				{repository.FAQByCategory, []uint{network, printers},
					[]string{"VPN", "Old driver", "toner", "Paper jam"}, []string{"Old driver", "toner", "Paper jam", "VPN"}},
				{repository.FAQByChangedBy, nil,
					[]string{"Old driver", "toner", "Paper jam", "VPN"}, []string{"Paper jam", "Old driver", "toner", "VPN"}},
			} {
				asked := repository.FAQFilter{Visibilities: everybody,
					Sort: repository.FAQSort{By: sort.by, Order: sort.order, Ascending: true}}

				if sort.by == repository.FAQByChangedBy && name == "memory" {
					if _, _, err := articles.List(ctx, asked); err == nil {
						t.Error("the store in memory orders articles by a name it does not hold")
					}

					continue
				}

				expect(fmt.Sprintf("rising by %q", sort.by), asked, 4, sort.rising...)

				asked.Limit, asked.Page = 3, 2
				expect(fmt.Sprintf("the second page rising by %q", sort.by), asked, 4, sort.rising[3:]...)

				asked.Limit, asked.Page, asked.Sort.Ascending = 0, 0, false
				expect(fmt.Sprintf("by %q", sort.by), asked, 4, sort.other...)
			}

			if _, err := articles.Save(ctx, &model.FAQArticle{Title: "vpn", Body: "Written since.", CategoryID: network,
				Visibility: model.VisibilityInternal, Valid: true, CreatedAt: at, UpdatedAt: at.Add(5 * time.Hour)}); err != nil {
				t.Fatal(err)
			}

			for _, ascending := range []bool{true, false} {
				expect(fmt.Sprintf("two of one title, rising %t", ascending), repository.FAQFilter{Visibilities: everybody,
					CategoryIDs: []uint{network}, Sort: repository.FAQSort{By: repository.FAQByTitle, Ascending: ascending}},
					2, "vpn", "VPN")
			}
		})
	}
}
