package service_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/webpush"
)

// notifying is the ticket fixture with the notifications wired in as main wires
// them, a second agent who works the desk and reads German, and the built-in
// administrator.
type notifying struct {
	ticketFixture
	notifications *service.NotificationService
	definitions   *service.NotificationDefinitionApplicationService
	bob           *model.User
	builtIn       *model.User
	clock         *time.Time
	zone          *string
	sent          *memory.NotificationRepository
}

func newNotifying(t *testing.T) notifying {
	t.Helper()

	ctx := context.Background()
	f := newTicketFixture(t)

	agentRole, _ := f.roles.GetByName(ctx, model.RoleTicketAgentBase)
	adminRole, _ := f.roles.GetByName(ctx, model.RoleSuperuser)

	bob, err := f.users.Save(ctx, &model.User{
		Name: "Bob Agent", Email: "bob@example.com", RoleID: agentRole.ID, Language: model.LanguageGerman,
	})
	if err != nil {
		t.Fatal(err)
	}

	builtIn, err := f.users.Save(ctx, &model.User{
		Name: "Administrator", Email: "admin@local", RoleID: adminRole.ID, IsSystem: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	clock, zone := time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC), "Europe/Berlin"
	definitions := memory.NewNotificationDefinitionRepository()
	refs := service.MacroReferences{Catalog: f.catalog, Customers: f.customers, Queues: f.queues, Users: f.users}
	sent := memory.NewNotificationRepository()
	notifications := service.NewNotificationService(service.NotificationSources{
		Definitions: definitions, Sent: sent, Tickets: f.repo, Roles: f.roles, Refs: refs,
	}, func(context.Context) string { return zone }).WithClock(func() time.Time { return clock })

	f.tickets.WithNotifications(func(ctx context.Context, ticketID uint, events []model.TicketEvent, by uint,
		article *model.Article,
	) {
		if err := notifications.OnTicketEvents(ctx, ticketID, events, by, article); err != nil {
			t.Errorf("notifying about ticket %d: %v", ticketID, err)
		}
	})

	return notifying{
		ticketFixture: f, notifications: notifications,
		definitions: service.NewNotificationDefinitionApplicationService(definitions, refs),
		bob:         bob, builtIn: builtIn, clock: &clock, zone: &zone, sent: sent,
	}
}

// define sets a notification up that tells the recipients named on the events
// named, and fails the case if it cannot.
func (n notifying) define(t *testing.T, cmd command.NotificationDefinitionCommand) {
	t.Helper()

	if cmd.Messages == nil {
		cmd.Messages = &[]command.NotificationMessageCommand{{Language: "en", Subject: *cmd.Name, Body: *cmd.Name}}
	}

	if _, err := n.definitions.Create(context.Background(), cmd); err != nil {
		t.Fatalf("set up the notification %s: %v", *cmd.Name, err)
	}
}

// told is who was told what, as "name: subject", in the order sent.
func (n notifying) told(t *testing.T) []string {
	t.Helper()

	var told []string

	for _, user := range []*model.User{n.agentUser, n.bob, n.admin.User, n.builtIn, n.customer} {
		mine, _, err := n.notifications.Mine(context.Background(), &service.Principal{User: user}, 0)
		if err != nil {
			t.Fatal(err)
		}

		for _, notification := range slices.Backward(mine) {
			told = append(told, user.Name+": "+notification.Subject)
		}
	}

	return told
}

// A ticket opened in a queue tells the agents whose role works in it, each in
// their language and with the ticket's placeholders filled in their words - a
// shipped state as the screen names it, a placeholder naming nothing as a
// dash. Not the agent who opened it, not the built-in administrator, and not an
// account that cannot read the ticket.
func TestAnOpenedTicketTellsTheAgentsWhoWorkItsQueue(t *testing.T) {
	n := newNotifying(t)

	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Opened"), Events: &[]string{"TicketCreate"}, Recipients: &[]string{"AgentWritePermissions"},
		Messages: &[]command.NotificationMessageCommand{
			{Language: "en", Subject: "New: <QBD_TICKET_Title>",
				Body: "In <QBD_TICKET_Queue>, <qbd_ticket_state>, <QBD_TICKET_Nonsense>"},
			{Language: "de", Subject: "Neu: <QBD_TICKET_Title>", Body: "&lt;QBD_TICKET_State&gt;"},
		},
	})

	n.open(t, n.agent, n.desk, "Printer")

	if told := n.told(t); !slices.Equal(told, []string{"Bob Agent: Neu: Printer", "Ada Admin: New: Printer"}) {
		t.Fatalf("opening a ticket told %v; want the two others who work the desk", told)
	}

	bob, _, _ := n.notifications.Mine(context.Background(), &service.Principal{User: n.bob}, 0)
	ada, _, _ := n.notifications.Mine(context.Background(), n.admin, 0)

	if bob[0].Body != "neu" || ada[0].Body != "In Service Desk, new, -" {
		t.Errorf("the notifications read %q and %q", bob[0].Body, ada[0].Body)
	}
}

