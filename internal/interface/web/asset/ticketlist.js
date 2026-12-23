'use strict';

/*
 * The ticket list: the tickets, and the teams with what stands in each.
 *
 * What the list shows is one query, the listing's own parameters, in
 * ticketsAsked. Every way of asking - a team, a kept search, the search's fields,
 * a tile or a bar of the overview - puts its query in the place of the last one
 * through askForTickets, and everything else is read off it: what the search's
 * fields hold, which team or search is marked, what the list is called. So no two
 * of them can say something different. The filter on the list's own card narrows
 * what was asked, and is emptied when something else is.
 */

/** What is still to do, which is what a team's list is asked for and what its numbers count. */
const TO_DO = 'unfinished=true';

/**
 * What the list can be asked for besides what its search has fields for: the
 * tickets of a customer, words in a title, and the order.
 */
const ASKED_WITHOUT_A_FIELD = ['contact', 'organisation', 'q', 'sort', 'order'];

/** The types of state a ticket is in once nobody has to do anything about it any more. */
const FINISHED_STATES = ['closed', 'removed', 'merged'];

/** The lists over the teams: what is still to do in the reader's own, and in every one they reach. */
const TEAM_LISTS = [
  {
    query: teamQuery('mine'),
    label: () => t('field.followed', 'My teams'),
    holds: (team) => team.followed,
  },
  { query: teamQuery(''), label: () => t('field.allTeams', 'All teams'), holds: () => true },
];

/** Where the lanes stand under each other, as app.css puts them. */
const LANES_STACKED = window.matchMedia('(max-width: 1000px)');

/**
 * What the list is asked for, or null for what it shows until somebody chooses.
 * An empty query is a choice as well: it finds every ticket the reader reaches,
 * finished ones among them.
 */
let ticketsAsked = null;

/**
 * The teams the reader reaches, as the server last counted them: the free and all
 * tickets still to do, and whether the team is one of their own.
 */
let ticketTeams = [];

/** Whether a mouse is over the list's rows, about to press one. */
let mouseOnTickets = false;

/**
 * What the list shows until somebody chooses: what is still to do in the reader's
 * own teams, or in every team they reach where they chose none as theirs.
 */
function usualTickets() {
  return (TEAM_LISTS.find((list) => ticketTeams.some(list.holds)) ?? TEAM_LISTS[1]).query;
}

/** What the list is asked for, without its own filter, its order and its page. */
function askedTickets() {
  return new URLSearchParams(ticketsAsked ?? usualTickets());
}

/**
 * Which tickets a query finds, as text that is the same for two finding the same:
 * its parameters by name, without the words in a title and the order, which the
 * reader changes in the list itself.
 */
function ticketsFoundBy(query) {
  return [...new URLSearchParams(query)]
    .filter(([name, value]) => value && !['q', 'sort', 'order'].includes(name))
    .map((pair) => pair.join('='))
    .sort()
    .join('&');
}

/** Whether the list shows what a query finds, whatever it is narrowed by further. */
function listShows(query) {
  const words = new URLSearchParams(query).get('q');

  return ticketsFoundBy(query) === ticketsFoundBy(askedTickets())
    && (!words || words === $('#form-ticket-narrow').elements.q.value.trim());
}

/**
 * A team's tickets still to do, as the list is asked for them: by the team's id,
 * "mine" for the reader's own teams, or nothing for every one.
 */
function teamQuery(team) {
  return team ? `queue=${team}&${TO_DO}` : TO_DO;
}

/** Every team's list with what it is called: the two over the teams, and each team's by where it stands. */
function teamLists() {
  const byId = new Map(cache.ticketQueues.map((queue) => [queue.id, queue]));

  return [
    ...TEAM_LISTS.map(({ query, label }) => ({ query, name: label() })),
    ...cache.ticketQueues.map((queue) => ({ query: teamQuery(queue.id), name: queuePath(queue, byId) })),
  ];
}

/**
 * The team's list that is shown, or in whose team words are looked for, finished
 * tickets among them. Nothing where the list was asked by anything further.
 */
function teamListAsked() {
  const asked = askedTickets();
  const further = [...asked.keys()].some((name) => !['queue', 'text', 'unfinished', 'sort', 'order'].includes(name));
  if (further) return undefined;

  const query = teamQuery(asked.get('queue'));

  return teamLists().find((list) => list.query === query);
}

