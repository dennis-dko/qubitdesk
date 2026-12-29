'use strict';

/*
 * The asset that is open: opening one and putting it away, what its screen says of it and what
 * is done with it there, and what each of its versions held.
 */

/**
 * The asset that is open, or nobody: as the server last answered it, with its versions, the
 * newest first, what its class asked for in each of its own, and the newest as it is written
 * out; see readVersion.
 */
let openAssetShown = null;

/** An asset's number, behind the installation's own word for one. */
function assetName(number) {
  return `${configValue('Asset::Hook') ?? ''}${number}`;
}

/** Whether the reader may change an asset: with the right to, in a class that a role of theirs maintains. */
function canChangeAsset({ classId }) {
  return can('assets:write') && assetLists.classes.find(({ id }) => id === classId)?.reach === 'write';
}

/**
 * Shows what an address names under the assets: an asset by its id, with "/edit" behind that the
 * form that changes it, with "/copy" the form for one like it and with a number the version it
 * is of; the form for another as "new" - and the list for anything else. `query` is what is
 * asked for behind the address, which is the class of one to add.
 */
async function showAssetAt(record, how, query) {
  const [, id, part] = record.match(/^(\d+)(?:\/(edit|copy|\d+))?$/) ?? [];

  if (part === 'edit') await correctAsset(id, how);
  else if (part === 'copy' || record === 'new') await beginAnAsset({ ...how, copied: id, query });
  else if (id) await openAsset(id, { ...how, version: part });
  else switchView('assets', how);
}

/**
 * Opens an asset on its own screen: what it is, what it is linked with, what happened to it, and
 * what each of its versions held, the newest folded out, and where `how` names a version, that
 * one under the reader's eyes; see readRecord and showRecord for the rest of how. Its links are
 * asked for once it is on screen, as a ticket's are, and so is what its history tells of.
 */
async function openAsset(id, how) {
  const answered = await readRecord('assets', Number(id), async () => {
    const [item, kept] = await Promise.all([api(`/cmdb/items/${id}`), api(`/cmdb/items/${id}/versions`)]);
    const versions = kept?.items ?? [];
    let definitions = await classDefinitions(item.classId);

    // One written since the class was last read is under a definition nobody here knows yet.
    if (!versions.every(({ definitionId }) => definitions.some((definition) => definition.id === definitionId))) {
      definitions = await classDefinitions(item.classId, { anew: true });
    }

    return { item, versions, definitions, newest: await readVersion(versions[0], definitions) };
  }, how);
  if (!answered) return;

  const { item, versions } = answered;
  const unseen = openAssetShown?.versions[0].id !== versions[0].id;

  if (openAssetShown?.item.id !== item.id) forgetWhatAnAssetHolds();

  openAssetShown = answered;
  drawAssetDetail(item);
  drawAssetVersions(unseen);

  // On the tab this asset was left on.
  const view = $('#view-asset');
  view.dataset.record = String(item.id);
  offerTheTabsThatHoldSomething(view);

  $('#asset-detail').hidden = false;
  showRecord('assets', item.id, how);
  if (how?.version) showVersion(Number(how.version));

  await Promise.all([drawLinks($('#asset-links'), 'configitem', item.id, canChangeAsset(item)), drawAssetHistory()]);
}

/** Reads an asset again while it is the one last asked for; see readTheTicketAgain. */
async function readTheAssetAgain(id) {
  if (recordAsked.get('assets') === id) await openAsset(id, { keepPlace: true });
}

/** What the open asset is, and what the reader may do with it. */
function drawAssetDetail(item) {
  $('#asset-heading').textContent = `${assetName(item.number)} – ${item.name}`;
  nameTheTab();

  $('#asset-facts').replaceChildren(
    factGroup(t('record.summary', 'Summary'), [
      recordFact(t('asset.class', 'Class'), ...catalogEntryShown(assetLists.classes, item.classId)),
      recordFact(t('field.name', 'Name'), item.name),
      recordFact(t('field.deploymentStateId', 'Deployment state'), ...catalogEntryShown(assetLists.deployment, item.deploymentStateId)),
      recordFact(t('field.incidentStateId', 'Incident state'), ...catalogEntryShown(assetLists.incident, item.incidentStateId)),
    ]),
    factGroup(t('record.createdAndChanged', 'Created and changed'), [
      recordFact(t('record.created', 'Created'), fmtMoment(item.createdAt)),
      recordFact(t('record.createdBy', 'Created by'), whoWrote(item.createdByName, item.createdBy)),
      recordFact(t('record.changed', 'Changed'), fmtMoment(item.changedAt)),
      recordFact(t('record.changedBy', 'Changed by'), whoWrote(item.changedByName, item.changedBy)),
    ]),
  );

  $('#asset-actions').hidden = !canChangeAsset(item);
  $('#asset-copy').hidden = !classesToAddTo().includes(item.classId);
  keepOnOneLine($('#asset-actions'));
}

