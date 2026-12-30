'use strict';

/*
 * The form a work order of a change is made with and corrected in, on a screen of its own: its
 * plan for whoever works on changes, and the report on it for its agent as well.
 */

/** The work order the form was filled with to correct it, or nobody while it makes one. */
let workOrderCorrected = null;

/** The change that the work order in the form is, or will be, a part of. */
let changeToCarryOut = null;

/** What is chosen of a work order, by the field it is chosen in: what is still offered, and what the one being corrected has already. */
const WORK_ORDER_CHOICES = {
  workOrderTypeId: (order) => catalogChoices(stillOffered(itsmChangeLists.orderTypes, order?.workOrderTypeId)),
  agentId: (order) => peopleChoices(false, order?.agentId, order?.agentName),
  stateId: (order) => (order ? [order.stateId, ...(order.nextStateIds ?? [])] : [])
    .map((id) => ({ value: String(id), label: catalogEntryTitle(itsmChangeLists.orderStates, id) })),
};

/** Reads a change with its work orders for the form of one of them, or answers nothing where it did not open. */
async function readTheChangeToCarryOut(changeId) {
  const answered = await readRecord('changes', null,
    () => Promise.all([api(`/changes/${changeId}`), api(`/changes/${changeId}/work-orders`)]));

  return answered && { change: answered[0], orders: answered[1]?.items ?? [] };
}

/** Leads to the change instead of to the form of one of its work orders, and says why. */
async function showTheChangeInstead(changeId, order, why) {
  await openChange(changeId, { instead: true, order });
  toast(why, 'error');
}

/**
 * Shows the form for another work order of a change, as it was left where one was begun, and for
 * one like the one `copied` where it names one by its id: what that one is and how it is done,
 * for no moment yet. One that was begun outlasts the work order it is like.
 */
async function beginAWorkOrder(changeId, { copied = '', ...how } = {}) {
  if (!can('changes:write')) {
    await showTheChangeInstead(changeId, copied, t('itsmchange.readOnly', 'You may read the changes, but not change them.'));

    return;
  }

  const read = await readTheChangeToCarryOut(changeId);
  if (!read) return;

  const form = $('#form-workorder');
  const record = copied ? `${changeId}/${copied}/copy` : `${changeId}/new`;
  const like = read.orders.find(({ id }) => id === Number(copied));

  if (copied && !like && !(form.dataset.writtenFor === record && beingEdited(form)) && !draftKept(form, record)) {
    await showTheChangeInstead(changeId, copied, t('address.nothing', 'There is nothing at this address.'));

    return;
  }

  showTheWorkOrderForm(read.change, record, null, like && {
    title: fillIn(t('record.copyOf', 'Copy of {0}'), [like.title]),
    instruction: like.instruction,
    workOrderTypeId: like.workOrderTypeId,
    agentId: like.agentId,
    plannedMinutes: like.plannedMinutes,
  });
  switchView('changes', { screen: 'workorder-form', record, ...how });
  form.elements.title.focus({ preventScroll: true });
}

/**
 * Shows the form holding a work order to correct, as the server has it now - or as it was left,
 * where a correction of it was begun. Its agent alone is shown the plan rather than asked for it,
 * and whoever may only read the changes is led to this one, and told.
 */
async function correctWorkOrder(changeId, id, { instead = false } = {}) {
  const read = await readTheChangeToCarryOut(changeId);
  if (!read) return;

  const order = read.orders.find((each) => each.id === Number(id));

  if (!order || !mayReportOn(order)) {
    await showTheChangeInstead(changeId, id, order
      ? t('itsmchange.readOnly', 'You may read the changes, but not change them.')
      : t('address.nothing', 'There is nothing at this address.'));

    return;
  }

  showTheWorkOrderForm(read.change, `${changeId}/${order.id}`, order);
  switchView('changes', { screen: 'workorder-form', record: `${changeId}/${order.id}/edit`, instead });
}

