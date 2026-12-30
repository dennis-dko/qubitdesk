'use strict';

/*
 * The change that is open: opening one and putting it away, what its screen says of it, and what
 * can be done with it there. The work orders it is carried out in stand beneath it.
 */

/** The change that is open, as the server last answered it, with its work orders in the order of its plan, or nobody. */
let openChangeShown = null;

/** A change's number, behind the installation's own word for one. */
function changeName(number) {
  return `${configValue('Change::Hook') ?? ''}${number}`;
}

/** A change where it stands alone in a sentence. */
function changeCalled({ number, title }) {
  return `${changeName(number)} – ${title}`;
}

/**
 * Shows what an address names under the changes: a change by its id, with "/edit" behind that the
 * form that corrects it and with "/copy" the form for one like it; one of its work orders by that
 * one's id behind the change's, with the same two; and as "new" the form for another change, or
 * behind a change for another of its work orders.
 */
async function showChangeAt(record, how) {
  const [, id, part, order, does] = record.match(/^(\d+)(?:\/(edit|copy|new|(\d+)(?:\/(edit|copy))?))?$/) ?? [];

  if (part === 'edit') await correctChange(id, how);
  else if (part === 'copy' || record === 'new') await beginAChange({ ...how, copied: id });
  else if (part === 'new' || does === 'copy') await beginAWorkOrder(id, { ...how, copied: order });
  else if (does === 'edit') await correctWorkOrder(id, order, how);
  else if (id) await openChange(id, { ...how, order });
  else showNothingAt('changes', how);
}

/**
 * Opens a change on its own screen: what it is and when it runs, the work orders it is carried
 * out in, and where `how` names one of those by its id, that one under the reader's eyes, and what
 * it is linked with; see readRecord and showRecord for the rest of how. Its links are asked for
 * once it is on screen, as an asset's are.
 */
async function openChange(id, how) {
  const answered = await readRecord('changes', Number(id),
    () => Promise.all([api(`/changes/${id}`), api(`/changes/${id}/work-orders`)]), how);
  if (!answered) return;

  const [change, orders] = answered;
  const before = openChangeShown?.orders;
  if (openChangeShown?.id !== change.id) forgetWhatAChangeHolds();

  openChangeShown = { ...change, orders: orders?.items ?? [] };
  drawChangeDetail(change);
  drawWorkOrders(before);

  // On the tab this change was left on.
  const view = $('#view-change');
  view.dataset.record = String(change.id);
  offerTheTabsThatHoldSomething(view);

  $('#change-detail').hidden = false;
  showRecord('changes', change.id, how);
  if (how?.order) leadToLine($('#table-workorder'), String(how.order));

  await drawLinks($('#change-links'), 'change', change.id, can('changes:write'));
}

/** Reads a change again while it is the one last asked for; see readTheTicketAgain. */
async function readTheChangeAgain(id) {
  if (recordAsked.get('changes') === id) await openChange(id, { keepPlace: true });
}

/** What the open change is, when it runs, and which state it may move on to. */
function drawChangeDetail(change) {
  const { categories, impacts, priorities, states } = itsmChangeLists;
  const span = (start, end) => (start ? momentSpan(start, end) : null);
  const effort = (count) => (count ? fillIn(t('ticket.minutes', '{0} minutes'), [count]) : null);

  $('#change-heading').textContent = changeCalled(change);
  nameTheTab();

  $('#change-facts').replaceChildren(...[
    factGroup(t('record.summary', 'Summary'), [
      recordFact(t('field.stateId', 'State'), ...catalogEntryShown(states, change.stateId)),
      recordFact(t('field.priorityId', 'Priority'), ...catalogEntryShown(priorities, change.priorityId)),
      recordFact(t('field.categoryId', 'Category'), ...catalogEntryShown(categories, change.categoryId)),
      recordFact(t('field.impactId', 'Impact'), ...catalogEntryShown(impacts, change.impactId)),
      recordFact(t('field.managerId', 'Change manager'), whoWrote(change.managerName, change.managerId) || t('ticket.nobody', 'nobody')),
      recordFact(t('field.builderId', 'Change builder'), whoWrote(change.builderName, change.builderId)),
    ]),
    factGroup(t('itsmchange.schedule', 'Schedule'), [
      recordFact(t('field.requestedAt', 'Requested for'), change.requestedAt && fmtMoment(change.requestedAt)),
      recordFact(t('itsmchange.planned', 'Planned'), span(change.plannedStartAt, change.plannedEndAt)),
      recordFact(t('workorder.ran', 'Ran'), span(change.actualStartAt, change.actualEndAt)),
      recordFact(t('itsmchange.effort', 'Planned effort'), effort(change.plannedMinutes)),
      recordFact(t('workorder.accounted', 'Accounted'), effort(change.accountedMinutes)),
    ]),
    factGroup(t('itsmchange.reasons', 'Description and justification'), [
      longFact(t('field.description', 'Description'), change.description),
      longFact(t('field.justification', 'Justification'), change.justification),
    ]),
    factGroup(t('record.createdAndChanged', 'Created and changed'), [
      recordFact(t('record.created', 'Created'), fmtMoment(change.createdAt)),
      recordFact(t('record.createdBy', 'Created by'), whoWrote(change.createdByName, change.createdBy)),
      recordFact(t('record.changed', 'Changed'), fmtMoment(change.changedAt)),
      recordFact(t('record.changedBy', 'Changed by'), whoWrote(change.changedByName, change.changedBy)),
    ]),
  ].filter(Boolean));

  offerWhereToMoveIt(change);
}

