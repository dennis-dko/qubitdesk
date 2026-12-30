'use strict';

/*
 * The form a change is made with and corrected in, on a screen of its own, and one like another,
 * which takes over that one's work orders as well where somebody wants them.
 */

/** The change the form was filled with to correct it, or nobody while it makes one. */
let changeCorrected = null;

/** What there is to take over from the change another is like: how many work orders, and whether the first is planned, so that all of them can be moved with it. */
let ordersToTakeOver = { count: 0, planned: false };

/** What a correction can say of a change by naming something of it, and how it says that it is taken away. */
const NAMED_BY_A_CHANGE = {
  categoryId: null,
  impactId: null,
  priorityId: 'clearPriority',
  managerId: 'clearManager',
  builderId: 'clearBuilder',
};

/** What is chosen of a change, by the field it is chosen in: what is still offered, and what the change being corrected has already. */
const CHANGE_CHOICES = {
  categoryId: (change) => catalogChoices(stillOffered(itsmChangeLists.categories, change?.categoryId)),
  impactId: (change) => catalogChoices(stillOffered(itsmChangeLists.impacts, change?.impactId)),
  priorityId: (change) => catalogChoices(stillOffered(itsmChangeLists.priorities, change?.priorityId)),
  managerId: (change) => peopleChoices(true, change?.managerId, change?.managerName),
  builderId: (change) => peopleChoices(true, change?.builderId, change?.builderName),
};

/**
 * Shows the form for another change, as it was left where one was begun, and for one like the one
 * `copied` where it names one by its id. Whoever may only read the changes is led to their list,
 * and told.
 */
async function beginAChange({ copied = '', ...how } = {}) {
  if (!can('changes:write')) {
    switchView('changes', how);
    toast(t('itsmchange.readOnly', 'You may read the changes, but not change them.'), 'error');

    return;
  }

  const form = $('#form-change');
  const record = copied ? `${copied}/copy` : 'new';
  const begun = (form.dataset.writtenFor === record && beingEdited(form)) || draftKept(form, record);

  const said = await readRecord('changes', null, async () => (copied ? whatAnotherChangeSays(copied, begun) : { orders: [] }));
  if (!said) return;

  const given = giveTheFormTo(form, record);

  if (!beingEdited(form)) holdChange(form, null, said);
  ordersToTakeOver = { count: said.orders.length, planned: Boolean(said.orders[0]?.plannedStartAt) };
  if (given) restoreDraft(form);

  redrawable('changeForm', drawTheChangeForm);
  switchView('changes', { screen: 'change-form', record, ...how });
  form.elements.title.focus({ preventScroll: true });
}

/**
 * What a change like another starts with: what that one says, under a title of its own and for no
 * moment yet, and the work orders it could take over. One that was `begun` outlasts the change it
 * is like, without its work orders.
 */
async function whatAnotherChangeSays(id, begun) {
  try {
    const [change, orders] = await Promise.all([api(`/changes/${id}`), api(`/changes/${id}/work-orders`)]);

    return {
      ...change, title: fillIn(t('record.copyOf', 'Copy of {0}'), [change.title]), requestedAt: null, orders: orders?.items ?? [],
    };
  } catch (err) {
    if (begun && err.status === 404) return { orders: [] };

    throw err;
  }
}

/**
 * Shows the form holding a change to correct, as the server has it now - or as it was left, where
 * a correction of it was begun. Whoever may only read the changes is led to this one, and told.
 */
async function correctChange(id, { instead = false } = {}) {
  const change = await readRecord('changes', null, () => api(`/changes/${id}`));
  if (!change) return;

  if (!can('changes:write')) {
    toast(t('itsmchange.readOnly', 'You may read the changes, but not change them.'), 'error');
    await openChange(change.id, { instead: true });

    return;
  }

  const form = $('#form-change');
  const given = giveTheFormTo(form, change.id);

  if (!beingEdited(form)) {
    holdChange(form, change);
    noteTheRecord(form);
    // Once the record is noted, so that a draft always says which version it was begun on.
    form.elements.version.value = change.version;
  }
  ordersToTakeOver = { count: 0, planned: false };
  if (given) restoreDraft(form);

  redrawable('changeForm', drawTheChangeForm);
  switchView('changes', { screen: 'change-form', record: `${change.id}/edit`, instead });
}

/**
 * Has the form hold a change to correct, or another one, with what is `said` of it - and else with
 * what a new one starts as: ranked in the middle of the scale, and by the matrix.
 */
function holdChange(form, corrected, said = corrected ?? {}) {
  const { id, version, withOrders } = form.elements;

  changeCorrected = corrected;
  offerChangeChoices(form);

  id.value = corrected ? String(corrected.id) : '';
  version.value = '';
  for (const name of ['title', 'description', 'justification']) form.elements[name].value = said[name] ?? '';
  for (const name of Object.keys(NAMED_BY_A_CHANGE)) form.elements[name].value = String(said[name] ?? '');

  // The middle of the scale, also in place of a rank that is no longer offered.
  for (const [name, scale] of [['categoryId', itsmChangeLists.categories], ['impactId', itsmChangeLists.impacts]]) {
    if (!form.elements[name].value) form.elements[name].value = String(scale.find((entry) => entry.name === '3-normal')?.id ?? '');
  }

  holdMoment(form, 'requested', said.requestedAt);

  withOrders.checked = true;
  holdMoment(form, 'plan');
}

