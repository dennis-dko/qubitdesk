package web_test

import (
	"regexp"
	"strings"
	"testing"
)

var (
	cacheField   = regexp.MustCompile(`\bcache\.([A-Za-z]+)`)
	cacheEmptied = regexp.MustCompile(`\bcache\.([A-Za-z]+) = `)
	forgetting   = regexp.MustCompile(`(?m)^function (forget[A-Za-z]*)\(`)
)

// Every field of the page's cache is declared with it, empty, and emptied again
// when somebody signs out. A screen can be drawn before the loader that fills a
// field has answered - the ticket list was, before the kept searches had been
// read, and failed on a field that was not there yet - and what a field still
// holds after a sign-out is what the last account read.
func TestEveryFieldOfTheCacheIsDeclaredAndForgotten(t *testing.T) {
	script := pageScript(t)

	_, rest, found := strings.Cut(script, "const cache = {")
	if !found {
		t.Fatal("the page's scripts declare no cache, so this test is no longer reading them")
	}

	declared := map[string]bool{}
	for _, name := range keysOfTheObject(rest) {
		declared[name] = true
	}

	var forgets strings.Builder
	for _, function := range forgetting.FindAllStringSubmatch(script, -1) {
		forgets.WriteString(functionSource(t, script, function[1]))
	}

	emptied := map[string]bool{}
	for _, field := range cacheEmptied.FindAllStringSubmatch(forgets.String(), -1) {
		emptied[field[1]] = true
	}

	read := map[string]bool{}
	for _, field := range cacheField.FindAllStringSubmatch(script, -1) {
		read[field[1]] = true
	}

	if len(read) < 20 {
		t.Fatalf("the page reads %d fields of its cache, so this test is no longer reading them", len(read))
	}

	for field := range read {
		if !declared[field] {
			t.Errorf("cache.%s is read and not declared with the cache: whoever reads it before it is filled fails on it", field)
		}

		if !emptied[field] {
			t.Errorf("cache.%s is not emptied when somebody signs out, so the next account finds the last one's in it", field)
		}
	}
}

// keysOfTheObject names the keys an object of the page's holds itself, given the
// source from behind the brace that opens it.
func keysOfTheObject(source string) []string {
	key := regexp.MustCompile(`([A-Za-z]+):$`)

	var (
		keys  []string
		depth int
	)

	for i, char := range source {
		switch char {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case ':':
			if name := key.FindStringSubmatch(source[:i+1]); depth == 0 && name != nil {
				keys = append(keys, name[1])
			}
		}

		if depth < 0 {
			break
		}
	}

	return keys
}
