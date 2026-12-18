package service

import (
	"context"
	"strconv"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

func (s *TicketApplicationService) AddArticle(
	ctx context.Context,
	caller *Principal,
	id uint,
	cmd command.AddArticleCommand,
) (*model.Article, error) {
	ticket, _, err := s.reached(ctx, caller, id, true)
	if err != nil {
		return nil, err
	}

	article, minutes, invalid := s.article(cmd.Channel, cmd.CustomerVisible, cmd.Subject, cmd.Body, cmd.Minutes,
		model.ArticleChannels())
	if len(invalid) > 0 {
		return nil, apperror.InvalidFields(invalid...)
	}

	now := s.now().UTC()
	article.TicketID = ticket.ID
	article.AuthorID = callerID(caller)
	article.CreatedAt = now

	if caller.System {
		article.Sender = model.SenderSystem
	}

	var forwarded *model.Article

	if cmd.Forwards != nil {
		if article.Channel != model.ChannelEmail {
			return nil, apperror.InvalidFields("forwards")
		}

		if forwarded, err = s.articleOf(ctx, ticket.ID, *cmd.Forwards); err != nil {
			return nil, err
		}
	}

	if article.Channel == model.ChannelEmail {
		if err := s.readyToSend(ctx, ticket, article, cmd, forwarded, now); err != nil {
			return nil, err
		}
	}

	files, err := s.withForwardedFiles(ctx, ticket.ID, forwarded, cmd.Files)
	if err != nil {
		return nil, err
	}

	if article.Files, err = writtenFiles(ticket.ID, files); err != nil {
		return nil, err
	}

	change := historyOf(ticket.ID, now, caller)
	change.add(model.HistoryArticle, "", string(article.Channel))

	for _, file := range article.Files {
		change.add(model.HistoryAttachment, "", file.Filename)
	}

	if minutes > 0 {
		change.add(model.HistoryTime, "", strconv.Itoa(minutes))
	}

	// The first article of an agent the customer sees answers the ticket, and
	// every one starts the time its lock runs for again, as QubitDesk counts it.
	var answered *time.Time
	if article.CustomerVisible && ticket.FirstResponseAt == nil {
		answered = &now
	}

	updateDue, err := s.updateOwedNow(ctx, ticket, article)
	if err != nil {
		return nil, err
	}

	written, err := s.tickets.AddArticle(ctx, article, minutes, change.entries, answered, article.CustomerVisible,
		updateDue)
	if err != nil {
		return nil, err
	}

	s.raise(ctx, caller, ticket.ID, model.EventsOf(change.entries))

	return written, nil
}
