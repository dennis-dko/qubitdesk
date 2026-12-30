'use strict';

/*
 * The rows of a table that are ticked, and what is done with them together: the box before
 * each row, the bar that counts those ticked, and what the bar offers for them.
 */

/**
 * The bar belonging to one table.
 *
 * Found by the table's own id rather than by position, so a card that grows a
 * second table later cannot end up driving the wrong bar.
 */
function bulkBarOf(table) {
  const home = table.closest('.card') ?? tableAnchor(table).parentElement;

  return home ? home.querySelector(`.bulk-bar[data-for="${table.id}"]`) : null;
}

/**
 * Gives a table a leading column of checkboxes, when any of its rows can be
 * ticked, plus the bar that acts on them.
 *
 * Driven entirely by what the rows contain, so there is no list anywhere of which
 * tables have this: a row can be ticked where it offers its deletion, or where it
 * says itself what ticking it takes - its `picks`, with a label at the least, which
 * its deletion joins where it offers one. A table of rows that do neither - the
 * preview of a file about to be imported, the runs of the directory synchronisation -
 * is left exactly as it was, and a table that grows a delete button later gets this
 * without being told.
 *
 * Returns whether the column is there, because the empty row's colspan has to
 * know.
 */
function prepareSelection(tbody, rows) {
  const table = tbody.closest('table');
  if (!table) return false;

  // Which rows can be ticked, and what that takes. Every .danger button is
  // considered, not just the first: a row may offer more than one dangerous
  // thing, and only one of them is the deletion.
  const pickable = new Map();
  for (const row of rows) {
    const deletes = $$('button.danger', row).find((button) => button.deletes)?.deletes;

    if (row.picks || deletes) pickable.set(row, { ...deletes, ...row.picks });
  }

  // This selection's column is the one holding its select-all box. An import's
  // preview ticks its rows too, for what to write rather than what to delete,
  // and took its heading for this column's: it was removed, and the headings
  // stood one column to the left of their cells.
  const head = table.tHead && table.tHead.rows[0];
  const column = head?.querySelector('.pick-all')?.closest('th') ?? null;

  if (pickable.size === 0) {
    // Nothing to tick this time round - a filter that matched only other
    // people's entries, say. The column goes rather than standing there with
    // nothing in it.
    const bar = bulkBarOf(table);
    const held = bar?.contains(document.activeElement);

    if (column) column.remove();
    if (bar) bar.remove();
    if (held) focusOverTheTable(table);

    return false;
  }

  for (const row of rows) {
    const picks = pickable.get(row);

    // A row that cannot be ticked still gets the cell, so the columns line up. It
    // simply has nothing in it to tick.
    const cell = el('td', { class: 'pick' });

    if (picks) {
      const box = el('input', {
        type: 'checkbox',
        class: 'row-pick',
        'aria-label': `${t('bulk.pick', 'Select')}: ${picks.label}`,
        onchange: () => refreshBulkBar(table),
      });

      box.picks = picks;

      // In a label, which passes a tap on to its box: the room around the box is
      // what makes it something a finger can hit, and the box keeps its size.
      cell.append(el('label', { class: 'pick-hit' }, box));
    }

    row.prepend(cell);
  }

  if (!column && head) {
    // Made once and kept by every later fill, so the key goes with it: the label
    // is translated with the page rather than staying in the first fill's words.
    head.prepend(el('th', { class: 'pick' }, el('label', { class: 'pick-hit' }, el('input', {
      type: 'checkbox',
      class: 'pick-all',
      'aria-label': t('bulk.pickAll', 'Select all'),
      'data-i18n-aria': 'bulk.pickAll',
      'data-i18n-aria-source': 'Select all',
      onchange: (event) => {
        for (const box of table.querySelectorAll('tbody .row-pick')) {
          box.checked = event.target.checked;
        }

        refreshBulkBar(table);
      },
    }))));
  }

  ensureBulkBar(table);

  // The bar is left to fillTable to refresh, once the rows are actually in the
  // document. The rows are new, so nothing is ticked and the bar hides itself:
  // carrying a selection across a reload would be worse than losing it, because
  // the rows underneath it need not be the same rows.
  return true;
}