/**
 * Looks for words in what a team's tickets say, the finished ones among them, or
 * in every team's where no list is given. Without words that team's list is back.
 */
function lookForWords(words, list) {
  const team = new URLSearchParams(list?.query).get('queue');
  if (!words) return showTickets(teamQuery(team));

  const query = new URLSearchParams({ text: words });
  if (team) query.set('queue', team);

  return showTickets(query.toString());
}

/** A query in the order the list shows tickets in: the newest first, unless it names another. */
function inListOrder(query) {
  if (!query.has('sort') && !query.has('order')) query.set('sort', 'created');

  return query;
}

/**
 * Asks the list for what a query finds, or with null for what it shows until
 * somebody chooses, from its first page on. The words in a title and the order go
 * where the reader can change them, the list's own filter and its headings, and
 * the rest where the search shows it. An order somebody chose holds until a query
 * brings one of its own. Refined, the list is still the one it was, asked more
 * closely: its filter holds, and so does which kept search it was asked by.
 */
function askForTickets(query, { refined = false } = {}) {
  const table = $('#table-tickets');
  const narrow = $('#form-ticket-narrow');
  const asked = new URLSearchParams(query ?? '');

  if (!refined) {
    narrow.reset();
    narrow.elements.q.value = asked.get('q') ?? '';
    asked.delete('q');
  }

  orderLike(table, asked);
  ticketsAsked = query === null ? null : asked.toString();
  if (!refined) takeInHand();

  firstPage(table);
  showInTheSearch(askedTickets());
  markWhatIsAsked();
}

/**
 * Shows the list on what its address says, as ticketsInTheAddress writes it. One
 * that shows it already is left as it stands, on the page it was on, because this
 * is how the list is come back to from a ticket. An address is whatever somebody
 * typed or kept, so what the list cannot be asked for is left out of it.
 */
async function showTicketsAt(said, how) {
  if (said === ticketsInTheAddress()) {
    switchView('tickets', how);
    return;
  }

  const asked = new URLSearchParams(said);
  const known = [...$('#form-ticket-filter').elements].map((field) => field.name).concat(ASKED_WITHOUT_A_FIELD);
  const query = new URLSearchParams([...asked].filter(([name, value]) => name && value && known.includes(name)));
  const { only } = $('#form-ticket-narrow').elements;

  askForTickets(query.toString() || null);
  if ([...only.options].some((option) => option.value === asked.get('only'))) only.value = asked.get('only');

  const newest = beginLoad($('#view-tickets'));
  await readTicketList();
  if (newest()) switchView('tickets', { ...how, filled: true });
}

/** Asks the list for other tickets and draws them; see askForTickets. */
function showTickets(query, how) {
  askForTickets(query, how);

  return loadTicketPage().catch((err) => toastFailure(err));
}

/**
 * Opens the ticket list on what a query finds, from whatever screen is shown, at
 * its top: arriving on the list reads it, and it may have been left further down
 * for a ticket of other tickets.
 */
function openTicketList(query) {
  const arriving = $('#view-tickets').hidden;

  askForTickets(query);
  switchView('tickets');
  window.scrollTo({ top: 0, left: 0, behavior: 'instant' });

  if (!arriving) loadTicketPage().catch((err) => toastFailure(err));

  seeTheTickets();
}

/**
 * Sorts the list by the heading that stands for the order a query asks for, and
 * takes that order out of the query. The newest first is the list's own order and
 * needs no heading; one no heading stands for - by the moment a ticket was
 * finished - stays in the query, and holds until a heading is pressed or the
 * search is changed.
 */
function orderLike(table, asked) {
  if (!asked.has('sort') && !asked.has('order')) return;

  const pager = pagerOf(table);
  const sort = asked.get('sort') ?? 'changed';
  const falling = asked.get('order') !== 'asc';

  // By its age a ticket stands the other way round than by when it was opened.
  const opened = sort === 'created';
  const key = opened ? 'age' : sort;
  const headings = cellsOf(table.tHead.rows[0]);
  const column = headings.findIndex((heading) => heading.dataset.sort === key);

  pager.sort = null;
  if (column < 0) return;

  asked.delete('sort');
  asked.delete('order');

  if (!opened || !falling) {
    pager.sort = { column, key, descending: falling !== (opened || headings[column].hasAttribute('data-sort-turned')) };
  }
}

