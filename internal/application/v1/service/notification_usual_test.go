package service

import (
	"context"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// The usual notifications are set up through the checks every notification
// meets, named in the language of whoever asked and saying each subject and
// text in every language there are words for, switched off by any agent for
// themselves and told to an agent who is away, as the help desk QubitDesk
// follows ships them - and asking again, in that language or another, sets up
// nothing.
func TestTheUsualNotificationsAreSetUpOnceInTheCallersLanguage(t *testing.T) {
	ctx := context.Background()
	definitions := NewNotificationDefinitionApplicationService(memory.NewNotificationDefinitionRepository(),
		MacroReferences{})

	made, err := definitions.SetUpUsual(ctx, model.LanguageGerman)
	if err != nil || len(made) != len(usualNotifications()) {
		t.Fatalf("setting up the usual notifications made %d, %v; want %d", len(made), err, len(usualNotifications()))
	}

	if made[0].Name != "Neues Ticket in meinen Teams" {
		t.Errorf("the first is named %q; want it named in German, as it was asked for", made[0].Name)
	}

	for _, definition := range made {
		if !definition.Valid || !definition.Optional || len(definition.Messages) != len(model.SupportedLanguages()) {
			t.Errorf("%s was set up sent %v, optional %v, in %d languages; want sent, optional, in every one",
				definition.Name, definition.Valid, definition.Optional, len(definition.Messages))
		}

		if !definition.DespiteOutOfOffice {
			t.Errorf("%s was set up passing over an agent who is away; want them told", definition.Name)
		}
	}

	for _, language := range []string{model.LanguageGerman, model.LanguageEnglish} {
		if again, err := definitions.SetUpUsual(ctx, language); err != nil || len(again) != 0 {
			t.Errorf("asking again in %s set up %d, %v; want none", language, len(again), err)
		}
	}
}

// Every word the usual notifications write is in every dictionary but the
// English, which lives in the code, and no dictionary has one they no longer
// write.
func TestTheUsualNotificationsWordsAreInEveryDictionary(t *testing.T) {
	written := map[string]bool{}

	for _, usual := range usualNotifications() {
		for _, part := range []string{"name", "subject", "body"} {
			written["usual."+usual.key+"."+part] = true
		}
	}

	for _, language := range i18n.Languages()[1:] {
		words := i18n.Dictionary(language)

		for key := range written {
			if words[key] == "" {
				t.Errorf("the usual notifications write %s and %s has no words for it", key, language)
			}
		}

		for key := range words {
			if strings.HasPrefix(key, "usual.") && !written[key] {
				t.Errorf("%s has %s, which the usual notifications no longer write", language, key)
			}
		}
	}
}
