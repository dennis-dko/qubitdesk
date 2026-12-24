'use strict';

/*
 * The customer's portal: the tickets somebody who signs in as a contact follows, the
 * one of them that is open on its own screen, and the forms one is opened and answered
 * with.
 */

/** The customer's ticket that is open, as the server last answered it, or null. */
let portalTicketShown = null;

/**
 * Fills the portal's screen for an account that reaches it: a page of the
 * tickets it follows and the queues a ticket is opened in. The question of
 * which queue is put only where there is more than one, and the form goes where
 * there is none, with a sentence saying why rather than nothing.
 */
async function loadPortal() {
  if (!can('portal:use')) return;

  await loadPortalTickets();
  await loadPublishedFAQ('portal');

  const form = $('#form-portal-ticket');
  let queues = [];

  try {
    queues = (await api('/portal/queues'))?.items ?? [];
  } catch (err) {
    // An account that signs in as no contact is refused this, and has nothing
    // to open a ticket as - which the empty screen says on its own.
    if (err.status !== 409) throw err;
  }

  // A choice nobody has made yet where there are several, so that the first
  // queue in the list is not where every ticket lands because nobody looked.
  if (!beingEdited(form)) {
    fillSelect(form.elements.queueId, queues,
      queues.length > 1 ? { placeholder: t('portal.chooseQueue', 'choose…') } : {});
  }

  $('#portal-queue-choice').hidden = queues.length < 2;
  form.elements.queueId.required = queues.length > 1;
  form.hidden = queues.length === 0;
  $('#portal-no-queue').hidden = queues.length > 0;
}

// ------------------------------------------------------------------ the list

/**
 * What the list is asked for, as one question: words, only the reader's own tickets,
 * and only the open ones. Null until it was asked for anything; see usualPortalList.
 */
let portalAsked = null;

/** Where this browser keeps the list's two switches as they were left, per account as a table's page size is. */
function portalSwitchesKey() {
  return `qubitdesk_portallist_${me.user?.id ?? 0}`;
}

/** What the list opens with: the switches as the reader left them, both on the first time. */
function usualPortalList() {
  let left = null;

  try {
    left = JSON.parse(localStorage.getItem(portalSwitchesKey()));
  } catch {
    // Storage that refuses costs the next visit the choice.
  }

  return { text: '', mine: left?.mine !== false, open: left?.open !== false };
}

/** Asks the list for tickets, from its first page on, and shows in its search what it is asked for. */
function askThePortalList(asked) {
  const table = $('#table-portal');
  const { text, mine, open } = $('#form-portal-filter').elements;

  portalAsked = asked;
  text.value = asked.text;
  mine.checked = asked.mine;
  open.checked = asked.open;

  // Whom a ticket is for is said only where others' stand in the list as well.
  if (asked.mine && pagerOf(table).sort?.key === 'contact') pagerOf(table).sort = null;

  firstPage(table);
}

/** Asks the list for what its search says by now, and keeps how its switches stand for the next visit. */
function askAsTheSearchSays() {
  const { text, mine, open } = $('#form-portal-filter').elements;

  askThePortalList({ text: text.value.trim(), mine: mine.checked, open: open.checked });

  try {
    localStorage.setItem(portalSwitchesKey(), JSON.stringify({ mine: mine.checked, open: open.checked }));
  } catch {
    // Storage that refuses costs the next visit the choice.
  }

  loadPortalTickets().catch((err) => toastFailure(err));
}

/** What the list shows, as its address says it: what it is asked for beyond how it opens the first time, and its order. */
function portalInTheAddress() {
  if (!portalAsked) return '';

  const said = new URLSearchParams();

  if (portalAsked.text) said.set('text', portalAsked.text);
  if (!portalAsked.mine) said.set('mine', 'false');
  if (!portalAsked.open) said.set('finished', 'any');
  for (const [name, value] of Object.entries(serverSort($('#table-portal')) ?? {})) said.set(name, value);

  return said.toString();
}