// A notification about a ticket it is not set up for tells nobody - another
// event, a ticket its filter does not take, a notification retired - and one
// sent once a day tells each recipient about a ticket once that day, and again
// the next.
func TestANotificationTellsOnlyWhatItIsSetUpFor(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	printer := n.open(t, n.agent, n.desk, "Printer")
	writers := &[]string{"AgentWritePermissions"}
	titled := &[]string{"TicketTitleUpdate"}

	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Daily"), Events: titled, Recipients: writers,
		OncePerDay: ptr(true)})
	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Finance"), Events: titled, Recipients: writers,
		Filter: queueCommand(n.readOnly.ID)})
	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Retired"), Events: titled, Recipients: writers,
		Valid: ptr(false)})
	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Priority"), Events: &[]string{"TicketPriorityUpdate"},
		Recipients: writers})

	retitle := func(title string) {
		if _, err := n.tickets.UpdateTicket(ctx, n.agent, printer.ID, command.UpdateTicketCommand{Title: ptr(title)}); err != nil {
			t.Fatal(err)
		}
	}

	retitle("Printer jams")
	retitle("Printer jams again")

	if told := n.told(t); !slices.Equal(told, []string{"Bob Agent: Daily", "Ada Admin: Daily"}) {
		t.Fatalf("two new titles told %v; want the daily notification once to each", told)
	}

	*n.clock = n.clock.Add(24 * time.Hour)
	retitle("Printer jams for days")

	if told := n.told(t); len(told) != 4 {
		t.Errorf("a new title the next day left the told as %v; want the daily notification again", told)
	}
}

// A daily notification told late on the evening before a day without a midnight
// is told again on that day: in Santiago the clocks go forward over the Sunday's,
// and half past eleven on the Saturday is still the Saturday.
func TestADailyNotificationComesAgainOnADayWithoutAMidnight(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	printer := n.open(t, n.agent, n.desk, "Printer")

	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Daily"), Events: &[]string{"TicketTitleUpdate"},
		Recipients: &[]string{"AgentWritePermissions"}, OncePerDay: ptr(true)})

	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}

	*n.zone = santiago.String()

	for i, at := range []time.Time{
		time.Date(2026, time.September, 5, 23, 30, 0, 0, santiago),
		time.Date(2026, time.September, 6, 8, 0, 0, 0, santiago),
	} {
		*n.clock = at

		if _, err := n.tickets.UpdateTicket(ctx, n.agent, printer.ID,
			command.UpdateTicketCommand{Title: ptr(at.String())}); err != nil {
			t.Fatal(err)
		}

		if told := n.told(t); len(told) != 2*(i+1) {
			t.Errorf("by %v %d were told; want both agents once on each of the days so far", at, len(told))
		}
	}
}

