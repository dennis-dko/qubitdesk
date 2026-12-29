'use strict';

/*
 * What the bar begins and looks for from every screen: a record of the place on show, and
 * behind an arrow one of any other place.
 */

/**
 * BAR_OBJECTS are the kinds of record the bar begins and looks for, in the order its menus
 * list them: the place a record of it is kept at with the search over them there, the rights
 * reading and making one take, the mark and the names it goes by, and the address of the
 * form one is made with - or, while its form has none, the button at its place that brings
 * the form up. `within` answers what one can be made in, where the right alone does not say
 * that there is any, and where the list at its place can be asked for words, `finds` asks it.
 */
const BAR_OBJECTS = [
  {
    kind: 'ticket', place: 'tickets', search: '#form-ticket-filter',
    reads: 'tickets:read', makes: 'tickets:create', within: () => teamsToOpenIn(), address: 'tickets/new',
    icon: 'icon-tickets', name: () => t('entity.ticket', 'Ticket'), all: () => t('nav.tickets', 'Tickets'),
    finds: (words) => openTicketList(new URLSearchParams({ text: words }).toString()),
  },
  {
    kind: 'asset', place: 'assets', search: '#form-asset-search',
    reads: 'assets:read', makes: 'assets:write', within: () => classesToAddTo(), address: 'assets/new',
    icon: 'icon-assets', name: () => t('entity.asset', 'Asset'), all: () => t('nav.assets', 'Assets'),
    finds: (words) => assetList.open(new URLSearchParams({ q: words }).toString()),
  },
  {
    kind: 'organisation', place: 'customers', search: '#form-customer-search',
    reads: 'customers:read', makes: 'customers:write', address: 'organisations/new',
    icon: 'icon-customers', name: () => t('entity.organisation', 'Organisation'),
    all: () => t('customer.organisations', 'Organisations'), finds: (words) => findCustomers(words),
  },
  {
    kind: 'contact', place: 'customers', search: '#form-customer-search',
    reads: 'customers:read', makes: 'customers:write', address: 'contacts/new',
    icon: 'icon-account', name: () => t('entity.contact', 'Contact'), all: () => t('customer.contacts', 'Contacts'),
    finds: (words) => findCustomers(words, { contacts: true }),
  },
  {
    kind: 'article', place: 'faq', search: '#form-faq-search',
    reads: 'faq:read', makes: 'faq:write', within: () => categoriesToFileUnder(), address: 'faq/new',
    icon: 'icon-faq', name: () => t('entity.faqarticle', 'FAQ article'), all: () => t('nav.faq', 'FAQ'),
    finds: (words) => faqList.open(new URLSearchParams({ q: words }).toString()),
  },
  {
    kind: 'change', place: 'changes', search: '#form-itsmchange-filter',
    reads: 'changes:read', makes: 'changes:write', button: '#itsmchange-new',
    icon: 'icon-changes', name: () => t('entity.change', 'Change'), all: () => t('nav.changes', 'Changes'),
  },
];

/** What was chosen for the bar to look through, by its kind; see followThePlace. */
let searchChosen = '';

/** The place on show, whichever of its records or lists that is. */
function placeOnShow() {
  return placeAt(addressShown);
}

/** The one of some kinds of record that is on show, or else the first of them that the place on show keeps, or the first of all. */
function ofThePlaceOnShow(objects) {
  const [named] = pathOf(addressShown).split('/');

  return objects.find(({ address }) => address?.startsWith(`${named}/`))
    ?? objects.find(({ place }) => place === placeOnShow()) ?? objects[0];
}

/** A line of one of the bar's menus: a kind of record by its mark and a word for it. */
function barLine(object, word, props) {
  return el('button', { type: 'button', class: 'link', role: 'menuitem', tabindex: '-1', ...props },
    spriteIcon(object.icon), el('span', { class: 'row-menu-word', text: word }));
}

/**
 * Lines of one of the bar's menus under a heading of their own. What can be done with all of
 * them stands at the heading's end and comes after them, or a menu opened from the keyboard
 * would begin with it.
 */
function barGroup(said, lines, does = null) {
  return el('div', { class: 'row-menu-group', role: 'group', 'aria-label': said },
    el('p', { class: 'row-menu-head', 'aria-hidden': 'true', text: said }), ...lines, does);
}

/** Draws the lines of one of the bar's menus - not under somebody choosing from it, whose focus would go with the line it is on. */
function drawBarMenu(menu, lines) {
  if (rowMenuOpen?.menu !== menu) menu.replaceChildren(...lines);
}

/** Draws what the bar begins and looks for from here. */
function drawTheQuickBar() {
  offerWhatToBegin();
  offerTheSearch();
}

/** Draws the bar for the place just arrived at, where what was chosen to look through at another is over. */
function followThePlace() {
  if (!BAR_OBJECTS.some(({ kind, place }) => kind === searchChosen && place === placeOnShow())) searchChosen = '';

  drawTheQuickBar();
}

// ------------------------------------------------------------------- begin

/** The kinds of record this account may begin: at a place it is offered, with the right to make one and something to make it in. */
function objectsToBegin() {
  return BAR_OBJECTS.filter(({ place, makes, within }) => can(makes) && viewIsOffered(place) && (!within || within().length));
}

/** What the bar begins here: a record of the place on show, or else the first this account may begin at all. */
function objectOnTheBar() {
  return ofThePlaceOnShow(objectsToBegin());
}

/** Brings up the form a record is made with, at the place it is kept at. */
function beginARecord({ address, place, button }) {
  if (address) return goTo(address);

  switchView(place);
  $(button).click();

  return Promise.resolve();
}

