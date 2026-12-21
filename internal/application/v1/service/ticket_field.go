package service

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// WithDynamicFields attaches the dynamic fields, so that a ticket is opened and
// changed with its fields' values. Optional: without them a ticket carries
// none, and a change naming one is refused.
func (s *TicketApplicationService) WithDynamicFields(fields repository.DynamicFieldRepository) *TicketApplicationService {
	s.fields = fields

	return s
}

// changeFields puts the values a change gives the ticket's dynamic fields onto
// its FieldChanges, checked as changedFields checks them, and writes each
// change into the history as the field's label and what it held and holds,
// where a history is kept.
func (s *TicketApplicationService) changeFields(
	ctx context.Context,
	ticket *model.Ticket,
	sent map[string][]string,
	change *history,
) error {
	changed, err := changedFields(ctx, s.fields, model.FieldOnTicket, ticket.Fields, sent)
	if err != nil {
		return err
	}

	for _, one := range changed {
		if change != nil {
			change.add(model.HistoryField, shownField(one.field, one.before), shownField(one.field, one.after))
		}
	}

	if len(changed) > 0 {
		ticket.FieldChanges = changesOf(changed)
	}

	return nil
}

// NamedFields are a ticket's dynamic fields' values by field name, as the API
// hands them out: a field a ticket holds no value of is not among them.
func (s *TicketApplicationService) NamedFields(
	ctx context.Context,
	ticket *model.Ticket,
) (map[string][]string, error) {
	return namedFields(ctx, s.fields, model.FieldOnTicket, ticket.Fields)
}

// shownField is a field's values as the history writes them: its label, and
// each value in its words.
func shownField(field *model.DynamicField, values []string) string {
	shown := make([]string, 0, len(values))
	for _, value := range values {
		shown = append(shown, field.Shown(value))
	}

	return field.Label + ": " + strings.Join(shown, ", ")
}

// sortedNames are a map's keys in order, so that a refusal and a history name
// the fields in one order whatever order they were sent in.
func sortedNames(sent map[string][]string) []string {
	names := make([]string, 0, len(sent))
	for name := range sent {
		names = append(names, name)
	}

	slices.Sort(names)

	return names
}
