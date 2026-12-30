'use strict';

/*
 * What folds out under a line of a table, by the arrow at the line's end, so that a list
 * is read further without leaving it.
 */

/**
 * What is folded out, by its table's id and then by its line's name: the row it stands in,
 * or null while what it says is on its way.
 */
const foldedOut = new Map();

/** What is folded out under the lines of one table, by their names. */
function outUnder(table) {
  if (!foldedOut.has(table)) foldedOut.set(table, new Map());

  return foldedOut.get(table);
}

/**
 * The cell at the end of a line with the arrow that folds out what the line has to say, and
 * away again. `read` brings it and `draw` makes of it what stands under the line. What else can
 * be done with the line stands before the arrow, as `actions`.
 */
function foldOutCell(table, line, { title, name, read, draw }, ...actions) {
  return el('td', { class: 'actions' }, ...actions, el('button', {
    type: 'button',
    class: 'lane-fold',
    title,
    'aria-label': name,
    'aria-controls': `${table}-${line}`,
    'aria-expanded': String(Boolean(outUnder(table).get(String(line)))),
    'data-fold-out': String(line),
    onclick: () => foldOut(table, String(line), read, draw),
  }));
}

/** The arrow at the end of a line, or null where the line folds nothing out. */
function arrowOf(line) {
  return $(':scope > .actions > [data-fold-out]', line);
}

/** The line of a table by its name, on whichever page of it, or nothing where there is none. */
function lineCalled(table, name) {
  const pager = pagers.get(table);
  const lines = pager && !pager.server ? pager.rows : [...table.tBodies[0].rows];

  return lines.find((line) => arrowOf(line)?.dataset.foldOut === name);
}

/**
 * Folds out what a line has to say, or away again - what is still on its way as well,
 * whose answer then draws nothing.
 */
async function foldOut(table, name, read, draw) {
  const out = outUnder(table);

  if (out.has(name)) {
    foldAway(table, name);

    return;
  }

  out.set(name, null);
  let answered;

  try {
    answered = await read();
  } catch (err) {
    if (out.get(name) !== null) return;

    foldAway(table, name);
    toastFailure(err);

    return;
  }

  // Given up meanwhile, or asked for again and there already.
  if (out.get(name) !== null) return;

  // Its line last, which stays where there is no room for both.
  const sheet = layUnder(table, name, () => draw(answered));
  for (const part of [sheet, lineCalled($(`#${table}`), name)]) part.scrollIntoView({ block: 'nearest' });
}

/** Lays under a line what `draw` makes, now and again in whatever language is read next, and answers its row. */
function layUnder(table, name, draw) {
  const line = lineCalled($(`#${table}`), name);
  const sheet = el('div', { class: 'fold-out-sheet' });
  const row = el('tr', { class: 'fold-out', id: `${table}-${name}` }, el('td', { colspan: line.cells.length }, sheet));

  redrawable(`foldOut:${table}:${name}`, () => sheet.replaceChildren(...draw()));
  outUnder(table).set(name, row);
  line.after(row);
  sayWhatIsOut(table, name);

  return row;
}

/**
 * Leads to a line of a table by its name: its card is unfolded, the line turned to and gone to,
 * and what it has to say stands under it. A name that no line has leads nowhere.
 */
function leadToLine(table, name) {
  const line = lineCalled(table, name);
  if (!line) return;

  table.closest('details').open = true;
  turnToLine(table, line);
  if (!outUnder(table.getAttribute('id')).has(name)) arrowOf(line).click();

  arrowOf(line).focus({ preventScroll: true });
  holdInPlace(line);
}

/** Says on a line's arrow whether it is folded out, and at the table's lower edge whether more is below. */
function sayWhatIsOut(table, name) {
  const lines = $(`#${table}`);
  const line = lineCalled(lines, name);

  if (line) arrowOf(line).setAttribute('aria-expanded', String(Boolean(outUnder(table).get(name))));
  markScrollEdge(lines.closest('.table-wrap'));
}

/** Takes away what is folded out under a line, or is on its way to be. */
function foldAway(table, name) {
  outUnder(table).get(name)?.remove();
  outUnder(table).delete(name);
  stopRedrawing(`foldOut:${table}:${name}`);
  sayWhatIsOut(table, name);
}

/**
 * Puts lines into a table in place of those it shows, or `nothing` across its `columns`
 * where there are none. What is folded out goes under its line again, scrolled as it was,
 * which leaving the document forgets; `held` is every line the table has, on each page of
 * it, and what a line no longer among them had to say goes with that line.
 */
function layLines(tbody, lines, { columns, nothing, held = lines }) {
  const table = tbody.closest('table')?.getAttribute('id');
  const out = foldedOut.get(table) ?? new Map();
  const scrolled = [...out.values()].filter(Boolean)
    .flatMap((row) => $$('[role="region"]', row))
    .map((box) => [box, box.scrollTop]);

  tbody.replaceChildren(...lines.length ? lines
    : [el('tr', {}, el('td', { class: 'empty', colspan: columns, text: nothing }))]);

  if (out.size === 0) return;

  const named = new Map(held.map((line) => [arrowOf(line)?.dataset.foldOut, line]));

  for (const [name, row] of [...out]) {
    if (!named.has(name)) foldAway(table, name);
    else if (row) named.get(name).after(row);
  }

  for (const [box, top] of scrolled) box.scrollTop = top;
}

/** Forgets what is folded out anywhere, for whoever signs in next. */
function forgetWhatIsOut() {
  for (const out of foldedOut.values()) out.clear();
}
