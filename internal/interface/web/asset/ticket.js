'use strict';

/*
 * The ticket that is open: opening one and putting it away, what its screen says
 * of it and what is done with it there, and what happened to it.
 */

/** The ticket that is open, as the server last answered it, or nobody. */
let openTicketShown = null;

/**
 * The ticket the newest open asked for, or nobody: the one shown, or the one
 * about to be while its open is on its way - see readTheTicketAgain.
 */
let ticketAsked = null;

/** The link that opens a ticket, in the words given. */
function ticketLink(id, words) {
  return el('a', { class: 'link', href: `#tickets/${id}`, 'data-ticket': String(id), text: words });
}

/**
 * Shows what an address names under the tickets: a ticket by its id, the form
 * correcting it with "/edit" behind that, the form for another as "new" - and
 * the list for anything else, a form the reader may not have included.
 */
async function showTicketAt(record, how) {
  const [, id, edit] = record.match(/^(\d+)(\/edit)?$/) ?? [];

  if (id && edit) await correctTicket(id, how);
  else if (id) await openTicket(id, how);
  else if (record !== 'new' || !beginATicket(how)) switchView('tickets', how);
}

/**
 * Opens a ticket on its own screen: what it is, what was written in it and what
 * happened to it. `keepPlace` reads the one on screen again under the reader's
 * eyes, and `instead` is writeTheAddress's.
 *
 * The ticket opened last is the one shown. An open overtaken by a later one, by
 * the reader going to another screen or by a sign-out draws nothing, or the
 * ticket pressed first came back over the one pressed after it. Its links are
 * asked for once it is on screen and given up with it: left under the heading of
 * the next one, a link made went to a ticket nobody was looking at.
 */
async function openTicket(id, { keepPlace = false, instead = false } = {}) {
  const newest = beginLoad($('#ticket-detail'));
  ticketAsked = Number(id);
  let ticket;
  let articles;
  let history;

  let templates;
  let signed;

  try {
    [ticket, articles, history, templates, signed] = await Promise.all([
      api(`/tickets/${id}`), api(`/tickets/${id}/articles`), api(`/tickets/${id}/history`),
      // Asked only of whoever may write in tickets, the right the server hands
      // them out to; anybody else would turn the whole ticket into a refusal.
      can('tickets:write') ? api(`/tickets/${id}/templates`) : { items: [] },
      can('tickets:write') ? api(`/tickets/${id}/signature`) : { signature: '' },
    ]);
  } catch (err) {
    if (newest()) await ticketNotOpened(err, keepPlace && [403, 404].includes(err.status));

    return;
  }

  if (!newest()) return;

  const works = worksIn(ticket.queueId) && can('tickets:write');
  const linked = $('#ticket-links');
  if (openTicketShown?.id !== ticket.id) forgetLinks(linked);

  openTicketShown = ticket;
  signatureShown = signed ?? {};
  drawTicketDetail(ticket, articles?.items ?? [], history?.items ?? []);
  offerTemplates(templates?.items ?? []);

  // Merged only where it is worked, and only once.
  $('#form-ticket-merge').hidden = !works || Boolean(ticket.mergedInto);
  forgetMergeChoice();

  $('#ticket-detail').hidden = false;
  if (!keepPlace) switchView('tickets', { screen: 'ticket', record: String(ticket.id), instead });

  $('#ticket-close').href = `#${addressOfTheList('tickets')}`;

  await Promise.all([readWhatIsShown(ticket, articles?.items ?? []), drawTicketLinks(linked, ticket, works)]);
}

/**
 * The items and the changes a ticket concerns, for whoever may read either. A
 * link is made where the reader works the ticket, as any change to it is.
 */
async function drawTicketLinks(section, ticket, works) {
  section.hidden = !can('assets:read', 'changes:read');
  if (section.hidden) return;

  offerLinkKinds($('#form-ticket-link'));
  await drawLinks(section, 'ticket', ticket.id, works);
}

/**
 * Says why a ticket did not open, and leaves on screen what was there: the list,
 * read again because the ticket may be gone from it, the ticket a link in it did
 * not open, or the one that could not be read again for want of a connection.
 * The list takes the screen where there is nothing to stay on: the ticket shown
 * is `gone`, or the address bar leads to one this reader cannot read.
 */
