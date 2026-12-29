package service_test

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// demoWorld is an installation as the migration leaves it - the built-in
// administrator, the shipped states, priorities, types and Service Desk - with
// the services the demo writes through, and the clock it runs at.
type demoWorld struct {
	demo      *service.DemoService
	tickets   *service.TicketApplicationService
	customers *service.CustomerApplicationService
	faq       *service.FAQApplicationService
	templates *service.ResponseTemplateApplicationService
	levels    *service.SLAApplicationService
	queues    *memory.QueueRepository
	admin     *service.Principal
	now       time.Time
}

func newDemoWorld(t *testing.T) demoWorld {
	t.Helper()

	ctx := context.Background()
	users := memory.NewUserRepository()
	roles := memory.NewRoleRepository(users)
	adminRole, _ := roles.GetByName(ctx, model.RoleSuperuser)
	agentRole, _ := roles.GetByName(ctx, model.RoleTicketAgentBase)

	// The account is made in the start that puts the demo in, a moment before it.
	now := time.Date(2026, 11, 21, 15, 0, 0, 0, time.UTC)

	admin, err := users.Save(ctx, &model.User{Name: "Administrator", Email: service.SystemUserEmail,
		RoleID: adminRole.ID, ReadUntil: now.Add(-time.Second)})
	if err != nil {
		t.Fatal(err)
	}

	states := memory.NewTicketStateRepository()

	for _, seed := range []model.TicketState{
		{Name: "new", Type: model.StateTypeNew, IsSystem: true},
		{Name: "open", Type: model.StateTypeOpen, IsSystem: true},
		{Name: "pending-reminder", Type: model.StateTypePendingReminder},
		{Name: "closed", Type: model.StateTypeClosed, IsSystem: true},
		{Name: "merged", Type: model.StateTypeMerged, IsSystem: true},
	} {
		seed.Valid = true
		_, _ = states.Save(ctx, &seed)
	}

	priorities := memory.NewTicketPriorityRepository()

	for level, name := range []string{"1-very-high", "2-high", model.PriorityNormal, "4-low", "5-very-low"} {
		_, _ = priorities.Save(ctx, &model.TicketPriority{Name: name, Level: level + 1, Valid: true,
			IsSystem: name == model.PriorityNormal})
	}

	types := memory.NewTicketTypeRepository()

	for _, name := range []string{model.TypeUnclassified, "incident", "service-request"} {
		_, _ = types.Save(ctx, &model.TicketType{Name: name, Valid: true, IsSystem: name == model.TypeUnclassified})
	}

	queues := memory.NewQueueRepository()
	_, _ = queues.Save(ctx, &model.Queue{Name: "Service Desk", Valid: true, FollowUp: model.FollowUpReopen,
		Access: []model.QueueAccess{{RoleID: agentRole.ID, Level: model.AccessWrite}}})

	levels, calendars := memory.NewServiceLevelRepository(), memory.NewCalendarRepository()
	catalog := service.TicketCatalogRepositories{States: states, Priorities: priorities, Types: types,
		UnlockTypes: memory.NewUnlockStateTypeRepository()}
	customerRepos := service.TicketCustomerRepositories{Contacts: memory.NewContactRepository(),
		Organisations: memory.NewOrganisationRepository()}
	tickets := service.NewTicketApplicationService(memory.NewTicketRepository(), queues, catalog, customerRepos,
		users, roles, func(context.Context) string { return "Europe/Berlin" }).
		WithServiceLevels(levels, calendars, func(context.Context) string { return "" })
	templateRepo := memory.NewResponseTemplateRepository()
	faqRepo := memory.NewFAQRepository()
	fields := memory.NewDynamicFieldRepository()

	_, _ = fields.Save(ctx, &model.DynamicField{Name: "Type", Label: "Type", Object: model.FieldOnOrganisation,
		Type: model.DynamicMultiselect, Valid: true,
		Options: []model.FieldOption{{Key: "customer", Label: "customer"},
			{Key: "supplier-partner-external", Label: "supplier/partner (external)"}}})

	w := demoWorld{
		tickets: tickets,
		customers: service.NewCustomerApplicationService(customerRepos.Organisations, customerRepos.Contacts).
			WithDynamicFields(fields),
		faq: service.NewFAQApplicationService(faqRepo.Categories(), faqRepo.Articles(), users),
		templates: service.NewResponseTemplateApplicationService(templateRepo, tickets, service.MacroReferences{
			Catalog: catalog, Customers: customerRepos, Queues: queues, Users: users,
		}),
		levels: service.NewSLAApplicationService(levels, calendars),
		queues: queues,
		admin:  &service.Principal{User: admin, Role: adminRole, Permissions: model.AdminPermissions()},
		now:    now,
	}

	w.demo = service.NewDemoService(users, service.NewAuthService(users, roles), tickets, catalog,
		service.NewQueueApplicationService(queues, roles, levels).WithTemplates(templateRepo), w.levels,
		w.customers, w.faq, w.templates).WithClock(func() time.Time { return w.now })

	return w
}

