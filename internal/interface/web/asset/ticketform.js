'use strict';

/*
 * The form a ticket is opened with and corrected in, on a screen of its own. One
 * form does both, told apart by the ticket it carries, as every form of the page
 * does.
 */

/** The ticket the form was filled with to correct it, or nobody while it opens one. */
let ticketCorrected = null;

/** The contact the form opens a ticket for, where one was asked for, as its choice holds them, or nobody. */
let ticketBegunFor = null;

/** The teams the reader may open a ticket in: those still offered that a role of theirs works in. */
function teamsToOpenIn() {
  return can('tickets:create') ? cache.ticketQueues.filter(({ valid, reach }) => valid && reach === 'write') : [];
}

/**
 * Shows the form a ticket is opened with, as it was left where one was begun, and for the
 * contact the address asks for in `query`. Whoever may open one in no team is led to the
 * list, and told.
 */
async function beginATicket({ query = '', ...how } = {}) {
  if (!teamsToOpenIn().length) {
    switchView('tickets', how);
    toast(t('ticket.noTeam', 'You may not open a ticket in any team.'), 'error');

    return;
  }

  const form = $('#form-ticket');
  const asked = can('customers:read') ? idAskedFor(query, 'contact') : '';
  const record = asked ? `new?contact=${asked}` : 'new';
  const begun = (form.dataset.writtenFor === record && beingEdited(form)) || draftKept(form, record);

  const answered = await readRecord('tickets', null, async () => ({
    contact: asked && !begun ? await api(`/contacts/${asked}`) : null,
  }));
  if (!answered) return;

  if (giveTheFormTo(form, record)) {
    const { contact } = answered;

    holdNoTicket(form, contact?.valid ? keptEntry(contact.id, SEARCHED_KINDS.contact.describe(contact)) : null);
    restoreDraft(form);
  }

  switchView('tickets', { screen: 'ticket-form', record, ...how });
  form.elements.title.focus({ preventScroll: true });
}

/**
 * Shows the form holding a ticket to correct, as the server has it now - or as
 * it was left, where a correction of it was begun. Whoever cannot work on the ticket
 * is led to the ticket itself, and told.
 */
async function correctTicket(id, { instead = false } = {}) {
  const answered = await readRecord('tickets', null, async () => {
    const ticket = await api(`/tickets/${id}`);

    return [ticket, canWorkOn(ticket) ? (await api(`/tickets/assignees?queue=${ticket.queueId}`))?.items ?? [] : null];
  });
  if (!answered) return;

  const [ticket, assignees] = answered;

  if (!assignees) {
    toast(can('tickets:write') && worksIn(ticket.queueId) ? wentOnElsewhere()
      : t('ticket.readOnly', 'You may read this ticket, but not change it.'), 'error');
    await openTicket(ticket.id, { instead: true });

    return;
  }

  const form = $('#form-ticket');
  const given = giveTheFormTo(form, ticket.id);

  if (!beingEdited(form)) editTicket(form, ticket, assignees);
  if (given) restoreDraft(form);

  switchView('tickets', { screen: 'ticket-form', record: `${ticket.id}/edit`, instead });
}

/**
 * Fills the ticket form's choices. Opening a ticket is offered the queues the
 * reader works in and the values still offered; correcting one keeps what the
 * ticket already carries among them, retired or not, because it may stay.
 */