async function ticketNotOpened(err, gone = false) {
  toastFailure(err);

  if (gone || currentAddress() !== addressShown) {
    forgetTheOpenTicket();
    switchView('tickets', { instead: true });

    return;
  }

  ticketAsked = $('#view-ticket').hidden ? null : openTicketShown?.id ?? null;
  if (!$('#view-tickets').hidden) await loadTicketPage();
}

/**
 * Marks the articles on the ticket's card read, so that neither its line in the
 * list nor a counter on the bar goes on calling them new. By name, because one
 * written since the card was filled has been seen by nobody, and only where the
 * card can be seen, which an initial password still to be replaced keeps it from.
 */
async function readWhatIsShown(ticket, articles) {
  if (!ticket.unread || !$('#ticket-detail').checkVisibility()) return;

  await api(`/tickets/${ticket.id}/read`, {
    method: 'PUT', body: JSON.stringify({ articles: articles.map((article) => article.id) }),
  });
  await loadTicketCounters();
}

/** Whether the reader's role works in the queue - creates and changes its tickets. */
function worksIn(queueID) {
  return cache.ticketQueues.find((queue) => queue.id === queueID)?.reach === 'write';
}

/**
 * Shows a control of the open ticket where the reader works in its queue and
 * holds the right the control names, and hides it otherwise.
 */
function showWhereWorked(node, works) {
  node.hidden = !works || (node.dataset.perm ? !can(...node.dataset.perm.split(',')) : false);
}

/** Gives up the ticket on its way to a screen the reader has gone on from, or it comes over the one they went to. */
function giveUpTheTicketOnItsWay() {
  dropLoads($('#ticket-detail'));
  ticketAsked = null;
}

/**
 * Forgets which ticket is open and empties its card - what was written in it
 * and what happened to it - rather than only hiding the card. The card is not a
 * table and the memory is not a form, so nothing else on the way out of a
 * session reaches either: a sign-out left the ticket in the document under the
 * sign-in screen, and opened it again for whoever signed in next. An open still
 * on its way goes with it, or its answer opens the ticket again. The article
 * form is given back to no ticket, and what was begun in it stays that ticket's
 * draft.
 */
function forgetTheOpenTicket() {
  openTicketShown = null;
  giveUpTheTicketOnItsWay();
  replyAddress = '';
  articlesShown = [];
  signatureShown = {};

  $('#ticket-detail').hidden = true;
  for (const part of ['#ticket-heading', '#ticket-facts', '#ticket-articles', '#ticket-history-list']) {
    $(part)?.replaceChildren();
  }

  forgetLinks($('#ticket-links'));
  forgetMergeChoice();

  const article = $('#form-article');
  delete article.dataset.writtenFor;
  article.reset();
}

/**
 * Reads a ticket again once a save about it is answered, while it is the ticket
 * last asked for. A save answered after another ticket was opened read the one
 * it was about, and brought it back over the one the reader had gone on to -
 * even while that one was on its way, when the shown ticket was still the old
 * one, which is why this asks what was asked for rather than what is shown -
 * and opened it again once it had been put away.
 */
async function readTheTicketAgain(id) {
  if (ticketAsked === Number(id)) await openTicket(Number(id), { keepPlace: true });
}

/** Changes what the request says about the ticket that is open, and reads it again. */
function changeOpenTicket(change) {
  if (!openTicketShown) return;

  const id = openTicketShown.id;

  mutate(
    () => api(`/tickets/${id}`, { method: 'PUT', body: JSON.stringify(change) }),
    t('msg.ticketSaved', 'Ticket saved'),
    () => readTheTicketAgain(id),
  );
}

/** Deletes the ticket that is open, once that was asked, and goes to the list it is gone from. */
function deleteOpenTicket() {
  if (!openTicketShown) return;

  const { id, number } = openTicketShown;

  removeAfterConfirm(ticketName(number), `/tickets/${id}`, t('msg.ticketDeleted', 'Ticket deleted'), async () => {
    // Unless the reader has gone on from it before the answer came.
    if (ticketAsked === id) {
      forgetTheOpenTicket();
      switchView('tickets', { instead: true });
    }

    await refreshAll();
  });
}

