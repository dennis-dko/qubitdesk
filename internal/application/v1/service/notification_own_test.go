package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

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

	if err := n.notifications.MarkAllRead(ctx, bob, 0); err != nil {
		t.Fatal(err)
	}

	if _, unread, _ = n.notifications.Mine(ctx, bob, 0); unread != 0 {
		t.Errorf("all marked read leaves %d unread", unread)
	}

	if _, unread, _ = n.notifications.Mine(ctx, n.admin, 0); unread != 2 || !strings.HasPrefix(n.admin.User.Name, "Ada") {
		t.Errorf("Bob marking his own read left Ada %d unread", unread)
	}
}

// Everything an agent was told about one ticket is marked read at once, which is
// what opening it does: what they were told about another stays unread, and so does
// what a colleague was told about the same one.
func TestWhatWasToldAboutATicketIsReadTogether(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)

	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Opened"), Events: &[]string{"TicketCreate"}, Recipients: &[]string{"AgentWritePermissions"},
	})
	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Said again"), Events: &[]string{"TicketCreate"}, Recipients: &[]string{"AgentWritePermissions"},
	})

	printer := n.open(t, n.agent, n.desk, "Printer")
	n.open(t, n.agent, n.desk, "Scanner")

	bob := &service.Principal{User: n.bob}

	if err := n.notifications.MarkAllRead(ctx, bob, printer.ID); err != nil {
		t.Fatal(err)
	}

	mine, unread, err := n.notifications.Mine(ctx, bob, 0)
	if err != nil || len(mine) != 4 || unread != 2 {
		t.Fatalf("Bob reads %d notifications, %d of them unread, %v; want four, the scanner's two unread",
			len(mine), unread, err)
	}

	for _, told := range mine {
		if about := told.TicketID == printer.ID; about != (told.ReadAt != nil) {
			t.Errorf("a notification about the printer %v was read at %v", about, told.ReadAt)
		}
	}

	if _, unread, _ := n.notifications.Mine(ctx, n.admin, 0); unread != 4 {
		t.Errorf("Bob reading his own left Ada %d unread, want her four", unread)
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
