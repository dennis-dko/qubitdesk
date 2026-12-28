'use strict';

/*
 * The reader's own tickets, counted on the bar whatever screen is shown: those
 * they work on, those they watch and those they hold locked, still to do, and of
 * each how many hold an article they have yet to read. A number opens the ticket
 * list on what it counts.
 *
 * Read again whenever tickets change, as the list is, and moved into More's sheet
 * where a telephone's bar has no room for them - see placeTheAccount.
 */

/** The counted lists, by the name the server counts each under. The bar has room for a word, a list for its name. */
const TICKET_COUNTERS = [
  {
    key: 'owned',
    icon: { name: 'person', tone: 'blue' },
    query: `owner=me&${TO_DO}`,
    word: () => t('counter.owned', 'Mine'),
    label: () => t('counter.ownedList', 'My tickets'),
    news: () => t('counter.ownedNew', 'My tickets with new articles'),
  },
  {
    key: 'watched',
    icon: { name: 'eye', tone: 'violet' },
    query: `watched=true&${TO_DO}`,
    word: () => t('counter.watched', 'Watched'),
    label: () => t('counter.watchedList', 'My watched tickets'),
    news: () => t('counter.watchedNew', 'My watched tickets with new articles'),
  },
  {
    key: 'locked',
    icon: { name: 'lock', tone: 'orange' },
    query: `owner=me&locked=true&${TO_DO}`,
    word: () => t('counter.locked', 'Locked'),
    label: () => t('counter.lockedList', 'My locked tickets'),
    news: () => t('counter.lockedNew', 'My locked tickets with new articles'),
  },
];

/** What a counted list is asked for to show what is new in it alone. */
const withNews = (query) => `${query}&unread=true`;

/** Every list a number on the bar opens, by what finds it, for the list to be called what was pressed. */
const COUNTED_LISTS = TICKET_COUNTERS.flatMap(({ query, label, news }) => [
  { query, label },
  { query: withNews(query), label: news },
]);

/** Counts the reader's tickets and shows the numbers, or takes them away where nobody signed in works on tickets. */
async function loadTicketCounters() {
  const newest = beginLoad($('#ticket-counters'));
  const counted = me.authEnabled && can('tickets:read') ? await api('/tickets/counters') : null;
  if (!newest()) return;

  if (counted) redrawable('ticket-counters', () => drawTicketCounters(counted));
  else forgetTheTicketCounters();
}

/** Draws the counters, with the focus kept on the number that had it. */
function drawTicketCounters(counted) {
  const counters = $('#ticket-counters');
  const backToTheNumber = keepFocusIn(counters);

  counters.replaceChildren(...TICKET_COUNTERS.map((list) => ticketCounter(list, counted[list.key])));
  counters.hidden = false;
  sayWhatIsNew();

  backToTheNumber();
}

/**
 * Says with a dot on a telephone's More that something in its sheet is new: an article in one of
 * the counted lists, or something the reader was told.
 */
function sayWhatIsNew() {
  $('#dock-news').hidden = !$('#bar-lists :is(.counter-new, .counter-all.unread)');
}

/**
 * What a button on the bar shows of a list: its icon, a word where the bar has room for
 * one, in More's sheet its whole name, and how many there are in it.
 */
function listOnTheBar({ icon, word, label }, count) {
  return [
    iconOf(icon),
    ...(word ? [el('span', { class: 'counter-word', text: word() })] : []),
    el('span', { class: 'counter-name', text: label() }),
    el('strong', { text: fmtCount(count) }),
  ];
}

/** One counter: how many tickets are in its list, and over that, while there are any, how many hold something new. */
function ticketCounter({ icon, query, word, label, news }, { all, unread }) {
  const opens = (asked) => ({
    type: 'button',
    'data-tickets': asked,
    onclick: () => { showNavigationMenu(false); openTicketList(asked); },
  });
  const newOnes = `${news()}: ${fmtCount(unread)}`;

  return el('span', { class: 'counter' },
    el('button', { ...opens(query), class: 'counter-all', title: label() }, ...listOnTheBar({ icon, word, label }, all)),
    unread ? el('button', { ...opens(withNews(query)), class: 'counter-new', title: newOnes, 'aria-label': newOnes },
      el('span', { class: 'unread-mark', text: fmtCount(unread) })) : null);
}

/** Takes the counters away, with nothing of the last account's left in them. */
function forgetTheTicketCounters() {
  const counters = $('#ticket-counters');

  stopRedrawing('ticket-counters');
  counters.hidden = true;
  counters.replaceChildren();
  sayWhatIsNew();
}