/** What a ticket is, what was written in it and what happened to it. */
function drawTicketDetail(ticket, articles, history) {
  const byId = new Map(cache.ticketQueues.map((queue) => [queue.id, queue]));
  const state = cache.states.find((candidate) => candidate.id === ticket.stateId);
  const priority = cache.priorities.find((candidate) => candidate.id === ticket.priorityId);
  const type = cache.types.find((candidate) => candidate.id === ticket.typeId);
  const queue = byId.get(ticket.queueId);

  $('#ticket-heading').textContent = `${ticketName(ticket.number)} – ${ticket.title}`;

  const fact = (term, ...description) => [el('dt', { text: term }), el('dd', {}, ...description)];
  const facts = [
    ...fact(t('field.queue', 'Team'), iconOf(queue?.icon), queue ? queuePath(queue, byId) : `#${ticket.queueId}`),
    ...fact(t('field.state', 'State'), state ? statusBadge(state) : `#${ticket.stateId}`),
    ...fact(t('field.priority', 'Priority'), iconOf(priority?.icon), priority ? priorityName(priority.name) : ''),
    ...fact(t('field.type', 'Type'), iconOf(type?.icon), type ? ticketTypeName(type.name) : ''),
    ...fact(t('field.serviceLevelId', 'Service level'), levelName(ticket.serviceLevelId),
      ticket.escalated ? el('span', { class: 'escalated', text: t('sla.overdue', 'overdue') }) : null),
    ...(ticket.firstResponseDue ? fact(t('sla.firstResponseDue', 'First answer owed by'),
      ticket.firstResponseAt
        ? fillIn(t('sla.answeredAt', '{0} - answered {1}'), [fmtMoment(ticket.firstResponseDue), fmtMoment(ticket.firstResponseAt)])
        : fmtMoment(ticket.firstResponseDue)) : []),
    ...(ticket.updateDue ? fact(t('sla.updateDue', 'Next answer owed by'), fmtMoment(ticket.updateDue)) : []),
    ...(ticket.solutionDue ? fact(t('sla.solutionDue', 'Solution owed by'), fmtMoment(ticket.solutionDue)) : []),
    ...fact(t('ticket.owner', 'Owner'), ticket.ownerName || t('ticket.nobody', 'nobody')),
    ...fact(t('field.responsibleId', 'Responsible'), ticket.responsibleName || t('ticket.nobody', 'nobody')),
    ...fact(t('field.contactId', 'Contact'), ticket.contactName || t('ticket.nobody', 'nobody')),
    ...fact(t('field.organisationId', 'Organisation'), ticket.organisationName || t('ticket.nobody', 'nobody')),
    ...fact(t('ticket.locked', 'Locked'), ticket.locked ? t('catalog.validYes', 'yes') : t('catalog.validNo', 'no')),
    ...(ticket.pendingUntil ? fact(t('field.pendingUntil', 'Pending until'), fmtMoment(ticket.pendingUntil)) : []),
    ...(ticket.mergedInto ? fact(t('ticket.mergedInto', 'Merged into'),
      ticketLink(ticket.mergedInto, t('ticket.openMergedInto', 'the ticket it went into'))) : []),
    ...ticketFieldFacts(ticket, fact),
    ...fact(t('ticket.opened', 'Opened'),
      `${fmtMoment(ticket.createdAt)}${ticket.createdByName ? ` – ${ticket.createdByName}` : ''}`),
    ...fact(t('ticket.accounted', 'Time noted'),
      fillIn(t('ticket.minutes', '{0} minutes'), [ticket.accountedMinutes ?? 0])),
  ];

  $('#ticket-facts').replaceChildren(...facts);
  nameTheTab();

  const works = worksIn(ticket.queueId);

  for (const node of [$('#ticket-edit'), $('#ticket-lock'), $('#form-article'), $('#ticket-delete')]) {
    showWhereWorked(node, works);
  }

  // Before the form is given to the ticket, because a draft put back chooses
  // its channel among those offered and is shown this ticket's address.
  replyAddress = [...articles].reverse().find((article) => article.sender === 'customer' && article.from)?.from
    ?? ticket.contactAddress ?? '';
  articlesShown = articles;
  offerArticleChannels();
  if (giveTheFormTo($('#form-article'), ticket.id)) restoreDraft($('#form-article'));
  showMailFields($('#form-article'));

  const lock = $('#ticket-lock');
  lock.textContent = ticket.locked ? t('ticket.unlock', 'Unlock') : t('ticket.lockIt', 'Lock');
  lock.onclick = () => changeOpenTicket({ locked: !ticket.locked });

  const watch = $('#ticket-watch');
  watch.textContent = ticket.watching ? t('ticket.unwatch', 'Stop watching') : t('ticket.watchIt', 'Watch');
  watch.onclick = () => mutate(
    () => api(`/tickets/${ticket.id}/watch`, { method: ticket.watching ? 'DELETE' : 'PUT' }),
    ticket.watching ? t('msg.ticketUnwatched', 'No longer watching') : t('msg.ticketWatched', 'Watching'),
    () => readTheTicketAgain(ticket.id),
  );

  const forwards = works && me?.sendsMail && can('tickets:write');

  $('#ticket-articles').replaceChildren(...articles.map((article) => el('li', {},
    el('p', { class: 'muted', text: [
      article.authorName || article.from || '–',
      channelName(article.channel),
      fmtMoment(article.createdAt),
      article.customerVisible ? t('ticket.seenByCustomer', 'the customer sees it') : t('ticket.internal', 'internal'),
    ].join(' · ') }),
    article.sending ? el('p', { class: 'muted', text: mailSentLine(article) }) : null,
    article.subject ? el('strong', { text: article.subject }) : null,
    showText(el('div', { class: 'ticket-article-body' }), article.body, article.bodyHtml),
    article.attachments?.length ? el('ul', { class: 'ticket-attachments' }, ...article.attachments.map((file) => el('li', {},
      el('button', {
        type: 'button',
        class: 'link',
        text: `${file.filename} (${fileSize(file.size)})`,
        onclick: () => downloadAttachment(ticket.id, file).catch((err) => toastFailure(err)),
      })))) : null,
    forwards ? el('div', { class: 'row' }, el('button', {
      type: 'button', class: 'link', text: t('article.forward', 'Forward'), onclick: () => forwardArticle(article),
    })) : null,
  )));

  $('#ticket-history-list').replaceChildren(...history.map((entry) => el('li', {
    text: `${fmtMoment(entry.at)} ${entry.actor === 'system' ? t('history.bySystem', 'the system') : (entry.actorName || '–')}: ${describeHistory(entry)}`,
  })));
}

