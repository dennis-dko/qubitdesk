package rest

import (
	"errors"
	"mime/multipart"
	"strconv"
	"strings"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/http/response"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// SheetHandler serves the export and import of accounts and roles.
//
// Each answer carries its own column headings, and both answer in exactly the
// same shape, so one preview in the interface renders either of them.
type SheetHandler struct {
	users *service.UserWorkbookService
	roles *service.RoleWorkbookService
	authz *Authorizer
}

// NewSheetHandler creates the handler.
func NewSheetHandler(
	users *service.UserWorkbookService,
	roles *service.RoleWorkbookService,
	authz *Authorizer,
) *SheetHandler {
	return &SheetHandler{users: users, roles: roles, authz: authz}
}

// xlsxContentType is what a browser needs to be told before it will hand the file
// to a spreadsheet application rather than trying to display it.
const xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// ImportRequest is the upload.
//
// dryRun is what makes the preview possible: the same request, parsed and planned
// the same way, and told not to write. The file is sent twice - once to look, once
// to do - rather than the server keeping a half-finished import between requests.
// A plan held server-side would need an owner, a lifetime and a way to expire, and
// re-reading a spreadsheet costs almost nothing.
//
// skip is the rows to leave out, by their line in the file - "3,7,12" - which is
// how the preview's ticks travel; see service.RowChoice for what sending it
// changes and what leaving it out keeps.
type ImportRequest struct {
	File   multipart.FileHeader `file:"file"`
	DryRun bool                 `form:"dryRun"`
	Skip   string               `form:"skip"`
}

// SheetImportRow is one row of a file, as it would be written or the reason it
// cannot be.
//
// Cells as text in the sheet's own column order, rather than named fields. It is
// what lets one preview in the interface show any of these imports: the columns
// come with the answer, already translated, so the preview needs to know nothing
// about what kind of file it is looking at.
type SheetImportRow struct {
	// Row is the line in the spreadsheet, so somebody can go and look. The heading
	// is row 1.
	Row int `json:"row"`

	Cells []string `json:"cells"`

	// Problem is empty for a row that would be written.
	Problem string `json:"problem"`

	// ProblemCode names which complaint it is and ProblemValues are what the
	// English sentence interpolated, so a client can say the same thing in its
	// reader's language. The same arrangement as the error codes, and omitted
	// entirely for a row with nothing wrong with it.
	ProblemCode   string `json:"problemCode,omitempty"`
	ProblemValues []any  `json:"problemValues,omitempty"`

	// State is what writing the row would do - "new", "changes" or "unchanged" -
	// and omitted for a row that cannot be written.
	State string `json:"state,omitempty"`
}

// SheetImportResponse is a whole file, understood.
type SheetImportResponse struct {
	// DryRun says whether anything was written, so the interface cannot report an
	// import that did not happen.
	DryRun bool `json:"dryRun"`

	// Columns are the headings, in the language that was asked for.
	Columns []string `json:"columns"`

	Rows []SheetImportRow `json:"rows"`

	Writable int `json:"writable"`
	Rejected int `json:"rejected"`

	// Imported is how many rows were actually written, which is zero for a preview
	// and for a file that was refused.
	Imported int `json:"imported"`
}

// language reads the language the file should be written in.
//
// From the request rather than from the account: the export is a file somebody is
// about to open, and the language they want it in is the language they are reading
// the screen in - which is what the interface sends. An unknown value falls back to
// English inside the spreadsheet package, so nothing has to be validated here.
func language(c *gofr.Context) string { return strings.TrimSpace(c.Param("lang")) }

// ExportUsers handles GET /api/v1/users/export.
//
// No filename is set here. GoFr's responder owns the headers and keeps its writer
// private, so Content-Disposition is not reachable from a handler; the interface
// names the file when it saves it.
func (h *SheetHandler) ExportUsers(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermUserRead); err != nil {
		return nil, err
	}

	only, err := recordsNamed(c.Param("ids"))
	if err != nil {
		return nil, toHTTPError(err)
	}

	book, err := h.users.Export(c, language(c), only)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return response.File{Content: book, ContentType: xlsxContentType}, nil
}

