package main

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/config"
	"gofr.dev/pkg/gofr/container"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Every schedule the cards take is one GoFr's scheduler runs.
//
// The directory's run is handed to GoFr's AddCronJob at the start, and GoFr's
// answer to a schedule it cannot read is a line in the log and no job: a run
// saved in one never happens and nothing says so, which is what ValidSchedule is
// there to prevent. So it is asked of GoFr itself, at every bump, over the forms
// the two grammars can disagree about: "5/20", a sign on a number and a star
// inside a list each passed ValidSchedule and are refused by GoFr, and GoFr
// v1.64.0 never returned from "*/0".
func TestEveryScheduleTheCardsTakeIsOneGoFrRuns(t *testing.T) {
	crontab := gofr.NewCron(container.NewContainer(config.NewMockConfig(map[string]string{})))
	t.Cleanup(crontab.Stop)

	// A check that took nothing would pass everything below, so what people
	// write has to be taken first.
	for _, expression := range writtenSchedules {
		if !model.ValidSchedule(expression) {
			t.Errorf("%q is refused by the cards", expression)
		}
	}

	for i, expression := range scheduleCorpus() {
		if !model.ValidSchedule(expression) {
			continue
		}

		answer := make(chan error, 1)

		go func() { answer <- crontab.AddJob(expression, "probe-"+strconv.Itoa(i), func(*gofr.Context) {}) }()

		select {
		case err := <-answer:
			if err != nil {
				t.Errorf("%q is taken by the cards and refused by GoFr: %v", expression, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%q is taken by the cards and GoFr has not returned from it in 5s", expression)
		}
	}
}

// writtenSchedules are schedules the way people write them.
var writtenSchedules = []string{
	"0 3 * * *", "*/15 * * * *", "0 9-17/4 * * *", "30 2 * * 0,4", "0 0 1 * 1", "*/15,30 * * * *",
	"1-10/5,30 * * * *", "5-59/20 * * * *", "  0   3 * * *  ", "05 3 * * *",
}

// scheduleCorpus is every item built from the pieces below, alone in each field
// and in pairs in the first, beside writtenSchedules and some that are nearly
// right.
func scheduleCorpus() []string {
	bases := []string{"*", "", "0", "5", "05", "+5", "-0", "59", "60", "1-5", "5-1", "0-59", "0-60", "+1-5", "1-+5", "*-5"}
	steps := []string{"", "/0", "/1", "/5", "/+5", "/60", "/99", "/", "/5/2", "/5-10"}

	var items []string

	for _, base := range bases {
		for _, step := range steps {
			items = append(items, base+step)
		}
	}

	corpus := append([]string{
		"0 3 * * 1,", "0 3 * * ,1", "0 3 * * 1,,2", "0 3 * * MON", "0 0 * * 7", "0 3 * *", "0 0 3 * * *",
		"0 3 * * *,1", "0 3 * * 1,*", "5/20 * * * *",
	}, writtenSchedules...)

	for _, item := range items {
		for field := range model.ScheduleFields {
			parts := strings.Fields("* * * * *")
			parts[field] = item
			corpus = append(corpus, strings.Join(parts, " "))
		}

		for _, other := range items {
			corpus = append(corpus, item+","+other+" * * * *")
		}
	}

	return corpus
}
