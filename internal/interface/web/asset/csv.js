'use strict';

/*
 * A list as a file: what a table lists, saved as separated values for a spreadsheet or a
 * script to read.
 */

/**
 * One value of such a file, in quotes. What a spreadsheet would take for something it is not is
 * led by an apostrophe, which makes it text. A formula: lists hold what customers wrote, and a
 * subject that begins with an equals sign would be worked out on the computer of whoever opens
 * the file. And digits that are no figure: measured, a post code comes in without its first zero,
 * a telephone number without its plus, a number of sixteen digits with another at its end, and
 * 1-2 as a day in February.
 */
function csvValue(text) {
  const formula = /^[=+\-@]/.test(text) && !/^[+-]?[\d.,\s]+$/.test(text);
  const digits = /^(?:[+0]\d+|\d{16,}|\d+[-/:e]\d+)$/i.test(text);

  return `"${(formula || digits ? `'${text}` : text).replaceAll('"', '""')}"`;
}

/** A moment for a file: its day and its time where its reader is, as a spreadsheet of every region takes one. */
function momentInAFile(iso) {
  const { day, time } = dayAndTimeIn(iso, readerZone());

  return `${day} ${time}`;
}

/**
 * What a cell says in a file: what it shows, or what it holds as its data-in-file where a file is
 * to say more than there is room for, or say it so that it can be counted and sorted - a team with
 * those it stands under, a moment. The dash that is nothing on the screen is nothing here.
 */
function saidInAFile(cell) {
  const said = cell.dataset.inFile ?? shownText(cell).trim();

  return blankCell(said) ? '' : said;
}

/**
 * Every row a table lists, on every page and in the order it stands in: all that its search and
 * its filter leave of one paged in the browser, and all that is found for one paged on the
 * server, whose `everyRow` reads them anew.
 */
async function everyRowOf(table) {
  return table.everyRow ? table.everyRow() : listedRows(table, pagerOf(table));
}

/**
 * Saves some rows of a table, or every one it lists, as its cells read - all but the columns
 * that lead somewhere instead of saying something, and those its reader is not shown.
 */
async function saveAsCSV(table, name, rows = null) {
  // A spreadsheet opens a file with the sign its reader's region writes lists with, which is
  // a semicolon wherever a comma marks the decimals.
  const between = numberSeparators().decimal === ',' ? ';' : ',';
  const headings = cellsOf(table.tHead.rows[0]);
  const lines = [table.tHead.rows[0], ...(rows ?? await everyRowOf(table))]
    .map((row) => cellsOf(row).filter((_, column) => !headings[column].matches('.actions, [hidden]'))
      .map((cell) => csvValue(saidInAFile(cell))).join(between));

  // Its first sign says that it is UTF-8. Without it a spreadsheet reads an umlaut as two.
  saveBlob(new Blob([`\uFEFF${lines.join('\r\n')}\r\n`], { type: 'text/csv' }), `${name}-${todayISO()}.csv`);
}

/**
 * What a file of the list a table holds is called: what the table says as its `called`, or the
 * heading of its card, without how many it counts.
 */
function listCalled(table) {
  if (table.called) return table.called();

  const heading = $('h2', table.closest('.card'));

  return ($(':scope > [data-i18n]', heading) ?? heading).textContent.trim();
}

/** Wires every button that saves the list of its card as a file. */
function wireListFiles() {
  for (const button of $$('[data-csv]')) {
    const table = $('table', button.closest('.card'));

    button.addEventListener('click', () => turnOffWhile(button, () => saveAsCSV(table, listCalled(table)))
      .catch((err) => toastFailure(err)));
  }
}
