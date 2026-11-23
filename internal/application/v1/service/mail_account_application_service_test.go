package service_test

import (
	"context"
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// mailFixture is the mailboxes' service over memory, with a key to seal under
// and a checker that remembers the password it was handed.
type mailFixture struct {
	service  *service.MailAccountApplicationService
	accounts *memory.MailAccountRepository
	desk     *model.Queue
	retired  *model.Queue
	checked  *string
}

func newMailFixture(t *testing.T) mailFixture {
	t.Helper()

	ctx := context.Background()
	queues := memory.NewQueueRepository()
	desk, _ := queues.Save(ctx, &model.Queue{Name: "Service Desk", Valid: true, FollowUp: model.FollowUpReopen})
	retired, _ := queues.Save(ctx, &model.Queue{Name: "Old desk", FollowUp: model.FollowUpReopen})

	secrets, err := security.NewSealer(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", security.KeyBytes))))
	if err != nil {
		t.Fatal(err)
	}

	f := mailFixture{accounts: memory.NewMailAccountRepository(), desk: desk, retired: retired, checked: new(string)}
	f.service = service.NewMailAccountApplicationService(f.accounts, queues, secrets,
		func(_ context.Context, _ model.MailAccount, password string) (uint32, error) {
			*f.checked = password
			return 3, nil
		})

	return f
}

// fullMailbox is a mailbox with every field given.
func fullMailbox(queue uint) command.SaveMailAccountCommand {
	return command.SaveMailAccountCommand{
		Name: ptr("Support"), Host: ptr("imap.example.com"), Port: ptr(993), Username: ptr("support@example.com"),
		Password: ptr("mail-password"), Security: ptr("tls"), QueueID: &queue,
	}
}

// A mailbox is made with every field it needs and its password sealed, keeps
// the password when changed without one, and is tried with the password it
// keeps where none is typed again.
func TestAMailboxKeepsItsPasswordSealed(t *testing.T) {
	ctx := context.Background()
	f := newMailFixture(t)

	made, err := f.service.Create(ctx, fullMailbox(f.desk.ID))
	if err != nil {
		t.Fatal(err)
	}

	if !security.IsSealed(made.Password) || made.Folder != "INBOX" || !made.Active {
		t.Errorf("the mailbox was kept as %+v; want its password sealed, the inbox read and itself active", made)
	}

	changed, err := f.service.Update(ctx, made.ID, command.SaveMailAccountCommand{Name: ptr("Support desk")})
	if err != nil {
		t.Fatal(err)
	}

	if changed.Name != "Support desk" || changed.Password != made.Password {
		t.Errorf("changing the name left %+v; want the password kept as it was", changed)
	}

	if messages, err := f.service.Check(ctx, command.CheckMailAccountCommand{ID: &made.ID}); err != nil ||
		messages != 3 || *f.checked != "mail-password" {
		t.Errorf("trying the kept mailbox answered %d, %v with %q; want the stored password, opened", messages, err,
			*f.checked)
	}

	if _, err := f.service.Check(ctx, command.CheckMailAccountCommand{
		ID: &made.ID, Account: command.SaveMailAccountCommand{Password: ptr("typed-again")},
	}); err != nil || *f.checked != "typed-again" {
		t.Errorf("trying it with a password typed again used %q, %v", *f.checked, err)
	}
}

// What a mailbox cannot be is refused: a field missing or out of bounds, a port
// that is no port, a way of reaching it there is none of, a queue gone or
// retired, a name another mailbox has, and the clear anywhere but this machine.
func TestAMailboxIsRefusedWhatItCannotBe(t *testing.T) {
	ctx := context.Background()
	f := newMailFixture(t)

	if _, err := f.service.Create(ctx, command.SaveMailAccountCommand{}); !refusesFields(err,
		"name", "host", "username", "port", "password", "queueId") {
		t.Errorf("an empty mailbox answered %v, want every field it needs refused", err)
	}

	for field, change := range map[string]func(*command.SaveMailAccountCommand){
		"port":     func(c *command.SaveMailAccountCommand) { c.Port = ptr(70000) },
		"security": func(c *command.SaveMailAccountCommand) { c.Security = ptr("ssl3") },
		"host":     func(c *command.SaveMailAccountCommand) { c.Host = ptr("  ") },
		"folder":   func(c *command.SaveMailAccountCommand) { c.Folder = ptr(strings.Repeat("f", model.MaxMailField+1)) },
		"queueId":  func(c *command.SaveMailAccountCommand) { c.QueueID = &f.retired.ID },
	} {
		cmd := fullMailbox(f.desk.ID)
		change(&cmd)

		if _, err := f.service.Create(ctx, cmd); !refusesFields(err, field) {
			t.Errorf("a mailbox with a wrong %s answered %v", field, err)
		}
	}

	plain := fullMailbox(f.desk.ID)
	plain.Security = ptr("none")

	if _, err := f.service.Create(ctx, plain); errorCode(err) != "mailPlainNotLocal" {
		t.Errorf("a mailbox in the clear on another machine answered %v, want it refused", err)
	}

	plain.Host = ptr("127.0.0.1")

	if _, err := f.service.Create(ctx, plain); err != nil {
		t.Errorf("a mailbox in the clear on this machine was refused: %v", err)
	}

	twin := fullMailbox(f.desk.ID)
	twin.Name = ptr("SUPPORT")

	if _, err := f.service.Create(ctx, twin); errorCode(err) != "mailboxNameTaken" {
		t.Errorf("a second mailbox of the same name answered %v, want the name refused", err)
	}
}

// refusesFields says whether err refuses exactly these fields, in any order.
func refusesFields(err error, fields ...string) bool {
	detail, ok := apperror.Detail(err)
	if !ok || detail.Kind != apperror.KindInvalid {
		return false
	}

	got, want := slices.Clone(detail.Fields), slices.Clone(fields)
	slices.Sort(got)
	slices.Sort(want)

	return slices.Equal(got, want)
}
