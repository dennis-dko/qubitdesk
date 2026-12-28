'use strict';

/*
 * How a ticket began, read in the ticket list without opening the ticket: its
 * first article, folded out under its line by the arrow at the line's end.
 */

/** What a ticket's first article is called: by its arrow, and by the box its text scrolls in. */
function previewName(ticket) {
  return fillIn(t('ticket.previewOf', 'First article of {0}'), [ticketName(ticket.number)]);
}

/**
 * The cell at the end of a ticket's line, with the arrow that folds its first article out
 * and away. It is not marked read by this: the list would stop calling a ticket new that
 * nobody has opened.
 */
function previewCell(ticket) {
  return foldOutCell('table-tickets', ticket.id, {
    title: t('ticket.preview', 'First article'),
    name: previewName(ticket),
    read: async () => (await api(`/tickets/${ticket.id}/articles`)).items[0],
    draw: (article) => drawPreview(ticket, article),
  });
}

/** What stands under a ticket's line of its first article; a ticket merged into another has none left. */
function drawPreview(ticket, article) {
  const facts = article ? [
    [t('article.from', 'From'), article.from || article.authorName || '–'],
    [t('field.recipient', 'To'), article.to],
    [t('field.cc', 'Cc'), article.cc],
    [t('field.subject', 'Subject'), article.subject],
  ].filter(([, said]) => said) : [];

  const text = el('div', { class: 'ticket-article-body', tabindex: 0, role: 'region', 'aria-label': previewName(ticket) });

  if (article) showArticleText(text, article, shelfOf(ticket));
  else showText(text, t('ticket.noArticle', 'This ticket has no articles.'));

  return [
    el('dl', { class: 'ticket-facts' }, ...facts.flatMap(([word, said]) => [el('dt', { text: word }), el('dd', { text: said })])),
    text,
  ];
}
