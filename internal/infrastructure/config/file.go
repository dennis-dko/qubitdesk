package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	gofrconfig "gofr.dev/pkg/gofr/config"
)

// configLocation is where GoFr looks for its .env files, and therefore where
// everything read before GoFr does has to look too.
//
// Named exactly as GoFr names it, and unexported for the same reason it is a
// constant at all: it mirrors an internal decision of a dependency, it is
// resolved from the process working directory rather than from the binary, and
// nothing outside this package has any business asking. It was ConfigLocation,
// which was the tree's one instance of the stutter this project's own naming
// rule forbids - config.ConfigLocation - and it had no caller to justify being
// exported.
const configLocation = "./configs"

// CheckFiles says what is wrong with the files the configuration is read from, nil where
// nothing is. It is asked before anything else reads them.
//
// GoFr ends the process over a file it cannot make sense of - one mistyped line is enough -
// with a Fatal through the logger its reader is given. The application's own is the first
// to read, before there is a logger to say anything with, so such a start ended with status 1
// and not a character about why.
func CheckFiles() error {
	_, err := readFiles()

	return err
}

// gofrConfig reads the .env layering the way GoFr will. What is wrong with a file is not
// said here, because CheckFiles has said it and ended the process by then.
func gofrConfig() Provider {
	provider, _ := readFiles()

	return provider
}

// readFiles reads the configuration files, and says what GoFr would end the process over.
//
// What it says besides goes nowhere: this runs before the application has said anything, and
// "Loaded config from file" twice in the first two lines invites the reader to look for a bug
// that is not there.
func readFiles() (Provider, error) {
	location := ""
	if _, err := os.Stat(configLocation); err == nil {
		location = configLocation
	}

	// GoFr asks for APP_ENV before it opens a file, so one written in a file chooses none -
	// once. Left in the environment, it would choose the files of the next read.
	if _, given := os.LookupEnv("APP_ENV"); !given {
		defer func() { _ = os.Unsetenv("APP_ENV") }()
	}

	var said complaint

	provider := gofrconfig.NewEnvFile(location, &said)

	return provider, said.first
}

// complaint is the logger GoFr's reader is given, keeping the first thing the reader would end
// the process over. The reader goes on with the next file where Fatalf returns.
type complaint struct{ first error }

// Warnf discards, as readFiles says.
func (*complaint) Warnf(string, ...any) {}

// Infof discards, as readFiles says.
func (*complaint) Infof(string, ...any) {}

// Debugf discards, as readFiles says.
func (*complaint) Debugf(string, ...any) {}

// Fatalf keeps what is wrong with which file, both of which the reader hands over beside
// its sentence.
func (c *complaint) Fatalf(_ string, args ...any) {
	if c.first != nil {
		return
	}

	c.first = errors.New("the configuration files cannot be read")

	if len(args) == 2 {
		path, named := args[0].(string)

		if cause, failed := args[1].(error); named && failed {
			c.first = unreadable(path, cause)
		}
	}
}

// unreadable says why a configuration file cannot be read, and nothing of what stands in it.
//
// The parser's own words are never passed on: they quote the file from the line it stopped at
// to the end, and a password is as likely to stand there as anything.
func unreadable(path string, cause error) error {
	// The file could not be opened or read at all, which says nothing of what is in it.
	var refused *fs.PathError
	if errors.As(cause, &refused) {
		return cause
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	// The parser reads the two endings of a line as one.
	source := strings.ReplaceAll(string(raw), "\r\n", "\n")

	// What Windows PowerShell and older editors put before the first line, which then looks
	// right wherever it is read. In UTF-8, and in UTF-16 both ways round.
	for _, mark := range []string{"\uFEFF", "\xFF\xFE", "\xFE\xFF"} {
		if strings.HasPrefix(source, mark) {
			return fmt.Errorf("%s cannot be read: it begins with a byte order mark, so save it as UTF-8 without one", path)
		}
	}

	line := "one of its lines"
	if at := stoppedAt(source, cause.Error()); at >= 0 {
		line = "line " + strconv.Itoa(strings.Count(source[:at], "\n")+1)
	}

	return fmt.Errorf("%s cannot be read: %s is not NAME=value, or a quote opened there or above it is never closed", path, line)
}

// stoppedAt is where in a file the parser stopped, read off its complaint, which quotes the
// file from there; -1 where it does not say.
func stoppedAt(source, complaint string) int {
	rest, quote := strings.CutPrefix(complaint, "unterminated quoted value ")
	if !quote {
		_, quoted, _ := strings.Cut(complaint, " in variable name near ")
		rest, _ = strconv.Unquote(quoted)
	}

	if rest == "" {
		return -1
	}

	// The last place, because a quote that is never closed has none like it after it.
	return strings.LastIndex(source, rest)
}
