'use strict';

/*
 * The organisation or the contact that is open: opening one and putting it away, what its screen
 * says of it and what can be done with it there, and the lists of what belongs to it.
 */

/** What an address and the server call the two kinds of customer. */
const CUSTOMER_RECORDS = { organisation: 'organisations', contact: 'contacts' };

/** What a customer is called, leading to their screen for whoever may read the customers. */
function linkToCustomer(kind, id, name) {
  return name && can('customers:read')
    ? el('a', { class: 'link', href: `#${CUSTOMER_RECORDS[kind]}/${id}`, text: name }) : name;
}

/** The organisation and the contact that are open, each as the server last answered it, or nobody. */
const customersShown = { organisation: null, contact: null };

/**
 * Shows what an address names under one kind of customer: one by its id, with "/edit" behind that
 * the form that corrects it and with "/copy" the form for one like it; and the form for another
 * as "new". `query` is what is asked for behind the address, which is the organisation of a
 * contact to add.
 */
async function showCustomerAt(kind, record, how, query) {
  const [, id, part] = record.match(/^(\d+)(?:\/(edit|copy))?$/) ?? [];

  if (part === 'edit') await correctCustomer(kind, id, how);
  else if (part === 'copy' || record === 'new') await beginACustomer(kind, { ...how, copied: id, query });
  else if (id) await openCustomer(kind, id, how);
  else showNothingAt('customers', how);
}

/**
 * Opens an organisation or a contact on its own screen; see readRecord and showRecord for how.
 * What belongs to it is asked for once it is on screen, as an asset's links are.
 */
async function openCustomer(kind, id, how) {
  const records = CUSTOMER_RECORDS[kind];
  const customer = await readRecord(records, Number(id), () => api(`/${records}/${id}`), how);
  if (!customer) return;

  if (customersShown[kind]?.id !== customer.id) forgetWhatBelongsTo(kind);

  customersShown[kind] = customer;
  $(`#${kind}-heading`).textContent = customer.name;
  nameTheTab();
  $(`#${kind}-facts`).replaceChildren(...CUSTOMER_FACTS[kind](customer, fieldFacts(kind, customer)).filter(Boolean));
  offerWhatToDoWith(kind, customer);

  $(`#${kind}-detail`).hidden = false;
  showRecord(records, customer.id, how);

  await Promise.all(BELONGS_TO[kind].map((list) => list.read()));
}

/** Reads a customer again while it is the one last asked for; see readTheTicketAgain. */
async function readTheCustomerAgain(kind, id) {
  if (recordAsked.get(CUSTOMER_RECORDS[kind]) === id) await openCustomer(kind, id, { keepPlace: true });
}