function fillTicketForm(form, ticket, assignees) {
  const offered = (items, current) => items.filter((item) => item.valid || item.id === current);

  fillLevelChoices(form.elements.serviceLevelId, ticket?.serviceLevelId ?? null,
    ticket ? t('sla.none', 'none') : t('sla.asQueue', 'as the team says'));
  const working = cache.ticketQueues.filter((queue) =>
    (queue.reach === 'write' && queue.valid) || queue.id === ticket?.queueId);

  fillSelect(form.elements.queueId, queueChoices(working), { labelKey: 'label', valueKey: 'value' });

  // A new ticket starts in the team the installation names as its default,
  // where the reader works in it - not in whichever team sorts first.
  const preferred = ticket ? null : working.find((queue) =>
    queue.name.localeCompare(configValue('Ticket::Queue::Default') ?? '', undefined, { sensitivity: 'accent' }) === 0);
  if (preferred) form.elements.queueId.value = String(preferred.id);

  fillSelect(form.elements.typeId,
    offered(cache.types, ticket?.typeId).map((type) => ({ value: String(type.id), label: ticketTypeName(type.name) })),
    { labelKey: 'label', valueKey: 'value' });

  fillSelect(form.elements.priorityId,
    offered(cache.priorities, ticket?.priorityId)
      .map((priority) => ({ value: String(priority.id), label: priorityName(priority.name) })),
    { labelKey: 'label', valueKey: 'value' });

  fillSelect(form.elements.stateId,
    offered(cache.states, ticket?.stateId)
      .filter((state) => state.type !== 'merged' || state.id === ticket?.stateId)
      .map((state) => ({ value: String(state.id), label: statusName(state.name) })),
    { labelKey: 'label', valueKey: 'value' });

  fillSelect(form.elements.channel,
    AGENT_CHANNELS.map((channel) => ({ value: channel, label: channelName(channel) })),
    { labelKey: 'label', valueKey: 'value' });

  for (const [field, current, name] of [
    ['ownerId', ticket?.ownerId, ticket?.ownerName],
    ['responsibleId', ticket?.responsibleId, ticket?.responsibleName],
  ]) {
    const people = assignees.map((person) => ({ value: String(person.id), label: person.name }));
    if (current && !people.some((person) => person.value === String(current))) {
      people.push({ value: String(current), label: name || `#${current}` });
    }

    fillSelect(form.elements[field], people,
      { placeholder: t('ticket.nobody', 'nobody'), labelKey: 'label', valueKey: 'value' });
  }

  offerFound('ticketContact', ticket ? keptEntry(ticket.contactId, ticket.contactName) : ticketBegunFor);
  offerFound('ticketOrganisation', keptEntry(ticket?.organisationId, ticket?.organisationName));

  if (!ticket) {
    const shipped = (items, name) => items.find((item) => item.name === name)?.id;

    form.elements.typeId.value = String(shipped(cache.types, 'unclassified') ?? form.elements.typeId.value);
    form.elements.priorityId.value = String(shipped(cache.priorities, '3-normal') ?? form.elements.priorityId.value);
  }

  drawTicketFields(form, ticket);
}

/**
 * Shows the fields of one of the form's two jobs. The text a ticket is opened
 * with goes with the opening, and its files with it: a hidden control that is still
 * required cannot be submitted past and cannot be scrolled to, so the text stops being
 * required.
 */
function showTicketJob(form, correcting) {
  const customers = can('customers:read');

  for (const field of $$('.ticket-new-only', form)) field.hidden = correcting;
  for (const field of $$('.ticket-edit-only', form)) field.hidden = !correcting;

  // Who a ticket is for, where the reader may read customers - decided here
  // with the job rather than by data-perm, which would show the organisation
  // again on every reload whichever job the form is doing.
  for (const label of $$('.ticket-customer', form)) {
    label.hidden = !customers || (label.classList.contains('ticket-edit-only') && !correcting);
  }

  form.elements.body.required = !correcting;
}

/** Puts a ticket into the form, to correct it. */
function editTicket(form, ticket, assignees) {
  ticketCorrected = ticket;
  fillTicketForm(form, ticket, assignees);
  showTicketJob(form, true);

  form.elements.id.value = String(ticket.id);
  form.elements.title.value = ticket.title;
  form.elements.queueId.value = String(ticket.queueId);
  form.elements.typeId.value = String(ticket.typeId);
  form.elements.priorityId.value = String(ticket.priorityId);
  form.elements.stateId.value = String(ticket.stateId);
  form.elements.ownerId.value = ticket.ownerId ? String(ticket.ownerId) : '';
  form.elements.responsibleId.value = ticket.responsibleId ? String(ticket.responsibleId) : '';

  const waiting = ticket.pendingUntil ? dayAndTimeIn(ticket.pendingUntil, readerZone()) : { day: '', time: '' };
  setDateField(form.elements.pendingDay, waiting.day);
  form.elements.pendingTime.value = waiting.time;
  noteTheRecord(form);

  // Drawn rather than declared with a key, because it carries the ticket's
  // number; see editRole for why the key has to come off.
  const heading = $('#ticket-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('ticketFormTitle', () => {
    heading.textContent = t('ticket.edit', 'Correct {0}').replace('{0}', ticketName(ticket.number));
  });

  swapTheLabel($('#ticket-submit'), 'action.save', 'Save');
}

/** Puts the form back to opening a ticket, throwing away what was begun in it. */
function resetTicketForm() {
  const form = $('#form-ticket');

  form.reset();
  delete form.dataset.writtenFor;
  holdNoTicket(form);
}

