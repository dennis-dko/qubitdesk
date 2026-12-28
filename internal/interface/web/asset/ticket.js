'use strict';

/*
 * The ticket that is open: opening one and putting it away, what its screen says
 * of it and what is done with it there, and what happened to it.
 */

/** The ticket that is open, as the server last answered it, or nobody. */
let openTicketShown = null;

/** The link that opens a ticket, in the words given. */
function ticketLink(id, words) {
  return el('a', { class: 'link', href: `#tickets/${id}`, 'data-ticket': String(id), text: words });
}

/**
 * Shows what an address names under the tickets: a ticket by its id, with the id of
 * one of its articles behind that the ticket at the article, and with "/edit" the
 * form correcting it; the form for another as "new" - and the list for anything
 * else, a form the reader may not have included.
 */
async function showTicketAt(record, how) {
  const [, id, part] = record.match(/^(\d+)(?:\/(edit|\d+))?$/) ?? [];

  if (part === 'edit') await correctTicket(id, how);
  else if (id) await openTicket(id, { ...how, article: part });
  else if (record !== 'new' || !beginATicket(how)) switchView('tickets', how);
}

/**
 * Opens a ticket on its own screen: what it is, what was written in it and what
 * happened to it, and where `how` names an article, that one under the reader's
 * eyes; see readRecord and showRecord for the rest of how. Its links are asked for
 * once it is on screen and given up with it: left under the heading of the next
 * one, a link made went to a ticket nobody was looking at.
 */
async function openTicket(id, how) {
  const answered = await readRecord('tickets', Number(id), async () => {
    const asked = await Promise.all([
      api(`/tickets/${id}`), api(`/tickets/${id}/articles`), api(`/tickets/${id}/history`),
      // Asked only of whoever may write in tickets, the right the server hands
      // them out to; anybody else would turn the whole ticket into a refusal.
      can('tickets:write') ? api(`/tickets/${id}/templates`) : { items: [] },
      can('tickets:write') ? api(`/tickets/${id}/signature`) : { signature: '' },
    ]);
    const [{ mergedInto }] = asked;

    // Named to whoever may open it as well, which asking for it finds out.
    return [...asked, mergedInto ? await api(`/tickets/${mergedInto}`).catch(() => null) : null];
  }, how);
  if (!answered) return;

  const [ticket, articles, history, templates, signed, into] = answered;

  if (openTicketShown?.id !== ticket.id) forgetWhatATicketHolds();

  openTicketShown = ticket;
  signatureShown = signed ?? {};
  drawTicketDetail(ticket, articles?.items ?? [], history?.items ?? [], into);
  offerTemplates(templates?.items ?? []);

  // Its parts before the screen is shown, on the tab this ticket was left on.
  const view = $('#view-ticket');
  view.dataset.record = String(ticket.id);
  $('#ticket-links').hidden = !can('assets:read', 'changes:read');
  offerTheTabsThatHoldSomething(view);

  $('#ticket-detail').hidden = false;
  showRecord('tickets', ticket.id, how);
  if (how?.article) showArticle($('#ticket-conversation'), how.article);

  await Promise.all([
    readWhatIsOpen(), readWhatWasTold(ticket.id), drawTicketLinks(ticket), drawTicketAside(ticket, articlesShown),
  ]);
}

/**
 * The items and the changes a ticket concerns, for whoever may read either. A
 * link is made where the reader works the ticket, as any change to it is.
 */
async function drawTicketLinks(ticket) {
  if (!can('assets:read', 'changes:read')) return;

  await drawLinks($('#ticket-links'), 'ticket', ticket.id, canWorkOn(ticket));
}

/** Whether the reader's role works in the queue - creates and changes its tickets. */
function worksIn(queueID) {
  return cache.ticketQueues.find((queue) => queue.id === queueID)?.reach === 'write';
}

/**
 * Whether the reader may change a ticket. One merged into another is worked on in that
 * one, and is offered nothing but to be watched and to be deleted.
 */
function canWorkOn(ticket) {
  const state = cache.states.find((candidate) => candidate.id === ticket.stateId);

  return can('tickets:write') && worksIn(ticket.queueId) && state?.type !== 'merged';
}

/**
 * Empties what stands under a ticket's head and beside it, with what was asked of it and
 * begun there: for another ticket, and for whoever signs in next.
 */
function forgetWhatATicketHolds() {
  forgetConversation($('#ticket-conversation'));
  emptyTheList($('#table-ticket-history'));
  forgetTicketFiles();
  forgetTicketPromises();
  forgetLinks($('#ticket-links'));
  forgetMergeChoice();
  forgetTicketAside();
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
  giveUpTheRecord('tickets');
  replyAddress = '';
  articlesShown = [];
  signatureShown = {};

  $('#ticket-detail').hidden = true;
  delete $('#view-ticket').dataset.record;
  for (const part of ['heading', 'facts', 'foot']) $(`#ticket-${part}`).replaceChildren();

  forgetWhatATicketHolds();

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
  if (recordAsked.get('tickets') === Number(id)) await openTicket(id, { keepPlace: true });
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
    if (recordAsked.get('tickets') === id) {
      forgetTheOpenTicket();
      switchView('tickets', { instead: true });
    }

    await refreshAll();
  });
}