/**
 * What the history says of an article, by the way it was written: the server's
 * model.Channels. A sentence each, because the way's own name does not fit into
 * one sentence - "Wrote a customer portal", "Hat eine Anruf geschrieben".
 */
const WRITTEN_SENTENCES = {
  note: () => t('history.wroteNote', 'Wrote a note'),
  phone: () => t('history.wroteCall', 'Took down a call'),
  email: () => t('history.wroteEmail', 'Wrote an email'),
  web: () => t('history.wrotePortal', 'Wrote in the customer portal'),
};

/**
 * What each kind of history line says, by the server's model.HistoryEvents. The
 * values are filled in by describeHistory, in the reader's words for each.
 */
const HISTORY_SENTENCES = {
  created: () => t('history.created', 'Opened the ticket'),
  title: () => t('history.title', 'Changed the title from "{0}" to "{1}"'),
  queue: () => t('history.queue', 'Moved it from {0} to {1}'),
  state: () => t('history.state', 'Changed the state from {0} to {1}'),
  priority: () => t('history.priority', 'Changed the priority from {0} to {1}'),
  type: () => t('history.type', 'Changed the type from {0} to {1}'),
  owner: () => t('history.owner', 'Changed the owner from {0} to {1}'),
  responsible: () => t('history.responsible', 'Changed who is responsible from {0} to {1}'),
  contact: () => t('history.contact', 'Changed who it is for from {0} to {1}'),
  organisation: () => t('history.organisation', 'Changed the organisation from {0} to {1}'),
  lock: (entry) => (entry.newValue === 'true' ? t('history.lock', 'Locked it') : t('history.unlock', 'Unlocked it')),
  pending: () => t('history.pending', 'Changed how long it waits from {0} to {1}'),
  article: (entry) => WRITTEN_SENTENCES[entry.newValue]?.() ?? entry.newValue,
  time: () => t('history.time', 'Noted {1} minutes'),
  attachment: () => t('history.attachment', 'Attached {1}'),
  sla: () => t('history.sla', 'Changed the service level from {0} to {1}'),
  merged: () => t('history.merged', 'Merged ticket {0} into ticket {1}'),
  field: () => t('history.field', 'Changed {0} to {1}'),
};

