package service_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/test/pdftest"
)

// printing is the ticket fixture with a print service over it, which prints on Monday,
// 28 December 2026, at noon in Berlin, under the logo the case gives it and as its
// system configuration has it.
type printing struct {
	ticketFixture

	prints *service.PrintService
	config *service.SysConfigService
	logo   *model.Branding
}

var printedAt = time.Date(2026, time.December, 28, 11, 0, 0, 0, time.UTC)

func newPrinting(t *testing.T) printing {
	t.Helper()

	p := printing{
		ticketFixture: newTicketFixture(t), logo: &model.Branding{}, config: service.NewSysConfigService(newStubSettings()),
	}
	p.prints = p.over(p.tickets)

	// Everything in it was written two days before it is printed.
	p.tickets.WithClock(func() time.Time { return printedAt.Add(-(51*time.Hour + 30*time.Minute)) })

	return p
}

// over is the print service over another ticket service, for a case that has to come
// between the two.
func (p printing) over(tickets service.TicketService) *service.PrintService {
	return service.NewPrintService(tickets, service.MacroReferences{
		Catalog: p.catalog, Customers: p.customers, Queues: p.queues, Users: p.users, Addresses: p.addresses,
	}, p.config, func(context.Context) (model.Branding, error) { return *p.logo, nil },
		func(context.Context) string { return "Europe/Berlin" },
	).WithClock(func() time.Time { return printedAt })
}

// is changes an option of the installation it is printed in.
func (p printing) is(t *testing.T, option string, value any) {
	t.Helper()

	if _, err := p.config.Set(context.Background(), option, value); err != nil {
		t.Fatal(err)
	}
}

// between answers for the tickets it stands before where a case has it say something of
// its own.
type between struct {
	service.TicketService

	articles []*model.Article
	// reading is asked before a file is read, and fails names what cannot be.
	reading func()
	fails   string
}

var errBroken = errors.New("the database is gone")

func (b between) failing(what string) error {
	if b.fails == what {
		return errBroken
	}

	return nil
}

func (b between) Articles(ctx context.Context, caller *service.Principal, id uint) ([]*model.Article, error) {
	if b.articles != nil {
		return b.articles, nil
	}

	articles, err := b.TicketService.Articles(ctx, caller, id)

	return articles, errors.Join(err, b.failing("articles"))
}

func (b between) Attachments(ctx context.Context, caller *service.Principal, id uint) ([]*model.Attachment, error) {
	files, err := b.TicketService.Attachments(ctx, caller, id)

	return files, errors.Join(err, b.failing("files"))
}

func (b between) Attachment(ctx context.Context, caller *service.Principal, ticketID, id uint) (*model.Attachment, error) {
	if b.reading != nil {
		b.reading()
	}

	file, err := b.TicketService.Attachment(ctx, caller, ticketID, id)

	return file, errors.Join(err, b.failing("file"))
}

func (b between) AccountedMinutes(ctx context.Context, caller *service.Principal, id uint) (int, error) {
	minutes, err := b.TicketService.AccountedMinutes(ctx, caller, id)

	return minutes, errors.Join(err, b.failing("minutes"))
}

// read reads back what was printed.
func read(t *testing.T, printed []byte, err error) pdftest.File {
	t.Helper()

	if err != nil {
		t.Fatalf("print: %v", err)
	}

	return pdftest.Read(t, printed)
}

// expectPrinted holds what a print says to what it is to say, line by line.
func expectPrinted(t *testing.T, file pdftest.File, want ...string) {
	t.Helper()

	got := strings.Split(file.Text(), "\n")

	for i := range max(len(got), len(want)) {
		if i >= len(got) || i >= len(want) || got[i] != want[i] {
			t.Errorf("line %d differs in\n%q\nwhere it is to be\n%q", i+1, got, want)

			return
		}
	}
}

// aPicture is a picture of one colour, as a file of it.
func aPicture(t *testing.T, wide, high int, in color.Color) []byte {
	t.Helper()

	shown := image.NewRGBA(image.Rect(0, 0, wide, high))
	draw.Draw(shown, shown.Bounds(), image.NewUniform(in), image.Point{}, draw.Src)

	var out bytes.Buffer
	if err := png.Encode(&out, shown); err != nil {
		t.Fatal(err)
	}

	return out.Bytes()
}

