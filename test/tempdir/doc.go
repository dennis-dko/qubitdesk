// Package tempdir hands a test a directory that is removed only once Windows has
// let go of it.
//
// A test that runs a program - an instance of the application, a downloaded
// binary asked for its version, the updater's shell script - leaves files that
// Windows keeps open for a while after the process has exited, and so does one
// that opened a SQLite file, for a moment after it was closed. t.TempDir removes
// its directory straight away and then fails a test that had passed, with "The
// directory is not empty" or "being used by another process". A file just
// written is enough where a virus scanner reads it, which is why every test
// takes its directory from here and not only one that runs a program. CI runs on
// Linux, where an open file does not stop a removal, so only a Windows run ever
// shows it.
package tempdir
