package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// MailReader reads a mailbox's unseen messages, handing each to receive and
// marking what receive kept as seen, and says how many it took in and why each
// that was not failed.
type MailReader func(
	ctx context.Context,
	account model.MailAccount,
	password string,
	receive func(ctx context.Context, raw []byte) error,
) (taken int, failed []string, err error)

// MailParser takes a message apart.
type MailParser func(raw []byte) (*model.InboundMail, error)

// MailboxReading is what reading one mailbox did: the tickets its messages
// opened and answered, the messages already written, those from the
// installation's own addresses and those a mail filter left untaken, and why
// each that could not be taken in was not.
type MailboxReading struct {
	AccountID uint
	Name      string
	Opened    int
	Answered  int
	Known     int
	Own       int
	Ignored   int
	Failed    []string
	Err       error
}

// MailIntakeApplicationService reads the mailboxes and writes what arrived
// into the tickets. One reading runs at a time: a minute's that starts while
// the last is still reading is left out, so that no two read the same messages.
type MailIntakeApplicationService struct {
	accounts repository.MailAccountRepository
	tickets  *TicketApplicationService
	secrets  *security.Sealer
	profiles *MailOAuthApplicationService
	read     MailReader
	reread   MailReader
	parse    MailParser
	now      func() time.Time
	reading  sync.Mutex
}

// NewMailIntakeApplicationService wires the reading of the mailboxes.
func NewMailIntakeApplicationService(
	accounts repository.MailAccountRepository,
	tickets *TicketApplicationService,
	secrets *security.Sealer,
	read MailReader,
	parse MailParser,
) *MailIntakeApplicationService {
	return &MailIntakeApplicationService{
		accounts: accounts, tickets: tickets, secrets: secrets, read: read, parse: parse, now: time.Now,
	}
}

// WithReread attaches how a mailbox's flagged messages are read again.
// Optional: without it nothing is read again.
func (s *MailIntakeApplicationService) WithReread(reread MailReader) *MailIntakeApplicationService {
	s.reread = reread

	return s
}

// WithSignInProfiles attaches the profiles a mailbox signs in through instead
// of a password. Without them a mailbox naming one fails at every reading.
func (s *MailIntakeApplicationService) WithSignInProfiles(
	profiles *MailOAuthApplicationService,
) *MailIntakeApplicationService {
	s.profiles = profiles

	return s
}

// ReadAll reads every mailbox that is to be read, once - nothing where a
// reading is running still.
func (s *MailIntakeApplicationService) ReadAll(ctx context.Context) ([]MailboxReading, error) {
	if !s.reading.TryLock() {
		return nil, nil
	}
	defer s.reading.Unlock()

	accounts, err := s.accounts.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	own := ownAddresses(accounts)

	var readings []MailboxReading

	for _, account := range accounts {
		if account.Active {
			readings = append(readings, s.readOne(ctx, account, own, s.read))
		}
	}

	return readings, nil
}

// ReadOne reads one mailbox now, whether it is to be read every minute or not,
// waiting for a reading that is running to end first.
func (s *MailIntakeApplicationService) ReadOne(ctx context.Context, id uint) (MailboxReading, error) {
	return s.readNow(ctx, id, s.read)
}

// RereadOne reads again the messages of one mailbox that a reading could not
// take in, once whatever refused them has been put right - a queue offered
// again, a filter set up - waiting for a reading that is running to end first.
func (s *MailIntakeApplicationService) RereadOne(ctx context.Context, id uint) (MailboxReading, error) {
	if s.reread == nil {
		return MailboxReading{}, apperror.Internal(errors.New("no way to read a mailbox again is attached"))
	}

	return s.readNow(ctx, id, s.reread)
}

// readNow reads one mailbox the way read reads it, waiting for a reading that
// is running to end first.
func (s *MailIntakeApplicationService) readNow(ctx context.Context, id uint, read MailReader) (MailboxReading, error) {
	s.reading.Lock()
	defer s.reading.Unlock()

	account, err := s.accounts.GetByID(ctx, id)
	if err != nil {
		return MailboxReading{}, err
	}

	accounts, err := s.accounts.GetAll(ctx)
	if err != nil {
		return MailboxReading{}, err
	}

	return s.readOne(ctx, account, ownAddresses(accounts), read), nil
}

// readOne reads a mailbox the way read reads it, and notes on it when that was
// and what it failed on.
func (s *MailIntakeApplicationService) readOne(
	ctx context.Context,
	account *model.MailAccount,
	own []string,
	read MailReader,
) MailboxReading {
	reading := MailboxReading{AccountID: account.ID, Name: account.Name}

	password, err := mailboxSecret(ctx, *account, s.secrets, s.profiles)
	if err != nil {
		reading.Err = err
	} else {
		_, reading.Failed, reading.Err = read(ctx, *account, password, func(ctx context.Context, raw []byte) error {
			mail, err := s.parse(raw)
			if err != nil {
				return err
			}

			outcome, err := s.tickets.Receive(ctx, mail, account.QueueID, own)
			if err != nil {
				return err
			}

			switch outcome {
			case MailOpened:
				reading.Opened++
			case MailAnswered:
				reading.Answered++
			case MailKnown:
				reading.Known++
			case MailOwn:
				reading.Own++
			case MailIgnored:
				reading.Ignored++
			}

			return nil
		})
	}

	failure := ""

	switch {
	case reading.Err != nil:
		failure = reading.Err.Error()
	case len(reading.Failed) > 0:
		failure = fmt.Sprintf("%d message(s) could not be taken in: %s", len(reading.Failed),
			strings.Join(reading.Failed, "; "))
	}

	if err := s.accounts.RecordFetch(ctx, account.ID, s.now().UTC(), cut(failure, maxFetchFailure)); err != nil &&
		reading.Err == nil {
		reading.Err = err
	}

	return reading
}

// maxFetchFailure bounds what is kept of why a reading failed, as its column
// does.
const maxFetchFailure = 500

// ownAddresses are the installation's own addresses a message can come back
// from: the mailboxes' own, where the name they sign in with is an address.
func ownAddresses(accounts []*model.MailAccount) []string {
	var own []string

	for _, account := range accounts {
		if strings.Contains(account.Username, "@") {
			own = append(own, account.Username)
		}
	}

	return own
}
