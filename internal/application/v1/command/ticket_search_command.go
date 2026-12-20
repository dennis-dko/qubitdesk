package command

// TicketSearchCommand changes a saved search: a nil field is left as it was.
type TicketSearchCommand struct {
	Name   *string
	Query  *string
	Shared *bool
}
