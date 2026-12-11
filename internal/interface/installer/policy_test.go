package installer

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// Every answer the installer gives refuses to be framed and to run anything it
// did not bring, as the application's answers do.
//
// The installer answers on the application's port, to anybody, before there is
// an account - for as long as nobody has answered it - and its page is where the
// token from the log is typed. The application's headers are set by a GoFr
// middleware the installer never runs under, so they have to be set here.
func TestEveryAnswerOfTheInstallerRefusesToBeFramed(t *testing.T) {
	s := &server{cfg: Config{Token: "token"}, done: make(chan handover, 1)}

	for _, path := range []string{"/", "/install/state", "/favicon.svg", "/a/deep/link"} {
		rec := httptest.NewRecorder()
		s.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		header := rec.Header()
		policy := header.Get("Content-Security-Policy")

		for _, directive := range []string{"default-src 'none'", "frame-ancestors 'none'", "base-uri 'none'"} {
			if !strings.Contains(policy, directive) {
				t.Errorf("GET %s: the policy %q has no %s", path, policy, directive)
			}
		}

		for name, want := range map[string]string{
			"X-Frame-Options":        "DENY",
			"X-Content-Type-Options": "nosniff",
			"Referrer-Policy":        "no-referrer",
		} {
			if got := header.Get(name); got != want {
				t.Errorf("GET %s: %s is %q, want %q", path, name, got, want)
			}
		}
	}
}

// The page runs under that policy: what it carries inline is allowed by its hash,
// and nothing is allowed for being inline.
//
// A hash can allow a script element or a style element. It cannot allow a style
// attribute or an event handler written into the markup - those need the policy
// to give up on inline code altogether - so the page may carry neither.
func TestThePageIsAllowedWhatItCarriesAndNothingElse(t *testing.T) {
	s := &server{cfg: Config{Token: "token"}, done: make(chan handover, 1)}

	rec := httptest.NewRecorder()
	s.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	page := rec.Body.String()
	policy := rec.Header().Get("Content-Security-Policy")

	if strings.Contains(policy, "'unsafe-inline'") || strings.Contains(policy, "'unsafe-eval'") {
		t.Errorf("the policy %q gives up on inline code", policy)
	}

	directive := func(name string) string {
		for _, part := range strings.Split(policy, ";") {
			if fields := strings.Fields(part); len(fields) > 0 && fields[0] == name {
				return part
			}
		}

		return ""
	}

	element := regexp.MustCompile(`(?s)<(script|style)(\s[^>]*)?>(.*?)</(?:script|style)>`)
	typed := regexp.MustCompile(`\btype\s*=\s*"([^"]*)"`)
	carried := 0

	for _, m := range element.FindAllStringSubmatch(page, -1) {
		kind, attributes, body := m[1], m[2], m[3]

		if kind == "script" {
			if t := typed.FindStringSubmatch(attributes); t != nil && t[1] != "module" && !strings.Contains(t[1], "javascript") {
				continue // a data block, which is never run
			}
		}

		sum := sha256.Sum256([]byte(body))
		hash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"

		if !strings.Contains(directive(kind+"-src"), hash) {
			t.Errorf("the page carries an inline %s the policy does not allow by its hash %s", kind, hash)
		}

		carried++
	}

	if carried < 3 {
		t.Fatalf("found %d inline scripts and styles in the page, which carries three; the reading is wrong", carried)
	}

	attribute := regexp.MustCompile(`<[^>]*\s(style|on[a-z]+)\s*=`)
	for _, m := range attribute.FindAllStringSubmatch(page, -1) {
		t.Errorf("the page writes a %s attribute into its markup, which no hash can allow: %.80s", m[1], m[0])
	}
}
