package web_test

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Every translated attribute can find its way back to English.
//
// applyLanguage translates four kinds of thing, and each needs the same two
// halves: a copy of the English source taken the first time it is translated,
// and that copy put back when the dictionary has nothing for the key.
//
// The second half is not optional here, because English has no dictionary -
// "nothing for the key" is exactly what English is. A branch that only
// assigns therefore works in one direction and never comes back: aria-label was
// written that way, and going to German and back left all seven of them in
// German on an otherwise English page, told only to the readers who cannot see
// the label printed beside the control.
//
// So this reads the kinds the markup actually uses and requires each to keep a
// source, rather than naming the four that exist today.
func TestEveryTranslatedAttributeKeepsItsEnglishSource(t *testing.T) {
	html := asset(t, "/")
	js := asset(t, "/app.js")

	kinds := map[string]bool{}
	for _, match := range regexp.MustCompile(`data-i18n(-[a-z]+)?=`).
		FindAllStringSubmatch(html, -1) {
		kinds[match[1]] = true
	}

	if len(kinds) < 2 {
		t.Fatalf("found %d kinds of translated attribute in the markup, which is "+
			"too few to be reading it correctly", len(kinds))
	}

	// applyLanguage alone: the dataset keys appear nowhere else, and a match from
	// some other function would not mean the language switch restores anything.
	body := functionSource(t, js, "applyLanguage")

	var missing []string

	for suffix := range kinds {
		// data-i18n -> i18nSource, data-i18n-aria -> i18nAriaSource.
		name := "i18n"
		if suffix != "" {
			part := strings.TrimPrefix(suffix, "-")
			name += strings.ToUpper(part[:1]) + part[1:]
		}

		name += "Source"

		if strings.Contains(body, name) {
			continue
		}

		missing = append(missing, "data-i18n"+suffix+" (expected "+name+")")
	}

	sort.Strings(missing)

	for _, kind := range missing {
		t.Errorf("applyLanguage translates %s without keeping the English source, "+
			"so a page switched to German and back keeps the German one - "+
			"English has no dictionary, which is the case that needs the source", kind)
	}
}

// Every element the script makes with a key names its English itself.
//
// The copy of the English that applyLanguage keeps is taken from what an element
// says the first time it is translated. Markup says the English it was written
// in; an element the script makes says t()'s answer, in the language of the
// moment it was made. The import windows and every export menu are made once the
// browser's dictionary has been applied, so on a German browser the copy was
// German and an account reading in English kept "Alles" under every export. An
// element made with a key and a translated value therefore carries the source
// attribute applyLanguage reads before it takes a copy of its own.
func TestEveryKeyedElementTheScriptMakesNamesItsEnglish(t *testing.T) {
	js := asset(t, "/app.js")

	// The value each kind of key translates, as the element is made with it.
	translated := map[string]string{
		"":             "text: t(",
		"-aria":        "'aria-label': t(",
		"-title":       "title: t(",
		"-placeholder": "placeholder: t(",
	}

	made := 0

	var missing []string

	for _, at := range regexp.MustCompile(`'data-i18n(-[a-z]+)?':`).FindAllStringSubmatchIndex(js, -1) {
		suffix := ""
		if at[2] >= 0 {
			suffix = js[at[2]:at[3]]
		}

		value, known := translated[suffix]
		if !known {
			continue
		}

		props := enclosingObject(js, at[0])
		if !strings.Contains(props, value) {
			continue
		}

		made++

		if !strings.Contains(props, "'data-i18n"+suffix+"-source':") {
			missing = append(missing, fmt.Sprintf("app.js:%d data-i18n%s",
				strings.Count(js[:at[0]], "\n")+1, suffix))
		}
	}

	if made < 5 {
		t.Fatalf("found %d elements the script makes with a key and a translated value, "+
			"too few to be reading the script correctly", made)
	}

	for _, where := range missing {
		t.Errorf("%s is made with a translated value and no English source beside it, so "+
			"on a browser in another language an account reading English keeps that "+
			"language's words", where)
	}
}

// enclosingObject is the object literal around position at: from the brace that
// opens it to the one that closes it, counting the braces between.
func enclosingObject(js string, at int) string {
	start, depth := -1, 0

	for i := at; i >= 0; i-- {
		switch js[i] {
		case '}':
			depth++
		case '{':
			if depth == 0 {
				start = i
			} else {
				depth--
			}
		}

		if start >= 0 {
			break
		}
	}

	if start < 0 {
		return ""
	}

	depth = 0

	for i := start; i < len(js); i++ {
		switch js[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return js[start : i+1]
			}
		}
	}

	return js[start:]
}
