package service

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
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
	text string, ticket map[string]string, writer *Principal, queue *model.Queue, sender model.MailAddress,
) string {
	text = fillFamily(text, writerTag, writerWords(writer))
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

// writerWords are what <QBD_CURRENT_...> is filled with. An account has one
// name, so its first name is the name's first word and its last name the
// rest; UserFirstname and UserLastname say the same as Firstname and Lastname.
func writerWords(writer *Principal) map[string]string {
	if writer == nil || writer.User == nil {
		return map[string]string{}
	}

	user := writer.User
	first, last, _ := strings.Cut(strings.TrimSpace(user.Name), " ")
	last = strings.TrimSpace(last)

	return map[string]string{
		"id": strconv.FormatUint(uint64(user.ID), 10), "login": user.Email, "email": user.Email,
		"firstname": first, "userfirstname": first, "lastname": last, "userlastname": last,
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