/** Begins what the bar names, for the key that stands for it, and answers whether there is anything to begin. */
function beginWhatTheBarNames() {
  const object = objectOnTheBar();
  if (object) beginARecord(object).catch((err) => toastFailure(err));

  return Boolean(object);
}

/** Offers on the bar what can be begun from here, and takes it away from whoever may begin nothing. */
function offerWhatToBegin() {
  const objects = objectsToBegin();
  const here = objectOnTheBar();
  const link = $('#create-here');

  $('#create').hidden = !here;
  if (!here) return;

  const said = fillIn(t('create.new', 'New: {0}'), [here.name()]);

  link.href = `#${here.address ?? here.place}`;
  link.title = said;
  link.setAttribute('aria-label', said);
  $('span', link).textContent = here.name();

  $('#create').classList.toggle('many', objects.length > 1);
  drawBarMenu($('#create-menu'), objects.map((object) => barLine(object, object.name(), {
    'data-new': object.kind,
    onclick: () => beginARecord(object).catch((err) => toastFailure(err)),
  })));
}

// ---------------------------------------------------------------- look for

/** The kinds of record this account may look for: at a place it is offered, with the right to read them there. */
function objectsToSearch() {
  return BAR_OBJECTS.filter(({ place, reads }) => can(reads) && viewIsOffered(place));
}

/** What the bar looks through: what was chosen, or else what the place on show keeps, or the first there is. */
function objectToSearch() {
  const objects = objectsToSearch();

  return objects.find(({ kind }) => kind === searchChosen) ?? ofThePlaceOnShow(objects);
}

/** Offers the search on the bar, saying what it looks through, and takes it away from whoever may read nothing. */
function offerTheSearch() {
  const form = $('#form-quick-search');
  const objects = objectsToSearch();
  const here = objectToSearch();

  form.hidden = !here;
  if (!here) return;

  const { words } = form.elements;
  const said = fillIn(t('search.in', 'Search {0}'), [here.all()]);
  const choice = $('#search-in');
  const chosen = fillIn(t('search.chosen', 'Search in: {0}'), [here.all()]);

  words.placeholder = said;
  words.setAttribute('aria-label', said);
  choice.title = chosen;
  choice.setAttribute('aria-label', chosen);
  choice.replaceChildren(spriteIcon(here.icon), spriteIcon('icon-next', 'menu-arrow'));

  form.classList.toggle('many', objects.length > 1);
  drawBarMenu($('#search-in-menu'), objects.map((object) => barLine(object, object.all(), {
    role: 'menuitemradio',
    'aria-checked': String(object === here),
    'data-search': object.kind,
    onclick: () => lookThroughAnother(object),
  })));
}

/** Has the bar look through another kind of record: at once for words already typed, and else for the next. */
function lookThroughAnother({ kind }) {
  const { words } = $('#form-quick-search').elements;

  searchChosen = kind;
  offerTheSearch();

  if (words.value.trim()) searchFromTheBar().catch((err) => toastFailure(err));
  else words.focus();
}

/**
 * Looks for what was typed on the bar, or opens the ticket whose whole number it is.
 * Nothing typed asks for nothing and puts the field in hand, which opens it where the bar
 * has room for its mark alone.
 */
async function searchFromTheBar() {
  const form = $('#form-quick-search');
  const object = objectToSearch();
  const typed = form.elements.words.value;
  const words = typed.trim();
  if (!words) return form.elements.words.focus();

  const newest = beginLoad(form);
  const ticket = await ticketNumbered(words);
  if (!newest()) return;

  // What was looked for is said by the search at its place from here on. Something typed
  // since is the next question.
  if (form.elements.words.value === typed) form.reset();
  showNavigationMenu(false);

  if (ticket) await goTo(`tickets/${ticket.id}`);
  else lookThrough(object, words);
}

/** The ticket whose whole number the words are, written as the screen or the subject of a mail writes it. */
async function ticketNumbered(words) {
  const hook = ticketName('').toLowerCase();
  const said = words.toLowerCase().replace(/^\[|\]$/g, '').trim();
  const number = said.startsWith(hook) ? said.slice(hook.length).trim() : said;
  if (!/^\d+$/.test(number) || !can('tickets:read')) return undefined;

  const found = await api(`/tickets?${new URLSearchParams({ q: number, limit: '200' })}`);

  return found?.items?.find((ticket) => ticket.number === number);
}

/** Looks for words in everything there is of one kind, and shows what is found at the place it is kept at. */
function lookThrough({ place, search, finds }, words) {
  if (finds) {
    finds(words);

    return;
  }

  const form = $(search);

  form.reset();
  form.elements.q.value = words;
  switchView(place, { filled: true });
  form.requestSubmit();
  form.closest('.card').scrollIntoView({ block: 'start' });
}

/** Wires the bar's own ways to a record, new or there already. */
function wireQuickBar() {
  const search = $('#form-quick-search');

  menuBehind($('#search-in'), $('#search-in-menu'));
  search.addEventListener('submit', (e) => {
    e.preventDefault();
    searchFromTheBar().catch((err) => toastFailure(err));
  });

  menuBehind($('#create-more'), $('#create-menu'));

  // The address of a form is followed as every link is. Where a form has none yet the link
  // leads to its place, which is what a press for a tab of its own opens.
  $('#create-here').addEventListener('click', (e) => {
    if (objectOnTheBar().address || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;

    e.preventDefault();
    beginWhatTheBarNames();
  });
}
