package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// configurationFile puts the process into a folder of its own whose configs/ holds one file.
func configurationFile(t *testing.T, name, content string) {
	t.Helper()
	t.Chdir(tempdir.New(t))
	t.Setenv("APP_ENV", "")

	if err := os.Mkdir("configs", 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join("configs", name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A configuration file that cannot be read is said with the line at fault, and with nothing
// that stands in it. The parser is asked itself, whose complaints the line is read off: one
// that words them otherwise is met here and not by whoever mistyped a line.
func TestAConfigurationFileThatCannotBeReadSaysWhereAndNotWhat(t *testing.T) {
	const orAQuote = " is not NAME=value, or a quote opened there or above it is never closed"

	for name, wrong := range map[string]struct{ file, content, want string }{
		"a line that is no setting": {
			".env", "FIRST=1\n\n# The second\nTHIS IS NONE\nSECOND=not-to-be-shown\n", "line 4" + orAQuote,
		},
		"a name that is none": {
			".env", "FIRST=1\nSECOND-ONE=not-to-be-shown\n", "line 2" + orAQuote,
		},
		"a quote that is never closed": {
			".env", "FIRST=\"not-to-be-shown\"\nSECOND=\"not-to-be-shown\nTHIRD=3\n", "line 2" + orAQuote,
		},
		"a quote the next one closes": {
			".env", "FIRST=\"1\nTHIRD=3\nSECOND=\"not-to-be-shown\"\n", "line 3" + orAQuote,
		},
		"the line endings of Windows": {
			".env", "FIRST=1\r\nTHIRD=3\r\nTHIS IS NONE\r\nSECOND=not-to-be-shown\r\n", "line 3" + orAQuote,
		},
		"a line the parser does not quote": {
			".env", "SECOND=not-to-be-shown\nexport ", "one of its lines" + orAQuote,
		},
		"a byte order mark": {
			".env", "\uFEFFFIRST=not-to-be-shown\n", "save it as UTF-8 without one",
		},
		"UTF-16, as Windows PowerShell writes what is redirected": {
			".env", "\xFF\xFEF\x00=\x001\x00\n\x00", "save it as UTF-8 without one",
		},
		"the file laid over it": {
			".local.env", "THIS IS NONE\n", "line 1" + orAQuote,
		},
	} {
		t.Run(name, func(t *testing.T) {
			configurationFile(t, wrong.file, wrong.content)

			err := config.CheckFiles()
			if err == nil || !strings.HasPrefix(err.Error(), "./configs/"+wrong.file+" cannot be read: ") ||
				!strings.Contains(err.Error(), wrong.want) || strings.Contains(err.Error(), "not-to-be-shown") {
				t.Errorf("it is said as %v, wanted %q", err, wrong.want)
			}
		})
	}
}

// A folder where the file should be - what a container's runtime makes of a file mounted from
// a place that holds none - is said as what the system says of it.
func TestAFolderInTheConfigurationFilesPlaceIsSaid(t *testing.T) {
	configurationFile(t, "about.txt", "")

	if err := os.Mkdir(filepath.Join("configs", ".env"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := config.CheckFiles(); err == nil || !strings.Contains(err.Error(), "./configs/.env: ") {
		t.Errorf("a folder in the file's place is said as %v", err)
	}
}

// An APP_ENV written in the file chooses no file to lay over it, however often the files are
// read: GoFr asks for it before it opens any, and answers the start with what that one read
// found. The files are read several times before GoFr's own, and from the second time on the
// file it names was laid over the settings .env does not hold, and over those alone.
func TestAnEnvironmentNamedInTheFileItselfChoosesNothing(t *testing.T) {
	configurationFile(t, ".env", "APP_ENV=other\n")

	if err := os.Unsetenv("APP_ENV"); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join("configs", ".other.env"), []byte("LAID_OVER=yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := config.CheckFiles(); err != nil {
			t.Fatal(err)
		}
	}

	if laid, there := os.LookupEnv("LAID_OVER"); there {
		t.Errorf("the file APP_ENV names in .env was laid over it: LAID_OVER is %q", laid)
	}
}

// Files in order are no complaint, nor is there being none: a container is given everything
// by its environment.
func TestConfigurationFilesInOrderAreNoComplaint(t *testing.T) {
	configurationFile(t, ".env", "# What it is for\nexport FIRST='1'\nSECOND: 2\nTHIRD=\"one\ntwo\"\n")

	if err := config.CheckFiles(); err != nil {
		t.Errorf("a file in order is refused: %v", err)
	}

	t.Chdir(tempdir.New(t))

	if err := config.CheckFiles(); err != nil {
		t.Errorf("no file at all is refused: %v", err)
	}
}
