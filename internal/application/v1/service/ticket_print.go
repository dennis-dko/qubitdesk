package service

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
	"github.com/dennis-dko/qubitdesk/internal/support/imaging"
	"github.com/dennis-dko/qubitdesk/internal/support/pdf"
	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
)

// ticketSheet is a print about a ticket, with what was written in it, the oldest first,
// and the files that came with that.
type ticketSheet struct {
	*sheet

	caller   *Principal
	ticket   *model.Ticket
	around   ticketSurroundings
	articles []*model.Article
	files    []*model.Attachment
}

// Ticket prints a ticket: what it is, whom it is for, and everything written in it from
// its first article on, as a record is read.
func (s *PrintService) Ticket(ctx context.Context, caller *Principal, id uint, language string) ([]byte, error) {
	out, err := s.aboutATicket(ctx, caller, id, language)
	if err != nil {
		return nil, err
	}

	minutes, err := s.tickets.AccountedMinutes(ctx, caller, id)
	if err != nil {
		return nil, err
	}

	mergedInto, err := s.mergedInto(ctx, out)
	if err != nil {
		return nil, err
	}

	out.Add(out.summary(minutes, mergedInto))

	customer, err := s.customer(ctx, out)
	if err != nil {
		return nil, err
	}

	out.Add(customer...)

	for place := range out.articles {
		if out.Full() {
			break
		}

		if err := s.addArticle(ctx, out, place); err != nil {
			return nil, err
		}
	}

	return out.Bytes()
}

// TicketArticle prints one article of a ticket.
func (s *PrintService) TicketArticle(
	ctx context.Context,
	caller *Principal,
	ticketID, articleID uint,
	language string,
) ([]byte, error) {
	out, err := s.aboutATicket(ctx, caller, ticketID, language)
	if err != nil {
		return nil, err
	}

	place := slices.IndexFunc(out.articles, func(article *model.Article) bool { return article.ID == articleID })
	if place < 0 {
		return nil, apperror.NotFound("article", strconv.FormatUint(uint64(articleID), 10))
	}

	if err := s.addArticle(ctx, out, place); err != nil {
		return nil, err
	}

	return out.Bytes()
}

// aboutATicket begins a print about a ticket the caller reaches.
func (s *PrintService) aboutATicket(ctx context.Context, caller *Principal, id uint, language string) (*ticketSheet, error) {
	ticket, err := s.tickets.GetTicket(ctx, caller, id)
	if err != nil {
		return nil, err
	}

	out := &ticketSheet{caller: caller, ticket: ticket}

	if out.articles, err = s.tickets.Articles(ctx, caller, id); err != nil {
		return nil, err
	}

	if out.files, err = s.tickets.Attachments(ctx, caller, id); err != nil {
		return nil, err
	}

	if out.around, _, err = surroundingsOf(ctx, s.refs, ticket); err != nil {
		return nil, err
	}

	hook, err := ticketHook(ctx, s.config)
	if err != nil {
		return nil, err
	}

	out.sheet, err = s.begin(ctx, caller, language, hook+ticket.Number, ticket.Title)

	return out, err
}

// mergedInto names the ticket this one was merged into, as far as the caller may read it.
func (s *PrintService) mergedInto(ctx context.Context, out *ticketSheet) (string, error) {
	if out.ticket.MergedInto == nil {
		return "", nil
	}

	into, err := s.tickets.GetTicket(ctx, out.caller, *out.ticket.MergedInto)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return out.say.Text("ticket.mergedOutOfSight", "a ticket you cannot open"), nil
	}

	if err != nil {
		return "", err
	}

	hook, err := ticketHook(ctx, s.config)

	return hook + into.Number, err
}

// summary is what a ticket is: on the left who it lies with and what it is sorted by, on
// the right its times.
func (t *ticketSheet) summary(minutes int, mergedInto string) pdf.Block {
	words, say := t.around.words(t.language), t.say

	lock := say.Text("ticket.freeOnly", "free")
	if t.ticket.Locked {
		lock = say.Text("ticket.lockedOnly", "locked")
	}

	pending := ""
	if t.ticket.PendingUntil != nil {
		pending = t.moment(*t.ticket.PendingUntil)
	}

	return t.facts(0, []printedFact{
		{say.Text("ticket.lockStatus", "Lock status"), lock},
		{say.Text("ticket.owner", "Owner"), cmp.Or(words["owner"], say.Text("ticket.nobody", "nobody"))},
		{say.Text("field.priority", "Priority"), words["priority"]},
		{say.Text("field.queue", "Team"), words["queue"]},
		{say.Text("field.responsibleId", "Responsible"), words["responsible"]},
		{say.Text("field.state", "State"), words["state"]},
		{say.Text("field.type", "Type"), words["type"]},
	}, []printedFact{
		{say.Text("ticket.accounted", "Time noted"), t.worked(minutes)},
		{say.Text("ticket.age", "Age"), t.age(t.ticket.CreatedAt)},
		{say.Text("record.created", "Created"), t.moment(t.ticket.CreatedAt)},
		{say.Text("field.pendingUntil", "Pending until"), pending},
		{say.Text("ticket.mergedInto", "Merged into"), mergedInto},
	})
}

