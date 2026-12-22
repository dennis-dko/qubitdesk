package sqldb_test

import (
	"maps"
	"testing"
)

// An installation that kept an answer template or a category of its knowledge
// base under a shipped name before those shipped keeps its own as it wrote it,
// and is given the others beside it.
func TestWhatShipsLeavesANameAlreadyTakenToTheInstallation(t *testing.T) {
	db, before, after := splitChain(t, 20261225020000)

	before()

	for _, statement := range []string{
		"INSERT INTO response_templates (name, subject, body) VALUES ('Salutation', '', 'Hi there.')",
		"INSERT INTO faq_categories (name, description) VALUES ('Misc', 'Whatever is left.')",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}

	after()

	rows, err := db.Query(`SELECT 'template ' || name, CASE name WHEN 'Salutation' THEN body ELSE 'shipped' END
		FROM response_templates UNION ALL SELECT 'category ' || name, description FROM faq_categories`)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = rows.Close() }()

	kept := map[string]string{}

	for rows.Next() {
		var name, says string

		if err := rows.Scan(&name, &says); err != nil {
			t.Fatal(err)
		}

		if _, twice := kept[name]; twice {
			t.Errorf("%s is there twice", name)
		}

		kept[name] = says
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if want := map[string]string{
		"template Salutation": "Hi there.", "template Anrede": "shipped", "template Example": "shipped",
		"category Misc": "Whatever is left.",
	}; !maps.Equal(kept, want) {
		t.Errorf("the installation keeps %v, want %v", kept, want)
	}
}
