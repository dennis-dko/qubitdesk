package migration_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"testing"

	"github.com/dennis-dko/timepulse/internal/infrastructure/persistence/migration"
	"github.com/dennis-dko/timepulse/internal/infrastructure/persistence/sqldb"
)

// released is every version this chain had shipped on 2026-11-23, when the
// first one was taken out of it. It is a floor rather than a register: a version
// missing from it is fine as long as it comes after all of these.
var released = []int64{
	20260730120000, 20260730120100, 20260731010000, 20260731020000, 20260801010000,
	20260801010100, 20260801020000, 20260801030000, 20260801040000, 20260801050000,
	20260802010000, 20260803010000, 20260805010000, 20260805020000, 20260810010000,
	20260810020000, 20260810030000, 20260810040000, 20260810050000, 20260810060000,
	20260811010000, 20260812010000, 20260813010000, 20260814010000, 20260818010000,
	20260819010000, 20260824010000, 20260831010000,
	20261009010000, 20261019010000, 20261019020000, 20261019030000, 20261019040000,
	20261019050000, 20261019060000, 20261020010000, 20261020020000, 20261020030000,
	20261020040000, 20261020050000, 20261020060000, 20261021010000, 20261021020000,
	20261021030000, 20261021040000, 20261022010000, 20261022020000, 20261022030000,
	20261022040000, 20261022050000, 20261022060000, 20261022070000, 20261022080000,
	20261022090000, 20261103010000, 20261103020000, 20261110010000,
}

// removed is every released version taken out of the chain on purpose, with the
// reason. An installation that ran one keeps it in gofr_migrations unless
// somebody deletes the row, and GoFr reads the highest recorded version as the
// line nothing below runs under - so a new migration comes after these as well.
var removed = map[int64]string{
	20261117010000: "converted the marker of secrets sealed before the rename to QubitDesk; every " +
		"installation had run it by 2026-11-22, and the maintainer took it out on 2026-11-23",
}

// A migration added to the chain comes after every one before it.
//
// GoFr runs only the versions above the highest one an installation has already
// applied. It names the ones below it that never ran, at ERROR on every start,
// and still does not run them. So a migration added later with an older version
// is run by every fresh installation and skipped by every one that already has
// the newer version: the two end with different schemas, and the line that says
// so is read, if at all, once an update has already parted them. CLAUDE.md says to add to the end, and until this
// test that was a sentence. It is the shape parallel branches produce - each
// names its migration after the day it was started, and whichever merges second
// is the older one.
//
// Three checks, because each catches what the others cannot. The versions in
// the source are strictly increasing, which catches one appended with an older
// number. Every released version is still there, which is what append-only
// means, unless it is named as removed. And every version these lists have not
// seen is newer than all of them, which catches one slipped into the middle in
// its sorted place - or under a removed one that an installation still records.
func TestEveryNewMigrationComesAfterEveryReleasedOne(t *testing.T) {
	inSource := versionsInSource(t)

	for i := 1; i < len(inSource); i++ {
		if inSource[i] <= inSource[i-1] {
			t.Errorf("migration %d follows %d in the chain; every installation that has "+
				"already run %d would skip it", inSource[i], inSource[i-1], inSource[i-1])
		}
	}

	chain := migration.All(sqldb.DialectSQLite)

	for _, version := range released {
		if _, ok := chain[version]; !ok {
			t.Errorf("released migration %d is gone from the chain, which is append-only", version)
		}
	}

	for version := range removed {
		if _, ok := chain[version]; ok {
			t.Errorf("migration %d is named as removed and is still in the chain", version)
		}
	}

	newest := max(slices.Max(released), slices.Max(slices.Collect(maps.Keys(removed))))

	for version := range chain {
		_, wasRemoved := removed[version]
		if !slices.Contains(released, version) && !wasRemoved && version <= newest {
			t.Errorf("migration %d is not among the released ones and is not newer than %d, "+
				"so every installation that has run %d would skip it", version, newest, newest)
		}
	}

	if len(chain) != len(inSource) {
		t.Errorf("the chain has %d migrations and the source lists %d; this test is reading "+
			"the wrong literal", len(chain), len(inSource))
	}
}

// versionsInSource reads the keys of the map All returns, in the order they are
// written.
func versionsInSource(t *testing.T) []int64 {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), "migration.go", nil, 0)
	if err != nil {
		t.Fatalf("parsing migration.go: %v", err)
	}

	var versions []int64

	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "All" {
			return true
		}

		ast.Inspect(fn.Body, func(n ast.Node) bool {
			literal, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}

			if _, isMap := literal.Type.(*ast.MapType); !isMap {
				return true
			}

			for _, element := range literal.Elts {
				kv, ok := element.(*ast.KeyValueExpr)
				if !ok {
					continue
				}

				key, ok := kv.Key.(*ast.BasicLit)
				if !ok || key.Kind != token.INT {
					t.Fatalf("a key of the chain is not a literal version: %T", kv.Key)
				}

				version, err := strconv.ParseInt(key.Value, 10, 64)
				if err != nil {
					t.Fatalf("reading version %s: %v", key.Value, err)
				}

				versions = append(versions, version)
			}

			return false
		})

		return false
	})

	if len(versions) == 0 {
		t.Fatal("no versions were read from All; this test is reading nothing")
	}

	return versions
}
