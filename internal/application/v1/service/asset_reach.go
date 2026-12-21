package service

import (
	"slices"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// furthestReach gathers how far a caller reaches into something - a team, an
// asset class - from every role it holds, working in it winning over reading.
type furthestReach struct {
	level   model.AccessLevel
	reached bool
}

func (r *furthestReach) add(at model.AccessLevel) {
	if at != "" && (!r.reached || at == model.AccessWrite) {
		r.level, r.reached = at, true
	}
}

// ClassReach is how far a caller reaches into an asset class: the furthest any
// of its roles reaches, through reaching every class or through the class
// itself - as a team is reached, and as the help desk QubitDesk follows gives
// its asset roles their classes.
func ClassReach(caller *Principal, classID uint) (model.AccessLevel, bool) {
	var reach furthestReach

	for _, role := range caller.heldRoles() {
		reach.add(role.AllClasses)

		for _, entry := range role.Classes {
			if entry.ClassID == classID {
				reach.add(entry.Level)
			}
		}
	}

	return reach.level, reach.reached
}

// readableClasses are the asset classes a caller reads the items of: every one,
// or those its roles name one by one.
func readableClasses(caller *Principal) (every bool, classes []uint) {
	for _, role := range caller.heldRoles() {
		if role.AllClasses != "" {
			return true, nil
		}

		for _, entry := range role.Classes {
			if entry.Level != "" && !slices.Contains(classes, entry.ClassID) {
				classes = append(classes, entry.ClassID)
			}
		}
	}

	return false, classes
}
