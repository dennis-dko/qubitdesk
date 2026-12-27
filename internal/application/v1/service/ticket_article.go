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

	forwarded, sent, err := s.forwarding(ctx, ticket.ID, cmd)
	if err != nil {
		return nil, err
	}

	files, err := writtenFiles(ticket.ID, sent)
	if err != nil {
		return nil, err
	}

	article, invalid := s.article(cmd.ArticleContent, model.ArticleChannels(), files)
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

	if article.Channel == model.ChannelEmail {
		if err := s.readyToSend(ctx, ticket, article, cmd, forwarded, now); err != nil {
			return nil, err
		}
	}

	change := historyOf(ticket.ID, now, caller)
	change.add(model.HistoryArticle, "", string(article.Channel))

	for _, file := range article.FilesBeside() {
		change.add(model.HistoryAttachment, "", file.Filename)
	}

	if article.Minutes > 0 {
		change.add(model.HistoryTime, "", strconv.Itoa(article.Minutes))
	}

	// The first article of an agent the customer sees answers the ticket, and
	// every one starts the time its lock runs for again.
	var answered *time.Time
	if article.CustomerVisible && ticket.FirstResponseAt == nil {
		answered = &now
	}

	updateDue, err := s.updateOwedNow(ctx, ticket, article)
	if err != nil {
		return nil, err
	}

	written, err := s.tickets.AddArticle(ctx, article, change.entries, answered, article.CustomerVisible, updateDue)
	if err != nil {
		return nil, err
	}

	s.raiseWritten(ctx, caller, ticket.ID, model.EventsOf(change.entries), written)

	return written, nil
}