/**
 * Shows the portal on what its address says, as portalInTheAddress writes it; one
 * that says nothing shows the list as it opens. A list that shows it already is
 * left as it stands, on the page it was on.
 */
async function showPortalAt(said, how) {
  if (said === portalInTheAddress()) {
    switchView('portal', how);
    return;
  }

  const asked = new URLSearchParams(said);

  sortLike($('#table-portal'), asked.get('sort'), asked.get('order') !== 'asc');
  askThePortalList(!said ? usualPortalList() : {
    text: asked.get('text') ?? '', mine: asked.get('mine') !== 'false', open: asked.get('finished') !== 'any',
  });

  const newest = beginLoad($('#view-portal'));
  await loadPortalTickets();
  if (newest()) switchView('portal', { ...how, filled: true });
}

/** What the list says about a ticket, by the name of the column; see cellsUnder. */
const PORTAL_CELLS = {
  number: (ticket) => el('td', { class: 'text' }, el('a', {
    class: 'link', href: `#portal/${ticket.id}`, 'data-ticket': String(ticket.id), text: ticket.number,
  })),
  title: (ticket) => el('td', { class: 'text', text: ticket.title }),
  contact: (ticket) => namedOrNobody(ticket.contactName),
  created: (ticket) => el('td', { text: fmtMoment(ticket.createdAt) }),
  state: (ticket) => el('td', {}, statusBadge({ name: ticket.state, icon: ticket.stateIcon })),
  priority: (ticket) => el('td', {}, iconOf(ticket.priorityIcon), priorityName(ticket.priority)),
};

/**
 * Reads the page of tickets the list is on, the newest first unless a heading was
 * pressed, and draws it. What the server refuses to look for, which an address can
 * ask, is not asked again with every change: the list is as it opens then.
 */
async function loadPortalTickets() {
  if (!portalAsked) askThePortalList(usualPortalList());

  const table = $('#table-portal');
  const newest = beginLoad(table);
  const order = serverSort(table);
  const { text, mine, open } = portalAsked;
  const query = new URLSearchParams(order ?? { sort: 'created', order: 'desc' });
  let page;

  if (text) query.set('text', text);
  if (mine) query.set('mine', 'true');
  if (!open) query.set('finished', 'any');

  try {
    page = await api(`/portal/tickets?${serverPageQuery(table, query)}`);
  } catch (err) {
    if (err.status !== 400 || !(text || order) || !newest()) throw err;

    toastFailure(err);
    pagerOf(table).sort = null;
    askThePortalList(usualPortalList());
    await loadPortalTickets();

    return;
  }
  if (!newest()) return;

  // A ticket's number stands under the installation's own word for one.
  $('#portal-number-heading').firstChild.data = configValue('Ticket::Hook') ?? '';
  $('#portal-contact-heading').hidden = mine;

  const headings = cellsOf(table.tHead.rows[0]);
  const total = page?.totalCount ?? 0;
  const backToTheRow = keepFocusIn(table.tBodies[0]);

  fillTable(table.tBodies[0], (page?.items ?? []).map((ticket) => el('tr', {
    class: FINISHED_STATES.includes(ticket.stateType) ? 'opens finished' : 'opens',
    onclick: (e) => openFromTheRow(e, () => openPortalTicket(ticket.id).catch((err) => toastFailure(err))),
  }, ...cellsUnder(headings, PORTAL_CELLS, ticket))), headings.length, noPortalTickets());
  pagedOnServer(table, total);
  backToTheRow();

  $('#portal-list-said').textContent = ticketsCounted(total);
  sayWhatIsAskedOf('portal');
}

/** Why the list is empty, in words. */
function noPortalTickets() {
  if (portalAsked.text) return t('portal.noneFound', 'Nothing was found.');

  return portalAsked.open ? t('portal.none', 'No open tickets.') : t('ticket.empty', 'No tickets.');
}

