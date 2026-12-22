package model

// ServiceLevel is what a ticket is owed: how long until the first answer, how
// long between answers, and how long until it is solved, each in minutes of
// service time counted in a calendar - around the clock where it names none -
// and zero where that promise is not made.
type ServiceLevel struct {
	ID                   uint
	Name                 string
	Description          string
	CalendarID           *uint
	FirstResponseMinutes int
	UpdateMinutes        int
	SolutionMinutes      int
	Valid                bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool

	// WarnPercent is how much of each promise's time has passed when the agents
	// around a ticket are warned that it is about to run out: 80 warns once four
	// fifths of it have, in the level's calendar; zero warns of nothing.
	WarnPercent int
}

// MaxServiceMinutes bounds a promise to a year of minutes; a longer one is a
// typing slip, and a deadline searched for across it would only be found by
// accident.
const MaxServiceMinutes = 366 * 24 * 60

// MaxWarnPercent is the most of a promise's time a warning waits for: at a
// hundred it would come with the promise running out, which is told of by
// itself.
const MaxWarnPercent = 99
