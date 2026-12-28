package web_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// ticketStates reads the states a ticket ships with, out of the migration that
// seeds them: they are rows now, and what an installation starts with is what
// that migration writes.
func ticketStates(t *testing.T) map[string]struct{} {
	return seededNames(t, "seedTicketStates", `\{"([a-z-]+)", "[a-z-]+", (?:true|false)\}`)
}

// shippedPriorities reads the priorities that ship, as ticketStates reads the
// states.
func shippedPriorities(t *testing.T) map[string]struct{} {
	return seededNames(t, "seedTicketPriorities", `"([a-z0-9-]+)"`)
}

// shippedCatalogValues reads the values of the general catalog that ship, as
// ticketStates reads the states: the configuration items' lists, and change
// management's, which a seed of its own adds without a functionality.
func shippedCatalogValues(t *testing.T) map[string]struct{} {
	return both(seededNames(t, "seedGeneralCatalog", `\{"[^"]+", "([a-z-]+)", "[a-z]*"\}`),
		seededNames(t, "seedChangeCatalog", `\{"[^"]+", "([a-z0-9-]+)"\}`))
}

// shippedCatalogClasses reads the classes of the general catalog that ship.
func shippedCatalogClasses(t *testing.T) map[string]struct{} {
	return both(seededNames(t, "seedGeneralCatalog", `\{"([^"]+)", "[a-z-]+", "[a-z]*"\}`),
		seededNames(t, "seedChangeCatalog", `\{"([^"]+)", "[a-z0-9-]+"\}`))
}

// both is the names of two seeds together.
func both(a, b map[string]struct{}) map[string]struct{} {
	for name := range b {
		a[name] = struct{}{}
	}

	return a
}

// shippedTicketTypes reads the ticket types that ship, as ticketStates reads the
// states.
func shippedTicketTypes(t *testing.T) map[string]struct{} {
	return seededNames(t, "seedTicketTypes", `"([a-z-]+)"`)
}

// seededNames reads the names one seeding migration writes, with the pattern
// that picks a name out of its list - and stops the test where the migration has
// gone, rather than holding the words to nothing.
func seededNames(t *testing.T, function, name string) map[string]struct{} {
	t.Helper()

	names := map[string]struct{}{}

	for _, match := range regexp.MustCompile(name).FindAllSubmatch(seedList(t, function), -1) {
		names[string(match[1])] = struct{}{}
	}

	if len(names) == 0 {
		t.Fatalf("read no names out of %s", function)
	}

	return names
}

// seedSource is one seeding migration, as its source spells it.
func seedSource(t *testing.T, function string) []byte {
	t.Helper()

	source, err := os.ReadFile(filepath.Join("..", "..", "..",
		"internal", "infrastructure", "persistence", "migration", "migration.go"))
	if err != nil {
		t.Fatalf("reading the migrations: %v", err)
	}

	seed := regexp.MustCompile(`(?s)func ` + function + `\(.*?\n}\n`).Find(source)
	if seed == nil {
		t.Fatalf("the migrations no longer seed in %s", function)
	}

	return seed
}

// seedList is the list one seeding migration walks - only the list, because a
// statement above it has quoted words too.
func seedList(t *testing.T, function string) []byte {
	t.Helper()

	list := regexp.MustCompile(`(?s)range \[\](?:string|struct ?\{.*?\})\{(.*?)\s*\} \{`).
		FindSubmatch(seedSource(t, function))
	if list == nil {
		t.Fatalf("%s no longer walks a list of what it seeds", function)
	}

	return list[1]
}

// scriptTitles reads one of the script's tables of English titles, by its name.
func scriptTitles(t *testing.T, table string) map[string]struct{} {
	t.Helper()

	body := regexp.MustCompile(`(?s)const ` + table + ` = \{(.*?)\n\};`).FindStringSubmatch(pageScript(t))
	if body == nil {
		t.Fatalf("app.js has no %s", table)
	}

	titles := map[string]struct{}{}

	// A key is quoted where it is not a plain name - the general catalog's
	// classes carry colons - and bare where it is.
	for _, match := range regexp.MustCompile(`(?m)^\s*(?:'([^']+)'|([A-Za-z-]+)):`).FindAllStringSubmatch(body[1], -1) {
		titles[match[1]+match[2]] = struct{}{}
	}

	return titles
}

