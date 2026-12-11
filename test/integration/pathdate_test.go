//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"
)

// A day named in the address is read the same way on every route that names one,
// and one that is not a calendar day is refused naming the part of the address
// that was wrong. A query's date takes a moment as well; an address takes the day
// alone, because it names a record that is kept by its day.
func TestADayInTheAddressIsReadOneWayOnEveryRoute(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	workday := map[string]any{"start": "08:00", "end": "16:00", "breakMinutes": 30}

	for _, route := range []struct {
		method, prefix, field string
		body                  any
	}{
		{http.MethodDelete, "/me/absences/", "day", nil},
		{http.MethodDelete, "/me/schedules/", "validFrom", nil},
		{http.MethodPut, "/me/workdays/", "date", workday},
		{http.MethodDelete, "/me/workdays/", "date", nil},
	} {
		for _, day := range []string{"2026-13-01", "4.8.2026", "2026-08-04T00:00:00Z"} {
			refused := worker.api(route.method, route.prefix+day, route.body)

			var reason struct {
				Error struct {
					Code  string   `json:"code"`
					Param []string `json:"param"`
				} `json:"error"`
			}

			if err := json.Unmarshal(refused.Body, &reason); err != nil {
				t.Fatalf("%s %s%s answered no JSON: %v\n%s", route.method, route.prefix, day, err, refused.Body)
			}

			if refused.Status != http.StatusBadRequest || reason.Error.Code != "invalidFields" ||
				len(reason.Error.Param) != 1 || reason.Error.Param[0] != route.field {
				t.Errorf("%s %s%s answered %d, %q %v; want 400, invalidFields naming %s",
					route.method, route.prefix, day, refused.Status, reason.Error.Code, reason.Error.Param, route.field)
			}
		}
	}
}
