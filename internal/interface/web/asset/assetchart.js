'use strict';

/*
 * The charts over the list of assets: how many there are of each class, in which deployment
 * states they are, and which of them have a warning or an incident. They count all the list is
 * asked for rather than the page it is on, and a bar pressed lists what it counts.
 */

/** How many bars a chart shows until the rest is asked for, so that the list is in sight under it. */
const BARS_AT_FIRST = 5;

/** Whether the window has room for the charts over the list. Read where that changes and nowhere else, see ASIDE_STACKED. */
let roomForCharts = true;

/** Whether the charts are shown: as the account chose in this browser, or else where there is room for them. */
function chartsAreShown() {
  const chosen = rememberedHere('assetcharts');

  return chosen ? chosen === 'shown' : roomForCharts;
}

/**
 * What the charts count: what the list is asked for, but for the class and whatever else a bar
 * narrows it to, because a chart of what one of its bars counts would be that bar alone.
 */
function whatTheChartsCount() {
  const { query } = assetList;

  for (const name of ['class', ...Object.keys(assetList.narrows)]) query.delete(name);

  return query;
}

/** A query with one thing more asked of it. */
function narrowedTo(query, name, value) {
  const narrowed = new URLSearchParams(query);
  narrowed.set(name, value);

  return narrowed;
}

/** What a bar asks the list for, and pressed once more the `whole` it is a part of. */
function barAsks(narrowed, whole) {
  const pressed = askedFor(narrowed) === askedFor(assetList.query);

  return { asks: narrowed.toString(), pressed, open: () => assetList.pick((pressed ? whole : narrowed).toString()) };
}

/** How many assets are counted for each entry of a list, whose id they name as `by`: the most first, as many by name. */
function countedBy(by, entries, counted) {
  const sums = new Map();

  for (const item of counted) sums.set(item[by], (sums.get(item[by]) ?? 0) + item.count);

  return [...sums]
    .map(([id, count]) => ({ id, count, name: catalogEntryTitle(entries, id), icon: entries.find((entry) => entry.id === id)?.icon }))
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name));
}

/** Draws the charts where they are shown, and says beside the search what a press there does with them. */
function drawAssetCharts() {
  const shown = chartsAreShown();
  const turn = $('#asset-charts-turn');

  $('#asset-charts').hidden = !shown;
  turn.textContent = shown ? t('asset.hideCharts', 'Hide charts') : t('asset.showCharts', 'Show charts');
  turn.setAttribute('aria-expanded', String(shown));
  if (!shown) return;

  const every = whatTheChartsCount();
  const picked = assetList.query.get('class');
  const whole = picked ? narrowedTo(every, 'class', picked) : every;
  const counted = picked
    ? assetLists.charted.filter(({ classId }) => picked.split(',').includes(String(classId)))
    : assetLists.charted;

  fillChart('#asset-class-chart', ofEachClass(every), howMany(counted, picked));
  fillChart('#asset-deployment-chart', inEachDeploymentState(whole, counted));
  fillChart('#asset-critical-chart', withAWarningOrAnIncident(every, whole, counted));
}

/** Fills a chart's card: what is `said` over its bars, in the room of one, and the first of them with the way to the rest. */
function fillChart(selector, bars, ...said) {
  const card = $(selector);
  const backToTheBar = keepFocusIn(card);

  $('.chart-held', card).replaceChildren(...(bars.length
    ? [...said, ...firstOf(card, el('div', { class: 'count-bars' }), countBars(bars), BARS_AT_FIRST - said.length)]
    : [el('p', { class: 'muted', text: t('asset.empty', 'No assets.') })]));
  backToTheBar();
}

/** How many assets there are, and in how many classes, or of how many where one is picked. */
function howMany(counted, picked) {
  const classes = new Set(counted.map(({ classId }) => classId)).size;
  let beside = classes === 1 ? t('asset.chartOneClass', 'in 1 class')
    : fillIn(t('asset.chartClasses', 'in {0} classes'), [fmtCount(classes)]);

  if (picked) beside = fillIn(t('asset.chartOf', 'of {0}'), [fmtCount(countedIn(assetLists.charted))]);

  return el('p', { class: 'chart-total' },
    el('strong', { class: 'overview-value', text: fmtCount(countedIn(counted)) }), ' ',
    el('span', { class: 'overview-label', text: beside }));
}

/** A bar for each class, whichever is picked. */
function ofEachClass(every) {
  return countedBy('classId', assetLists.classes, assetLists.charted).map(({ id, name, icon, count }) => ({
    name, sign: iconOf(icon), count, ...barAsks(narrowedTo(every, 'class', id), every),
  }));
}

/** A bar for each deployment state, in the colour of its icon. */
function inEachDeploymentState(whole, counted) {
  return countedBy('deploymentStateId', assetLists.deployment, counted).map(({ id, name, icon, count }) => ({
    name, sign: iconOf(icon), count, parts: [{ count, tone: icon?.tone }], ...barAsks(narrowedTo(whole, 'deploymentState', id), whole),
  }));
}

/**
 * A bar for the warnings and one for the incidents, which say what the two colours stand for, and
 * under them one of both for each class that has any.
 */
function withAWarningOrAnIncident(every, whole, counted) {
  if (!counted.length) return [];

  const kinds = CRITICAL.map((tone) => {
    const states = incidentStatesOf(tone);

    return { tone, states, found: counted.filter(({ incidentStateId }) => states.includes(incidentStateId)) };
  }).filter(({ states }) => states.length);

  const ofBoth = kinds.map(({ tone, states, found }) => ({
    name: functionalityTitle(tone),
    sign: el('span', { class: 'chart-key', 'data-tone': tone }),
    count: countedIn(found),
    parts: [{ count: countedIn(found), tone }],
    ...barAsks(narrowedTo(whole, 'incidentState', states.join(',')), whole),
  }));

  const inEachClass = countedBy('classId', assetLists.classes, kinds.flatMap(({ found }) => found)).map(({ id, name, icon, count }) => {
    const ofTheClass = narrowedTo(every, 'class', id);
    const parts = kinds.map(({ tone, found }) => ({ tone, count: countedIn(found.filter(({ classId }) => classId === id)) }));

    return {
      name, sign: iconOf(icon), count, parts,
      said: parts.map((part) => `${functionalityTitle(part.tone)}: ${fmtCount(part.count)}`).join(', '),
      ...barAsks(narrowedTo(ofTheClass, 'critical', 'true'), ofTheClass),
    };
  });

  return [...ofBoth, ...inEachClass];
}

/** Empties the charts, for whoever signs in next. */
function forgetTheAssetCharts() {
  for (const card of $('#asset-charts').children) {
    delete card.dataset.whole;
    $('.chart-held', card).replaceChildren();
  }
}

/** Wires the way to show the charts and to put them away. */
function wireAssetCharts() {
  const seeWhetherThereIsRoom = () => {
    roomForCharts = !LANES_STACKED.matches;
    drawAssetCharts();
  };

  seeWhetherThereIsRoom();
  LANES_STACKED.addEventListener('change', seeWhetherThereIsRoom);

  $('#asset-charts-turn').addEventListener('click', () => {
    rememberHere('assetcharts', chartsAreShown() ? 'away' : 'shown');
    drawAssetCharts();
  });
}
