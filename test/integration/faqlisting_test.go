//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The knowledge base is listed in the order asked for, narrowed by every word of a
// search, by an article's number and by a category with everything below it, and
// counted as it is narrowed, on every database. Only its writers are shown what is
// retired, and may leave it out; an article for every language comes last by
// language, one of an account that is gone last by who wrote it. Outside the staff
// it is asked for the same way, but for what an article does not say there. What
// the listing does not know is refused by the name it was asked by.
func TestTheKnowledgeBaseIsListedAndCountedAsItIsAskedForOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	leaving := a.signInAsGrantedAdministrator(admin, "Adam Leaver", "adam@example.com")

	category := func(name string, parent uint) uint {
		t.Helper()

		var made struct {
			ID uint `json:"id"`
		}

		body := map[string]any{"name": name}
		if parent != 0 {
			body["parentId"] = parent
		}

		admin.must(admin.api(http.MethodPost, "/faq/categories", body), http.StatusCreated, http.StatusOK).Data(t, &made)

		return made.ID
	}

	hardware := category("Hardware", 0)
	printers := category("Printers", hardware)
	accounts := category("accounts", 0)

	type article struct {
		ID     uint   `json:"id"`
		Number string `json:"number"`
		Title  string `json:"title"`
	}

	written := map[string]article{}

	for _, writing := range []struct {
		as                                 *client
		title, body, language, readableFor string
		category                           uint
		retired                            bool
	}{
		{admin, "Paper jam", "Open the flap, then pull.", "en", "public", printers, false},
		{leaving, "New screen", "Ask the service desk.", "", "internal", hardware, false},
		{admin, "password", "Lost? Open the client.", "de", "external", accounts, false},
		{admin, "Old driver", "Gone.", "en", "public", printers, true},
	} {
		var made article

		writing.as.must(writing.as.api(http.MethodPost, "/faq/articles", map[string]any{
			"title": writing.title, "body": writing.body, "language": writing.language, "visibility": writing.readableFor,
			"categoryId": writing.category, "valid": !writing.retired,
		}), http.StatusCreated, http.StatusOK).Data(t, &made)

		written[writing.title] = made
	}

	expect := func(c *client, asked string, total uint, want ...string) {
		t.Helper()

		var listed listOf[article]

		c.must(c.api(http.MethodGet, asked, nil), http.StatusOK).Data(t, &listed)

		var found []string
		for _, article := range listed.Items {
			found = append(found, article.Title)
		}

		if !slices.Equal(found, want) || listed.TotalCount != total {
			t.Errorf("%s lists %q of %d, want %q of %d", asked, found, listed.TotalCount, want, total)
		}
	}

	expect(admin, "/faq/articles", 4, "Old driver", "password", "New screen", "Paper jam")
	expect(admin, "/faq/articles?order=asc&limit=3&page=2", 4, "Old driver")
	expect(admin, "/faq/articles?valid=true&sort=changed", 3, "password", "New screen", "Paper jam")
	expect(admin, "/faq/articles?sort=number&order=asc", 4, "Paper jam", "New screen", "password", "Old driver")
	expect(admin, "/faq/articles?sort=title&order=asc", 4, "New screen", "Old driver", "Paper jam", "password")
	expect(admin, "/faq/articles?sort=language&order=asc", 4, "password", "Old driver", "Paper jam", "New screen")
	expect(admin, "/faq/articles?sort=language", 4, "Old driver", "Paper jam", "password", "New screen")
	expect(admin, "/faq/articles?sort=visibility&order=asc", 4, "New screen", "password", "Old driver", "Paper jam")
	expect(admin, "/faq/articles?sort=category&order=asc", 4, "password", "New screen", "Old driver", "Paper jam")

	expect(admin, path("/faq/articles?category=", hardware), 3, "Old driver", "New screen", "Paper jam")
	expect(admin, path("/faq/articles?category=", printers, "&valid=true"), 1, "Paper jam")
	expect(admin, "/faq/articles?q=JAM+flap", 1, "Paper jam")
	expect(admin, "/faq/articles?q=open", 2, "password", "Paper jam")
	expect(admin, "/faq/articles?q=open*pull", 1, "Paper jam")
	expect(admin, "/faq/articles?q=FAQ%23"+written["password"].Number, 1, "password")
	expect(admin, "/faq/articles?q="+written["password"].Number+"+jam", 0)
	expect(admin, path("/faq/articles?id=", written["Old driver"].ID, ",", written["Paper jam"].ID), 2, "Old driver", "Paper jam")

	admin.must(admin.api(http.MethodPut, "/settings/sysconfig/FAQ::Hook", map[string]any{"value": "KB-"}),
		http.StatusOK, http.StatusNoContent)
	expect(admin, "/faq/articles?q=kb-"+written["New screen"].Number, 1, "New screen")

	type count struct {
		CategoryID uint `json:"categoryId"`
		Count      uint `json:"count"`
	}

	counted := func(c *client, query string) []count {
		t.Helper()

		var counts listOf[count]

		c.must(c.api(http.MethodGet, "/faq/articles/breakdown?"+query, nil), http.StatusOK).Data(t, &counts)

		return counts.Items
	}

	if got, want := counted(admin, path("category=", hardware)), []count{{hardware, 1}, {printers, 2}}; !slices.Equal(got, want) {
		t.Errorf("the hardware's articles are counted as %+v, want %+v", got, want)
	}

	if got, want := counted(admin, "valid=true&q=open"), []count{{printers, 1}, {accounts, 1}}; !slices.Equal(got, want) {
		t.Errorf("the articles about opening are counted as %+v, want %+v", got, want)
	}

	var people listOf[userResponse]

	admin.must(admin.api(http.MethodGet, "/users", nil), http.StatusOK).Data(t, &people)

	gone := people.Items[slices.IndexFunc(people.Items, func(user userResponse) bool { return user.Name == "Adam Leaver" })]

	expect(admin, "/faq/articles?sort=changedBy&order=asc", 4, "New screen", "Old driver", "password", "Paper jam")
	admin.must(admin.api(http.MethodDelete, path("/users/", gone.ID), nil), http.StatusNoContent, http.StatusOK)
	expect(admin, "/faq/articles?sort=changedBy&order=asc", 4, "Old driver", "password", "Paper jam", "New screen")
	expect(admin, "/faq/articles?sort=changedBy", 4, "Old driver", "password", "Paper jam", "New screen")

	admin.must(admin.api(http.MethodPost, "/roles", map[string]any{
		"name": "Knowledge Reader", "permissions": []string{"faq:read"},
	}), http.StatusCreated, http.StatusOK)
	admin.must(admin.api(http.MethodPost, "/users", map[string]any{
		"name": "Rita", "email": "rita@example.com", "roles": []string{"Knowledge Reader"}, "password": "another-password-1",
	}), http.StatusCreated, http.StatusOK)

	reader := a.newClient()
	reader.signIn("rita@example.com", "another-password-1")

	expect(reader, "/faq/articles", 3, "password", "New screen", "Paper jam")
	expect(reader, path("/faq/articles?id=", written["Old driver"].ID, ",", written["Paper jam"].ID), 1, "Paper jam")

	if got, want := counted(reader, ""), []count{{hardware, 1}, {printers, 1}, {accounts, 1}}; !slices.Equal(got, want) {
		t.Errorf("whoever only reads the knowledge base has it counted as %+v, want %+v", got, want)
	}

	nobody := a.newClient()

	expect(nobody, "/portal/faq/articles", 1, "Paper jam")
	expect(nobody, path("/portal/faq/articles?sort=title&order=asc&q=jam&category=", hardware), 1, "Paper jam")
	expect(nobody, "/portal/faq/articles?q="+written["password"].Number, 0)
	expect(nobody, path("/portal/faq/articles?id=", written["Paper jam"].ID, ",", written["New screen"].ID), 1, "Paper jam")

	refused := func(c *client, asked, name string) {
		t.Helper()

		answer := c.api(http.MethodGet, asked, nil)
		if answer.Status != http.StatusBadRequest || !slices.Equal(refusalOf(t, answer).Param, []string{name}) {
			t.Errorf("%s was answered %d: %s", asked, answer.Status, answer.Body)
		}
	}

	for asked, name := range map[string]string{
		"sort=colour": "sort", "order=up": "order", "valid=false": "valid", "category=printers": "category",
		"limit=201": "limit", "page=-1": "page", "q=" + strings.Repeat("word+", 11): "q", "id=1,jam": "id",
	} {
		refused(agent, "/faq/articles?"+asked, name)
	}

	refused(agent, "/faq/articles/breakdown?valid=no", "valid")
	refused(nobody, "/portal/faq/articles?sort=visibility", "sort")
	refused(nobody, "/portal/faq/articles?sort=changedBy", "sort")
}
