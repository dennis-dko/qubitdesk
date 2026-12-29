'use strict';

/*
 * The search over the ticket list: its criteria, and the searches kept from it.
 *
 * What is asked is the list's to say, in ticketlist.js. The criteria are filled
 * from it, whoever asked, and a search is kept from it rather than from what the
 * criteria hold, so what is kept finds what the list shows.
 */

/**
 * What agents are called, by id, as far as a list or a chart has said it: the
 * search writes a name where it is asked for a colleague's tickets.
 */
const agentNames = new Map();

/**
 * Which of the agent's own searches the list was asked by, by its id, while the
 * criteria are refined: keeping what the list shows offers its place first.
 */
let searchInHand = 0;

/** Remembers what an agent is called; see agentNames. */
function rememberAgent(id, name) {
  if (id && name) agentNames.set(id, name);
}

/**
 * Fills the search's choices with every value tickets can carry, retired ones
 * included: a ticket keeps a retired state or priority, and the search has to be
 * able to find it by one.
 */
function fillTicketSearch() {
  const fields = $('#form-ticket-filter').elements;
  const any = { placeholder: t('ticket.any', 'any'), labelKey: 'label', valueKey: 'value' };
  const offered = (entries, nameOf) => entries.map((entry) => ({ value: String(entry.id), label: nameOf(entry.name) }));

  fillSelect(fields.queue,
    [{ value: 'mine', label: t('field.followed', 'My teams') }, ...queueChoices(cache.ticketQueues)],
    { ...any, placeholder: t('ticket.allQueues', 'every team') });
  fillSelect(fields.state, offered(cache.states, statusName), any);
  fillSelect(fields.priority, offered(cache.priorities, priorityName), any);
  fillSelect(fields.type, offered(cache.types, ticketTypeName), any);
  fillSelect(fields.serviceLevel, offered(cache.levels, (name) => name), any);

  // The words stay as they are: they may still be being typed.
  showInTheSearch(askedTickets(), { words: false });
}

/** Shows a query in the search's fields, its words as well unless words says otherwise. */
function showInTheSearch(query, { words = true } = {}) {
  for (const field of $('#form-ticket-filter').elements) {
    if (!field.name || (field.name === 'text' && !words)) continue;

    const value = query.get(field.name) ?? '';

    if (field.type === 'checkbox') field.checked = value === 'true';
    else if (field.type === 'date') { if (field.value !== value) setDateField(field, value); }
    else if (field.tagName === 'SELECT') chooseInTheSearch(field, value);
    else field.value = value;
  }
}

/**
 * Chooses a value in one of the search's lists, and offers it for as long as it is
 * asked for where the list does not: several teams at once, or a colleague's
 * tickets, which a kept search and a bar of a chart ask for.
 */
function chooseInTheSearch(select, value) {
  select.querySelector('[data-passing]')?.remove();

  if (value && ![...select.options].some((option) => option.value === value)) {
    select.append(el('option', {
      value, 'data-passing': '', text: value.split(',').map((one) => searchedInWords(select.name, one)).join(', '),
    }));
  }

  select.value = value;
}

/** One value the search is asked for, in words. */
function searchedInWords(by, value) {
  if (value === 'mine') return t('field.followed', 'My teams');

  const id = Number(value);
  if (by === 'serviceLevel') return cache.levels.find((level) => level.id === id)?.name ?? `#${value}`;

  return breakdownLabel(by, { id, name: agentNames.get(id) });
}

/** What the search's fields ask for: what is typed and chosen, and nothing else. */
function searchedTickets() {
  const query = new URLSearchParams();

  for (const field of $('#form-ticket-filter').elements) {
    const value = field.type === 'checkbox' ? (field.checked ? 'true' : '') : field.value.trim();

    if (field.name && value) query.set(field.name, value);
  }

  return query;
}

/** Shows the search's criteria, or puts them away. */
function showTheCriteria(open) {
  $('#ticket-search').hidden = !open;
  $('#ticket-search-more').setAttribute('aria-expanded', String(open));
}

// ------------------------------------------------------- the searches kept

/** Reads the searches the agent kept and those the other agents share, and draws them. */
async function loadSavedSearches() {
  const newest = beginLoad($('#ticket-saved'));
  const kept = await api('/me/ticket-searches');
  if (!newest()) return;

  cache.savedSearches = (kept?.items ?? []).sort((a, b) => savedSearchName(a).localeCompare(savedSearchName(b)));
  redrawable('saved-searches', drawSavedSearches);
}

/** Draws the searches kept, the agent's own before those shared with them: beside the list, and on the bar from every screen. */
function drawSavedSearches() {
  const groups = [
    { said: t('ticket.mySearches', 'My searches'), searches: cache.savedSearches.filter((search) => search.mine) },
    { said: t('ticket.sharedSearches', 'Shared searches'), searches: cache.savedSearches.filter((search) => !search.mine) },
  ].filter(({ searches }) => searches.length);

  drawTheSearchesBesideTheList(groups);
  drawFavourites(groups);
}

