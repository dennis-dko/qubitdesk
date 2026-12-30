'use strict';

/*
 * The changes as a list, and what every screen of theirs reads besides the changes: the lists a
 * change and its work orders pick from, and the people they can name.
 */

/** What the changes' screens read besides the changes, kept until the screens are loaded again. */
const changeLists = {
  categories: [],
  impacts: [],
  priorities: [],
  states: [],
  orderStates: [],
  orderTypes: [],
  people: [],

  // How many changes are in each state: of all there are, and of those that go on the reader's own
  // and the ones with a work order they still have to do.
  counted: [],
  mine: [],
  toWorkOn: [],
};

/** What the list opens with: the changes that go on. */
const CHANGES_UNDER_WAY = 'unfinished=true';

/** Those of them the reader manages or builds. */
const MY_CHANGES = 'mine=true&unfinished=true';

/** Those of them with a work order the reader still has to do. */
const CHANGES_TO_WORK_ON = 'agent=me&unfinished=true';

/** The changes as a list; see AskedList. */
const changeList = new AskedList({
  place: 'changes',
  path: '/changes',
  opensWith: CHANGES_UNDER_WAY,
  order: 'changed',
  falls: true,
  takes: ['id', 'state', 'category', 'impact', 'priority', 'unfinished', 'mine', 'manager', 'builder', 'agent', 'q', 'sort', 'order'],
  lines: () => [...changeLines(), ...changeStateLines()],
  by: 'state',
  offers: {
    priority: () => catalogChoices(changeLists.priorities),
    category: () => catalogChoices(changeLists.categories),
    impact: () => catalogChoices(changeLists.impacts),
    manager: () => peopleToAskFor(true),
    builder: () => peopleToAskFor(true),
    agent: () => peopleToAskFor(false),
  },
  row: (change, headings) => changeRow(change, headings),
  counted: (total) => changesCounted(total),
  nothing: () => t('itsmchange.empty', 'No changes.'),
  read: () => readChangeList(),
});

/**
 * The people a field can name, as choices: those who may work on changes for a
 * manager or a builder, anybody who may see them for a work order's agent -
 * and the one named already, who may since have lost the right.
 */
function peopleChoices(working, kept, keptName) {
  const people = changeLists.people
    .filter((person) => !working || person.works)
    .map((person) => ({ value: String(person.id), label: person.name }));

  if (kept && !people.some((person) => person.value === String(kept))) {
    people.push({ value: String(kept), label: keptName || `#${kept}` });
  }

  return people;
}

/** The people the changes can be asked for by, whoever asks first. */
function peopleToAskFor(working) {
  return [{ value: 'me', label: t('ticket.me', 'me') }, ...peopleChoices(working)];
}

/** From when to when something is planned or ran, the day said once where it is the same, since when where it goes on, or a dash. */
function momentSpan(start, end) {
  if (!start) return '–';
  if (!end) return fillIn(t('workorder.since', 'since {0}'), [fmtMoment(start)]);

  const [from, to] = [start, end].map((moment) => dayAndTimeIn(moment, readerZone()).day);

  return fillIn(t('itsmchange.span', '{0} to {1}'), [fmtMoment(start), from === to ? fmtTimeOfDay(end) : fmtMoment(end)]);
}

/**
 * Fills the changes' screens for whoever may read changes: the lists a change and its work orders
 * pick from, the people they can name, the page of changes with what stands beside it, and the
 * open change, read again.
 */
async function loadChanges() {
  if (!can('changes:read')) return;

  const list = (name) => api(`/general-catalog?class=${encodeURIComponent(`ITSM::ChangeManagement::${name}`)}`);
  const [categories, impacts, priorities, states, orderStates, orderTypes, people] = await Promise.all([
    list('Category'), list('Impact'), list('Priority'), list('Change::State'), list('WorkOrder::State'),
    list('WorkOrder::Type'), api('/changes/people'),
  ]);

  Object.assign(changeLists, {
    categories: categories?.items ?? [],
    impacts: impacts?.items ?? [],
    priorities: priorities?.items ?? [],
    states: states?.items ?? [],
    orderStates: orderStates?.items ?? [],
    orderTypes: orderTypes?.items ?? [],
    people: people?.items ?? [],
  });

  redrawable('changeCriteria', () => changeList.offer());
  await readChangeList();

  if (!$('#view-change').hidden && openChangeShown) await readTheChangeAgain(openChangeShown.id);
}

