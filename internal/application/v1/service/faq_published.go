package service

import (
	"context"
	"slices"
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// FAQReader is who reads the knowledge base from outside the staff: a customer
// signed in to the portal, or anybody at all.
type FAQReader bool

// The two readers outside the staff.
const (
	// Anybody reads what is public, signed in or not.
	Anybody FAQReader = false

	// Customer reads what is meant for customers signed in, and what is public.
	Customer FAQReader = true
)

// sight is what the reader is shown: never a retired article and never an internal
// one, whoever asks - the staff read those through List.
func (r FAQReader) sight() faqSight {
	if r == Customer {
		return faqSight{visibilities: []model.FAQVisibility{model.VisibilityExternal, model.VisibilityPublic}, validOnly: true}
	}

	return faqSight{visibilities: []model.FAQVisibility{model.VisibilityPublic}, validOnly: true}
}

// publishedSortKeys are what a listing for a reader outside the staff can be
// ordered by: what it shows them. Ordered by who may read an article or by who
// wrote it last, it would say so.
var publishedSortKeys = []repository.FAQSortKey{
	repository.FAQByChanged, repository.FAQByNumber, repository.FAQByTitle, repository.FAQByLanguage, repository.FAQByCategory,
}

// Published is one page of the articles the reader is shown that the filter allows,
// in the order it says, and how many it allows altogether.
func (s *FAQApplicationService) Published(
	ctx context.Context,
	reader FAQReader,
	filter FAQListFilter,
) ([]*model.FAQArticle, uint, error) {
	if !slices.Contains(publishedSortKeys, filter.Sort.By) {
		return nil, 0, apperror.InvalidFields("sort")
	}

	return s.list(ctx, reader.sight(), filter)
}

// PublishedArticle is one article the reader may read; any other is not found,
// as an article that is not there is not.
func (s *FAQApplicationService) PublishedArticle(
	ctx context.Context,
	reader FAQReader,
	id uint,
) (*model.FAQArticle, error) {
	article, err := s.articles.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if !article.Valid || !slices.Contains(reader.sight().visibilities, article.Visibility) {
		return nil, apperror.NotFound("faqarticle", strconv.FormatUint(uint64(id), 10))
	}

	return article, nil
}

// PublishedCategories are the categories the reader is shown: those holding an
// article they may read, and the ones above those, so that each can be named by
// its place in the tree. A category holding nothing they may read is not among
// them - its name alone can say more than an installation meant to publish.
func (s *FAQApplicationService) PublishedCategories(
	ctx context.Context,
	reader FAQReader,
) ([]*model.FAQCategory, error) {
	asked, err := s.asked(ctx, reader.sight(), FAQListFilter{})
	if err != nil {
		return nil, err
	}

	holding, err := s.articles.Breakdown(ctx, asked)
	if err != nil {
		return nil, err
	}

	all, err := s.categories.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	byID := make(map[uint]*model.FAQCategory, len(all))
	for _, category := range all {
		byID[category.ID] = category
	}

	shown := map[uint]bool{}

	for _, count := range holding {
		for id := &count.CategoryID; id != nil && !shown[*id]; {
			category, found := byID[*id]
			if !found {
				break
			}

			shown[*id] = true
			id = category.ParentID
		}
	}

	return slices.DeleteFunc(all, func(category *model.FAQCategory) bool { return !shown[category.ID] }), nil
}
