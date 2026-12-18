// Command shipped prints what a range of commits changed in what a release is
// built from, one path a line, and nothing when it changed only what no release
// carries: documentation, comments, tests, the CI's own configuration.
//
// The release workflow asks it with the newest version tag before it counts on
// to the next version, and an empty answer means the merge goes in without a
// release - the maintainer's rule since 2026-12-13, so that such a change is not
// held back for a release to ride with, and no version is cut that is the last
// one again under another number.
package main