// The demo fills an empty installation in the language asked for, through the
// services anybody works through: customers and their contacts, tickets opened
// over the last days with what was said in them and the time it took, a service
// level the Service Desk starts its tickets with - which the ticket nobody has
// answered yet has already missed - a knowledge base and text modules.
func TestTheDemoFillsAnEmptyInstallationInTheLanguageAsked(t *testing.T) {
	ctx := context.Background()
	w := newDemoWorld(t)

	summary, err := w.demo.Seed(ctx, "de")
	if err != nil {
		t.Fatalf("seeding the demo: %v", err)
	}

	if summary.Skipped != "" || summary.Organisations != 3 || summary.Contacts != 6 || summary.Tickets != 9 ||
		summary.Articles < 15 || summary.FAQArticles != 4 || summary.Templates != 2 {
		t.Fatalf("the demo added %+v", summary)
	}

	listed, total, err := w.tickets.ListTickets(ctx, w.admin, service.TicketListFilter{Limit: 50})
	if err != nil || total != 9 {
		t.Fatalf("the administrator lists %d tickets (%v), want the demo's nine", total, err)
	}

	byTitle := map[string]*model.Ticket{}

	for _, ticket := range listed {
		byTitle[ticket.Title] = ticket

		if ticket.CreatedAt.After(w.now) {
			t.Errorf("%q was opened at %v, after the demo ran at %v", ticket.Title, ticket.CreatedAt, w.now)
		}

		if ticket.OwnerID != nil && (ticket.ResponsibleID == nil || *ticket.ResponsibleID != *ticket.OwnerID) {
			t.Errorf("%q has the owner %d and %v responsible; want its owner, as whoever takes a ticket on is",
				ticket.Title, *ticket.OwnerID, ticket.ResponsibleID)
		}

		if ticket.ContactID == nil || ticket.OrganisationID == nil {
			t.Errorf("%q is for nobody: contact %v, organisation %v", ticket.Title, ticket.ContactID,
				ticket.OrganisationID)
		}
	}

	printer := byTitle["Der Drucker im zweiten Stock druckt leere Seiten"]
	if printer == nil {
		t.Fatalf("no ticket carries the printer's German title among %v", byTitle)
	}

	if want := w.now.Add(-28 * time.Hour); !printer.CreatedAt.Equal(want) || printer.FirstResponseAt == nil {
		t.Errorf("the printer's ticket was opened at %v and answered at %v, want opened at %v and answered",
			printer.CreatedAt, printer.FirstResponseAt, want)
	}

	if minutes, err := w.tickets.AccountedMinutes(ctx, w.admin, printer.ID); err != nil || minutes != 30 {
		t.Errorf("the printer's ticket carries %d minutes (%v), want the 5, 10 and 15 noted on it", minutes, err)
	}

	certificate := byTitle["Das Kundenportal warnt vor einem abgelaufenen Zertifikat"]
	if certificate == nil || certificate.FirstResponseDue == nil || !certificate.Escalated(w.now) || !certificate.Locked {
		t.Fatalf("the certificate's ticket, opened six hours ago, locked and not answered, is not overdue or not locked: %+v",
			certificate)
	}

	if marks, err := w.tickets.Marks(ctx, w.admin, certificate); err != nil || !marks[certificate.ID].Watching {
		t.Errorf("the administrator does not watch the most urgent ticket (%v)", err)
	}

	waiting := byTitle["Zugriff auf die Freigabe der Buchhaltung"]
	if waiting == nil || waiting.PendingUntil == nil || !waiting.PendingUntil.After(w.now) {
		t.Errorf("the ticket about the share does not wait for a moment still to come: %+v", waiting)
	}

	if closed := byTitle["Der zweite Bildschirm flackert"]; closed == nil || closed.ClosedAt == nil ||
		!closed.ClosedAt.Equal(w.now.Add(-118*time.Hour)) {
		t.Errorf("the monitor's ticket was not closed when its answer was written: %+v", closed)
	}

	desk, _ := w.queues.GetAll(ctx)
	if desk[0].ServiceLevelID == nil {
		t.Error("the Service Desk starts its tickets with no service level")
	}

	articles, _, err := w.faq.List(ctx, w.admin, service.FAQListFilter{})
	if err != nil || len(articles) != 4 {
		t.Fatalf("the knowledge base holds %d articles (%v), want the demo's four", len(articles), err)
	}

	for _, article := range articles {
		if article.Language != "de" {
			t.Errorf("the article %q is marked as written in %q", article.Title, article.Language)
		}
	}

	filed, err := w.faq.Categories(ctx)
	if err != nil {
		t.Fatalf("reading the demo's categories: %v", err)
	}

	for _, category := range filed {
		if category.Icon == (model.Icon{}) {
			t.Errorf("the category %q has no icon, beside one that ships with one", category.Name)
		}
	}

	if templates, err := w.templates.List(ctx); err != nil || len(templates) != 2 ||
		templates[0].Name != "Eingang bestätigen" && templates[1].Name != "Eingang bestätigen" {
		t.Errorf("the templates are %v (%v), want the demo's two in German", templates, err)
	}
}

