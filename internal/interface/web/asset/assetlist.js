'use strict';

/*
 * The assets as a list, and what every screen of theirs reads besides the assets: their classes,
 * the states one can be in, the lists a class picks from and what each class asks for.
 */

/** What the assets' screens read besides the assets, kept until the screens are loaded again. */
const assetLists = {
  classes: [],
  deployment: [],
  incident: [],
  catalogs: new Map(),
  definitions: new Map(),
};

/**
 * Fills the assets' screens for whoever may read them: the classes to narrow the list by, the
 * page of assets, and the asset that is open, read again.
 */
async function loadAssets() {
  if (!can('assets:read')) return;

  const [classes, deployment, incident] = await Promise.all([
    api('/cmdb/classes'),
    api('/general-catalog?class=ITSM::ConfigItem::DeploymentState'),
    api('/general-catalog?class=ITSM::Core::IncidentState'),
  ]);

  assetLists.classes = classes?.items ?? [];
  assetLists.deployment = deployment?.items ?? [];
  assetLists.incident = incident?.items ?? [];
  assetLists.catalogs.clear();
  assetLists.definitions.clear();

  $('#asset-number-heading').firstChild.data = configValue('Asset::Hook') || t('asset.number', 'Number');
  fillSelect($('#form-configitem-filter').elements.class, catalogChoices(assetLists.classes),
    { placeholder: t('asset.everyClass', 'every class'), labelKey: 'label', valueKey: 'value' });

  await loadAssetPage();

  if (!$('#view-asset').hidden && openAssetShown) await readTheAssetAgain(openAssetShown.item.id);
}

/** Reads the page of assets the filter asks for, and draws it. */
async function loadAssetPage() {
  const table = $('#table-configitem');
  const filter = $('#form-configitem-filter');
  const query = serverPageQuery(table);

  if (filter.elements.class.value) query.set('class', filter.elements.class.value);
  if (filter.elements.q.value.trim()) query.set('q', filter.elements.q.value.trim());

  const newest = beginLoad(table);
  const page = await api(`/cmdb/items?${query}`);
  if (!newest()) return;

  fillTable(table.tBodies[0], (page?.items ?? []).map(assetRow), 7, t('asset.empty', 'No assets.'));
  pagedOnServer(table, page?.totalCount ?? 0);
}

/** One asset as a row of the list, which opens it wherever it is pressed. */
function assetRow(item) {
  const changed = item.changedByName
    ? fillIn(t('asset.changedBy', '{0}, by {1}'), [fmtMoment(item.changedAt), item.changedByName])
    : fmtMoment(item.changedAt);

  return el('tr', { class: 'opens', onclick: (e) => openFromTheRow(e, () => openAsset(item.id)) },
    el('td', { class: 'text' }, el('a', { class: 'link', href: `#assets/${item.id}`, text: item.number })),
    el('td', { class: 'text', text: item.name }),
    el('td', { class: 'text' }, ...catalogEntryShown(assetLists.classes, item.classId)),
    el('td', { class: 'text' }, ...catalogEntryShown(assetLists.deployment, item.deploymentStateId)),
    el('td', { class: 'text' }, ...catalogEntryShown(assetLists.incident, item.incidentStateId)),
    el('td', { class: 'num', text: String(item.versionCount) }),
    el('td', { text: changed }),
  );
}

/** What a class has asked for in each of its versions, the newest first: as it was last read, or `anew`. */
async function classDefinitions(classId, { anew = false } = {}) {
  if (anew || !assetLists.definitions.has(classId)) {
    assetLists.definitions.set(classId, (await api(`/cmdb/classes/${classId}/definitions`))?.items ?? []);
  }

  return assetLists.definitions.get(classId);
}

/** The values of a list of the general catalog, as they were last read. */
async function catalogList(catalogClass) {
  if (!assetLists.catalogs.has(catalogClass)) {
    const values = (await api(`/general-catalog?class=${encodeURIComponent(catalogClass)}`))?.items ?? [];
    assetLists.catalogs.set(catalogClass, values);
  }

  return assetLists.catalogs.get(catalogClass);
}

/** Forgets what the assets' screens hold, for whoever signs in next. */
function forgetTheAssets() {
  assetLists.classes = [];
  assetLists.deployment = [];
  assetLists.incident = [];
  assetLists.catalogs.clear();
  assetLists.definitions.clear();
  $('#form-configitem-filter').reset();
  forgetTheOpenAsset();
  resetAssetForm();
  $('#asset-form-title').textContent = '';
  $('#asset-class-list').replaceChildren();
}

/** Wires the assets' list and their screens. */
function wireAssets() {
  const filter = $('#form-configitem-filter');
  const reload = () => loadAssetPage().catch((err) => toastFailure(err));
  // From the first page, because a page of the old answer is not a page of the new one.
  const narrowed = () => {
    firstPage($('#table-configitem'));
    reload();
  };
  let pending;

  SERVER_PAGE_LOADERS['table-configitem'] = reload;

  filter.addEventListener('submit', (e) => {
    e.preventDefault();
    clearTimeout(pending);
    narrowed();
  });
  filter.elements.class.addEventListener('change', narrowed);
  filter.elements.q.addEventListener('input', () => {
    clearTimeout(pending);
    pending = setTimeout(narrowed, 250);
  });

  wireOpenAsset();
  wireAssetForm();
}
