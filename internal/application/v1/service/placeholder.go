package service

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// writerTag is one of the placeholders for the agent writing,
// <QBD_CURRENT_UserFirstname> and the like, and queueTag one for the queue,
// <QBD_QUEUE_Name> or <QBD_QUEUE> on its own - written in any case, and escaped
// where a text came from a page.
var (
	writerTag = regexp.MustCompile(`(?i)(?:<|&lt;)QBD_CURRENT_([A-Z]+)(?:>|&gt;)`)
	queueTag  = regexp.MustCompile(`(?i)(?:<|&lt;)QBD_QUEUE(?:_([A-Z]+))?(?:>|&gt;)`)
)

// fillPlaceholders fills the placeholders for a ticket, the agent writing and
// the ticket's queue, which sends from sender, wherever the application writes
// a text for an agent to send. One naming nothing they have is written as a
// dash; one they have and leave empty - an agent with no last name - as
// nothing.
func fillPlaceholders(
	text string, ticket map[string]string, writer writing, queue *model.Queue, sender model.MailAddress,
) string {
	text = fillFamily(text, writerTag, writer.words())
	text = fillFamily(text, queueTag, queueWords(queue, sender))

	return fillTags(text, ticket)
}

// fillFamily puts the words of one family of placeholders in for them.
func fillFamily(text string, tag *regexp.Regexp, words map[string]string) string {
	return tag.ReplaceAllStringFunc(text, func(found string) string {
		word, known := words[strings.ToLower(tag.FindStringSubmatch(found)[1])]
		if !known {
			return "-"
		}

		return word
	})
}

// writing is the agent a text is filled for: the account writing and the
// contact it hangs on, whose parts name it. The application, which writes for
// nobody, is the writing with no account.
type writing struct {
	account *model.User
	contact *model.Contact
}

// writingOf is caller as a text names them: their account and the contact it
// hangs on, where it hangs on one.
func writingOf(ctx context.Context, contacts repository.ContactRepository, caller *Principal) (writing, error) {
	if caller == nil || caller.User == nil {
		return writing{}, nil
	}

	contact, err := contacts.GetByAccountID(ctx, caller.User.ID)
	if err != nil && apperror.KindOf(err) != apperror.KindNotFound {
		return writing{}, err
	}

	return writing{account: caller.User, contact: contact}, nil
}

// words are what <QBD_CURRENT_...> is filled with. The first and last name are
// the parts the account's contact divides its name into - a contact whose
// parts somebody gave, Ana Maria and da Silva, keeps them - and, for an account
// hanging on none, the parts a contact would divide the name into, so that a
// text never names its agent otherwise than the agent's contact does. The full
// name is the account's, whole: put together from its parts, a name of one word
// would begin with the gap of the first name it has none of. UserFirstname,
// UserLastname and UserFullname say the same as Firstname, Lastname and
// Fullname.
func (w writing) words() map[string]string {
	if w.account == nil {
		return map[string]string{}
	}

	first, last := model.SplitName(w.account.Name)
	if w.contact != nil {
		first, last = w.contact.FirstName, w.contact.LastName
	}

	return map[string]string{
		"id": strconv.FormatUint(uint64(w.account.ID), 10), "login": w.account.Email, "email": w.account.Email,
		"firstname": first, "userfirstname": first, "lastname": last, "userlastname": last,
		"fullname": w.account.Name, "userfullname": w.account.Name,
	}
}

// queueWords are what <QBD_QUEUE_...> is filled with: the queue's name - on its
// own as well - its id, and the system address answers from it go out from.
func queueWords(queue *model.Queue, sender model.MailAddress) map[string]string {
	if queue == nil {
		return map[string]string{}
	}

	address := ""
	if sender.Address != "" {
		address = sender.String()
	}

	return map[string]string{
		"": queue.Name, "id": strconv.FormatUint(uint64(queue.ID), 10), "name": queue.Name,
		"systemaddress": address,
	}
}
