//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
)

// The knowledge base suggests its articles for what somebody writes about, on
// every database: those that hold a word of it, the one that says most of them
// first, by id and title. A customer is refused, as the staff's knowledge base
// refuses them, and one retired is suggested no more.
func TestTheKnowledgeBaseSuggestsArticlesOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")

	var categories listOf[struct {
		ID uint `json:"id"`
	}]

	admin.must(admin.api(http.MethodGet, "/faq/categories", nil), http.StatusOK).Data(t, &categories)

	written := map[string]uint{}

	for _, article := range []map[string]any{
		{"title": "Räume und ihre Beamer", "body": "Die Übersicht der Räume.", "keywords": "projektor"},
		{"title": "Kabel", "body": "Welches Kabel der Beamer braucht."},
		{"title": "Urlaub", "body": "Wie er beantragt wird."},
	} {
		article["categoryId"] = categories.Items[0].ID

		var made faqArticleResponse

		admin.must(admin.api(http.MethodPost, "/faq/articles", article), http.StatusCreated).Data(t, &made)
		written[made.Title] = made.ID
	}

	suggested := func(about string) []string {
		var found listOf[struct {
			ID    uint   `json:"id"`
			Title string `json:"title"`
		}]

		agnes.must(agnes.api(http.MethodGet, "/faq/suggestions?about="+url.QueryEscape(about), nil), http.StatusOK).
			Data(t, &found)

		var titles []string

		for _, article := range found.Items {
			if written[article.Title] != article.ID {
				t.Errorf("%q is suggested as article %d, and is %d", article.Title, article.ID, written[article.Title])
			}

			titles = append(titles, article.Title)
		}

		return titles
	}

	for about, want := range map[string][]string{
		"Der BEAMER geht nicht":              {"Räume und ihre Beamer", "Kabel"},
		"Kabel für den Beamer":               {"Kabel", "Räume und ihre Beamer"},
		"ÜBERSICHT?":                         {"Räume und ihre Beamer"},
		"Das ist nicht, was wir haben, oder": nil,
	} {
		if titles := suggested(about); !slices.Equal(titles, want) {
			t.Errorf("%q is suggested %q, want %q", about, titles, want)
		}
	}

	admin.must(admin.api(http.MethodPut, path("/faq/articles/", written["Kabel"]), map[string]any{"valid": false}), http.StatusOK)

	if titles := suggested("Beamer"); !slices.Equal(titles, []string{"Räume und ihre Beamer"}) {
		t.Errorf("with the article on cables retired, a projector is suggested %q", titles)
	}

	admin.must(admin.api(http.MethodPost, "/users", map[string]any{
		"name": "Carl", "email": "carl@example.com", "role": "Customer", "password": "customer-password-1",
	}), http.StatusCreated, http.StatusOK)

	carl := a.newClient()
	carl.signIn("carl@example.com", "customer-password-1")
	carl.must(carl.api(http.MethodGet, "/faq/suggestions?about=Beamer", nil), http.StatusForbidden)
}
