'use strict';

/*
 * What the notifications told the reader about the tickets around them, and what
 * they chose about being told.
 */

/** What the reader was told before anything was asked, and once they have signed out: nothing. */
const nothingTold = () => ({ items: [], unread: 0 });

/**
 * Draws what the notifications told the reader, the latest first, the ones not
 * read yet marked so, and offers to mark them all read while any are unread.
 */
async function loadTold() {
  if (!can('tickets:read')) return;

  const newest = beginLoad($('#told-card'));
  const told = await api('/me/notifications');
  if (!newest()) return;

  cache.told = told;
  fillTable($('#table-told tbody'), told.items.map(toldRow), 3, t('told.empty', 'Nothing yet.'));
  $('#told-all-read').hidden = !told.unread;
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

/** One thing the reader was told, as a row: when, what, and the ticket it is about. */
function toldRow(notification) {
  const unread = !notification.readAt;
  const actions = el('td', { class: 'actions' },
    el('button', {
      class: 'link',
      text: t('told.open', 'open the ticket'),
      onclick: () => openToldTicket(notification),
    }));

  if (unread) {
    actions.append(el('button', {
      class: 'link',
      text: t('told.read', 'mark as read'),
      onclick: () => mutate(() => api(`/me/notifications/${notification.id}/read`, { method: 'PUT' }), null, loadTold),
    }));
  }

  return el('tr', { class: unread ? 'unread' : '', 'data-record': String(notification.id) },
    el('td', { text: fmtMoment(notification.createdAt) }),
    el('td', { class: 'text' },
      el('strong', { class: 'told-subject', text: notification.subject }),
      showText(el('div', { class: 'muted told-body' }), notification.body, notification.bodyHtml)),
    actions);
}

/** Opens the ticket a notification is about, which reads the notification. */
function openToldTicket(notification) {
  const read = notification.readAt
    ? Promise.resolve()
    : api(`/me/notifications/${notification.id}/read`, { method: 'PUT' });

  mutate(() => read, null, async () => {
    await loadTold();
    await openTicket(notification.ticketId);
  });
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

/** Wires the card of what the reader was told, and their choices about it. */
function wireTold() {
  const choices = $('#form-notify-choices');

  $('#told-all-read').addEventListener('click', () => mutate(
    () => api('/me/notifications/read', { method: 'PUT' }), null, loadTold));
  choices.addEventListener('submit', (e) => { e.preventDefault(); saveNotifyChoices(choices); });
}