/** Reads the list as it stands: the page it is on, with the lines beside it. */
function readChangeList() {
  return changeList.readPage(readChangeCounts());
}

/** Reads how many changes the lines beside the list count, and draws them. */
async function readChangeCounts() {
  const newest = beginLoad($('#change-picks'));
  const [counted, mine, toWorkOn] = await Promise.all(['', MY_CHANGES, CHANGES_TO_WORK_ON]
    .map((query) => api(`/changes/breakdown?${query}`)));
  if (!newest()) return;

  Object.assign(changeLists, {
    counted: counted?.items ?? [],
    mine: mine?.items ?? [],
    toWorkOn: toWorkOn?.items ?? [],
  });

  redrawable('changeCounts', drawChangeLines);
}

/** Whether a change is in a state nothing leads out of. */
function changeIsOver(change) {
  return Boolean(changeLists.counted.find(({ stateId }) => stateId === change.stateId)?.ends);
}

/**
 * What stands beside the list to be picked before the states, with how many changes stand in it:
 * those that go on, of those the reader's own and the ones they still have a work order to do in,
 * and every change there is.
 */
function changeLines() {
  const { counted, mine, toWorkOn } = changeLists;

  return [
    { asks: CHANGES_UNDER_WAY, name: t('itsmchange.underWay', 'Open changes'), count: countedIn(counted.filter(({ ends }) => !ends)) },
    { asks: MY_CHANGES, name: t('itsmchange.mine', 'My changes'), count: countedIn(mine) },
    { asks: CHANGES_TO_WORK_ON, name: t('itsmchange.toWorkOn', 'With a work order for me'), count: countedIn(toWorkOn) },
    { asks: '', name: t('itsmchange.all', 'All changes'), count: countedIn(counted) },
  ];
}

/**
 * The states beside the list, with how many changes are in each: those a change goes on in before
 * those that end it, and one no longer offered for as long as a change is in it.
 */
function changeStateLines() {
  return changeLists.counted
    .map(({ stateId, ends, count }) => ({ ...changeLists.states.find(({ id }) => id === stateId), id: stateId, ends, count }))
    .filter(({ valid, count }) => valid || count)
    .sort((a, b) => a.ends - b.ends || a.id - b.id)
    .map(({ id, icon, count }) => ({ asks: `state=${id}`, name: catalogEntryTitle(changeLists.states, id), icon, count }));
}

/** Draws what stands beside the list to be picked. */
function drawChangeLines() {
  const list = $('#change-picks');
  const backToTheLine = keepFocusIn(list);
  const line = ({ asks, name, icon, count }) => el('li', {}, lanePick(asks, {
    name, icon, beside: laneCount(count, changesCounted),
  }, (query) => changeList.pick(query)));

  list.replaceChildren(...changeLines().map(line),
    el('li', { class: 'lane-group', text: t('itsmchange.byState', 'By state') }), ...changeStateLines().map(line));

  changeList.mark();
  backToTheLine();
}

/** How many changes there are, in words. */
function changesCounted(total) {
  return total === 1 ? t('itsmchange.countOne', '1 change') : fillIn(t('itsmchange.count', '{0} changes'), [fmtCount(total)]);
}

