package service

import (
	"context"
	"slices"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// recipientTold is an account a notification tells, and the absent colleague it
// is told for - by name, as the message will say it - or nothing where it is
// told in its own right.
type recipientTold struct {
	user        *model.User
	coveringFor string
}

// toldBy is who a notification tells about a ticket: the recipients it names,
// each once, less the account that made the change, the built-in administrator,
// whoever cannot read the ticket, an account out of use - whose browsers are
// the devices of somebody who has left - whoever switched it off where it lets
// them, and - for one sent once a day - whoever it has told about the ticket
// today.
//
// A recipient away today, where they keep their days, is passed over unless the
// notification tells the absent too; the colleague covering for them is told in
// their place either way, asked everything above but whether they switched it
// off, because covering is hearing what the absent agent would have heard - and
// so a substitute is told nothing the absent agent switched off. Nobody is told
// twice: a colleague covering for two, or named in their own right as well, is
// told once, in their own right where they are named.
func (s *NotificationService) toldBy(
	ctx context.Context,
	definition *model.NotificationDefinition,
	ticket *model.Ticket,
	around ticketSurroundings,
	by uint,
	now time.Time,
) ([]recipientTold, error) {
	named := map[uint]bool{}

	for _, recipient := range definition.Recipients {
		for _, id := range around.recipients[recipient] {
			named[id] = true
		}
	}

	var off []uint

	if definition.Optional {
		var err error
		if off, err = s.sent.SwitchedOffBy(ctx, definition.ID); err != nil {
			return nil, err
		}
	}

	zone := s.zone(ctx)
	byID := make(map[uint]*model.User, len(around.users))

	for _, user := range around.users {
		byID[user.ID] = user
	}

	// may is whether an account is told at all: the ticket is news to it, it can
	// read it, it is in use, and it is here - or the notification tells the
	// absent as well.
	may := func(user *model.User) (bool, error) {
		if user.ID == by || user.IsSystem || !around.reads[user.ID] || user.AccessAt(now) != model.AccessActive ||
			(user.AwayAt(now, zone) && !definition.DespiteOutOfOffice) {
			return false, nil
		}

		if !definition.OncePerDay {
			return true, nil
		}

		already, err := s.sent.SentSince(ctx, definition.ID, ticket.ID, user.ID, s.dayBegun(ctx, now))

		return !already, err
	}

	told := make([]recipientTold, 0, len(named))
	covering := make([]recipientTold, 0)
	seen := map[uint]bool{}

	for _, user := range around.users {
		if !named[user.ID] || slices.Contains(off, user.ID) || user.ID == by {
			continue
		}

		// Covered where the absent agent would have been told were they here.
		if user.AwayAt(now, zone) && user.OutOfOffice.SubstituteID != nil && !user.IsSystem &&
			around.reads[user.ID] && user.AccessAt(now) == model.AccessActive {
			if substitute, ok := byID[*user.OutOfOffice.SubstituteID]; ok {
				covering = append(covering, recipientTold{user: substitute, coveringFor: user.Name})
			}
		}

		ok, err := may(user)
		if err != nil {
			return nil, err
		}

		if ok {
			told = append(told, recipientTold{user: user})
			seen[user.ID] = true
		}
	}

	for _, recipient := range covering {
		if seen[recipient.user.ID] {
			continue
		}

		ok, err := may(recipient.user)
		if err != nil {
			return nil, err
		}

		if ok {
			told = append(told, recipient)
			seen[recipient.user.ID] = true
		}
	}

	return told, nil
}

// dayBegun is the midnight the day of now began at, in the installation's zone.
func (s *NotificationService) dayBegun(ctx context.Context, now time.Time) time.Time {
	zone, err := time.LoadLocation(s.zone(ctx))
	if err != nil {
		zone = time.UTC
	}

	wall := now.In(zone)

	return time.Date(wall.Year(), wall.Month(), wall.Day(), 0, 0, 0, 0, zone)
}