/** The dynamic fields a ticket's facts have a place of their own for, by the names they ship under. */
const PLACED_FIELDS = ['WorkOrder', 'PlanBegin', 'PlanEnd'];

/**
 * What a ticket is, sorted into groups. What it does not have is left out, and so is a
 * group left with nothing - but that nobody owns a ticket is said, being the first thing
 * to know about one. `into` is the ticket it was merged into, or null where there is none
 * or the reader may not open it.
 */
function drawTicketFacts(ticket, into) {
  const byId = new Map(cache.ticketQueues.map((queue) => [queue.id, queue]));
  const of = (values, id) => values.find((value) => value.id === id);
  const state = of(cache.states, ticket.stateId);
  const priority = of(cache.priorities, ticket.priorityId);
  const type = of(cache.types, ticket.typeId);
  const queue = byId.get(ticket.queueId);
  const fields = ticketFieldFacts(ticket);

  $('#ticket-facts').replaceChildren(...[
    factGroup(t('record.summary', 'Summary'), [
      recordFact(t('field.organisationId', 'Organisation'), ticket.organisationName),
      recordFact(t('field.type', 'Type'), iconOf(type?.icon), type ? ticketTypeName(type.name) : null),
      recordFact(t('field.contactId', 'Contact'), ticket.contactName),
      recordFact(t('field.priority', 'Priority'), iconOf(priority?.icon), priority ? priorityName(priority.name) : null),
      recordFact(t('field.state', 'State'), state ? statusBadge(state) : `#${ticket.stateId}`),
    ]),
    factGroup(t('field.description', 'Description'), [fields.get('WorkOrder')]),
    factGroup(t('ticket.responsibilities', 'Responsibilities'), [
      recordFact(t('field.queue', 'Team'), iconOf(queue?.icon), queue ? queuePath(queue, byId) : `#${ticket.queueId}`),
      recordFact(t('ticket.lockStatus', 'Lock status'), ...ticket.locked
        ? [iconOf({ name: 'lock', tone: 'orange' }), t('ticket.lockedOnly', 'locked')]
        : [iconOf({ name: 'unlock', tone: 'grey' }), t('ticket.freeOnly', 'free')]),
      recordFact(t('ticket.owner', 'Owner'), ticket.ownerName || t('ticket.nobody', 'nobody')),
      recordFact(t('field.responsibleId', 'Responsible'), ticket.responsibleName),
    ]),
    factGroup(t('ticket.references', 'References'), [
      ticket.mergedInto ? longFact(t('ticket.mergedInto', 'Merged into'), into
        ? ticketLink(into.id, `${ticketName(into.number)} – ${into.title}`)
        : t('ticket.mergedOutOfSight', 'a ticket you cannot open')) : null,
    ]),
    factGroup(t('ticket.schedule', 'Schedule'), [
      recordFact(t('ticket.accounted', 'Time noted'), fmtTimeNoted(ticket.accountedMinutes ?? 0)),
      recordFact(t('field.pendingUntil', 'Pending until'),
        ticket.pendingUntil ? `${fmtMoment(ticket.pendingUntil)} (${fmtDistance(ticket.pendingUntil)})` : null),
      recordFact(t('ticket.plan', 'Plan'), plannedFor(ticket.fields ?? {})),
    ]),
    factGroup(t('ticket.furtherInformation', 'Further information'),
      [...fields].filter(([name]) => !PLACED_FIELDS.includes(name)).map(([, fact]) => fact)),
  ].filter(Boolean));
}

/** Time noted, in hours and minutes - not in days, which it would be read as working ones - or nothing where there is none. */
function fmtTimeNoted(minutes) {
  return [[Math.floor(minutes / 60), t('unit.hours', 'h')], [minutes % 60, t('unit.minutes', 'min')]]
    .filter(([count]) => count > 0)
    .map(([count, unit]) => `${fmtCount(count)} ${unit}`)
    .join(' ');
}

/** What a ticket is planned for: from one moment to another, or as much of that as is said. */
function plannedFor({ PlanBegin: [begin] = [], PlanEnd: [end] = [] }) {
  if (begin && end) return `${fmtMoment(begin)} – ${fmtMoment(end)}`;
  if (begin) return fillIn(t('ticket.plannedFrom', 'from {0}'), [fmtMoment(begin)]);

  return end ? fillIn(t('ticket.plannedUntil', 'until {0}'), [fmtMoment(end)]) : null;
}

/** Says under a ticket's facts who opened it and who changed it last, and when. */
function drawTicketFoot(history, articles) {
  const said = (words, entry) => fillIn(words, [whoDid(entry, articles), fmtMoment(entry.at)]);

  $('#ticket-foot').textContent = history.length ? [
    said(t('ticket.createdBy', 'Created by {0} on {1}.'), history[0]),
    said(t('ticket.changedBy', 'Last changed by {0} on {1}.'), history.at(-1)),
  ].join(' ') : '';
}

