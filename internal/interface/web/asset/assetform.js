'use strict';

/*
 * The form an asset is added with and changed in, on a screen of its own: its name and its
 * states, what its class asks for, and beside it the classes one can be added of. What a class
 * asks for is written in attributefield.js.
 */

/** The asset the form was filled with to change it, or nobody while it adds one. */
let assetCorrected = null;

/**
 * The classes the reader may add an asset of, by their ids in the order of their names: those
 * still offered that say what one holds, and that a role of the reader's maintains.
 */
function classesToAddTo() {
  const offered = assetLists.classes.filter(({ valid, version, reach }) => valid && version > 0 && reach === 'write');

  return can('assets:write') ? catalogChoices(offered).map(({ value }) => Number(value)) : [];
}

/**
 * Shows the form for another asset, holding what the one `copied` does where it names one by its
 * id - and as it was left where one was begun. It is of the class the address asks for in
 * `query`, or else of the one that was begun, that the copied asset is of, that the list is
 * narrowed to or that comes first; what was begun or copied under another class is brought along
 * as far as both ask alike.
 */
async function beginAnAsset({ copied = '', query = '', ...how } = {}) {
  const offered = classesToAddTo();

  if (!offered.length) {
    switchView('assets', how);
    toast(t('asset.noClass', 'You may not add an asset to any class.'), 'error');

    return;
  }

  const form = $('#form-asset');
  const { data } = form.elements;
  const record = copied ? `${copied}/copy` : 'new';
  const onShow = form.dataset.writtenFor === record && beingEdited(form) ? data.classId : 0;

  const answered = await readRecord('assets', null, async () => {
    const begun = onShow || draftKept(form, record)?.values.data?.classId;
    const original = copied && !begun ? await api(`/cmdb/items/${copied}`) : null;
    const first = begun || original?.classId;
    const wanted = [
      Number(new URLSearchParams(query).get('class')),
      first,
      Number($('#form-configitem-filter').elements.class.value),
      ...offered,
    ].find((id) => offered.includes(id));

    const asked = [...new Set([first, wanted])].filter((id) => id && id !== onShow);
    const classes = await Promise.all(asked.map((id) => readClass(id, id === original?.classId ? original.version.data : {})));

    return { original, wanted, classes: asked.map((id, i) => [id, classes[i]]) };
  });
  if (!answered) return;

  const { original, wanted, classes } = answered;
  const given = giveTheFormTo(form, record);

  if (!beingEdited(form)) holdAsset(form, null, original?.version);
  if (given) restoreDraft(form);

  for (const [id, known] of classes) data.show(id, known, id === original?.classId ? original.version.data : null);

  redrawable('assetForm', drawTheAssetForm);
  switchView('assets', { screen: 'asset-form', record: `${record}?class=${wanted}`, ...how });
  form.elements.name.focus({ preventScroll: true });
}

/**
 * Shows the form holding an asset to change, as the server has it now - or as it was left, where
 * a change to it was begun. Whoever may only read the asset is led to the asset itself, and told.
 */
async function correctAsset(id, { instead = false } = {}) {
  const answered = await readRecord('assets', null, async () => {
    const item = await api(`/cmdb/items/${id}`);

    return { item, known: canChangeAsset(item) ? await readClass(item.classId, item.version.data) : null };
  });
  if (!answered) return;

  const { item, known } = answered;

  if (!known) {
    toast(t('asset.readOnly', 'You may read this asset, but not change it.'), 'error');
    await openAsset(item.id, { instead: true });

    return;
  }

  const form = $('#form-asset');
  const given = giveTheFormTo(form, item.id);

  if (!beingEdited(form)) {
    holdAsset(form, item, item.version);
    form.elements.data.show(item.classId, { ...known, keeps: true }, item.version.data);
    noteTheRecord(form);
  }
  if (given) restoreDraft(form);

  redrawable('assetForm', drawTheAssetForm);
  switchView('assets', { screen: 'asset-form', record: `${item.id}/edit`, instead });
}

/** Has the form hold an asset to change, or none, with the name and the states of a version - or with nothing filled in. */
function holdAsset(form, item, version) {
  assetCorrected = item;
  offerAssetStates(form);

  form.elements.id.value = item ? String(item.id) : '';
  form.elements.name.value = version?.name ?? '';
  form.elements.deploymentStateId.value = String(version?.deploymentStateId ?? '');
  form.elements.incidentStateId.value = String(version?.incidentStateId ?? '');
}

/** Offers the states an asset can be in - and those the asset being changed is in, offered any more or not. */
function offerAssetStates(form) {
  const { deploymentStateId, incidentStateId } = assetCorrected?.version ?? {};

  for (const [select, entries, kept] of [
    [form.elements.deploymentStateId, assetLists.deployment, deploymentStateId],
    [form.elements.incidentStateId, assetLists.incident, incidentStateId],
  ]) {
    fillSelect(select, catalogChoices(stillOffered(entries, kept)),
      { placeholder: '–', labelKey: 'label', valueKey: 'value' });
  }
}

