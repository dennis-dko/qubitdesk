package test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Every option of the system configuration is read by something: by the code,
// through its constant, or by the page, which shows it. An option nothing reads
// is a setting that does nothing, which is worse than none - somebody changes
// it and believes it took. Ticket::Hook was read by the page alone, so the
// mail went on saying Ticket# whatever an installation called its tickets.
//
// Read by the code means named by its constant outside the file that defines
// it; a page that reads an option only to show it counts, because showing is
// what an external option is for.
func TestEveryConfigOptionIsReadBySomething(t *testing.T) {
	root := filepath.Join("..")
	definitions := filepath.Join(root, "internal", "domain", "model", "sysconfig_model.go")

	source, err := os.ReadFile(definitions)
	if err != nil {
		t.Fatal(err)
	}

	constants := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^\s*(Config[A-Z]\w*)\s*=\s*"([^"]+)"`).FindAllStringSubmatch(string(source), -1) {
		constants[m[2]] = m[1]
	}

	var code strings.Builder

	err = filepath.WalkDir(filepath.Join(root, "internal"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			filepath.Clean(path) == filepath.Clean(definitions) {
			return err
		}

		body, err := os.ReadFile(path)
		code.Write(body)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	scripts, err := filepath.Glob(filepath.Join(root, "internal", "interface", "web", "asset", "*.js"))
	if err != nil || len(scripts) == 0 {
		t.Fatalf("the page's scripts: %v, %v", scripts, err)
	}

	var page strings.Builder

	for _, script := range scripts {
		body, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}

		page.Write(body)
	}

	options := model.ConfigOptions()
	if len(options) == 0 {
		t.Fatal("no options found; this test is reading nothing")
	}

	for _, option := range options {
		constant, named := constants[option.Name]
		if !named {
			t.Errorf("%s has no constant in sysconfig_model.go to be read by", option.Name)

			continue
		}

		byCode := strings.Contains(code.String(), "model."+constant)
		byPage := strings.Contains(page.String(), "'"+option.Name+"'")

		if !byCode && !byPage {
			t.Errorf("%s is read by nothing: neither model.%s in the code nor '%s' on the page", option.Name, constant,
				option.Name)
		}
	}
}