/** What an organisation or a contact is, sorted into groups; what it does not have is left out. `fields` are the facts of its dynamic fields. */
const CUSTOMER_FACTS = {
  organisation: (organisation, fields) => [
    factGroup(t('record.summary', 'Summary'), [
      recordFact(t('customer.number', 'Customer no.'), organisation.number),
      recordFact(t('field.name', 'Name'), organisation.name),
      fields.get('Type'),
      recordFact(t('field.validity', 'Validity'), validityWord(organisation)),
      recordFact(t('field.url', 'Website'), organisation.url
        ? el('a', {
          class: 'link', href: organisation.url, text: organisation.url.replace(/^https:\/\//, ''), target: '_blank', rel: 'noopener noreferrer',
        }) : null),
    ]),
    whereTheyAre(organisation),
    factGroup(t('record.furtherInformation', 'Further information'), [
      recordFact(t('field.domains', 'Mail domains'), organisation.domains.join(', ')),
      ...factsBut(fields, 'Type'),
      longFact(t('field.comment', 'Comment'), organisation.note),
    ]),
    factGroup(t('record.createdAndChanged', 'Created and changed'), [
      recordFact(t('record.created', 'Created'), fmtMoment(organisation.createdAt)),
    ]),
  ],
  contact: (contact, fields) => [
    factGroup(t('record.summary', 'Summary'), [
      recordFact(t('field.title', 'Title'), contact.title),
      recordFact(t('field.firstName', 'First name'), contact.firstName),
      recordFact(t('field.lastName', 'Last name'), contact.lastName),
      recordFact(t('customer.primaryOrganisation', 'Primary organisation'),
        linkToCustomer('organisation', contact.organisationId, contact.organisationName)),
      recordFact(t('field.validity', 'Validity'), validityWord(contact)),
      recordFact(t('customer.access', 'Access'), accessesOf(contact).join(', ')),
      recordFact(t('customer.seesTickets', 'Sees in the portal'), contact.signsInToPortal ? portalTicketsOf(contact) : null),
    ]),
    factGroup(t('customer.communication', 'Communication'), [
      recordFact(t('field.phone', 'Phone'), dialLink(contact.phone)),
      recordFact(t('field.mobile', 'Mobile'), dialLink(contact.mobile)),
      recordFact(t('field.fax', 'Fax'), contact.fax),
      recordFact(t('field.email', 'Email'), contact.email),
      recordFact(t('field.otherEmails', 'Other email addresses'), contact.otherEmails.join(', ')),
    ]),
    whereTheyAre(contact),
    factGroup(t('record.furtherInformation', 'Further information'), [
      ...factsBut(fields, 'Source'),
      longFact(t('field.comment', 'Comment'), contact.note),
    ]),
    factGroup(t('record.createdAndChanged', 'Created and changed'), [
      recordFact(t('record.created', 'Created'), fmtMoment(contact.createdAt)),
      fields.get('Source'),
    ]),
  ],
};

/** Where a customer is. */
function whereTheyAre({ street, postalCode, city, country }) {
  return factGroup(t('contact.address', 'Address'), [
    recordFact(t('field.street', 'Street'), street),
    recordFact(t('field.postalCode', 'Postal code'), postalCode),
    recordFact(t('field.city', 'City'), city),
    recordFact(t('field.country', 'Country'), country),
  ]);
}

/** The facts of a record's dynamic fields but the one that has a place of its own among the others. */
function factsBut(fields, placed) {
  return [...fields].filter(([name]) => name !== placed).map(([, fact]) => fact);
}

/** Where a contact signs in, each in words. */
function accessesOf({ signsInAsAgent, signsInToPortal }) {
  return [
    signsInAsAgent && t('customer.agentPortal', 'Agent portal'),
    signsInToPortal && t('customer.customerPortal', 'Customer portal'),
  ].filter(Boolean);
}

/** Whose tickets a contact sees in the customer portal, in words. */
function portalTicketsOf({ seesOrganisation }) {
  return seesOrganisation
    ? t('customer.seesAll', "their own tickets and the organisation's")
    : t('customer.seesOwn', 'their own tickets');
}

/**
 * Whether a contact follows the account it hangs on: one of the staff's or the
 * directory's, which only whoever administers accounts changes - so the contact
 * keeper renames it not, deletes it not and gives it no portal.
 */
function followsItsAccount(contact) {
  return Boolean(contact.hasAccount && !contact.hasPortalAccount);
}

// ------------------------------------------------------- what belongs to it

/** The assets of the open organisation or contact, as a list on its screen. */
function assetsOf(kind) {
  return new PagedList({
    name: `${kind}-assets`, reads: 'assets:read', path: '/cmdb/items',
    asks: () => ({ [kind]: customersShown[kind].id }),
    row: assetRow,
  });
}

/** What is still to do for the open organisation or contact, the ticket changed last first; `says` is what a line says otherwise than the ticket list. */
function ticketsOf(kind, says = {}) {
  return new PagedList({
    name: `${kind}-tickets`, reads: 'tickets:read', path: '/tickets',
    asks: () => ({ [kind]: customersShown[kind].id, unfinished: 'true', sort: 'changed', order: 'desc' }),
    row: (ticket, headings) => ticketRow(ticket, headings, { ...TICKET_CELLS, ...says }),
  });
}

/** What belongs to an organisation or a contact, each as a list on its screen; see pagedlist.js. */
const BELONGS_TO = {
  organisation: [
    new PagedList({
      name: 'organisation-contacts', reads: 'customers:read', path: '/contacts',
      asks: () => ({ organisation: customersShown.organisation.id, sort: 'lastName' }),
      beside: (contacts) => ticketsCountedFor('contact', contacts),
      row: contactRow,
    }),
    assetsOf('organisation'),
    ticketsOf('organisation'),
  ],
  contact: [
    new PagedList({
      name: 'contact-organisations', reads: 'customers:read', path: '/organisations',
      asks: () => ({ contact: customersShown.contact.id, sort: 'name' }),
      beside: (organisations) => ticketsCountedFor('organisation', organisations),
      row: organisationRow,
    }),
    assetsOf('contact'),
    ticketsOf('contact', { organisation: ({ organisationName }) => namedOrNobody(organisationName) }),
  ],
};

/** Empties the lists on a customer's screen, with what was asked of them: for another, and for whoever signs in next. */
function forgetWhatBelongsTo(kind) {
  for (const list of BELONGS_TO[kind]) list.forget();
}

/** Forgets which organisation or contact is open and empties its screen, with an open still on its way; see forgetTheOpenTicket. */
function forgetTheOpenCustomer(kind) {
  customersShown[kind] = null;
  giveUpTheRecord(CUSTOMER_RECORDS[kind]);

  $(`#${kind}-detail`).hidden = true;
  for (const part of ['heading', 'facts']) $(`#${kind}-${part}`).replaceChildren();

  forgetWhatBelongsTo(kind);
}

// ------------------------------------------------- what can be done with it

/** Whether the portal is a contact's to be given or taken: not where it follows an account, which has its own ways in. */
const givenThePortal = (has) => (contact) => !followsItsAccount(contact) && Boolean(contact.hasPortalAccount) === has;

/**
 * What can be done with the open organisation or contact, by the name its button has in
 * data-action: what it does, whom it is `offered` for, and the right it `takes` where that is not
 * the one to keep the customers.
 */
const CUSTOMER_ACTIONS = {
  organisation: {
    edit: { does: ({ id }) => correctCustomer('organisation', id) },
    copy: { does: ({ id }) => beginACustomer('organisation', { copied: id }) },
    'new-contact': { offered: ({ valid }) => valid, does: ({ id }) => goTo(`contacts/new?organisation=${id}`) },
    delete: { does: (organisation) => deleteOrganisation(organisation) },
  },
  contact: {
    edit: { does: ({ id }) => correctCustomer('contact', id) },
    copy: { does: ({ id }) => beginACustomer('contact', { copied: id }) },
    'new-ticket': {
      takes: 'tickets:create', offered: ({ valid }) => valid && teamsToOpenIn().length > 0,
      does: ({ id }) => goTo(`tickets/new?contact=${id}`),
    },
    'portal-give': { offered: givenThePortal(false), does: (contact) => givePortal(contact, false) },
    'portal-password': { offered: givenThePortal(true), does: (contact) => givePortal(contact, true) },
    'portal-take': { offered: givenThePortal(true), does: (contact) => takePortal(contact) },
    delete: {
      offered: (contact) => !followsItsAccount(contact),
      does: (contact) => deleteContact(contact, () => goneFrom('contact', contact.id)),
    },
  },
};

/** Offers what the reader may do with the open organisation or contact, on the line in its head. */
function offerWhatToDoWith(kind, customer) {
  const line = $(`#${kind}-actions`);
  const buttons = $$(':scope > button[data-action]', line);

  for (const button of buttons) {
    const { takes = 'customers:write', offered = () => true } = CUSTOMER_ACTIONS[kind][button.dataset.action];
    button.hidden = !(can(takes) && offered(customer));
  }

  line.hidden = buttons.every((button) => button.hidden);
  keepOnOneLine(line);
}

/** Leads from a customer deleted on its screen to the lists it is gone from, or reads those again for a reader who has gone on. */
async function goneFrom(kind, id) {
  if (!leaveTheDeleted(CUSTOMER_RECORDS[kind], id)) await readCustomers();
}

/** Deletes the open organisation, once that was asked. */
function deleteOrganisation(organisation) {
  return removeAfterConfirm(organisationCalled(organisation), `/organisations/${organisation.id}`,
    t('msg.organisationDeleted', 'Organisation deleted'), () => goneFrom('organisation', organisation.id));
}

/**
 * Deletes a contact, asking first when tickets are for it, and does what follows from its going
 * where it was deleted from. The accounts are read again as well, because the one it signed in to
 * the portal with is erased with it.
 *
 * The server refuses that deletion rather than performing it, and its refusal
 * carries how many tickets would keep no contact, so the question has the real
 * number in it - as deleting an account that owns tickets does. A contact no
 * ticket is for is asked about once, as any deletion is.
 */
async function deleteContact(contact, gone) {
  if (!await confirmDelete(contactCalled(contact))) return;

  const done = t('msg.contactDeleted', 'Contact deleted');
  const deleting = (query) => api(`/contacts/${contact.id}${query}`, { method: 'DELETE' });

  await mutate(async () => {
    try {
      return await deleting('');
    } catch (err) {
      if (err.status !== 409) throw err;

      const proceed = await confirmDialog({
        title: t('confirm.deleteTitle', 'Delete for good?'),
        text: t('customer.contactDeleteConfirm', 'Delete anyway? The tickets for this contact stay, for nobody.'),
        detail: err.message,
        confirmLabel: t('action.delete', 'delete'),
      });
      if (!proceed) throw Object.assign(new Error('the contact kept'), { declined: true });

      return deleting('?confirm=true');
    }
  }, done, () => Promise.all([gone(), loadUsers()]));
}

/**
 * Gives a contact the portal, or the account they have a new password.
 *
 * Either way it is a password for one sign-in: the account has to choose its own
 * before it can do anything, so what was typed here does not stay standing as a
 * password two people know - and a new one ends whatever session the account
 * had open, as a reset of any account's does. The question says so, and names
 * the address the contact signs in with, because that is what they will be told.
 */
async function givePortal(contact, again) {
  const chosen = await confirmDialog({
    title: again
      ? t('customer.portalPasswordTitle', 'New portal password')
      : t('customer.portalGiveTitle', 'Give portal access'),
    text: again
      ? fillIn(t('customer.portalPasswordText',
        'Give {0} a new password to sign in to the customer portal with once. A password of their own is '
        + 'chosen at that sign-in, and any session of theirs ends now.'), [contact.name])
      : fillIn(t('customer.portalGiveText',
        '{0} signs in to the customer portal with the address {1} and this password, once: a password of '
        + 'their own is chosen at that sign-in.'), [contact.name, contact.email || '–']),
    confirmLabel: again
      ? t('customer.portalPasswordConfirm', 'Set the password')
      : t('customer.portalGiveConfirm', 'Give access'),
    danger: false,
    field: {
      id: 'portal-password-field',
      generateID: 'portal-password-generate',
      label: t('field.password', 'Password'),
      hint: fillIn(t('user.resetHint', 'At least {0} characters.'), [MIN_PASSWORD_LENGTH]),
      minLength: MIN_PASSWORD_LENGTH,
      generate: t('action.generate', 'Generate'),
    },
  });

  if (!chosen) return;

  await patch(`/contacts/${contact.id}/portal-access`, { password: chosen },
    again ? t('msg.portalPasswordSet', 'New portal password set') : t('msg.portalGiven', 'Portal access given'),
    () => readTheAccountOf(contact));
}

/** Takes the portal away from a contact, which erases the account they signed in with. */
async function takePortal(contact) {
  const proceed = await confirmDialog({
    title: t('customer.portalTakeTitle', 'Take portal access away?'),
    text: fillIn(t('customer.portalTakeText',
      '{0} can no longer sign in to the customer portal: the account is erased. The tickets stay theirs.'),
    [contact.name]),
    confirmLabel: t('customer.portalTakeConfirm', 'Take it away'),
  });

  if (!proceed) return;

  await remove(`/contacts/${contact.id}/portal-access`, t('msg.portalTaken', 'Portal access taken away'),
    () => readTheAccountOf(contact));
}

/** Reads a contact again whose account was made, erased or given a password, and the accounts with it. */
function readTheAccountOf(contact) {
  return Promise.all([readTheCustomerAgain('contact', contact.id), loadUsers()]);
}

/** Wires what can be done with the open organisation and the open contact, and the lists on their screens. */
function wireOpenCustomers() {
  for (const [kind, actions] of Object.entries(CUSTOMER_ACTIONS)) {
    for (const button of $$(':scope > button[data-action]', $(`#${kind}-actions`))) {
      button.addEventListener('click', () => Promise.resolve(actions[button.dataset.action].does(customersShown[kind]))
        .catch((err) => toastFailure(err)));
    }

    for (const list of BELONGS_TO[kind]) list.wire();
  }
}
