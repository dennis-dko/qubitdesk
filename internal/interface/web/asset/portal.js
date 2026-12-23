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

/** Reads the page of tickets the filter asks for, and draws it. */
async function loadPortalTickets() {
  const finished = $('#form-portal-filter').elements.finished.value === 'true';
  const page = await api(`/portal/tickets?limit=${CUSTOMER_PAGE}${finished ? '&finished=true' : ''}`);
  const items = page?.items ?? [];

  fillTable($('#table-portal tbody'), items.map((ticket) => el('tr', {},
    el('td', { class: 'text' }, el('button', {
      type: 'button', class: 'link', text: ticket.title, onclick: () => openPortalTicket(ticket.id),
    })),
    el('td', { text: ticketName(ticket.number) }),
    el('td', {}, statusBadge({ name: ticket.state, icon: ticket.stateIcon })),
    el('td', { class: 'text', text: ticket.contactName || '–' }),
    el('td', { text: fmtMoment(ticket.updatedAt) }),
  )), 5, finished
    ? t('portal.noneFinished', 'No finished tickets.')
    : t('portal.none', 'No tickets being worked on.'));
  customerOverflow($('#portal-overflow'), items.length, page?.totalCount ?? 0);
}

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
        text: `${file.filename} (${fileSize(file.size)})`,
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
  $('#form-portal-filter').addEventListener('change', () => loadPortalTickets().catch((err) => toastFailure(err)));
  $('#form-portal-filter').addEventListener('submit', (e) => e.preventDefault());
  $('#form-portal-ticket').addEventListener('submit', (e) => { e.preventDefault(); savePortalTicket(e.target); });
  $('#form-portal-answer').addEventListener('submit', (e) => { e.preventDefault(); savePortalAnswer(e.target); });
  $('#portal-ticket-close').addEventListener('click', closePortalTicket);
}