/** Writes what stands around the fields, in the reader's words: the states to choose from, the classes, and what the form is about. */
function drawTheAssetForm() {
  const form = $('#form-asset');

  offerAssetStates(form);

  $('#asset-classes').hidden = Boolean(assetCorrected);
  $('#asset-class-list').replaceChildren(...classesToAddTo().map((id) => el('li', {}, el('button', {
    type: 'button',
    class: 'lane-pick',
    'data-class': String(id),
    onclick: () => pickAssetClass(id).catch((err) => toastFailure(err)),
  }, iconOf(assetLists.classes.find((entry) => entry.id === id).icon),
  el('span', { class: 'lane-name', text: catalogEntryTitle(assetLists.classes, id) })))));
  narrowTheClasses();

  $('#asset-form-class').hidden = !assetCorrected;
  nameTheAssetForm();
}

/** Says what the form is about: the asset it changes, by its name, or one to be added, by the class it will be of, marked beside the form. */
function nameTheAssetForm() {
  const { classId } = $('#form-asset').elements.data;
  const said = catalogEntryTitle(assetLists.classes, classId);

  $('#asset-form-title').textContent = fillIn(t('asset.formTitle', 'Asset ({0})'), [assetCorrected?.name ?? said]);
  $('#asset-form-class input').value = said;

  for (const pick of $$('#asset-class-list .lane-pick')) {
    pick.setAttribute('aria-current', String(pick.dataset.class === String(classId)));
  }
}

/** Leaves of the classes beside the form those whose names say the words typed over them. */
function narrowTheClasses() {
  const words = folded($('#form-asset-class-narrow').elements.q.value.trim());

  for (const line of $('#asset-class-list').children) line.hidden = !folded(line.textContent).includes(words);
}

/** Has the asset to be added be of another class, holding what is filled in as far as both classes ask alike. */
async function pickAssetClass(classId) {
  const form = $('#form-asset');
  const { data } = form.elements;

  if (classId === data.classId) {
    // The one on show, over any other pressed before it that is still on its way.
    giveUpTheRecord('assets');
  } else {
    const known = await readRecord('assets', null, () => readClass(classId));
    if (!known) return;

    data.show(classId, known);
    if (beingEdited(form)) data.changed();

    nameTheAssetForm();
    writeTheAddress(`assets/${form.dataset.writtenFor}?class=${classId}`, { instead: true });
  }

  // Where the classes stand over the form, they fold away from it with the button pressed.
  if (LANES_STACKED.matches) {
    $('#asset-class-card').open = false;
    $('#asset-form-title').focus();
  }
}

/** Puts the form back to holding no asset, throwing away what was begun in it. */
function resetAssetForm() {
  const form = $('#form-asset');

  form.reset();
  $('#form-asset-class-narrow').reset();
  delete form.dataset.writtenFor;
  stopRedrawing('assetForm');
  holdAsset(form, null, null);
}

/**
 * Sends the form: a new asset, or the next version of the one it holds. Either ends on the asset
 * itself, unless the reader has gone on before the answer came; see saveTicket.
 */
function saveAsset(form) {
  const { id: { value: id }, name, deploymentStateId, incidentStateId, data } = form.elements;
  const { writtenFor } = form.dataset;

  const said = {
    ...(id ? {} : { classId: data.classId }),
    name: name.value.trim(),
    deploymentStateId: Number(deploymentStateId.value),
    incidentStateId: Number(incidentStateId.value),
    ...data.written(),
  };

  mutate(
    () => api(id ? `/cmdb/items/${id}/versions` : '/cmdb/items', { method: 'POST', body: JSON.stringify(said) }),
    id ? t('msg.versionKept', 'Kept as a new version') : t('msg.assetAdded', 'Asset added'),
    async (item) => {
      const held = form.dataset.writtenFor === writtenFor;
      const waiting = held && !$('#view-asset-form').hidden;

      // One changed stays in the form until it is on screen, as a ticket corrected does.
      if (held && id) delete form.dataset.editing;
      else if (held) resetAssetForm();

      forgetDraft(form, writtenFor);

      if (waiting) await openAsset(item.id, { instead: true });
      else await loadAssetPage();
    },
  );
}

/** Wires the form's answer, the way out of it, which gives up what was begun, and the words the classes are narrowed by. */
function wireAssetForm() {
  const form = $('#form-asset');
  const narrow = $('#form-asset-class-narrow');

  wireAttributeFields();

  form.addEventListener('submit', (e) => { e.preventDefault(); saveAsset(form); });
  $('#asset-cancel').addEventListener('click', () => {
    resetAssetForm();
    goBackFromTheRecord().catch((err) => toastFailure(err));
  });
  narrow.addEventListener('submit', (e) => e.preventDefault());
  narrow.elements.q.addEventListener('input', narrowTheClasses);
}
