package service

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// DashboardWidgetApplicationService keeps the widgets agents put on their
// overview. A widget is its agent's own, and shows a search they may run -
// their own, or one another agent shares - when it is put up. One whose
// search is no longer shared with its agent is kept, showing nothing and
// saying so, until it is shared again; one whose search is deleted goes with
// it. What a widget shows is asked by the page through the ticket list and its
// counting, as its agent, so a widget shows what its agent may see.
type DashboardWidgetApplicationService struct {
	widgets  repository.DashboardWidgetRepository
	searches repository.TicketSearchRepository
}

// NewDashboardWidgetApplicationService reads the searches a widget shows.
func NewDashboardWidgetApplicationService(
	widgets repository.DashboardWidgetRepository,
	searches repository.TicketSearchRepository,
) *DashboardWidgetApplicationService {
	return &DashboardWidgetApplicationService{widgets: widgets, searches: searches}
}

// WidgetView is a widget with the search it shows; Search is nil where its
// agent may no longer run it.
type WidgetView struct {
	Widget *model.DashboardWidget
	Search *model.TicketSearch
}

// List reads the caller's widgets in the order they stand, each with its
// search where the caller may still run it.
func (s *DashboardWidgetApplicationService) List(ctx context.Context, caller *Principal) ([]WidgetView, error) {
	if caller == nil || caller.User == nil {
		return []WidgetView{}, nil
	}

	widgets, err := s.widgets.List(ctx, caller.User.ID)
	if err != nil {
		return nil, err
	}

	views := make([]WidgetView, 0, len(widgets))

	for _, widget := range widgets {
		view, err := s.view(ctx, caller, widget)
		if err != nil {
			return nil, err
		}

		views = append(views, view)
	}

	return views, nil
}

// Create puts a widget on the caller's overview, after the others.
func (s *DashboardWidgetApplicationService) Create(
	ctx context.Context,
	caller *Principal,
	cmd command.DashboardWidgetCommand,
) (WidgetView, error) {
	if caller == nil || caller.User == nil {
		return WidgetView{}, apperror.Conflictf("only an account keeps widgets")
	}

	var missing []string

	if cmd.SearchID == nil {
		missing = append(missing, "searchId")
	}

	if cmd.Kind == nil {
		missing = append(missing, "kind")
	}

	if len(missing) > 0 {
		return WidgetView{}, apperror.InvalidFields(missing...)
	}

	mine, err := s.widgets.List(ctx, caller.User.ID)
	if err != nil {
		return WidgetView{}, err
	}

	if len(mine) >= model.MaxDashboardWidgets {
		return WidgetView{}, apperror.Conflictf("an account keeps at most %d widgets", model.MaxDashboardWidgets).
			WithCode("widgetLimit", model.MaxDashboardWidgets)
	}

	widget := &model.DashboardWidget{UserID: caller.User.ID, Rows: defaultWidgetRows}
	if err := s.apply(ctx, caller, widget, cmd); err != nil {
		return WidgetView{}, err
	}

	saved, err := s.widgets.Save(ctx, widget)
	if err != nil {
		return WidgetView{}, err
	}

	return s.view(ctx, caller, saved)
}

// Update changes one of the caller's widgets; another account's is not found.
func (s *DashboardWidgetApplicationService) Update(
	ctx context.Context,
	caller *Principal,
	id uint,
	cmd command.DashboardWidgetCommand,
) (WidgetView, error) {
	widget, err := s.own(ctx, caller, id)
	if err != nil {
		return WidgetView{}, err
	}

	if err := s.apply(ctx, caller, widget, cmd); err != nil {
		return WidgetView{}, err
	}

	updated, err := s.widgets.Update(ctx, widget)
	if err != nil {
		return WidgetView{}, err
	}

	return s.view(ctx, caller, updated)
}

// Delete takes one of the caller's widgets off their overview.
func (s *DashboardWidgetApplicationService) Delete(ctx context.Context, caller *Principal, id uint) error {
	if caller == nil || caller.User == nil {
		return apperror.NotFound("widget", strconv.FormatUint(uint64(id), 10))
	}

	return s.widgets.Delete(ctx, id, caller.User.ID)
}

