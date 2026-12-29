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

	// BreakdownContact and BreakdownOrganisation count the tickets of each customer.
	BreakdownContact      TicketBreakdown = "contact"
	BreakdownOrganisation TicketBreakdown = "organisation"
)

// TicketBreakdowns lists the fields a chart counts tickets by. The customers are not
// among them: there are as many as there are, and a chart has no room for that.
func TicketBreakdowns() []TicketBreakdown {
	return []TicketBreakdown{
		BreakdownQueue, BreakdownState, BreakdownPriority, BreakdownType, BreakdownOwner, BreakdownResponsible,
	}
}
