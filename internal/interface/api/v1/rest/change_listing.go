package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// ChangeStandingResponse is how many changes are in one state, and whether that state
// ends a change.
type ChangeStandingResponse struct {
	StateID uint `json:"stateId"`
	Ends    bool `json:"ends"`
	Count   uint `json:"count"`
}

// List handles GET /api/v1/changes: a page of the changes, narrowed and ordered as
// changePageAskedFor reads it.
func (h *ChangeHandler) List(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermChangeRead)
	if err != nil {
		return nil, err
	}

	filter, err := changePageAskedFor(c.Param, principal)
	if err != nil {
		return nil, toHTTPError(err)
	}

	changes, total, err := h.changes.List(c, principal, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	names, err := h.changes.Names(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	next, err := h.changes.NextStatesOf(c, changes)
	if err != nil {
		return nil, toHTTPError(err)
	}

	ids := make([]uint, 0, len(changes))
	for _, change := range changes {
		ids = append(ids, change.ID)
	}

	schedules, err := h.workOrders.Schedules(c, ids)
	if err != nil {
		return nil, toHTTPError(err)
	}

	listed := listOf(changes, func(change *model.Change) ChangeResponse {
		return newChangeResponse(change, names, next[change.ID], schedules[change.ID])
	})
	listed.TotalCount = total

	return listed, nil
}

// Breakdown handles GET /api/v1/changes/breakdown: how many of the changes the same
// narrowing finds are in each state, and whether that one ends a change.
func (h *ChangeHandler) Breakdown(c *gofr.Context) (any, error) {
	principal, err := h.authz.Require(c, model.PermChangeRead)
	if err != nil {
		return nil, err
	}

	filter, err := changesAskedFor(c.Param, principal)
	if err != nil {
		return nil, toHTTPError(err)
	}

	standings, err := h.changes.Breakdown(c, principal, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	counted := make([]ChangeStandingResponse, 0, len(standings))
	for _, standing := range standings {
		counted = append(counted, ChangeStandingResponse{StateID: standing.StateID, Ends: standing.Ends,
			Count: standing.Changes})
	}

	return listResponse[ChangeStandingResponse]{Items: counted, TotalCount: uint(len(counted))}, nil
}

// changesAskedFor reads which changes a request asks for: which ones, in which states
// and of which category, impact and priority, each by ids separated by commas; whether
// unfinished and whether the caller's; managed, built or worked on by whom; and with
// which words.
func changesAskedFor(param func(string) string, caller *service.Principal) (service.ChangeListFilter, error) {
	filter := service.ChangeListFilter{Search: param("q")}

	for _, asked := range []struct {
		name string
		into *[]uint
	}{
		{"id", &filter.IDs}, {"state", &filter.StateIDs}, {"category", &filter.CategoryIDs},
		{"impact", &filter.ImpactIDs}, {"priority", &filter.PriorityIDs},
	} {
		ids, err := queryUints(param, asked.name)
		if err != nil {
			return filter, err
		}

		*asked.into = ids
	}

	for _, asked := range []struct {
		name string
		into *bool
	}{{"unfinished", &filter.Unfinished}, {"mine", &filter.Mine}} {
		switch param(asked.name) {
		case "":
		case "true":
			*asked.into = true
		default:
			return filter, apperror.InvalidFields(asked.name)
		}
	}

	for _, asked := range []struct {
		name string
		into *uint
	}{{"manager", &filter.ManagerID}, {"builder", &filter.BuilderID}, {"agent", &filter.AgentID}} {
		id, nobody, err := queryAgent(param, caller, asked.name)
		if err != nil {
			return filter, err
		}

		if nobody {
			return filter, apperror.InvalidFields(asked.name)
		}

		*asked.into = id
	}

	return filter, nil
}

// changePageAskedFor reads which page of those a request asks for and what they are
// ordered by, as articlePageAskedFor does for the articles.
func changePageAskedFor(param func(string) string, caller *service.Principal) (service.ChangeListFilter, error) {
	filter, err := changesAskedFor(param, caller)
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
		filter.Sort.By = repository.ChangeSortKey(by)
	}

	return filter, nil
}
