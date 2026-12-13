//go:build browser

package browser

import (
	"slices"
	"testing"
)

// A project that takes no hours is not offered where hours are booked, and is
// offered again once it takes them. Whether it does is the server's to say, so the
// project is closed and reopened through the API and the page is asked what it
// made of the answer: the booking form and the stopwatch both choose from it.
func TestAProjectThatTakesNoHoursIsNotOfferedWhereHoursAreBooked(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	type offered struct {
		Form  []string `json:"form"`
		Timer []string `json:"timer"`
	}

	ask := func(status string) offered {
		var got offered

		p.awaitJSON(`(async () => {
			const finished = cache.projects.find((project) => project.name === 'Finished work')
				?? await api('/projects', {
					method: 'POST', body: JSON.stringify({ name: 'Finished work', startDate: '2026-01-01' }),
				});
			await api('/projects/' + finished.id, { method: 'PUT', body: JSON.stringify({ status: '`+status+`' }) });
			await loadProjects();
			const names = (select) => [...document.querySelectorAll(select + ' option')]
				.filter((option) => option.value !== '').map((option) => option.textContent);
			return {
				form: names('#form-timesheet select[name=projectId]'),
				timer: names('#timer-project'),
			};
		})()`, &got)

		return got
	}

	if closed := ask("completed"); slices.Contains(closed.Form, "Finished work") || slices.Contains(closed.Timer, "Finished work") {
		t.Errorf("a completed project is offered for booking: %+v", closed)
	}

	if again := ask("active"); !slices.Contains(again.Form, "Finished work") || !slices.Contains(again.Timer, "Finished work") {
		t.Errorf("a project made active again is not offered for booking: %+v", again)
	}
}