/** What a ticket is, what was written in it and what happened to it. */
function drawTicketDetail(ticket, articles, history, into = null) {
  $('#ticket-heading').textContent = `${ticketName(ticket.number)} – ${ticket.title}`;
  nameTheTab();
  drawTicketFacts(ticket, into);
  drawTicketFoot(history, articles);
  drawTicketPromises(ticket);

  const works = canWorkOn(ticket);

  for (const part of ['#ticket-edit', '#ticket-write', '#ticket-lock', '#ticket-merge', '#form-article']) $(part).hidden = !works;
  $('#ticket-link').hidden = !works || !can('assets:read', 'changes:read');
  $('#ticket-delete').hidden = !can('tickets:delete') || !worksIn(ticket.queueId);

  // Before the form is given to the ticket, because a draft put back chooses
  // its channel among those offered and is shown this ticket's address.
  replyAddress = [...articles].reverse().find((article) => article.sender === 'customer' && article.from)?.from
    ?? ticket.contactAddress ?? '';
  articlesShown = articles;
  offerArticleChannels();

  if (giveTheFormTo($('#form-article'), ticket.id)) {
    // A forward that was begun shows the pictures of the article it quotes.
    $('#form-article').elements.body.learn(articles.flatMap((article) => [...picturesIn(article, shelfOf(ticket))]));
    restoreDraft($('#form-article'));
  }

  showMailFields($('#form-article'));

  const lock = $('#ticket-lock');
  lock.textContent = ticket.locked ? t('ticket.unlock', 'Unlock') : t('ticket.lockIt', 'Lock');
  lock.dataset.action = ticket.locked ? 'unlock' : 'lock';
  lock.onclick = () => changeOpenTicket({ locked: !ticket.locked });

  const watch = $('#ticket-watch');
  watch.textContent = ticket.watching ? t('ticket.unwatch', 'Stop watching') : t('ticket.watchIt', 'Watch');
  watch.onclick = () => mutate(
    () => api(`/tickets/${ticket.id}/watch`, { method: ticket.watching ? 'DELETE' : 'PUT' }),
    ticket.watching ? t('msg.ticketUnwatched', 'No longer watching') : t('msg.ticketWatched', 'Watching'),
    () => readTheTicketAgain(ticket.id),
  );
  keepOnOneLine($('#ticket-actions'));

  drawArticles(ticket, articles);
  drawTicketHistory(history, articles);
  drawTicketFiles(ticket, articles);
}

/**
 * Saves a ticket, or one of its articles, as the PDF the server prints it as: in the
 * language the page is read in, under the ticket's number and the moment it was asked for.
 */
function printTicket(button, ticket, article) {
  const { day, time } = dayAndTimeIn(new Date(), readerZone());
  const name = ['Ticket', ticket.number, article?.id, day, time].filter(Boolean).join('_').replace(/[-:]/g, '');
  const printed = article ? `articles/${article.id}/print` : 'print';

  return turnOffWhile(button, () => mutate(
    () => fetchFile(`${API}/tickets/${ticket.id}/${printed}?lang=${encodeURIComponent(activeLanguage())}`),
    article ? t('msg.articlePrinted', 'Article printed') : t('msg.ticketPrinted', 'Ticket printed'),
    (file) => saveBlob(file, `${name}.pdf`),
  ));
}

/**
 * Closes the merge's window and empties its search and its choices, with whatever a
 * search is still bringing, once it is given up or another ticket is open.
 */
function forgetMergeChoice() {
  const form = $('#form-ticket-merge');

  form.reset();
  form.elements.intoId.replaceChildren(el('option', { value: '', text: '–' }));
  dropLoads(form.elements.intoId);
  closeFormPopup(form);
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

  const article = $('#form-article');

  $('#ticket-edit').addEventListener('click', () => correctTicket(openTicketShown.id));
  $('#ticket-write').addEventListener('click', () => {
    // The form whole: the editor brings no more than itself into sight, and what sends
    // the article stands below it.
    article.scrollIntoView();
    article.elements.body.focus({ preventScroll: true });
  });
  $('#ticket-print').addEventListener('click', (e) => printTicket(e.currentTarget, openTicketShown));
  $('#ticket-link').addEventListener('click', () => {
    openTheTabOf($('#ticket-links'));
    $('#form-ticket-link').elements.object.focus();
  });
  $('#ticket-merge').addEventListener('click', () =>
    startCreating($('#form-ticket-merge'), forgetMergeChoice, $('#ticket-merge-cancel')));
  $('#ticket-merge-cancel').addEventListener('click', forgetMergeChoice);
  $('#ticket-delete').addEventListener('click', deleteOpenTicket);
  wireLinkForm($('#ticket-links'));
  wireTicketMerge();
  wireTicketForm();
  wireArticles();
  wireTicketHistory();
  wireTicketFiles();
  wireTicketAside();
  setInterval(readThePromisesAgain, PROMISES_POLL_MS);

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
