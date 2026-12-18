package service

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// kixWriter is one of KIX18's placeholders for the agent writing,
// <KIX_CURRENT_UserFirstname> and the like, and kixQueue one for the queue,
// <KIX_QUEUE_Name> or <KIX_QUEUE> on its own - written in any case, and escaped
// where a text came from a page, as KIX18 reads them.
var (
	kixWriter = regexp.MustCompile(`(?i)(?:<|&lt;)KIX_CURRENT_([A-Z]+)(?:>|&gt;)`)
	kixQueue  = regexp.MustCompile(`(?i)(?:<|&lt;)KIX_QUEUE(?:_([A-Z]+))?(?:>|&gt;)`)
)

// fillPlaceholders fills KIX18's placeholders for a ticket, the agent writing
// and the ticket's queue, as KIX18 fills them wherever it writes a text. One
// naming nothing they have is written as a dash, as KIX18 writes it; one they
// have and leave empty - an agent with no last name - as nothing.
func fillPlaceholders(text string, ticket map[string]string, writer *Principal, queue *model.Queue) string {
	text = fillFamily(text, kixWriter, writerWords(writer))
	text = fillFamily(text, kixQueue, queueWords(queue))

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

// writerWords are what KIX18 fills <KIX_CURRENT_...> with, by the names its
// code gives them. KIX18 reads the first and the last name from the agent's
// contact; an account here has one name, so they are its first word and the
// rest.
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

// queueWords are what KIX18 fills <KIX_QUEUE_...> with: the queue's name - on
// its own as well - its id, and the address answers from it go out from.
func queueWords(queue *model.Queue) map[string]string {
	if queue == nil {
		return map[string]string{}
	}

	address := ""
	if queue.Email != "" {
		address = model.MailAddress{Name: queue.Name, Address: queue.Email}.String()
	}

	return map[string]string{
		"": queue.Name, "id": strconv.FormatUint(uint64(queue.ID), 10), "name": queue.Name,
		"systemaddress": address,
	}
}
