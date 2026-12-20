package web_test

import (
	"regexp"
	"testing"
)

// TestNoBooleanAttributeIsHandedAnEmptyString holds el's callers to how el reads
// a boolean attribute: present where its value is truthy and absent otherwise,
// so that a condition can decide it. In the markup an empty string is how such
// an attribute is written, and in a script it is falsy - multiple handed one made
// a list that holds one choice. The condition builder's values were drawn that
// way, and a job corrected in its form kept one of the queues its condition
// named.
func TestNoBooleanAttributeIsHandedAnEmptyString(t *testing.T) {
	script := asset(t, "/app.js")

	declared := regexp.MustCompile(`(?s)const BOOLEAN_ATTRIBUTES = new Set\(\[(.*?)\]\)`).FindStringSubmatch(script)
	if declared == nil {
		t.Fatal("app.js declares no BOOLEAN_ATTRIBUTES; this test is no longer reading the helper")
	}

	names := regexp.MustCompile(`'([a-z]+)'`).FindAllStringSubmatch(declared[1], -1)
	if len(names) == 0 {
		t.Fatal("BOOLEAN_ATTRIBUTES names nothing this test can read")
	}

	for _, name := range names {
		handed := regexp.MustCompile(`[{,]\s*'?` + name[1] + `'?:\s*(''|"")`)

		for _, hit := range handed.FindAllString(script, -1) {
			t.Errorf("%s is handed an empty string (%s), which el reads as leaving it off; hand it true",
				name[1], hit)
		}
	}
}
