package service

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// WithDynamicFields attaches the dynamic fields, so that a ticket is opened and
// changed with its fields' values. Optional: without them a ticket carries
// none, and a change naming one is refused.
func (s *TicketApplicationService) WithDynamicFields(fields repository.DynamicFieldRepository) *TicketApplicationService {
	s.fields = fields

	return s
}

// changeFields puts the values a change gives the fields it names, by name,
// onto the ticket's FieldChanges: each checked against its field, and written
// into the history as the field's label and what it held and holds, where a
// history is kept. A field not kept on tickets, or not there, is refused as
// fields.<name>, the path the request names it by, so that a screen can tell
// it from a field of the ticket's own and show its label; so is one no longer
// offered that the ticket does not hold already - it may still be cleared, or
// kept.
func (s *TicketApplicationService) changeFields(
	ctx context.Context,
	ticket *model.Ticket,
	sent map[string][]string,
	change *history,
) error {
	if len(sent) == 0 {
		return nil
	}

	byName, err := s.ticketFields(ctx)
	if err != nil {
		return err
	}

	var invalid []string

	changes := map[uint][]string{}

	for _, name := range sortedNames(sent) {
		field, known := byName[name]
		if !known {
			invalid = append(invalid, "fields."+name)

			continue
		}

		current := ticket.Fields[field.ID]

		if !field.Valid && len(current) == 0 && len(sent[name]) > 0 {
			invalid = append(invalid, "fields."+name)

			continue
		}

		values, ok := field.Normalized(sent[name], current)
		if !ok {
			invalid = append(invalid, "fields."+name)

			continue
		}

		if slices.Equal(values, current) || (len(values) == 0 && len(current) == 0) {
			continue
		}

		changes[field.ID] = values

		if change != nil {
			change.add(model.HistoryField, shownField(field, current), shownField(field, values))
		}
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	if len(changes) > 0 {
		ticket.FieldChanges = changes
	}

	return nil
}

// NamedFields are a ticket's dynamic fields' values by field name, as the API
// hands them out: a field a ticket holds no value of is not among them.
func (s *TicketApplicationService) NamedFields(
	ctx context.Context,
	ticket *model.Ticket,
) (map[string][]string, error) {
	named := map[string][]string{}
	if len(ticket.Fields) == 0 {
		return named, nil
	}

	byName, err := s.ticketFields(ctx)
	if err != nil {
		return nil, err
	}

	for name, field := range byName {
		if values := ticket.Fields[field.ID]; len(values) > 0 {
			named[name] = slices.Clone(values)
		}
	}

	return named, nil
}

// ticketFields are the dynamic fields kept on tickets, by name.
func (s *TicketApplicationService) ticketFields(ctx context.Context) (map[string]*model.DynamicField, error) {
	byName := map[string]*model.DynamicField{}
	if s.fields == nil {
		return byName, nil
	}

	all, err := s.fields.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	for _, field := range all {
		if field.Object == model.FieldOnTicket {
			byName[field.Name] = field
		}
	}

	return byName, nil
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
