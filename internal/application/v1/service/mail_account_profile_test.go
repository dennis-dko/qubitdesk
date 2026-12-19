package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// profileMailFixture is the mailboxes' fixture with sign-in profiles attached:
// one signed in at a fake provider, and a retired one.
type profileMailFixture struct {
	mailFixture
	profiles          *service.MailOAuthApplicationService
	signedIn, retired *model.MailOAuthProfile
}

func newProfileMailFixture(t *testing.T) profileMailFixture {
	t.Helper()

	ctx := context.Background()
	f := profileMailFixture{mailFixture: newMailFixture(t)}

	profiles, _, _ := newMailOAuthFixture(t)
	provider := &fakeMailProvider{expires: time.Now().Add(time.Hour)}
	profiles.WithClient(provider)
	f.profiles = profiles

	var err error
	if f.signedIn, err = profiles.Create(ctx, microsoft()); err != nil {
		t.Fatal(err)
	}

	signInThrough(t, profiles, provider, f.signedIn.ID, "refresh-token-1")

	google := microsoft()
	google.Name = ptr("Google")

	if f.retired, err = profiles.Create(ctx, google); err != nil {
		t.Fatal(err)
	}

	if f.retired, err = profiles.Update(ctx, f.retired.ID, command.MailOAuthProfileCommand{Valid: ptr(false)}); err != nil {
		t.Fatal(err)
	}

	f.service.WithSignInProfiles(profiles)

	return f
}

// A mailbox signs in through a profile or with a password, never both: naming
// a profile it needs no password and keeps none - its old one is dropped - and
// is tried with the access token the profile gets; taking the profile away
// needs a password again. A profile that is not there is refused, and so is a
// retired one, unless the mailbox names it already.
func TestAMailboxSignsInThroughAProfileOrWithAPassword(t *testing.T) {
	ctx := context.Background()
	f := newProfileMailFixture(t)

	through := fullMailbox(f.desk.ID)
	through.Password, through.OAuthProfileID = nil, &f.signedIn.ID

	made, err := f.service.Create(ctx, through)
	if err != nil {
		t.Fatalf("a mailbox naming a profile and no password was refused: %v", err)
	}

	if made.Password != "" || made.OAuthProfileID == nil || *made.OAuthProfileID != f.signedIn.ID {
		t.Errorf("it was kept with password %q and profile %v; want none and the profile", made.Password, made.OAuthProfileID)
	}

	if _, err := f.service.Check(ctx, command.CheckMailAccountCommand{ID: &made.ID}); err != nil || *f.checked != "access-1" {
		t.Errorf("trying it signed in with %q, %v; want the access token", *f.checked, err)
	}

	for name, change := range map[string]func(*command.SaveMailAccountCommand){
		"a password beside the profile": func(c *command.SaveMailAccountCommand) { c.Password = ptr("mail-password") },
		"a retired profile":             func(c *command.SaveMailAccountCommand) { c.OAuthProfileID = &f.retired.ID },
		"a profile not there":           func(c *command.SaveMailAccountCommand) { c.OAuthProfileID = ptr(uint(999)) },
		"a profile named and cleared":   func(c *command.SaveMailAccountCommand) { c.ClearOAuthProfile = true },
	} {
		tried := fullMailbox(f.desk.ID)
		tried.Name, tried.Password, tried.OAuthProfileID = ptr("Other"), nil, &f.signedIn.ID
		change(&tried)

		want := "oauthProfileId"
		if name == "a password beside the profile" {
			want = "password"
		}

		if _, err := f.service.Create(ctx, tried); !refusesFields(err, want) {
			t.Errorf("a mailbox with %s answered %v, want %s refused", name, err, want)
		}
	}

	if _, err := f.service.Update(ctx, made.ID, command.SaveMailAccountCommand{ClearOAuthProfile: true}); !refusesFields(err, "password") {
		t.Errorf("taking the profile away without a password answered %v, want the password refused", err)
	}

	byPassword, err := f.service.Update(ctx, made.ID,
		command.SaveMailAccountCommand{ClearOAuthProfile: true, Password: ptr("mail-password")})
	if err != nil || byPassword.OAuthProfileID != nil || byPassword.Password == "" {
		t.Fatalf("taking the profile away with a password answered %+v, %v", byPassword, err)
	}

	if _, err := f.service.Check(ctx, command.CheckMailAccountCommand{ID: &made.ID}); err != nil || *f.checked != "mail-password" {
		t.Errorf("trying it signed in with %q, %v; want its password", *f.checked, err)
	}

	again, err := f.service.Update(ctx, made.ID, command.SaveMailAccountCommand{OAuthProfileID: &f.signedIn.ID})
	if err != nil || again.Password != "" {
		t.Errorf("naming the profile again kept password %q, %v; want it dropped", again.Password, err)
	}
}

// A mailbox keeps the profile it signs in through when the profile is retired:
// retiring takes it from the profiles offered, not from what names it.
func TestAMailboxKeepsAProfileRetiredUnderIt(t *testing.T) {
	ctx := context.Background()
	f := newProfileMailFixture(t)

	stored, err := f.accounts.Save(ctx, &model.MailAccount{
		Name: "Old", Host: "imap.example.com", Port: 993, Username: "old@example.com", Security: model.MailSecurityTLS,
		Folder: "INBOX", QueueID: f.desk.ID, Active: true, OAuthProfileID: &f.retired.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	kept, err := f.service.Update(ctx, stored.ID, command.SaveMailAccountCommand{
		Name: ptr("Old mailbox"), OAuthProfileID: &f.retired.ID,
	})
	if err != nil || kept.OAuthProfileID == nil || *kept.OAuthProfileID != f.retired.ID {
		t.Errorf("a change naming the retired profile it signs in through answered %+v, %v", kept, err)
	}
}
