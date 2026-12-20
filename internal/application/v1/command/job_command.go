package command

// JobCommand creates or changes a job. On a change an absent field stays as it
// was; Filter, MacroIDs and PlanIDs, where sent, take the place of what the
// job had, because each is one whole whose order or whole is the point.
type JobCommand struct {
	Name        *string
	Description *string
	Valid       *bool
	Filter      *TicketFilterCommand
	MacroIDs    *[]uint
	PlanIDs     *[]uint
}
