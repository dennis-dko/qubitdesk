'use strict';

/*
 * The customers: the organisations and the contacts as two lists under one search, a page of
 * each at a time, and what a list says about one of either, wherever it stands.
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
  name: ({ id, name }) => el('td', { class: 'text' }, linkToCustomer('organisation', id, name)),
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
  lastName: ({ id, lastName }) => el('td', { class: 'text' }, linkToCustomer('contact', id, lastName)),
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

/** The address of the form for an organisation or a contact like one. */
const customerCopied = (kind, { id }) => `${CUSTOMER_RECORDS[kind]}/${id}/copy`;

/** What whoever keeps the customers can do with one from its line. */
function customerActionsCell(kind, customer, ...further) {
  return el('td', { class: 'actions' }, ...(can('customers:write') ? [
    el('button', {
      class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'),
      onclick: () => correctCustomer(kind, customer.id).catch((err) => toastFailure(err)),
    }),
    copyButton(customerCopied(kind, customer)),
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

/**
 * One organisation or one contact as a row of a list, opened by a press anywhere on it. One no
 * longer offered stands paler.
 */
function customerRow(kind, cells, called, customer, headings, counted) {
  return Object.assign(el('tr', {
    class: customer.valid ? 'opens' : 'opens finished',
    'data-record': String(customer.id),
    onclick: (e) => openFromTheRow(e, () => openCustomer(kind, customer.id).catch((err) => toastFailure(err))),
  }, ...cellsUnder(headings, cells, customer, counted)), {
    picks: {
      id: customer.id, label: called(customer), ...can('customers:write') ? { changes: CUSTOMER_RECORDS[kind], copy: customerCopied(kind, customer) } : {},
    },
  });
}

const organisationRow = (...said) => customerRow('organisation', ORGANISATION_CELLS, organisationCalled, ...said);
const contactRow = (...said) => customerRow('contact', CONTACT_CELLS, contactCalled, ...said);

/** Counts what stands in the states counted for some customers, by their ids, for whoever reads tickets. */
async function ticketsCountedFor(whom, customers) {
  if (!customers.length || !can('tickets:read')) return new Map();

  const counted = await api(`/tickets/customers?${whom}=${customers.map(({ id }) => id).join(',')}`);

  return new Map((counted?.items ?? []).map((counts) => [counts.id, counts]));
}

// ------------------------------------------------------------- the two lists

/** The words both lists were last searched for, which the box over them need not hold any more. */
let customersSought = '';

/** What the search makes of a list, in words, or nothing where nobody searched. */
const foundBySearch = () => customersSought && t('search.found', 'Search result');

/** Whether the contacts listed are those of the organisations over them alone. */
const contactsAreTheirs = () => $('#form-contact-filter').elements.coupled.checked;

/**
 * CustomerList is one of the two lists under the search. Beside what a PagedList takes, it takes
 * how many of its records there are in words, as `counted`, and what it `shows`, where that is not
 * every one there is. Both stand under its heading, and its filter is there however few there are.
 */
class CustomerList extends PagedList {
  constructor(its) {
    super({ reads: 'customers:read', ...its });

    /** What it was last read for, or nothing until it is. */
    this.readFor = '';
  }

  get said() { return $('.list-said > p', this.card); }

  read() {
    this.readFor = this.query.toString();

    return super.read();
  }

  /** Reads it anew where what it asks for has changed with something else on the page. */
  follow() {
    if (this.readFor && this.query.toString() !== this.readFor) this.readAnew();
  }

  say(total) {
    sayOverTheList(this.card, this.shows(), this.counted(total));
    sayWhatIsAskedOf('customers');
  }

  forget() {
    super.forget();
    this.readFor = '';
  }

  /** What the address says of it: the words of its filter, and its order where a heading gave it another than its own. */
  inTheAddress() {
    const { name, words } = this;
    const { sort, order } = serverSort(this.table) ?? {};
    const falls = order === 'desc';
    const another = sort && (falls || sort !== this.asks().sort);

    return { [`${name}Filter`]: words, [`${name}Sort`]: another ? sort : '', [`${name}Order`]: falls ? order : '' };
  }

  /** Takes its filter's words, and an order where there is one, from what an address says, and begins at its first page. */
  ask(asked) {
    const { name, table } = this;
    const sort = asked.get(`${name}Sort`);
    const order = asked.get(`${name}Order`);

    this.narrow.elements.q.value = asked.get(`${name}Filter`) ?? '';
    if (sort || order) sortLike(table, sort ?? this.asks().sort, order === 'desc');
    firstPage(table);
  }
}

/** The two lists of the customers' place. */
const CUSTOMER_LISTS = [
  new CustomerList({
    name: 'organisation',
    path: '/organisations',
    asks: () => ({ q: customersSought, sort: 'name' }),
    row: organisationRow,
    counted: (total) => (total === 1 ? t('customer.organisationCountOne', '1 organisation')
      : fillIn(t('customer.organisationCount', '{0} organisations'), [fmtCount(total)])),
    shows: foundBySearch,
  }),
  new CustomerList({
    name: 'contact',
    path: '/contacts',
    asks: () => ({ ...contactsAsked(), sort: 'lastName' }),
    row: contactRow,
    counted: (total) => (total === 1 ? t('customer.contactCountOne', '1 contact')
      : fillIn(t('customer.contactCount', '{0} contacts'), [fmtCount(total)])),
    shows: () => {
      if (!contactsAreTheirs()) return foundBySearch();

      return organisationsTicked().length ? t('customer.atTheTicked', 'At the organisations ticked')
        : t('customer.atThese', 'At these organisations');
    },
  }),
];

/** The ids of the organisations that are ticked. */
function organisationsTicked() {
  return tickedBoxes(CUSTOMER_LISTS[0].table).map(({ picks }) => picks.id);
}

/**
 * What the contacts are asked for: what the search finds among them, or where they are to be
 * those of the organisations over them, whoever belongs to one that is ticked, or else to any
 * that is found, on whichever page of them it stands.
 */
function contactsAsked() {
  if (!contactsAreTheirs()) return { q: customersSought };

  const ticked = organisationsTicked();

  return ticked.length ? { organisation: ticked.join(',') } : { organisations: CUSTOMER_LISTS[0].query.get('q') ?? '*' };
}

/** Looks for words in both lists, or without any shows every customer again. */
function searchTheCustomers(words) {
  customersSought = words;
  for (const { table } of CUSTOMER_LISTS) firstPage(table);

  return readCustomers().catch((err) => toastFailure(err));
}

/** Asks for the customers an address says, or some of its words. What it does not say of a list's order stays. */
function askForCustomers(asked) {
  customersSought = asked.get('q')?.trim() ?? '';
  $('#form-customer-search').elements.q.value = customersSought;
  $('#form-contact-filter').elements.coupled.checked = asked.get('coupled') === 'true';

  for (const list of CUSTOMER_LISTS) list.ask(asked);
}

/** What the two lists show, as their address says it: nothing where that is every customer there is. */
function customersInTheAddress() {
  const said = Object.assign({ q: customersSought, coupled: contactsAreTheirs() ? 'true' : '' },
    ...CUSTOMER_LISTS.map((list) => list.inTheAddress()));

  return new URLSearchParams(Object.entries(said).filter(([, value]) => value)).toString();
}

/** Shows the two lists on what their address says; see showTicketsAt. */
async function showCustomersAt(said, how) {
  if (said === customersInTheAddress()) {
    switchView('customers', how);

    return;
  }

  askForCustomers(new URLSearchParams(said));

  const newest = beginLoad($('#view-customers'));
  await readCustomers();
  if (newest()) switchView('customers', { ...how, filled: true });
}

/**
 * Looks for words in every customer there is, from whatever screen is shown. The contacts are
 * brought into view once both lists hold what was found, where it is them who were looked for.
 */
async function findCustomers(words, { contacts = false } = {}) {
  askForCustomers(new URLSearchParams({ q: words }));
  switchView('customers', { filled: true });
  window.scrollTo({ top: 0, left: 0, behavior: 'instant' });

  const newest = beginLoad($('#view-customers'));
  await readCustomers();
  if (contacts && newest()) $('#contact-card').scrollIntoView({ block: 'start' });
}

/** Fills the customers' screens: the lists, and the organisation or the contact that is open, read again. */
async function loadCustomers() {
  if (!can('customers:read')) return;

  await readCustomers();

  for (const [kind, shown] of Object.entries(customersShown)) {
    if (shown && !$(`#view-${kind}`).hidden) await openCustomer(kind, shown.id, { keepPlace: true });
  }
}

/**
 * Reads both lists as they stand, each on the page it is on. What the server refuses to look
 * for, more words than it takes, is not asked for again; see loadTicketPage. Both lists are
 * refused then, and the organisations' refusal is the one that is said, whichever comes first:
 * the contacts that follow them name the words by a field nobody wrote in.
 */
async function readCustomers() {
  const newest = beginLoad($('#form-customer-search'));
  const read = async () => {
    const answers = await Promise.allSettled(CUSTOMER_LISTS.map((list) => list.read()));
    const failed = answers.find(({ status }) => status === 'rejected');
    if (failed) throw failed.reason;
  };

  try {
    await read();
  } catch (err) {
    if (err.status !== 400 || !newest()) throw err;

    toastFailure(err);
    askForCustomers(new URLSearchParams());
    await read();
  }
}

/** Empties the screens of the customers, for whoever signs in next. */
function forgetTheCustomers() {
  customersSought = '';
  for (const list of CUSTOMER_LISTS) list.forget();

  for (const kind of Object.keys(CUSTOMER_RECORDS)) {
    forgetTheOpenCustomer(kind);
    resetCustomerForm(kind);
    $(`#${kind}-form-title`).textContent = '';
  }
}

/** Wires the customers' screens. */
function wireCustomers() {
  const [organisations, contacts] = CUSTOMER_LISTS;
  const search = $('#form-customer-search');
  const words = search.elements.q;

  for (const list of CUSTOMER_LISTS) list.wire();

  search.addEventListener('submit', (e) => {
    e.preventDefault();
    searchTheCustomers(words.value.trim());
  });
  words.addEventListener('input', () => {
    if (!words.value && customersSought) search.requestSubmit();
  });

  contacts.narrow.elements.coupled.addEventListener('change', () => contacts.follow());
  organisations.table.whenTicked = () => contacts.follow();

  wireOpenCustomers();
  wireCustomerForms();
  wireSearches();
}