/** What the list is asked for with the words in its own filter, in the order its headings stand for. */
function askedInOrder() {
  const query = askedTickets();
  const words = $('#form-ticket-narrow').elements.q.value.trim();
  const order = serverSort($('#table-tickets'));

  if (words) query.set('q', words);

  if (order) {
    query.set('sort', order.sort);
    query.set('order', order.order);
  }

  return query;
}

/**
 * What the list is asked with - its filter and its order in it, its page not -
 * which is what a search kept from it finds; or null where the filter asks for
 * what the list has ruled out already, the free ones among the locked, and no
 * ticket can be both.
 */
function ticketListQuery() {
  const query = askedInOrder();
  const only = $('#form-ticket-narrow').elements.only.value;

  if (only) {
    const [name, value] = only.split('=');
    const asked = query.get(name);
    const mine = value === 'me' && asked === String(me.user?.id);

    if (asked !== null && asked !== value && !mine) return null;

    query.set(name, value);
  }

  return inListOrder(query);
}

/**
 * What the list shows, as its address says it: what it is asked for with its own
 * filter, whose choice stays a choice of the filter, and its order. Nothing for
 * the list as it opens, whoever opens it - so that every ticket there is, which
 * is asked for with nothing either, is named by its order.
 */
function ticketsInTheAddress() {
  const query = askedInOrder();
  const only = $('#form-ticket-narrow').elements.only.value;

  if (only) query.set('only', only);
  if (ticketsAsked === null && query.toString() === usualTickets()) return '';

  return (query.toString() ? query : inListOrder(query)).toString();
}

// ------------------------------------------------------------------ the rows

/**
 * Reads the page of tickets the list is on, and draws it. What the server refuses
 * to look for, which an address can ask, is not asked again with every change:
 * the list is as it opens then.
 */
async function loadTicketPage() {
  const table = $('#table-tickets');
  const newest = beginLoad(table);
  const query = ticketListQuery();
  let page;

  try {
    page = query && await api(`/tickets?${serverPageQuery(table, query)}`);
  } catch (err) {
    if (err.status !== 400 || ticketsAsked === null || !newest()) throw err;

    toastFailure(err);
    askForTickets(null);
    await loadTicketPage();

    return;
  }

  if (!newest()) return;

  const queues = new Map(cache.ticketQueues.map((queue) => [queue.id, queue]));
  const headings = cellsOf(table.tHead.rows[0]);
  const tickets = page?.items ?? [];
  const total = page?.totalCount ?? 0;
  const backToTheRow = keepFocusIn(table.tBodies[0]);
  const backUnderTheirLines = keepPreviews(table.tBodies[0]);

  // A ticket's number stands under the installation's own word for one.
  $('#ticket-number-heading').firstChild.data = configValue('Ticket::Hook') ?? '';

  for (const ticket of tickets) {
    rememberAgent(ticket.ownerId, ticket.ownerName);
    rememberAgent(ticket.responsibleId, ticket.responsibleName);
  }

  fillTable(table.tBodies[0], tickets.map((ticket) => ticketRow(ticket, headings, queues)), headings.length, nothingListed());
  backUnderTheirLines();
  pagedOnServer(table, total);
  backToTheRow();
  sayWhatIsListed(total);
  sayWhatIsAskedOf('tickets');
}

/** Why the list is empty, in words. */
function nothingListed() {
  return askedTickets().get('queue') === 'mine' && !ticketTeams.some((team) => team.followed)
    ? t('ticket.noFollowed', 'None of the teams is yours yet. You choose them under My account, with what you are told.')
    : t('ticket.empty', 'No tickets.');
}

/**
 * Remembers which link or button of a list the focus is on, by the data it carries,
 * and hands back how it is put there again - or back on what held it, where that was
 * put back itself. The list is drawn anew by itself whenever tickets change, which
 * would send somebody going through it by the keyboard back to the top of the page.
 */
function keepFocusIn(list) {
  const held = list.contains(document.activeElement) ? document.activeElement : null;
  const said = JSON.stringify(held?.dataset);
  const drawnAnew = () => $$('a, button', list).find((control) => JSON.stringify(control.dataset) === said);

  return () => {
    if (held) (held.isConnected ? held : drawnAnew())?.focus({ preventScroll: true });
  };
}

