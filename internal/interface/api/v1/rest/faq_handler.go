package rest

import (
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/common"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// FAQHandler serves the knowledge base: read by whoever reads it, and written,
// categories included, by whoever writes it.
type FAQHandler struct {
	faq   *service.FAQApplicationService
	authz *Authorizer
}

// NewFAQHandler wires the handler.
func NewFAQHandler(faq *service.FAQApplicationService, authz *Authorizer) *FAQHandler {
	return &FAQHandler{faq: faq, authz: authz}
}

// FAQCategoryResponse is a category as the API hands it out.
type FAQCategoryResponse struct {
	ID          uint   `json:"id"`
	ParentID    *uint  `json:"parentId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        *Icon  `json:"icon"`
	Valid       bool   `json:"valid"`
	ValidityResponse
}

// FAQCategoryRequest creates or changes a category. On a change an absent field
// stays as it was; ClearParent puts the category at the top again.
type FAQCategoryRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	ParentID    *uint   `json:"parentId"`
	ClearParent bool    `json:"clearParent"`
	Icon        *Icon   `json:"icon"`
	Valid       *bool   `json:"valid"`
	ValidityRequest
}

// FAQArticleResponse is an article as the API hands it out, with the name of
// whoever last wrote it: its text in words and as it was formatted, the latter
// empty where it is words alone.
type FAQArticleResponse struct {
	ID         uint   `json:"id"`
	Number     string `json:"number"`
	CategoryID uint   `json:"categoryId"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	BodyHTML   string `json:"bodyHtml"`
	Keywords   string `json:"keywords"`
	Visibility string `json:"visibility"`
	Language   string `json:"language"`
	Valid      bool   `json:"valid"`
	ValidityResponse
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	UpdatedBy     *uint     `json:"updatedBy"`
	UpdatedByName string    `json:"updatedByName"`

	// Version is the article as it stands, where one is read by itself: a change
	// sends back the version it was made to. See common.FAQArticleVersion.
	Version string `json:"version,omitempty"`
}

// FAQSuggestionResponse is an article suggested for what somebody writes about.
type FAQSuggestionResponse struct {
	ID     uint   `json:"id"`
	Number string `json:"number"`
	Title  string `json:"title"`
}

// FAQArticleRequest creates or changes an article. On a change an absent field
// stays as it was.
type FAQArticleRequest struct {
	CategoryID *uint   `json:"categoryId"`
	Title      *string `json:"title"`
	Body       *string `json:"body"`
	BodyHTML   *string `json:"bodyHtml"`
	Keywords   *string `json:"keywords"`
	Visibility *string `json:"visibility"`
	Language   *string `json:"language"`
	Valid      *bool   `json:"valid"`
	ValidityRequest

	// Version is what the change was made to; see FAQArticleResponse.
	Version string `json:"version"`
}

func newFAQCategoryResponse(category *model.FAQCategory) FAQCategoryResponse {
	return FAQCategoryResponse{
		ID: category.ID, ParentID: category.ParentID, Name: category.Name, Description: category.Description,
		Icon: iconResponse(category.Icon), Valid: category.Valid, ValidityResponse: validityResponse(category.Valid, category.InvalidForNow),
	}
}

func newFAQArticleResponse(article *model.FAQArticle, names map[uint]string) FAQArticleResponse {
	response := FAQArticleResponse{
		ID: article.ID, Number: model.FAQNumber(article.ID), CategoryID: article.CategoryID, Title: article.Title,
		Body: article.Body, BodyHTML: article.BodyHTML, Keywords: article.Keywords, Visibility: string(article.Visibility),
		Language: article.Language, Valid: article.Valid,
		ValidityResponse: validityResponse(article.Valid, article.InvalidForNow),
		CreatedAt:        article.CreatedAt, UpdatedAt: article.UpdatedAt, UpdatedBy: article.UpdatedBy,
	}

	if article.UpdatedBy != nil {
		response.UpdatedByName = names[*article.UpdatedBy]
	}

	return response
}

// Categories handles GET /api/v1/faq/categories, for whoever reads the articles
// filed under them and for whoever keeps them, who may read none.
func (h *FAQHandler) Categories(c *gofr.Context) (any, error) {
	if _, err := h.authz.RequireAny(c, model.PermFAQRead, model.PermFAQCategoryWrite); err != nil {
		return nil, err
	}

	categories, err := h.faq.Categories(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(categories, newFAQCategoryResponse), nil
}

// CreateCategory handles POST /api/v1/faq/categories.
func (h *FAQHandler) CreateCategory(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermFAQCategoryWrite); err != nil {
		return nil, err
	}

	var req FAQCategoryRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	category, err := h.faq.CreateCategory(c, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newFAQCategoryResponse(category), nil
}

// UpdateCategory handles PUT /api/v1/faq/categories/{id}.
func (h *FAQHandler) UpdateCategory(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermFAQCategoryWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req FAQCategoryRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	category, err := h.faq.UpdateCategory(c, id, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newFAQCategoryResponse(category), nil
}

// DeleteCategory handles DELETE /api/v1/faq/categories/{id}.
func (h *FAQHandler) DeleteCategory(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermFAQCategoryWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.faq.DeleteCategory(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}

// Suggestions handles GET /api/v1/faq/suggestions?about=: the articles about
// what is written about, by their names.
func (h *FAQHandler) Suggestions(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermFAQRead); err != nil {
		return nil, err
	}

	suggested, err := h.faq.Suggestions(c, c.Param("about"))
	if err != nil {
		return nil, toHTTPError(err)
	}

	return listOf(suggested, func(suggestion *model.FAQSuggestion) FAQSuggestionResponse {
		return FAQSuggestionResponse{ID: suggestion.ID, Number: model.FAQNumber(suggestion.ID), Title: suggestion.Title}
	}), nil
}

// Article handles GET /api/v1/faq/articles/{id}.
func (h *FAQHandler) Article(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermFAQRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	article, err := h.faq.Article(c, caller, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.respond(c, article)
}

// CreateArticle handles POST /api/v1/faq/articles.
func (h *FAQHandler) CreateArticle(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermFAQWrite)
	if err != nil {
		return nil, err
	}

	var req FAQArticleRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	article, err := h.faq.CreateArticle(c, caller, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.respond(c, article)
}

// UpdateArticle handles PUT /api/v1/faq/articles/{id}.
func (h *FAQHandler) UpdateArticle(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermFAQWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req FAQArticleRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	article, err := h.faq.UpdateArticle(c, caller, id, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.respond(c, article)
}

// DeleteArticle handles DELETE /api/v1/faq/articles/{id}.
func (h *FAQHandler) DeleteArticle(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermFAQWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.faq.DeleteArticle(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}

// respond is one article as the API hands it out, its last writer named and with
// the version a change of it is made to.
func (h *FAQHandler) respond(c *gofr.Context, article *model.FAQArticle) (any, error) {
	names, err := h.faq.Names(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	response := newFAQArticleResponse(article, names)
	response.Version = common.FAQArticleVersion(article)

	return response, nil
}

func (r FAQCategoryRequest) command() command.FAQCategoryCommand {
	return command.FAQCategoryCommand{
		Name: r.Name, Description: r.Description, ParentID: r.ParentID, ClearParent: r.ClearParent, Icon: r.Icon.sent(),
		Valid: r.Valid, Validity: r.validity(),
	}
}

func (r FAQArticleRequest) command() command.FAQArticleCommand {
	return command.FAQArticleCommand{
		CategoryID: r.CategoryID, Title: r.Title, Body: r.Body, BodyHTML: r.BodyHTML, Keywords: r.Keywords, Visibility: r.Visibility,
		Language: r.Language, Valid: r.Valid, Validity: r.validity(), Version: r.Version,
	}
}