/**
 * What ticked rows are for in a table that says nothing else as its `forTicked`, in the order
 * the bar offers it, what cannot be undone last: each by its `name`, with the word on its button
 * and the button's class, whether a row `takes` it, whether that has to be the one row ticked, and
 * what a press runs, given what those of the ticked rows take, the button and the table.
 */
const FOR_TICKED = [
  {
    name: 'copy', word: () => t('record.duplicate', 'Duplicate'), kind: 'secondary', alone: true, takes: ({ copy }) => Boolean(copy), run: ([{ copy }]) => goTo(copy).catch((err) => toastFailure(err)),
  },
  {
    name: 'change', word: () => t('bulk.change', 'Bulk action'), kind: 'secondary', takes: ({ changes }) => Boolean(changes), run: (picked) => changeTicked(picked),
  },
  { name: 'csv', word: () => t('table.csv', 'CSV export'), kind: 'secondary', takes: () => true, run: saveTicked },
  {
    name: 'delete', word: () => t('bulk.delete', 'Delete selected'), kind: 'danger', takes: ({ path }) => Boolean(path), run: deleteTicked,
  },
];

/** What the ticked rows of a table are for. */
const forTicked = (table) => table.forTicked ?? FOR_TICKED;

/** The boxes of a table's ticked rows. */
const tickedBoxes = (table) => $$('tbody .row-pick:checked', table);

/** Does with a table's ticked rows one of the things they are for, all but those that do not take it. */
function useTicked(table, { takes, run }, button) {
  const picked = tickedBoxes(table).map((box) => box.picks).filter(takes);

  if (picked.length > 0) run(picked, button, table);
}

/** The bar that says how many rows are ticked and offers what they are for, where the table has it that they are for anything. */
function ensureBulkBar(table) {
  const existing = bulkBarOf(table);
  if (existing || !forTicked(table).length) return existing;

  const anchor = tableAnchor(table);
  if (!anchor.parentElement) return null;

  // No words here: refreshBulkBar writes them, and writes them again every time
  // the bar is refreshed. Set once at creation they survived a language change
  // as the old language's, over a count beside them in the new one.
  //
  // What the rows are for stands at the end of the bar, away from the way out.
  const actions = el('div', { class: 'record-actions' }, ...forTicked(table).map((action) => el('button', {
    type: 'button',
    class: action.kind,
    id: `${table.id}-ticked-${action.name}`,
    'data-for-ticked': action.name,
    onclick: (e) => useTicked(table, action, e.currentTarget),
  })));
  const bar = el('div', { class: 'bulk-bar', 'data-for': table.id },
    el('button', { type: 'button', class: 'secondary bulk-clear', onclick: () => clearBulkSelection(table) },
      spriteIcon('icon-close')),
    el('span', { class: 'bulk-count' }),
    actions);

  // Under the table rather than above it. Above, it came in with the first tick
  // and pushed the table down under the pointer that had just ticked a row, which
  // the maintainer asked to be rid of on 2026-12-06. A long table keeps it in view
  // all the same, because it floats at the window's foot while the card reaches
  // past it (see .bulk-bar). After the page steps where there are any, because it
  // stands in for them while rows are ticked; a pager made later goes in directly
  // after the table, so it still ends up before the bar.
  const steps = anchor.nextElementSibling?.classList.contains('pager') ? anchor.nextElementSibling : null;
  (steps ?? anchor).after(bar);
  actionLines.observe(actions);

  return bar;
}

/** Unticks every row of a table: the bar's own way out. */
function clearBulkSelection(table) {
  for (const box of table.querySelectorAll('tbody .row-pick')) box.checked = false;

  table.querySelector('thead .pick-all')?.focus();
  refreshBulkBar(table);
}

/**
 * Puts the focus a table's bar had where the table begins, because the button it was on goes
 * with the bar, and a focus left on nothing starts the next Tab at the top of the page: on the
 * box that ticks every row, or where it has no row to tick on the heading over it - its card's,
 * or its screen's for a card that has none. The page stays where it is: whoever deleted what was
 * ticked at the foot of a list reads on there.
 */
