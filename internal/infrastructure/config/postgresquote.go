package config

import (
	"strings"
	"unicode"
)

// quotePostgres writes a value into a PostgreSQL connection string the way
// GoFr's own quotePGValue does since v1.65.0, which GoFr does not export: as it
// stands where lib/pq reads it back unchanged, and otherwise in single quotes with
// every quote and backslash escaped - an empty value included, which unquoted
// would take the next key's text for itself.
//
// A value that already reads as one quoted token, or that escapes a space, a
// quote or a backslash by hand, GoFr passes on as it is, so that a .env quoted for
// the versions that quoted nothing keeps connecting; lib/pq then reads it without
// those quotes and backslashes. Misreading is what refuses such a value typed on
// the screen, where nobody meant them as quoting.
func quotePostgres(value string) string {
	if quotedAlready(value) || escapedByHand(value) {
		return value
	}

	if value != "" && !strings.ContainsAny(value, `'\`) && !strings.ContainsFunc(value, unicode.IsSpace) {
		return value
	}

	var b strings.Builder

	b.WriteByte('\'')

	for _, r := range value {
		if r == '\\' || r == '\'' {
			b.WriteByte('\\')
		}

		b.WriteRune(r)
	}

	b.WriteByte('\'')

	return b.String()
}

// quotedAlready reports whether value is one complete single-quoted token with
// every quote and backslash inside it escaped - GoFr's isQuotedPGValue.
func quotedAlready(value string) bool {
	if len(value) < 2 || value[0] != '\'' || value[len(value)-1] != '\'' {
		return false
	}

	escaped := false

	for _, r := range value[1 : len(value)-1] {
		if escaped {
			escaped = false

			continue
		}

		switch r {
		case '\\':
			escaped = true
		case '\'':
			return false
		}
	}

	return !escaped
}

// escapedByHand reports whether value puts a backslash before a space, a quote or
// a backslash and leaves no space bare - GoFr's isEscapedPGValue. A value opening
// with a quote is quotedAlready's to decide.
func escapedByHand(value string) bool {
	if strings.HasPrefix(value, "'") {
		return false
	}

	escaped, skipping := false, false

	for _, r := range value {
		if skipping {
			skipping = false

			if r == '\\' || r == '\'' || unicode.IsSpace(r) {
				escaped = true
			}

			continue
		}

		switch {
		case r == '\\':
			skipping = true
		case unicode.IsSpace(r):
			return false
		}
	}

	return escaped && !skipping
}