// Every state, priority and ticket type that ships has a German word and an
// English title, and neither table names one that does not ship.
//
// The badge and the tables are drawn as t(`status.${status}`) and the like from
// whatever the server sent, so no literal key appears in the source and the
// coverage tests cannot see these. The shipped names are identifiers, so without
// both a reader is shown "1-very-high" - which is how "active" once sat in the
// middle of an otherwise German table - and a title left behind by a value that
// went is a word nobody notices is wrong. A value an installation adds is shown
// as it was typed, the only sensible answer for a word this application has never
// seen. The types a state can have are held the same way, to model.StateTypes,
// because the form offers them from the script's table - and so are what an
// answer to a closed ticket does and how far a role reaches into a queue, to
// model.FollowUps and model.AccessLevels.
func TestEveryShippedValueAndStateTypeIsNamedInBothLanguages(t *testing.T) {
	dict, ok := dictionaries(t)["de"]
	if !ok {
		t.Fatal("there is no German dictionary")
	}

	words := tableWords(t)
	set := func(prefix string) map[string]struct{} {
		known := map[string]struct{}{}
		for _, word := range words[prefix] {
			known[word] = struct{}{}
		}

		return known
	}

	for _, family := range []struct {
		prefix, titles string
		shipped        map[string]struct{}
	}{
		{"status.", "SHIPPED_STATE_TITLES", ticketStates(t)},
		{"priority.", "SHIPPED_PRIORITY_TITLES", shippedPriorities(t)},
		{"tickettype.", "SHIPPED_TYPE_TITLES", shippedTicketTypes(t)},
		{"catalogvalue.", "SHIPPED_CATALOG_TITLES", shippedCatalogValues(t)},
		{"catalogclass.", "CATALOG_CLASS_TITLES", shippedCatalogClasses(t)},
		{"functionality.", "FUNCTIONALITY_TITLES", set("functionality.")},
		{"statetype.", "STATE_TYPE_TITLES", set("statetype.")},
		{"followup.", "FOLLOW_UP_TITLES", set("followup.")},
		{"queueaccess.", "ACCESS_TITLES", set("queueaccess.")},
		{"roleusage.", "USAGE_TITLES", set("roleusage.")},
		{"classaccess.", "CLASS_ACCESS_TITLES", set("classaccess.")},
		{"channel.", "CHANNEL_TITLES", set("channel.")},
		{"macrostep.", "MACRO_STEP_TITLES", set("macrostep.")},
		{"planevent.", "PLAN_EVENT_TITLES", set("planevent.")},
		{"runtrigger.", "RUN_TRIGGER_TITLES", set("runtrigger.")},
		{"recipient.", "RECIPIENT_TITLES", set("recipient.")},
		{"sender.", "SENDER_TITLES", set("sender.")},
		{"filterfield.", "FILTER_FIELD_TITLES", set("filterfield.")},
		{"filterop.", "FILTER_OPERATOR_TITLES", set("filterop.")},
		{"faqvisibility.", "FAQ_VISIBILITY_TITLES", set("faqvisibility.")},
		{"fieldobject.", "FIELD_OBJECT_TITLES", set("fieldobject.")},
		{"fieldtype.", "FIELD_TYPE_TITLES", set("fieldtype.")},
	} {
		english := scriptTitles(t, family.titles)

		for name := range family.shipped {
			if _, found := dict[family.prefix+name]; !found {
				t.Errorf("%s%s has no German word", family.prefix, name)
			}

			if _, found := english[name]; !found {
				t.Errorf("%s has no English title for %q", family.titles, name)
			}
		}

		for name := range english {
			if _, ships := family.shipped[name]; !ships {
				t.Errorf("%s has a title for %q, which does not ship", family.titles, name)
			}
		}

		for key := range dict {
			if name, inFamily := strings.CutPrefix(key, family.prefix); inFamily {
				if _, ships := family.shipped[name]; !ships {
					t.Errorf("the dictionary has %s, and %q does not ship", key, name)
				}
			}
		}
	}
}