// The owner, the responsible agent, those watching the ticket and those who
// chose its queue are each told by the notification that names them - a
// watcher who cannot read the ticket is not.
func TestANotificationTellsWhomItNamesAroundTheTicket(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	printer := n.open(t, n.admin, n.desk, "Printer")

	if _, err := n.tickets.UpdateTicket(ctx, n.admin, printer.ID, command.UpdateTicketCommand{
		OwnerID: &n.bob.ID, ResponsibleID: &n.agentUser.ID,
	}); err != nil {
		t.Fatal(err)
	}

	for _, watcher := range []uint{n.bob.ID, n.customer.ID} {
		if err := n.repo.SetWatching(ctx, printer.ID, watcher, true); err != nil {
			t.Fatal(err)
		}
	}

	n.queues.Follow(n.desk.ID, n.agentUser.ID)

	for name, recipient := range map[string]string{
		"Owner": "AgentOwner", "Responsible": "AgentResponsible", "Watcher": "AgentWatcher", "Queue": "AgentMyQueues",
	} {
		n.define(t, command.NotificationDefinitionCommand{
			Name: ptr(name), Events: &[]string{"ArticleCreate"}, Recipients: &[]string{recipient},
		})
	}

	if _, err := n.tickets.AddArticle(ctx, n.admin, printer.ID, command.AddArticleCommand{
		Body: ptr("Toner ordered."),
	}); err != nil {
		t.Fatal(err)
	}

	told := n.told(t)
	slices.Sort(told)

	want := []string{"Agnes Agent: Queue", "Agnes Agent: Responsible", "Bob Agent: Owner", "Bob Agent: Watcher"}
	if !slices.Equal(told, want) {
		t.Errorf("an answer told %v, want %v", told, want)
	}
}

// An account taken out of use is told nothing, whatever a notification names it
// as - deactivated, or locked to the end of a day still to come - and is told
// again once its lock has ended: what an account is told is pushed to the
// browsers it subscribed, which are the devices of somebody who has left.
func TestAnAccountOutOfUseIsToldNothing(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	printer := n.open(t, n.admin, n.desk, "Printer")

	if _, err := n.tickets.UpdateTicket(ctx, n.admin, printer.ID, command.UpdateTicketCommand{
		OwnerID: &n.bob.ID,
	}); err != nil {
		t.Fatal(err)
	}

	if err := n.repo.SetWatching(ctx, printer.ID, n.agentUser.ID, true); err != nil {
		t.Fatal(err)
	}

	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Answered"), Events: &[]string{"ArticleCreate"},
		Recipients: &[]string{"AgentOwner", "AgentWatcher", "AgentWritePermissions"},
	})

	since, until := n.clock.Add(-time.Hour), n.clock.Add(24*time.Hour)

	for _, out := range []*model.User{
		{ID: n.bob.ID, DeactivatedAt: &since},
		{ID: n.agentUser.ID, DeactivatedAt: &since, LockedUntil: &until},
	} {
		if err := n.users.SetAccess(ctx, out); err != nil {
			t.Fatal(err)
		}
	}

	answer := func() {
		t.Helper()

		if _, err := n.tickets.AddArticle(ctx, n.admin, printer.ID, command.AddArticleCommand{
			Body: ptr("Toner ordered."),
		}); err != nil {
			t.Fatal(err)
		}
	}

	answer()

	if told := n.told(t); len(told) != 0 {
		t.Fatalf("an answer told %v while both agents around the ticket were out of use; want nobody", told)
	}

	*n.clock = until
	answer()

	if told := n.told(t); !slices.Equal(told, []string{"Agnes Agent: Answered"}) {
		t.Errorf("an answer once Agnes's lock had ended told %v; want her alone, Bob still deactivated", told)
	}
}

// What the application changes is news too: a job's step tells the agents
// around the ticket, none of them left out as the one who made the change.
func TestAChangeTheApplicationMakesIsSentToo(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	printer := n.open(t, n.admin, n.desk, "Printer")

	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Raised"), Events: &[]string{"TicketPriorityUpdate"}, Recipients: &[]string{"AgentWritePermissions"},
	})

	macros, jobs := memory.NewMacroRepository(), memory.NewJobRepository()
	automation := service.NewAutomationService(service.AutomationRepositories{
		Jobs: jobs, Macros: macros, Plans: memory.NewExecPlanRepository(), Runs: memory.NewJobRunRepository(),
	}, n.repo, n.tickets, func(context.Context) string { return "Europe/Berlin" })

	raise, _ := macros.Save(ctx, &model.Macro{Name: "Raise", Valid: true, Actions: []model.MacroAction{
		{Type: model.ActionPrioritySet, Parameters: map[string]string{"priorityId": idText(n.priority["high"].ID)}},
	}})
	job, _ := jobs.Save(ctx, &model.Job{Name: "Raise the desk", Valid: true,
		Filter: queuesIn(n.desk.ID), MacroIDs: []uint{raise.ID}})

	if _, err := automation.Run(ctx, job.ID, model.RunManual); err != nil {
		t.Fatal(err)
	}

	told := n.told(t)
	slices.Sort(told)

	if want := []string{"Ada Admin: Raised", "Agnes Agent: Raised", "Bob Agent: Raised"}; !slices.Equal(told, want) {
		t.Errorf("a job raising %s told %v, want %v", printer.Title, told, want)
	}
}

