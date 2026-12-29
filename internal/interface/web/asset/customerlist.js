'use strict';

/*
 * The customers: the organisations and the contacts as lists, a page of each at a time, and what
 * a list says about one of either, wherever it stands.
 */

/** A part of a record that is said as it is written, as a cell. */
const asWritten = (part) => (record) => namedOrNobody(record[part]);

/** The type of state whose tickets are counted for a customer, by the column that says how many there are. */
const COUNTED_STATES = { new: 'new', open: 'open', reminder: 'pending-reminder' };

/** What a list says about how many tickets there are for a customer, `whom` being what the tickets are asked for by. */
function countedCells(whom) {
  return Object.fromEntries(Object.entries(COUNTED_STATES).map(([column, type]) => [column, ({ id }, counted) => {
    const count = counted?.get(id)?.[column] ?? 0;
    if (!count) return el('td', { class: 'nobody', text: fmtCount(0) });

    const states = cache.states.filter((state) => state.type === type).map((state) => state.id).join(',');

    return el('td', {}, el('a', { class: 'link', href: `#tickets?${whom}=${id}&state=${states}`, text: fmtCount(count) }));
  }]));
}

/** What a list says about an organisation, by the name of the column; see cellsUnder. */
const ORGANISATION_CELLS = {
  number: asWritten('number'),
  name: ({ id, name }) => el('td', { class: 'text' }, el('a', { class: 'link', href: `#organisations/${id}`, text: name })),
  country: asWritten('country'),
  city: asWritten('city'),
  street: asWritten('street'),
  validity: (organisation) => el('td', { text: validityWord(organisation) }),
  ...countedCells('organisation'),
  actions: (organisation) => customerActionsCell('organisation', organisation, deleteButton({
    label: organisationCalled(organisation),
    path: `/organisations/${organisation.id}`,
    message: t('msg.organisationDeleted', 'Organisation deleted'),
    after: readCustomers,
    things: THINGS.organisations,
  })),
};

/** What a list says about a contact, by the name of the column. */
const CONTACT_CELLS = {
  firstName: asWritten('firstName'),
  lastName: ({ id, lastName }) => el('td', { class: 'text' }, el('a', { class: 'link', href: `#contacts/${id}`, text: lastName })),
  email: asWritten('email'),
  organisation: asWritten('organisationName'),
  access: (contact) => namedOrNobody(accessesOf(contact).join('; ')),
  portal: ({ signsInToPortal }) => tickedCell(signsInToPortal),
  agent: ({ signsInAsAgent }) => tickedCell(signsInAsAgent),
  phone: asWritten('phone'),
  country: asWritten('country'),
  city: asWritten('city'),
  street: asWritten('street'),
  validity: (contact) => el('td', { text: validityWord(contact) }),
  ...countedCells('contact'),
  begin: ({ id, name, valid }) => {
    const words = fillIn(t('customer.newTicketFor', 'New ticket for {0}'), [name]);

    return el('td', {}, valid ? el('a', {
      class: 'link sign-alone', href: `#tickets/new?contact=${id}`, title: words, 'aria-label': words,
    }, spriteIcon('icon-plus', 'sign')) : null);
  },
  actions: (contact) => customerActionsCell('contact', contact, followsItsAccount(contact) ? null : deleteButton({
    label: contactCalled(contact),
    path: `/contacts/${contact.id}`,
    message: t('msg.contactDeleted', 'Contact deleted'),
    after: () => Promise.all([readCustomers(), loadUsers()]),
    ask: () => deleteContact(contact, readCustomers),
    things: THINGS.contacts,
  })),
};

/** A tick where something holds, and a dash where it does not. */
function tickedCell(holds) {
  return holds ? el('td', {}, signInWords({ name: 'check', tone: 'green' }, t('catalog.validYes', 'yes'))) : namedOrNobody('');
}

/** What whoever keeps the customers can do with one from its line. */
function customerActionsCell(kind, customer, ...further) {
  return el('td', { class: 'actions' }, ...(can('customers:write') ? [
    el('button', {
      class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'),
      onclick: () => correctCustomer(kind, customer.id).catch((err) => toastFailure(err)),
    }),
    ...further.filter(Boolean),
  ] : []));
}

/** An organisation where it stands alone in a sentence. */
function organisationCalled({ name }) {
  return `${t('field.organisationId', 'Organisation')} "${name}"`;
}

/** A contact where it stands alone in a sentence. */
function contactCalled({ name }) {
  return `${t('field.contactId', 'Contact')} "${name}"`;
}

/** One organisation or one contact as a row of a list, opened by a press anywhere on it. One no longer offered stands paler. */
function customerRow(kind, cells, customer, headings, counted) {
  return el('tr', {
    class: customer.valid ? 'opens' : 'opens finished',
    'data-record': String(customer.id),
    onclick: (e) => openFromTheRow(e, () => openCustomer(kind, customer.id).catch((err) => toastFailure(err))),
  }, ...cellsUnder(headings, cells, customer, counted));
}

const organisationRow = (...said) => customerRow('organisation', ORGANISATION_CELLS, ...said);
const contactRow = (...said) => customerRow('contact', CONTACT_CELLS, ...said);

/** Counts what stands in the states counted for some customers, by their ids, for whoever reads tickets. */
async function ticketsCountedFor(whom, customers) {
  if (!customers.length || !can('tickets:read')) return new Map();

  const counted = await api(`/tickets/customers?${whom}=${customers.map(({ id }) => id).join(',')}`);

  return new Map((counted?.items ?? []).map((counts) => [counts.id, counts]));
}

/** The two lists of the customers' screen. */
const CUSTOMER_LISTS = [
  new PagedList({
    name: 'organisation', reads: 'customers:read', path: '/organisations', asks: () => ({ sort: 'name' }), row: organisationRow,
  }),
  new PagedList({
    name: 'contact', reads: 'customers:read', path: '/contacts', asks: () => ({ sort: 'lastName' }), row: contactRow,
  }),
];

/** Fills the customers' screens: the lists, and the organisation or the contact that is open, read again. */
async function loadCustomers() {
  if (!can('customers:read')) return;

  await readCustomers();

  for (const [kind, shown] of Object.entries(customersShown)) {
    if (shown && !$(`#view-${kind}`).hidden) await openCustomer(kind, shown.id, { keepPlace: true });
  }
}

/** Reads both lists as they stand, each on the page it is on. */
function readCustomers() {
  return Promise.all(CUSTOMER_LISTS.map((list) => list.read()));
}

/** Empties the screens of the customers, for whoever signs in next. */
function forgetTheCustomers() {
  for (const list of CUSTOMER_LISTS) list.forget();

  for (const kind of Object.keys(CUSTOMER_RECORDS)) {
    forgetTheOpenCustomer(kind);
    resetCustomerForm(kind);
    $(`#${kind}-form-title`).textContent = '';
  }
}

/** Wires the customers' screens. */
function wireCustomers() {
  for (const list of CUSTOMER_LISTS) list.wire();

  $('#organisation-new').addEventListener('click', () => goTo('organisations/new').catch((err) => toastFailure(err)));
  $('#contact-new').addEventListener('click', () => goTo('contacts/new').catch((err) => toastFailure(err)));

  wireOpenCustomers();
  wireCustomerForms();
  wireSearches();
}