/** What the list says about a change, by the name of the column; see cellsUnder. */
const CHANGE_CELLS = {
  number: ({ number }) => el('td', { class: 'text', 'data-in-file': changeName(number), text: number }),
  title: ({ id, title }) => el('td', { class: 'text' }, el('a', { class: 'link', href: `#changes/${id}`, text: title })),
  state: ({ stateId }) => el('td', { class: 'text' }, ...catalogEntryShown(changeLists.states, stateId)),
  priority: ({ priorityId }) => el('td', { class: 'text' }, ...catalogEntryShown(changeLists.priorities, priorityId)),
  plannedStart: ({ plannedStartAt }) => plannedCell(plannedStartAt),
  plannedEnd: ({ plannedEndAt }) => plannedCell(plannedEndAt),
  manager: ({ managerName, managerId }) => namedOrNobody(whoWrote(managerName, managerId)),
  builder: ({ builderName, builderId }) => namedOrNobody(whoWrote(builderName, builderId)),
  workOrders: ({ workOrders }) => el('td', { class: 'num', text: fmtCount(workOrders) }),
  requested: ({ requestedAt }) => plannedCell(requestedAt),
  changed: ({ changedAt }) => momentCell(changedAt),
  says: (change) => foldOutCell('table-change', change.id, {
    title: t('itsmchange.says', 'What it is about, and its work orders'),
    name: fillIn(t('itsmchange.saysOf', 'What {0} is about, and its work orders'), [changeCalled(change)]),
    read: async () => (await api(`/changes/${change.id}/work-orders`))?.items ?? [],
    draw: (orders) => changeSheet(change, orders),
  }),
};

/** A moment something is planned or asked for as a cell, or a dash where nobody said one. */
function plannedCell(at) {
  return at ? el('td', { 'data-in-file': momentInAFile(at), text: fmtMoment(at) }) : el('td', { class: 'nobody', text: '–' });
}

/** What stands under a change's line: what its priority goes by, what is to be changed and why, and the work orders it is carried out in. */
function changeSheet({ categoryId, impactId, description, justification }, orders) {
  return [el('dl', { class: 'record-facts' }, ...[
    recordFact(t('field.categoryId', 'Category'), ...catalogEntryShown(changeLists.categories, categoryId)),
    recordFact(t('field.impactId', 'Impact'), ...catalogEntryShown(changeLists.impacts, impactId)),
    longFact(t('field.description', 'Description'), description),
    longFact(t('field.justification', 'Justification'), justification),
    orders.length ? el('div', { class: 'long' }, el('dt', { text: t('itsmchange.workOrders', 'Work orders') }), ...orders.map(workOrderSaid)) : null,
  ].filter(Boolean))];
}

/** A work order as a line of that: the way to it, and how it stands, who carries it out and when it is planned. */
function workOrderSaid(order) {
  const said = [
    catalogEntryTitle(changeLists.orderStates, order.stateId), order.agentName,
    order.plannedStartAt && momentSpan(order.plannedStartAt, order.plannedEndAt),
  ].filter(Boolean).join(' · ');

  return el('dd', {},
    el('a', { class: 'link', href: `#${workOrderAddress(order)}`, text: workOrderCalled(order) }), ' ', el('span', { class: 'muted', text: said }));
}

/** One change as a row of the list, opened by a press anywhere on it. One that is over stands paler. */
function changeRow(change, headings) {
  const { id } = change;
  const row = el('tr', {
    class: changeIsOver(change) ? 'opens finished' : 'opens', onclick: (e) => openFromTheRow(e, () => openChange(id)),
  }, ...cellsUnder(headings, CHANGE_CELLS, change));

  row.picks = {
    id, label: changeCalled(change),
    ...can('changes:write') ? { path: `/changes/${id}`, things: THINGS.changes, changes: 'changes', copy: `changes/${id}/copy` } : {},
  };

  return row;
}

/** Forgets what the changes' screens hold, for whoever signs in next. */
function forgetTheChanges() {
  for (const list of Object.keys(changeLists)) changeLists[list] = [];
  changeList.forget();
  $('#change-picks').replaceChildren();
  forgetTheOpenChange();
  resetChangeForm();
  resetWorkOrderForm();
  for (const said of ['#change-form-title', '#workorder-form-title', '#workorder-of', '#workorder-facts']) $(said).replaceChildren();
}

/** Wires the changes' list and their screens. */
function wireChanges() {
  changeList.wire();
  wireOpenChange();
  wireChangeForm();
  wireWorkOrderForm();
}
