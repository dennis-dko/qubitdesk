'use strict';

/*
 * A list that shows what it is asked for: what stands beside it to be picked, the search for
 * words over it, its headings and its address.
 */

/** What a query asks for, as text that is the same for two asking the same, but for what is put `aside`. */
function askedFor(query, aside = []) {
  return [...new URLSearchParams(query)]
    .filter(([name, value]) => value && !aside.includes(name))
    .map((pair) => pair.join('='))
    .sort()
    .join('&');
}

/** How many records a breakdown counts. */
function countedIn(breakdown) {
  return breakdown.reduce((sum, { count }) => sum + count, 0);
}

/**
 * AskedList is a list of records the server finds for one query, the listing's own parameters.
 * Every way of asking puts its query in the place of the last one, and the line marked beside
 * the list, the words in its search, what it is called and its address are read off that query,
 * so that no two of them can say something different.
 *
 * Its parts are found on its place's screen by what they are: the search with its box `q`, the
 * table paged on the server, and in that table's card the heading, the sentence under it and the
 * button that looks for the words in every line.
 */
class AskedList {
  /**
   * Takes what is its own of a list:
   *
   * - `place`, where it is, and `path`, where its records are read;
   * - `opensWith`, the query it shows until it is asked for another, and `order`, what its
   *   records are in the order of until a heading says otherwise, with `falls` where the listing
   *   goes from the last to the first unless it is told which way round;
   * - `takes`, every parameter an address may ask it by;
   * - `lines`, what stands beside it to be picked, each with its `name` and the query it `asks`,
   *   and `by`, the parameter they are told apart by;
   * - `narrows`, what else a line can be narrowed by, each parameter with what a value of it is
   *   called;
   * - `row`, a record as a row under the headings, `counted`, how many there are in words, and
   *   `nothing`, why there is none;
   * - `read`, what reads the page and whatever stands beside it.
   */
  constructor(its) {
    Object.assign(this, { falls: false }, its);

    /** What it is asked for, or null for what it opens with. */
    this.asked = null;
  }

  get screen() { return $(`#view-${this.place}`); }

  get search() { return $('form:has(> .search-line)', this.screen); }

  get table() { return $('table[data-pager="server"]', this.screen); }

  get card() { return this.table.closest('.card'); }

  /** What it is asked for, without its order and its page. */
  get query() { return new URLSearchParams(this.asked ?? this.opensWith); }

  /** The line that stands for a value of what they are told apart by. */
  lineOf(value) {
    return value ? this.lines().find(({ asks }) => new URLSearchParams(asks).get(this.by) === value) : undefined;
  }

  /**
   * The line whose records it shows, all of them or narrowed, or in which it looks for words;
   * nothing where it is asked for anything further.
   */
  get line() {
    const { query, by } = this;
    const narrowed = ['q', ...Object.keys(this.narrows)];
    const lineFor = (aside) => this.lines().find(({ asks }) => askedFor(asks) === askedFor(query, aside));

    return lineFor(['q']) ?? lineFor(narrowed)
      ?? (askedFor(query, [by, ...narrowed]) ? undefined : this.lineOf(query.get(by)));
  }

  /** What it shows, in words: a line, or that it was searched for and in which line, and what narrows that. */
  get called() {
    const { line, query, narrows } = this;
    const own = new URLSearchParams(line?.asks);
    const names = Object.keys(narrows);
    const aLine = line && askedFor(own, names) === askedFor(query, names);
    const further = names.filter((name) => query.has(name) && query.get(name) !== own.get(name));

    return [aLine ? '' : t('search.found', 'Search result'), line?.name, ...further.map((name) => narrows[name](query.get(name)))]
      .filter(Boolean).join(' · ');
  }

  /**
   * Asks for what a query finds, or with null for what it opens with, from its first page on. An
   * order in it goes to the headings.
   */
  ask(query) {
    const asked = new URLSearchParams(query ?? '');

    if (asked.has('sort') || asked.has('order')) {
      sortLike(this.table, asked.get('sort') ?? this.order, asked.has('order') ? asked.get('order') === 'desc' : this.falls);
      asked.delete('sort');
      asked.delete('order');
    }

    this.asked = query === null || askedFor(asked) === askedFor(this.opensWith) ? null : asked.toString();
    firstPage(this.table);
    this.search.elements.q.value = asked.get('q') ?? '';
    this.mark();
  }

  /** Asks for something else and shows it. */
  show(query) {
    this.ask(query);

    return this.read().catch((err) => toastFailure(err));
  }

  /** Shows what was picked beside it. */
  pick(query) {
    seeWhatWasPicked(this.card);
    this.show(query);
  }

