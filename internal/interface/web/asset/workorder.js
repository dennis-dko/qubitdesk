'use strict';

/*
 * The work orders the open change is carried out in: the lines of its plan, what folds out under
 * one, and what can be done with it there.
 */

/** A work order where it stands alone in a sentence, by its place in the plan and its title. */
function workOrderCalled({ number, title }) {
  return `${number} – ${title}`;
}

/** The address of a work order under its change, by its id: its number moves with the plan. */
function workOrderAddress({ id, changeId }) {
  return `changes/${changeId}/${id}`;
}

/** Whether the reader may report on a work order: on any with the right to work on changes, and without it on one given to them. */
function mayReportOn({ agentId }) {
  return can('changes:write') || Boolean(agentId && agentId === me.user?.id);
}

/** What the table says of a work order, by the names its headings carry. */
const WORK_ORDER_CELLS = {
  number: ({ number }) => el('td', { class: 'num', text: fmtCount(number) }),
  title: (order) => el('td', { class: 'text', 'data-in-file': `${order.title} (${catalogEntryTitle(itsmChangeLists.orderTypes, order.workOrderTypeId)})` },
    el('a', { class: 'link', href: `#${workOrderAddress(order)}`, text: order.title }),
    el('span', { class: 'muted under' }, ...catalogEntryShown(itsmChangeLists.orderTypes, order.workOrderTypeId))),
  state: ({ stateId }) => el('td', { class: 'text' }, ...catalogEntryShown(itsmChangeLists.orderStates, stateId)),
  agent: ({ agentName }) => namedOrNobody(agentName),
  planned: ({ plannedStartAt, plannedEndAt }) => spanCell(plannedStartAt, plannedEndAt),
  ran: ({ actualStartAt, actualEndAt }) => spanCell(actualStartAt, actualEndAt),
  accounted: ({ accountedMinutes, plannedMinutes }) => el('td', { class: accountedMinutes || plannedMinutes ? 'num' : 'num nobody', text: effortSaid(accountedMinutes, plannedMinutes) }),
  says: (order) => foldOutCell('table-workorder', order.id, {
    title: t('workorder.says', 'What is to be done and what was done'),
    name: fillIn(t('workorder.saysOf', 'Work order {0} in full'), [workOrderCalled(order)]),
    read: async () => order,
    draw: workOrderSheet,
  }, ...workOrderActions(order)),
};

/** From when to when as a cell, or a dash. */
function spanCell(start, end) {
  return el('td', { class: start ? '' : 'nobody', text: momentSpan(start, end) });
}

/** How long a work order took so far, of how long it was planned to where that was said. */
function effortSaid(accounted, planned) {
  if (planned) return fillIn(t('workorder.ofPlanned', '{0} of {1} min'), [accounted, planned]);

  return accounted ? `${fmtCount(accounted)} ${t('unit.minutes', 'min')}` : '–';
}

/**
 * Draws the open change's work orders, in the order of its plan. What is folded out under one
 * stays as it stands, with what is being chosen there, while the work order says what it said
 * `before`, and is laid anew once it says something else.
 */
function drawWorkOrders(before = []) {
  const { orders } = openChangeShown;
  const table = $('#table-workorder');
  const headings = cellsOf(table.tHead.rows[0]);
  const out = outUnder('table-workorder');
  const stood = new Map(before.map((order) => [order.id, JSON.stringify(order)]));
  const anew = orders.filter((order) => out.get(String(order.id)) && stood.get(order.id) !== JSON.stringify(order));
  const held = anew.find(({ id }) => out.get(String(id)).contains(document.activeElement));

  for (const { id } of anew) foldAway('table-workorder', String(id));

  fillTable(table.tBodies[0], orders.map((order) => workOrderRow(order, headings)), headings.length,
    t('workorder.empty', 'No work orders yet.'));

  for (const order of anew) layUnder('table-workorder', String(order.id), () => workOrderSheet(order));
  if (held) arrowOf(lineCalled(table, String(held.id))).focus({ preventScroll: true });

  $('.beside-count', $('#change-workorders')).textContent = `(${fmtCount(orders.length)})`;
}

