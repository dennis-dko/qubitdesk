package model_test

import (
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A reader misses what somebody else wrote since their moment until they open
// it, and what the application wrote like anybody's. Their own article they miss
// only once the mail server turned it away for good.
func TestAReaderMissesWhatOthersWroteUntilTheyOpenIt(t *testing.T) {
	since := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	reader := model.Reader{UserID: 7, ReadUntil: since}
	own, colleague := uint(7), uint(8)

	later := since.Add(2 * time.Hour)
	waiting := &model.ArticleSending{Attempts: 1, NextAttemptAt: &later, LastError: "421 try again later"}
	sent := &model.ArticleSending{Attempts: 1, SentAt: &later}
	turnedAway := &model.ArticleSending{Attempts: 1, LastError: "550 no such recipient"}

	for name, tc := range map[string]struct {
		author  *uint
		at      time.Time
		sending *model.ArticleSending
		opened  bool
		want    bool
	}{
		"a colleague's":                     {&colleague, since.Add(time.Hour), nil, false, true},
		"a colleague's, opened":             {&colleague, since.Add(time.Hour), nil, true, false},
		"their own":                         {&own, since.Add(time.Hour), nil, false, false},
		"their own, waiting to go out":      {&own, since.Add(time.Hour), waiting, false, false},
		"their own, gone out":               {&own, since.Add(time.Hour), sent, false, false},
		"their own, turned away":            {&own, since.Add(time.Hour), turnedAway, false, true},
		"their own, turned away and opened": {&own, since.Add(time.Hour), turnedAway, true, false},
		"a customer's or the system":        {nil, since.Add(time.Hour), nil, false, true},
		"at the moment itself":              {&colleague, since, nil, false, true},
		"from before":                       {&colleague, since.Add(-time.Second), nil, false, false},
	} {
		article := &model.Article{AuthorID: tc.author, CreatedAt: tc.at, Sending: tc.sending}
		if got := reader.Misses(article, tc.opened); got != tc.want {
			t.Errorf("an article %s: missed is %v, want %v", name, got, tc.want)
		}
	}
}