// customer is whom a ticket is for: the organisation, and under it the contact. Whoever
// may not read the customers is told their names, as on the screen.
func (s *PrintService) customer(ctx context.Context, out *ticketSheet) ([]pdf.Block, error) {
	organisation, contact := &model.Organisation{Name: out.around.org}, &model.Contact{Name: out.around.contact}

	if out.caller.Can(model.PermCustomerRead) {
		var err error

		if out.ticket.OrganisationID != nil && organisation.Name != "" {
			if organisation, err = s.refs.Customers.Organisations.GetByID(ctx, *out.ticket.OrganisationID); err != nil {
				return nil, err
			}
		}

		if out.ticket.ContactID != nil && contact.Name != "" {
			if contact, err = s.refs.Customers.Contacts.GetByID(ctx, *out.ticket.ContactID); err != nil {
				return nil, err
			}
		}
	}

	say := out.say

	var said []pdf.Block

	if organisation.Name != "" {
		said = append(said, out.facts(0, []printedFact{
			{say.Text("field.organisationId", "Organisation"), organisation.Name},
			{say.Text("field.street", "Street"), organisation.Street},
			{say.Text("field.city", "City"), town(organisation.PostalCode, organisation.City, organisation.Country)},
		}, []printedFact{
			{say.Text("field.number", "Number"), organisation.Number},
			{say.Text("field.url", "Website"), organisation.URL},
		}))
	}

	if contact.Name != "" {
		who := out.facts(0, []printedFact{
			{say.Text("field.contactId", "Contact"), strings.TrimSpace(contact.Title + " " + contact.Name)},
			{say.Text("field.street", "Street"), contact.Street},
			{say.Text("field.city", "City"), town(contact.PostalCode, contact.City, contact.Country)},
		}, []printedFact{
			{say.Text("field.phone", "Phone"), contact.Phone},
			{say.Text("field.mobile", "Mobile"), contact.Mobile},
			{say.Text("field.email", "Email"), contact.Email},
		})
		who.Over = 8

		said = append(said, who)
	}

	if said == nil {
		return nil, nil
	}

	return headed(say.Text("print.customer", "Customer information"), said...), nil
}

// town is where somebody is written to, but for the street: "30159 Hanover, Germany".
func town(postalCode, city, country string) string {
	return strings.Trim(strings.TrimSpace(postalCode+" "+city)+", "+country, ", ")
}

// addArticle prints an article: what there is to know about it, and under that its text,
// which looks as it does on the page with the pictures standing in it.
func (s *PrintService) addArticle(ctx context.Context, out *ticketSheet, place int) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	article := out.articles[place]

	text := richtext.FromText(article.Body)
	if article.BodyHTML != "" {
		text = richtext.Parse(article.BodyHTML)
	}

	type asked struct {
		id   string
		wide int
	}

	var failed error

	// A quoted signature shows its logo again and again, which is read once.
	ready := map[asked]*pdf.Picture{}

	blocks := text.Print(func(id string, wide int) *pdf.Picture {
		one := asked{id: id, wide: wide}
		if _, had := ready[one]; !had && failed == nil {
			ready[one], failed = s.picture(ctx, out, article.ID, id, wide)
		}

		return ready[one]
	})
	if failed != nil {
		return failed
	}

	out.Add(append([]pdf.Block{out.over(article, place)}, blocks...)...)

	return nil
}

