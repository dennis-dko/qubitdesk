package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// FAQCategoryRepository keeps the knowledge base's categories.
type FAQCategoryRepository interface {
	GetAll(ctx context.Context) ([]*model.FAQCategory, error)
	GetByID(ctx context.Context, id uint) (*model.FAQCategory, error)
	Save(ctx context.Context, category *model.FAQCategory) (*model.FAQCategory, error)
	Update(ctx context.Context, category *model.FAQCategory) (*model.FAQCategory, error)
	Delete(ctx context.Context, id uint) error

	// CountArticles reports how many articles are filed under the category.
	CountArticles(ctx context.Context, id uint) (int, error)

	// CountChildren reports how many categories sit directly under this one.
	CountChildren(ctx context.Context, id uint) (int, error)
}

// FAQArticleRepository keeps the knowledge base's articles.
type FAQArticleRepository interface {
	// List is one page of the articles the filter allows, in the order it says, and
	// how many it allows altogether.
	List(ctx context.Context, filter FAQFilter) ([]*model.FAQArticle, uint, error)

	// Breakdown counts the articles the filter allows by the category they are filed
	// under, by its id. Its order and its page say nothing here.
	Breakdown(ctx context.Context, filter FAQFilter) ([]model.FAQArticleCount, error)

	// Suggest is at most limit of the articles still offered that hold any of the
	// words, given in lower case: the one whose words count for most first, each
	// word once at model.FAQWordInTitle or else at model.FAQWordInText, and the
	// latest written first among equals.
	Suggest(ctx context.Context, words []string, limit int) ([]*model.FAQSuggestion, error)
	GetByID(ctx context.Context, id uint) (*model.FAQArticle, error)
	Save(ctx context.Context, article *model.FAQArticle) (*model.FAQArticle, error)
	Update(ctx context.Context, article *model.FAQArticle) (*model.FAQArticle, error)
	Delete(ctx context.Context, id uint) error
}

// FAQFilter narrows a listing of articles.
type FAQFilter struct {
	// Words narrow it to articles that hold every one of them in the title, the
	// keywords or the text, case aside and not all in the same one, a word that is
	// an article's number finding that article as well. An asterisk in a word stands
	// for whatever is said there.
	Words []string

	// IDs narrow it to these articles, when given.
	IDs []uint

	// CategoryIDs narrow it to the articles filed under one of these, when given.
	CategoryIDs []uint

	// Visibilities are the ones the reader may see. None is no article: the
	// filter never widens to every visibility by being left empty.
	Visibilities []model.FAQVisibility

	// ValidOnly leaves the retired articles out.
	ValidOnly bool

	Sort FAQSort

	// Limit and Page choose the page: Limit articles, the first page being 1.
	Limit int
	Page  int
}

// FAQSort orders a listing of articles; the zero value is the article written last
// first. Ascending runs from the earliest moment, the lowest number, the first
// letter or the staff alone, and its absence the other way, as TicketSort's does.
type FAQSort struct {
	By        FAQSortKey
	Ascending bool

	// Order are the ids of every category in the order their names read, for a
	// listing ordered by them.
	Order []uint
}

// FAQSortKey is what a listing of articles is ordered by.
type FAQSortKey string

// What a listing of articles can be ordered by. A category is ordered by
// FAQSort.Order, a language by its code, who may read an article from the staff
// alone to anybody, and who wrote it last by the name shown for them. An article for
// every language, and one of an erased account, comes last whichever way the rest
// runs. Articles alike in it come the one written last first, and then by id, so
// that no page shuffles between two reads.
const (
	FAQByChanged    FAQSortKey = ""
	FAQByNumber     FAQSortKey = "number"
	FAQByTitle      FAQSortKey = "title"
	FAQByLanguage   FAQSortKey = "language"
	FAQByVisibility FAQSortKey = "visibility"
	FAQByCategory   FAQSortKey = "category"
	FAQByChangedBy  FAQSortKey = "changedBy"
)

// FAQSortKeys are what a listing of articles can be ordered by.
func FAQSortKeys() []FAQSortKey {
	return []FAQSortKey{
		FAQByChanged, FAQByNumber, FAQByTitle, FAQByLanguage, FAQByVisibility, FAQByCategory, FAQByChangedBy,
	}
}
