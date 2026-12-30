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

  // How many assets are of each class and in each of its pairs of states: of those in use, and
  // of those the charts count.
  counted: [],
  charted: [],
};

/** What somebody has to see to, which the list opens with: the assets in use that have a warning or an incident. */
const ASSETS_TO_SEE_TO = 'critical=true&inUse=true';

/** What the incident state of such an asset means to the code, the less urgent first. */
const CRITICAL = ['warning', 'incident'];

/** The assets as a list; see AskedList. */
const assetList = new AskedList({
  place: 'assets',
  path: '/cmdb/items',
  opensWith: ASSETS_TO_SEE_TO,
  order: 'name',
  takes: ['id', 'class', 'deploymentState', 'incidentState', 'critical', 'inUse', 'contact', 'organisation', 'q', 'sort', 'order'],
  lines: () => assetLines(),
  by: 'class',
  narrows: {
    critical: () => t('asset.critical', 'with a warning or an incident'),
    deploymentState: (ids) => statesCalled(assetLists.deployment, ids),
    incidentState: (ids) => statesCalled(assetLists.incident, ids),
  },
  row: (item, headings) => assetRow(item, headings),
  counted: (total) => assetsCounted(total),
  nothing: () => (assetList.asked === null
    ? t('asset.nothingToSeeTo', 'No asset has a warning or an incident.')
    : t('asset.empty', 'No assets.')),
  read: () => readAssetList(),
});

/**
 * Fills the assets' screens for whoever may read them: what stands in each class, the page of
 * assets, and the asset that is open, read again.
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

  await readAssetList();

  if (!$('#view-asset').hidden && openAssetShown) await readTheAssetAgain(openAssetShown.item.id);
}

/** Reads the list as it stands: the page it is on, with the lines beside it and the charts over it. */
function readAssetList() {
  return assetList.readPage(readAssetCounts());
}

/** Reads how many assets the lines beside the list count and how many the charts do, asking once where both count the same. */
async function readAssetCounts() {
  const newest = beginLoad($('#asset-picks'));
  const asked = new Set(['inUse=true', whatTheChartsCount().toString()]);
  const [counted, charted = counted] = await Promise.all([...asked].map((query) => api(`/cmdb/items/breakdown?${query}`)));
  if (!newest()) return;

  assetLists.counted = counted?.items ?? [];
  assetLists.charted = charted?.items ?? [];

  redrawable('assetCounts', () => {
    drawAssetLines();
    drawAssetCharts();
  });
}

/** The incident states that mean something to the code, by their ids. */
function incidentStatesOf(functionality) {
  return assetLists.incident.filter((state) => state.functionality === functionality).map(({ id }) => id);
}

/** What the states a query names by their ids are called. */
function statesCalled(states, ids) {
  return ids.split(',').map((id) => catalogEntryTitle(states, Number(id))).join(', ');
}

/**
 * What stands beside the list to be picked, with how many assets stand in it: what somebody has
 * to see to, everything in use, and each class its reader reaches, by its name - one no longer
 * offered for as long as an asset of it is in use.
 */
function assetLines() {
  const inUse = (holds) => countedIn(assetLists.counted.filter(holds));
  const critical = CRITICAL.flatMap(incidentStatesOf);

  const classes = assetLists.classes
    .map(({ id, name, icon, valid, reach }) => ({
      asks: `class=${id}&inUse=true`, name: catalogValueTitle(name), icon, valid, reach,
      count: inUse(({ classId }) => classId === id),
    }))
    .filter(({ valid, reach, count }) => reach && (valid || count))
    .sort((a, b) => a.name.localeCompare(b.name));

  return [
    {
      asks: ASSETS_TO_SEE_TO, name: t('asset.overview', 'Overview'),
      count: inUse(({ incidentStateId }) => critical.includes(incidentStateId)),
    },
    { asks: 'inUse=true', name: t('asset.allInUse', 'All in use'), count: inUse(() => true) },
    ...classes,
  ];
}

