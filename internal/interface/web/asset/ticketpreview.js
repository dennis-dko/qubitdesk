'use strict';

/*
 * How a ticket began, read in the ticket list without opening the ticket: its
 * first article, folded out under its line by the arrow at the line's end.
 */

/**
 * What is folded out in the list, by the ticket's id: the row its first article
 * stands in, or null while the article is on its way.
 */
const previewsOut = new Map();

/** What a ticket's first article is called: by its arrow, and by the box its text scrolls in. */
function previewName(ticket) {
  return fillIn(t('ticket.previewOf', 'First article of {0}'), [ticketName(ticket.number)]);
}

/** The cell at the end of a ticket's line, with the arrow that folds its first article out and away. */
function previewCell(ticket) {
  return el('td', { class: 'actions' }, el('button', {
    type: 'button',
    class: 'lane-fold',
    title: t('ticket.preview', 'First article'),
    'aria-label': previewName(ticket),
    'aria-controls': `ticket-preview-${ticket.id}`,
    'aria-expanded': String(Boolean(previewsOut.get(ticket.id))),
    'data-preview': String(ticket.id),
    onclick: () => foldPreview(ticket),
  }));
}

/**
 * Folds a ticket's first article out, or away again - one still on its way as
 * well, whose answer then draws nothing. It is not marked read by this: the list
 * would stop calling a ticket new that nobody has opened.
 */
async function foldPreview(ticket) {
  const { id } = ticket;

  if (previewsOut.has(id)) {
    dropPreview(id);
    sayWhatIsOut(id);

    return;
  }

  previewsOut.set(id, null);
  let articles;

  try {
    articles = await api(`/tickets/${id}/articles`);
  } catch (err) {
    if (previewsOut.get(id) !== null) return;

    dropPreview(id);
    toastFailure(err);

    return;
  }

  // Given up meanwhile, or asked for again and there already.
  if (previewsOut.get(id) !== null) return;

  redrawable(`ticketPreview:${id}`, () => drawPreview(ticket, articles.items[0]));
  previewsOut.get(id).scrollIntoView({ block: 'nearest' });
}

/** Draws a ticket's first article under the ticket's line; a ticket merged into another has none left. */
function drawPreview(ticket, article) {
  const line = $(`#table-tickets [data-preview="${ticket.id}"]`).closest('tr');
  const facts = article ? [
    [t('article.from', 'From'), article.from || article.authorName || '–'],
    [t('field.recipient', 'To'), article.to],
    [t('field.cc', 'Cc'), article.cc],
    [t('field.subject', 'Subject'), article.subject],
  ].filter(([, said]) => said) : [];

  const text = el('div', { class: 'ticket-article-body', tabindex: 0, role: 'region', 'aria-label': previewName(ticket) });

  if (article) showArticleText(text, article, shelfOf(ticket));
  else showText(text, t('ticket.noArticle', 'This ticket has no articles.'));

  const row = el('tr', { class: 'ticket-preview', id: `ticket-preview-${ticket.id}` },
    el('td', { colspan: line.cells.length }, el('div', { class: 'ticket-preview-sheet' },
      el('dl', { class: 'ticket-facts' },
        ...facts.flatMap(([word, said]) => [el('dt', { text: word }), el('dd', { text: said })])), text)));

  previewsOut.get(ticket.id)?.remove();
  previewsOut.set(ticket.id, row);
  line.after(row);
  sayWhatIsOut(ticket.id);
}

/** Says on a ticket's arrow whether its first article is out, and at the list's lower edge whether more is below. */
function sayWhatIsOut(id) {
  const arrow = $(`#table-tickets [data-preview="${id}"]`);

  arrow.setAttribute('aria-expanded', String(Boolean(previewsOut.get(id))));
  markScrollEdge(arrow.closest('.table-wrap'));
}

/** Takes away what is folded out for a ticket, or is on its way to be. */
function dropPreview(id) {
  previewsOut.get(id)?.remove();
  previewsOut.delete(id);
  stopRedrawing(`ticketPreview:${id}`);
}

/**
 * Remembers what is folded out in the list and how far each text was scrolled,
 * which taking it out of the document forgets, and hands back how it is put under
 * the tickets' new lines. A ticket no longer listed takes its first article along.
 */
function keepPreviews(list) {
  const scrolled = [...previewsOut].map(([id, row]) => [id, row, row && $('.ticket-article-body', row).scrollTop]);

  return () => {
    for (const [id, row, top] of scrolled) {
      const line = $(`[data-preview="${id}"]`, list)?.closest('tr');

      if (!line) {
        dropPreview(id);
      } else if (row) {
        line.after(row);
        $('.ticket-article-body', row).scrollTop = top;
      }
    }
  };
}
