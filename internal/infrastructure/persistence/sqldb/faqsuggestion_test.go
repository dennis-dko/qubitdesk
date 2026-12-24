package sqldb_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// The articles that hold any of the words are suggested, the one that says most
// of them first: a word counts once for each article, for more in the title or
// the keywords than in the text alone, and among equals the latest written comes
// first. A retired article is suggested to nobody. The database and the store the
// service's own cases read are held to the same answers.
func TestArticlesAreSuggestedByTheWordsTheyHold(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	categories, err := sqldb.NewFAQCategoryRepository(db, sqldb.DialectSQLite).GetAll(ctx)
	if err != nil || len(categories) == 0 {
		t.Fatalf("the knowledge base ships no category: %v", err)
	}

	written := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

	for name, articles := range map[string]repository.FAQArticleRepository{
		"the database": sqldb.NewFAQArticleRepository(db, sqldb.DialectSQLite),
		"memory":       memory.NewFAQRepository().Articles(),
	} {
		t.Run(name, func(t *testing.T) {
			for place, article := range []model.FAQArticle{
				{Title: "Connecting the projector", Body: "Press the source button until the picture appears."},
				{Title: "Meeting rooms", Body: "Every room has a projector, and the projector has its own remote."},
				{Title: "Ärger mit Übersetzungen", Keywords: "wörterbuch", Body: "Ask the editors."},
				{Title: "Screens", Keywords: "projector, beamer", Body: "Which screen stands where."},
				{Title: "Old projector lamps", Body: "Gone."},
				{Title: "100% of a budget", Body: "What a budget is."},
				{Title: "Travel", Body: "Room 10 on the left keeps the train tickets."},
			} {
				article.Valid = article.Title != "Old projector lamps"
				article.CategoryID, article.Visibility = categories[0].ID, model.VisibilityInternal
				article.CreatedAt, article.UpdatedAt = written, written.Add(time.Duration(place)*time.Hour)

				if _, err := articles.Save(ctx, &article); err != nil {
					t.Fatalf("write %s: %v", article.Title, err)
				}
			}

			for _, asked := range []struct {
				says  string
				words []string
				most  int
				want  []string
			}{
				{"the title, the keywords and the text", []string{"projector"}, 10,
					[]string{"Screens", "Connecting the projector", "Meeting rooms"}},
				{"more words before fewer", []string{"projector", "picture"}, 10,
					[]string{"Connecting the projector", "Screens", "Meeting rooms"}},
				{"two words in the text alone before one", []string{"remote", "every", "button"}, 10,
					[]string{"Meeting rooms", "Connecting the projector"}},
				{"no more than asked for", []string{"projector"}, 2, []string{"Screens", "Connecting the projector"}},
				{"part of a longer word", []string{"übersetzung"}, 10, []string{"Ärger mit Übersetzungen"}},
				{"a keyword's umlaut", []string{"wörter"}, 10, []string{"Ärger mit Übersetzungen"}},
				{"a sign the database reads as any letters", []string{"0% o"}, 10, []string{"100% of a budget"}},
				{"what no article says", []string{"scanner"}, 10, nil},
				{"no words", nil, 10, nil},
			} {
				suggested, err := articles.Suggest(ctx, asked.words, asked.most)
				if err != nil {
					t.Fatalf("%s: %v", asked.says, err)
				}

				var titles []string
				for _, suggestion := range suggested {
					titles = append(titles, suggestion.Title)
				}

				if !slices.Equal(titles, asked.want) {
					t.Errorf("%s: %v suggested %q, want %q", asked.says, asked.words, titles, asked.want)
				}
			}
		})
	}
}
