package repository

// TicketBreakdown is the field the tickets a filter allows are counted by.
type TicketBreakdown string

const (
	BreakdownQueue       TicketBreakdown = "queue"
	BreakdownState       TicketBreakdown = "state"
	BreakdownPriority    TicketBreakdown = "priority"
	BreakdownType        TicketBreakdown = "type"
	BreakdownOwner       TicketBreakdown = "owner"
	BreakdownResponsible TicketBreakdown = "responsible"
)

// TicketBreakdowns lists the fields tickets can be counted by.
func TicketBreakdowns() []TicketBreakdown {
	return []TicketBreakdown{
		BreakdownQueue, BreakdownState, BreakdownPriority, BreakdownType, BreakdownOwner, BreakdownResponsible,
	}
}
