'use strict';

/*
 * A list that shows what it is asked for: what stands beside it to be picked, the search over it
 * with its criteria, its headings and its address.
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
 * Chooses a value in one of a search's criteria, and offers it for as long as it is asked for where
 * the box does not: several at once, or one that only a link or a chart asks for. `called` says one
 * of them in words.
 */
function chooseInPassing(select, value, called) {
  select.querySelector('[data-passing]')?.remove();

  if (value && ![...select.options].some((option) => option.value === value)) {
    select.append(el('option', { value, 'data-passing': '', text: value.split(',').map(called).join(', ') }));
  }

  select.value = value;
}

/** Shows the criteria of a search, or puts them away. */
function showTheCriteria(search, open) {
  $('.search-criteria', search).hidden = !open;
  $('[data-criteria]', search).setAttribute('aria-expanded', String(open));
}

/**
 * AskedList is a list of records the server finds for one query, the listing's own parameters.
 * Every way of asking puts its query in the place of the last one, and the line marked beside
 * the list, the words in its search, what it is called and its address are read off that query,
 * so that no two of them can say something different.
 *
 * Its parts are found on its place's screen by what they are: the search with its box `q` and the
 * boxes of its criteria, the table paged on the server, and in that table's card the heading, the
 * sentence under it and the button that looks for the words in every line.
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
   * - `offers`, the criteria of its search, which narrow a line as well: each parameter with the
   *   choices of the box that is named after it;
   * - `row`, a record as a row under the headings, `counted`, how many there are in words, and
   *   `nothing`, why there is none;
   * - `read`, what reads the page and whatever stands beside it.
   */
  constructor(its) {
    Object.assign(this, { falls: false, narrows: {}, offers: {} }, its);

    /** What it is asked for, or null for what it opens with. */
    this.asked = null;
  }

  get screen() { return $(`#view-${this.place}`); }

  get search() { return $('form:has(> .search-line)', this.screen); }

  get table() { return $('table[data-pager="server"]', this.screen); }

  get card() { return this.table.closest('.card'); }

  /** What it is asked for, without its order and its page. */
  get query() { return new URLSearchParams(this.asked ?? this.opensWith); }

  /** The parameters a line can be narrowed by. */
  get narrowing() { return [...Object.keys(this.narrows), ...Object.keys(this.offers)]; }

  /** The line that stands for a value of what they are told apart by. */
  lineOf(value) {
    return value ? this.lines().find(({ asks }) => new URLSearchParams(asks).get(this.by) === value) : undefined;
  }

  /**
   * The line whose records it shows, all of them or narrowed, or in which it looks for words -
   * where several could be, the one that says the most of what it is asked for; nothing where it
   * looks for words in every line, or is asked for anything further.
   */
  get line() {
    const { query, by } = this;
    const aside = ['q', ...this.narrowing];
    const own = ({ asks }) => [...new URLSearchParams(asks)];

    const [most] = this.lines()
      .filter((line) => (line.asks || !query.has('q')) && askedFor(line.asks, aside) === askedFor(query, aside)
        && own(line).every(([name, value]) => query.get(name) === value))
      .sort((a, b) => own(b).length - own(a).length);

    return most ?? (askedFor(query, [by, ...aside]) ? undefined : this.lineOf(query.get(by)));
  }

  /** What it shows, in words: a line, or that it was searched for and in which line, and what narrows that. */
  get called() {
    const { line, query, narrowing } = this;
    const own = new URLSearchParams(line?.asks);
    const aLine = line && askedFor(own, narrowing) === askedFor(query, narrowing);
    const further = narrowing.filter((name) => query.has(name) && query.get(name) !== own.get(name));

    return [aLine ? '' : t('search.found', 'Search result'), line?.name, ...further.map((name) => this.narrowedBy(name))]
      .filter(Boolean).join(' · ');
  }

  /** What it is narrowed by, in words: what is chosen of a criterion behind the name of its box. */
  narrowedBy(name) {
    const asked = this.query.get(name);
    if (this.narrows[name]) return this.narrows[name](asked);

    const box = this.search.elements[name].closest('label');

    return `${leadingText(box).trim()}: ${asked.split(',').map((value) => this.choiceCalled(name, value)).join(', ')}`;
  }

  /** A value of a criterion in words, as its box offers it. */
  choiceCalled(name, value) {
    return this.offers[name]().find((choice) => choice.value === value)?.label ?? `#${value}`;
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
   * What the line itself leaves out is found too, and without words that line is back. Either is
   * narrowed by the criteria chosen while those are on show: put away, they are asked for no
   * longer, because what cannot be seen would narrow a search without a word.
   */
  lookFor(words, { everywhere = false } = {}) {
    const { by, offers, search } = this;
    const value = everywhere ? null : this.query.get(by);
    const asks = new URLSearchParams(words ? { ...(value ? { [by]: value } : {}), q: words } : this.line?.asks ?? this.opensWith);

    if ($('.search-criteria:not([hidden])', search)) {
      for (const name of Object.keys(offers)) {
        const chosen = search.elements[name].value;

        if (chosen) asks.set(name, chosen);
        else asks.delete(name);
      }
    }

    return this.show(asks.toString());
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

    this.say(drawThePage(table, page, this.row, this.nothing()));
    sayWhatIsAskedOf(this.place);
  }

  /** Says over the list what it shows and how many that is, and offers to look for its words in every line. */
  say(total) {
    sayOverTheList(this.card, this.called, this.counted(total));

    $('[data-wider]', this.card).hidden = !(this.query.has('q') && this.query.has(this.by));
  }

  /** Marks the line it shows or looks for words in, and shows its criteria in their boxes. */
  mark() {
    const { line, query, search } = this;

    markWhatIsPicked(this.screen, (asks) => asks === line?.asks);

    for (const name of Object.keys(this.offers)) {
      chooseInPassing(search.elements[name], query.get(name) ?? '', (value) => this.choiceCalled(name, value));
    }
  }

  /** Fills the boxes of its criteria, once what they are filled from was read. */
  offer() {
    for (const [name, choices] of Object.entries(this.offers)) {
      fillSelect(this.search.elements[name], choices(), { placeholder: t('search.any', 'any'), labelKey: 'label', valueKey: 'value' });
    }

    this.mark();
  }

  /** Puts it back to how it opens, for whoever signs in next. */
  forget() {
    this.asked = null;
    $('.list-said > p', this.card).textContent = '';
    $('[data-wider]', this.card).hidden = true;
    if ($('.search-criteria', this.search)) showTheCriteria(this.search, false);
  }

  /** Wires its search and the steps through its pages. */
  wire() {
    const words = this.search.elements.q;

    SERVER_PAGE_LOADERS[this.table.id] = () => this.readPage().catch((err) => toastFailure(err));
    this.table.everyRow = () => everyRowFound(this.table, this.path, this.inOrder(), this.row);
    this.table.readAgain = this.read;

    this.search.addEventListener('submit', (e) => {
      e.preventDefault();
      this.lookFor(words.value.trim());

      // Sent by its button or by Enter, rather than because the box was emptied.
      if (e.submitter) seeWhatWasPicked(this.card);
    });
    words.addEventListener('input', () => {
      if (!words.value && this.query.has('q')) this.search.requestSubmit();
    });
    if ($('.search-criteria', this.search)) this.wireTheCriteria();

    // The button goes once it was pressed, and the focus to what it changed.
    $('[data-wider]', this.card).addEventListener('click', () => {
      $('h2', this.card).focus({ preventScroll: true });
      this.lookFor(this.query.get('q'), { everywhere: true });
    });
  }

  /** Wires the criteria of its search, each of which is asked for as it is chosen, and what resets them. */
  wireTheCriteria() {
    const { search } = this;
    const { q } = search.elements;
    const ask = () => this.lookFor(q.value.trim());

    $('[data-criteria]', search).addEventListener('click', () => showTheCriteria(search, $('.search-criteria', search).hidden));
    $('[data-clear]', search).addEventListener('click', () => {
      for (const name of Object.keys(this.offers)) search.elements[name].value = '';
      ask();
    });
    search.addEventListener('change', (e) => {
      if (e.target !== q) ask();
    });
  }
}
