package rest

import (
	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// TicketFilterBody is the tickets a job or a notification is about: those any
// of its groups takes, a group taking those each of its conditions holds for,
// and no group every ticket - which a job is refused.
type TicketFilterBody struct {
	Groups []TicketConditionGroupBody `json:"groups"`
}

// TicketConditionGroupBody is one group of a filter.
type TicketConditionGroupBody struct {
	Conditions []TicketConditionBody `json:"conditions"`
}

// TicketConditionBody is one condition of a filter: the field it asks, how it
// compares - in, notIn, empty, notEmpty, is, contains, notContains - and the
// values: ids of records, names the code knows, "true" or "false", or a text.
type TicketConditionBody struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

// newTicketFilterBody is a filter as the API hands it out, every list a list.
func newTicketFilterBody(filter model.TicketFilter) TicketFilterBody {
	body := TicketFilterBody{Groups: make([]TicketConditionGroupBody, 0, len(filter.Groups))}

	for _, group := range filter.Groups {
		conditions := make([]TicketConditionBody, 0, len(group.Conditions))
		for _, condition := range group.Conditions {
			values := condition.Values
			if values == nil {
				values = []string{}
			}

			conditions = append(conditions, TicketConditionBody{
				Field: string(condition.Field), Operator: string(condition.Operator), Values: values,
			})
		}

		body.Groups = append(body.Groups, TicketConditionGroupBody{Conditions: conditions})
	}

	return body
}

// command is a filter as it was sent.
func (b TicketFilterBody) command() *command.TicketFilterCommand {
	sent := &command.TicketFilterCommand{Groups: make([]command.TicketConditionGroupCommand, 0, len(b.Groups))}

	for _, group := range b.Groups {
		conditions := make([]command.TicketConditionCommand, 0, len(group.Conditions))
		for _, condition := range group.Conditions {
			conditions = append(conditions, command.TicketConditionCommand{
				Field: condition.Field, Operator: condition.Operator, Values: condition.Values,
			})
		}

		sent.Groups = append(sent.Groups, command.TicketConditionGroupCommand{Conditions: conditions})
	}

	return sent
}