/**
 * What the list says about a ticket, by the name of the column: the word its
 * heading sorts it by, or the heading's data-column where it does not sort. The
 * cells of a row follow the headings, whichever there are.
 */
const TICKET_CELLS = {
  priority: (ticket) => {
    const priority = cache.priorities.find((candidate) => candidate.id === ticket.priorityId);

    return el('td', {}, priority ? prioritySign(priority) : null);
  },
  unread: (ticket) => el('td', {}, ticket.unread ? unreadSign(ticket.unread) : null),
  watching: (ticket) => el('td', {}, ticket.watching
    ? signInWords({ name: 'eye', tone: 'violet' }, t('ticket.youWatch', 'You watch it'))
    : null),
  number: (ticket) => el('td', { class: 'text' }, ticketLink(ticket.id, ticket.number)),
  title: (ticket) => el('td', { class: 'text' },
    ticket.escalated ? el('span', { class: 'escalated', text: t('sla.overdue', 'overdue') }) : null,
    ticket.title),
  state: (ticket) => {
    const state = cache.states.find((candidate) => candidate.id === ticket.stateId);

    return el('td', {}, state ? statusBadge(state) : `#${ticket.stateId}`);
  },
  locked: (ticket) => el('td', {}, ticket.locked
    ? signInWords({ name: 'lock', tone: 'orange' }, t('ticket.lockedOnly', 'locked'))
    : signInWords({ name: 'unlock', tone: 'grey' }, t('ticket.freeOnly', 'free'))),
  queue: (ticket, queues) => {
    const queue = queues.get(ticket.queueId);

    return el('td', { class: 'text', title: queue ? queuePath(queue, queues) : null },
      iconOf(queue?.icon),
      queue?.name ?? `#${ticket.queueId}`);
  },
  responsible: (ticket) => namedOrNobody(ticket.responsibleName),
  owner: (ticket) => namedOrNobody(ticket.ownerName),
  organisation: (ticket) => {
    const [first, contact] = [ticket.organisationName, ticket.contactName].filter(Boolean);
    const cell = namedOrNobody(first);
    if (contact) cell.append(el('span', { class: 'muted under', text: contact }));

    return cell;
  },
  changed: (ticket) => el('td', { title: fmtMoment(ticket.updatedAt), text: fmtRecently(ticket.updatedAt) }),
  age: (ticket) => el('td', { title: fmtMoment(ticket.createdAt), text: fmtAge(ticket.createdAt) }),
  preview: (ticket) => previewCell(ticket),
};

/** A name as a cell, or a dash where there is nobody to name. */
function namedOrNobody(name) {
  return el('td', { class: name ? 'text' : 'text nobody', text: name || '–' });
}

/**
 * One ticket as a row of the list, a cell under each heading, opened by a press
 * anywhere on it. One nobody has to do anything about any more stands paler.
 */
function ticketRow(ticket, headings, queues) {
  const state = cache.states.find((candidate) => candidate.id === ticket.stateId);
  const kinds = [ticket.unread && 'unread', FINISHED_STATES.includes(state?.type) && 'finished'].filter(Boolean);

  return el('tr', { class: ['opens', ...kinds].join(' '), onclick: (e) => openFromTheRow(e, ticket.id) },
    ...headings.map((heading) => {
      const column = heading.dataset.sort ?? heading.dataset.column;
      const cell = TICKET_CELLS[column](ticket, queues);

      cell.dataset.column = column;
      cell.dataset.label = heading.textContent.trim();

      return cell;
    }));
}

/** Opens a row's ticket where it was pressed beside its number, unless words are being marked there to be copied. */
function openFromTheRow(e, id) {
  if (e.target.closest('a, button') || String(window.getSelection())) return;

  openTicket(id);
}

/** An icon that stands for words of its own, which a pointer and a screen reader are told. */
function signInWords(icon, words, ...beside) {
  return el('span', { class: 'sign-alone', role: 'img', 'aria-label': words, title: words }, iconOf(icon), ...beside);
}

/**
 * A priority as a column too narrow for its name shows it: its icon and the number
 * its name begins with, or the name where it has neither.
 */