/** Puts the portal back to how it opens, for whoever signs in next. */
function forgetThePortal() {
  forgetTheOpenPortalTicket();
  portalAsked = null;

  $('#form-portal-filter').reset();
  $('#portal-list-said').textContent = '';
}

// ------------------------------------------------------------- the open ticket

/** Shows what an address names under the portal: a ticket by its id, and the list for anything else. */
async function showPortalTicketAt(record, how) {
  if (/^\d+$/.test(record)) await openPortalTicket(record, how);
  else switchView('portal', how);
}

/** Opens one of the customer's tickets on its own screen; see readRecord and showRecord for how. */
async function openPortalTicket(id, how) {
  const answered = await readRecord('portal', Number(id), () => Promise.all([
    api(`/portal/tickets/${id}`), api(`/portal/tickets/${id}/articles`),
  ]), how);
  if (!answered) return;

  const [ticket, articles] = answered;
  if (portalTicketShown?.id !== ticket.id) forgetConversation($('#portal-conversation'));

  portalTicketShown = ticket;
  drawPortalTicket(ticket, articles?.items ?? []);
  if (giveTheFormTo($('#form-portal-answer'), ticket.id)) restoreDraft($('#form-portal-answer'));

  showRecord('portal', ticket.id, how);
}

/**
 * Where a ticket stands, and what a customer is shown of what was written in it. An
 * agent is never named, whose mail goes out under the team's name as well, and the form
 * to answer with gives way to a sentence where the ticket takes no answer.
 */
function drawPortalTicket(ticket, articles) {
  const fields = ticket.fields ?? [];

  $('#portal-ticket-title').textContent = ticket.title;
  $('#portal-ticket-number').textContent = ticketName(ticket.number);

  $('#portal-ticket-facts').replaceChildren(
    recordFact(t('field.priority', 'Priority'), iconOf(ticket.priorityIcon), priorityName(ticket.priority)),
    recordFact(t('field.state', 'State'), statusBadge({ name: ticket.state, icon: ticket.stateIcon })),
    recordFact(t('field.contactId', 'Contact'), ticket.contactName || t('ticket.nobody', 'nobody')),
    ...ticket.mergedInto ? [recordFact(t('ticket.mergedInto', 'Merged into'), el('a', {
      class: 'link', href: `#portal/${ticket.mergedInto}`, text: t('ticket.openMergedInto', 'the ticket it went into'),
    }))] : [],
  );
  $('#portal-ticket-created').textContent = fillIn(t('ticket.createdAt', 'Created {0}'), [fmtMoment(ticket.createdAt)]);

  $('#portal-ticket-more').hidden = fields.length === 0;
  $('#portal-ticket-fields').replaceChildren(...fields.map((field) =>
    recordFact(field.label, shownFieldValues({ type: field.type, options: [] }, field.values))));

  drawConversation($('#portal-conversation'), articles, (article) => ({
    by: whoseWords(article),
    is: article.own ? ['own'] : [],
    tinted: article.sender !== 'customer',
    signs: [channelSign(article)],
    download: (file) => downloadAttachment(ticket.id, file, 'portal/tickets'),
  }));

  $('#portal-ticket-answer').hidden = !ticket.answerable;
  $('#form-portal-answer').hidden = !ticket.answerable;
  $('#portal-no-answer').hidden = ticket.answerable;
  $('#portal-no-answer').textContent = ticket.answerable ? '' : ticket.stateType === 'merged'
    ? t('portal.wentOn', 'This ticket was merged into another one, where the conversation goes on.')
    : t('portal.noAnswer', 'This ticket takes no more answers. If something is still open, open a new one.');
}

/** Whom an article is by, as its customer is told: themselves, a colleague by name, or the service desk. */
function whoseWords(article) {
  if (article.own) return t('portal.you', 'You');
  if (article.sender !== 'customer') return t('portal.serviceDesk', 'Service desk');

  return article.authorName || t('portal.yourSide', 'Your side');
}

