package sqldb_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// TestMain makes SQLite's lower() what main makes it before GoFr's first
// connection, so these tests read SQLite as the application does, and takes
// the migrated template away once the cases are done.
func TestMain(m *testing.M) {
	if err := sqldb.MakeSQLiteLowerEveryLetter(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	code := m.Run()

	removeChainTemplate()
	os.Exit(code)
}