function prioritySign(priority) {
  const name = priorityName(priority.name);
  const [number] = name.match(/^\d+/) ?? [''];

  return number || priority.icon ? signInWords(priority.icon, name, number) : name;
}

/** How many of a ticket's articles the reader has yet to read, as a round mark. */
function unreadSign(count) {
  const words = count === 1
    ? t('ticket.unreadOne', '1 unread article')
    : fillIn(t('ticket.unreadCount', '{0} unread articles'), [fmtCount(count)]);

  return el('span', { class: 'unread-mark', role: 'img', 'aria-label': words, title: words, text: fmtCount(count) });
}

/** A moment as briefly as it can be told: its time today and yesterday, and the day with it before that. */
function fmtRecently(iso) {
  const zone = readerZone();
  const today = dayAndTimeIn(new Date().toISOString(), zone).day;
  const yesterday = new Date(Date.parse(today) - 86_400_000).toISOString().slice(0, 10);
  const { day } = dayAndTimeIn(iso, zone);

  if (day !== today && day !== yesterday) return fmtMoment(iso);

  const time = new Intl.DateTimeFormat(activeLocale(), { hour: '2-digit', minute: '2-digit', timeZone: zone })
    .format(new Date(iso));

  return day === today ? time
    : `${new Intl.RelativeTimeFormat(activeLocale(), { numeric: 'auto' }).format(-1, 'day')}, ${time}`;
}

/** How long ago a moment was, in the two largest units it fills. */
function fmtAge(iso) {
  const minutes = Math.max(0, Math.floor((Date.now() - new Date(iso)) / 60_000));
  const parts = [
    [Math.floor(minutes / 1440), t('unit.days', 'd')],
    [Math.floor((minutes % 1440) / 60), t('unit.hours', 'h')],
    [minutes % 60, t('unit.minutes', 'min')],
  ];
  const largest = parts.findIndex(([count]) => count > 0);

  return (largest < 0 ? parts.slice(-1) : parts.slice(largest, largest + 2))
    .map(([count, unit]) => `${fmtCount(count)} ${unit}`)
    .join(' ');
}

/**
 * Says over the list what it shows and how many tickets that is. Written only
 * where that has changed, because a screen reader reads it out.
 */
function sayWhatIsListed(total) {
  const tickets = total === 1
    ? t('ticket.countOne', '1 ticket')
    : fillIn(t('ticket.count', '{0} tickets'), [fmtCount(total)]);
  const said = `${listedAs()} · ${tickets}`;
  const over = $('#ticket-list-said');
  const asked = askedTickets();

  if (over.textContent !== said) over.textContent = said;

  // Words looked for in one team, or in the reader's own, can be looked for in every one.
  $('#ticket-search-wider').hidden = !(asked.has('text') && asked.has('queue') && teamListAsked());
}

/**
 * What the list shows, in words: the team, the kept search, the counter on the bar
 * or the overview's tile that asks for it, or that it was searched for and in which
 * team.
 */
function listedAs() {
  const asked = [...teamLists(), ...cache.savedSearches, ...COUNTED_LISTS, ...OVERVIEW_TILES]
    .find(({ query }) => listShows(query));
  if (asked) return asked.name ?? asked.label();

  const found = t('ticket.found', 'Search result');
  const team = askedTickets().has('queue') ? teamListAsked() : undefined;

  return team ? `${found} · ${team.name}` : found;
}

// ------------------------------------------------------------------ the teams

/** Counts what stands in the teams, and draws them. */
async function loadTicketTeams() {
  const newest = beginLoad($('#ticket-teams'));
  const counted = await api('/tickets/queues');
  if (!newest()) return;

  ticketTeams = counted?.items ?? [];
  drawTicketTeams();

  // Which list is the usual one follows from the teams.
  if (ticketsAsked === null) showInTheSearch(askedTickets(), { words: false });
}

/**
 * Draws the teams as the tree they are, under the two lists over them, each with
 * its own tickets still to do: what stands in a team below another is that team's.
 * A team out of use stays in the tree for as long as something is to do in it.
 */