function focusOverTheTable(table) {
  const all = table.querySelector('thead .pick-all');
  const heading = $('h2', table.closest('.card')) ?? $('h2', table.closest('.view'));

  if (!all) heading.tabIndex = -1;
  (all ?? heading).focus({ preventScroll: true });
}

/**
 * Says on a table's bar which of its rows are ticked, and tells whatever goes by them, as the
 * table's `whenTicked`. A table drawn again says so as well: its rows are new, and none is ticked.
 */
function refreshBulkBar(table) {
  const boxes = [...table.querySelectorAll('tbody .row-pick')];
  const picked = boxes.filter((box) => box.checked);
  const all = table.querySelector('thead .pick-all');

  if (all) {
    all.checked = boxes.length > 0 && picked.length === boxes.length;

    // Some but not all: neither ticked nor empty is the truth, and the browser
    // draws that third state itself.
    all.indeterminate = picked.length > 0 && picked.length < boxes.length;
  }

  table.whenTicked?.();

  const bar = bulkBarOf(table);
  if (!bar) return;

  if (!picked.length && bar.contains(document.activeElement)) focusOverTheTable(table);

  bar.classList.toggle('shown', picked.length > 0);
  bar.querySelector('.bulk-clear').setAttribute('aria-label', t('bulk.clear', 'Clear the selection'));
  bar.querySelector('.bulk-count').textContent = t('bulk.count', '{n} selected')
    .replace('{n}', String(picked.length));

  // What only some of them take says how many. What none does is not offered, and neither is what
  // is for one row while several are ticked.
  for (const { name, word, takes, alone } of forTicked(table)) {
    const button = bar.querySelector(`[data-for-ticked="${name}"]`);
    const taking = picked.filter((box) => takes(box.picks)).length;

    button.hidden = !taking || (alone && picked.length > 1);
    button.textContent = taking < picked.length ? `${word()} (${fmtCount(taking)})` : word();
  }

  keepOnOneLine($('.record-actions', bar));
}

/** Saves the ticked rows as a file, under the name of the list they are from. */
function saveTicked(picked, button, table) {
  return saveAsCSV(table, listCalled(table), tickedBoxes(table).map((box) => box.closest('tr')));
}

/**
 * Deletes what the ticked rows take, one after another.
 *
 * Sequentially, and through the ordinary single-row endpoint. There is no bulk
 * endpoint on purpose: each row goes through the same rules, ownership check and
 * audit entry as a single deletion, so a batch can never delete something the
 * reader could not have deleted on its own. Firing them all at once would race
 * for the same rows and, on SQLite, mostly queue behind each other anyway.
 *
 * A refusal partway does not stop the rest. Eight of ten deleted, with the two
 * refusals named, is more use than eight silently undone.
 */
async function deleteTicked(picked, button, table) {
  const shown = picked.slice(0, 5).map((item) => item.label);
  if (picked.length > shown.length) shown.push('…');

  const ok = await confirmDialog({
    title: t('bulk.title', 'Delete the selected rows?'),
    text: t('bulk.text', 'This cannot be undone.'),
    detail: shown.join(', '),
    confirmLabel: t('bulk.delete', 'Delete selected'),
  });

  if (!ok) return;

  const refused = [];
  let done = 0;

  for (const item of picked) {
    try {
      await api(item.path, { method: 'DELETE' });
      done += 1;
    } catch (err) {
      refused.push({ item, err });
    }
  }

  // Both, when some went and some did not: reporting only the refusals left the
  // rows that had gone unmentioned.
  const things = (picked[0].things ?? THINGS.rows)();

  if (done > 0) toast(fillIn(t('bulk.done', '{0} deleted: {1}'), [things, done]), 'ok');

  if (refused.length > 0) {
    const [{ item, err }] = refused;

    sayFailure(`${fillIn(t('bulk.refused', '{0} not deleted: {1}'), [things, refused.length])} – ${item.label}: ${err.message}`, err);
  }

  // One reload for the batch, along the row's own reload path: whatever a single
  // deletion refreshes is what a batch of them refreshes. A row that offers none
  // leaves it to its table.
  await (picked[0].after ?? table.readAgain)?.();
}