// aTicketForLea is a ticket with everything a print has a place for, for a contact with
// an address of an organisation with one.
func (p printing) aTicketForLea(t *testing.T) *model.Ticket {
	t.Helper()

	ctx := context.Background()

	company, err := p.organisations.Save(ctx, &model.Organisation{
		Name: "Harbour Line", Number: "K-1042", Street: "Kaistrasse 7", PostalCode: "20457", City: "Hamburg",
		Country: "Deutschland", URL: "https://harbourline.example", Valid: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	lea, err := p.contacts.Save(ctx, &model.Contact{
		OrganisationID: &company.ID, OrganisationIDs: []uint{company.ID}, Title: "Dr.", FirstName: "Lea", LastName: "Hoffmann",
		Name: "Lea Hoffmann", Email: "lea@harbourline.example", Phone: "+49 40 5550-17", Mobile: "+49 170 5550123",
		Street: "Deichweg 3", PostalCode: "21129", City: "Hamburg", Valid: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	ticket, err := p.tickets.CreateTicket(ctx, p.agent, command.CreateTicketCommand{
		Title: ptr("Beamer flackert"), QueueID: &p.desk.ID, ContactID: &lea.ID,
		ArticleContent: command.ArticleContent{
			Channel: ptr("phone"), CustomerVisible: true, Subject: ptr("Anruf wegen des Beamers"),
			BodyHTML: ptr("<p>Im <strong>kleinen Raum</strong>.</p>"), Minutes: 75,
			Files: []command.AttachedFile{
				{Name: "Protokoll.txt", Type: "text/plain", Content: []byte("9:12")},
				{Name: "Plan.svg", Type: "image/svg+xml", Content: []byte(drawing)},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	until := time.Date(2026, time.December, 29, 8, 0, 0, 0, time.UTC)

	if _, err := p.tickets.UpdateTicket(ctx, p.agent, ticket.ID, command.UpdateTicketCommand{
		OwnerID: &p.agentUser.ID, ResponsibleID: &p.admin.User.ID, Locked: ptr(true),
		StateID: &p.states["pending-reminder"].ID, PendingUntil: &until,
	}); err != nil {
		t.Fatal(err)
	}

	return ticket
}

func TestAPrintedTicketSaysWhatItIsWhomItIsForAndWhatWasWritten(t *testing.T) {
	ctx := context.Background()
	p := newPrinting(t)
	ticket := p.aTicketForLea(t)

	german, err := p.prints.Ticket(ctx, p.agent, ticket.ID, "de")
	file := read(t, german, err)

	expectPrinted(t, file,
		"Beamer flackert",
		"Gedruckt von Agnes Agent am 28.12.2026 12:00",
		"Sperrstatus\tgesperrt\tErfasste Zeit\t1 Std. 15 Min.",
		"Bearbeiter\tAgnes Agent\tAlter\t2 Tg. 3 Std.",
		"Priorität\t3 normal\tErstellt am\t26.12.2026 08:30",
		"Team\tService Desk\tWartezeit\t29.12.2026 09:00",
		"Verantwortlicher\tAda Admin",
		"Status\twarten zur Erinnerung",
		"Typ\tUnklassifiziert",
		"Kundeninformation",
		"Organisation\tHarbour Line\tNummer\tK-1042",
		"Straße\tKaistrasse 7\tWebsite\thttps://harbourline.example",
		"Ort\t20457 Hamburg, Deutschland",
		"Kontakt\tDr. Lea Hoffmann\tTelefon\t+49 40 5550-17",
		"Straße\tDeichweg 3\tMobil\t+49 170 5550123",
		"Ort\t21129 Hamburg\tE-Mail\tlea@harbourline.example",
		"Artikel #1\tSichtbar im Kundenportal",
		"Kanal\tAnruf\tErstellt am\t26.12.2026 08:30",
		"Von\tAgnes Agent",
		"Betreff\tAnruf wegen des Beamers",
		"Anhänge\tProtokoll.txt, Plan.svg",
		"Im kleinen Raum.",
		"Ticket#2026122600000001",
		"Seite 1 von 1",
	)

	if file.Title != "Ticket#2026122600000001 – Beamer flackert" || file.Language != "de" || !file.Created.Equal(printedAt) {
		t.Errorf("it is called %q in %q, made %v", file.Title, file.Language, file.Created)
	}

	english, err := p.prints.Ticket(ctx, p.agent, ticket.ID, "en")

	expectPrinted(t, read(t, english, err),
		"Beamer flackert",
		"Printed by Agnes Agent on 2026-12-28 12:00",
		"Lock status\tlocked\tTime noted\t1 h 15 min",
		"Owner\tAgnes Agent\tAge\t2 d 3 h",
		"Priority\t3 normal\tCreated\t2026-12-26 08:30",
		"Team\tService Desk\tPending until\t2026-12-29 09:00",
		"Responsible\tAda Admin",
		"State\tpending reminder",
		"Type\tunclassified",
		"Customer information",
		"Organisation\tHarbour Line\tNumber\tK-1042",
		"Street\tKaistrasse 7\tWebsite\thttps://harbourline.example",
		"City\t20457 Hamburg, Deutschland",
		"Contact\tDr. Lea Hoffmann\tPhone\t+49 40 5550-17",
		"Street\tDeichweg 3\tMobile\t+49 170 5550123",
		"City\t21129 Hamburg\tEmail\tlea@harbourline.example",
		"Article #1\tVisible in the customer portal",
		"Channel\tphone call\tCreated\t2026-12-26 08:30",
		"From\tAgnes Agent",
		"Subject\tAnruf wegen des Beamers",
		"Attachments\tProtokoll.txt, Plan.svg",
		"Im kleinen Raum.",
		"Ticket#2026122600000001",
		"Page 1 of 1",
	)
}

func TestAPrintLeavesOutWhatThereIsNothingToSayOf(t *testing.T) {
	p := newPrinting(t)
	ticket := p.open(t, p.agent, p.desk, "Beamer flackert")

	printed, err := p.prints.Ticket(context.Background(), p.agent, ticket.ID, "en")

	expectPrinted(t, read(t, printed, err),
		"Beamer flackert",
		"Printed by Agnes Agent on 2026-12-28 12:00",
		"Lock status\tfree\tAge\t2 d 3 h",
		"Owner\tnobody\tCreated\t2026-12-26 08:30",
		"Priority\t3 normal",
		"Team\tService Desk",
		"State\tnew",
		"Type\tunclassified",
		"Article #1",
		"Channel\tnote\tCreated\t2026-12-26 08:30",
		"From\tAgnes Agent",
		"What happened, in the caller's words.",
		"Ticket#2026122600000001",
		"Page 1 of 1",
	)
}

// TestTheFactsOfAPrintStandUnderOneAnother compares where what is said of a ticket stands
// with where what is said of an article does, whose box is further in.
func TestTheFactsOfAPrintStandUnderOneAnother(t *testing.T) {
	p := newPrinting(t)

	printed, err := p.prints.Ticket(context.Background(), p.agent, p.aTicketForLea(t).ID, "en")
	page := read(t, printed, err).Pages[0]

	at := func(text string) float64 {
		found := slices.IndexFunc(page.Words, func(each pdftest.Words) bool { return each.Text == text })
		if found < 0 {
			t.Fatalf("the page says nowhere %q", text)
		}

		return page.Words[found].X
	}

	for _, column := range [][]string{
		{"Lock status", "Organisation"},
		{"Service Desk", "Harbour Line", "phone call", "Protokoll.txt, Plan.svg"},
		{"Time noted", "Number", "Phone"},
		{"1 h 15 min", "K-1042", "lea@harbourline.example"},
	} {
		for _, text := range column[1:] {
			if apart := at(text) - at(column[0]); max(apart, -apart) > 0.01 {
				t.Errorf("%q stands %v beside %q", text, apart, column[0])
			}
		}
	}

	// What is said of the article's second column is what the first says of the ticket's.
	if first, last := page.Words[slices.IndexFunc(page.Words, func(each pdftest.Words) bool { return each.Text == "Created" })].X, at("Age"); first != last {
		t.Errorf("the ticket's columns are %v apart", first-last)
	}
}

// Paper narrower than A4 has no room for two columns, whose words would break: what
// stands at the right of A4 stands under what is at its left there.
func TestTheFactsOfAPrintStandInOneColumnOnNarrowPaper(t *testing.T) {
	p := newPrinting(t)
	p.is(t, model.ConfigPDFPageSize, "A5")

	printed, err := p.prints.Ticket(context.Background(), p.agent, p.aTicketForLea(t).ID, "de")
	file := read(t, printed, err)

	expectPrinted(t, file,
		"Beamer flackert",
		"Gedruckt von Agnes Agent am 28.12.2026 12:00",
		"Sperrstatus\tgesperrt",
		"Bearbeiter\tAgnes Agent",
		"Priorität\t3 normal",
		"Team\tService Desk",
		"Verantwortlicher\tAda Admin",
		"Status\twarten zur Erinnerung",
		"Typ\tUnklassifiziert",
		"Erfasste Zeit\t1 Std. 15 Min.",
		"Alter\t2 Tg. 3 Std.",
		"Erstellt am\t26.12.2026 08:30",
		"Wartezeit\t29.12.2026 09:00",
		"Kundeninformation",
		"Organisation\tHarbour Line",
		"Straße\tKaistrasse 7",
		"Ort\t20457 Hamburg, Deutschland",
		"Nummer\tK-1042",
		"Website\thttps://harbourline.example",
		"Kontakt\tDr. Lea Hoffmann",
		"Straße\tDeichweg 3",
		"Ort\t21129 Hamburg",
		"Telefon\t+49 40 5550-17",
		"Mobil\t+49 170 5550123",
		"E-Mail\tlea@harbourline.example",
		"Ticket#2026122600000001",
		"Seite 1 von 2",
		"Artikel #1\tSichtbar im Kundenportal",
		"Kanal\tAnruf",
		"Erstellt am\t26.12.2026 08:30",
		"Von\tAgnes Agent",
		"Betreff\tAnruf wegen des Beamers",
		"Anhänge\tProtokoll.txt, Plan.svg",
		"Im kleinen Raum.",
		"Ticket#2026122600000001",
		"Seite 2 von 2",
	)

	// In the box as well, whose words begin further in.
	var stand []float64

	for _, page := range file.Pages {
		for _, words := range page.Words {
			if words.Text == "Service Desk" || words.Text == "Harbour Line" || words.Text == "Anruf" {
				stand = append(stand, words.X)
			}
		}
	}

	if len(stand) != 3 || slices.Max(stand)-slices.Min(stand) > 0.01 {
		t.Errorf("what is said stands at %v, want it under one another", stand)
	}
}

func TestAPrintSaysHowLongSomethingTook(t *testing.T) {
	ctx := context.Background()

	for _, each := range []struct {
		ago     time.Duration
		minutes int
		want    string
	}{
		{-time.Hour, 0, "Lock status\tfree\tAge\t0 min\n"},
		{59*time.Minute + 59*time.Second, 45, "\tTime noted\t45 min\nOwner\tnobody\tAge\t59 min\n"},
		{time.Hour, 60, "\tTime noted\t1 h\nOwner\tnobody\tAge\t1 h 0 min\n"},
		{24*time.Hour - time.Second, 0, "\tAge\t23 h 59 min\n"},
		{24 * time.Hour, 1440, "\tTime noted\t24 h\nOwner\tnobody\tAge\t1 d 0 h\n"},
		{1234*24*time.Hour + 5*time.Hour, 0, "\tAge\t1,234 d 5 h\n"},
	} {
		p := newPrinting(t)
		p.tickets.WithClock(func() time.Time { return printedAt.Add(-each.ago) })

		ticket, err := p.tickets.CreateTicket(ctx, p.agent, command.CreateTicketCommand{
			Title: ptr("Beamer flackert"), QueueID: &p.desk.ID, ArticleContent: command.ArticleContent{Body: ptr("It flickers."), Minutes: each.minutes},
		})
		if err != nil {
			t.Fatal(err)
		}

		printed, err := p.prints.Ticket(ctx, p.agent, ticket.ID, "en")
		if said := read(t, printed, err).Text(); !strings.Contains(said, each.want) {
			t.Errorf("a ticket opened %v ago with %d minutes says %q, and nowhere %q", each.ago, each.minutes, said, each.want)
		}
	}
}

func TestAPrintNamesTheCustomerToWhomeverMayNotReadCustomers(t *testing.T) {
	p := newPrinting(t)
	ticket := p.aTicketForLea(t)

	reader := *p.agent
	reader.Permissions = slices.DeleteFunc(slices.Clone(reader.Permissions), func(each string) bool {
		return each == model.PermCustomerRead
	})

	printed, err := p.prints.Ticket(context.Background(), &reader, ticket.ID, "en")

	_, said, _ := strings.Cut(read(t, printed, err).Text(), "Customer information\n")
	said, _, _ = strings.Cut(said, "Article #1")

	if want := "Organisation\tHarbour Line\nContact\tLea Hoffmann\n"; said != want {
		t.Errorf("it says %q of the customer, want %q", said, want)
	}
}

func TestAPrintReachesAsFarAsItsReader(t *testing.T) {
	ctx := context.Background()
	p := newPrinting(t)
	mine, other, hidden := p.open(t, p.agent, p.desk, "Mine"), p.open(t, p.agent, p.desk, "Another"), p.open(t, p.admin, p.hidden, "The board's")

	first := func(ticket *model.Ticket) uint {
		articles, err := p.repo.Articles(ctx, ticket.ID)
		if err != nil || len(articles) != 1 {
			t.Fatalf("%q holds %d articles, %v", ticket.Title, len(articles), err)
		}

		return articles[0].ID
	}

	for name, each := range map[string]struct {
		ticket, article uint
	}{
		"a ticket in a team out of reach":  {hidden.ID, 0},
		"an article of it":                 {hidden.ID, first(hidden)},
		"an article of it, as one of mine": {mine.ID, first(hidden)},
		"an article of another ticket":     {mine.ID, first(other)},
		"no ticket":                        {4711, 0},
		"no article":                       {mine.ID, 4711},
	} {
		printed, err := p.prints.Ticket(ctx, p.agent, each.ticket, "en")
		if each.article != 0 {
			printed, err = p.prints.TicketArticle(ctx, p.agent, each.ticket, each.article, "en")
		}

		if apperror.KindOf(err) != apperror.KindNotFound || printed != nil {
			t.Errorf("%s: %d bytes are printed, %v; want it not found", name, len(printed), err)
		}
	}

	printed, err := p.prints.Ticket(ctx, p.admin, hidden.ID, "en")
	if file := read(t, printed, err); !strings.HasPrefix(file.Text(), "The board's\n") {
		t.Errorf("whoever reaches the team is printed %q", file.Text())
	}
}

func TestAPrintOfAMergedTicketSaysWhereItWent(t *testing.T) {
	ctx := context.Background()
	p := newPrinting(t)
	ticket, into := p.open(t, p.agent, p.desk, "Beamer flackert"), p.open(t, p.admin, p.hidden, "The board's")

	if _, err := p.tickets.MergeTicket(ctx, p.admin, ticket.ID, command.MergeTicketCommand{IntoID: into.ID}); err != nil {
		t.Fatal(err)
	}

	for name, each := range map[string]struct {
		reader *service.Principal
		want   string
	}{
		"to whoever reaches it": {p.admin, "\tMerged into\tTicket#" + into.Number + "\n"},
		"to anybody else":       {p.agent, "\tMerged into\ta ticket you cannot open\n"},
	} {
		printed, err := p.prints.Ticket(ctx, each.reader, ticket.ID, "en")
		if file := read(t, printed, err); !strings.Contains(file.Text(), each.want) {
			t.Errorf("%s: it says %q, and nowhere %q", name, file.Text(), each.want)
		}
	}
}

// TestAPrintedArticleSaysHowItCameAndHowFarItWent reads what stands over the articles of
// every kind there is, but for whom an answer went to without the others knowing: what is
// printed is handed on.
func TestAPrintedArticleSaysHowItCameAndHowFarItWent(t *testing.T) {
	ctx := context.Background()
	p := newPrinting(t)
	ticket := p.aPicturedTicket(t)

	agent, erased, moment := p.agentUser.ID, uint(77), printedAt.Add(-time.Hour)
	answer := func(id uint, sending model.ArticleSending) *model.Article {
		sending.Bcc = "chef@example.com"

		return &model.Article{
			ID: id, Sender: model.SenderAgent, Channel: model.ChannelEmail, CustomerVisible: true, AuthorID: &agent,
			To: "lea@harbourline.example", Subject: "Re: Beamer", Body: "Answer.", Sending: &sending, CreatedAt: moment,
		}
	}

	printed, err := p.over(between{TicketService: p.tickets, articles: []*model.Article{
		{
			ID: 1, Sender: model.SenderCustomer, Channel: model.ChannelEmail, CustomerVisible: true, CreatedAt: moment, Subject: "Beamer",
			From: "Lea Hoffmann <lea@harbourline.example>", To: "desk@example.com", Cc: "tom@harbourline.example", Body: "Question.",
		},
		answer(2, model.ArticleSending{NextAttemptAt: &moment}),
		answer(3, model.ArticleSending{LastError: "550 no such mailbox"}),
		answer(4, model.ArticleSending{SentAt: &moment}),
		{ID: 5, Sender: model.SenderSystem, Channel: model.ChannelNote, CreatedAt: moment, Body: "Moved on."},
		{ID: 6, Sender: model.SenderAgent, Channel: model.ChannelPhone, AuthorID: &erased, CreatedAt: moment, Body: "Called."},
		{
			// The picture is a file of the first article, and none came with this one.
			ID: 7, Sender: model.SenderCustomer, Channel: model.ChannelWeb, CustomerVisible: true, CreatedAt: moment,
			BodyHTML: `<p>Thanks. <img src="cid:red@page" alt="red.png"></p>`,
		},
	}}).Ticket(ctx, p.agent, ticket.ID, "en")

	said := read(t, printed, err).Text()
	_, said, _ = strings.Cut(said, "Type\tunclassified\n")

	want := strings.Join([]string{
		"Article #1\tVisible in the customer portal",
		"Channel\temail\tCreated\t2026-12-28 11:00",
		"From\tLea Hoffmann <lea@harbourline.example>",
		"To\tdesk@example.com",
		"Cc\ttom@harbourline.example",
		"Subject\tBeamer",
		"Question.",
		"Article #2\tVisible in the customer portal",
		"Channel\temail\tCreated\t2026-12-28 11:00",
		"From\tAgnes Agent",
		"To\tlea@harbourline.example",
		"Sending\twaiting to go out",
		"Subject\tRe: Beamer",
		"Answer.",
		"Article #3\tVisible in the customer portal",
		"Channel\temail\tCreated\t2026-12-28 11:00",
		"From\tAgnes Agent",
		"To\tlea@harbourline.example",
		"Sending\tnot sent: 550 no such mailbox",
		"Subject\tRe: Beamer",
		"Answer.",
		"Article #4\tVisible in the customer portal",
		"Channel\temail\tCreated\t2026-12-28 11:00",
		"From\tAgnes Agent",
		"To\tlea@harbourline.example",
		"Subject\tRe: Beamer",
		"Answer.",
		"Article #5",
		"Channel\tnote\tCreated\t2026-12-28 11:00",
		"From\tthe system",
		"Moved on.",
		"Article #6",
		"Channel\tphone call\tCreated\t2026-12-28 11:00",
		"From\t#77",
		"Called.",
		"Article #7\tVisible in the customer portal",
		"Channel\tcustomer portal\tCreated\t2026-12-28 11:00",
		"Thanks. [red.png]",
	}, "\n")

	// What stands over the pages and under them is another case's.
	kept := slices.DeleteFunc(strings.Split(said, "\n"), func(line string) bool {
		return line == "Ticket#"+ticket.Number || strings.HasPrefix(line, "Page ")
	})
	if got := strings.Join(kept, "\n"); got != want {
		t.Errorf("it says\n%s\nwant\n%s", got, want)
	}
}

func TestAnArticleIsPrintedByItself(t *testing.T) {
	ctx := context.Background()
	p := newPrinting(t)
	ticket := p.aTicketForLea(t)

	article, err := p.tickets.AddArticle(ctx, p.agent, ticket.ID, command.AddArticleCommand{ArticleContent: command.ArticleContent{
		Channel: ptr("note"), Body: ptr("Der Stecker sitzt locker."),
		Files: []command.AttachedFile{{Name: "Foto.txt", Type: "text/plain", Content: []byte("1")}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	printed, err := p.prints.TicketArticle(ctx, p.agent, ticket.ID, article.ID, "de")
	file := read(t, printed, err)

	expectPrinted(t, file,
		"Beamer flackert",
		"Gedruckt von Agnes Agent am 28.12.2026 12:00",
		"Artikel #2",
		"Kanal\tNotiz\tErstellt am\t26.12.2026 08:30",
		"Von\tAgnes Agent",
		"Anhänge\tFoto.txt",
		"Der Stecker sitzt locker.",
		"Ticket#2026122600000001",
		"Seite 1 von 1",
	)

	if file.Title != "Ticket#2026122600000001 – Beamer flackert" {
		t.Errorf("it is called %q", file.Title)
	}
}
