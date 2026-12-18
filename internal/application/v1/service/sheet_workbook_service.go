package service

import (
	"iter"
	"sort"

	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// What writing a row of an import would do, which a preview shows beside the
// rows that can be written. It is what lets somebody importing a file a second
// time see that most of it would change nothing, and leave those rows out.
const (
	// RowNew is a row that would create something.
	RowNew = "new"

	// RowChanges is a row that would change something that is already there.
	RowChanges = "changes"

	// RowUnchanged is a row describing something that is already there exactly
	// as it is, so writing it would change nothing.
	RowUnchanged = "unchanged"
)

// RecordSet is the records an export is limited to, by id: the page of a table
// somebody has on screen. Nil is no limit - every record the caller may see,
// which is what an export always held.
type RecordSet map[uint]bool

// keeps reports whether the record with this id belongs in the export.
func (r RecordSet) keeps(id uint) bool { return r == nil || r[id] }

// RowChoice is which rows of a file the importer left out, by their line in it.
//
// The zero value is no choice at all, which is what every client gets that sends
// none: every row is written, and a single refused row refuses the whole file,
// because somebody shown "3 of 64 rows are wrong" who presses import again means
// "I fixed them" and not "do the other 61 and let me guess which". A choice makes
// the guess unnecessary - the rows to be written are the ones ticked, and a
// refused row cannot be ticked - so the rows left out, the refused ones among
// them, are simply not written.
type RowChoice struct {
	left map[int]bool
}

// LeaveOut is the choice to write every row of a file but the ones numbered.
func LeaveOut(numbers []int) RowChoice {
	left := make(map[int]bool, len(numbers))

	for _, number := range numbers {
		left[number] = true
	}

	return RowChoice{left: left}
}

// keeps reports whether the row numbered is to be written.
func (c RowChoice) keeps(number int) bool { return !c.left[number] }

// SheetRow is one row of a file as a preview shows it.
//
// Cells as text, in the order of the sheet's own columns. Roles and people share
// this because their previews differ only in what the columns are called, and a
// preview table for each in the interface to show the same things - what a row
// would do, and why it cannot - would be one too many.
type SheetRow struct {
	// Number is the line in the spreadsheet, so somebody can go and look. The
	// heading is row 1.
	Number int

	Cells []string

	// Problem is empty for a row that would be written, and in English otherwise -
	// which is what a log wants, and the fallback for a client that cannot do
	// better.
	Problem string

	// Code names which complaint it is and Values are what its sentence
	// interpolated, so the interface can put the same thing in the reader's
	// language.
	//
	// This used to be Problem alone, on the grounds that what is wrong with row 47
	// of somebody's file is not a fixed set of reasons that code could translate.
	// It is: there are about a dozen of them, they are all written in this package
	// and in the reader, and the preview they land in translates its headings and
	// its cells - so the one column that stayed English was the column explaining
	// why the file was refused.
	Code   string
	Values []any

	// State is what writing the row would do - RowNew, RowChanges or
	// RowUnchanged - and empty for a row that cannot be written.
	State string
}

// repeatedRow is the complaint about a row naming what an earlier row of the
// same file names.
//
// A role and an account are matched by their name or address, so the two
// cannot both be written. In the time recording this was cloned from they
// were: a second row for an existing record overwrote what the first had just
// written, and a second for a new role stopped the import half-way, on the
// name being taken by the first. Each was previewed as fine. The first row to
// name a thing is the one written, so the file says what it means without
// depending on the order things are written in.
func repeatedRow(name string, first int) error {
	return spreadsheet.Problemf("duplicateInFile", "%q is already in row %d of this file", name, first)
}

// problemRow builds a rejected row from a complaint that names itself.
func problemRow(number int, cells []string, err error) SheetRow {
	code, values := spreadsheet.ProblemOf(err)

	return SheetRow{
		Number: number, Cells: cells, Problem: err.Error(), Code: code, Values: values,
	}
}

// SheetPlan is a whole file, understood.
type SheetPlan struct {
	// Columns are the headings the preview shows, already in the reader's
	// language, so the preview and the file they exported say the same words.
	Columns []string

	Rows []SheetRow

	Writable int
	Rejected int

	// choice is which rows the importer left out; see RowChoice.
	choice RowChoice
}

// Choose applies what the importer chose to a plan that is about to be written.
func (p *SheetPlan) Choose(choice RowChoice) { p.choice = choice }

// keeps reports whether the row numbered is to be written.
func (p *SheetPlan) keeps(number int) bool { return p.choice.keeps(number) }

func (p *SheetPlan) add(row SheetRow) {
	if row.Problem == "" {
		p.Writable++
	} else {
		p.Rejected++
	}

	p.Rows = append(p.Rows, row)
}

// sorted orders a plan's rows by their line in the file.
//
// The unreadable rows are collected separately from the readable ones, so without
// this the preview would list row 47 above row 3 and nobody could find anything in
// it.
func (p *SheetPlan) sorted() {
	sort.SliceStable(p.Rows, func(i, j int) bool { return p.Rows[i].Number < p.Rows[j].Number })
}

// refuseRejected is the answer to applying a plan that has rows in it that cannot
// be written.
//
// Refused as a whole rather than partly, for the rows that are to be written: see
// RowChoice for why a refused row refuses the file unless it was left out.
func refuseRejected(plan *SheetPlan) error {
	if plan == nil || len(plan.Rows) == 0 {
		return apperror.Invalidf("there is nothing to import").WithCode("importEmpty")
	}

	return refuseTheChosen(len(plan.Rows), func(yield func(number int, refused bool) bool) {
		for _, row := range plan.Rows {
			if !yield(row.Number, row.Problem != "") {
				return
			}
		}
	}, plan.choice)
}

// refuseTheChosen refuses a file if a row that is to be written cannot be, or if
// the choice left nothing to write; rows are given as their line and whether they
// were refused, so that a plan holding its rows in a type of its own is asked
// the same.
func refuseTheChosen(total int, rows iter.Seq2[int, bool], choice RowChoice) error {
	refused, kept := 0, 0

	for number, wrong := range rows {
		if !choice.keeps(number) {
			continue
		}

		if wrong {
			refused++
		} else {
			kept++
		}
	}

	if refused > 0 {
		return apperror.Conflictf(
			"%d of %d rows cannot be imported; nothing was written", refused, total).
			WithCode("importHasRejectedRows", refused, total)
	}

	// Only a choice can leave nothing: without one every row is kept, and a file
	// with rows has either one to write or one that was refused.
	if kept == 0 {
		return apperror.Invalidf("no row of the file was chosen to be imported").
			WithCode("importNothingChosen")
	}

	return nil
}