/** What says that no search is kept, and how one is. */
const noSearchKept = () => t('ticket.noneSaved', 'None yet. A search is kept in the ticket list, under its criteria.');

function drawTheSearchesBesideTheList(groups) {
  const list = $('#ticket-saved');
  const backToTheSearch = keepFocusIn(list);

  if (rowMenuOpen && list.contains(rowMenuOpen.menu)) closeRowMenu();

  list.replaceChildren(...groups.flatMap(({ said, searches }) => [
    el('li', { class: 'lane-group', text: said }), ...searches.map(savedSearchItem),
  ]));
  if (!groups.length) list.append(el('li', { class: 'muted', text: noSearchKept() }));

  markTheListAsked();
  backToTheSearch();
}

/** Offers the searches kept on the bar, each showing its tickets in the list from whatever screen is on show. */
function drawFavourites(groups) {
  const open = $('#favourites-open');
  const menu = $('#favourites-menu');
  const label = () => t('favourite.title', 'Favourites');

  if (rowMenuOpen?.menu === menu) closeRowMenu({ focus: true });

  open.title = label();
  open.setAttribute('aria-label', `${label()}: ${fmtCount(cache.savedSearches.length)}`);
  open.replaceChildren(...listOnTheBar({ icon: { name: 'star', tone: 'yellow' }, label }, cache.savedSearches.length));

  menu.setAttribute('aria-label', label());
  menu.replaceChildren(...groups.map(({ said, searches }) => barGroup(said, searches.map(favouriteLine))));
  if (!groups.length) menu.append(el('p', { class: 'row-menu-none', text: noSearchKept() }));
}

/** One kept search as a line of the favourites. */
function favouriteLine(search) {
  return el('button', {
    type: 'button',
    class: 'link',
    role: 'menuitem',
    tabindex: '-1',
    'data-tickets': search.query,
    onclick: () => { showNavigationMenu(false); openTicketList(search.query); },
  }, spriteIcon('icon-search'), el('span', { class: 'row-menu-name', text: savedSearchName(search) }));
}

/** What a kept search is called, one of another agent's with whose it is. */
function savedSearchName({ mine, ownerName, name }) {
  return mine ? name : `(${ownerName}) - ${name}`;
}

/** A kept search to show the tickets of, the agent's own with what can be done to it. */
function savedSearchItem(search) {
  if (!search.mine) return el('li', {}, lanePick(search.query, { name: savedSearchName(search) }, pickTickets));

  const row = el('div', { class: 'lane-row' }, lanePick(search.query, {
    name: search.name,
    beside: search.shared ? el('span', { class: 'lane-count', text: t('ticket.shared', 'shared') }) : null,
  }, pickTickets));
  const [more, menu] = rowMenu(row, [
    el('button', {
      class: 'link',
      'data-action': 'edit',
      text: t('action.edit', 'edit'),
      onclick: () => editSavedSearch(search),
    }),
    deleteButton({
      label: `${t('entity.search', 'Saved search')} "${search.name}"`,
      path: `/me/ticket-searches/${search.id}`,
      message: t('ticket.savedSearchDeleted', 'Saved search deleted.'),
      after: savedSearchesChanged,
      things: THINGS.searches,
    }),
  ]);

  more.dataset.search = String(search.id);
  row.append(more, menu);

  return el('li', {}, row);
}

/** Reads the kept searches again after one changed, and the list with them, which says by which it is asked. */
async function savedSearchesChanged() {
  await loadSavedSearches();
  await loadTicketPage();
}

/** Remembers which of the agent's own searches the list shows, where it is one of them; see searchInHand. */
function takeInHand() {
  searchInHand = cache.savedSearches.find((search) => search.mine && listShows(search.query))?.id ?? 0;
}

/** Opens the window that keeps what the list shows, offering the place of the search it was asked by. */
function saveWhatIsListed() {
  startCreating($('#form-ticket-saved'), resetSavedSearchForm, $('#ticket-saved-cancel'));

  const search = cache.savedSearches.find((kept) => kept.id === searchInHand);
  if (search) nameTheSearch(search);
}

/** Opens one of the agent's searches to be called or shared differently. What it finds stays as it is. */
function editSavedSearch(search) {
  const form = $('#form-ticket-saved');

  form.elements.id.value = String(search.id);
  swapTheLabel($('#ticket-saved-form-title'), 'ticket.editSearch', 'Change the saved search');
  swapTheLabel($('#ticket-saved-hint'), 'ticket.editSearchHint',
    'What it finds is changed by choosing it, changing the criteria and saving them under its name.');
  correctInAWindow(form, resetSavedSearchForm, $('#ticket-saved-cancel'));
  nameTheSearch(search);
}