// Arrange puts the caller's widgets in the order given, which has to name
// each of them once and nothing else, so that no widget drops out of the
// order and none of another account's is moved.
func (s *DashboardWidgetApplicationService) Arrange(ctx context.Context, caller *Principal, ids []uint) error {
	if caller == nil || caller.User == nil {
		return apperror.InvalidFields("ids")
	}

	mine, err := s.widgets.List(ctx, caller.User.ID)
	if err != nil {
		return err
	}

	kept := make([]uint, 0, len(mine))
	for _, widget := range mine {
		kept = append(kept, widget.ID)
	}

	given := slices.Clone(ids)
	slices.Sort(given)
	slices.Sort(kept)

	if !slices.Equal(given, kept) {
		return apperror.InvalidFields("ids")
	}

	return s.widgets.Arrange(ctx, caller.User.ID, ids)
}

// defaultWidgetRows is how many tickets a list shows where nobody said.
const defaultWidgetRows = 10

// own reads one of the caller's widgets; another account's is not found.
func (s *DashboardWidgetApplicationService) own(
	ctx context.Context,
	caller *Principal,
	id uint,
) (*model.DashboardWidget, error) {
	if caller == nil || caller.User == nil {
		return nil, apperror.NotFound("widget", strconv.FormatUint(uint64(id), 10))
	}

	mine, err := s.widgets.List(ctx, caller.User.ID)
	if err != nil {
		return nil, err
	}

	at := slices.IndexFunc(mine, func(widget *model.DashboardWidget) bool { return widget.ID == id })
	if at < 0 {
		return nil, apperror.NotFound("widget", strconv.FormatUint(uint64(id), 10))
	}

	return mine[at], nil
}

// view is a widget with its search, where the caller may still run it.
func (s *DashboardWidgetApplicationService) view(
	ctx context.Context,
	caller *Principal,
	widget *model.DashboardWidget,
) (WidgetView, error) {
	search, err := s.searches.Get(ctx, widget.SearchID, caller.User.ID)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return WidgetView{Widget: widget}, nil
	}

	if err != nil {
		return WidgetView{}, err
	}

	return WidgetView{Widget: widget, Search: search}, nil
}

// apply writes what cmd says onto widget and refuses the result if any of it
// is not a widget. Every field is checked before anything is refused. A
// search is checked only where one is named anew, so that a widget whose
// search stopped being shared can still be renamed while it waits.
func (s *DashboardWidgetApplicationService) apply(
	ctx context.Context,
	caller *Principal,
	widget *model.DashboardWidget,
	cmd command.DashboardWidgetCommand,
) error {
	var invalid []string

	if cmd.SearchID != nil && *cmd.SearchID != widget.SearchID {
		if _, err := s.searches.Get(ctx, *cmd.SearchID, caller.User.ID); err == nil {
			widget.SearchID = *cmd.SearchID
		} else if apperror.KindOf(err) == apperror.KindNotFound {
			invalid = append(invalid, "searchId")
		} else {
			return err
		}
	}

	if cmd.Kind != nil {
		widget.Kind = model.WidgetKind(strings.TrimSpace(*cmd.Kind))
	}

	if cmd.Title != nil {
		widget.Title = strings.TrimSpace(*cmd.Title)
	}

	if cmd.Rows != nil {
		widget.Rows = *cmd.Rows
	}

	if cmd.Breakdown != nil {
		widget.Breakdown = strings.TrimSpace(*cmd.Breakdown)
	}

	if cmd.RefreshSeconds != nil {
		widget.RefreshSeconds = *cmd.RefreshSeconds
	}

	if !slices.Contains(model.WidgetKinds(), widget.Kind) {
		invalid = append(invalid, "kind")
	}

	if model.TooLong(widget.Title, model.MaxWidgetTitle) {
		invalid = append(invalid, "title")
	}

	if widget.Rows < model.MinWidgetRows || widget.Rows > model.MaxWidgetRows {
		invalid = append(invalid, "rows")
	}

	// A chart counts by a field; nothing else does, so another kind keeps none
	// rather than one that says nothing.
	if widget.Kind != model.WidgetChart {
		widget.Breakdown = ""
	} else if !slices.Contains(repository.TicketBreakdowns(), repository.TicketBreakdown(widget.Breakdown)) {
		invalid = append(invalid, "breakdown")
	}

	if !model.ValidWidgetRefresh(widget.RefreshSeconds) {
		invalid = append(invalid, "refreshSeconds")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	return nil
}