// An agent reads what they were told and marks it read, one or all at once;
// somebody else's notification is not found rather than refused.
func TestAnAgentReadsWhatTheyWereTold(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)

	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Opened"), Events: &[]string{"TicketCreate"}, Recipients: &[]string{"AgentWritePermissions"},
	})

	n.open(t, n.agent, n.desk, "Printer")
	n.open(t, n.agent, n.desk, "Scanner")

	bob := &service.Principal{User: n.bob}

	mine, unread, err := n.notifications.Mine(ctx, bob, 0)
	if err != nil || len(mine) != 2 || unread != 2 {
		t.Fatalf("Bob reads %d notifications, %d unread, %v; want two of each", len(mine), unread, err)
	}

	latest, unread, err := n.notifications.Mine(ctx, bob, 1)
	if err != nil || len(latest) != 1 || latest[0].ID != mine[0].ID || unread != 2 {
		t.Errorf("asked for one, Bob reads %+v and %d unread, %v; want the latest of the two unread", latest, unread, err)
	}

	if _, _, err := n.notifications.Mine(ctx, bob, model.MaxNotificationsListed+1); errorCode(err) != "pageSizeTooLarge" {
		t.Errorf("asked for more than are listed at once, Bob was answered %v", err)
	}

	if err := n.notifications.MarkRead(ctx, bob, mine[0].ID); err != nil {
		t.Fatal(err)
	}

	if _, unread, _ = n.notifications.Mine(ctx, bob, 0); unread != 1 {
		t.Errorf("one marked read leaves %d unread", unread)
	}

	adas, _, _ := n.notifications.Mine(ctx, n.admin, 0)
	if err := n.notifications.MarkRead(ctx, bob, adas[0].ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("Bob marking Ada's notification read was answered %v; want not found", err)
	}

	if err := n.notifications.MarkAllRead(ctx, bob); err != nil {
		t.Fatal(err)
	}

	if _, unread, _ = n.notifications.Mine(ctx, bob, 0); unread != 0 {
		t.Errorf("all marked read leaves %d unread", unread)
	}

	if _, unread, _ = n.notifications.Mine(ctx, n.admin, 0); unread != 2 || !strings.HasPrefix(n.admin.User.Name, "Ada") {
		t.Errorf("Bob marking his own read left Ada %d unread", unread)
	}
}

// fakePusher keeps what it is given to push, and fails where it is told to.
type fakePusher struct {
	pushed map[uint][]webpush.Message
	fail   error
}

func (f *fakePusher) Push(_ context.Context, userID uint, messages ...webpush.Message) error {
	f.pushed[userID] = append(f.pushed[userID], messages...)

	return f.fail
}

// What an agent is told is pushed to them once, as a message of its own with the
// notification's words, when it was sent, and a tag the service worker asks
// about; a push that fails is said and not tried again a minute later.
func TestWhatAnAgentIsToldIsPushedOnce(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	pusher := &fakePusher{pushed: map[uint][]webpush.Message{}}
	n.notifications.WithPush(pusher)

	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Opened"), Events: &[]string{"TicketCreate"}, Recipients: &[]string{"AgentWritePermissions"},
		Messages: &[]command.NotificationMessageCommand{
			{Language: "en", Subject: "New: <QBD_TICKET_Title>", Body: "Opened."},
		},
	})

	n.open(t, n.agent, n.desk, "Printer")

	if sent, err := n.notifications.SendUnsent(ctx); sent != 2 || err != nil {
		t.Fatalf("sending sent %d, %v; want the two told", sent, err)
	}

	mine, _, _ := n.notifications.Mine(ctx, &service.Principal{User: n.bob}, 0)
	id := strconv.FormatUint(uint64(mine[0].ID), 10)
	want := webpush.Message{Title: "New: Printer", Body: "Opened.", Tag: "qubitdesk-notification-" + id,
		At: n.clock.Format(time.RFC3339), About: id}

	if got := pusher.pushed[n.bob.ID]; len(got) != 1 || got[0] != want {
		t.Errorf("Bob was pushed %+v, want %+v", got, want)
	}

	if sent, _ := n.notifications.SendUnsent(ctx); sent != 0 || len(pusher.pushed[n.bob.ID]) != 1 {
		t.Errorf("sending again sent %d and pushed Bob %d", sent, len(pusher.pushed[n.bob.ID]))
	}

	pusher.fail = errors.New("the push service is down")
	n.open(t, n.agent, n.desk, "Scanner")

	if sent, err := n.notifications.SendUnsent(ctx); sent != 2 || err == nil {
		t.Errorf("sending through a push service that is down answered %d, %v; want both sent and the failure said",
			sent, err)
	}

	if sent, _ := n.notifications.SendUnsent(ctx); sent != 0 {
		t.Errorf("a push that failed was tried again: %d sent", sent)
	}
}

