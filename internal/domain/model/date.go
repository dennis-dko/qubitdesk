package model

import "time"

// CalendarDay is the day an instant falls on, expressed the way every stored
// date in this application is: midnight UTC.
//
// A date here answers "which day", and that question has no time of day in it
// and no zone either - 3 July is 3 July whether it is read in Berlin or in Los
// Angeles. A date posted as "2026-07-03" parses to midnight UTC and is stored
// that way, so anything built from a clock has to arrive in the same shape or
// the same field holds two different things.
//
// The calendar fields are read in the instant's own location, which is the
// point: midnight in Berlin is still the third there, and stays the third here.
func CalendarDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// DayStart is the moment a day begins in a zone: its midnight there, or one
// o'clock where the clocks go forward over that midnight and the day has none -
// in Santiago and on the Azores, one Sunday a year.
//
// time.Date answers eleven the evening before for such a midnight. Taken for the
// day, that is the day before: a deadline stepping from one midnight to the next
// never got past it, and whatever counts from a day's start counted an hour of
// the day before with it.
func DayStart(day time.Time, zone *time.Location) time.Time {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone)
	if CalendarDay(start).Before(CalendarDay(day)) {
		_, start = start.ZoneBounds()
	}

	return start
}
