'use strict';

/*
 * The files of a ticket in one list, whichever article each of them came with.
 */

/**
 * Lists the files of a ticket's articles, those of the latest article first, each with the
 * way to its article. One is opened among all of them, and those that are ticked are saved
 * together.
 */
function drawTicketFiles(ticket, articles) {
  const table = $('#table-ticket-file');
  const headings = cellsOf(table.tHead.rows[0]);
  const shelf = shelfOf(ticket);
  const filed = articles.map(filesOf);
  const every = [...filed].reverse().flat();
  const rows = articles.map((article, place) => filed[place].map((file) => {
    const row = el('tr', {}, ...cellsUnder(headings, {
      file: () => el('td', {}, fileMark(shelf, file, every, { sized: false })),
      size: () => el('td', { text: fmtFileSize(file.size) }),
      created: () => el('td', { text: fmtMoment(file.came) }),
      article: () => el('td', {}, wayToArticle($('#ticket-conversation'), article, place + 1)),
    }));

    row.picks = { ...file, label: file.filename };

    return row;
  })).reverse().flat();

  fillTable(table.tBodies[0], rows, headings.length, t('ticket.noFile', 'No attachments yet.'));
  countOnTheTab(table, rows.length);
}

/** Empties the list: for another ticket, and for whoever signs in next. */
function forgetTicketFiles() {
  const table = $('#table-ticket-file');

  emptyTheList(table);
  countOnTheTab(table, null);
}

/** Says what the files that are ticked are for. */
function wireTicketFiles() {
  $('#table-ticket-file').forTicked = [{
    name: 'download',
    word: () => t('ticket.filesTogether', 'Bulk download'),
    kind: '',
    takes: () => true,
    run: (files, button) => turnOffWhile(button, () => saveFiles(shelfOf(openTicketShown), files)),
  }];
}