// An agent switches off a notification that lets them and is no longer told by
// it; one that does not let them is refused, and goes on reaching them.
func TestAnAgentSwitchesOffWhatLetsThem(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	writers := &[]string{"AgentWritePermissions"}
	opened := &[]string{"TicketCreate"}

	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Optional"), Events: opened, Recipients: writers,
		Optional: ptr(true)})
	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Mandatory"), Events: opened, Recipients: writers})

	bob := &service.Principal{User: n.bob, Role: n.agent.Role, Permissions: n.agent.Permissions}

	choices, err := n.notifications.Choices(ctx, bob)
	if err != nil || len(choices.Optional) != 1 || choices.Optional[0].Name != "Optional" {
		t.Fatalf("Bob may switch off %+v, %v; want the optional notification alone", choices.Optional, err)
	}

	if err := n.notifications.Choose(ctx, bob,
		service.NotificationChosen{SwitchedOff: []uint{choices.Optional[0].ID}}); err != nil {
		t.Fatal(err)
	}

	all, _ := n.definitions.List(ctx)
	mandatory := all[0].ID

	err = n.notifications.Choose(ctx, bob, service.NotificationChosen{SwitchedOff: []uint{mandatory}})
	if detail, ok := apperror.Detail(err); !ok || strings.Join(detail.Fields, ",") != "switchedOff" {
		t.Errorf("switching off a notification that does not let him was answered %v", err)
	}

	n.open(t, n.agent, n.desk, "Printer")

	told := n.told(t)
	slices.Sort(told)

	if want := []string{"Ada Admin: Mandatory", "Ada Admin: Optional", "Bob Agent: Mandatory"}; !slices.Equal(told, want) {
		t.Errorf("opening a ticket told %v, want %v", told, want)
	}
}

// An agent follows the queues they reach, and a notification sent to those who
// chose a ticket's queue reaches them for those; a queue they do not reach is
// refused.
func TestAnAgentFollowsTheQueuesTheyReach(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	bob := &service.Principal{User: n.bob, Role: n.agent.Role, Permissions: n.agent.Permissions}

	err := n.notifications.Choose(ctx, bob, service.NotificationChosen{Followed: []uint{n.hidden.ID}})
	if detail, ok := apperror.Detail(err); !ok || strings.Join(detail.Fields, ",") != "followed" {
		t.Errorf("following a queue he does not reach was answered %v", err)
	}

	if err := n.notifications.Choose(ctx, bob, service.NotificationChosen{Followed: []uint{n.desk.ID}}); err != nil {
		t.Fatal(err)
	}

	if choices, _ := n.notifications.Choices(ctx, bob); !slices.Equal(choices.Followed, []uint{n.desk.ID}) {
		t.Errorf("Bob follows %v, want the desk", choices.Followed)
	}

	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Mine"), Events: &[]string{"TicketCreate"},
		Recipients: &[]string{"AgentMyQueues"}})
	n.open(t, n.admin, n.desk, "Printer")

	if told := n.told(t); !slices.Equal(told, []string{"Bob Agent: Mine"}) {
		t.Errorf("a ticket in the desk told %v, want Bob, who follows it", told)
	}
}