// Two customers write as the demo is put in, so that a new installation holds
// something nobody has read yet: an answer to the ticket that waited for it,
// which is open again and its owner's to read, and a ticket of its own, normal
// and unclassified as every message starts one. Everything else in the demo
// counts as read - the administrator wrote it.
func TestTheDemoHoldsWhatNobodyHasReadYet(t *testing.T) {
	ctx := context.Background()
	w := newDemoWorld(t)

	if _, err := w.demo.Seed(ctx, "en"); err != nil {
		t.Fatalf("seeding the demo: %v", err)
	}

	unread, total, err := w.tickets.ListTickets(ctx, w.admin,
		service.TicketListFilter{Unread: true, Limit: 50, Sort: repository.TicketSort{By: repository.SortByCreated}})
	if err != nil || total != 2 {
		t.Fatalf("%d tickets of the demo hold something unread (%v), want two", total, err)
	}

	answered, opened := unread[1], unread[0]

	if answered.Title != "The VPN connection drops every few minutes" || answered.OwnerID == nil ||
		answered.PendingUntil != nil {
		t.Errorf("the answered ticket is %+v, want the one that waited for the new router, open again", answered)
	}

	if opened.Title != "The drawings open as read-only" || opened.OwnerID != nil || !opened.CreatedAt.Equal(w.now) {
		t.Errorf("the ticket a customer opened by mail is %+v, want the drawings', nobody's yet", opened)
	}

	for _, ticket := range unread {
		articles, err := w.tickets.Articles(ctx, w.admin, ticket.ID)
		if err != nil {
			t.Fatal(err)
		}

		last := articles[len(articles)-1]
		if last.Sender != model.SenderCustomer || last.Channel != model.ChannelEmail || last.From == "" ||
			!last.CreatedAt.Equal(w.now) {
			t.Errorf("the newest article of %q is %+v, want the customer's message by mail", ticket.Title, last)
		}
	}
}