/** Empties the ticket's screen of the one that was open, for whoever signs in next or a list that takes its place. */
function forgetTheOpenPortalTicket() {
  portalTicketShown = null;
  giveUpTheRecord('portal');
  forgetConversation($('#portal-conversation'));

  for (const part of ['title', 'number', 'facts', 'created', 'fields']) $(`#portal-ticket-${part}`).replaceChildren();

  const answer = $('#form-portal-answer');
  delete answer.dataset.writtenFor;
  answer.reset();
}

/**
 * Opens a ticket from the portal's form, and then sends its files with the
 * article it was opened with - after the form is emptied, as an article's files
 * go on the staff's side, so that a file refused cannot leave the text behind
 * for a second press to send again. It ends on the ticket, unless the customer has
 * gone on meanwhile, to another screen or to another ticket.
 */
function savePortalTicket(form) {
  const files = [...(form.elements.files.files ?? [])];
  const queue = form.elements.queueId.value;
  const body = JSON.stringify({
    title: form.elements.title.value.trim(),
    ...form.elements.body.written(),
    ...(queue && !$('#portal-queue-choice').hidden ? { queueId: Number(queue) } : {}),
  });

  mutate(() => api('/portal/tickets', { method: 'POST', body }), t('msg.portalOpened', 'Ticket opened'),
    async (ticket) => {
      form.reset();
      if (!ticket?.id) return;

      if (files.length) {
        const articles = await api(`/portal/tickets/${ticket.id}/articles`);
        await attachFiles(ticket.id, articles?.items?.[0]?.id, files, 'portal/tickets');
      }

      if (!$('#view-portal').hidden && !recordAsked.has('portal')) await openPortalTicket(ticket.id);
    });
}

/**
 * Sends the customer's answer to the open ticket, with its files, and shows it in what
 * was written, whatever that had been narrowed to. A finished ticket whose team opens
 * a new one for an answer stays as it is: the answer says which ticket it landed in,
 * and that one is opened then. Neither comes over a ticket the customer has gone on to.
 */
function savePortalAnswer(form) {
  if (!portalTicketShown) return;

  const { id } = portalTicketShown;
  const files = [...(form.elements.files.files ?? [])];
  const body = JSON.stringify(form.elements.body.written());

  mutate(() => api(`/portal/tickets/${id}/articles`, { method: 'POST', body }), t('msg.portalAnswered', 'Answer sent'),
    async (article) => {
      const landed = article?.ticketId || id;

      emptyTheFormOf(form, id);
      await attachFiles(landed, article?.id, files, 'portal/tickets');
      if (recordAsked.get('portal') !== id) return;

      $('#portal-conversation .conversation-bar').reset();
      await openPortalTicket(landed, { keepPlace: landed === id });
    });
}

/** Wires the portal's screen. */
function wirePortal() {
  const search = $('#form-portal-filter');
  const { text } = search.elements;

  SERVER_PAGE_LOADERS['table-portal'] = () => loadPortalTickets().catch((err) => toastFailure(err));

  search.addEventListener('submit', (e) => { e.preventDefault(); askAsTheSearchSays(); });
  search.addEventListener('change', (e) => { if (e.target !== text) askAsTheSearchSays(); });
  text.addEventListener('input', () => { if (!text.value && portalAsked?.text) askAsTheSearchSays(); });

  $('#form-portal-ticket').addEventListener('submit', (e) => { e.preventDefault(); savePortalTicket(e.target); });
  $('#form-portal-answer').addEventListener('submit', (e) => { e.preventDefault(); savePortalAnswer(e.target); });
  $('#portal-ticket-answer').addEventListener('click', () => {
    $('#portal-answer-card').scrollIntoView({ block: 'center' });
    $('#form-portal-answer').elements.body.focus({ preventScroll: true });
  });

  wireConversation($('#portal-conversation'));
}
