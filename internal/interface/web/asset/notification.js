'use strict';

/*
 * What the reader is told while they work: behind the bell on the bar of every screen the
 * latest of it, under My account all of it, and what they chose about being told.
 *
 * Told by the notifications an administrator set up, about the tickets around the reader,
 * and asked for again whenever a ticket changes, as the counters are.
 */

/** How many of the latest the bell holds. The card under My account goes further back. */
const TOLD_AT_THE_BELL = 20;

/** What the reader was told before anything was asked, and once they have signed out: nothing. */
const nothingTold = () => ({ items: [], unread: 0 });

/** Reads the latest of what the reader was told and draws the bell with it, and all of it again while that is on show. */
async function loadTold() {
  if (!me.authEnabled || !can('tickets:read')) return forgetWhatWasTold();

  const newest = beginLoad($('#told'));
  const told = await api(`/me/notifications?limit=${TOLD_AT_THE_BELL}`);
  if (!newest()) return;

  cache.told = told;
  redrawable('told', drawTheBell);

  if (!$('#view-settings').hidden) await loadEverythingTold();
}

/**
 * Draws the bell with how much the reader has not read, and behind it the latest of what
 * they were told. While it is open it stays open where it was, with the focus on the line
 * that had it, or on the first once that line is one of the latest no more: any ticket
 * anybody changes has it drawn again.
 */
function drawTheBell() {
  const { items, unread } = cache.told;
  const open = $('#told-open');
  const menu = $('#told-menu');
  const label = () => t('notify.title', 'Notifications');
  const wasWalked = menu.contains(document.activeElement);
  const backToTheLine = keepFocusIn(menu);

  open.title = label();
  open.setAttribute('aria-label', `${label()}: ${fmtCount(unread)}`);
  open.replaceChildren(...listOnTheBar({ icon: { name: 'bell', tone: unread ? 'blue' : 'grey' }, label }, unread));
  open.classList.toggle('unread', unread > 0);

  menu.setAttribute('aria-label', label());
  menu.replaceChildren(...(items.length ? [barGroup(ticketsTold(unread), items.map(toldLine)), toldFoot(unread)]
    : [el('p', { class: 'row-menu-none', text: t('told.empty', 'Nothing yet.') })]));

  if (rowMenuOpen?.menu === menu) placeRowMenu();
  backToTheLine();
  if (wasWalked && !menu.contains(document.activeElement)) rowMenuItems(menu)[0]?.focus();
  sayWhatIsNew();
}

/** The heading over what was told about tickets, with how much of it is unread. */
const ticketsTold = (unread) => `${t('nav.tickets', 'Tickets')}${unread ? ` (${fmtCount(unread)})` : ''}`;

/** One thing the reader was told, as a line behind the bell that leads to the ticket it is about. */
function toldLine({ id, ticketId, subject, body, createdAt, readAt }) {
  return el('a', {
    class: readAt ? 'told-line' : 'told-line unread',
    role: 'menuitem',
    tabindex: '-1',
    href: `#tickets/${ticketId}`,
    'data-record': String(id),
    onclick: () => {
      showNavigationMenu(false);
      if (!readAt) readTold(id);
    },
  },
  iconOf({ name: 'info', tone: readAt ? 'grey' : 'blue' }),
  readAt ? null : el('span', { class: 'visually-hidden', text: t('conversation.unread', 'Unread') }),
  el('span', { class: 'told-subject', text: subject }),
  el('time', { datetime: createdAt, title: fmtMoment(createdAt), text: fmtRecently(createdAt) }),
  el('span', { class: 'told-text', text: body }));
}

/** What can be done with all of it, at the foot of the bell's menu. */
function toldFoot(unread) {
  const does = (name, word, onclick) => el('button', {
    type: 'button', class: 'link', role: 'menuitem', tabindex: '-1', 'data-told': name, text: word, onclick,
  });

  return el('div', { class: 'told-foot' },
    unread ? does('read', t('told.allRead', 'mark all as read'), readEverythingTold) : null,
    does('all', t('told.showAll', 'show all'), showEverythingTold));
}

/** Marks one thing the reader was told as read - pressed on, or read where it stands. */
function readTold(id) {
  return mutate(() => api(`/me/notifications/${id}/read`, { method: 'PUT' }), null, loadTold);
}

/** Marks everything the reader was told as read. */
function readEverythingTold() {
  return mutate(() => api('/me/notifications/read', { method: 'PUT' }), null, loadTold);
}

/**
 * Takes what the reader was told about a ticket as read, which opening it is by whatever
 * way it is opened.
 */
async function readWhatWasTold(ticket) {
  if (!cache.told.unread) return;

  await api(`/me/notifications/read?ticket=${ticket}`, { method: 'PUT' });
  await loadTold();
}

