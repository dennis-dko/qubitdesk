package command

// TicketFilterCommand is the tickets something is about, as it was sent: those
// any of its groups holds for, a group holding where all its conditions do.
type TicketFilterCommand struct {
	Groups []TicketConditionGroupCommand
}

// TicketConditionGroupCommand is one group of a filter, as it was sent.
type TicketConditionGroupCommand struct {
	Conditions []TicketConditionCommand
}

// TicketConditionCommand is one condition of a filter, as it was sent: the field
// it asks, how it compares, and the values it compares with.
type TicketConditionCommand struct {
	Field    string
	Operator string
	Values   []string
}
