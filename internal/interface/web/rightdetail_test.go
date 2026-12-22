package web_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// TestARightIsDescribedByWhatItOpens holds the legend of the rights to the
// handlers that ask for them. A description is all somebody handing out a right
// has to go by, and it is written by hand beside code that moves: once the text
// modules had a right of their own, the teams' right went on promising them in
// German, and the administrator's promised the mailboxes in both languages long
// after those had gone to the communication.
//
// So each subject below is named by the right its handler asks for, and by no
// other. The right is read from the handler rather than written here, or this
// would be one more place to forget.
func TestARightIsDescribedByWhatItOpens(t *testing.T) {
	english, german := scriptWords(t, "PERMISSION_DETAILS"), dictionaries(t)["de"]
	rights := rightsByConstant(t)

	for _, subject := range []struct{ handler, method, english, german string }{
		{"service_level_handler.go", "Create", "service levels", "Service-Level"},
		{"calendar_handler.go", "Create", "calendars", "Kalender"},
		{"response_template_handler.go", "Create", "text modules", "Textbausteine"},
		{"mail_account_handler.go", "Create", "mailboxes", "E-Mail-Konten"},
		{"mail_server_handler.go", "Save", "outgoing server", "Postausgang"},
		{"mail_filter_handler.go", "Create", "mail filters", "E-Mail-Filter"},
		{"notification_definition_handler.go", "Create", "notifications", "Benachrichtigungen"},
		{"dynamic_field_handler.go", "Create", "fields of its own", "dynamische Felder"},
		{"macro_handler.go", "Create", "macros", "Makros"},
		{"faq_handler.go", "CreateCategory", "categories", "Kategorien"},
	} {
		right := rightAskedBy(t, rights, subject.handler, subject.method)

		for each := range permissionRights(t) {
			for _, said := range []struct{ language, word, description string }{
				{"English", subject.english, english[each]},
				{"German", subject.german, german["perm.desc."+each]},
			} {
				names := strings.Contains(strings.ToLower(said.description), strings.ToLower(said.word))

				if each == right && !names {
					t.Errorf("%s opens the %s and does not say so in %s: %s", each, subject.english, said.language, said.description)
				}

				if each != right && names {
					t.Errorf("%s names the %s in %s, which take %s: %s", each, subject.english, said.language, right, said.description)
				}
			}
		}
	}
}

// TestWhatIsSaidOfTheFixedRolesNamesThem holds every sentence about the roles
// nobody can change to the ones that are: four of the twenty-three that ship.
// While the application shipped three roles and all of them were fixed, "the
// roles shipped with the application stay as they are" was true; the sentence
// stayed when the roles were rebuilt, and told whoever keeps the roles that
// Ticket Agent could not be changed, which it can.
func TestWhatIsSaidOfTheFixedRolesNamesThem(t *testing.T) {
	var document struct {
		Paths map[string]map[string]struct {
			Description string `json:"description"`
		} `json:"paths"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatalf("the served openapi.json is not valid JSON: %v", err)
	}

	german := dictionaries(t)["de"]

	for where, sentence := range map[string]string{
		"the right to keep roles, in English": scriptWords(t, "PERMISSION_DETAILS")["roles:write"],
		"the right to keep roles, in German":  german["perm.desc.roles:write"],
		"the roles' import, in English":       englishOfTheKeys(t)["sheet.roles.text"],
		"the roles' import, in German":        german["sheet.roles.text"],
		"PUT /roles/{id} in the API":          document.Paths["/roles/{id}"]["put"].Description,
		"POST /roles/import in the API":       document.Paths["/roles/import"]["post"].Description,
	} {
		for _, role := range model.FixedRoles() {
			if !strings.Contains(sentence, role) {
				t.Errorf("%s does not name %s as a role that stays as it is: %q", where, role, sentence)
			}
		}
	}
}

// rightsByConstant is every right by the constant the handlers ask for it by.
func rightsByConstant(t *testing.T) map[string]string {
	t.Helper()

	source, err := os.ReadFile(filepath.Join("..", "..", "domain", "model", "permission_model.go"))
	if err != nil {
		t.Fatalf("reading the permission model: %v", err)
	}

	rights := map[string]string{}
	for _, match := range regexp.MustCompile(`(Perm\w+)\s*=\s*"([a-z:]+)"`).FindAllStringSubmatch(string(source), -1) {
		rights[match[1]] = match[2]
	}

	return rights
}

// rightAskedBy is the right a handler's method asks for, read from its source.
func rightAskedBy(t *testing.T, rights map[string]string, handler, method string) string {
	t.Helper()

	source, err := os.ReadFile(filepath.Join("..", "api", "v1", "rest", handler))
	if err != nil {
		t.Fatalf("reading the handler: %v", err)
	}

	_, body, found := strings.Cut(string(source), ") "+method+"(c *gofr.Context)")
	if !found {
		t.Fatalf("%s has no method %s", handler, method)
	}

	asked := regexp.MustCompile(`authz\.Require\(c, model\.(Perm\w+)\)`).FindStringSubmatch(body)
	if asked == nil || rights[asked[1]] == "" {
		t.Fatalf("%s's %s asks for no right this test can read", handler, method)
	}

	return rights[asked[1]]
}