/**
 * Leads to everything the reader was told, on its card under My account - once the card
 * holds it, because a page with an empty table at its end cannot be scrolled to there.
 */
async function showEverythingTold() {
  const card = $('#told-card');

  showNavigationMenu(false);
  switchView('settings', { filled: true });
  openTheTabOf(card);
  await loadEverythingTold().catch((err) => toastFailure(err));
  card.scrollIntoView({ block: 'start' });
}

/** Reads everything the reader was told, as far back as it is listed, into its card, with the offer to mark it all read. */
async function loadEverythingTold() {
  if (!can('tickets:read')) return;

  const newest = beginLoad($('#told-card'));
  const { items, unread } = await api('/me/notifications');
  if (!newest()) return;

  fillTable($('#table-told tbody'), items.map(toldRow), 3, t('told.empty', 'Nothing yet.'));
  $('#told-all-read').hidden = !unread;
}

/** One thing the reader was told, as a row: when, and what it says under the way to the ticket it is about. */
function toldRow({ id, ticketId, subject, body, bodyHtml, createdAt, readAt }) {
  const read = () => { if (!readAt) readTold(id); };

  return el('tr', { class: readAt ? '' : 'unread', 'data-record': String(id) },
    el('td', { text: fmtMoment(createdAt) }),
    el('td', { class: 'text' },
      el('a', { class: 'link told-subject', href: `#tickets/${ticketId}`, text: subject, onclick: read }),
      showText(el('div', { class: 'muted told-body' }), body, bodyHtml)),
    el('td', { class: 'actions' },
      readAt ? null : el('button', { class: 'link', text: t('told.read', 'mark as read'), onclick: read })));
}

/** Takes the bell away, with nothing in it or on its card of what the last account was told. */
function forgetWhatWasTold() {
  const open = $('#told-open');

  cache.told = nothingTold();
  stopRedrawing('told');
  open.replaceChildren();
  open.classList.remove('unread');
  open.removeAttribute('aria-label');
  $('#told-menu').replaceChildren();
  $('#told-all-read').hidden = true;
  sayWhatIsNew();
}

/**
 * Draws what the reader may choose about what they are told: a switch for every
 * queue they reach, on where they follow it, and one for every notification that
 * lets them switch it off, on where they take it. Not over choices somebody is
 * part way through.
 */
async function loadNotifyChoices() {
  const form = $('#form-notify-choices');
  if (!form || !can('tickets:read') || beingEdited(form)) return;

  const choices = await api('/me/notification-choices');
  const queues = choices?.queues ?? [];
  const byId = new Map(queues.map((queue) => [queue.id, queue]));

  $('#notify-queues').replaceChildren(...queues
    .map((queue) => ({ id: queue.id, words: queuePath(queue, byId) }))
    .sort((a, b) => a.words.localeCompare(b.words))
    .map((queue) => choiceSwitch({ 'data-followed': String(queue.id) }, queue.words,
      (choices?.followed ?? []).includes(queue.id))));

  // A notification that goes by mail has a second switch for its mail, so an
  // agent can take it on the screen and not in the inbox.
  $('#notify-optional').replaceChildren(...(choices?.optional ?? []).flatMap((definition) => [
    choiceSwitch({ 'data-taken': String(definition.id) }, definition.name,
      !(choices?.switchedOff ?? []).includes(definition.id)),
    ...(definition.byMail ? [choiceSwitch({ 'data-mail': String(definition.id) },
      t('notify.byMail', '{0}, by mail as well').replace('{0}', definition.name),
      !(choices?.mailOff ?? []).includes(definition.id))] : []),
  ]));
}

/** Sends what the reader chose about what they are told. */
function saveNotifyChoices(form) {
  const ids = (mark, on) => $$(`[data-${mark}]`, form).filter((box) => box.checked === on)
    .map((box) => Number(box.getAttribute(`data-${mark}`)));

  mutate(
    () => api('/me/notification-choices', {
      method: 'PUT',
      body: JSON.stringify({
        followed: ids('followed', true), switchedOff: ids('taken', false), mailOff: ids('mail', false),
      }),
    }),
    t('msg.notifyChosen', 'Saved what you are told'),
    async () => { form.reset(); await loadNotifyChoices(); },
  );
}

/** Wires the bell, the card of everything the reader was told, and their choices about it. */
function wireTold() {
  const choices = $('#form-notify-choices');

  menuBehind($('#told-open'), $('#told-menu'));
  $('#told-all-read').addEventListener('click', readEverythingTold);
  choices.addEventListener('submit', (e) => { e.preventDefault(); saveNotifyChoices(choices); });
}
