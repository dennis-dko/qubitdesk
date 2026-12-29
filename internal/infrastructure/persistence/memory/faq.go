package memory

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// FAQRepository keeps the knowledge base in memory, its categories and its
// articles together, for the service tests.
type FAQRepository struct {
	mu          sync.Mutex
	categories  map[uint]model.FAQCategory
	articles    map[uint]model.FAQArticle
	nextGroup   uint
	nextArticle uint
}

// NewFAQRepository creates an empty knowledge base.
func NewFAQRepository() *FAQRepository {
	return &FAQRepository{
		categories: map[uint]model.FAQCategory{}, articles: map[uint]model.FAQArticle{}, nextGroup: 1, nextArticle: 1,
	}
}

// Categories is the repository's categories.
func (r *FAQRepository) Categories() repository.FAQCategoryRepository { return faqCategories{r} }

// Articles is the repository's articles.
func (r *FAQRepository) Articles() repository.FAQArticleRepository { return faqArticles{r} }

type faqCategories struct{ r *FAQRepository }

func (c faqCategories) GetAll(_ context.Context) ([]*model.FAQCategory, error) {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()

	categories := make([]*model.FAQCategory, 0, len(c.r.categories))
	for _, category := range c.r.categories {
		copied := category
		categories = append(categories, &copied)
	}

	slices.SortFunc(categories, func(a, b *model.FAQCategory) int { return strings.Compare(a.Name, b.Name) })

	return categories, nil
}

func (c faqCategories) GetByID(_ context.Context, id uint) (*model.FAQCategory, error) {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()

	category, ok := c.r.categories[id]
	if !ok {
		return nil, apperror.NotFound("faqcategory", strconv.FormatUint(uint64(id), 10))
	}

	return &category, nil
}

func (c faqCategories) Save(_ context.Context, category *model.FAQCategory) (*model.FAQCategory, error) {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()

	if c.taken(category.Name, 0) {
		return nil, apperror.Conflictf("a category named %q already exists", category.Name).
			WithCode("faqCategoryNameTaken", category.Name)
	}

	stored := *category
	stored.ID = c.r.nextGroup
	c.r.nextGroup++
	c.r.categories[stored.ID] = stored

	return &stored, nil
}

func (c faqCategories) Update(_ context.Context, category *model.FAQCategory) (*model.FAQCategory, error) {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()

	if _, ok := c.r.categories[category.ID]; !ok {
		return nil, apperror.NotFound("faqcategory", strconv.FormatUint(uint64(category.ID), 10))
	}

	if c.taken(category.Name, category.ID) {
		return nil, apperror.Conflictf("a category named %q already exists", category.Name).
			WithCode("faqCategoryNameTaken", category.Name)
	}

	c.r.categories[category.ID] = *category
	stored := c.r.categories[category.ID]

	return &stored, nil
}

func (c faqCategories) Delete(_ context.Context, id uint) error {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()

	if _, ok := c.r.categories[id]; !ok {
		return apperror.NotFound("faqcategory", strconv.FormatUint(uint64(id), 10))
	}

	delete(c.r.categories, id)

	return nil
}

func (c faqCategories) CountArticles(_ context.Context, id uint) (int, error) {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()

	count := 0

	for _, article := range c.r.articles {
		if article.CategoryID == id {
			count++
		}
	}

	return count, nil
}

func (c faqCategories) CountChildren(_ context.Context, id uint) (int, error) {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()

	count := 0

	for _, category := range c.r.categories {
		if category.ParentID != nil && *category.ParentID == id {
			count++
		}
	}

	return count, nil
}

func (c faqCategories) taken(name string, except uint) bool {
	for id, category := range c.r.categories {
		if id != except && category.Name == name {
			return true
		}
	}

	return false
}

type faqArticles struct{ r *FAQRepository }

// articleOrders compare two articles by what a listing can be ordered by here. Who
// wrote one last is ordered by a name another repository holds, and answering in
// some other order would pass for the right one.
var articleOrders = map[repository.FAQSortKey]func(sort repository.FAQSort, a, b *model.FAQArticle) int{
	repository.FAQByChanged: func(_ repository.FAQSort, a, b *model.FAQArticle) int { return byWriting(a, b) },
	repository.FAQByNumber:  func(_ repository.FAQSort, a, b *model.FAQArticle) int { return cmp.Compare(a.ID, b.ID) },
	repository.FAQByTitle: func(_ repository.FAQSort, a, b *model.FAQArticle) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	},
	repository.FAQByLanguage: func(_ repository.FAQSort, a, b *model.FAQArticle) int {
		return strings.Compare(a.Language, b.Language)
	},
	repository.FAQByVisibility: func(_ repository.FAQSort, a, b *model.FAQArticle) int {
		all := model.FAQVisibilities()

		return cmp.Compare(slices.Index(all, a.Visibility), slices.Index(all, b.Visibility))
	},
	repository.FAQByCategory: func(sort repository.FAQSort, a, b *model.FAQArticle) int {
		return cmp.Compare(slices.Index(sort.Order, a.CategoryID), slices.Index(sort.Order, b.CategoryID))
	},
}

