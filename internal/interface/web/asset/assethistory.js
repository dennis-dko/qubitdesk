'use strict';

/*
 * What happened to the asset that is open, the latest first. Nobody writes that down: it is read
 * out of the asset's versions, each of which says all that the asset said from then on, by what
 * one says otherwise than the one before it.
 */

/** What an entry of an asset's history tells of, in the reader's words. */
const ASSET_HISTORY_WORDS = {
  created: () => t('history.assetCreated', 'Asset created'),
  version: () => t('history.version', 'New version'),
  name: () => t('history.name', 'Name changed'),
  deploymentState: () => t('history.deploymentState', 'Deployment state changed'),
  incidentState: () => t('history.incidentState', 'Incident state changed'),
  definition: () => t('history.definition', 'Class definition changed'),
  attribute: () => t('history.attribute', 'Attribute changed'),
};

/** How many signs of a long text an entry quotes. */
const QUOTED_SIGNS = 80;

/**
 * What happened to an asset, `versions` being the newest first: that it was made, and what each
 * version after the first says otherwise, a thing to an entry. One that says the same as the
 * version before it, in another order, is told by that it is there.
 */
function assetHistory(versions, definitions) {
  return versions.flatMap((version, i) => {
    const before = versions[i + 1];
    const changes = before ? versionChanges(before, version, definitions) : [{ event: 'created' }];

    return (changes.length ? changes : [{ event: 'version' }])
      .map((change) => ({ ...change, version, number: versions.length - i }));
  });
}

/** What a version says otherwise than the one before it: what the asset is called, its states, what its class asks for, and what it holds of that. */
function versionChanges(was, is, definitions) {
  const [asked, asks] = [was, is].map(({ definitionId }) => definitions.find(({ id }) => id === definitionId));
  const words = { type: 'Text' };
  const versionOf = (definition) => (definition ? `${t('classdef.version', 'Version')} ${definition.version}` : '–');

  const said = [
    ['name', words, was.name, is.name],
    ['deploymentState', { type: 'GeneralCatalog', catalog: 'ITSM::ConfigItem::DeploymentState' }, was.deploymentStateId, is.deploymentStateId],
    ['incidentState', { type: 'GeneralCatalog', catalog: 'ITSM::Core::IncidentState' }, was.incidentStateId, is.incidentStateId],
    ['definition', words, versionOf(asked), versionOf(asks)],
  ];

  return [
    ...said.filter(([, , before, after]) => before !== after).map(([event, attribute, before, after]) =>
      ({ event, was: { attribute, value: before }, is: { attribute, value: after } })),
    ...attributeChanges(asked?.attributes ?? [], was.data, asks?.attributes ?? [], is.data),
  ];
}

/**
 * What is said otherwise of some attributes and of those beneath them, each with its place in
 * the form: `was` as the class `asked` for it then, and `is` as it `asks` for it since.
 */
function attributeChanges(asked, was, asks, is, above = []) {
  const gone = asked.filter(({ key }) => !asks.some((attribute) => attribute.key === key));

  return [...asks, ...gone].flatMap((attribute) => {
    const before = asked.find(({ key }) => key === attribute.key) ?? attribute;

    return pairedUp(was?.[attribute.key], is?.[attribute.key]).flatMap(([old, now]) => {
      const { place, of } = now ?? old;
      const path = [...above, of > 1 ? `${attributeName(attribute)} ${place}` : attributeName(attribute)];
      const beneath = attributeChanges(before.sub ?? [], old?.sub, attribute.sub ?? [], now?.sub, path);

      if ((old?.value ?? '') === (now?.value ?? '')) return beneath;

      return [{
        event: 'attribute',
        path,
        was: old?.value ? { attribute: before, value: old.value } : null,
        is: now?.value ? { attribute, value: now.value } : null,
      }, ...beneath];
    });
  });
}

/**
 * The times an attribute occurs in one version with those in the next, or with nothing where
 * only one of the two has it: first what both hold, then what is still called the same, and what
 * is left in its order. By their places alone, one taken out of the middle would have changed
 * every one after it.
 */