// The demo's customers say where they are, what they are and how they are reached, so that
// their lists and their pages are filled - and nothing of it leads to anybody: a telephone
// number is one of those kept for films, which no telephone answers.
func TestTheDemosCustomersSayWhereTheyAreAndNobodyAnswersThere(t *testing.T) {
	ctx := context.Background()
	w := newDemoWorld(t)

	if _, err := w.demo.Seed(ctx, "de"); err != nil {
		t.Fatalf("seeding the demo: %v", err)
	}

	organisations, _, err := w.customers.ListOrganisations(ctx, service.CustomerListFilter{Limit: 50})
	if err != nil || len(organisations) != 3 {
		t.Fatalf("the demo's organisations are %d (%v), want three", len(organisations), err)
	}

	for _, o := range organisations {
		fields, err := w.customers.OrganisationFields(ctx, o)
		if err != nil {
			t.Fatal(err)
		}

		if o.Street == "" || o.PostalCode == "" || o.City == "" || o.Country != "Deutschland" || len(o.Domains) != 1 ||
			!slices.Contains(fields["Type"], "customer") {
			t.Errorf("%s is at %q, %q, %q, %q with the domains %v and is %v", o.Name, o.Street, o.PostalCode, o.City,
				o.Country, o.Domains, fields["Type"])
		}
	}

	contacts, _, err := w.customers.ListContacts(ctx, service.CustomerListFilter{Limit: 50})
	if err != nil || len(contacts) != 6 {
		t.Fatalf("the demo's contacts are %d (%v), want six", len(contacts), err)
	}

	kept := regexp.MustCompile(`^\+49 (30 23125 |40 66969 |89 99998 )\d{3}$`)
	mobile := regexp.MustCompile(`^(\+49 171 39200 \d{2})?$`)

	for _, contact := range contacts {
		if !kept.MatchString(contact.Phone) || !mobile.MatchString(contact.Mobile) {
			t.Errorf("%s is called at %q and %q, which are not numbers kept for films", contact.Name, contact.Phone, contact.Mobile)
		}
	}
}

// The demo's text modules are signed by whoever sends one. They ended with the
// ticket's owner, who is nobody on a ticket just opened - the one a receipt is
// written for - so the greeting stood over a dash; and on a colleague's ticket
// the answer went out under the colleague's name.
func TestTheDemosTextModulesAreSignedByWhoeverSendsOne(t *testing.T) {
	ctx := context.Background()
	w := newDemoWorld(t)

	if _, err := w.demo.Seed(ctx, "en"); err != nil {
		t.Fatalf("seeding the demo: %v", err)
	}

	listed, _, err := w.tickets.ListTickets(ctx, w.admin, service.TicketListFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}

	unowned := 0

	for _, ticket := range listed {
		if ticket.OwnerID != nil {
			continue
		}

		unowned++

		offered, err := w.templates.ForTicket(ctx, w.admin, ticket.ID)
		if err != nil || len(offered) != 2 {
			t.Fatalf("%q is offered %d text modules (%v), want the demo's two", ticket.Title, len(offered), err)
		}

		for _, module := range offered {
			if !strings.HasSuffix(strings.TrimSpace(module.Body), "Kind regards\nAdministrator") {
				t.Errorf("%q in the ticket %q is not signed by the administrator sending it:\n%s",
					module.Name, ticket.Title, module.Body)
			}
		}
	}

	if unowned == 0 {
		t.Fatal("every ticket of the demo has an owner, so nothing here was asked of one without")
	}
}

// A second seed, or one into an installation somebody has started working in,
// adds nothing: demo tickets among real ones could never be told apart again.
func TestTheDemoLeavesAnInstallationWithTicketsAlone(t *testing.T) {
	ctx := context.Background()
	w := newDemoWorld(t)

	if _, err := w.demo.Seed(ctx, "en"); err != nil {
		t.Fatalf("seeding the demo: %v", err)
	}

	again, err := w.demo.Seed(ctx, "en")
	if err != nil || again.Skipped == "" || again.Tickets != 0 {
		t.Errorf("a second seed answered %+v (%v), want it skipped", again, err)
	}

	if levels, _ := w.levels.List(ctx); len(levels) != 1 {
		t.Errorf("after a second seed there are %d service levels, want the first seed's one", len(levels))
	}
}
