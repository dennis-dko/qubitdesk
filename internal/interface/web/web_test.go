package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/interface/web"
)

// nextMarker is what the stand-in for the API routes behind the UI middleware
// answers with.
const nextMarker = "API REACHED"

// unbrandedServer serves the page of an installation that has not named itself,
// for the cases about caching, routing, what is shadowed and what the files say,
// none of which depends on it.
//
// One for all of them, because making one draws the icons an installation is
// given. Made for every file a case reads, that was most of what the package
// took: each script the page was split into added to it, until the race detector
// ran into its ten minutes.
var unbrandedServer = sync.OnceValue(func() http.Handler {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(nextMarker))
	})

	return web.Handler(nil)(next)
})

// brandedServer is unbrandedServer with an installation that has named itself.
func brandedServer(branding web.Branding) http.Handler {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(nextMarker))
	})

	return web.Handler(func(context.Context) web.Branding { return branding })(next)
}

func get(t *testing.T, method, path string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	unbrandedServer().ServeHTTP(rec, httptest.NewRequest(method, path, nil))

	return rec
}

func TestServesEmbeddedIndex(t *testing.T) {
	rec := get(t, http.MethodGet, "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if !strings.Contains(rec.Body.String(), "<title>QubitDesk</title>") {
		t.Error("expected the embedded index.html")
	}
}

func TestServesEmbeddedAssets(t *testing.T) {
	paths := []string{"/app.css"}
	for _, script := range everyScript(t) {
		paths = append(paths, "/"+script)
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			rec := get(t, http.MethodGet, path)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for %s, got %d", path, rec.Code)
			}

			if rec.Body.Len() == 0 {
				t.Errorf("%s served empty", path)
			}
		})
	}
}

// The API must never be shadowed by the file server, even for paths that do
// not exist as files.
func TestAPIPathsPassThrough(t *testing.T) {
	// /favicon.ico is deliberately not in this list any more. It was, and the
	// consequence was that the one path browsers ask for by name reached an API
	// that has no route for it and answered 404 - see
	// TestTheFaviconIsServedRatherThanPassedToTheAPI.
	paths := []string{
		"/api/v1/users",
		"/.well-known/alive",
		"/.well-known/health",
		"/metrics",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			rec := get(t, http.MethodGet, path)

			if rec.Body.String() != nextMarker {
				t.Errorf("%s should reach the API, got %q", path, rec.Body.String())
			}
		})
	}
}

// The tab icon is a file, and it is served.
//
// The markup carries one, so a browser that reads the page was always fine. What
// was not fine is everything that asks for the file by name and never sees the
// markup: a bookmark, a restored tab, a pinned shortcut, a feed reader. Those
// asked for /favicon.ico, which was routed to the API, which has no such route.
func TestTheFaviconIsServedRatherThanPassedToTheAPI(t *testing.T) {
	for _, tc := range []struct{ path, wantType string }{
		{"/favicon.ico", "image/"},
		{"/favicon.svg", "image/svg+xml"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rec := get(t, http.MethodGet, tc.path)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rec.Code)
			}

			if rec.Body.String() == nextMarker {
				t.Fatal("the request reached the API instead of the file")
			}

			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, tc.wantType) {
				t.Errorf("served as %q, want %s...", got, tc.wantType)
			}

			if rec.Body.Len() == 0 {
				t.Error("the icon is empty")
			}
		})
	}
}

// Non-GET requests belong to the API even on UI-looking paths, otherwise a
// POST would be answered with HTML.
func TestNonGetRequestsPassThrough(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			rec := get(t, method, "/")

			if rec.Body.String() != nextMarker {
				t.Errorf("%s / should reach the API, got %q", method, rec.Body.String())
			}
		})
	}
}

// A deep link must render the app rather than 404, so a browser reload on a
// client-side route still works.
func TestUnknownUIPathFallsBackToIndex(t *testing.T) {
	rec := get(t, http.MethodGet, "/tickets/42")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if !strings.Contains(rec.Body.String(), "<title>QubitDesk</title>") {
		t.Error("expected the SPA fallback to serve index.html")
	}
}
