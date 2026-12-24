package model_test

import (
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A day starts at its midnight, and at one o'clock where the clocks of its zone
// go forward over that midnight; the moment before it is the day before either
// way.
func TestADayStartsWhenItsZonesClocksFirstReadIt(t *testing.T) {
	day := func(month time.Month, day int) time.Time {
		return time.Date(2026, month, day, 0, 0, 0, 0, time.UTC)
	}

	for _, tc := range []struct {
		zone string
		day  time.Time
		hour int
	}{
		{"UTC", day(time.March, 29), 0},
		{"Europe/Berlin", day(time.March, 29), 0},
		{"America/Santiago", day(time.September, 5), 0},
		{"America/Santiago", day(time.September, 6), 1},
		{"America/Santiago", day(time.September, 7), 0},
		{"Atlantic/Azores", day(time.March, 29), 1},
		{"Africa/Cairo", day(time.April, 24), 1},
	} {
		zone, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}

		start := model.DayStart(tc.day, zone)

		if !model.CalendarDay(start).Equal(tc.day) || start.Hour() != tc.hour || start.Minute() != 0 {
			t.Errorf("%s: the %s starts %v, want at %d o'clock", tc.zone, tc.day.Format(time.DateOnly), start, tc.hour)
		}

		if before := start.Add(-time.Nanosecond); !model.CalendarDay(before).Equal(tc.day.AddDate(0, 0, -1)) {
			t.Errorf("%s: the moment before the %s starts is %v, want the day before",
				tc.zone, tc.day.Format(time.DateOnly), before)
		}
	}
}
