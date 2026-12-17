package sqldb

import (
	"database/sql/driver"
	"strings"

	"modernc.org/sqlite"
)

// MakeSQLiteLowerEveryLetter replaces SQLite's lower() with one that lowers every
// letter, as PostgreSQL's and MySQL's do; SQLite's own lowers ASCII and leaves
// "Ä" as it is.
//
// The searches compare what they look for, lowered in Go, with a column the
// database lowers - a ticket's title, an organisation's name, the administration
// log - so on SQLite "ärztehaus" did not find "Ärztehaus am Markt". Replacing
// the built-in is safe only while no index is built on lower(), because an index
// computed by one function and read through another disagrees with itself;
// TestNoIndexIsBuiltOnLower holds the chain to that. It reaches every connection
// the driver opens after the call, so it is made before GoFr opens any.
func MakeSQLiteLowerEveryLetter() error {
	return sqlite.RegisterDeterministicScalarFunction("lower", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			switch value := args[0].(type) {
			case string:
				return strings.ToLower(value), nil
			case []byte:
				return strings.ToLower(string(value)), nil
			default:
				// NULL stays NULL, and a number has no letters to lower.
				return value, nil
			}
		})
}
