package service

import (
	"fmt"

	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// SyncCandidate is one local account the directory no longer knows.
type SyncCandidate struct {
	UserID uint
	Name   string
	Email  string

	// Timesheets is how many recorded entries would be destroyed with the
	// account. It is reported so nobody deletes a year of work unaware.
	Timesheets int
}

// SyncAccount is one local account whose standing a run changes, or would.
type SyncAccount struct {
	UserID uint
	Name   string
	Email  string
}

// SyncReport is the outcome of a synchronisation run, or of a preview.
type SyncReport struct {
	// DirectoryUsers is how many accounts the directory returned.
	DirectoryUsers int

	// LocalExternal is how many local accounts came from the directory.
	LocalExternal int

	// Candidates are the accounts missing upstream.
	Candidates []SyncCandidate

	// Deleted is what was actually removed; empty for a preview.
	Deleted []SyncCandidate

	// Created lists accounts added because the directory has them and this
	// installation did not.
	Created []string

	// SwitchedOff are the accounts in use here that Active Directory has
	// switched off - its disabled flag, or an expiry passed - and SwitchedOn
	// those a run took out of use that it has switched on again. A preview says
	// which it would change; a run names those it did, so one a guard refused
	// names nobody, and one that stopped part-way only those it reached.
	SwitchedOff []SyncAccount
	SwitchedOn  []SyncAccount

	// Aborted explains why nothing was deleted, when a guard stopped the run:
	// the sentence, for a log. AbortCode and AbortValues say the same for a
	// screen, which puts it in the reader's language as it does any refusal -
	// the sentence alone reached a German administrator in English.
	Aborted     string
	AbortCode   string
	AbortValues []any

	// DryRun reports whether this was a preview.
	DryRun bool
}

// Removals are the lines a caller writes for what a run deleted: one for each
// account, naming it and how much went with it.
//
// Worded here because a caller's log is the only record of a deletion that
// cannot be undone, and there are two callers. Each made the sentence for
// itself - "(3 time entries)" from the schedule, "and its 3 time entry/entries"
// from the button - for the same event, in the one place somebody searches to
// find out what a run did. Empty for a run that never had a report, so a
// caller that logs first and reads the error afterwards need not ask.
func (r *SyncReport) Removals() []string {
	if r == nil {
		return nil
	}

	lines := make([]string, 0, len(r.Deleted))

	for _, removed := range r.Deleted {
		entries := "time entries"
		if removed.Timesheets == 1 {
			entries = "time entry"
		}

		lines = append(lines, fmt.Sprintf("directory sync removed %q with %d %s",
			removed.Email, removed.Timesheets, entries))
	}

	return lines
}

// AccessChanges are the lines a caller writes for what a run changed about
// somebody's access: one for each account it took out of use because Active
// Directory switched it off, and for each it put back because the directory
// switched it on again.
//
// Worded here for the reason Removals is, and for an event with the same two
// callers: an account taken out of use has its sessions ended, and the log is
// where somebody looks to learn why they were signed out. A preview's lists are
// what a run would do, so it says nothing.
func (r *SyncReport) AccessChanges() []string {
	if r == nil || r.DryRun {
		return nil
	}

	lines := make([]string, 0, len(r.SwitchedOff)+len(r.SwitchedOn))

	for _, account := range r.SwitchedOff {
		lines = append(lines, fmt.Sprintf("directory sync took %q out of use: switched off in the directory",
			account.Email))
	}

	for _, account := range r.SwitchedOn {
		lines = append(lines, fmt.Sprintf("directory sync put %q back in use: switched on in the directory again",
			account.Email))
	}

	return lines
}

// abort records why a guard stopped the run, once for a log and once for a screen.
func (r *SyncReport) abort(reason *apperror.Error) {
	r.Aborted, r.AbortCode, r.AbortValues = reason.Error(), reason.Code, reason.Values
}