function drawTicketTeams() {
  const list = $('#ticket-teams');
  const byId = new Map(cache.ticketQueues.map((queue) => [queue.id, queue]));
  const numbers = new Map(ticketTeams
    .filter(({ queueId, all }) => byId.get(queueId)?.valid || all > 0)
    .map((team) => [team.queueId, team]));

  // What stands under a team that is not shown stands at the top.
  const teams = cache.ticketQueues.filter((queue) => numbers.has(queue.id))
    .sort((a, b) => a.name.localeCompare(b.name));
  const below = (parent) => teams
    .filter((queue) => (numbers.has(queue.parentId) ? queue.parentId : null) === parent)
    .map((queue) => teamItem(queue, numbers.get(queue.id), below(queue.id)));

  const backToTheTeam = keepFocusIn(list);
  const holding = teams.filter((queue) => teams.some((other) => other.parentId === queue.id));

  list.replaceChildren(...TEAM_LISTS.map(({ query, label, holds }) => {
    const sum = (which) => ticketTeams.filter(holds).reduce((so, team) => so + team[which], 0);
    const pick = lanePick(query, label(), teamNumbers({ free: sum('free'), all: sum('all') }));

    // Where one team alone has teams below it, its own button folds them all.
    return el('li', {}, query === teamQuery('') && holding.length > 1
      ? el('div', { class: 'lane-row' }, pick, foldOfEveryTeam(holding.map((queue) => queue.id)))
      : pick);
  }), ...below(null));

  sayWhatFoldsEveryTeam();
  markWhatIsAsked();
  backToTheTeam();
}

/** A team in the tree, with the teams below it under it, which fold away. */
function teamItem(queue, numbers, below) {
  const pick = lanePick(teamQuery(queue.id), queue.name, teamNumbers(numbers), queue.icon);
  if (!below.length) return el('li', {}, pick);

  const list = el('ul', { class: 'lane-list', id: `teams-below-${queue.id}` }, ...below);
  const fold = el('button', {
    type: 'button',
    class: 'lane-fold',
    'aria-controls': list.id,
    'aria-label': fillIn(t('ticket.teamsBelow', 'The teams below {0}'), [queue.name]),
    'data-fold': String(queue.id),
    onclick: () => foldTeams([queue.id], !list.hidden),
  });

  list.hidden = foldedTeams().includes(queue.id);
  fold.setAttribute('aria-expanded', String(!list.hidden));

  return el('li', {}, el('div', { class: 'lane-row' }, pick, fold), list);
}

/**
 * The button on the line of every team, which folds the teams below all of them
 * away with one press, and out again once none of them is out.
 */
function foldOfEveryTeam(ids) {
  return el('button', {
    type: 'button',
    class: 'lane-fold',
    'aria-label': t('ticket.teamsBelowEvery', 'The teams below every team'),
    'data-fold': 'every',
    onclick: (e) => foldTeams(ids, e.currentTarget.getAttribute('aria-expanded') === 'true'),
  });
}

/** Says on the button that folds every team whether one is out, and what a press does. */
function sayWhatFoldsEveryTeam() {
  const every = $('#ticket-teams [data-fold="every"]');
  if (!every) return;

  const out = $$('#ticket-teams .lane-fold:not([data-fold="every"])').some((fold) => fold.getAttribute('aria-expanded') === 'true');

  every.setAttribute('aria-expanded', String(out));
  every.title = out ? t('ticket.foldEvery', 'Fold every team away') : t('ticket.unfoldEvery', 'Fold every team out');
}

/** What stands in a team: the tickets still to do that are free, and all of them. */
function teamNumbers({ free, all }) {
  const words = fillIn(t('ticket.teamNumbers', '{0} free, {1} in all'), [fmtCount(free), fmtCount(all)]);

  return el('span', { class: 'lane-count', title: words },
    el('span', { 'aria-hidden': 'true', text: `${fmtCount(free)} | ${fmtCount(all)}` }),
    el('span', { class: 'visually-hidden', text: words }));
}

/** Where this browser keeps which teams the reader folded away, per account as a table's page size is. */
function foldedTeamsKey() {
  return `qubitdesk_foldedteams_${me.user?.id ?? 0}`;
}

/** The teams whose teams below are folded away. */
function foldedTeams() {
  try {
    const kept = JSON.parse(localStorage.getItem(foldedTeamsKey()));

    return Array.isArray(kept) ? kept : [];
  } catch {
    return [];
  }
}

