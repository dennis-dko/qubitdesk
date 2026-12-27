package rest

import (
	"io"
	"mime/multipart"
	"net/http"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/http/response"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/imaging"
)

// AttachmentResponse is a file of an article, without its content.
type AttachmentResponse struct {
	ID          uint   `json:"id"`
	ArticleID   uint   `json:"articleId"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`

	// ContentID is what the article's text calls the file by where it is a picture
	// standing in it, and empty for one beside it.
	ContentID string `json:"contentId"`
}

// AttachmentRequest is the upload of one file.
type AttachmentRequest struct {
	File multipart.FileHeader `file:"file"`
}

func newAttachmentResponse(attachment *model.Attachment) AttachmentResponse {
	return AttachmentResponse{
		ID: attachment.ID, ArticleID: attachment.ArticleID, Filename: attachment.Filename,
		ContentType: attachment.ContentType, Size: attachment.Size, ContentID: attachment.ContentID,
	}
}

func attachmentResponses(attachments []*model.Attachment) []AttachmentResponse {
	responses := make([]AttachmentResponse, 0, len(attachments))
	for _, attachment := range attachments {
		responses = append(responses, newAttachmentResponse(attachment))
	}

	return responses
}

// UploadAttachment handles POST /api/v1/tickets/{id}/articles/{article}/attachments.
func (h *TicketHandler) UploadAttachment(c *gofr.Context) (any, error) {
	caller, err := h.authz.Require(c, model.PermTicketWrite)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	articleID, err := parseUint(c.PathParam("article"), "article")
	if err != nil {
		return nil, toHTTPError(err)
	}

	file, err := readUpload(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	attachment, err := h.tickets.AddAttachment(c, caller, id, articleID, file)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return newAttachmentResponse(attachment), nil
}

// readUpload reads the one file a request uploads, and no more of it than one
// byte past what a file may hold - enough to know it is too large.
func readUpload(c *gofr.Context) (command.AttachedFile, error) {
	var req AttachmentRequest
	if err := c.Bind(&req); err != nil {
		return command.AttachedFile{}, apperror.Invalidf("the upload could not be read: %v", err).
			WithCode("uploadUnreadable")
	}

	file, err := req.File.Open()
	if err != nil {
		return command.AttachedFile{}, apperror.Invalidf("the upload could not be opened: %v", err).
			WithCode("uploadUnreadable")
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(io.LimitReader(file, model.MaxAttachmentBytes+1))
	if err != nil {
		return command.AttachedFile{}, apperror.Invalidf("the upload could not be read: %v", err).
			WithCode("uploadUnreadable")
	}

	return command.AttachedFile{
		Name: req.File.Filename, Type: req.File.Header.Get("Content-Type"), Content: content,
	}, nil
}

// DownloadAttachment handles GET /api/v1/tickets/{id}/attachments/{attachment},
// see toBeSaved.
func (h *TicketHandler) DownloadAttachment(c *gofr.Context) (any, error) {
	return toBeSaved(h.attachment(c))
}

// ShowAttachment handles GET /api/v1/tickets/{id}/attachments/{attachment}/{name},
// see toBeShown.
func (h *TicketHandler) ShowAttachment(c *gofr.Context) (any, error) {
	return toBeShown(h.attachment(c))
}

// attachment reads the file a request names, of a ticket the caller reaches.
func (h *TicketHandler) attachment(c *gofr.Context) (*model.Attachment, error) {
	caller, err := h.authz.Require(c, model.PermTicketRead)
	if err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	attachmentID, err := parseUint(c.PathParam("attachment"), "attachment")
	if err != nil {
		return nil, toHTTPError(err)
	}

	attachment, err := h.tickets.Attachment(c, caller, id, attachmentID)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return attachment, nil
}

// plainBytes is the type of a file nothing is said of but that it is one.
const plainBytes = "application/octet-stream"

// toBeSaved answers with a file to be kept: always as bytes, whatever type it was
// sent under. GoFr keeps the headers to itself, so no Content-Disposition can say
// "save this", and a page or a script served from this origin under its own type
// would run as this application - script-src 'self' would let in a script somebody
// uploaded. The page names the file when it saves it.
func toBeSaved(attachment *model.Attachment, err error) (any, error) {
	if err != nil {
		return nil, err
	}

	return response.File{Content: attachment.Content, ContentType: plainBytes}, nil
}

// toBeShown answers with a file the browser is to show itself: a picture or a PDF
// under its own type, read off its first bytes and not off what its sender called it,
// and anything else as the bytes toBeSaved gives. SVG is among the rest, because it is
// a page that can carry a script.
//
// The route ends on a name nothing here reads. A browser calls what it shows by the
// last part of the address, in the window's title and when it is saved from there, and
// that would be the attachment's id.
func toBeShown(attachment *model.Attachment, err error) (any, error) {
	if err != nil {
		return nil, err
	}

	shown := imaging.TypeOf(attachment.Content)
	if shown == "" && http.DetectContentType(attachment.Content) == typeOfPDF {
		shown = typeOfPDF
	}

	if shown == "" {
		return toBeSaved(attachment, nil)
	}

	return response.File{Content: attachment.Content, ContentType: shown}, nil
}

// typeOfPDF is the type of the one file beside pictures a browser shows by itself.
const typeOfPDF = "application/pdf"

// attachmentsByArticle lists a ticket's files under the article each came with.
func attachmentsByArticle(attachments []*model.Attachment) map[uint][]AttachmentResponse {
	byArticle := map[uint][]AttachmentResponse{}

	for _, attachment := range attachments {
		byArticle[attachment.ArticleID] = append(byArticle[attachment.ArticleID], newAttachmentResponse(attachment))
	}

	return byArticle
}
