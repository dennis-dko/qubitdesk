package web_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// restartLabel is the change log's line for a restart in app.js, with its English.
var restartLabel = regexp.MustCompile(`'installation\.restart':\s*\(\)\s*=>\s*t\('change\.restart',\s*'([^']*)'\)`)

// The administration log records a restart when the restart is asked for: the
// handler answers before it replaces the process, and only an answer between 200
// and 299 is recorded. So the line it shows may not say that the restart
// happened - one that then failed would stand in the log as done.
func TestTheChangeLogSaysARestartWasAskedFor(t *testing.T) {
	label := restartLabel.FindStringSubmatch(asset(t, "/app.js"))
	if label == nil {
		t.Fatal("the change log's line for a restart is not where this test looks for it")
	}

	if strings.HasPrefix(strings.ToLower(label[1]), "restarted") {
		t.Errorf("the change log says %q for a restart it records when the restart is asked for", label[1])
	}

	var german map[string]string
	if err := json.Unmarshal([]byte(asset(t, "/i18n/de.json")), &german); err != nil {
		t.Fatalf("read the German dictionary: %v", err)
	}

	if said := german["change.restart"]; strings.Contains(said, "neu gestartet") {
		t.Errorf("the German change log says %q for a restart it records when the restart is asked for", said)
	}
}
