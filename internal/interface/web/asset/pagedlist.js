'use strict';

/*
 * A list the server finds, sorts and counts, a page of it at a time: the page as it is drawn,
 * and a card holding such a list of what belongs to something else.
 */

/**
 * Draws the page of records the server answered, each as a `row` under the headings, and
 * answers how many there are altogether. The focus goes back to the record it was on, because
 * a list is drawn anew by itself as well.
 */
function drawThePage(table, page, row, nothing) {
  const headings = cellsOf(table.tHead.rows[0]);
  const total = page?.totalCount ?? 0;
  const backToTheRow = keepFocusIn(table.tBodies[0]);

  // A record's number stands under the installation's own word for one.
  for (const heading of headings.filter(({ dataset }) => dataset.hook)) {
    heading.firstChild.data = configValue(heading.dataset.hook) || t('field.number', 'Number');
  }

  fillTable(table.tBodies[0], (page?.items ?? []).map((record) => row(record, headings)), headings.length, nothing);
  pagedOnServer(table, total);
  backToTheRow();

  return total;
}

/**
 * PagedList is a card holding such a list. Its heading says how many records there are, and the
 * filter over the table, a list-narrow with its box `q`, is there once they are more than a page
 * can hold at the least, as over every other table.
 */
class PagedList {
  /**
   * Takes what is its own of a list:
   *
   * - `name`, what its table is called behind "table-", and `reads`, the right its reader needs,
   *   without which the card is not there;
   * - `path`, where its records are read, and `asks`, what they are asked for there by, with the
   *   order they are in until a heading says another;
   * - `row`, a record as a row under the headings, with what was read `beside` the records of
   *   the page for all of them.
   */
  constructor(its) {
    Object.assign(this, { beside: () => null }, its);
  }

  get table() { return $(`#table-${this.name}`); }

  get card() { return this.table.closest('.card'); }

  get narrow() { return $('.list-narrow', this.card); }

  /** Reads the page it is on and draws it, for whoever may read its records. */
  async read() {
    const { card, table, narrow } = this;

    card.hidden = !can(this.reads);
    if (card.hidden) return;

    const { sort, order, ...asked } = this.asks();
    const words = narrow.elements.q.value.trim();
    if (!serverSort(table)) sortLike(table, sort, order === 'desc');

    const query = new URLSearchParams({ ...asked, ...words ? { q: words } : {}, ...serverSort(table) });
    const newest = beginLoad(table);
    const page = await api(`${this.path}?${serverPageQuery(table, query)}`);
    const beside = await this.beside(page?.items ?? []);
    if (!newest()) return;

    const total = drawThePage(table, page, (record, headings) => this.row(record, headings, beside),
      t('faq.empty', 'Nothing found.'));

    narrow.hidden = !words && total <= PAGE_SIZES[0];
    $('.beside-count', card).textContent = total ? `(${fmtCount(total)})` : '';
  }

  /** Empties it, with what was asked of it: for another record, and for whoever signs in next. */
  forget() {
    emptyTheList(this.table);
    this.narrow.reset();
    $('.beside-count', this.card).textContent = '';
  }

  /** Wires the steps through its pages, and its filter. */
  wire() {
    const { table, narrow } = this;
    const again = () => this.read().catch((err) => toastFailure(err));
    const narrowed = () => { firstPage(table); again(); };
    let typing;

    SERVER_PAGE_LOADERS[table.id] = again;

    narrow.addEventListener('submit', (e) => { e.preventDefault(); narrowed(); });
    narrow.elements.q.addEventListener('input', () => {
      clearTimeout(typing);
      typing = setTimeout(narrowed, 300);
    });
  }
}
