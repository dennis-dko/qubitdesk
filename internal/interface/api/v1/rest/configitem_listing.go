package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// ConfigItemCountResponse is how many items of one class are in the same two
// states.
type ConfigItemCountResponse struct {
	ClassID           uint `json:"classId"`
	DeploymentStateID uint `json:"deploymentStateId"`
	IncidentStateID   uint `json:"incidentStateId"`
	Count             uint `json:"count"`
}

// List handles GET /api/v1/cmdb/items: a page of the items, narrowed by the
// parameters itemsAskedFor reads, ordered by ?sort= and ?order=.
func (h *ConfigItemHandler) List(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermAssetRead)
	if err != nil {
		return nil, err
	}

	filter, err := itemsAskedFor(c.Param)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if filter.Limit, err = strictInt(c.Param("limit"), "limit"); err != nil {
		return nil, toHTTPError(err)
	}

	if filter.Page, err = strictInt(c.Param("page"), "page"); err != nil {
		return nil, toHTTPError(err)
	}

	if filter.Sort, err = itemSortAskedFor(c.Param); err != nil {
		return nil, toHTTPError(err)
	}

	items, total, err := h.items.List(c, principal, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	names, err := h.items.Names(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	listed := listOf(items, func(item *model.ConfigItem) ConfigItemResponse {
		return newConfigItemResponse(item, names)
	})
	listed.TotalCount = total

	return listed, nil
}

// Breakdown handles GET /api/v1/cmdb/items/breakdown: how many of the items the
// same parameters find are of each class and in each of its pairs of states.
func (h *ConfigItemHandler) Breakdown(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermAssetRead)
	if err != nil {
		return nil, err
	}

	filter, err := itemsAskedFor(c.Param)
	if err != nil {
		return nil, toHTTPError(err)
	}

	counts, err := h.items.Breakdown(c, principal, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	counted := make([]ConfigItemCountResponse, 0, len(counts))
	for _, count := range counts {
		counted = append(counted, ConfigItemCountResponse{ClassID: count.ClassID,
			DeploymentStateID: count.DeploymentStateID, IncidentStateID: count.IncidentStateID, Count: count.Items})
	}

	return listResponse[ConfigItemCountResponse]{Items: counted, TotalCount: uint(len(counted))}, nil
}

// itemsAskedFor reads which items a request asks for: which ones, of which classes and
// in which states, each by ids separated by commas, whether critical and whether in use,
// with which words, and naming which contact or organisation.
func itemsAskedFor(param func(string) string) (service.ConfigItemListFilter, error) {
	filter := service.ConfigItemListFilter{Search: param("q")}

	var err error

	if filter.IDs, err = queryUints(param, "id"); err != nil {
		return filter, err
	}

	if filter.ClassIDs, err = queryUints(param, "class"); err != nil {
		return filter, err
	}

	if filter.DeploymentStateIDs, err = queryUints(param, "deploymentState"); err != nil {
		return filter, err
	}

	if filter.IncidentStateIDs, err = queryUints(param, "incidentState"); err != nil {
		return filter, err
	}

	switch param("critical") {
	case "":
	case "true":
		filter.Critical = true
	default:
		return filter, apperror.InvalidFields("critical")
	}

	switch param("inUse") {
	case "":
	case "true":
		filter.InUse = true
	default:
		return filter, apperror.InvalidFields("inUse")
	}

	if filter.ContactID, err = paramUint(param, "contact"); err != nil {
		return filter, err
	}

	filter.OrganisationID, err = paramUint(param, "organisation")

	return filter, err
}

// itemSortAskedFor reads what a listing of items is ordered by, in the
// repository's words and "name" for the order it has where none is asked for. It
// runs from the first letter, the lowest number and the earliest moment, unless
// ?order=desc turns it round.
func itemSortAskedFor(param func(string) string) (repository.ConfigItemSort, error) {
	var sort repository.ConfigItemSort

	switch param("order") {
	case "", "asc":
	case "desc":
		sort.Descending = true
	default:
		return sort, apperror.InvalidFields("order")
	}

	if by := param("sort"); by != "name" {
		sort.By = repository.ConfigItemSortKey(by)
	}

	return sort, nil
}