// Every option of the system configuration is described in German, and the
// dictionary describes no option there is not.
//
// The card draws an option as t(`sysconfig.${name}`, description) from the
// listing the server sends, the English being the model's own, so no literal key
// appears in the source and the coverage tests cannot see these: an option added
// without its German would stand in English in an otherwise German card, and a
// sentence left behind by an option that went describes nothing.
func TestEveryConfigOptionIsDescribedInGerman(t *testing.T) {
	dict, ok := dictionaries(t)["de"]
	if !ok {
		t.Fatal("there is no German dictionary")
	}

	for _, option := range model.ConfigOptions() {
		if _, found := dict["sysconfig."+option.Name]; !found {
			t.Errorf("sysconfig.%s has no German description", option.Name)
		}
	}

	for key := range dict {
		if name, isOption := strings.CutPrefix(key, "sysconfig."); isOption && strings.Contains(name, "::") {
			if _, known := model.ConfigOptionNamed(name); !known {
				t.Errorf("the dictionary describes %s, and there is no such option", name)
			}
		}
	}
}

// The page tells a ticket that is finished from one that is not by its state's
// type, and names the types itself: the ones the model does, or the ticket list
// would show a ticket somebody still has to work on as done with.
func TestThePageKnowsWhichTypesOfStateFinishATicket(t *testing.T) {
	named := regexp.MustCompile(`const FINISHED_STATES = \[(.*?)\];`).FindStringSubmatch(pageScript(t))
	if named == nil {
		t.Fatal("the page no longer names the types of a finished ticket's state in FINISHED_STATES")
	}

	var want []string
	for _, kind := range model.FinishedStateTypes() {
		want = append(want, "'"+string(kind)+"'")
	}

	if got := named[1]; got != strings.Join(want, ", ") {
		t.Errorf("the page takes a ticket for finished in a state of type %s; the model in %s", got, strings.Join(want, ", "))
	}
}

// tableWords are the words of each family the script names from a table of its
// own, by the prefix their keys share: the types a state can have, what an answer
// to a closed ticket does, how far a role reaches into a queue, the channels an
// article arrives through, the steps a macro can take, the events a plan can run on,
// what started a job's run, who a notification is sent to, who may read an article of
// the knowledge base and what an icon can be drawn as - each as the model has them -
// and what an attribute that ships is called, as the migration that seeds them does.
// The model names the run triggers as constants and lists them nowhere, because
// nothing but the screen asks for all three.
func tableWords(t *testing.T) map[string][]string {
	t.Helper()

	words := map[string][]string{}
	add := func(prefix string, word string) { words[prefix] = append(words[prefix], word) }

	for _, kind := range model.StateTypes() {
		add("statetype.", string(kind))
	}

	for _, followUp := range model.FollowUps() {
		add("followup.", string(followUp))
	}

	for _, level := range model.AccessLevels() {
		add("queueaccess.", string(level))
	}

	for _, usage := range model.UsageContexts() {
		add("roleusage.", string(usage))
	}

	for _, level := range model.AccessLevels() {
		add("classaccess.", string(level))
	}

	for _, channel := range append(model.AgentChannels(), model.ChannelWeb, model.ChannelEmail) {
		add("channel.", string(channel))
	}

	for _, step := range model.MacroActionDefinitions() {
		add("macrostep.", string(step.Type))
	}

	// A notification hears an event no plan can name, so the family is the
	// notifications' events, which hold every plan's.
	for _, event := range model.NotificationEvents() {
		add("planevent.", string(event))
	}

	for _, trigger := range []model.RunTrigger{model.RunManual, model.RunTime, model.RunEvent} {
		add("runtrigger.", string(trigger))
	}

	for _, recipient := range model.NotificationRecipients() {
		add("recipient.", string(recipient))
	}

	for _, sender := range model.Senders() {
		add("sender.", string(sender))
	}

	for _, field := range model.TicketFields() {
		add("filterfield.", string(field.Field))

		for _, operator := range field.Operators {
			add("filterop.", string(operator))
		}
	}

	for _, visibility := range model.FAQVisibilities() {
		add("faqvisibility.", string(visibility))
	}

	for _, object := range model.FieldObjects() {
		add("fieldobject.", string(object))
	}

	for _, kind := range model.DynamicFieldTypes() {
		add("fieldtype.", string(kind))
	}

	for _, class := range []string{model.CatalogDeploymentState, model.CatalogIncidentState} {
		for _, functionality := range model.Functionalities(class) {
			add("functionality.", functionality)
		}
	}

	for _, drawing := range model.IconNames() {
		add("drawing.", drawing)
	}

	attributes := shippedAttributes(t)

	for word, english := range attributeWords(t) {
		if key, _, _ := strings.Cut(word, "."); attributes[key][english] {
			add("attribute.", word)
		}
	}

	return words
}
