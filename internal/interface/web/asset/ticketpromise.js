'use strict';

/*
 * What a ticket's SLA promises it and how each promise stands: a card between what the
 * ticket is and what was written in it, whose head says so while it is folded as well.
 */

/** How often the promises of the ticket on screen are read again: their time runs on while nobody writes. */
const PROMISES_POLL_MS = 60_000;

/** What an SLA can promise. */
const PROMISES = {
  firstResponse: () => t('promise.firstResponse', 'First response'),
  update: () => t('promise.update', 'Next response'),
  solution: () => t('promise.solution', 'Solution'),
};

/** How a promise can stand: its drawing, its colour and the word for it. */
const PROMISE_STATES = {
  running: ['play', 'blue', () => t('promise.running', 'running')],
  warned: ['play', 'yellow', () => t('promise.warned', 'reminder reached')],
  suspended: ['pause', 'grey', () => t('promise.suspended', 'suspended')],
  kept: ['smile', 'green', () => t('promise.kept', 'fulfilled')],
  broken: ['frown', 'red', () => t('promise.broken', 'violated')],
};

/** A promise and how it stands, in words and in the colour of it. */
function promiseMark({ promise, state }) {
  const [name, tone, word] = PROMISE_STATES[state];

  return el('span', { class: 'status', 'data-tone': tone }, iconOf({ name }), `${PROMISES[promise]()}: ${word()}`);
}

/** Minutes of the wall in full, their days counted as days. */
function fmtInDays(minutes) {
  const days = Math.floor(minutes / 1440);

  return [days ? `${fmtCount(days)} ${t('unit.days', 'd')}` : '', fmtTimeNoted(minutes % 1440)].filter(Boolean).join(' ');
}

/** How far off its moment a promise was met, or is while it is owed, saying on which side of it. */
function fmtDeviation(minutes, keptAt, inWords) {
  if (minutes === null) return '–';
  if (minutes === 0) return `0 ${t('unit.minutes', 'min')}`;

  const span = [inWords(Math.abs(minutes))];
  if (minutes > 0) return fillIn(t('promise.late', '{0} late'), span);

  return fillIn(keptAt ? t('promise.early', '{0} early') : t('promise.left', '{0} left'), span);
}

/**
 * One promise in full. Every one is said in the same lines, so that they can be read across,
 * and its moments name their zone, because an SLA counts in a calendar that has one of its
 * own. Service time is said in hours, for a calendar's day does not have twenty-four.
 */
function promiseInFull(promise) {
  const { state, from, due, keptAt, warnAt, deviationMinutes, serviceDeviationMinutes } = promise;
  const broken = state === 'broken' ? t('filter.yes', 'yes') : t('filter.no', 'no');

  return el('section', { class: 'promise' },
    el('h3', {}, promiseMark(promise)),
    el('dl', {}, ...[
      [t('promise.from', 'Start time'), fmtMoment(from, true)],
      [t('promise.due', 'Target time'), state === 'suspended' ? t('promise.suspended', 'suspended') : fmtMoment(due, true)],
      [t('promise.keptAt', 'Fulfilled at'), fmtMoment(keptAt, true)],
      [t('promise.warnAt', 'Reminder'), fmtMoment(warnAt, true)],
      [t('promise.serviceDeviation', 'Deviation (service time)'), fmtDeviation(serviceDeviationMinutes, keptAt, fmtTimeNoted)],
      [t('promise.deviation', 'Deviation'), fmtDeviation(deviationMinutes, keptAt, fmtInDays)],
      [t('promise.violation', 'Violation'), broken],
    ].map(([term, said]) => el('div', {}, el('dt', { text: term }), el('dd', { text: said })))));
}

/**
 * The state that colours the head of the card: a broken promise before one about to run out,
 * and kept or suspended only where every one is. A card with none of them looks as any other.
 */
function stateOfAll(promises) {
  const are = (state) => ({ state: stands }) => stands === state;

  return ['broken', 'warned'].find((state) => promises.some(are(state)))
    ?? ['suspended', 'kept'].find((state) => promises.length && promises.every(are(state)));
}

/** Draws what a ticket's SLA promises it; a ticket under none has no such card. */
function drawTicketPromises({ serviceLevelId, promises = [] }) {
  const card = $('#ticket-promises');
  const [, tone] = PROMISE_STATES[stateOfAll(promises)] ?? [];

  card.hidden = !serviceLevelId;
  if (tone) card.dataset.tone = tone;
  else delete card.dataset.tone;

  $('.promise-marks', card).replaceChildren(...promises.map(promiseMark));
  $('.promises', card).replaceChildren(
    el('dl', { class: 'record-facts' }, longFact(t('field.serviceLevelId', 'SLA/service agreement'), levelName(serviceLevelId))),
    promises.length
      ? el('div', { class: 'promises-in-full' }, ...promises.map(promiseInFull))
      : el('p', { class: 'muted', text: t('promise.none', 'This SLA sets no times.') }),
  );
}

/** Folds the card again and empties it, for another ticket and for whoever signs in next. */
function forgetTicketPromises() {
  drawTicketPromises({ serviceLevelId: null });
  $('#ticket-promises').open = false;
}

/**
 * Reads again how the promises of the ticket on screen stand, while one of them is still
 * owed: nothing else on the screen comes to say something else by the clock alone. A check
 * nobody asked for, so one that fails is left at that.
 */
async function readThePromisesAgain() {
  const shown = openTicketShown;
  if (document.hidden || $('#view-ticket').hidden || !shown?.promises?.some(({ keptAt }) => !keptAt)) return;

  const ticket = await api(`/tickets/${shown.id}`, { background: true }).catch(() => null);
  if (!ticket || openTicketShown !== shown) return;

  shown.promises = ticket.promises;
  drawTicketPromises(ticket);
}