/** Gives the form to a work order of a change, holding what was begun of it, or else the one to correct or what is `said` of another. */
function showTheWorkOrderForm(change, record, corrected, said) {
  const form = $('#form-workorder');
  const given = giveTheFormTo(form, record);

  changeToCarryOut = change;

  if (!beingEdited(form)) {
    holdWorkOrder(form, corrected, said);
    if (corrected) noteTheRecord(form);
  }
  if (given) restoreDraft(form);

  redrawable('workOrderForm', drawTheWorkOrderForm);
}

/** Has the form hold a work order to correct, or another one, with what is `said` of it. */
function holdWorkOrder(form, corrected, said = corrected ?? {}) {
  const { id, workOrderTypeId, agentId, stateId, plannedMinutes, minutes } = form.elements;

  workOrderCorrected = corrected;
  offerWorkOrderChoices(form);

  id.value = corrected ? String(corrected.id) : '';
  for (const name of ['title', 'instruction', 'report']) form.elements[name].value = said[name] ?? '';
  for (const field of [workOrderTypeId, agentId, stateId]) field.value = String(said[field.name] ?? '');
  for (const name of ['plannedStart', 'plannedEnd', 'actualStart', 'actualEnd']) holdMoment(form, name, said[`${name}At`]);
  plannedMinutes.value = String(said.plannedMinutes || '');
  minutes.value = '';
}

/** Offers what is chosen of a work order: nobody for its agent, and the plain type where it has none, or one that is no longer offered. */
function offerWorkOrderChoices(form) {
  const { workOrderTypeId } = form.elements;
  const typed = Boolean(workOrderTypeId.value);

  for (const [name, offered] of Object.entries(WORK_ORDER_CHOICES)) {
    fillSelect(form.elements[name], offered(workOrderCorrected), {
      placeholder: name === 'agentId' ? t('ticket.nobody', 'nobody') : undefined, labelKey: 'label', valueKey: 'value',
    });
  }

  if (!typed) workOrderTypeId.value = String(itsmChangeLists.orderTypes.find(({ name }) => name === 'workorder')?.id ?? '');
}

/** Writes what the form is about and what it asks its reader for, in their words. */
function drawTheWorkOrderForm() {
  const form = $('#form-workorder');
  const plans = can('changes:write');
  const order = workOrderCorrected;
  const plan = order && !plans && factGroup(t('workorder.plan', 'Plan'), [
    recordFact(t('field.workOrderTypeId', 'Work order type'), ...catalogEntryShown(itsmChangeLists.orderTypes, order.workOrderTypeId)),
    recordFact(t('itsmchange.planned', 'Planned'), order.plannedStartAt && momentSpan(order.plannedStartAt, order.plannedEndAt)),
    recordFact(t('itsmchange.effort', 'Planned effort'), order.plannedMinutes ? fillIn(t('ticket.minutes', '{0} minutes'), [order.plannedMinutes]) : null),
    longFact(t('field.instruction', 'Instruction'), order.instruction),
  ]);

  offerWorkOrderChoices(form);
  askForWhatBelongsTogether(form);

  $('#workorder-form-title').textContent = order
    ? fillIn(t('workorder.formTitle', 'Work order ({0})'), [workOrderCalled(order)])
    : t('workorder.create', 'Add a work order');
  $('#workorder-of').replaceChildren(
    el('a', { class: 'link', href: `#changes/${changeToCarryOut.id}`, text: changeCalled(changeToCarryOut) }));
  $('#workorder-facts').replaceChildren(...plan ? [plan] : []);

  for (const [part, asked] of [['plan', plans], ['report', Boolean(order)]]) {
    $(`#workorder-${part}`).disabled = !asked;
    $(`#workorder-${part}`).hidden = !asked;
  }

  $('#workorder-accounted').textContent = fillIn(
    t('workorder.accountHint', 'What is entered here is added to the {0} minutes accounted so far.'), [order?.accountedMinutes ?? 0]);
}

