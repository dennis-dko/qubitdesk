package model

import "slices"

// WidgetKind is how a dashboard widget shows what its search finds.
type WidgetKind string

const (
	// WidgetList shows the first tickets the search finds.
	WidgetList WidgetKind = "list"

	// WidgetCount shows how many tickets the search finds.
	WidgetCount WidgetKind = "count"

	// WidgetChart shows how many of them stand with each value of one field.
	WidgetChart WidgetKind = "chart"
)

// WidgetKinds lists the ways a widget shows what it finds.
func WidgetKinds() []WidgetKind {
	return []WidgetKind{WidgetList, WidgetCount, WidgetChart}
}

// DashboardWidget is a widget an agent put on their overview: what a saved
// search - their own, or one another agent shares - finds, as a list, a count
// or a chart. It is asked again whenever tickets change, and every
// RefreshSeconds as well where that is not 0, for what changes with time
// alone, such as what is overdue. It runs as the agent it belongs to, so it
// shows what that agent may see.
type DashboardWidget struct {
	ID       uint
	UserID   uint
	SearchID uint
	Kind     WidgetKind

	// Title is what the widget is headed with; empty heads it with its
	// search's name.
	Title string

	// Rows is how many tickets a list shows.
	Rows int

	// Breakdown is the field a chart counts by, in the words the ticket
	// counting takes.
	Breakdown string

	RefreshSeconds int
	Position       int
}

// MaxDashboardWidgets bounds the widgets one account keeps. Chosen rather than
// derived: past twenty an overview is scrolled through rather than read.
const MaxDashboardWidgets = 20

// MaxWidgetTitle bounds a widget's title, as its column does.
const MaxWidgetTitle = 120

// MinWidgetRows and MaxWidgetRows bound how many tickets a list shows.
const (
	MinWidgetRows = 1
	MaxWidgetRows = 50
)

// WidgetRefreshes are the intervals a widget may be asked again at besides
// whenever tickets change, in seconds; 0 asks only then.
func WidgetRefreshes() []int {
	return []int{0, 30, 60, 300, 900}
}

// ValidWidgetRefresh says whether a widget may be asked again every seconds.
func ValidWidgetRefresh(seconds int) bool {
	return slices.Contains(WidgetRefreshes(), seconds)
}
