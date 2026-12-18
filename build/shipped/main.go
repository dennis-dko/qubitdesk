package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "usage: shipped <from> [<to>]")
		os.Exit(2)
	}

	to := "HEAD"
	if len(os.Args) == 3 {
		to = os.Args[2]
	}

	changes, err := changedBetween(os.Args[1], to)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	for _, c := range changes {
		if why := ships(c); why != "" {
			fmt.Printf("%s: %s\n", c.path, why)
		}
	}
}

// change is one path a range touches, with what it held at either end. A side
// the path does not exist on is nil; only a Go file's sides are read, because
// only there does the content decide.
type change struct {
	path     string
	from, to []byte
}

// changedBetween lists the paths that differ between two revisions.
//
// Measured between the two trees rather than commit by commit, so a change made
// and taken back within the range is no change, and a release whose CI run the
// next merge cancelled is still found by that merge's run.
func changedBetween(from, to string) ([]change, error) {
	out, err := git("diff", "--name-status", "-z", "--no-renames", from, to)
	if err != nil {
		return nil, err
	}

	entries, err := nameStatus(out)
	if err != nil {
		return nil, err
	}

	changes := make([]change, 0, len(entries))

	for _, e := range entries {
		c := change{path: e.path}

		if strings.HasSuffix(e.path, ".go") {
			if e.status != "A" {
				if c.from, err = git("cat-file", "blob", from+":"+e.path); err != nil {
					return nil, err
				}
			}

			if e.status != "D" {
				if c.to, err = git("cat-file", "blob", to+":"+e.path); err != nil {
					return nil, err
				}
			}
		}

		changes = append(changes, c)
	}

	return changes, nil
}

// entry is one line of git's --name-status answer.
type entry struct {
	status, path string
}

// nameStatus reads git's --name-status -z answer, a status and a path to each
// entry, every field ended by a NUL.
func nameStatus(out []byte) ([]entry, error) {
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(fields) == 1 && fields[0] == "" {
		return nil, nil
	}

	if len(fields)%2 != 0 {
		return nil, fmt.Errorf("git answered %d fields, not status and path pairs", len(fields))
	}

	entries := make([]entry, 0, len(fields)/2)

	for i := 0; i < len(fields); i += 2 {
		entries = append(entries, entry{status: fields[i], path: fields[i+1]})
	}

	return entries, nil
}

func git(args ...string) ([]byte, error) {
	var stderr bytes.Buffer

	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}

	return out, nil
}

// ships says why a change reaches what a release is built from, or nothing when
// it does not.
func ships(c change) string {
	switch {
	case carriedByNoRelease(c.path):
		return ""
	case strings.HasSuffix(c.path, ".go"):
		return compiledChange(c)
	default:
		return "a file a release is built from"
	}
}

// embedded is where the binary takes files in byte for byte, whatever kind of
// file they are - a Markdown file there would be served, not read.
var embedded = []string{
	"internal/interface/web/asset/",
	"internal/interface/installer/asset/",
	"internal/support/i18n/locale/",
}

// unbuilt is what no release is built from: the suites, the documentation, the
// CI's configuration and the editor's, the two programs that decide whether and
// as what to release, and the Android app's unit tests.
var unbuilt = []string{
	"test/",
	"doc/",
	".github/",
	".vscode/",
	"build/nextversion/",
	"build/shipped/",
	"internal/interface/mobile/src/test/",
}

// unbuiltFiles are the files at the top that configure tools rather than the
// build. The image copies the tree into its build stage and keeps only the
// binary and the configuration it reads, so none of these reaches it.
var unbuiltFiles = []string{
	".air.toml",
	".gitignore",
	".golangci-lint-version",
	".golangci.yml",
	".markdownlint.yaml",
	".taskrc.yaml",
	"LICENSE",
	"Taskfile.yml",
}

// carriedByNoRelease says whether a path is outside everything a release is
// built from.
//
// Named rather than inferred, and everything not named counts as shipped: a
// release cut for nothing costs a version number, and one held back costs a fix
// nobody receives.
func carriedByNoRelease(p string) bool {
	for _, dir := range embedded {
		if strings.HasPrefix(p, dir) {
			return false
		}
	}

	if slices.Contains(unbuiltFiles, p) {
		return true
	}

	for _, dir := range unbuilt {
		if strings.HasPrefix(p, dir) {
			return true
		}
	}

	base := path.Base(p)

	return strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, ".md") ||
		strings.Contains("/"+p, "/testdata/")
}

// compiledChange says whether a Go file changed in what the compiler reads.
//
// A file added or removed counts, even one holding nothing but a comment, rather
// than being argued about. One that does not scan counts too: nothing it says
// can be trusted to be only a comment.
func compiledChange(c change) string {
	if c.from == nil || c.to == nil {
		return "a Go file added or removed"
	}

	if bytes.Contains(c.from, []byte(`import "C"`)) || bytes.Contains(c.to, []byte(`import "C"`)) {
		// cgo reads the comment above the import as C source.
		if !bytes.Equal(c.from, c.to) {
			return "a cgo file"
		}

		return ""
	}

	before, err := compiled(c.from)
	if err != nil {
		return "a Go file that does not scan: " + err.Error()
	}

	after, err := compiled(c.to)
	if err != nil {
		return "a Go file that does not scan: " + err.Error()
	}

	if !slices.Equal(before, after) {
		return "Go code or a directive"
	}

	return ""
}

// compiled is what of a Go file reaches the compiler: its tokens, without the
// comments and the layout between them, and its directives, which are comments
// only in form - //go:build and //go:embed decide what is built and what it
// carries.
//
// Tokens rather than a printed syntax tree, because the printer keeps a blank
// line where the source had one, so a comment put between two lines would read
// as a change of layout and so of code.
func compiled(src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))

	var errs scanner.ErrorList

	var s scanner.Scanner
	s.Init(file, src, func(pos token.Position, msg string) { errs.Add(pos, msg) }, scanner.ScanComments)

	var tokens []string

	for {
		_, tok, lit := s.Scan()

		switch tok {
		case token.EOF:
			if len(errs) > 0 {
				return nil, errors.New(errs[0].Error())
			}

			return tokens, nil
		case token.COMMENT:
			if directive(lit) {
				tokens = append(tokens, lit)
			}
		case token.SEMICOLON:
			// Written or inserted at the end of a line, it is the same token.
			tokens = append(tokens, ";")
		case token.RPAREN, token.RBRACE:
			// And it may be left out before a closing bracket, which is what a
			// body drawn on one line does.
			if n := len(tokens); n > 0 && tokens[n-1] == ";" {
				tokens = tokens[:n-1]
			}

			tokens = append(tokens, tok.String())
		default:
			tokens = append(tokens, tok.String()+" "+lit)
		}
	}
}

// directive says whether a comment is one the toolchain acts on.
func directive(comment string) bool {
	for _, prefix := range []string{"//go:", "//line ", "/*line ", "//export ", "// +build"} {
		if strings.HasPrefix(comment, prefix) {
			return true
		}
	}

	return false
}
