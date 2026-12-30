'use strict';

/*
 * The changes as a list, and what every screen of theirs reads besides the changes: the lists a
 * change and its work orders pick from, and the people they can name.
 */

/** What the changes' screens read besides the changes, kept until the screens are loaded again. */
const changeLists = {
  categories: [], impacts: [], priorities: [], states: [], orderStates: [], orderTypes: [], people: [],
};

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

/** From when to when something is planned or ran, the day said once where it is the same, since when where it goes on, or a dash. */
function momentSpan(start, end) {
  if (!start) return '–';
  if (!end) return fillIn(t('workorder.since', 'since {0}'), [fmtMoment(start)]);

  const [from, to] = [start, end].map((moment) => dayAndTimeIn(moment, readerZone()).day);

  return fillIn(t('itsmchange.span', '{0} to {1}'), [fmtMoment(start), from === to ? fmtTimeOfDay(end) : fmtMoment(end)]);
}

/**
 * Fills the changes' screens for whoever may read changes: the lists a change and
 * its work orders pick from, the people they can name, the page of changes,
 * and the open change, read again.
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

  fillSelect($('#form-itsmchange-filter').elements.state,
    changeLists.states.map((entry) => ({ value: String(entry.id), label: catalogValueTitle(entry.name) })),
    { placeholder: t('itsmchange.everyState', 'every state'), labelKey: 'label', valueKey: 'value' });

  await readChangeList();

  if (!$('#view-change').hidden && openChangeShown) await readTheChangeAgain(openChangeShown.id);
}

/** Reads the page of changes the filter asks for, and draws it. */
async function readChangeList() {
  const table = $('#table-itsmchange');
  const filter = $('#form-itsmchange-filter');
  const query = serverPageQuery(table);

  if (filter.elements.state.value) query.set('state', filter.elements.state.value);
  if (filter.elements.q.value.trim()) query.set('q', filter.elements.q.value.trim());

  const newest = beginLoad(table);
  const page = await api(`/changes?${query}`);
  if (!newest()) return;

  fillTable(table.tBodies[0], (page?.items ?? []).map(changeRow), 7,
    t('itsmchange.empty', 'No changes.'));
  pagedOnServer(table, page?.totalCount ?? 0);
}

/** One change as a row of the list. */
function changeRow(change) {
  return el('tr', {},
    el('td', { class: 'text', text: change.number }),
    el('td', { class: 'text' }, el('a', { class: 'link', href: `#changes/${change.id}`, text: change.title })),
    el('td', { class: 'text' }, ...catalogEntryShown(changeLists.states, change.stateId)),
    el('td', { class: 'text' }, ...catalogEntryShown(changeLists.priorities, change.priorityId)),
    el('td', { class: 'text', text: change.managerName || '–' }),
    el('td', { text: momentSpan(change.plannedStartAt, change.plannedEndAt) }),
    el('td', { class: 'num', text: String(change.workOrders) }),
  );
}

function wireChanges() {
  const filter = $('#form-itsmchange-filter');
  const reload = () => readChangeList().catch((err) => toastFailure(err));
  // From the first page, because a page of the old answer is not a page of the new one.
  const narrowed = () => {
    firstPage($('#table-itsmchange'));
    reload();
  };
  let pending;

  SERVER_PAGE_LOADERS['table-itsmchange'] = reload;

  filter.addEventListener('submit', (e) => {
    e.preventDefault();
    clearTimeout(pending);
    narrowed();
  });
  filter.elements.state.addEventListener('change', narrowed);
  filter.elements.q.addEventListener('input', () => {
    clearTimeout(pending);
    pending = setTimeout(narrowed, 250);
  });

  wireOpenChange();
  wireChangeForm();
  wireWorkOrderForm();
}
