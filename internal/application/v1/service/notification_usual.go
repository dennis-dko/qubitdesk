package service

import (
	"context"
	"slices"
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// usualNotification is one of the notifications a help desk's agents are told
// from their first day: what it is sent on and to whom, and its name, subject
// and text under keys of the dictionaries - usual.<key>.name and so on - with
// the English beside them.
type usualNotification struct {
	key        string
	name       string
	subject    string
	body       string
	events     []model.TicketEvent
	recipients []model.NotificationRecipient
	locked     *bool
	articles   *command.ArticleCriteriaCommand
}

// usualNotifications are the notifications set up as usual. A customer's
// answer and a reminder each come twice, once for a locked ticket, which its
// owner is working on, and once for one nobody has locked, which those who
// follow its queue are told of as well. The receipt and the rejection a
// customer is sent are the queues' own, so they are not among them.
func usualNotifications() []usualNotification {
	locked, unlocked, internal := true, false, false
	around := []model.NotificationRecipient{model.RecipientOwner, model.RecipientResponsible, model.RecipientWatcher}
	people := []model.NotificationRecipient{model.RecipientOwner, model.RecipientResponsible}
	everyone := []model.NotificationRecipient{model.RecipientOwner, model.RecipientResponsible, model.RecipientMyQueues}

	return []usualNotification{
		{key: "newTicket", name: "New ticket in my teams",
			subject: "New ticket: <QBD_TICKET_Title>", body: "<QBD_TICKET_NUMBER> was opened in <QBD_TICKET_Queue>.",
			events: []model.TicketEvent{model.EventTicketCreate}, recipients: []model.NotificationRecipient{model.RecipientMyQueues}},
		{key: "answerLocked", name: "Customer answered (locked ticket)",
			subject: "Customer answered: <QBD_TICKET_Title>",
			body:    "The customer answered in <QBD_TICKET_NUMBER>, which <QBD_TICKET_Owner> is working on.",
			events:  []model.TicketEvent{model.EventArticleCreate}, recipients: around, locked: &locked,
			articles: &command.ArticleCriteriaCommand{Senders: []string{string(model.SenderCustomer)}}},
		{key: "answerUnlocked", name: "Customer answered (unlocked ticket)",
			subject: "Customer answered: <QBD_TICKET_Title>",
			body:    "The customer answered in <QBD_TICKET_NUMBER> in <QBD_TICKET_Queue>, which nobody has locked.",
			events:  []model.TicketEvent{model.EventArticleCreate},
			recipients: []model.NotificationRecipient{model.RecipientOwner, model.RecipientResponsible,
				model.RecipientWatcher, model.RecipientMyQueues},
			locked:   &unlocked,
			articles: &command.ArticleCriteriaCommand{Senders: []string{string(model.SenderCustomer)}}},
		{key: "note", name: "New internal note",
			subject: "Note: <QBD_TICKET_Title>", body: "An internal note was added to <QBD_TICKET_NUMBER>.",
			events: []model.TicketEvent{model.EventArticleCreate}, recipients: around,
			articles: &command.ArticleCriteriaCommand{
				Senders: []string{string(model.SenderAgent)}, CustomerVisible: &internal,
			}},
		{key: "owner", name: "Made the owner",
			subject: "Yours now: <QBD_TICKET_Title>", body: "You are now the owner of <QBD_TICKET_NUMBER>.",
			events: []model.TicketEvent{model.EventTicketOwnerUpdate}, recipients: []model.NotificationRecipient{model.RecipientOwner}},
		{key: "responsible", name: "Made responsible",
			subject: "Responsible: <QBD_TICKET_Title>", body: "You are now responsible for <QBD_TICKET_NUMBER>.",
			events:     []model.TicketEvent{model.EventTicketResponsibleUpdate},
			recipients: []model.NotificationRecipient{model.RecipientResponsible}},
		{key: "moved", name: "Moved into my teams",
			subject: "Moved: <QBD_TICKET_Title>", body: "<QBD_TICKET_NUMBER> was moved to <QBD_TICKET_Queue>.",
			events: []model.TicketEvent{model.EventTicketQueueUpdate}, recipients: []model.NotificationRecipient{model.RecipientMyQueues}},
		{key: "lockTimeout", name: "Lock ran out",
			subject: "Lock ran out: <QBD_TICKET_Title>",
			body:    "Your lock on <QBD_TICKET_NUMBER> ran out, and the ticket is free for others again.",
			events:  []model.TicketEvent{model.EventTicketLockTimeout}, recipients: []model.NotificationRecipient{model.RecipientOwner}},
		{key: "reminderLocked", name: "Reminder (locked ticket)",
			subject: "Reminder: <QBD_TICKET_Title>", body: "<QBD_TICKET_NUMBER> was waiting for this moment.",
			events: []model.TicketEvent{model.EventTicketPendingReminderReached}, recipients: people, locked: &locked},
		{key: "reminderUnlocked", name: "Reminder (unlocked ticket)",
			subject: "Reminder: <QBD_TICKET_Title>",
			body:    "<QBD_TICKET_NUMBER> in <QBD_TICKET_Queue> was waiting for this moment, and nobody has locked it.",
			events:  []model.TicketEvent{model.EventTicketPendingReminderReached}, recipients: everyone, locked: &unlocked},
		{key: "slaWarning", name: "Service level about to run out",
			subject: "Due soon: <QBD_TICKET_Title>",
			body:    "What the service level of <QBD_TICKET_NUMBER> promises is about to run out.",
			events: []model.TicketEvent{model.EventTicketFirstResponseWarning, model.EventTicketUpdateWarning,
				model.EventTicketSolutionWarning},
			recipients: everyone},
		{key: "slaOverdue", name: "Service level run out",
			subject: "Overdue: <QBD_TICKET_Title>",
			body:    "What the service level of <QBD_TICKET_NUMBER> promises has run out unkept.",
			events: []model.TicketEvent{model.EventTicketFirstResponseOverdue, model.EventTicketUpdateOverdue,
				model.EventTicketSolutionOverdue},
			recipients: everyone},
	}
}

// SetUpUsual sets up the notifications a help desk's agents are told from
// their first day - a new ticket, a customer's answer, a note, a ticket given
// to them, a lock run out, a reminder, a service level about to run out and
// run out - each named in language and saying its subject and text in every
// language there are words for. Asked for rather than done by itself, so that
// an installation tells its agents only what an administrator chose, and a
// notification whose name is taken already, in any language, is left as it is,
// so asking twice sets up nothing twice. It answers the notifications it set up.
func (s *NotificationDefinitionApplicationService) SetUpUsual(
	ctx context.Context,
	language string,
) ([]*model.NotificationDefinition, error) {
	there, err := s.definitions.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	made := make([]*model.NotificationDefinition, 0)

	for _, usual := range usualNotifications() {
		// Its name in any language counts as taken, or an administrator reading
		// German and one reading English would each set up the whole set.
		taken := slices.ContainsFunc(model.SupportedLanguages(), func(spoken string) bool {
			named := usualWord(spoken, usual.key, "name", usual.name)

			return slices.ContainsFunc(there, func(definition *model.NotificationDefinition) bool {
				return definition.Name == named
			})
		})
		if taken {
			continue
		}

		name := usualWord(language, usual.key, "name", usual.name)

		events := make([]string, 0, len(usual.events))
		for _, event := range usual.events {
			events = append(events, string(event))
		}

		recipients := make([]string, 0, len(usual.recipients))
		for _, recipient := range usual.recipients {
			recipients = append(recipients, string(recipient))
		}

		messages := make([]command.NotificationMessageCommand, 0)
		for _, spoken := range model.SupportedLanguages() {
			subject := usualWord(spoken, usual.key, "subject", "")
			body := usualWord(spoken, usual.key, "body", "")

			if spoken == model.LanguageEnglish {
				subject, body = usual.subject, usual.body
			}

			if subject != "" && body != "" {
				messages = append(messages, command.NotificationMessageCommand{Language: spoken, Subject: subject, Body: body})
			}
		}

		// Told despite an absence, as the help desk QubitDesk follows ships every
		// notification its agents are told: an agent back from a holiday finds
		// what happened meanwhile, and their substitute is told as well.
		optional, despite := true, true
		cmd := command.NotificationDefinitionCommand{
			Name: &name, Events: &events, Recipients: &recipients, Optional: &optional, Messages: &messages,
			Articles: usual.articles, DespiteOutOfOffice: &despite,
		}

		if usual.locked != nil {
			cmd.Filter = &command.TicketFilterCommand{Groups: []command.TicketConditionGroupCommand{{
				Conditions: []command.TicketConditionCommand{{
					Field: string(model.FieldLocked), Operator: string(model.OperatorIs),
					Values: []string{strconv.FormatBool(*usual.locked)},
				}},
			}}}
		}

		definition, err := s.Create(ctx, cmd)
		if err != nil {
			return made, err
		}

		made = append(made, definition)
	}

	return made, nil
}

// usualWord is what a usual notification says in language under usual.<key>.<part>,
// or english where that language has no words for it.
func usualWord(language, key, part, english string) string {
	if language == model.LanguageEnglish {
		return english
	}

	if word := i18n.Dictionary(language)["usual."+key+"."+part]; word != "" {
		return word
	}

	return english
}