// ImportUsers handles POST /api/v1/users/import.
//
// Changes accounts and does not create them: see UserWorkbookService for why a
// spreadsheet is the wrong place for a password.
func (h *SheetHandler) ImportUsers(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermUserWrite); err != nil {
		return nil, err
	}

	sent, err := uploadedFile(c)
	if err != nil {
		return nil, err
	}

	defer sent.close()

	rows, problems, err := spreadsheet.ReadUsers(sent.file)
	if err != nil {
		return nil, unreadableWorkbook(c, err)
	}

	plan, err := h.users.PlanUsers(c, language(c), rows, problems)
	if err != nil {
		return nil, toHTTPError(err)
	}

	out := sheetResponse(sent.dryRun, &plan.SheetPlan)
	if sent.dryRun {
		changedNothing(c)

		return out, nil
	}

	plan.Choose(sent.choice)

	imported, err := h.users.ApplyUsers(c, plan)
	if err != nil {
		return nil, toHTTPError(err)
	}

	out.Imported = imported

	return out, nil
}

// ExportRoles handles GET /api/v1/roles/export.
//
// A column per permission, which is the reason this pair exists at all: reviewing
// what several roles may do means reading a grid, and the role editor shows one
// role at a time.
func (h *SheetHandler) ExportRoles(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermRoleRead); err != nil {
		return nil, err
	}

	only, err := recordsNamed(c.Param("ids"))
	if err != nil {
		return nil, toHTTPError(err)
	}

	book, err := h.roles.Export(c, language(c), only)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return response.File{Content: book, ContentType: xlsxContentType}, nil
}

// ImportRoles handles POST /api/v1/roles/import.
//
// Creates as well as changes, unlike the accounts import: everything a role is
// fits in a row, so a file can describe one that does not exist yet without
// carrying anything that has no business being in a spreadsheet.
func (h *SheetHandler) ImportRoles(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermRoleWrite); err != nil {
		return nil, err
	}

	sent, err := uploadedFile(c)
	if err != nil {
		return nil, err
	}

	defer sent.close()

	rows, problems, err := spreadsheet.ReadRoles(sent.file, model.AllPermissions())
	if err != nil {
		return nil, unreadableWorkbook(c, err)
	}

	plan, err := h.roles.PlanRoles(c, language(c), rows, problems)
	if err != nil {
		return nil, toHTTPError(err)
	}

	out := sheetResponse(sent.dryRun, &plan.SheetPlan)
	if sent.dryRun {
		changedNothing(c)

		return out, nil
	}

	plan.Choose(sent.choice)

	imported, err := h.roles.ApplyRoles(c, plan)
	if err != nil {
		return nil, toHTTPError(err)
	}

	out.Imported = imported

	return out, nil
}

// sheetResponse turns a plan into the answer.
func sheetResponse(dryRun bool, plan *service.SheetPlan) SheetImportResponse {
	out := SheetImportResponse{
		DryRun:   dryRun,
		Columns:  plan.Columns,
		Rows:     make([]SheetImportRow, 0, len(plan.Rows)),
		Writable: plan.Writable,
		Rejected: plan.Rejected,
	}

	for _, row := range plan.Rows {
		cells := row.Cells
		if cells == nil {
			// A row the file could not be read for at all has no cells to show.
			// An empty list rather than null, so the interface can loop over it
			// without asking.
			cells = []string{}
		}

		out.Rows = append(out.Rows, SheetImportRow{
			Row: row.Number, Cells: cells, Problem: row.Problem,
			ProblemCode: row.Code, ProblemValues: row.Values, State: row.State,
		})
	}

	return out
}

// upload is a file somebody sent, opened.
type upload struct {
	file   multipart.File
	dryRun bool
	choice service.RowChoice
	close  func()
}

