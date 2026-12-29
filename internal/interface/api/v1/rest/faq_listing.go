package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// FAQArticleListResponse is a page of the articles a listing found and how many it
// found altogether, with the visibilities an article can have, so that a form
// offers what the server takes.
type FAQArticleListResponse struct {
	Items        []FAQArticleResponse `json:"items"`
	TotalCount   uint                 `json:"totalCount"`
	Visibilities []string             `json:"visibilities"`
}

// FAQArticleCountResponse is how many articles are filed under one category itself.
type FAQArticleCountResponse struct {
	CategoryID uint `json:"categoryId"`
	Count      uint `json:"count"`
}

// Articles handles GET /api/v1/faq/articles: a page of the articles the reader is
// shown, narrowed and ordered as articlePageAskedFor reads it.
func (h *FAQHandler) Articles(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermFAQRead)
	if err != nil {
		return nil, err
	}

	filter, err := articlePageAskedFor(c.Param)
	if err != nil {
		return nil, toHTTPError(err)
	}

	articles, total, err := h.faq.List(c, caller, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	names, err := h.faq.Names(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	items := make([]FAQArticleResponse, 0, len(articles))
	for _, article := range articles {
		items = append(items, newFAQArticleResponse(article, names))
	}

	visibilities := make([]string, 0)
	for _, visibility := range model.FAQVisibilities() {
		visibilities = append(visibilities, string(visibility))
	}

	return FAQArticleListResponse{Items: items, TotalCount: total, Visibilities: visibilities}, nil
}

// Breakdown handles GET /api/v1/faq/articles/breakdown: how many of the articles the
// same narrowing finds are filed under each category.
func (h *FAQHandler) Breakdown(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermFAQRead)
	if err != nil {
		return nil, err
	}

	filter, err := articlesAskedFor(c.Param)
	if err != nil {
		return nil, toHTTPError(err)
	}

	counts, err := h.faq.Breakdown(c, caller, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	counted := make([]FAQArticleCountResponse, 0, len(counts))
	for _, count := range counts {
		counted = append(counted, FAQArticleCountResponse{CategoryID: count.CategoryID, Count: count.Articles})
	}

	return listResponse[FAQArticleCountResponse]{Items: counted, TotalCount: uint(len(counted))}, nil
}

// articlesAskedFor reads which articles a request asks for: which ones, by their ids
// separated by commas, with which words, filed under which category or below it, and
// whether only those still offered.
func articlesAskedFor(param func(string) string) (service.FAQListFilter, error) {
	filter := service.FAQListFilter{Search: param("q")}

	switch param("valid") {
	case "":
	case "true":
		filter.Valid = true
	default:
		return filter, apperror.InvalidFields("valid")
	}

	var err error

	if filter.IDs, err = queryUints(param, "id"); err != nil {
		return filter, err
	}

	filter.CategoryID, err = paramUint(param, "category")

	return filter, err
}

// articlePageAskedFor reads which page of those a request asks for, and what they
// are ordered by, in the repository's words and "changed" for the order they have
// where none is asked for. It runs from the latest moment, the highest number and
// the last letter, unless ?order=asc turns it round, as the tickets' does.
func articlePageAskedFor(param func(string) string) (service.FAQListFilter, error) {
	filter, err := articlesAskedFor(param)
	if err != nil {
		return filter, err
	}

	if filter.Limit, err = strictInt(param("limit"), "limit"); err != nil {
		return filter, err
	}

	if filter.Page, err = strictInt(param("page"), "page"); err != nil {
		return filter, err
	}

	switch param("order") {
	case "", "desc":
	case "asc":
		filter.Sort.Ascending = true
	default:
		return filter, apperror.InvalidFields("order")
	}

	if by := param("sort"); by != "changed" {
		filter.Sort.By = repository.FAQSortKey(by)
	}

	return filter, nil
}