  /** Opens on what a query finds, from whatever screen is shown, at its top; see openTicketList. */
  open(query) {
    this.ask(query);
    switchView(this.place, { filled: true });
    window.scrollTo({ top: 0, left: 0, behavior: 'instant' });
    this.read().catch((err) => toastFailure(err));
    seeWhatWasPicked(this.card);
  }

  /** Shows what its address says, but for what it cannot be asked for; see showTicketsAt. */
  async showAt(said, how) {
    if (said === this.inTheAddress()) {
      switchView(this.place, how);

      return;
    }

    const taken = [...new URLSearchParams(said)].filter(([name, value]) => value && this.takes.includes(name));

    this.ask(taken.length ? new URLSearchParams(taken).toString() : null);

    const newest = beginLoad(this.screen);
    await this.read();
    if (newest()) switchView(this.place, { ...how, filled: true });
  }

  /**
   * Looks for words in the line marked, or in every one where none is, or it is to be `everywhere`.
   * What the line itself leaves out is found too, and without words that line is back.
   */
  lookFor(words, { everywhere = false } = {}) {
    const value = everywhere ? null : this.query.get(this.by);
    if (!words) return this.show(this.lineOf(value)?.asks ?? null);

    return this.show(new URLSearchParams({ ...(value ? { [this.by]: value } : {}), q: words }).toString());
  }

  /** What it is asked for in the order its headings stand for. */
  inOrder() {
    const { query } = this;

    for (const [name, value] of Object.entries(serverSort(this.table) ?? {})) query.set(name, value);

    return query;
  }

  /**
   * What it shows, as its address says it: nothing for the list as it opens, so that everything
   * there is, which is asked for with nothing too, is named by its order.
   */
  inTheAddress() {
    const query = this.inOrder();
    if (this.asked === null && !query.has('sort')) return '';

    if (!query.toString()) query.set('sort', this.order);

    return query.toString();
  }

  /**
   * Reads the page it is on and draws it, once what is read `beside` it is in; what the server
   * refuses is not asked for again, see loadTicketPage.
   */
  async readPage(beside = null) {
    const { table } = this;
    const [tbody] = table.tBodies;
    const newest = beginLoad(table);
    let page;

    try {
      [page] = await Promise.all([api(`${this.path}?${serverPageQuery(table, this.inOrder())}`), beside]);
    } catch (err) {
      if (err.status !== 400 || this.asked === null || !newest()) throw err;

      toastFailure(err);
      this.ask(null);
      await this.read();

      return;
    }

    if (!newest()) return;

    const headings = cellsOf(table.tHead.rows[0]);
    const total = page?.totalCount ?? 0;
    const backToTheRow = keepFocusIn(tbody);

    fillTable(tbody, (page?.items ?? []).map((record) => this.row(record, headings)), headings.length, this.nothing());
    pagedOnServer(table, total);
    backToTheRow();
    this.say(total);
    sayWhatIsAskedOf(this.place);
  }

  /**
   * Says over the list what it shows and how many that is, written only where that has changed,
   * because a screen reader reads it out.
   */
  say(total) {
    const over = $('.list-said > p', this.card);
    const said = `${this.called} · ${this.counted(total)}`;
    if (over.textContent !== said) over.textContent = said;

    $('[data-wider]', this.card).hidden = !(this.query.has('q') && this.query.has(this.by));
  }

  /** Marks the line it shows or looks for words in. */
  mark() {
    const asks = this.line?.asks;

    markWhatIsPicked(this.screen, (query) => query === asks);
  }

  /** Puts it back to how it opens, for whoever signs in next. */
  forget() {
    this.asked = null;
    $('.list-said > p', this.card).textContent = '';
    $('[data-wider]', this.card).hidden = true;
  }

  /** Wires its search and the steps through its pages. */
  wire() {
    const words = this.search.elements.q;

    SERVER_PAGE_LOADERS[this.table.id] = () => this.readPage().catch((err) => toastFailure(err));

    this.search.addEventListener('submit', (e) => {
      e.preventDefault();
      this.lookFor(words.value.trim());

      // Sent by its button or by Enter, rather than because the box was emptied.
      if (e.submitter) seeWhatWasPicked(this.card);
    });
    words.addEventListener('input', () => {
      if (!words.value && this.query.has('q')) this.search.requestSubmit();
    });

    // The button goes once it was pressed, and the focus to what it changed.
    $('[data-wider]', this.card).addEventListener('click', () => {
      $('h2', this.card).focus({ preventScroll: true });
      this.lookFor(this.query.get('q'), { everywhere: true });
    });
  }
}