/** One line of a ticket's history, in the reader's words. */
function describeHistory(entry) {
  const word = {
    state: (name) => (name ? statusName(name) : ''),
    priority: (name) => (name ? priorityName(name) : ''),
    type: (name) => (name ? ticketTypeName(name) : ''),
    owner: (name) => name || t('ticket.nobody', 'nobody'),
    responsible: (name) => name || t('ticket.nobody', 'nobody'),
    contact: (name) => name || t('ticket.nobody', 'nobody'),
    organisation: (name) => name || t('ticket.nobody', 'nobody'),
    pending: (value) => (value ? fmtMoment(value) : t('ticket.notWaiting', 'not waiting')),
  }[entry.event] ?? ((value) => value);

  const sentence = HISTORY_SENTENCES[entry.event];

  return sentence ? fillIn(sentence(entry), [word(entry.oldValue), word(entry.newValue)]) : entry.event;
}

/**
 * Empties the merge form's search and its choices, for a ticket opened or
 * closed, with whatever a search made for the last one is still bringing.
 */
function forgetMergeChoice() {
  const form = $('#form-ticket-merge');

  form.reset();
  form.elements.intoId.replaceChildren(el('option', { value: '', text: '–' }));
  dropLoads(form.elements.intoId);
}

/**
 * Wires the merge form: a search for the ticket to merge into, which fills the
 * choice with tickets not merged themselves, and the merge once it is
 * confirmed - after which the ticket it went into is opened, holding both.
 */
function wireTicketMerge() {
  const form = $('#form-ticket-merge');
  let pending;

  const offer = async () => {
    const query = new URLSearchParams({ q: form.elements.find.value.trim(), limit: String(SEARCH_OFFERS) });
    const newest = beginLoad(form.elements.intoId);
    const found = (await api(`/tickets?${query}`))?.items ?? [];
    if (!newest()) return;

    form.elements.intoId.replaceChildren(el('option', { value: '', text: '–' }),
      ...found
        .filter((ticket) => ticket.id !== openTicketShown?.id && !ticket.mergedInto)
        .map((ticket) => el('option', { value: String(ticket.id), text: `${ticket.number} ${ticket.title}` })));
  };

  form.elements.find.addEventListener('input', () => {
    clearTimeout(pending);
    pending = setTimeout(() => offer().catch((err) => toastFailure(err)), 250);
  });

  form.addEventListener('submit', async (e) => {
    e.preventDefault();

    const ticket = openTicketShown;
    const into = Number(form.elements.intoId.value) || 0;
    if (!ticket || !into) return;

    const sure = await confirmDialog({
      title: t('ticket.mergeConfirmTitle', 'Merge the ticket?'),
      text: fillIn(t('ticket.mergeConfirmText',
        '{0} goes into {1}: its articles, the time noted on it and its watchers go there, and it stays merged.'),
      [ticket.number, form.elements.intoId.selectedOptions[0]?.textContent ?? '']),
      confirmLabel: t('ticket.mergeConfirm', 'Merge it'),
    });

    if (!sure) return;

    await mutate(() => api(`/tickets/${ticket.id}/merge`, { method: 'POST', body: JSON.stringify({ intoId: into }) }),
      t('msg.ticketMerged', 'Ticket merged'), () => openTicket(into));
  });
}

/** Wires the ticket screens' forms and buttons. */
function wireTickets() {
  wireTicketList();
  wireTicketSearch();
  wireReport();

  $('#ticket-edit').addEventListener('click', () => correctTicket(openTicketShown.id));
  $('#ticket-delete').addEventListener('click', deleteOpenTicket);
  wireTicketForm();

  const article = $('#form-article');
  offerArticleChannels();
  article.elements.channel.addEventListener('change', () => {
    showMailFields(article);
    signTheAnswer(article);
  });
  article.elements.forwards.addEventListener('change', () => showMailFields(article));
  $('#article-dont-forward').addEventListener('click', () => {
    article.elements.forwards.value = '';
    showMailFields(article);
  });
  article.addEventListener('submit', (e) => { e.preventDefault(); saveArticle(e.target); });
}
