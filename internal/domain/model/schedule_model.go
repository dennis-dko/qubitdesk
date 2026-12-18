package model

import (
	"strconv"
	"strings"
	"time"
)

// ScheduleFields is how many components a schedule has: minute, hour, day of
// month, month, day of week.
//
// The framework also accepts a six-part form with seconds. It is not offered
// here: a directory reconciliation that deletes accounts is not something to run
// by the second, and the narrower grammar is the one that can be explained on a
// screen.
const ScheduleFields = 5

// scheduleBounds is the inclusive range of each field, in order.
var scheduleBounds = [ScheduleFields][2]int{
	{0, 59}, // minute
	{0, 23}, // hour
	{1, 31}, // day of month
	{1, 12}, // month
	{0, 6},  // day of week
}

// ValidSchedule reports whether a cron expression is one the scheduler will
// actually accept.
//
// Checked before it is stored, because the framework's own answer to an
// expression it cannot read is a line in the log and no job - so an
// administrator who mistyped one would be told their nightly reconciliation was
// saved, and it would simply never run. The absence of a failure is
// indistinguishable from a directory that has not changed.
//
// An empty expression is valid and means "do not schedule it", which is the
// default and the safe one: a run deletes accounts the directory no longer
// holds, and leaves the tickets they owned without an owner.
//
// It takes less than ScheduleMatches reads, by three forms the scheduler refuses
// and this once let through: a sign on a number, a number before a step's slash -
// "5/20", which the scheduler wants as "5-59/20" - and a star in a list beside
// something else. The scheduler itself is asked in cmd, by
// TestEveryScheduleTheCardsTakeIsOneGoFrRuns.
func ValidSchedule(expression string) bool {
	if !readableSchedule(expression) {
		return false
	}

	for _, field := range strings.Fields(expression) {
		for item := range strings.SplitSeq(field, ",") {
			base, _, stepped := strings.Cut(item, "/")

			switch {
			case strings.Contains(item, "+"):
				return false
			case stepped && base != "*" && !strings.Contains(base, "-"):
				return false
			case item == "*" && field != "*":
				return false
			}
		}
	}

	return true
}

// readableSchedule reports whether ScheduleMatches can read an expression: what
// ValidSchedule takes, and the three forms it took before it was held to the
// scheduler's grammar, so that a backup plan stored in one of them goes on
// running rather than stopping without a word. Saving it again asks for it
// written the scheduler's way.
func readableSchedule(expression string) bool {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return true
	}

	fields := strings.Fields(expression)
	if len(fields) != ScheduleFields {
		return false
	}

	for i, field := range fields {
		if !validScheduleField(field, scheduleBounds[i][0], scheduleBounds[i][1]) {
			return false
		}
	}

	return true
}

// validScheduleField checks one component: a list of items, each of which is a
// star, a step, a range or a number.
func validScheduleField(field string, minimum, maximum int) bool {
	if field == "" {
		return false
	}

	for item := range strings.SplitSeq(field, ",") {
		if !validScheduleItem(item, minimum, maximum) {
			return false
		}
	}

	return true
}

func validScheduleItem(item string, minimum, maximum int) bool {
	// A step: the part before the slash is a star or a range, the part after is
	// a positive number. "*/0" would divide the field into nothing.
	if base, step, found := strings.Cut(item, "/"); found {
		count, err := strconv.Atoi(step)
		if err != nil || count < 1 || count > maximum {
			return false
		}

		return base == "*" || validScheduleRange(base, minimum, maximum)
	}

	if item == "*" {
		return true
	}

	if strings.Contains(item, "-") {
		return validScheduleRange(item, minimum, maximum)
	}

	return validScheduleNumber(item, minimum, maximum)
}

// validScheduleRange checks "a-b", which has to run upwards: "5-1" describes no
// minutes at all rather than the eleven somebody probably meant.
func validScheduleRange(item string, minimum, maximum int) bool {
	from, to, found := strings.Cut(item, "-")
	if !found {
		return validScheduleNumber(item, minimum, maximum)
	}

	low, err := strconv.Atoi(from)
	if err != nil {
		return false
	}

	high, err := strconv.Atoi(to)
	if err != nil {
		return false
	}

	return low >= minimum && high <= maximum && low <= high
}

func validScheduleNumber(item string, minimum, maximum int) bool {
	value, err := strconv.Atoi(item)

	return err == nil && value >= minimum && value <= maximum
}

// ScheduleMatches reports whether a schedule names the minute a moment falls in,
// read in the moment's own zone. An empty or invalid schedule names none.
//
// It reads a schedule the way the framework's scheduler does, so a schedule
// written for one runs the same in the other: a day of the month and a day of
// the week are alternatives when both are given, and only the one that is given
// counts when the other is a star.
func ScheduleMatches(expression string, at time.Time) bool {
	if strings.TrimSpace(expression) == "" || !readableSchedule(expression) {
		return false
	}

	fields := strings.Fields(expression)

	in := func(field int, value int) bool {
		return scheduleNames(fields[field], scheduleBounds[field][0], scheduleBounds[field][1], value)
	}

	if !in(0, at.Minute()) || !in(1, at.Hour()) || !in(3, int(at.Month())) {
		return false
	}

	dayOfMonth, dayOfWeek := fields[2] != "*", fields[4] != "*"

	switch {
	case dayOfMonth && dayOfWeek:
		return in(2, at.Day()) || in(4, int(at.Weekday()))
	case dayOfMonth:
		return in(2, at.Day())
	default:
		return in(4, int(at.Weekday()))
	}
}

// scheduleNames reports whether a field of a readable schedule names a value. A
// number before a step's slash starts the step there and runs to the end of the
// field, as it does in the cron it was written for.
func scheduleNames(field string, minimum, maximum, value int) bool {
	for item := range strings.SplitSeq(field, ",") {
		from, to, step := minimum, maximum, 1

		base := item
		if before, after, stepped := strings.Cut(item, "/"); stepped {
			base = before
			step, _ = strconv.Atoi(after)
		}

		switch {
		case base == "*":
		case strings.Contains(base, "-"):
			low, high, _ := strings.Cut(base, "-")
			from, _ = strconv.Atoi(low)
			to, _ = strconv.Atoi(high)
		default:
			from, _ = strconv.Atoi(base)
			if step == 1 && !strings.Contains(item, "/") {
				to = from
			}
		}

		if value >= from && value <= to && (value-from)%step == 0 {
			return true
		}
	}

	return false
}
