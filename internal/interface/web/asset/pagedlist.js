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
 * Says over the list a card holds what it shows, where that has a name, and how many records
 * that is. Written only where it has changed, because a screen reader reads it out.
 */
function sayOverTheList(card, shown, counted) {
  const over = $('.list-said > p', card);
  const said = [shown, counted].filter(Boolean).join(' · ');

  if (over.textContent !== said) over.textContent = said;
}

/** How many records a page holds where all of them are read, the most the server answers with. */
const WHOLE_PAGE = 200;

/**
 * Reads every record a query finds, a page at a time, and answers each as the `row` a list
 * draws of it - once, although one moved between two pages meanwhile.
 */
async function everyRowFound(table, path, query, row, beside = () => null) {
  const headings = cellsOf(table.tHead.rows[0]);
  const rows = new Map();
  let page = 0;
  let total;

  do {
    page += 1;
    query.set('limit', String(WHOLE_PAGE));
    query.set('page', String(page));

    const { items = [], totalCount = 0 } = await api(`${path}?${query}`) ?? {};
    const known = await beside(items);

    for (const record of items) rows.set(record.id, row(record, headings, known));
    total = totalCount;
  } while (page * WHOLE_PAGE < total);

  return [...rows.values()];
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
   *   order they are in until a heading says another; words among it are looked for beside those
   *   of its filter;
   * - `row`, a record as a row under the headings, with what was read `beside` the records of
   *   the page for all of them.
   */
  constructor(its) {
    Object.assign(this, { beside: () => null }, its);
  }

  get table() { return $(`#table-${this.name}`); }

  get card() { return this.table.closest('.card'); }

  get narrow() { return $('.list-narrow', this.card); }

  /** The words its filter holds. */
  get words() { return this.narrow.elements.q.value.trim(); }

  /** Where it says how many records there are. */
  get said() { return $('.beside-count', this.card); }

  /** What it asks for: what it is a list of, narrowed by its filter and in the order of its headings, the page not. */
  get query() {
    const { table, words } = this;
    const { sort, order, q, ...asked } = this.asks();
    const sought = [q, words].filter(Boolean).join(' ');
    if (!serverSort(table)) sortLike(table, sort, order === 'desc');

    return new URLSearchParams({ ...asked, ...sought ? { q: sought } : {}, ...serverSort(table) });
  }

  /** Reads the page it is on and draws it, for whoever may read its records. */
  async read() {
    const { card, table } = this;

    card.hidden = !can(this.reads);
    if (card.hidden) return;

    const newest = beginLoad(table);
    const page = await api(`${this.path}?${serverPageQuery(table, this.query)}`);
    const beside = await this.beside(page?.items ?? []);
    if (!newest()) return;

    this.say(drawThePage(table, page, (record, headings) => this.row(record, headings, beside),
      t('faq.empty', 'Nothing found.')));
  }

  /** Says how many records there are, and offers the filter where there are enough of them. */
  say(total) {
    this.narrow.hidden = !this.words && total <= PAGE_SIZES[0];
    this.said.textContent = total ? `(${fmtCount(total)})` : '';
  }

  /** Reads it again from its first page on, as for a filter that was changed. */
  readAnew() {
    firstPage(this.table);
    SERVER_PAGE_LOADERS[this.table.id]();
  }

  /** Empties it, with what was asked of it: for another record, and for whoever signs in next. */
  forget() {
    emptyTheList(this.table);
    this.narrow.reset();
    this.said.textContent = '';
  }

  /** Wires the steps through its pages, and its filter. */
  wire() {
    const { table, narrow } = this;
    const again = () => this.read().catch((err) => toastFailure(err));
    const narrowed = () => this.readAnew();
    let typing;

    SERVER_PAGE_LOADERS[table.id] = again;
    table.everyRow = () => everyRowFound(table, this.path, this.query, this.row, this.beside);
    table.readAgain = again;

    narrow.addEventListener('submit', (e) => { e.preventDefault(); narrowed(); });
    narrow.elements.q.addEventListener('input', () => {
      clearTimeout(typing);
      typing = setTimeout(narrowed, 300);
    });
  }
}
