package service

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// ConfigItemListFilter is what a listing of items asks for.
type ConfigItemListFilter struct {
	// IDs asks for these items.
	IDs []uint

	ClassIDs           []uint
	DeploymentStateIDs []uint
	IncidentStateIDs   []uint

	// Critical asks for the items that are warned of or broken, and InUse leaves
	// out those past their use - by what the general catalog says a state means, so
	// that a state added later is told right as well.
	Critical bool
	InUse    bool

	Search string

	// ContactID and OrganisationID ask for the items naming either of them.
	ContactID      uint
	OrganisationID uint

	Sort repository.ConfigItemSort

	Limit int
	Page  int
}

// List is one page of the items the filter allows of the classes the caller
// reads, in the order it says, and how many it allows altogether.
func (s *ConfigItemApplicationService) List(
	ctx context.Context,
	caller *Principal,
	filter ConfigItemListFilter,
) ([]*model.ConfigItem, uint, error) {
	limit, err := pageAsked(filter.Limit, filter.Page)
	if err != nil {
		return nil, 0, err
	}

	sort, err := s.sorted(ctx, caller, filter.Sort)
	if err != nil {
		return nil, 0, err
	}

	asked, some, err := s.asked(ctx, caller, filter)
	if err != nil || !some {
		return []*model.ConfigItem{}, 0, err
	}

	asked.Sort, asked.Limit, asked.Page = sort, limit, filter.Page

	return s.items.List(ctx, asked)
}

// Breakdown counts the items a listing finds by their class and the two states
// they are in: what it finds for the caller, and no more.
func (s *ConfigItemApplicationService) Breakdown(
	ctx context.Context,
	caller *Principal,
	filter ConfigItemListFilter,
) ([]model.ConfigItemCount, error) {
	asked, some, err := s.asked(ctx, caller, filter)
	if err != nil || !some {
		return nil, err
	}

	return s.items.Breakdown(ctx, asked)
}

// asked is what the repository is asked for a listing, and whether there is
// anything to ask it for: nothing is found where the caller reads none of the
// classes, or where no state is as the listing wants it.
func (s *ConfigItemApplicationService) asked(
	ctx context.Context,
	caller *Principal,
	filter ConfigItemListFilter,
) (repository.ConfigItemFilter, bool, error) {
	words, err := s.searchedText(ctx, filter.Search)
	if err != nil {
		return repository.ConfigItemFilter{}, false, err
	}

	asked := repository.ConfigItemFilter{
		IDs: filter.IDs, ClassIDs: filter.ClassIDs,
		DeploymentStateIDs: filter.DeploymentStateIDs, IncidentStateIDs: filter.IncidentStateIDs,
		Words: words, ContactID: filter.ContactID, OrganisationID: filter.OrganisationID,
	}

	some := true
	among := func(ids *[]uint, allowed []uint) {
		if len(*ids) == 0 {
			*ids = allowed
		} else {
			*ids = slices.DeleteFunc(slices.Clone(*ids), func(id uint) bool { return !slices.Contains(allowed, id) })
		}

		some = some && len(*ids) > 0
	}

	if every, readable := readableClasses(caller); !every {
		among(&asked.ClassIDs, readable)
	}

	if filter.Critical {
		critical, err := s.meaning(ctx, model.CatalogIncidentState, "warning", "incident")
		if err != nil {
			return asked, false, err
		}

		among(&asked.IncidentStateIDs, critical)
	}

	if filter.InUse {
		inUse, err := s.meaning(ctx, model.CatalogDeploymentState, "preproductive", "productive")
		if err != nil {
			return asked, false, err
		}

		among(&asked.DeploymentStateIDs, inUse)
	}

	return asked, some, nil
}

// searchedText is a text as the words items are searched for, an item's number in
// it without the installation's word before it; see searchedWords.
func (s *ConfigItemApplicationService) searchedText(ctx context.Context, text string) ([]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}

	hook, err := configured(ctx, s.config, model.ConfigAssetHook)
	if err != nil {
		return nil, err
	}

	return searchedWords("q", unhooked(text, hook))
}

// meaning are the values of a class of the general catalog that mean one of these
// to the code, retired ones among them, because items go on naming those.
func (s *ConfigItemApplicationService) meaning(
	ctx context.Context,
	class string,
	functionalities ...string,
) ([]uint, error) {
	entries, err := s.catalog.Items(ctx, class)
	if err != nil {
		return nil, err
	}

	var ids []uint

	for _, entry := range entries {
		if slices.Contains(functionalities, entry.Functionality) {
			ids = append(ids, entry.ID)
		}
	}

	return ids, nil
}

// sorted checks what a listing of items is ordered by, and completes it for a class
// and a state, which come of the general catalog.
func (s *ConfigItemApplicationService) sorted(
	ctx context.Context,
	caller *Principal,
	sort repository.ConfigItemSort,
) (repository.ConfigItemSort, error) {
	if !slices.Contains(repository.ConfigItemSortKeys(), sort.By) {
		return sort, apperror.InvalidFields("sort")
	}

	class, worded := map[repository.ConfigItemSortKey]string{
		repository.ItemsByClass:           model.CatalogCIClass,
		repository.ItemsByDeploymentState: model.CatalogDeploymentState,
		repository.ItemsByIncidentState:   model.CatalogIncidentState,
	}[sort.By]
	if !worded {
		return sort, nil
	}

	var err error

	sort.Order, err = catalogOrder(ctx, s.catalog, class, caller)

	return sort, err
}

// catalogOrder are the ids of a list of the general catalog in the order the caller
// looks up the words the page writes for its values, which are their language's and not
// what a value is kept as.
func catalogOrder(
	ctx context.Context,
	catalog repository.GeneralCatalogRepository,
	class string,
	caller *Principal,
) ([]uint, error) {
	entries, err := catalog.Items(ctx, class)
	if err != nil {
		return nil, err
	}

	read := languageOf(caller)
	written := make(map[uint]string, len(entries))

	for _, entry := range entries {
		written[entry.ID] = catalogWord(read, "catalogvalue.", entry.Name)
	}

	return inReadingOrder(written, read), nil
}
