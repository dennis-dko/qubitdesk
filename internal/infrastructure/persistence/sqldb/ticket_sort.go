package sqldb

import (
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// tieOrder is the order of tickets, and of articles of the knowledge base, that are
// alike in what a listing is ordered by: the list's own.
const tieOrder = "updated_at DESC, id DESC"

// emptiableOrders are what a ticket may have none of, by what a listing is
// ordered by: the column that is empty then, and what is compared otherwise.
var emptiableOrders = map[repository.TicketSortKey]struct{ column, compared string }{
	repository.SortByOwner:       {"owner_id", "(SELECT LOWER(u.name) FROM users u WHERE u.id = tickets.owner_id)"},
	repository.SortByResponsible: {"responsible_id", "(SELECT LOWER(u.name) FROM users u WHERE u.id = tickets.responsible_id)"},
	repository.SortByContact:     {"contact_id", "(SELECT LOWER(c.name) FROM contacts c WHERE c.id = tickets.contact_id)"},
	repository.SortByOrganisation: {
		"organisation_id", "(SELECT LOWER(o.name) FROM organisations o WHERE o.id = tickets.organisation_id)",
	},
	repository.SortByClosed:  {"closed_at", "closed_at"},
	repository.SortByPending: {"pending_until", "pending_until"},
}

// ticketOrder is the ORDER BY a sort asks for with its arguments, chosen from a
// fixed set rather than written from it.
func ticketOrder(sort repository.TicketSort) (string, []any) {
	direction := "DESC"
	if sort.Ascending {
		direction = "ASC"
	}

	switch sort.By {
	case repository.SortByNumber:
		return "id " + direction, nil
	case repository.SortByCreated:
		return "created_at " + direction + ", id " + direction, nil
	case repository.SortByPriority:
		// Level 1 is the most urgent, so urgency runs against the level.
		urgency := "ASC"
		if sort.Ascending {
			urgency = "DESC"
		}

		return "(SELECT p.level FROM ticket_priorities p WHERE p.id = tickets.priority_id) " + urgency +
			", created_at ASC, id ASC", nil
	case repository.SortByTitle:
		return "LOWER(title) " + direction + ", " + tieOrder, nil
	case repository.SortByLocked:
		return "locked " + direction + ", " + tieOrder, nil
	case repository.SortByState:
		return placedOrder("state_id", sort.Order, direction, tieOrder)
	case repository.SortByType:
		return placedOrder("type_id", sort.Order, direction, tieOrder)
	case repository.SortByQueue:
		return placedOrder("queue_id", sort.Order, direction, tieOrder)
	}

	if may, known := emptiableOrders[sort.By]; known {
		return "CASE WHEN " + may.column + " IS NULL THEN 1 ELSE 0 END, " + may.compared + " " + direction + ", " +
			tieOrder, nil
	}

	return "updated_at " + direction + ", id " + direction, nil
}

// placedOrder orders a listing by the place what is in column has among values, one
// not among them having the last, and what has the same place by tie. The places
// are written out: handed over as arguments PostgreSQL takes them for texts, in
// which the tenth comes before the second.
func placedOrder[T uint | model.FAQVisibility](column string, values []T, direction, tie string) (string, []any) {
	if len(values) == 0 {
		return tie, nil
	}

	var places strings.Builder

	args := make([]any, 0, len(values))

	for place, value := range values {
		places.WriteString(" WHEN ? THEN " + strconv.Itoa(place))

		args = append(args, value)
	}

	return "CASE " + column + places.String() + " ELSE " + strconv.Itoa(len(values)) + " END " + direction + ", " +
		tie, args
}
