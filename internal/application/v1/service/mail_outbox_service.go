package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// sendingDelays are how long a message waits after each attempt the server
// failed in a way trying again can mend - an answer it did not give, a busy
// signal - growing, so that a server down for an hour is not knocked at every
// minute. Once they are spent the message is given up, about a day after it was
// written, with the last reason for somebody to read.
var sendingDelays = []time.Duration{
	time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 4 * time.Hour, 12 * time.Hour,
}

// sendingBatch is how many messages one minute sends at most, so that a long
// outbox is worked through over minutes rather than in one request's time.
const sendingBatch = 20

// MailComposer puts an article together as a message, and Recipients names the
// addresses it is handed to the server for.
type (
	MailComposer func(article *model.Article, automatic bool) ([]byte, error)
	Recipients   func(article *model.Article) ([]string, error)
)

// MailSender hands a message to the outgoing server, and Transient says whether
// a failure is one trying again can mend.
type (
	MailSender func(ctx context.Context, server model.OutgoingMail, password, from string, to []string,
		message []byte) error
	Transient func(err error) bool
)

// MailOutboxService sends what waits in the outbox, once a minute: each article
// due is put together as a message and handed to the outgoing server; what the
// server takes is sent, what fails in a way trying again can mend waits a while
// longer, and what it refuses for good - or what has failed too often - is
// given up with the reason.
type MailOutboxService struct {
	outbox     repository.MailOutboxRepository
	server     OutgoingServer
	compose    MailComposer
	recipients Recipients
	send       MailSender
	transient  Transient
	now        func() time.Time

	// notified are the notifications going out by mail, and composeNotification
	// puts one together; without them only the answers go - see
	// WithNotifications.
	notified            repository.NotificationMailRepository
	composeNotification NotificationComposer
}

// NotificationComposer puts a notification together as a message from the
// address given.
type NotificationComposer func(notified model.NotificationMail, from string) ([]byte, error)

// MailSendingReport is what one minute's sending did.
type MailSendingReport struct {
	Sent, Retried, Failed int
}

// NewMailOutboxService wires the sending to the outbox, the outgoing server and
// what puts a message together and hands it over.
func NewMailOutboxService(
	outbox repository.MailOutboxRepository,
	server OutgoingServer,
	compose MailComposer,
	recipients Recipients,
	send MailSender,
	transient Transient,
) *MailOutboxService {
	return &MailOutboxService{
		outbox: outbox, server: server, compose: compose, recipients: recipients, send: send, transient: transient,
		now: time.Now,
	}
}

// WithNotifications sends the notifications going out by mail as well, each
// minute beside the answers.
func (s *MailOutboxService) WithNotifications(
	notified repository.NotificationMailRepository,
	compose NotificationComposer,
) *MailOutboxService {
	s.notified, s.composeNotification = notified, compose

	return s
}

// WithClock replaces the clock, for a test that needs a minute of its own.
func (s *MailOutboxService) WithClock(now func() time.Time) *MailOutboxService {
	s.now = now

	return s
}

// SendDue sends what is due now. Without a server set up nothing is tried and
// nothing counts as an attempt: what waits goes out once one is.
func (s *MailOutboxService) SendDue(ctx context.Context) (MailSendingReport, error) {
	var report MailSendingReport

	server, err := s.server(ctx)
	if err != nil || !server.Sends() {
		return report, err
	}

	now := s.now().UTC()

	due, err := s.outbox.Due(ctx, now, sendingBatch)
	if err != nil {
		return report, err
	}

	for _, article := range due {
		if err := ctx.Err(); err != nil {
			return report, err
		}

		// Read with the article that goes out with them rather than with every
		// article due: twenty articles' files at once could be hundreds of
		// megabytes.
		if article.Files, err = s.outbox.Files(ctx, article.ID); err != nil {
			return report, err
		}

		failure := s.deliver(ctx, server, article)
		article.Files = nil
		attempts := article.Sending.Attempts + 1

		switch {
		case failure == nil:
			err = s.outbox.Sent(ctx, article.ID, attempts, now)
			report.Sent++
		case s.transient(failure) && attempts <= len(sendingDelays):
			err = s.outbox.Retry(ctx, article.ID, attempts, now.Add(sendingDelays[attempts-1]), reasonOf(failure))
			report.Retried++
		default:
			err = s.outbox.GiveUp(ctx, article.ID, attempts, reasonOf(failure))
			report.Failed++
		}

		if err != nil {
			return report, err
		}
	}

	if s.notified == nil {
		return report, nil
	}

	return report, s.sendNotifications(ctx, server, now, &report)
}

// sendNotifications sends the notifications due by mail, from the server's own
// address, and records what each attempt came to as an answer's is recorded.
func (s *MailOutboxService) sendNotifications(
	ctx context.Context,
	server model.OutgoingMail,
	now time.Time,
	report *MailSendingReport,
) error {
	due, err := s.notified.Due(ctx, now, sendingBatch)
	if err != nil {
		return err
	}

	for _, notified := range due {
		if err := ctx.Err(); err != nil {
			return err
		}

		failure := s.deliverNotification(ctx, server, notified)
		attempts := notified.Attempts + 1
		id := notified.Notification.ID

		switch {
		case failure == nil:
			err = s.notified.Sent(ctx, id, attempts, now)
			report.Sent++
		case s.transient(failure) && attempts <= len(sendingDelays):
			err = s.notified.Retry(ctx, id, attempts, now.Add(sendingDelays[attempts-1]), reasonOf(failure))
			report.Retried++
		default:
			err = s.notified.GiveUp(ctx, id, attempts, reasonOf(failure))
			report.Failed++
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// deliverNotification puts one notification together and hands it to the
// server, from the server's own address.
func (s *MailOutboxService) deliverNotification(
	ctx context.Context,
	server model.OutgoingMail,
	notified model.NotificationMail,
) error {
	message, err := s.composeNotification(notified, server.From)
	if err != nil {
		return err
	}

	from, err := envelopeFrom(server.From)
	if err != nil {
		return err
	}

	return s.send(ctx, server, server.Password, from, []string{notified.To}, message)
}

// reasonOf is why a message did not go out, as it is kept for whoever reads it in
// whatever language: what a refusal is about, an address or a server, and what was
// answered there, without this application's English sentence around the two.
func reasonOf(failure error) string {
	refusal, ok := apperror.Detail(failure)
	if !ok || refusal.Err == nil {
		return failure.Error()
	}

	var about strings.Builder
	for _, value := range refusal.Values {
		fmt.Fprintf(&about, "%v: ", value)
	}

	return about.String() + refusal.Err.Error()
}

// deliver puts one article together and hands it to the server, from the
// address it goes out from. A message that cannot be put together - an address
// that went bad in the database - fails for good, as the server's refusal does.
func (s *MailOutboxService) deliver(ctx context.Context, server model.OutgoingMail, article *model.Article) error {
	message, err := s.compose(article, article.Sender != model.SenderAgent)
	if err != nil {
		return err
	}

	recipients, err := s.recipients(article)
	if err != nil {
		return err
	}

	from, err := envelopeFrom(article.From)
	if err != nil {
		return err
	}

	return s.send(ctx, server, server.Password, from, recipients, message)
}