/** Turns the form to opening a ticket, with nothing filled in but what one starts as. */
function holdNoTicket(form, whom = null) {
  ticketCorrected = null;
  ticketBegunFor = whom;
  form.elements.id.value = '';
  setDateField(form.elements.pendingDay, '');

  fillTicketForm(form, null, []);
  showTicketJob(form, false);

  stopRedrawing('ticketFormTitle');
  swapTheLabel($('#ticket-form-title'), 'ticket.create', 'Open a ticket');
  swapTheLabel($('#ticket-submit'), 'ticket.open', 'Open the ticket');
}

/**
 * Sends the ticket form: a new ticket with the text it starts from and its files, or
 * the correction of the one it holds. Either ends on the ticket itself, unless the
 * reader has gone on before the answer came - to another screen, or to another
 * ticket's correction, which the form then holds and keeps.
 */
function saveTicket(form) {
  const id = form.elements.id.value;
  const value = (name) => (form.elements[name].value ? Number(form.elements[name].value) : undefined);

  const { writtenFor } = form.dataset;
  const saved = async (ticket) => {
    if (letGoOfTheForm(form, writtenFor, id ? null : resetTicketForm)) await openTicket(ticket, { instead: true });
  };

  if (!id) {
    const files = [...form.elements.files.files];
    const fields = {
      title: form.elements.title.value.trim(),
      queueId: value('queueId'),
      typeId: value('typeId'),
      priorityId: value('priorityId'),
      channel: form.elements.channel.value,
      customerVisible: form.elements.customerVisible.checked,
      minutes: Number(form.elements.minutes.value) || 0,
      ...(can('customers:read') && value('contactId') ? { contactId: value('contactId') } : {}),
      ...(value('serviceLevelId') ? { serviceLevelId: value('serviceLevelId') } : {}),
      ...ticketFieldsSent(form, false),
    };

    // The files go with the ticket, in the request that opens it: one refused leaves
    // nothing opened and everything in the form.
    mutate(async () => api('/tickets', {
      method: 'POST',
      body: JSON.stringify({ ...fields, ...await textAndFiles(form.elements.body, files) }),
    }), t('msg.ticketOpened', 'Ticket opened'), (opened) => saved(opened.id));

    return;
  }

  mutate(() => api(`/tickets/${id}`, { method: 'PUT', body: JSON.stringify(correctionIn(form)) }),
    t('msg.ticketSaved', 'Ticket saved'), () => saved(id));
}

/** What a correction can say of a ticket by naming something of it, and how it says that there is none. */
const NAMED_BY_A_CORRECTION = {
  queueId: null,
  typeId: null,
  priorityId: null,
  stateId: null,
  ownerId: 'clearOwner',
  responsibleId: 'clearResponsible',
  contactId: 'clearContact',
  organisationId: 'clearOrganisation',
  serviceLevelId: 'clearServiceLevel',
};

/**
 * What a correction says, which is what was changed in the form; see changedIn.
 *
 * What was not is the server's to decide as well as somebody else's: it takes a
 * new contact's organisation along, lets go of an owner who cannot work in the
 * new team and makes a new one responsible where nobody was - unless the request
 * says otherwise, which a form sending everything it held always did.
 *
 * A moment to wait for goes only with a state that waits: the server refuses one
 * for any other, rather than quietly dropping it. A state newly chosen has to
 * say its moment, changed or not.
 */
function correctionIn(form) {
  const changed = changedIn(form);
  const said = { ...('title' in changed ? { title: changed.title.trim() } : {}), ...ticketFieldsSent(form, true) };

  for (const [field, none] of Object.entries(NAMED_BY_A_CORRECTION)) {
    if (changed[field]) said[field] = Number(changed[field]);
    else if (none && field in changed) said[none] = true;
  }

  const day = form.elements.pendingDay.value;
  const state = cache.states.find((candidate) => String(candidate.id) === form.elements.stateId.value);

  if (day && ['pending-reminder', 'pending-auto'].includes(state?.type)
    && ['stateId', 'pendingDay', 'pendingTime'].some((field) => field in changed)) {
    said.pendingUntil = momentIn(day, form.elements.pendingTime.value, readerZone());
  }

  return said;
}

/** Wires the form. */
function wireTicketForm() {
  wireRecordForm($('#form-ticket'), saveTicket, resetTicketForm);
}
