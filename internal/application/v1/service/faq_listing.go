package service

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// FAQListFilter is what a listing of articles asks for.
type FAQListFilter struct {
	Search string

	// IDs asks for these articles.
	IDs []uint

	// CategoryID asks for what is filed under a category or under any below it, as
	// the category's line in a tree counts it.
	CategoryID uint

	// Valid leaves the retired articles out for whoever is shown them.
	Valid bool

	Sort repository.FAQSort

	Limit int
	Page  int
}

// faqSight is what a reader of the knowledge base is shown of it: the articles for
// whom, and only those still offered or the retired ones as well - and the
// language they look a name up in.
type faqSight struct {
	visibilities []model.FAQVisibility
	validOnly    bool
	language     string
}

// sightOf is what one of the staff is shown: articles for anybody, and the retired
// ones for whoever writes the knowledge base alone.
func sightOf(caller *Principal) faqSight {
	return faqSight{
		visibilities: model.FAQVisibilities(), validOnly: !writesFAQ(caller), language: languageOf(caller),
	}
}

// List is one page of the articles the caller is shown that the filter allows, in
// the order it says, and how many it allows altogether.
func (s *FAQApplicationService) List(
	ctx context.Context,
	caller *Principal,
	filter FAQListFilter,
) ([]*model.FAQArticle, uint, error) {
	return s.list(ctx, sightOf(caller), filter)
}

// Breakdown counts the articles a listing finds by the category each is filed
// under: what it finds for the caller, and no more.
func (s *FAQApplicationService) Breakdown(
	ctx context.Context,
	caller *Principal,
	filter FAQListFilter,
) ([]model.FAQArticleCount, error) {
	asked, err := s.asked(ctx, sightOf(caller), filter)
	if err != nil {
		return nil, err
	}

	return s.articles.Breakdown(ctx, asked)
}

func (s *FAQApplicationService) list(
	ctx context.Context,
	sight faqSight,
	filter FAQListFilter,
) ([]*model.FAQArticle, uint, error) {
	limit, err := pageAsked(cmp.Or(filter.Limit, model.MaxFAQArticlesListed), filter.Page)
	if err != nil {
		return nil, 0, err
	}

	if !slices.Contains(repository.FAQSortKeys(), filter.Sort.By) {
		return nil, 0, apperror.InvalidFields("sort")
	}

	asked, err := s.asked(ctx, sight, filter)
	if err != nil {
		return nil, 0, err
	}

	asked.Limit, asked.Page = limit, filter.Page

	return s.articles.List(ctx, asked)
}

// asked is what the repository is asked for a listing: a text as the words an
// article is searched for, a category as itself with every one below it, and an
// order by category as the reader looks their names up.
func (s *FAQApplicationService) asked(
	ctx context.Context,
	sight faqSight,
	filter FAQListFilter,
) (repository.FAQFilter, error) {
	asked := repository.FAQFilter{
		IDs: filter.IDs, Visibilities: sight.visibilities, ValidOnly: sight.validOnly || filter.Valid, Sort: filter.Sort,
	}

	if strings.TrimSpace(filter.Search) != "" {
		hook, err := configured(ctx, s.config, model.ConfigFAQHook)
		if err != nil {
			return asked, err
		}

		if asked.Words, err = searchedWords("q", unhooked(filter.Search, hook)); err != nil {
			return asked, err
		}
	}

	if filter.CategoryID == 0 && filter.Sort.By != repository.FAQByCategory {
		return asked, nil
	}

	categories, err := s.categories.GetAll(ctx)
	if err != nil {
		return asked, err
	}

	if filter.CategoryID != 0 {
		asked.CategoryIDs = withBelow(filter.CategoryID, categories)
	}

	names := make(map[uint]string, len(categories))
	for _, category := range categories {
		names[category.ID] = category.Name
	}

	asked.Sort.Order = inReadingOrder(names, sight.language)

	return asked, nil
}

// withBelow are the ids of a category and of every one below it - of one there is
// not itself alone, so that nothing is found under it rather than everything.
func withBelow(id uint, categories []*model.FAQCategory) []uint {
	found := []uint{id}

	for at := 0; at < len(found); at++ {
		for _, category := range categories {
			if category.ParentID != nil && *category.ParentID == found[at] && !slices.Contains(found, category.ID) {
				found = append(found, category.ID)
			}
		}
	}

	return found
}
