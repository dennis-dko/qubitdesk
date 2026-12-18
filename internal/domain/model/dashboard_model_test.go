package model_test

import (
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A tile its owner put away is kept in the arrangement, in its place, with a
// "-" before its name - so it comes back where it stood - and a tile is still
// one tile: named twice, once put away and once not, is refused like any other
// name twice.
func TestAnArrangementKeepsAPutAwayTileInItsPlace(t *testing.T) {
	for order, want := range map[string]bool{
		"version,-backup,changes": true,
		"-version":                true,
		"version,-version":        false,
		"--version":               false,
		"-":                       false,
		"version,-Backup":         false,
	} {
		if got := model.IsValidDashboard(strings.Split(order, ",")); got != want {
			t.Errorf("%q kept as an arrangement: %v, want %v", order, got, want)
		}
	}
}
