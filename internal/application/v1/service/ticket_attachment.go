package service

import (
	"context"
	"slices"
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/imaging"
	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
)

// AddAttachment keeps a file with an article of a ticket the caller works on.
// The file is bounded here rather than only where it arrives, because it will
// arrive by more than one road: an upload now, a mail later. An answer by mail
// takes no file once it is written: the message goes out with the files it was
// written with, and one added later would be kept beside a message that went
// without it - or with it, had the minute's sending not come round yet.
func (s *TicketApplicationService) AddAttachment(
	ctx context.Context,
	caller *Principal,
	ticketID, articleID uint,
	file command.AttachedFile,
) (*model.Attachment, error) {
	ticket, _, err := s.reached(ctx, caller, ticketID, true)
	if err != nil {
		return nil, err
	}

	article, err := s.articleOf(ctx, ticket.ID, articleID)
	if err != nil {
		return nil, err
	}

	if article.Sending != nil {
		return nil, apperror.Conflictf("an answer by mail goes out with the files it was written with").
			WithCode("mailAnswerFixed")
	}

	attachment, err := boundedAttachment(ticket.ID, articleID, file)
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	change := historyOf(ticket.ID, now, caller)
	change.add(model.HistoryAttachment, "", attachment.Filename)

	return s.tickets.AddAttachment(ctx, attachment, now, change.entries)
}

// writtenFiles are the files an article is written with, each bounded as every
// file is and all of them together as a message carrying them can be - refused
// whole where one of them is, before anything is written, so that nothing of
// the article is left standing to be written a second time.
func writtenFiles(ticketID uint, files []command.AttachedFile) ([]*model.Attachment, error) {
	if len(files) > model.MaxMailFiles {
		return nil, apperror.Invalidf("an article is written with at most %d files", model.MaxMailFiles).
			WithCode("tooManyFiles", model.MaxMailFiles)
	}

	written := make([]*model.Attachment, 0, len(files))
	total := 0

	for _, file := range files {
		attachment, err := boundedAttachment(ticketID, 0, file)
		if err != nil {
			return nil, err
		}

		if total += attachment.Size; total > model.MaxArticleFilesBytes {
			return nil, apperror.Invalidf("the files of an article may hold at most %d MB together",
				model.MaxArticleFilesBytes>>20).WithCode("filesTooLarge", model.MaxArticleFilesBytes>>20)
		}

		written = append(written, attachment)
	}

	return written, nil
}

// placed are the files an article came with, each where it stands: in the text, where
// one of the pictures it holds is called by the file's id, and beside it otherwise. Of
// two under one id the text shows the first.
func placed(files []*model.Attachment, pictures []string) []*model.Attachment {
	shown := make([]string, 0, len(pictures))

	for _, file := range files {
		if !slices.Contains(pictures, file.ContentID) || slices.Contains(shown, file.ContentID) {
			file.ContentID = ""

			continue
		}

		shown = append(shown, file.ContentID)
	}

	return files
}

// boundedAttachment is the file to keep with the article, refused where there is
// nothing in it or more than a file may hold, with its name and type made
// plain. Only a picture made of points keeps the id a text would call it by, and is
// kept as what its first bytes say it is: it is shown to whoever opens the text.
func boundedAttachment(ticketID, articleID uint, file command.AttachedFile) (*model.Attachment, error) {
	if len(file.Content) == 0 {
		return nil, apperror.Invalidf("no file was uploaded").WithCode("noFileUploaded")
	}

	if len(file.Content) > model.MaxAttachmentBytes {
		return nil, apperror.Invalidf("a file may be at most %d MB", model.MaxAttachmentBytes>>20).
			WithCode("attachmentTooLarge", model.MaxAttachmentBytes>>20)
	}

	kept := &model.Attachment{
		ArticleID: articleID, TicketID: ticketID,
		Filename: model.AttachmentName(file.Name), ContentType: model.AttachmentType(file.Type),
		Size: len(file.Content), Content: file.Content,
	}

	if shown := imaging.TypeOf(file.Content); shown != "" {
		if kept.ContentID = richtext.ContentID(file.ContentID); kept.ContentID != "" {
			kept.ContentType = shown
		}
	}

	return kept, nil
}

// Attachments lists the files of a ticket the caller reaches, without content.
func (s *TicketApplicationService) Attachments(
	ctx context.Context,
	caller *Principal,
	ticketID uint,
) ([]*model.Attachment, error) {
	if _, _, err := s.reached(ctx, caller, ticketID, false); err != nil {
		return nil, err
	}

	return s.tickets.Attachments(ctx, ticketID)
}

// Attachment is one file of a ticket the caller reaches, with its content. A
// file of another ticket is not found, so that a ticket the caller reaches is no
// window onto one they do not.
func (s *TicketApplicationService) Attachment(
	ctx context.Context,
	caller *Principal,
	ticketID, attachmentID uint,
) (*model.Attachment, error) {
	if _, _, err := s.reached(ctx, caller, ticketID, false); err != nil {
		return nil, err
	}

	attachment, err := s.tickets.Attachment(ctx, attachmentID)
	if err != nil {
		return nil, err
	}

	if attachment.TicketID != ticketID {
		return nil, apperror.NotFound("attachment", strconv.FormatUint(uint64(attachmentID), 10))
	}

	return attachment, nil
}

// articleOf is the article of the ticket's with the id given; one that is not
// the ticket's is not found, as it would be in a ticket the caller does not
// reach.
func (s *TicketApplicationService) articleOf(ctx context.Context, ticketID, articleID uint) (*model.Article, error) {
	articles, err := s.tickets.Articles(ctx, ticketID)
	if err != nil {
		return nil, err
	}

	for _, article := range articles {
		if article.ID == articleID {
			return article, nil
		}
	}

	return nil, apperror.NotFound("article", strconv.FormatUint(uint64(articleID), 10))
}
