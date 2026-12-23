package sqldb

import "strings"

// where renders the collected conditions, or nothing at all.
func where(conditions []string) string {
	if len(conditions) == 0 {
		return ""
	}

	return " WHERE " + strings.Join(conditions, " AND ")
}

// likeLiteral makes what somebody searched for match itself inside a LIKE
// pattern: % and _ are LIKE's wildcards, and a search for "100%" is a search for
// that text.
//
// The escape is '!' rather than the backslash two of the engines default to:
// SQLite has no default escape at all, and a backslash written into the ESCAPE
// clause is a different string to MySQL than to PostgreSQL. A character none of
// them treats specially inside a string literal gives one clause that means the
// same thing on all three.
func likeLiteral(text string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(text)
}

// likePattern finds a word anywhere in a text in lower case, an asterisk in it
// standing for whatever the text says there.
func likePattern(word string) string {
	parts := strings.Split(strings.ToLower(word), "*")
	for i, part := range parts {
		parts[i] = likeLiteral(part)
	}

	return "%" + strings.Join(parts, "%") + "%"
}
