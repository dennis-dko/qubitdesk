package service

import (
	"context"
	"slices"
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// TicketCustomerRepositories are who tickets come from, handed over together
// because a ticket names both at once.
type TicketCustomerRepositories struct {
	Contacts      repository.ContactRepository
	Organisations repository.OrganisationRepository
}

// customerChoice is what a request says about who a ticket is for.
type customerChoice struct {
	contactID         *uint
	clearContact      bool
	organisationID    *uint
	clearOrganisation bool
}

// chooseCustomer applies what a request says about who a ticket is for, writing
// a line of history for each that changed where there is a history to write.
//
// A contact newly chosen has to exist and still be offered, and brings its own
// organisation along unless the request names one; an organisation newly chosen
// has to exist and still be offered. What the ticket already names stays,
// retired or not, as a state does.
func (s *TicketApplicationService) chooseCustomer(
	ctx context.Context,
	ticket *model.Ticket,
	choice customerChoice,
	change *history,
) error {
	if choice.clearContact && choice.contactID != nil {
		return apperror.InvalidFields("contactId")
	}

	if choice.clearOrganisation && choice.organisationID != nil {
		return apperror.InvalidFields("organisationId")
	}

	contact := ticket.ContactID
	organisation := ticket.OrganisationID

	switch {
	case choice.clearContact:
		contact = nil
	case choice.contactID != nil && !sameID(choice.contactID, ticket.ContactID):
		chosen, err := s.contacts.GetByID(ctx, *choice.contactID)
		if apperror.KindOf(err) == apperror.KindNotFound {
			return apperror.InvalidFields("contactId")
		}

		if err != nil {
			return err
		}

		if !chosen.Valid {
			return apperror.Conflictf("the contact %q is no longer offered", chosen.Name).
				WithCode("contactRetired", chosen.Name)
		}

		contact = &chosen.ID

		if choice.organisationID == nil && !choice.clearOrganisation {
			organisation = chosen.OrganisationID
		}
	}

	switch {
	case choice.clearOrganisation:
		organisation = nil
	case choice.organisationID != nil && !sameID(choice.organisationID, ticket.OrganisationID):
		chosen, err := s.organisations.GetByID(ctx, *choice.organisationID)
		if apperror.KindOf(err) == apperror.KindNotFound {
			return apperror.InvalidFields("organisationId")
		}

		if err != nil {
			return err
		}

		if !chosen.Valid {
			return apperror.Conflictf("the organisation %q is no longer offered", chosen.Name).
				WithCode("organisationRetired", chosen.Name)
		}

		organisation = &chosen.ID
	}

	if contact != nil && organisation != nil &&
		(!sameID(contact, ticket.ContactID) || !sameID(organisation, ticket.OrganisationID)) {
		if err := s.organisationOfContact(ctx, *contact, *organisation); err != nil {
			return err
		}
	}

	if change != nil {
		change.add(model.HistoryContact, s.contactName(ctx, ticket.ContactID), s.contactName(ctx, contact))
		change.add(model.HistoryOrganisation, s.organisationName(ctx, ticket.OrganisationID),
			s.organisationName(ctx, organisation))
	}

	ticket.ContactID = contact
	ticket.OrganisationID = organisation

	return nil
}

// organisationOfContact refuses an organisation the contact does not belong to.
// A ticket for a contact is for one of the contact's organisations, as the help
// desk QubitDesk follows keeps them together, so that no contact's ticket lands
// with a company the contact has nothing to do with. Asked only when either
// changes: a ticket that stood otherwise before the rule keeps what it names.
func (s *TicketApplicationService) organisationOfContact(ctx context.Context, contactID, organisationID uint) error {
	contact, err := s.contacts.GetByID(ctx, contactID)
	if err != nil {
		return err
	}

	if slices.Contains(contact.OrganisationIDs, organisationID) ||
		(contact.OrganisationID != nil && *contact.OrganisationID == organisationID) {
		return nil
	}

	name := s.organisationName(ctx, &organisationID)

	return apperror.Conflictf("%q does not belong to %q", contact.Name, name).
		WithCode("organisationNotTheContacts", contact.Name, name)
}

// ContactAddress is the address of the contact a ticket is for, as a header
// reads to somebody: what an answer by mail is offered to where the customer
// has not written by mail - a ticket opened on the phone or in the portal. It
// is empty where the ticket is for nobody, or for somebody without an address.
func (s *TicketApplicationService) ContactAddress(ctx context.Context, ticket *model.Ticket) (string, error) {
	if ticket.ContactID == nil {
		return "", nil
	}

	contact, err := s.contacts.GetByID(ctx, *ticket.ContactID)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	if contact.Email == "" {
		return "", nil
	}

	return model.MailAddress{Name: contact.Name, Address: contact.Email}.String(), nil
}

// CustomerNames are the names of the contacts and organisations tickets name,
// for a reader who may not list the customers and still has to see who a ticket
// is for. One that is gone has none.
func (s *TicketApplicationService) CustomerNames(
	ctx context.Context,
	tickets []*model.Ticket,
) (map[uint]string, map[uint]string, error) {
	organisations := map[uint]string{}

	var named []uint

	for _, ticket := range tickets {
		if ticket.ContactID != nil {
			named = append(named, *ticket.ContactID)
		}

		if ticket.OrganisationID != nil {
			if _, known := organisations[*ticket.OrganisationID]; !known {
				organisation, err := s.organisations.GetByID(ctx, *ticket.OrganisationID)
				if err != nil && apperror.KindOf(err) != apperror.KindNotFound {
					return nil, nil, err
				}

				if organisation != nil {
					organisations[organisation.ID] = organisation.Name
				}
			}
		}
	}

	contacts, err := s.contactNames(ctx, named)
	if err != nil {
		return nil, nil, err
	}

	return contacts, organisations, nil
}

// contactNames are the names of contacts by their ids, each read once; one that
// is gone has none.
func (s *TicketApplicationService) contactNames(ctx context.Context, ids []uint) (map[uint]string, error) {
	names := map[uint]string{}

	for _, id := range ids {
		if _, known := names[id]; known {
			continue
		}

		contact, err := s.contacts.GetByID(ctx, id)
		if err != nil && apperror.KindOf(err) != apperror.KindNotFound {
			return nil, err
		}

		if contact != nil {
			names[id] = contact.Name
		}
	}

	return names, nil
}

// contactName is a contact's name for the history, or nothing for nobody.
func (s *TicketApplicationService) contactName(ctx context.Context, id *uint) string {
	if id == nil {
		return ""
	}

	contact, err := s.contacts.GetByID(ctx, *id)
	if err != nil {
		return "#" + strconv.FormatUint(uint64(*id), 10)
	}

	return contact.Name
}

// organisationName is an organisation's name for the history, or nothing for
// nobody.
func (s *TicketApplicationService) organisationName(ctx context.Context, id *uint) string {
	if id == nil {
		return ""
	}

	organisation, err := s.organisations.GetByID(ctx, *id)
	if err != nil {
		return "#" + strconv.FormatUint(uint64(*id), 10)
	}

	return organisation.Name
}