// What the scheduler does to a ticket is news as well: a wait that ends and a
// lock that runs out tell the agents around the ticket, as the application, so
// that none of them is left out as the one who made the change.
func TestWhatTheSchedulerDoesIsSentToo(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	now := time.Now().UTC()
	locked := true

	n.waitingIn(t, n.states["pending-auto-close"], "Printer", now, false)

	scanner := n.open(t, n.agent, n.desk, "Scanner")
	if _, err := n.tickets.UpdateTicket(ctx, n.agent, scanner.ID, command.UpdateTicketCommand{Locked: &locked}); err != nil {
		t.Fatal(err)
	}

	n.desk.UnlockMinutes = 30
	if _, err := n.queues.Update(ctx, n.desk); err != nil {
		t.Fatal(err)
	}

	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Moved on"), Events: &[]string{"TicketStateUpdate"},
		Recipients: &[]string{"AgentWritePermissions"}})
	n.define(t, command.NotificationDefinitionCommand{Name: ptr("Unlocked"), Events: &[]string{"TicketLockUpdate"},
		Recipients: &[]string{"AgentOwner"}})

	if moved, freed, err := n.tickets.Housekeep(ctx, now.Add(2*time.Hour)); err != nil || moved != 1 || freed != 1 {
		t.Fatalf("the housekeeping moved %d and freed %d, %v; want the printer moved on and the scanner freed",
			moved, freed, err)
	}

	told := n.told(t)
	slices.Sort(told)

	want := []string{"Ada Admin: Moved on", "Agnes Agent: Moved on", "Agnes Agent: Unlocked", "Bob Agent: Moved on"}
	if !slices.Equal(told, want) {
		t.Errorf("the housekeeping told %v, want %v", told, want)
	}
}

// A notification set up to go out by mail as well is written with each
// recipient's address, waiting to go out; one that is not goes to the screen
// and the browsers alone.
func TestANotificationByMailIsWrittenWithTheRecipientsAddress(t *testing.T) {
	n := newNotifying(t)

	for name, byMail := range map[string]bool{"By mail": true, "On screen": false} {
		n.define(t, command.NotificationDefinitionCommand{
			Name: ptr(name), Events: &[]string{"TicketCreate"}, Recipients: &[]string{"AgentWritePermissions"},
			ByMail: ptr(byMail),
			Messages: &[]command.NotificationMessageCommand{
				{Language: "en", Subject: name + ": <QBD_TICKET_Title>", Body: "Opened."},
			},
		})
	}

	n.open(t, n.agent, n.desk, "Printer")

	due, err := n.sent.Due(context.Background(), n.clock.Add(time.Hour), 10)
	if err != nil {
		t.Fatal(err)
	}

	var mailed []string

	for _, mail := range due {
		mailed = append(mailed, mail.To+": "+mail.Notification.Subject)
	}

	slices.Sort(mailed)

	want := []string{n.admin.User.Email + ": By mail: Printer", "bob@example.com: By mail: Printer"}
	slices.Sort(want)

	if !slices.Equal(mailed, want) {
		t.Errorf("going out by mail: %v; want the one set up for it, to each recipient's address", mailed)
	}
}

// A notification naming articles is told only of a change that wrote one it
// takes: an internal note apart from an answer the customer sees, though both
// are an article written, and nothing of a change that wrote none, though its
// event is one the notification is sent on.
func TestANotificationNamingArticlesIsToldOnlyOfTheOnesItTakes(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	internal, visible := false, true

	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Note"), Events: &[]string{"ArticleCreate", "TicketPriorityUpdate"},
		Recipients: &[]string{"AgentWritePermissions"},
		Articles:   &command.ArticleCriteriaCommand{Channels: []string{"note"}, CustomerVisible: &internal},
	})
	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Answered"), Events: &[]string{"ArticleCreate"}, Recipients: &[]string{"AgentWritePermissions"},
		Articles: &command.ArticleCriteriaCommand{Senders: []string{"agent"}, CustomerVisible: &visible},
	})

	counted := func(subject string) int {
		count := 0

		for _, line := range n.told(t) {
			if strings.HasSuffix(line, ": "+subject) {
				count++
			}
		}

		return count
	}

	ticket := n.open(t, n.agent, n.desk, "Printer")
	notes, answers := counted("Note"), counted("Answered")

	step := func(what string, change func() error, moreNotes, moreAnswers int) {
		t.Helper()

		if err := change(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}

		if got := counted("Note") - notes; got != moreNotes {
			t.Errorf("%s told the note's notification %d times; want %d", what, got, moreNotes)
		}

		if got := counted("Answered") - answers; got != moreAnswers {
			t.Errorf("%s told the answer's notification %d times; want %d", what, got, moreAnswers)
		}

		notes, answers = counted("Note"), counted("Answered")
	}

	step("an internal note", func() error {
		_, err := n.tickets.AddArticle(ctx, n.agent, ticket.ID, command.AddArticleCommand{
			Channel: ptr("note"), Body: ptr("Toner ordered."),
		})

		return err
	}, 2, 0)

	step("an answer the customer sees", func() error {
		_, err := n.tickets.AddArticle(ctx, n.agent, ticket.ID, command.AddArticleCommand{
			Channel: ptr("phone"), Body: ptr("It is on its way."), CustomerVisible: true,
		})

		return err
	}, 0, 2)

	step("a new priority, writing no article", func() error {
		_, err := n.tickets.UpdateTicket(ctx, n.agent, ticket.ID,
			command.UpdateTicketCommand{PriorityID: &n.priority["high"].ID})

		return err
	}, 0, 0)

	if _, err := n.definitions.Create(ctx, command.NotificationDefinitionCommand{
		Name: ptr("Nonsense"), Events: &[]string{"ArticleCreate"}, Recipients: &[]string{"AgentOwner"},
		Articles: &command.ArticleCriteriaCommand{Senders: []string{"robot"}},
		Messages: &[]command.NotificationMessageCommand{{Language: "en", Subject: "x", Body: "x"}},
	}); err == nil {
		t.Error("a sender there is not was taken; want articles refused")
	} else if detail, ok := apperror.Detail(err); !ok || !slices.Contains(detail.Fields, "articles") {
		t.Errorf("a sender there is not was answered %v; want articles refused", err)
	}
}

