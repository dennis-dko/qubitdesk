package model_test

import (
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A reader misses what somebody else wrote since their moment until they open
// it: their own article never, what the application wrote like anybody's.
func TestAReaderMissesWhatOthersWroteUntilTheyOpenIt(t *testing.T) {
	since := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	reader := model.Reader{UserID: 7, ReadUntil: since}
	own, colleague := uint(7), uint(8)

	for name, tc := range map[string]struct {
		author *uint
		at     time.Time
		opened bool
		want   bool
	}{
		"a colleague's":              {&colleague, since.Add(time.Hour), false, true},
		"a colleague's, opened":      {&colleague, since.Add(time.Hour), true, false},
		"their own":                  {&own, since.Add(time.Hour), false, false},
		"a customer's or the system": {nil, since.Add(time.Hour), false, true},
		"at the moment itself":       {&colleague, since, false, true},
		"from before":                {&colleague, since.Add(-time.Second), false, false},
	} {
		article := &model.Article{AuthorID: tc.author, CreatedAt: tc.at}
		if got := reader.Misses(article, tc.opened); got != tc.want {
			t.Errorf("an article %s: missed is %v, want %v", name, got, tc.want)
		}
	}
}
