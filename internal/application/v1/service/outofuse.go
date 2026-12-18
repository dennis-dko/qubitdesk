package service

import (
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// outOfUse refuses an account out of use at now for something it would newly be
// given - a ticket, a change, a work order - and is nil for one in use. Only a
// new choice asks: what names the account already goes on naming it, as a
// retired value stays where it was chosen, because taking an account out of
// use is how somebody who has left keeps their name on what they did. QubitDesk
// offers and gives valid agents alone.
func outOfUse(user *model.User, now time.Time) error {
	if user.AccessAt(now) == model.AccessActive {
		return nil
	}

	return apperror.Conflictf("%s is out of use and cannot be chosen", user.Name).
		WithCode("accountOutOfUse", user.Name)
}
