'use strict';

/*
 * What happened to a ticket: every change of it as a line of a list, in the words of
 * whoever reads it.
 */

/**
 * What an entry calls an article that was written, by the way it was: the server's
 * model.Channels.
 */
const WRITTEN_WORDS = {
  note: () => t('history.wroteNote', 'Note written'),
  phone: () => t('history.wroteCall', 'Call taken down'),
  email: () => t('history.wroteEmail', 'Email written'),
  web: () => t('history.wrotePortal', 'Written in the customer portal'),
};

/** What each kind of entry calls what was done, by the server's model.HistoryEvents. */
const HISTORY_WORDS = {
  created: () => t('history.created', 'Ticket created'),
  title: () => t('history.title', 'Title changed'),
  queue: () => t('history.queue', 'Team changed'),
  state: () => t('history.state', 'State changed'),
  priority: () => t('history.priority', 'Priority changed'),
  type: () => t('history.type', 'Type changed'),
  owner: () => t('history.owner', 'Owner changed'),
  responsible: () => t('history.responsible', 'Responsible changed'),
  contact: () => t('history.contact', 'Contact changed'),
  organisation: () => t('history.organisation', 'Organisation changed'),
  lock: (entry) => (entry.newValue === 'true' ? t('history.lock', 'Locked') : t('history.unlock', 'Unlocked')),
  pending: () => t('history.pending', 'Pending time changed'),
  article: (entry) => WRITTEN_WORDS[entry.newValue]?.() ?? entry.newValue,
  time: () => t('history.time', 'Time noted'),
  attachment: () => t('history.attachment', 'File attached'),
  sla: () => t('history.sla', 'Service level changed'),
  merged: () => t('history.merged', 'Merged'),
  field: () => t('history.field', 'Field changed'),
};

/** What something changed from or to, in the reader's words, where an entry does not keep it in words. */
const HISTORY_VALUES = {
  state: (name) => statusName(name),
  priority: (name) => priorityName(name),
  type: (name) => ticketTypeName(name),
  pending: (moment) => fmtMoment(moment),
};

/** What an entry says where there was nothing before, or is nothing now. */
const HISTORY_NOTHING = {
  owner: () => t('ticket.nobody', 'nobody'),
  responsible: () => t('ticket.nobody', 'nobody'),
  contact: () => t('ticket.nobody', 'nobody'),
  pending: () => t('ticket.notWaiting', 'not waiting'),
};

/** What an entry of something added says of it, which did not go from one value to another. */
const HISTORY_ADDED = {
  created: (entry) => entry.newValue,
  lock: () => '',
  article: (entry, article) => article?.subject ?? '',
  time: (entry) => fmtTimeNoted(Number(entry.newValue)),
  attachment: (entry) => entry.newValue,
};

/**
 * Who did what an entry tells of: the application, an account by its name - or by its
 * number once it is erased - or whom a message came from, as the article written at that
 * moment names them.
 */
function whoDid(entry, articles) {
  if (entry.actor === 'system') return t('history.bySystem', 'the system');
  if (entry.actorName) return entry.actorName;

  const from = articles.find((article) => article.createdAt === entry.at)?.from ?? '';

  return from.replace(/\s*<[^>]*>$/, '') || (entry.actorId ? `#${entry.actorId}` : '–');
}

/**
 * The article an entry tells of: the one written at its moment - by whoever did it, because
 * a customer's message and the receipt it is answered with are written at one - or, for a
 * file added later, the one that holds it.
 */
function articleOfEntry(entry, articles) {
  if (!['created', 'article', 'time', 'attachment'].includes(entry.event)) return undefined;

  const then = articles.filter((article) => article.createdAt === entry.at);

  return then.find((article) => article.sender === entry.actor) ?? then[0]
    ?? articles.find((article) => article.attachments?.some((file) => file.filename === entry.newValue));
}

/**
 * A dynamic field's change, which is kept as the label the field had and what it held: a day,
 * a moment and a tick as the reader writes them, while there is a field of that label.
 */
function fieldChange(entry) {
  const both = [entry.oldValue, entry.newValue];
  const field = cache.dynamicFields.find((one) => one.object === 'ticket' && both.every((said) => said.startsWith(`${one.label}: `)));
  const label = field?.label ?? entry.newValue.split(': ', 1)[0];
  const [before, after] = both.map((said) => said.slice(label.length + 2)).map((held) =>
    (held && ['checkbox', 'date', 'datetime'].includes(field?.type) ? shownFieldValues(field, [held]) : held) || '–');

  return `${field ? fieldLabel(field) : label}: ${before} → ${after}`;
}

/** What an entry says beside what was done: what was added, or from what to what it changed. */
function historyComment(entry, article) {
  if (HISTORY_ADDED[entry.event]) return HISTORY_ADDED[entry.event](entry, article);
  if (entry.event === 'field') return fieldChange(entry);

  return [entry.oldValue, entry.newValue].map((value) =>
    (value ? HISTORY_VALUES[entry.event]?.(value) ?? value : HISTORY_NOTHING[entry.event]?.() ?? '–')).join(' → ');
}

/** Lists what happened to a ticket, the latest first, each entry about an article leading to it. */
function drawTicketHistory(history, articles) {
  const table = $('#table-ticket-history');
  const headings = cellsOf(table.tHead.rows[0]);
  const rows = history.map((entry) => {
    const about = articleOfEntry(entry, articles);
    const number = articles.indexOf(about) + 1;

    return el('tr', {}, ...cellsUnder(headings, {
      action: () => el('td', { text: HISTORY_WORDS[entry.event]?.(entry) ?? entry.event }),
      comment: () => el('td', { text: historyComment(entry, about) }),
      created: () => el('td', { text: fmtMoment(entry.at) }),
      by: () => el('td', { text: whoDid(entry, articles) }),
      article: () => el('td', {}, about ? el('button', {
        type: 'button',
        class: 'link',
        'aria-label': fillIn(t('conversation.goTo', 'Go to article #{0}'), [number]),
        text: `#${number}`,
        onclick: () => showArticle($('#ticket-conversation'), about.id),
      }) : null),
    }));
  });

  fillTable(table.tBodies[0], rows.reverse(), headings.length, t('portal.noneFound', 'Nothing was found.'));
}

/** Empties the list and what was asked of it: for another ticket, and for whoever signs in next. */
function forgetTicketHistory() {
  const table = $('#table-ticket-history');

  table.tBodies[0].replaceChildren();
  forgetPager(table);
}

/** Wires the list's way out of the page. */
function wireTicketHistory() {
  $('#ticket-history-export').addEventListener('click', () =>
    saveAsCSV($('#table-ticket-history'), `${openTicketShown.number}-${t('ticket.history', 'History')}`));
}
