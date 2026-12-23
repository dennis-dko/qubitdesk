'use strict';

/*
 * The customer's portal: the tickets somebody who signs in as a contact follows,
 * the one of them that is open, and the forms one is opened and answered with.
 */

/** The ticket open on the portal's screen, or null. */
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
  number: (ticket) => el('td', { class: 'text' }, el('button', {
    type: 'button',
    class: 'link',
    'data-ticket': String(ticket.id),
    text: ticket.number,
    onclick: () => openPortalTicket(ticket.id),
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
    onclick: (e) => openFromTheRow(e, () => openPortalTicket(ticket.id)),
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
  closePortalTicket();
  portalAsked = null;

  $('#form-portal-filter').reset();
  $('#portal-list-said').textContent = '';
}

// ------------------------------------------------------------- the open ticket

/**
 * Opens one of the tickets on the portal's screen: where it stands, and what
 * the customer is shown of it, the oldest first, each article with who wrote it
 * and its files.
 *
 * The ticket opened last, as on the staff's side - see openTicket - and nothing
 * once the customer has signed out: answered after it, an open drew the
 * customer's ticket and what was written in it into the portal of whoever
 * signed in next, open.
 */
async function openPortalTicket(id) {
  const newest = beginLoad($('#portal-ticket'));
  const [ticket, articles] = await Promise.all([
    api(`/portal/tickets/${id}`), api(`/portal/tickets/${id}/articles`),
  ]);
  if (!newest()) return;

  portalTicketShown = ticket;

  $('#portal-ticket-title').textContent = ticket.title;
  $('#portal-ticket-facts').replaceChildren(
    `${ticketName(ticket.number)} · `,
    statusBadge({ name: ticket.state, icon: ticket.stateIcon }),
    ` · ${fillIn(t('portal.opened', 'opened {0}'), [fmtMoment(ticket.createdAt)])}`,
  );

  const fields = ticket.fields ?? [];
  $('#portal-ticket-fields').replaceChildren(...fields.flatMap((field) => [
    el('dt', { text: field.label }),
    el('dd', { text: shownFieldValues({ type: field.type, options: [] }, field.values) }),
  ]));
  $('#portal-ticket-fields').hidden = fields.length === 0;

  $('#portal-thread').replaceChildren(...(articles?.items ?? []).map((article) => el('li', {},
    el('p', { class: 'muted', text: [
      article.sender === 'customer'
        ? (article.authorName || t('portal.you', 'you'))
        : (article.authorName || t('portal.serviceDesk', 'the service desk')),
      fmtMoment(article.createdAt),
    ].join(' · ') }),
    article.subject ? el('strong', { text: article.subject }) : null,
    showText(el('div', { class: 'ticket-article-body' }), article.body, article.bodyHtml),
    article.attachments.length ? el('ul', { class: 'ticket-attachments' }, ...article.attachments.map((file) => el('li', {},
      el('button', {
        type: 'button',
        class: 'link',
        text: `${file.filename} (${fmtFileSize(file.size)})`,
        onclick: () => downloadAttachment(ticket.id, file, 'portal/tickets').catch((err) => toastFailure(err)),
      })))) : null,
  )));

  $('#portal-ticket').hidden = false;
  $('#portal-ticket').scrollIntoView({ block: 'start' });
}

/** Puts the open ticket away, and what was written about it with it, and an open still on its way. */
function closePortalTicket() {
  dropLoads($('#portal-ticket'));
  portalTicketShown = null;
  $('#portal-ticket').hidden = true;
  $('#portal-thread').replaceChildren();
  $('#portal-ticket-title').textContent = '';
  $('#portal-ticket-facts').textContent = '';
  $('#portal-ticket-fields').replaceChildren();
  $('#portal-ticket-fields').hidden = true;
  $('#form-portal-answer').reset();
}

/**
 * Opens a ticket from the portal's form, and then sends its files with the
 * article it was opened with - after the form is emptied, as an article's files
 * go on the staff's side, so that a file refused cannot leave the text behind
 * for a second press to send again.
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

      if (ticket?.id && files.length) {
        const articles = await api(`/portal/tickets/${ticket.id}/articles`);
        await attachFiles(ticket.id, articles?.items?.[0]?.id, files, 'portal/tickets');
      }

      await loadPortalTickets();
      if (ticket?.id) await openPortalTicket(ticket.id);
    });
}

/**
 * Sends the customer's answer to the open ticket, with its files. The answer
 * says which ticket it landed in, which is a new one where the ticket was
 * finished and its queue opens one for an answer - and that is the one opened
 * afterwards.
 */
function savePortalAnswer(form) {
  if (!portalTicketShown) return;

  const id = portalTicketShown.id;
  const files = [...(form.elements.files.files ?? [])];
  const body = JSON.stringify(form.elements.body.written());

  mutate(() => api(`/portal/tickets/${id}/articles`, { method: 'POST', body }), t('msg.portalAnswered', 'Answer sent'),
    async (article) => {
      form.reset();

      const landed = article?.ticketId || id;
      await attachFiles(landed, article?.id, files, 'portal/tickets');
      await loadPortalTickets();
      await openPortalTicket(landed);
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
  $('#portal-ticket-close').addEventListener('click', closePortalTicket);
}