/** Draws what stands beside the list to be picked. */
function drawAssetLines() {
  const list = $('#asset-picks');
  const backToTheLine = keepFocusIn(list);

  list.replaceChildren(...assetLines().map(({ asks, name, icon, count }) => el('li', {}, lanePick(asks, {
    name, icon, beside: laneCount(count, assetsCounted),
  }, (query) => assetList.pick(query)))));

  narrowThePicks($('#asset-explorer'));
  assetList.mark();
  backToTheLine();
}

/** How many assets there are, in words. */
function assetsCounted(total) {
  return total === 1 ? t('asset.countOne', '1 asset') : fillIn(t('asset.count', '{0} assets'), [fmtCount(total)]);
}

/** What the list says about an asset, by the name of the column; see cellsUnder. */
const ASSET_CELLS = {
  number: ({ number }) => el('td', { class: 'text', 'data-in-file': assetName(number), text: number }),
  name: ({ id, name }) => el('td', { class: 'text' }, el('a', { class: 'link', href: `#assets/${id}`, text: name })),
  deploymentState: (item) => el('td', { class: 'text' }, ...catalogEntryShown(assetLists.deployment, item.deploymentStateId)),
  incidentState: (item) => el('td', { class: 'text' }, ...catalogEntryShown(assetLists.incident, item.incidentStateId)),
  class: (item) => el('td', { class: 'text' }, ...catalogEntryShown(assetLists.classes, item.classId)),
  changed: ({ changedAt }) => momentCell(changedAt),
  changedBy: (item) => namedOrNobody(whoWrote(item.changedByName, item.changedBy)),
  says: ({ id, classId, name }) => foldOutCell('table-asset', id, {
    title: t('asset.says', 'What it says'),
    name: fillIn(t('asset.saysNow', 'What {0} says'), [name]),
    read: async () => {
      const { version } = await api(`/cmdb/items/${id}`);

      return readVersion(version, await definitionsOf(classId, [version]));
    },
    draw: versionSheet,
  }),
};

/** Whether an asset is past its use, by what the state it is in means. */
function pastItsUse({ deploymentStateId }) {
  return assetLists.deployment.find(({ id }) => id === deploymentStateId)?.functionality === 'postproductive';
}

/**
 * One asset as a row of the list, opened by a press anywhere on it, and ticked to be deleted by
 * whoever may change it, or changed with others. One past its use stands paler.
 */
function assetRow(item, headings) {
  const row = el('tr', { class: pastItsUse(item) ? 'opens finished' : 'opens', onclick: (e) => openFromTheRow(e, () => openAsset(item.id)) },
    ...cellsUnder(headings, ASSET_CELLS, item));

  row.picks = {
    id: item.id, label: assetCalled(item), ...canChangeAsset(item) ? { path: `/cmdb/items/${item.id}`, things: THINGS.assets, changes: 'assets' } : {},
    copy: classesToAddTo().includes(item.classId) && `assets/${item.id}/copy`,
  };

  return row;
}

/** What a class has asked for in each of its versions, the newest first: as it was last read, or `anew`. */
async function classDefinitions(classId, { anew = false } = {}) {
  if (anew || !assetLists.definitions.has(classId)) {
    assetLists.definitions.set(classId, (await api(`/cmdb/classes/${classId}/definitions`))?.items ?? []);
  }

  return assetLists.definitions.get(classId);
}

/**
 * What a class has asked for, with what some versions of an asset of it were written under: one
 * written since the class was last read is under a definition nobody here knows yet.
 */
async function definitionsOf(classId, versions) {
  const definitions = await classDefinitions(classId);
  const known = versions.every(({ definitionId }) => definitions.some(({ id }) => id === definitionId));

  return known ? definitions : classDefinitions(classId, { anew: true });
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
  assetLists.counted = [];
  assetLists.charted = [];
  assetList.forget();
  $('#asset-picks').replaceChildren();
  forgetTheAssetCharts();
  forgetTheOpenAsset();
  resetAssetForm();
  $('#asset-form-title').textContent = '';
  $('#asset-class-list').replaceChildren();
}

/** Wires the assets' list and their screens. */
function wireAssets() {
  assetList.wire();
  wireAssetCharts();
  wireOpenAsset();
  wireAssetForm();
}