/** Offers what is chosen of a change: a priority by the matrix, and nobody for a manager or a builder. */
function offerChangeChoices(form) {
  const none = {
    priorityId: t('itsmchange.byMatrix', 'from category and impact'),
    managerId: t('ticket.nobody', 'nobody'),
    builderId: t('ticket.nobody', 'nobody'),
  };

  for (const [name, offered] of Object.entries(CHANGE_CHOICES)) {
    fillSelect(form.elements[name], offered(changeCorrected), { placeholder: none[name], labelKey: 'label', valueKey: 'value' });
  }
}

/** Writes what the form is about, and what it offers, in the reader's words. */
function drawTheChangeForm() {
  const form = $('#form-change');

  offerChangeChoices(form);
  offerItsWorkOrders(form);

  $('#change-form-title').textContent = changeCorrected
    ? fillIn(t('itsmchange.formTitle', 'Change ({0})'), [changeCalled(changeCorrected)])
    : t('itsmchange.create', 'Add a change');
}

/** Offers to take over the work orders of the change this one is like, and once they are to be, when their plan starts, where they have one. */
function offerItsWorkOrders(form) {
  const { count, planned } = ordersToTakeOver;

  $('#change-orders').hidden = !count;
  $('#change-orders-said').textContent = fillIn(t('itsmchange.withOrders', 'Take the work orders over ({0})'), [count]);
  $('#change-plan').hidden = !planned || !form.elements.withOrders.checked;
}

/** Puts the form back to making a change, throwing away what was begun in it. */
function resetChangeForm() {
  const form = $('#form-change');

  form.reset();
  delete form.dataset.writtenFor;
  stopRedrawing('changeForm');
  ordersToTakeOver = { count: 0, planned: false };
  holdChange(form, null);
}

/**
 * Sends the form: a change, or what was changed of the one it holds, which says the version it was
 * read with and is asked about where that is no longer the one there is. Either ends on the change
 * itself, unless the reader has gone on before the answer came; see letGoOfTheForm.
 */
function saveChange(form) {
  const { id: { value: id } } = form.elements;
  const { writtenFor } = form.dataset;

  const send = (what) => api(id ? `/changes/${id}` : '/changes', { method: id ? 'PUT' : 'POST', body: JSON.stringify(what) });

  mutate(
    () => sendOpened(send, whatTheChangeFormSays(form), 'version'),
    id ? t('msg.itsmChangeSaved', 'Change saved') : t('msg.itsmChangeAdded', 'Change added'),
    async (change) => {
      if (letGoOfTheForm(form, writtenFor, id ? null : resetChangeForm)) await openChange(change.id, { instead: true });

      await loadItsmChangePage();
    },
  );
}

/** What the form says of a change: everything of another one, and of one it corrects what was changed. */
function whatTheChangeFormSays(form) {
  const correcting = Boolean(form.elements.id.value);
  const changed = changedIn(form);
  const said = {};

  for (const name of ['title', 'description', 'justification', 'version']) {
    if (changed[name] || (correcting && name in changed)) said[name] = changed[name];
  }

  for (const [name, none] of Object.entries(NAMED_BY_A_CHANGE)) {
    if (changed[name]) said[name] = Number(changed[name]);
    else if (correcting && none && name in changed) said[none] = true;
  }

  if ('requestedDay' in changed || 'requestedTime' in changed) {
    const requestedAt = momentSaid(form, 'requested');

    if (requestedAt) said.requestedAt = requestedAt;
    else if (correcting) said.clearRequestedAt = true;
  }

  return Object.assign(said, whatIsTakenOver(form));
}

/** What a change like another says of that one's work orders: that it takes them over, and when their plan starts. */
function whatIsTakenOver(form) {
  const [, copied] = form.dataset.writtenFor?.match(/^(\d+)\/copy$/) ?? [];
  if (!copied || !ordersToTakeOver.count || !form.elements.withOrders.checked) return {};

  const plannedStartAt = ordersToTakeOver.planned && momentSaid(form, 'plan');

  return { workOrdersOf: Number(copied), ...plannedStartAt ? { plannedStartAt } : {} };
}

/** Wires the form. */
function wireChangeForm() {
  const form = $('#form-change');
  const { categoryId, impactId, priorityId, withOrders } = form.elements;

  wireRecordForm(form, saveChange, resetChangeForm);
  // Without them there is no plan to start, and what is no longer shown may hold back no form.
  withOrders.addEventListener('change', () => {
    if (!withOrders.checked) holdMoment(form, 'plan');
    offerItsWorkOrders(form);
  });

  // Ranked anew by the server as soon as either says something else, so the form says that too -
  // until somebody chooses a priority after it. A draft put back has what was chosen in it.
  for (const scale of [categoryId, impactId]) {
    scale.addEventListener('change', (e) => { if (e.isTrusted) priorityId.value = ''; });
  }
}
