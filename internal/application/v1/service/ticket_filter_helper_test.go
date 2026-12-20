package service_test

import (
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// queuesIn is a filter taking the tickets in one of the queues named.
func queuesIn(ids ...uint) model.TicketFilter {
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, strconv.FormatUint(uint64(id), 10))
	}

	return model.TicketFilter{Groups: []model.TicketConditionGroup{{Conditions: []model.TicketCondition{
		{Field: model.FieldQueue, Operator: model.OperatorIn, Values: values},
	}}}}
}

// queueCommand is queuesIn as a request sends it.
func queueCommand(ids ...uint) *command.TicketFilterCommand {
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, strconv.FormatUint(uint64(id), 10))
	}

	return &command.TicketFilterCommand{Groups: []command.TicketConditionGroupCommand{{
		Conditions: []command.TicketConditionCommand{{Field: "queue", Operator: "in", Values: values}},
	}}}
}