function pairedUp(before = [], after = []) {
  const [was, is] = [before, after].map((times) => times.map((time, i) => ({ ...time, place: i + 1, of: times.length })));
  const holds = ({ value, sub }) => JSON.stringify([value, sub]);
  const pairs = [];

  for (const alike of [
    (one, other) => holds(one) === holds(other),
    (one, other) => one.value && one.value === other.value,
    () => true,
  ]) {
    for (const one of [...was]) {
      const found = is.findIndex((other) => alike(one, other));
      if (found < 0) continue;

      was.splice(was.indexOf(one), 1);
      pairs.push([one, ...is.splice(found, 1)]);
    }
  }

  pairs.push(...was.map((one) => [one, null]), ...is.map((one) => [null, one]));

  return pairs.sort(([a, b], [c, d]) => (b ?? a).place - (d ?? c).place);
}

/**
 * Two texts as an entry quotes them: whole where both are short, and otherwise from the word in
 * which they part, because a long one that something was added to begins as it did before.
 */
function quotedFromTheChange(before, after) {
  const both = [before, after].map((text) => [...text]);
  if (both.every(({ length }) => length <= QUOTED_SIGNS)) return [before, after];

  const parted = both[0].findIndex((sign, i) => sign !== both[1][i]);
  const change = parted < 0 ? both[0].length : parted;
  const word = both[0].slice(0, change).findLastIndex((sign) => /\s/.test(sign)) + 1;

  // Not from the start of a word that is itself longer than what is quoted: an address, say.
  const from = Math.max(word, change - QUOTED_SIGNS / 2);
  const left = from === word ? '…\u00a0' : '…';

  return both.map((signs) => (from ? left : '') + signs.slice(from, from + QUOTED_SIGNS).join('')
    + (signs.length > from + QUOTED_SIGNS ? '…' : ''));
}

/**
 * What an entry says beside what was done: what the asset was called at first, or what changed
 * and from what to what, in words alone as in a ticket's history.
 */
function assetHistoryComment({ event, path = [], was, is, version }, known) {
  if (event === 'created') return [version.name];
  if (event === 'version') return [];

  const words = [was, is].every((said) => !said || ['Text', 'TextArea'].includes(said.attribute.type));
  const [before, after] = words
    ? quotedFromTheChange(was?.value ?? '', is?.value ?? '')
    : [was, is].map((said) => said && valueShown(said.attribute, said.value, known).at(-1));

  return [path.length ? `${path.join(' › ')}: ` : '', was ? before : '–', ' → ', is ? after : '–'];
}

/**
 * Lists what happened to the open asset, each entry leading to the version it is of, once what
 * it tells of has said what it is called.
 */
async function drawAssetHistory() {
  const { item, versions, definitions } = openAssetShown;
  const entries = assetHistory(versions, definitions);
  const said = entries.flatMap(({ was, is }) => [was, is]).filter(Boolean);
  const [lists, names] = await Promise.all([readListsOf(said.map(({ attribute }) => attribute)), readNamesOf(said)]);

  // Unless another asset is open by then, or none, or this one has been read again.
  if (openAssetShown?.versions !== versions) return;

  const table = $('#table-asset-history');
  const headings = cellsOf(table.tHead.rows[0]);

  fillTable(table.tBodies[0], entries.map((entry) => el('tr', {}, ...cellsUnder(headings, {
    action: () => el('td', { text: ASSET_HISTORY_WORDS[entry.event]() }),
    comment: () => el('td', {}, ...assetHistoryComment(entry, { lists, names })),
    created: () => el('td', { text: fmtMoment(entry.version.createdAt) }),
    by: () => el('td', { text: whoWrote(entry.version.createdByName, entry.version.createdBy) || '–' }),
    version: () => el('td', {}, el('a', {
      class: 'link',
      href: `#assets/${item.id}/${entry.number}`,
      'aria-label': fillIn(t('asset.goToVersion', 'Go to version {0}'), [fmtCount(entry.number)]),
      text: fmtCount(entry.number),
    })),
  }))), headings.length, '');
}

/** Wires the list's way out of the page. */
function wireAssetHistory() {
  $('#asset-history-export').addEventListener('click', () =>
    saveAsCSV($('#table-asset-history'), `${openAssetShown.item.number}-${t('record.history', 'History')}`));
}