// An agent may take a notification that goes by mail on the screen alone: the
// notification is written for them without an address, and for a colleague
// with one. A notification switched off whole is off by mail with it, and one
// that does not go by mail cannot be switched off by mail.
func TestAnAgentMayTakeANotificationOnTheScreenAndNotByMail(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	writers := &[]string{"AgentWritePermissions"}
	opened := &[]string{"TicketCreate"}

	n.define(t, command.NotificationDefinitionCommand{Name: ptr("By mail"), Events: opened, Recipients: writers,
		Optional: ptr(true), ByMail: ptr(true)})
	n.define(t, command.NotificationDefinitionCommand{Name: ptr("On screen"), Events: opened, Recipients: writers,
		Optional: ptr(true)})

	bob := &service.Principal{User: n.bob, Role: n.agent.Role, Permissions: n.agent.Permissions}

	all, _ := n.definitions.List(ctx)
	byMail, onScreen := all[0].ID, all[1].ID

	if all[0].Name != "By mail" {
		byMail, onScreen = onScreen, byMail
	}

	err := n.notifications.Choose(ctx, bob, service.NotificationChosen{MailOff: []uint{onScreen}})
	if detail, ok := apperror.Detail(err); !ok || strings.Join(detail.Fields, ",") != "mailOff" {
		t.Errorf("switching off by mail a notification that does not go by mail was answered %v", err)
	}

	if err := n.notifications.Choose(ctx, bob, service.NotificationChosen{MailOff: []uint{byMail}}); err != nil {
		t.Fatal(err)
	}

	n.open(t, n.agent, n.desk, "Printer")

	addressed := func(user *model.User) map[string]string {
		mine, _, err := n.notifications.Mine(ctx, &service.Principal{User: user}, 0)
		if err != nil {
			t.Fatal(err)
		}

		to := map[string]string{}
		for _, notification := range mine {
			to[notification.Subject] = notification.MailTo
		}

		return to
	}

	if got := addressed(n.bob); got["By mail"] != "" || len(got) != 2 {
		t.Errorf("Bob was told %v; want both notifications, the one by mail without his address", got)
	}

	if got := addressed(n.admin.User); got["By mail"] == "" {
		t.Errorf("Ada was told %v; want the one by mail sent to her address", got)
	}

	if err := n.notifications.Choose(ctx, bob,
		service.NotificationChosen{SwitchedOff: []uint{byMail}, MailOff: []uint{byMail}}); err != nil {
		t.Fatal(err)
	}

	if choices, err := n.notifications.Choices(ctx, bob); err != nil || len(choices.MailOff) != 0 ||
		!slices.Equal(choices.SwitchedOff, []uint{byMail}) {
		t.Errorf("switched off whole, Bob's choices read %+v, %v; want it off whole and nothing off by mail",
			choices, err)
	}
}