/** Puts a search's name and whether it is shared into the window, the name marked to be typed over. */
function nameTheSearch({ name, shared }) {
  const form = $('#form-ticket-saved');

  form.elements.name.value = name;
  form.elements.shared.checked = shared;
  form.elements.name.focus();
  form.elements.name.select();
}

/** Puts the window back to keeping what the list shows, and closes it. */
function resetSavedSearchForm() {
  const form = $('#form-ticket-saved');

  form.reset();
  form.elements.id.value = '';
  $('#ticket-saved-cancel').hidden = true;
  swapTheLabel($('#ticket-saved-form-title'), 'ticket.saveSearch', 'Save this search');
  swapTheLabel($('#ticket-saved-hint'), 'ticket.saveHint',
    "What the list shows now is what is kept, its filter and its order included. Under the name of one of your searches it takes that one's place.");
  closeFormPopup(form);
}

/**
 * Saves the window: what the list shows, as a new search or in the place of the
 * agent's own of that name, which is asked first unless the list was asked by that
 * one; or what a search opened to be changed is called and whom it is shared with.
 */
async function keepSearch(form) {
  const kept = { name: form.elements.name.value.trim(), shared: form.elements.shared.checked };
  const opened = Number(form.elements.id.value);
  const replaced = opened ? null : cache.savedSearches.find((search) => search.mine
    && search.name.toLowerCase() === kept.name.toLowerCase());

  if (replaced && replaced.id !== searchInHand && !await confirmDialog({
    title: t('ticket.replaceSearch', 'Replace the saved search?'),
    text: fillIn(t('ticket.replaceSearchText',
      'You have a search called "{0}" already. It would find what the list shows now instead.'), [replaced.name]),
    confirmLabel: t('ticket.replaceSearchConfirm', 'Replace it'),
  })) return;

  if (!opened) kept.query = (ticketListQuery() ?? askedTickets()).toString();

  const id = opened || replaced?.id;
  const path = id ? `/me/ticket-searches/${id}` : '/me/ticket-searches';

  await saveForm(form, () => api(path, { method: id ? 'PUT' : 'POST', body: JSON.stringify(kept) }),
    t('ticket.searchSaved', 'Search saved.'), async () => {
      resetSavedSearchForm();
      await loadSavedSearches();
      if (!opened) askForTickets(kept.query);
      await loadTicketPage();
    });
}

/** Puts the search back to how it opens, for whoever signs in next, with nothing the last account kept or asked left in it. */
function forgetTheTicketSearch() {
  agentNames.clear();
  cache.savedSearches = [];
  searchInHand = 0;

  $('#ticket-saved').replaceChildren();
  $('#favourites-open').replaceChildren();
  $('#favourites-menu').replaceChildren();
  $$('#form-ticket-filter [data-passing]').forEach((option) => option.remove());
  resetSavedSearchForm();
  showTheCriteria(false);
}

/** Wires the search and the searches kept from it. */
function wireTicketSearch() {
  const search = $('#form-ticket-filter');
  const saved = $('#form-ticket-saved');

  // The words are asked for once they are sent, in the team marked beside the
  // list, and a criterion as it is chosen. What cannot be seen is not asked: put
  // away, the criteria of the list before would have narrowed a search for a
  // number to the state or the priority they were left at.
  search.addEventListener('submit', (e) => {
    e.preventDefault();

    if ($('#ticket-search').hidden) lookForWords(search.elements.text.value.trim(), teamListAsked());
    else showTickets(searchedTickets().toString(), { refined: true });

    // Sent by its button or by Enter, rather than because the box was emptied.
    if (e.submitter) seeWhatWasPicked($('#ticket-list-card'));
  });
  search.addEventListener('change', (e) => {
    if (e.target !== search.elements.text) showTickets(searchedTickets().toString(), { refined: true });
  });
  search.elements.text.addEventListener('input', () => {
    if (!search.elements.text.value && askedTickets().has('text')) search.requestSubmit();
  });

  // The button goes once it was pressed, and the focus to what it changed.
  $('#ticket-search-wider').addEventListener('click', () => {
    $('#ticket-list-title').focus({ preventScroll: true });
    lookForWords(askedTickets().get('text'));
  });

  $('#ticket-search-more').addEventListener('click', () => showTheCriteria($('#ticket-search').hidden));
  $('#ticket-search-clear').addEventListener('click', () => showTickets(null));

  menuBehind($('#favourites-open'), $('#favourites-menu'));
  $('#ticket-saved-new').addEventListener('click', saveWhatIsListed);
  saved.addEventListener('submit', (e) => { e.preventDefault(); keepSearch(saved); });
  $('#ticket-saved-cancel').addEventListener('click', resetSavedSearchForm);
}
