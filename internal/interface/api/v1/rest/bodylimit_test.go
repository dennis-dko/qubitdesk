package rest_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/interface/api/v1/rest"
)

// An article is written with its files in the request, wherever one is written: a
// ticket opened and an answer, on the staff's side and in the portal. Nothing else
// that takes JSON is let grow to what files need.
func TestAnArticlesFilesFitIntoTheRequestThatWritesIt(t *testing.T) {
	t.Parallel()

	limited := rest.LimitRequestBody()(passes())

	for _, tc := range []struct {
		method, path string
		takes        bool
	}{
		{http.MethodPost, "/api/v1/tickets", true},
		{http.MethodPost, "/api/v1/tickets/12/articles", true},
		{http.MethodPost, "/api/v1/portal/tickets", true},
		{http.MethodPost, "/api/v1/portal/tickets/12/articles", true},
		{http.MethodPut, "/api/v1/tickets/12", false},
		{http.MethodPost, "/api/v1/tickets/12/merge", false},
		{http.MethodPut, "/api/v1/tickets/12/articles", false},
		{http.MethodPost, "/api/v1/faq/articles", false},
		{http.MethodPost, "/api/v1/ticket-states", false},
		{http.MethodPost, "/api/v1/auth/login", false},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.ContentLength = model.MaxArticleFilesBytes / 3 * 4

		w := httptest.NewRecorder()
		limited.ServeHTTP(w, r)

		if took := w.Code == http.StatusOK; took != tc.takes || !took && w.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s %s with the files of an article was answered %d; want them taken: %t",
				tc.method, tc.path, w.Code, tc.takes)
		}
	}
}
