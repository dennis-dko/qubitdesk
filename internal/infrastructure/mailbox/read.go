package mailbox

import (
	"context"
	"fmt"
	"slices"

	"github.com/emersion/go-imap/v2"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// Limits bound one reading of a mailbox: how many messages it takes, and how
// large one may be.
type Limits struct {
	Messages int
	Bytes    int64
}

// Report is what one reading of a mailbox did: how many messages were taken in,
// and why each that was not failed.
type Report struct {
	Taken  int
	Failed []string
}

// Read signs in to a mailbox and hands its unseen messages, oldest first and no
// more than limits allow, to receive. A message receive keeps is marked seen.
// One receive refuses, one too large to take, or one the server sends nothing
// of, is marked seen and flagged: not read again every minute, and still in the
// mailbox for somebody to look at. Each is fetched with BODY.PEEK, so that nothing is seen before receive
// has kept it.
func Read(
	ctx context.Context,
	account model.MailAccount,
	password string,
	limits Limits,
	receive func(ctx context.Context, raw []byte) error,
) (Report, error) {
	return readAs(ctx, account, password, limits, receive, pass{
		looks: &imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagSeen}},
		taken: &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagSeen}},
		refused: &imap.StoreFlags{
			Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagSeen, imap.FlagFlagged},
		},
	})
}

// Reread hands the messages a reading could not take in - seen and flagged, as
// Read leaves them - to receive again, oldest first and no more than limits
// allow, once whatever refused them has been put right. One receive keeps now
// loses its flag; one it refuses again keeps it, for the next try.
func Reread(
	ctx context.Context,
	account model.MailAccount,
	password string,
	limits Limits,
	receive func(ctx context.Context, raw []byte) error,
) (Report, error) {
	return readAs(ctx, account, password, limits, receive, pass{
		looks: &imap.SearchCriteria{Flag: []imap.Flag{imap.FlagSeen, imap.FlagFlagged}},
		taken: &imap.StoreFlags{Op: imap.StoreFlagsDel, Silent: true, Flags: []imap.Flag{imap.FlagFlagged}},
	})
}

// pass is what one way of reading a mailbox looks for and what it marks a
// message with once receive has kept it or refused it; nil marks nothing.
type pass struct {
	looks          *imap.SearchCriteria
	taken, refused *imap.StoreFlags
}

// readAs reads a mailbox the way a pass says, see Read.
func readAs(
	ctx context.Context,
	account model.MailAccount,
	password string,
	limits Limits,
	receive func(ctx context.Context, raw []byte) error,
	way pass,
) (Report, error) {
	var report Report

	client, err := dial(ctx, account)
	if err != nil {
		return report, err
	}
	defer func() { _ = client.Close() }()

	if err := signInTo(client, account, password); err != nil {
		return report, apperror.Invalidf("the mailbox refused the sign-in: %v", err).
			WithCode("mailSignInRefused", account.Username)
	}

	if _, err := client.Select(account.Folder, nil).Wait(); err != nil {
		return report, apperror.Invalidf("the mailbox has no folder %q: %v", account.Folder, err).
			WithCode("mailFolderMissing", account.Folder)
	}

	found, err := client.UIDSearch(way.looks, nil).Wait()
	if err != nil {
		return report, fmt.Errorf("searching the mailbox: %w", err)
	}

	uids := found.AllUIDs()
	slices.Sort(uids)

	if len(uids) > limits.Messages {
		uids = uids[:limits.Messages]
	}

	if len(uids) == 0 {
		return report, nil
	}

	sizes, err := client.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, RFC822Size: true}).Collect()
	if err != nil {
		return report, fmt.Errorf("reading the messages' sizes: %w", err)
	}

	sizeOf := map[imap.UID]int64{}
	for _, message := range sizes {
		sizeOf[message.UID] = message.RFC822Size
	}

	whole := &imap.FetchItemBodySection{Peek: true}

	for _, uid := range uids {
		failure := ""

		switch {
		case sizeOf[uid] > limits.Bytes:
			failure = fmt.Sprintf("message %d is %d bytes, more than %d", uid, sizeOf[uid], limits.Bytes)
		default:
			fetched, err := client.Fetch(imap.UIDSetNum(uid),
				&imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{whole}}).Collect()

			switch {
			case err != nil:
				return report, fmt.Errorf("fetching message %d: %w", uid, err)
			case len(fetched) == 0:
				continue
			}

			if raw := fetched[0].FindBodySection(whole); len(raw) == 0 {
				failure = fmt.Sprintf("message %d: the server sent nothing of it", uid)
			} else if err := receive(ctx, raw); err != nil {
				failure = fmt.Sprintf("message %d: %v", uid, err)
			}
		}

		marks := way.taken
		if failure != "" {
			marks = way.refused
			report.Failed = append(report.Failed, failure)
		} else {
			report.Taken++
		}

		if marks == nil {
			continue
		}

		if err := client.Store(imap.UIDSetNum(uid), marks, nil).Close(); err != nil {
			return report, fmt.Errorf("marking message %d: %w", uid, err)
		}
	}

	_ = client.Logout().Wait()

	return report, nil
}