/** Asks for both ends of the plan as soon as one is given, and for the start of work that has ended: the server takes neither end alone. */
function askForWhatBelongsTogether(form) {
  const given = (name) => Boolean(form.elements[`${name}Day`].value || form.elements[`${name}Time`].value);
  const planned = given('plannedStart') || given('plannedEnd');

  for (const name of ['plannedStart', 'plannedEnd']) needDateField(form.elements[`${name}Day`], planned);
  needDateField(form.elements.actualStartDay, given('actualEnd'));
}

/** Puts the form back to making a work order, throwing away what was begun in it. */
function resetWorkOrderForm() {
  const form = $('#form-workorder');

  form.reset();
  delete form.dataset.writtenFor;
  stopRedrawing('workOrderForm');
  changeToCarryOut = null;
  holdWorkOrder(form, null);
}

/**
 * Sends the form: a work order of its change, or what was changed of the one it holds. Without a
 * version, because the plan and the report on it are written by two people. Either ends at the
 * work order under its change, unless the reader has gone on before the answer came.
 */
function saveWorkOrder(form) {
  const { id: { value: id } } = form.elements;
  const { writtenFor } = form.dataset;
  const [changeId] = writtenFor.split('/');

  mutate(
    () => api(id ? `/work-orders/${id}` : `/changes/${changeId}/work-orders`,
      { method: id ? 'PUT' : 'POST', body: JSON.stringify(whatTheWorkOrderFormSays(form)) }),
    id ? t('msg.workOrderSaved', 'Work order saved') : t('msg.workOrderAdded', 'Work order added'),
    async (order) => {
      // Accounted by now: sent again from a form that is still on screen, they would count twice.
      if (form.dataset.writtenFor === writtenFor) form.elements.minutes.value = '';
      if (letGoOfTheForm(form, writtenFor, id ? null : resetWorkOrderForm)) {
        await openChange(order.changeId, { instead: true, order: order.id });
      }

      await loadItsmChangePage();
    },
  );
}

/** What the form says of a work order: everything of another one, and of one it corrects what was changed. */
function whatTheWorkOrderFormSays(form) {
  const correcting = Boolean(form.elements.id.value);
  const changed = changedIn(form);
  const said = {};

  for (const name of ['title', 'instruction', 'report']) {
    if (changed[name] || (correcting && name in changed)) said[name] = changed[name];
  }

  for (const name of ['workOrderTypeId', 'agentId', 'stateId']) if (changed[name]) said[name] = Number(changed[name]);
  if (correcting && changed.agentId === '') said.clearAgent = true;

  for (const name of ['plannedMinutes', 'minutes']) if (name in changed) said[name] = Number(changed[name]);

  return Object.assign(said, whenItIs(form, changed, 'planned', correcting), whenItIs(form, changed, 'actual', correcting));
}

/** What the form says of when a work order is `planned` or was `actual`ly carried out: the ends that were changed, and those that were taken away. */
function whenItIs(form, changed, when, correcting) {
  const [start, end] = [`${when}Start`, `${when}End`].map((name) => ({
    says: momentSaid(form, name), changed: `${name}Day` in changed || `${name}Time` in changed,
  }));
  const said = {};

  if (start.says && start.changed) said[`${when}StartAt`] = start.says;
  if (end.says && end.changed) said[`${when}EndAt`] = end.says;
  if (!correcting) return said;

  if (!start.says && !end.says && (start.changed || end.changed)) said[when === 'planned' ? 'clearPlanned' : 'clearActual'] = true;
  else if (when === 'actual' && !end.says && end.changed) said.clearActualEnd = true;

  return said;
}

/** Wires the form. */
function wireWorkOrderForm() {
  const form = $('#form-workorder');

  wireRecordForm(form, saveWorkOrder, resetWorkOrderForm);
  for (const type of ['input', 'change']) form.addEventListener(type, () => askForWhatBelongsTogether(form));
}
