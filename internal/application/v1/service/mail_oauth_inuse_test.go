package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// A sign-in profile a mailbox or the outgoing server signs in through is not
// deleted from under them: the refusal counts the mailboxes and the server -
// one not read and a server without a host among them, since either signs in
// through it again once it is - and once nothing names it the profile goes.
func TestASignInProfileSomethingSignsInThroughIsNotDeleted(t *testing.T) {
	ctx := context.Background()
	profiles, _, _ := newMailOAuthFixture(t)

	made, err := profiles.Create(ctx, microsoft())
	if err != nil {
		t.Fatal(err)
	}

	accounts := memory.NewMailAccountRepository()

	mailbox, err := accounts.Save(ctx, &model.MailAccount{
		Name: "Support", Host: "outlook.office365.com", Port: 993, Username: "support@example.com",
		Security: model.MailSecurityTLS, Folder: "INBOX", QueueID: 1, OAuthProfileID: &made.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	server := model.OutgoingMail{Username: "support@example.com", OAuthProfileID: &made.ID}
	profiles.WithUsers(accounts, func(context.Context) (model.OutgoingMail, error) { return server, nil })

	refused := refusal(t, profiles.Delete(ctx, made.ID), "mailOAuthInUse")
	if want := []any{"Microsoft 365", 1, 1}; !slices.Equal(refused.Values, want) {
		t.Errorf("the refusal says %v, want %v", refused.Values, want)
	}

	mailbox.OAuthProfileID = nil
	if _, err := accounts.Update(ctx, mailbox); err != nil {
		t.Fatal(err)
	}

	refused = refusal(t, profiles.Delete(ctx, made.ID), "mailOAuthInUse")
	if want := []any{"Microsoft 365", 0, 1}; !slices.Equal(refused.Values, want) {
		t.Errorf("with only the server naming it the refusal says %v, want %v", refused.Values, want)
	}

	server.OAuthProfileID = nil

	if err := profiles.Delete(ctx, made.ID); err != nil {
		t.Errorf("a profile nothing names any more was not deleted: %v", err)
	}
}