// uploadedFile reads the upload out of the request.
//
// Two handlers doing the same four checks in the same order is two chances to leave
// one out, and the one that gets left out is the size check on an empty upload.
//
// dryRun comes back with it rather than being read separately from the query, so
// there is one answer to "is this a preview" per request. Two sources for that would
// eventually disagree, and the disagreement writes a file somebody only meant to
// look at.
func uploadedFile(c *gofr.Context) (*upload, error) {
	var req ImportRequest
	if err := c.Bind(&req); err != nil {
		return nil, toHTTPError(apperror.Invalidf("the upload could not be read: %v", err).
			WithCode("uploadUnreadable"))
	}

	if req.File.Size == 0 {
		return nil, toHTTPError(apperror.Invalidf("no file was uploaded").
			WithCode("noFileUploaded"))
	}

	choice, err := leftOut(req.Skip)
	if err != nil {
		return nil, toHTTPError(err)
	}

	file, err := req.File.Open()
	if err != nil {
		return nil, toHTTPError(apperror.Invalidf(
			"the upload could not be opened: %v", err).WithCode("uploadUnreadable"))
	}

	return &upload{file: file, dryRun: req.DryRun, choice: choice, close: func() { _ = file.Close() }}, nil
}

// leftOut reads the rows an import is to leave out - "3,7,12" - as a choice. An
// empty field is no choice at all, which is what every client sent before there
// was one to make.
func leftOut(field string) (service.RowChoice, error) {
	field = strings.TrimSpace(field)
	if field == "" {
		return service.RowChoice{}, nil
	}

	parts := strings.Split(field, ",")
	numbers := make([]int, 0, len(parts))

	for _, part := range parts {
		number, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || number < 1 {
			return service.RowChoice{}, apperror.InvalidFields("skip")
		}

		numbers = append(numbers, number)
	}

	return service.LeaveOut(numbers), nil
}

// recordsNamed reads the ids an export is limited to - the records on the page
// of a table somebody has on screen - from a comma-separated list. Empty is no
// limit, which is every record the caller may see, as an export always was; a
// list that is not one is refused rather than read as no limit, because a file
// of everything is not the page that was asked for.
func recordsNamed(field string) (service.RecordSet, error) {
	field = strings.TrimSpace(field)
	if field == "" {
		return nil, nil
	}

	parts := strings.Split(field, ",")
	only := make(service.RecordSet, len(parts))

	// Through parseUint, which reads at the width of a uint: read at sixty-four
	// bits, an id past four billion wrapped into a different, valid-looking one
	// on a thirty-two bit build, and the export held the wrong record.
	for _, part := range parts {
		id, err := parseUint(part, "ids")
		if err != nil {
			return nil, err
		}

		only[id] = true
	}

	return only, nil
}

// unreadableWorkbook is the answer to a file that is not a workbook of this kind
// at all, as opposed to one with bad rows in it: there is nothing to preview and
// nothing to fix row by row.
func unreadableWorkbook(c *gofr.Context, err error) error {
	// A file that made the reader panic is the dependency's bug as much as the
	// file's fault, and the person is told only that the file cannot be read; the
	// log is told where the reader gave way, or nobody can report it upstream.
	if caught, ok := errors.AsType[*spreadsheet.Panic](err); ok {
		c.Logger.Errorf("an uploaded workbook made the reader panic: %v\n%s", caught.Value, caught.Stack)
	}

	if errors.Is(err, spreadsheet.ErrWrongSheet) {
		return toHTTPError(apperror.Invalidf(
			"this workbook holds something else: %v", err).WithCode("wrongWorkbook"))
	}

	// A roles sheet whose columns name a right nobody enforces. The file reads
	// perfectly well, so calling it unreadable is untrue as well as unhelpful -
	// and the name of the column is the one thing the reader needs, so it travels
	// as a value rather than only inside the English sentence.
	if unknown, ok := errors.AsType[spreadsheet.UnknownColumnError](err); ok {
		return toHTTPError(apperror.Invalidf("%v", err).
			WithCode("unknownPermissionColumn", unknown.Name))
	}

	return toHTTPError(apperror.Invalidf(
		"this is not a readable .xlsx workbook: %v", err).WithCode("notAWorkbook"))
}
