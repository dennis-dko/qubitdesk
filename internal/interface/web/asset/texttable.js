'use strict';

/*
 * A table in a formatted text: made, and given or taken a row or a column.
 *
 * A cell may cover several places of its table - many a one pasted from a document
 * does - so a row and a column are read off the grid of places rather than counted
 * in cells, and a cell reaching over a row that goes, or over where a new one is
 * put, becomes as much smaller or larger.
 */

/** The cell at each place of a table, by row and column. */
function gridOf(table) {
  const grid = [...table.rows].map(() => []);

  [...table.rows].forEach((row, y) => {
    let x = 0;

    for (const cell of row.cells) {
      while (grid[y][x]) x += 1;

      for (const places of grid.slice(y, y + cell.rowSpan)) {
        for (let i = x; i < x + cell.colSpan; i += 1) places[i] ??= cell;
      }
    }
  });

  return grid;
}

/** The table a line stands in, its grid, and the places its cell covers there. */
function cellPlace(text, line) {
  const cell = cellAround(text, line);
  const table = cell.closest('table');
  const grid = gridOf(table);
  const rows = [...grid.keys()].filter((y) => grid[y].includes(cell));

  return {
    table, grid, top: rows[0], bottom: rows.at(-1), left: grid[rows[0]].indexOf(cell), right: grid[rows[0]].lastIndexOf(cell),
  };
}

/** The start of a cell, for both ends of a selection. */
function startOfCell(cell) {
  const line = linesIn(cell)[0];

  return { from: { line, at: 0 }, to: { line, at: 0 } };
}

/** Puts an empty table in the place of what is selected, and the cursor into its first cell. */
function insertTable(text, from, to, rows, columns) {
  const given = document.createDocumentFragment();
  const table = el('table', {}, el('tbody', {}, ...Array.from({ length: rows }, () => el('tr', {},
    ...Array.from({ length: columns }, () => el('td', {}, blankLine()))))));

  given.append(table);
  insertInto(text, from, to, given);

  return startOfCell(table.rows[0].cells[0]);
}

/** Adds a row over the cell a place is in, or below it. Where the cell beside a new one heads its row, the new one does. */
function addRow(text, { line }, below) {
  const { table, grid, top, bottom, left } = cellPlace(text, line);
  const at = below ? bottom + 1 : top;
  const beside = grid[below ? bottom : top];
  const headed = beside.some((cell) => cell.localName === 'td');
  const reaching = new Set(beside.filter((cell, x) => grid[at - 1]?.[x] === grid[at]?.[x]));
  const open = [...beside.keys()].filter((x) => beside[x] && !reaching.has(beside[x]));
  const cells = open.map((x) => el(headed ? beside[x].localName : 'td', {}, blankLine()));
  const row = el('tr', {}, ...cells);

  if (below) table.rows[bottom].after(row);
  else table.rows[top].before(row);

  for (const cell of reaching) widenCell(cell, 'rowspan', 1);

  return startOfCell(cells[open.indexOf(left)]);
}

/** Adds a column before the cell a place is in, or behind it. In a row of headings the new cell is one. */
function addColumn(text, { line }, behind) {
  const { table, grid, top, left, right } = cellPlace(text, line);
  const at = behind ? right + 1 : left;
  const reaching = new Set();
  let first = null;

  [...table.rows].forEach((row, y) => {
    if (at && grid[y][at] && grid[y][at - 1] === grid[y][at]) {
      reaching.add(grid[y][at]);

      return;
    }

    const cell = el(grid[y].every((each) => each.localName === 'th') ? 'th' : 'td', {}, blankLine());
    const next = [...row.cells].find((each) => grid[y].indexOf(each) >= at);

    if (next) next.before(cell);
    else row.append(cell);

    if (y === top) first = cell;
  });

  for (const cell of reaching) widenCell(cell, 'colspan', 1);

  return startOfCell(first);
}

/**
 * Brings a table back into shape when a row or a column has gone, and answers where
 * to go on: at the start of a cell, its first where none is given. With one cell in
 * every row it is no table any more, and is its lines, as it is wherever it is read.
 */
function settleTable(table, cell) {
  fitRows(table.tBodies[0]);

  const left = startOfCell(cell ?? table.rows[0].cells[0]);

  if (!isTabular(table)) {
    const blocks = [...table.querySelectorAll('td, th')].flatMap(({ childNodes }) => [...childNodes]);

    table.replaceWith(...blocks.filter((block) => block === left.from.line || !isBlank(block)));
  }

  return left;
}

/**
 * Takes out the row a place is in. A cell reaching further down stays with the row
 * below, and the last row takes its table along.
 */
function removeRow(text, { line }) {
  const { table, grid, top, left } = cellPlace(text, line);
  const row = table.rows[top];
  const below = table.rows[top + 1];

  if (table.rows.length === 1) return removeTable(text, { line });

  for (const cell of new Set(grid[top])) {
    if (!(cell?.rowSpan > 1)) continue;

    if (cell.parentElement === row && below) {
      const behind = [...below.cells].find((each) => grid[top + 1].indexOf(each) > grid[top].indexOf(cell));

      if (behind) behind.before(cell);
      else below.append(cell);
    }

    widenCell(cell, 'rowspan', -1);
  }

  row.remove();

  const kept = gridOf(table);

  return settleTable(table, kept[Math.min(top, kept.length - 1)][left]);
}

/** Takes out the column a place is in. */
function removeColumn(text, { line }) {
  const { table, grid, top, left } = cellPlace(text, line);

  for (const cell of new Set(grid.map((places) => places[left]))) {
    if (cell?.colSpan > 1) widenCell(cell, 'colspan', -1);
    else cell?.remove();
  }

  const kept = gridOf(table)[top];

  return settleTable(table, kept[Math.min(left, kept.length - 1)]);
}

/** Takes out the table a place is in, an empty line in its place. */
function removeTable(text, { line }) {
  const table = cellAround(text, line).closest('table');
  const left = blankLine();

  if (isBlank(table.nextElementSibling)) table.nextElementSibling.remove();
  table.replaceWith(left);

  return { from: { line: left, at: 0 }, to: { line: left, at: 0 } };
}

/** Whether the first row of the table a place is in is one of headings. */
function hasHeadings(text, { line }) {
  return [...cellAround(text, line).closest('table').rows[0].cells].every((cell) => cell.localName === 'th');
}

/** Makes the first row of the table a place is in one of headings, or one like the others. */
function toggleHeadings(text, from, to) {
  const name = hasHeadings(text, from) ? 'td' : 'th';

  for (const cell of [...cellAround(text, from.line).closest('table').rows[0].cells]) {
    const made = el(name, {}, ...cell.childNodes);

    for (const span of ['colspan', 'rowspan']) if (cell.hasAttribute(span)) made.setAttribute(span, cell.getAttribute(span));
    cell.replaceWith(made);
  }

  return { from, to };
}

/** Adds a row behind the last cell of a table, and goes to its first. */
function addRowBehind(text, place) {
  const made = addRow(text, place, true);

  return besideCell(text, place, 1) ?? made;
}

/** The place in the next cell of a table, or in the one before, or nothing at its end. */
function besideCell(text, { line }, step) {
  const cell = cellAround(text, line);
  const cells = [...cell.closest('table').querySelectorAll('td, th')];
  const next = cells[cells.indexOf(cell) + step];

  return next && startOfCell(next);
}