/** Folds the teams below some away, or out again, and keeps it so for the next visit. */
function foldTeams(ids, away) {
  const folded = foldedTeams().filter((id) => !ids.includes(id));

  try {
    localStorage.setItem(foldedTeamsKey(), JSON.stringify(away ? [...folded, ...ids] : folded));
  } catch {
    // Storage that refuses costs the next visit the choice.
  }

  for (const id of ids) {
    $(`#teams-below-${id}`).hidden = away;
    $(`.lane-fold[data-fold="${id}"]`).setAttribute('aria-expanded', String(!away));
  }

  sayWhatFoldsEveryTeam();
}

/** One thing to ask the tickets by: what it asks for, what it is called and what stands beside its name. */
function lanePick(query, name, beside = null, icon = null) {
  return el('button', {
    type: 'button',
    class: 'lane-pick',
    'data-tickets': query,
    onclick: () => pickTickets(query),
  }, iconOf(icon), el('span', { class: 'lane-name', text: name }), beside);
}

/** Marks the kept search the list shows, and the team whose tickets it shows or looks for words in. */
function markWhatIsAsked() {
  const team = teamListAsked()?.query;

  for (const pick of $$('.lane-pick')) {
    const { tickets } = pick.dataset;

    pick.setAttribute('aria-current', String(tickets === team || listShows(tickets)));
  }
}

/** Shows the tickets of what was picked. */
function pickTickets(query) {
  seeTheTickets();
  showTickets(query);
}

/**
 * Brings the tickets into view where the lanes stand under each other, with the
 * lanes to pick from folded away over them: a tree of teams alone pushed the
 * tickets off a telephone's screen.
 */
function seeTheTickets() {
  if (!LANES_STACKED.matches) return;

  foldTheLanes(true);
  $('#ticket-list-card').scrollIntoView({ block: 'start' });
}

/** Folds the cards to pick from away, or out again. */
function foldTheLanes(away) {
  for (const card of $$('.lane-card')) card.open = !away;
}

// -------------------------------------------------------------- the whole list

/** Reads the list again as it stands: what the teams hold, and the tickets shown. */
async function readTicketList() {
  if (!can('tickets:read')) return;

  // Which list is the usual one is known once the teams have been counted.
  await loadTicketTeams();
  await loadTicketPage();
}

/**
 * Reads the list again because tickets changed, while it is on screen - it is read
 * as somebody arrives on it anyway. What the teams hold at once, and the rows once
 * no mouse is over them: a ticket put in above the one somebody is about to press
 * would open another.
 */
function ticketListChanged() {
  if ($('#view-tickets').hidden || !can('tickets:read')) return;

  const reading = mouseOnTickets ? loadTicketTeams() : readTicketList();
  reading.catch((err) => toastFailure(err));

  if (mouseOnTickets) $('#table-tickets').dataset.behind = '';
}

/** Puts the list back to how it opens, for whoever signs in next, with no team of the last account left in it. */
function forgetTheTicketList() {
  ticketsAsked = null;
  ticketTeams = [];
  previewsOut.clear();

  $('#ticket-teams').replaceChildren();
  $('#ticket-list-said').textContent = '';
}

/** Wires the list, its own filter and the teams it is asked by. */
function wireTicketList() {
  const narrow = $('#form-ticket-narrow');
  const rows = $('#table-tickets');

  const again = () => loadTicketPage().catch((err) => toastFailure(err));
  const narrowed = () => { firstPage(rows); again(); };

  SERVER_PAGE_LOADERS['table-tickets'] = again;

  narrow.addEventListener('submit', (e) => { e.preventDefault(); narrowed(); });
  narrow.elements.only.addEventListener('change', narrowed);

  let typing;
  narrow.elements.q.addEventListener('input', () => {
    clearTimeout(typing);
    typing = setTimeout(narrowed, 300);
  });

  rows.addEventListener('pointerenter', (e) => { mouseOnTickets = e.pointerType === 'mouse'; });
  rows.addEventListener('pointerleave', () => {
    mouseOnTickets = false;
    if (!('behind' in rows.dataset)) return;

    delete rows.dataset.behind;
    again();
  });

  foldTheLanes(LANES_STACKED.matches);
  LANES_STACKED.addEventListener('change', () => foldTheLanes(LANES_STACKED.matches));
}
