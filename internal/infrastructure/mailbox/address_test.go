package mailbox_test

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
)

// TestASenderIsReadHoweverTheyAreWritten holds who wrote a message, whose name
// is seldom quoted where it has to be: a program that puts the address into the
// name as well, which many do, was nobody.
func TestASenderIsReadHoweverTheyAreWritten(t *testing.T) {
	for written, want := range map[string]model.MailAddress{
		"Jo Doe <jo@example.com>":                              {Name: "Jo Doe", Address: "jo@example.com"},
		"jo@example.com <jo@example.com>":                      {Name: "jo@example.com", Address: "jo@example.com"},
		"Jo <IT> Doe <jo@example.com>":                         {Name: "Jo <IT> Doe", Address: "jo@example.com"},
		"jo@example.com (Jo Doe); carl@example.com":            {Name: "Jo Doe", Address: "jo@example.com"},
		"=?utf-8?Q?J=C3=B6rg=00?= <jo@example.com>":            {Name: "Jörg", Address: "jo@example.com"},
		"Jo Doe [IT] <jo@example.com>":                         {Name: "Jo Doe [IT]", Address: "jo@example.com"},
		"Müller, Jörg <jo@example.com>":                        {Name: "Müller, Jörg", Address: "jo@example.com"},
		"M\xFCller, J\xF6rg <jo@example.com>":                  {Name: "Müller, Jörg", Address: "jo@example.com"},
		`"Müller, Jörg" <jo@example.com>`:                      {Name: "Müller, Jörg", Address: "jo@example.com"},
		`"=?utf-8?Q?J=C3=B6rg?=" <jo@example.com>`:             {Name: "Jörg", Address: "jo@example.com"},
		"=?x-none?Q?J=C3=B6rg?= <jo@example.com>":              {Name: "Jörg", Address: "jo@example.com"},
		"=?utf-8?B?SsM=?= =?utf-8?B?tnJn?= <jo@example.com>":   {Name: "Jörg", Address: "jo@example.com"},
		"'Jo Doe' <jo@example.com>":                            {Name: "Jo Doe", Address: "jo@example.com"},
		"jo@example.com (Jo Doe)":                              {Name: "Jo Doe", Address: "jo@example.com"},
		"Jo Doe jo@example.com":                                {Name: "Jo Doe", Address: "jo@example.com"},
		"Jo Doe (jo@example.com), carl@example":                {Name: "Jo Doe", Address: "jo@example.com"},
		"jo@example.com;":                                      {Address: "jo@example.com"},
		"<jo@example.com>":                                     {Address: "jo@example.com"},
		"Jo Doe <mailto:jo@example.com>":                       {Name: "Jo Doe", Address: "jo@example.com"},
		"Jo Doe <jo.@example.com>":                             {Name: "Jo Doe", Address: "jo.@example.com"},
		"=?utf-8?Q?J=C3=B6rg=0D=0ABcc=3A_x?= <jo@example.com>": {Name: "Jörg Bcc: x", Address: "jo@example.com"},
		"'jo@example.com'.":                                    {Address: "jo@example.com"},
		"undisclosed-recipients:;":                             {},
		"":                                                     {},
	} {
		if message := mailbox.Parse(crlf("From: "+written, "Subject: Printer", "", "It jams.")); message.From != want {
			t.Errorf("%q was read as %q <%s>, want %q <%s>", written, message.From.Name, message.From.Address, want.Name, want.Address)
		}
	}

	message := mailbox.Parse(crlf("From: a@example.com", "To: a@example.com, Müller, Jörg <jo@example.com>; <b@example.com>", "To: c@example.com", "", "It jams."))
	if got := model.AddressList(message.To); got != `a@example.com, "Müller, Jörg" <jo@example.com>, b@example.com, c@example.com` {
		t.Errorf("it was written to %s", got)
	}
}

// TestASubjectIsOneLineOfLetters holds what a ticket is called: raw letters no
// header may carry are read, and a line end somebody encoded is a space.
func TestASubjectIsOneLineOfLetters(t *testing.T) {
	for written, want := range map[string]string{
		"Der Drucker kl\xE4mmt":                                 "Der Drucker klämmt",
		"Der Drucker klämmt":                                    "Der Drucker klämmt",
		"=?utf-8?Q?Der_Drucker?=\r\n =?utf-8?Q?_kl=C3=A4mmt?=":  "Der Drucker klämmt",
		"=?utf-8?Q?Der=0D=0ADrucker=00?=":                       "Der Drucker",
		"=?utf-8?Q?Der_Drucker_?= =?iso-8859-1*de?Q?kl=E4mmt?=": "Der Drucker klämmt",
		"=?utf-8?B?RHJ1Y2tlciBrbMM=?= =?utf-8?B?pG1tdA==?=":     "Drucker klämmt",
		"=?utf-8?Q?Dru?= =?iso-8859-1?Q?cker?=":                 "Drucker",
		"=?x-none?Q?Drucker?= 2":                                "Drucker 2",
		"Der Drucker\r\n  klemmt":                               "Der Drucker klemmt",
	} {
		if message := mailbox.Parse(crlf("From: a@example.com", "Subject: "+written, "", "It jams.")); message.Subject != want {
			t.Errorf("%q was read as %q, want %q", written, message.Subject, want)
		}
	}
}

// TestTheIdsOfAMessageAreReadHoweverTheyAreWritten holds what finds the ticket an
// answer belongs to, and what a message is known by when it is fetched again.
func TestTheIdsOfAMessageAreReadHoweverTheyAreWritten(t *testing.T) {
	message := mailbox.Parse(crlf(
		"From: a@example.com",
		"Message-ID: 1@example.com",
		"In-Reply-To: Your message of Monday <2@example.com>",
		"References: <3@example.com>,<4>\t<5@exam",
		" ple.com> <6@example.com",
		"",
		"It jams."))

	if message.MessageID != "1@example.com" || message.InReplyTo != "2@example.com" ||
		!slices.Equal(message.References, []string{"3@example.com", "5@example.com"}) {
		t.Errorf("it is %q and answers %q after %q", message.MessageID, message.InReplyTo, message.References)
	}
}

// TestALongIDStaysAnIDOfItsOwn holds an id longer than an article keeps to
// staying one: two that end differently are two messages, and an answer names the
// same one its message is known by. Cut off, the second would be taken for the
// first come again, and lost.
func TestALongIDStaysAnIDOfItsOwn(t *testing.T) {
	long := "a" + strings.Repeat("ä", 200) + "@example.com" // cut within an ä
	fits := strings.Repeat("a", model.MaxMessageIDLength-len("@example.com")) + "@example.com"

	of := func(id, answers string) *model.InboundMail {
		return mailbox.Parse(crlf("From: a@example.com", "Message-ID: <"+id+">", "In-Reply-To: <"+answers+">",
			"References: <"+answers+">", "", "It jams."))
	}

	first, second := of(long+"1", fits), of(long+"2", long+"1")

	if first.MessageID == second.MessageID || second.InReplyTo != first.MessageID || second.References[0] != first.MessageID {
		t.Errorf("of two long ids the first is kept as %q, the second as %q, answering %q",
			first.MessageID, second.MessageID, second.InReplyTo)
	}

	if first.InReplyTo != fits || len(first.MessageID) > model.MaxMessageIDLength || !utf8.ValidString(first.MessageID) {
		t.Errorf("an id that fits is kept as %q, and a long one in %d bytes", first.InReplyTo, len(first.MessageID))
	}
}
