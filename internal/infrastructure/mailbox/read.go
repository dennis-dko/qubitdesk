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
// One receive refuses, or one too large to take, is marked seen and flagged:
// not read again every minute, and still in the mailbox for somebody to look
// at. Each is fetched with BODY.PEEK, so that nothing is seen before receive
// has kept it.
func Read(
	ctx context.Context,
	account model.MailAccount,
	password string,
	limits Limits,
	receive func(ctx context.Context, raw []byte) error,
) (Report, error) {
	var report Report

	client, err := dial(ctx, account)
	if err != nil {
		return report, err
	}
	defer func() { _ = client.Close() }()

	if err := client.Login(account.Username, password).Wait(); err != nil {
		return report, apperror.Invalidf("the mailbox refused the sign-in: %v", err).
			WithCode("mailSignInRefused", account.Username)
	}

	if _, err := client.Select(account.Folder, nil).Wait(); err != nil {
		return report, apperror.Invalidf("the mailbox has no folder %q: %v", account.Folder, err).
			WithCode("mailFolderMissing", account.Folder)
	}

	found, err := client.UIDSearch(&imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagSeen}}, nil).Wait()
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

			if err := receive(ctx, fetched[0].FindBodySection(whole)); err != nil {
				failure = fmt.Sprintf("message %d: %v", uid, err)
			}
		}

		flags := []imap.Flag{imap.FlagSeen}
		if failure != "" {
			flags = append(flags, imap.FlagFlagged)
			report.Failed = append(report.Failed, failure)
		} else {
			report.Taken++
		}

		if err := client.Store(imap.UIDSetNum(uid),
			&imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: flags}, nil).Close(); err != nil {
			return report, fmt.Errorf("marking message %d: %w", uid, err)
		}
	}

	_ = client.Logout().Wait()

	return report, nil
}