// byWriting compares two articles by when each was written last, and by id where
// that was the same moment.
func byWriting(a, b *model.FAQArticle) int {
	return cmp.Or(a.UpdatedAt.Compare(b.UpdatedAt), cmp.Compare(a.ID, b.ID))
}

func (a faqArticles) List(_ context.Context, filter repository.FAQFilter) ([]*model.FAQArticle, uint, error) {
	compare, known := articleOrders[filter.Sort.By]
	if !known {
		return nil, 0, apperror.Internal(fmt.Errorf("the in-memory articles cannot be ordered by %q", filter.Sort.By))
	}

	found := a.allowed(filter)

	slices.SortFunc(found, func(x, y *model.FAQArticle) int {
		everyX, everyY := x.Language == "", y.Language == ""
		if filter.Sort.By == repository.FAQByLanguage && everyX != everyY {
			if everyX {
				return 1
			}

			return -1
		}

		if filter.Sort.Ascending {
			return cmp.Or(compare(filter.Sort, x, y), byWriting(y, x))
		}

		return cmp.Or(compare(filter.Sort, y, x), byWriting(y, x))
	})

	return page(found, filter.Page, filter.Limit), uint(len(found)), nil
}

func (a faqArticles) Breakdown(_ context.Context, filter repository.FAQFilter) ([]model.FAQArticleCount, error) {
	filed := map[uint]uint{}
	for _, article := range a.allowed(filter) {
		filed[article.CategoryID]++
	}

	counts := make([]model.FAQArticleCount, 0, len(filed))
	for _, category := range slices.Sorted(maps.Keys(filed)) {
		counts = append(counts, model.FAQArticleCount{CategoryID: category, Articles: filed[category]})
	}

	return counts, nil
}

// allowed is every article a filter allows, in no order it says.
func (a faqArticles) allowed(filter repository.FAQFilter) []*model.FAQArticle {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()

	found := make([]*model.FAQArticle, 0)

	for _, article := range a.r.articles {
		if !slices.Contains(filter.Visibilities, article.Visibility) || (filter.ValidOnly && !article.Valid) ||
			(len(filter.IDs) > 0 && !slices.Contains(filter.IDs, article.ID)) ||
			(len(filter.CategoryIDs) > 0 && !slices.Contains(filter.CategoryIDs, article.CategoryID)) ||
			slices.ContainsFunc(filter.Words, func(word string) bool { return !articleHolds(article, word) }) {
			continue
		}

		copied := article
		found = append(found, &copied)
	}

	return found
}

// articleHolds says whether an article says a word or goes by it as its number.
func articleHolds(article model.FAQArticle, word string) bool {
	if id, numbered := model.FAQNumbered(word); numbered && id == article.ID {
		return true
	}

	word = strings.ToLower(word)

	return holds(article.Title, word) || holds(article.Keywords, word) || holds(article.Body, word)
}

func (a faqArticles) Suggest(_ context.Context, words []string, limit int) ([]*model.FAQSuggestion, error) {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()

	counted := map[uint]int{}

	for id, article := range a.r.articles {
		for _, word := range words {
			switch {
			case !article.Valid:
			case strings.Contains(strings.ToLower(article.Title), word), strings.Contains(strings.ToLower(article.Keywords), word):
				counted[id] += model.FAQWordInTitle
			case strings.Contains(strings.ToLower(article.Body), word):
				counted[id] += model.FAQWordInText
			}
		}
	}

	found := slices.SortedFunc(maps.Keys(counted), func(x, y uint) int {
		return cmp.Or(counted[y]-counted[x], a.r.articles[y].UpdatedAt.Compare(a.r.articles[x].UpdatedAt), int(y)-int(x))
	})

	suggested := make([]*model.FAQSuggestion, 0, limit)

	for _, id := range found[:min(limit, len(found))] {
		suggested = append(suggested, &model.FAQSuggestion{ID: id, Title: a.r.articles[id].Title})
	}

	return suggested, nil
}

func (a faqArticles) GetByID(_ context.Context, id uint) (*model.FAQArticle, error) {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()

	article, ok := a.r.articles[id]
	if !ok {
		return nil, apperror.NotFound("faqarticle", strconv.FormatUint(uint64(id), 10))
	}

	return &article, nil
}

func (a faqArticles) Save(_ context.Context, article *model.FAQArticle) (*model.FAQArticle, error) {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()

	stored := *article
	stored.ID = a.r.nextArticle
	a.r.nextArticle++
	a.r.articles[stored.ID] = stored

	return &stored, nil
}

func (a faqArticles) Update(_ context.Context, article *model.FAQArticle) (*model.FAQArticle, error) {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()

	if _, ok := a.r.articles[article.ID]; !ok {
		return nil, apperror.NotFound("faqarticle", strconv.FormatUint(uint64(article.ID), 10))
	}

	a.r.articles[article.ID] = *article
	stored := a.r.articles[article.ID]

	return &stored, nil
}

func (a faqArticles) Delete(_ context.Context, id uint) error {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()

	if _, ok := a.r.articles[id]; !ok {
		return apperror.NotFound("faqarticle", strconv.FormatUint(uint64(id), 10))
	}

	delete(a.r.articles, id)

	return nil
}