/** Offers the states the open change may move on to - none where its state ends it, or its reader may not work on changes. */
function offerWhereToMoveIt({ nextStateIds }) {
  const move = $('#form-change-move');
  const next = nextStateIds ?? [];

  fillSelect(move.elements.stateId,
    next.map((id) => ({ value: String(id), label: catalogEntryTitle(itsmChangeLists.states, id) })),
    { labelKey: 'label', valueKey: 'value' });
  move.hidden = !next.length || !can('changes:write');
}

/** Moves the open change on to the state chosen. */
function moveChangeOn(form) {
  const { id } = openChangeShown;

  return patch(`/changes/${id}`, { stateId: Number(form.elements.stateId.value) },
    t('msg.itsmChangeMoved', 'Change moved on'), async () => {
      await readTheChangeAgain(id);
      await loadItsmChangePage();
    });
}

/** Deletes the open change with its work orders and its links, once that was asked, and goes to the list it is gone from. */
async function deleteOpenChange() {
  const { id } = openChangeShown;

  const sure = await confirmDialog({
    title: t('itsmchange.deleteTitle', 'Delete the change?'),
    text: fillIn(t('itsmchange.deleteText', '{0} goes with its work orders and its links.'), [changeCalled(openChangeShown)]),
    confirmLabel: t('itsmchange.deleteConfirm', 'Delete it'),
  });
  if (!sure) return;

  await remove(`/changes/${id}`, t('msg.itsmChangeDeleted', 'Change deleted'), async () => {
    leaveTheDeleted('changes', id);
    await loadItsmChangePage();
  });
}

/** Empties what stands under a change's head, with what was asked of it and begun there: for another, and for whoever signs in next. */
function forgetWhatAChangeHolds() {
  emptyTheList($('#table-workorder'));
  $('.beside-count', $('#change-workorders')).textContent = '';
  forgetLinks($('#change-links'));
}

/** Forgets which change is open and empties its screen, with an open still on its way; see forgetTheOpenTicket. */
function forgetTheOpenChange() {
  openChangeShown = null;
  giveUpTheRecord('changes');

  $('#change-detail').hidden = true;
  delete $('#view-change').dataset.record;
  for (const part of ['heading', 'facts']) $(`#change-${part}`).replaceChildren();
  $('#form-change-move').elements.stateId.replaceChildren();

  forgetWhatAChangeHolds();
}

/** Wires what can be done with the open change. */
function wireOpenChange() {
  $('#change-edit').addEventListener('click', () => correctChange(openChangeShown.id));
  $('#change-copy').addEventListener('click', () => beginAChange({ copied: openChangeShown.id }));
  $('#change-new-workorder').addEventListener('click', () => beginAWorkOrder(openChangeShown.id));
  $('#change-link').addEventListener('click', () => {
    openTheTabOf($('#change-links'));
    $('#form-change-link').elements.object.focus();
  });
  $('#change-delete').addEventListener('click', deleteOpenChange);
  $('#form-change-move').addEventListener('submit', (e) => { e.preventDefault(); moveChangeOn(e.target); });
  wireLinkForm($('#change-links'));
}