// over stands over an article's text and on the page that begins on: which article it is
// and whether the customer sees it, how it came and from whom, and what came beside it -
// not whom an answer went to without the others knowing, because paper is handed on.
func (t *ticketSheet) over(article *model.Article, place int) pdf.Block {
	say := t.say

	var beside []string

	for _, file := range t.files {
		if file.ArticleID == article.ID && file.ContentID == "" {
			beside = append(beside, file.Filename)
		}
	}

	shown := ""
	if article.CustomerVisible {
		shown = say.Text("ticket.customerVisible", "Visible in the customer portal")
	}

	return pdf.Together{Blocks: []pdf.Block{pdf.Box{
		Ground: paleGround, Room: pdf.Room{Top: 7, Right: boxRoom, Bottom: 7, Left: boxRoom}, Over: 18, Under: 8,
		Blocks: []pdf.Block{
			pdf.Table{Shares: []float64{1, 1}, Under: 3, Rows: [][]pdf.Cell{{
				{Blocks: []pdf.Block{pdf.Paragraph{Words: []pdf.Words{{
					Text: say.Text("print.article", "Article #{0}", strconv.Itoa(place+1)), Look: pdf.Look{Bold: true},
				}}}}},
				{Blocks: []pdf.Block{pdf.Paragraph{
					Align: pdf.Right, Words: []pdf.Words{{Text: shown, Look: pdf.Look{Color: greyInk}}},
				}}},
			}}},
			t.facts(boxRoom,
				[]printedFact{{say.Text("field.channel", "Channel"), channelCalled(say, article.Channel)}},
				[]printedFact{{say.Text("record.created", "Created"), t.moment(article.CreatedAt)}},
				printedFact{say.Text("article.from", "From"), t.writer(article)},
				printedFact{say.Text("field.recipient", "To"), article.To},
				printedFact{say.Text("field.cc", "Cc"), article.Cc},
				printedFact{say.Text("article.sending", "Sending"), sendingOf(say, article.Sending)},
				printedFact{say.Text("field.subject", "Subject"), article.Subject},
				printedFact{say.Text("ticket.files", "Attachments"), strings.Join(beside, ", ")},
			),
		},
	}}}
}

// writer is whom an article is by, as the page says it: the application, whom a message
// came from, or an account by its name - by its number once it is erased.
func (t *ticketSheet) writer(article *model.Article) string {
	switch {
	case article.Sender == model.SenderSystem:
		return t.say.Text("history.bySystem", "the system")
	case article.From != "":
		return article.From
	case article.AuthorID != nil:
		return cmp.Or(t.around.person(article.AuthorID), "#"+strconv.FormatUint(uint64(*article.AuthorID), 10))
	default:
		return ""
	}
}

// channelCalled is how an article came or went, in words.
func channelCalled(say i18n.Translator, channel model.Channel) string {
	switch channel {
	case model.ChannelNote:
		return say.Text("channel.note", "note")
	case model.ChannelPhone:
		return say.Text("channel.phone", "phone call")
	case model.ChannelWeb:
		return say.Text("channel.web", "customer portal")
	case model.ChannelEmail:
		return say.Text("channel.email", "email")
	default:
		return string(channel)
	}
}

// sendingOf says that an answer by mail has not gone out, and nothing of one that has. Why
// it did not is kept off the paper, which is handed on: the reason names the address that
// was turned away, and that can be one of the blind copies nobody else is to know of.
func sendingOf(say i18n.Translator, sending *model.ArticleSending) string {
	if sending == nil {
		return ""
	}

	switch sending.State() {
	case model.SendingWaiting:
		return say.Text("article.sendingWaiting", "waiting to go out")
	case model.SendingFailed:
		return say.Text("print.notSent", "not sent")
	default:
		return ""
	}
}

// picture is one of an article's pictures made ready for paper, wide pixels wide, or none
// where it cannot be printed, which leaves its words standing in its place.
func (s *PrintService) picture(ctx context.Context, out *ticketSheet, article uint, id string, wide int) (*pdf.Picture, error) {
	at := slices.IndexFunc(out.files, func(file *model.Attachment) bool {
		return file.ArticleID == article && file.ContentID == id
	})
	if at < 0 {
		return nil, nil
	}

	select {
	case s.reading <- struct{}{}:
		defer func() { <-s.reading }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	file, err := s.tickets.Attachment(ctx, out.caller, out.ticket.ID, out.files[at].ID)
	if err != nil {
		return nil, err
	}

	drawn, err := imaging.ForPrint(file.Content, wide)
	if err != nil {
		// Too large to print, or cut short on its way here: the rest of the ticket is
		// worth printing without it.
		return nil, nil
	}

	return pdf.NewPicture(drawn.Shown, drawn.Photograph, drawn.Size)
}
