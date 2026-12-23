'use strict';

/*
 * The form a ticket is opened with and corrected in, on a screen of its own. One
 * form does both, told apart by the ticket it carries, as every form of the page
 * does.
 */

/** The ticket the form was filled with to correct it, or nobody while it opens one. */
let ticketCorrected = null;

/**
 * Shows the form a ticket is opened with, as it was left where one was begun,
 * and answers whether the reader may open one at all.
 */
function beginATicket(how) {
  if (!can('tickets:create')) return false;

  const form = $('#form-ticket');

  if (giveTheFormTo(form, 'new')) {
    holdNoTicket(form);
    restoreDraft(form);
  }

  switchView('tickets', { screen: 'ticket-form', record: 'new', ...how });
  form.elements.title.focus({ preventScroll: true });

  return true;
}

/**
 * Shows the form holding a ticket to correct, as the server has it now - or as
 * it was left, where a correction of it was begun.
 *
 * Only where the reader's role works in its team, and the ticket itself
 * otherwise: the server answers any change to a ticket of a team only read as
 * not found, and a form that offers what the server refuses teaches somebody the
 * screen is broken.
 */
async function correctTicket(id, { instead = false } = {}) {
  const newest = beginLoad($('#ticket-detail'));
  ticketAsked = null;
  let ticket;
  let assignees;

  try {
    ticket = await api(`/tickets/${id}`);
    if (can('tickets:write') && worksIn(ticket.queueId)) {
      assignees = (await api(`/tickets/assignees?queue=${ticket.queueId}`))?.items ?? [];
    }
  } catch (err) {
    if (newest()) await ticketNotOpened(err);

    return;
  }

  if (!newest()) return;

  if (!assignees) {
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

  offerFound('ticketContact', keptEntry(ticket?.contactId, ticket?.contactName));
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
 * with goes with the opening: a hidden control that is still required cannot be
 * submitted past and cannot be scrolled to, so it stops being required with it.
 */
function showTicketJob(form, correcting) {
  const customers = can('customers:read');

  for (const label of $$('.ticket-new-only', form)) label.hidden = correcting;
  for (const label of $$('.ticket-edit-only', form)) label.hidden = !correcting;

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
function holdNoTicket(form) {
  ticketCorrected = null;
  form.elements.id.value = '';
  setDateField(form.elements.pendingDay, '');

  fillTicketForm(form, null, []);
  showTicketJob(form, false);

  stopRedrawing('ticketFormTitle');
  swapTheLabel($('#ticket-form-title'), 'ticket.create', 'Open a ticket');
  swapTheLabel($('#ticket-submit'), 'ticket.open', 'Open the ticket');
}

/**
 * Sends the ticket form: a new ticket with the text it starts from, or the
 * correction of the one it holds. Either ends on the ticket itself, unless the
 * reader has gone on before the answer came - to another screen, or to another
 * ticket's correction, which the form then holds and keeps.
 *
 * A correction says nobody out loud, with clearOwner and clearResponsible, since
 * an id sent as nothing cannot be told apart from one not sent. A moment to wait
 * for goes only with a state that waits: the server refuses one for any other,
 * rather than quietly dropping it.
 */
function saveTicket(form) {
  const id = form.elements.id.value;
  const value = (name) => (form.elements[name].value ? Number(form.elements[name].value) : undefined);

  const writtenFor = form.dataset.writtenFor;
  const saved = async (ticket, finish) => {
    const held = form.dataset.writtenFor === writtenFor;
    const waiting = held && !$('#view-ticket-form').hidden;

    if (held) finish();
    forgetDraft(form, writtenFor);
    if (waiting) await openTicket(ticket, { instead: true });
  };

  if (!id) {
    const body = JSON.stringify({
      title: form.elements.title.value.trim(),
      queueId: value('queueId'),
      typeId: value('typeId'),
      priorityId: value('priorityId'),
      channel: form.elements.channel.value,
      customerVisible: form.elements.customerVisible.checked,
      ...form.elements.body.written(),
      minutes: Number(form.elements.minutes.value) || 0,
      ...(can('customers:read') && value('contactId') ? { contactId: value('contactId') } : {}),
      ...(value('serviceLevelId') ? { serviceLevelId: value('serviceLevelId') } : {}),
      ...ticketFieldsSent(form, false),
    });

    mutate(() => api('/tickets', { method: 'POST', body }), t('msg.ticketOpened', 'Ticket opened'),
      (opened) => saved(opened.id, resetTicketForm));

    return;
  }

  const state = cache.states.find((candidate) => candidate.id === value('stateId'));
  const waits = state && (state.type === 'pending-reminder' || state.type === 'pending-auto');
  const day = form.elements.pendingDay.value;

  const change = {
    title: form.elements.title.value.trim(),
    queueId: value('queueId'),
    typeId: value('typeId'),
    priorityId: value('priorityId'),
    stateId: value('stateId'),
    ...(value('ownerId') ? { ownerId: value('ownerId') } : { clearOwner: true }),
    ...(value('responsibleId') ? { responsibleId: value('responsibleId') } : { clearResponsible: true }),
    ...(waits && day ? { pendingUntil: momentIn(day, form.elements.pendingTime.value, readerZone()) } : {}),
    ...(can('customers:read') ? customerChange(form, ticketCorrected) : {}),
    ...(value('serviceLevelId') ? { serviceLevelId: value('serviceLevelId') } : { clearServiceLevel: true }),
    ...ticketFieldsSent(form, true),
  };

  // The ticket stays in the form, for whoever comes to correct it again - but no
  // longer as something begun, which would hold what was saved now whatever
  // becomes of the ticket until then.
  mutate(() => api(`/tickets/${id}`, { method: 'PUT', body: JSON.stringify(change) }),
    t('msg.ticketSaved', 'Ticket saved'), () => saved(id, () => { delete form.dataset.editing; }));
}

/** Wires the form's answer, and the way out of it, which gives up what was begun. */
function wireTicketForm() {
  const form = $('#form-ticket');

  form.addEventListener('submit', (e) => { e.preventDefault(); saveTicket(form); });
  $('#ticket-cancel').addEventListener('click', () => {
    resetTicketForm();
    goBackFromTheRecord().catch((err) => toastFailure(err));
  });
}

/**
 * What a correction says about who the ticket is for: only what changed, so a
 * contact newly chosen brings its organisation along - the organisation is sent
 * only when it was changed itself - and nobody said out loud.
 */
function customerChange(form, ticket) {
  const change = {};
  const contact = form.elements.contactId.value ? Number(form.elements.contactId.value) : null;
  const organisation = form.elements.organisationId.value ? Number(form.elements.organisationId.value) : null;

  if (contact !== (ticket?.contactId ?? null)) {
    if (contact) change.contactId = contact;
    else change.clearContact = true;
  }

  if (organisation !== (ticket?.organisationId ?? null)) {
    if (organisation) change.organisationId = organisation;
    else change.clearOrganisation = true;
  }

  return change;
}