/** One work order as a line of its change's plan. */
function workOrderRow(order, headings) {
  const row = el('tr', {}, ...cellsUnder(headings, WORK_ORDER_CELLS, order));

  row.picks = {
    id: order.id,
    label: workOrderCalled(order),
    copy: can('changes:write') ? `${workOrderAddress(order)}/copy` : undefined,
  };

  return row;
}

/** What the reader can do with a work order from its line: whoever works on changes everything, and its agent report on it. */
function workOrderActions(order) {
  const correct = (word) => el('button', {
    class: 'link', 'data-action': 'edit', text: word, onclick: () => correctWorkOrder(order.changeId, order.id),
  });

  if (!can('changes:write')) return mayReportOn(order) ? [correct(t('workorder.reportOn', 'report'))] : [];

  return [
    correct(t('action.edit', 'edit')),
    copyButton(`${workOrderAddress(order)}/copy`),
    deleteButton({
      label: workOrderCalled(order),
      path: `/work-orders/${order.id}`,
      things: THINGS.workOrders,
      ask: () => deleteWorkOrder(order),
      after: () => readAfterAWorkOrder(order),
    }),
  ];
}

/** What stands under a work order's line: what is to be done and what was done, who wrote it down and when, and what moves it on. */
function workOrderSheet(order) {
  const words = [
    longFact(t('field.instruction', 'Instruction'), order.instruction),
    longFact(t('field.report', 'Report'), order.report),
  ].filter(Boolean);

  return [
    words.length ? null
      : el('p', { class: 'muted', text: t('workorder.wordless', 'Neither what is to be done nor what was done is written down.') }),
    el('dl', { class: 'record-facts' },
      ...words,
      recordFact(t('record.created', 'Created'), fmtMoment(order.createdAt)),
      recordFact(t('record.createdBy', 'Created by'), whoWrote(order.createdByName, order.createdBy)),
      recordFact(t('record.changed', 'Changed'), fmtMoment(order.changedAt)),
      recordFact(t('record.changedBy', 'Changed by'), whoWrote(order.changedByName, order.changedBy))),
    whereToMoveItOn(order),
  ].filter(Boolean);
}

/** The states a work order may move on to and what moves it, or nothing where it may go nowhere or its reader may not report on it. */
function whereToMoveItOn(order) {
  const next = order.nextStateIds ?? [];
  if (!next.length || !mayReportOn(order)) return null;

  // The one that is there where this is drawn again in another language, with what was chosen in it.
  const states = $(`#table-workorder-${order.id} .record-move select`) ?? el('select');

  fillSelect(states, next.map((id) => ({ value: String(id), label: catalogEntryTitle(itsmChangeLists.orderStates, id) })),
    { labelKey: 'label', valueKey: 'value' });

  return el('div', { class: 'record-move' }, el('div', { class: 'row' },
    el('label', { text: t('itsmchange.moveTo', 'Move it on to') }, states),
    el('button', {
      type: 'button',
      class: 'secondary',
      text: t('itsmchange.move', 'Move it on'),
      onclick: () => patch(`/work-orders/${order.id}`, { stateId: Number(states.value) },
        t('msg.workOrderMoved', 'Work order moved on'), () => readAfterAWorkOrder(order)),
    })));
}

/** Deletes a work order, once asked. */
async function deleteWorkOrder(order) {
  const sure = await confirmDialog({
    title: t('workorder.deleteTitle', 'Delete the work order?'),
    text: fillIn(t('workorder.deleteText', '{0} goes, with its report and the time accounted on it.'), [workOrderCalled(order)]),
    confirmLabel: t('workorder.deleteConfirm', 'Delete it'),
  });

  if (sure) await remove(`/work-orders/${order.id}`, t('msg.workOrderDeleted', 'Work order deleted'), () => readAfterAWorkOrder(order));
}

/** Reads the change of a work order again, whose plan and times go by its work orders, and the list that says them. */
async function readAfterAWorkOrder({ changeId }) {
  await readTheChangeAgain(changeId);
  await loadItsmChangePage();
}
