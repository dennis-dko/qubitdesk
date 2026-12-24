'use strict';

/*
 * A list as a file: what a table lists, saved as separated values for a spreadsheet or a
 * script to read.
 */

/**
 * One value of such a file, in quotes. What a spreadsheet would take for a formula is led by
 * an apostrophe, which makes it text: lists hold what customers wrote, and a subject that
 * begins with an equals sign would be worked out on the computer of whoever opens the file.
 */
function csvValue(text) {
  const formula = /^[=+\-@]/.test(text) && !/^[+-]?[\d.,\s]+$/.test(text);

  return `"${(formula ? `'${text}` : text).replaceAll('"', '""')}"`;
}

/**
 * Saves what a table lists: all that its search and its filter leave, on every page and in
 * the order it stands in, as its cells read.
 */
function saveAsCSV(table, name) {
  // A spreadsheet opens a file with the sign its reader's region writes lists with, which is
  // a semicolon wherever a comma marks the decimals.
  const between = numberSeparators().decimal === ',' ? ';' : ',';
  const lines = [table.tHead.rows[0], ...listedRows(table, pagerOf(table))]
    .map((row) => cellsOf(row).map((cell) => csvValue(shownText(cell).trim())).join(between));

  // Its first sign says that it is UTF-8. Without it a spreadsheet reads an umlaut as two.
  saveBlob(new Blob([`\uFEFF${lines.join('\r\n')}\r\n`], { type: 'text/csv' }), `${name}-${todayISO()}.csv`);
}
