package command

// DashboardWidgetCommand puts a widget on the overview or changes one. Creating
// needs SearchID and Kind; changing leaves a nil field as it was.
type DashboardWidgetCommand struct {
	SearchID       *uint
	Kind           *string
	Title          *string
	Rows           *int
	Breakdown      *string
	RefreshSeconds *int
}