/** Who wrote something of an asset: the name, the number alone once the account is erased, or nobody where the application did. */
function whoWrote(name, id) {
  return name || (id ? `#${id}` : '');
}

/**
 * Draws the versions of the open asset, each with what it held under it, by the arrow at its
 * end. The newest is folded out by itself while it is `unseen`; read again, it says what was
 * read now, where somebody left it folded out.
 */
function drawAssetVersions(unseen) {
  const { versions, definitions, newest } = openAssetShown;
  const table = $('#table-asset-versions');
  const headings = cellsOf(table.tHead.rows[0]);
  const first = String(newest.version.id);
  const out = outUnder('table-asset-versions');
  const laid = unseen || out.has(first);

  for (const line of unseen ? [...out.keys()] : [first]) foldAway('table-asset-versions', line);

  fillTable(table.tBodies[0], versions.map((version, i) => {
    const number = fmtCount(versions.length - i);
    const under = definitions.find(({ id }) => id === version.definitionId);

    return el('tr', {}, ...cellsUnder(headings, {
      version: () => el('td', { text: i ? number : fillIn(t('asset.currentVersion', '{0} (current)'), [number]) }),
      created: () => el('td', { text: fmtMoment(version.createdAt) }),
      createdBy: () => el('td', { class: 'text', text: whoWrote(version.createdByName, version.createdBy) || '–' }),
      definition: () => el('td', { class: 'text', text: under
        ? fillIn(t('asset.definitionVersion', 'Version {0} (created {1})'), [under.version, fmtMoment(under.createdAt)]) : '–' }),
      says: () => foldOutCell('table-asset-versions', version.id, {
        title: t('asset.says', 'What it says'),
        name: fillIn(t('asset.saysOf', 'What version {0} says'), [number]),
        read: () => readVersion(version, definitions),
        draw: versionSheet,
      }),
    }));
  }), headings.length, '');

  if (laid) layUnder('table-asset-versions', first, () => versionSheet(newest));

  $('.beside-count', $('#asset-versions')).textContent = `(${fmtCount(versions.length)})`;
}

/**
 * Leads to a version of the open asset, by its number: the versions are unfolded, the version's
 * line is turned to and gone to, and what it says stands under it. A number there is no version
 * of is an address's mistake, and leads nowhere.
 */
function showVersion(number) {
  const { versions } = openAssetShown;
  const version = versions[versions.length - number];
  if (!version) return;

  const name = String(version.id);
  const table = $('#table-asset-versions');
  const line = lineCalled(table, name);

  $('#asset-versions').open = true;
  turnToLine(table, line);
  if (!outUnder('table-asset-versions').has(name)) arrowOf(line).click();

  arrowOf(line).focus({ preventScroll: true });
  holdInPlace(line);
}

/** Deletes the open asset with every version of it, once that was asked, and goes to the list it is gone from. */
async function deleteOpenAsset() {
  const { id, number, name } = openAssetShown.item;

  const sure = await confirmDialog({
    title: t('asset.deleteTitle', 'Delete the asset?'),
    text: fillIn(t('asset.deleteText', '{0} {1} goes with every version of it.'), [assetName(number), name]),
    confirmLabel: t('asset.deleteConfirm', 'Delete it'),
  });
  if (!sure) return;

  await remove(`/cmdb/items/${id}`, t('msg.assetDeleted', 'Asset deleted'), async () => {
    // Unless the reader has gone on from it before the answer came.
    if (recordAsked.get('assets') !== id) {
      await loadAssetPage();

      return;
    }

    forgetTheOpenAsset();
    switchView('assets', { instead: true });
  });
}

/** Empties what stands under an asset's head, with what was asked of it and begun there: for another, and for whoever signs in next. */
function forgetWhatAnAssetHolds() {
  emptyTheList($('#table-asset-versions'));
  $('.beside-count', $('#asset-versions')).textContent = '';
  emptyTheList($('#table-asset-history'));
  forgetLinks($('#asset-links'));
}

/** Forgets which asset is open and empties its screen, with an open still on its way; see forgetTheOpenTicket. */
function forgetTheOpenAsset() {
  openAssetShown = null;
  giveUpTheRecord('assets');

  $('#asset-detail').hidden = true;
  delete $('#view-asset').dataset.record;
  for (const part of ['heading', 'facts']) $(`#asset-${part}`).replaceChildren();

  forgetWhatAnAssetHolds();
}

/** Wires what can be done with the open asset. */
function wireOpenAsset() {
  $('#asset-edit').addEventListener('click', () => correctAsset(openAssetShown.item.id));
  $('#asset-copy').addEventListener('click', () => beginAnAsset({ copied: openAssetShown.item.id }));
  $('#asset-link').addEventListener('click', () => {
    openTheTabOf($('#asset-links'));
    $('#form-asset-link').elements.object.focus();
  });
  $('#asset-delete').addEventListener('click', deleteOpenAsset);
  wireLinkForm($('#asset-links'));
  wireAssetHistory();
}
