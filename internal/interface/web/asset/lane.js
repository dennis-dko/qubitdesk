'use strict';

/*
 * What stands beside a list, or beside a form, to be picked: cards of names, each asking for
 * something. Where the window has no room beside it they stand over it, folded to their
 * headings.
 */

/**
 * A window with no room for a column beside a list, where app.css puts it over the list. Read
 * only as it changes: in Chromium a read between a change and its event takes the event away.
 */
const LANES_STACKED = window.matchMedia('(max-width: 1000px)');

/** Whether the window is one; see LANES_STACKED. */
let lanesAreStacked = false;

/**
 * One thing to pick: its icon and its name, what stands beside that, and what it `asks` for, in
 * the words of an address, which `pick` is handed once it is pressed.
 */
function lanePick(asks, { name, icon = null, beside = null }, pick) {
  return el('button', {
    type: 'button',
    class: 'lane-pick',
    'data-asks': asks,
    onclick: () => pick(asks),
  }, iconOf(icon), el('span', { class: 'lane-name', text: name }), beside);
}

/** How many records a thing to pick stands for, to stand `beside` its name: `counted` says a number of them in words. */
function laneCount(count, counted) {
  return el('span', { class: 'lane-count', title: counted(count), text: fmtCount(count) });
}

/**
 * A tree of things to pick: under each the ones below it, which fold away one by one or all at
 * once, and are still folded away on the next visit in this browser.
 */
class LaneTree {
  /**
   * Takes what is its own of a tree: the `list` it is drawn into, what the browser keeps it under
   * (`kept`), what is handed the query of a line that is pressed (`pick`), and in words what is
   * below an entry (`below`) and below every one (`belowEvery`), with what a press on the button
   * for all of them does (`foldEvery` and `unfoldEvery`).
   */
  constructor(its) {
    Object.assign(this, its);
  }

  /** The ids of the entries whose own are folded away. */
  get away() {
    return JSON.parse(rememberedHere(this.kept)) ?? [];
  }

  /**
   * Draws the tree under the lines that stand `over` it, the last of which stands for every entry.
   * Each line is what lanePick takes with what it `asks`, and an entry its `id` and `parentId`
   * besides; one whose parent is not among the entries stands at the top.
   */
  draw(over, entries) {
    const list = $(this.list);
    const backToTheLine = keepFocusIn(list);
    const { away } = this;

    const ids = new Set(entries.map(({ id }) => id));
    const under = (parent) => entries.filter(({ parentId }) => (ids.has(parentId) ? parentId : null) === parent);
    const holding = [...ids].filter((id) => under(id).length);

    list.replaceChildren(...over.map((line) => el('li', {},
      // Where one entry alone has others below it, its own button folds them all.
      this.line(line, line === over.at(-1) && holding.length > 1 ? this.foldButton('every', this.belowEvery(), holding) : null))),
    ...under(null).map((entry) => this.item(entry, under)));

    for (const id of holding) this.show(id, !away.includes(id));

    this.sayWhatFoldsEvery();
    backToTheLine();
  }

  /** An entry with the ones below it under it. */
  item(entry, under) {
    const below = under(entry.id);
    if (!below.length) return el('li', {}, this.line(entry));

    const list = el('ul', { class: 'lane-list', id: `${this.kept}-${entry.id}` }, ...below.map((each) => this.item(each, under)));
    const fold = this.foldButton(entry.id, fillIn(this.below(), [entry.name]), [entry.id]);
    fold.setAttribute('aria-controls', list.id);

    return el('li', {}, this.line(entry, fold), list);
  }

  /** What is pressed to pick a line, with the button that folds something on it, where there is one. */
  line({ asks, ...said }, fold = null) {
    const pick = lanePick(asks, said, this.pick);

    return fold ? el('div', { class: 'lane-row' }, pick, fold) : pick;
  }

  /** The button that folds what is below some entries, by what it is told apart by and called. */
  foldButton(folds, called, ids) {
    return el('button', {
      type: 'button',
      class: 'lane-fold',
      'aria-label': called,
      'data-fold': String(folds),
      onclick: (e) => this.fold(ids, e.currentTarget.getAttribute('aria-expanded') === 'true'),
    });
  }

  /** Folds what is below some entries away, or out again, and keeps it so for the next visit. */
  fold(ids, away) {
    const others = this.away.filter((id) => !ids.includes(id));

    rememberHere(this.kept, JSON.stringify(away ? [...others, ...ids] : others));
    for (const id of ids) this.show(id, !away);
    this.sayWhatFoldsEvery();
  }

  /** Shows what is below an entry, or puts it away. */
  show(id, out) {
    $(`[data-fold="${id}"]`, $(this.list)).setAttribute('aria-expanded', String(out));
    $(`#${this.kept}-${id}`).hidden = !out;
  }

  /** Says on the button that folds all of them whether one is out, and what a press does. */
  sayWhatFoldsEvery() {
    const [every, ...each] = $$('[data-fold]', $(this.list));
    if (every?.dataset.fold !== 'every') return;

    const out = each.some((fold) => fold.getAttribute('aria-expanded') === 'true');

    every.setAttribute('aria-expanded', String(out));
    every.title = out ? this.foldEvery() : this.unfoldEvery();
  }
}

/** Marks what a screen is asked for among the things to pick on it. */
function markWhatIsPicked(screen, isAsked) {
  for (const pick of $$('.lane-pick', screen)) pick.setAttribute('aria-current', String(isAsked(pick.dataset.asks)));
}

/** Leaves of the things to pick on a card those whose names say the words typed over them. */
function narrowThePicks(card) {
  const words = folded($('.list-narrow input', card).value.trim());

  for (const line of $('.lane-list', card).children) {
    line.hidden = !folded($('.lane-name', line).textContent).includes(words);
  }
}

/**
 * Brings what was picked for into view where the lanes stand over it, folded away for that: a
 * tree of teams alone pushed the tickets off a telephone's screen. What was pressed goes out of
 * sight with its card, and the focus on it goes to the heading of what it brought.
 */
function seeWhatWasPicked(card) {
  if (!lanesAreStacked) return;

  const picked = document.activeElement.closest('.lane-side');

  foldTheLanes(true);
  if (picked) $('h2[tabindex="-1"]', card).focus({ preventScroll: true });
  card.scrollIntoView({ block: 'start' });
}

/** Folds the cards to pick from away, or out again. */
function foldTheLanes(away) {
  for (const card of $$('.lane-side > .fold-card')) card.open = !away;
}

/** What this browser remembers of a column the account has put away. */
function awayUnder(lane) {
  return `away_${lane.id}`;
}

/**
 * Puts the columns the account has put away out of sight, so that the list beside each has the
 * whole window, and says on each one's button what a press does. One is put away only where it
 * is a column: over the list it folds to its headings instead.
 */
function showTheLanes() {
  for (const turn of $$('.lane-turn')) {
    const lane = $(`#${turn.getAttribute('aria-controls')}`);
    const away = !lanesAreStacked && rememberedHere(awayUnder(lane)) !== null;
    const says = away ? t('column.show', 'Show column') : t('column.hide', 'Hide column');

    lane.hidden = away;
    turn.hidden = lanesAreStacked;
    turn.setAttribute('aria-expanded', String(!away));
    turn.setAttribute('aria-label', says);
    turn.title = says;
  }
}

/** Wires the cards to pick from, the box over the names on one that has it, and what puts a column away. */
function wireLanes() {
  for (const narrow of $$('.lane-side > .fold-card > .list-narrow')) {
    narrow.addEventListener('submit', (e) => e.preventDefault());
    narrow.addEventListener('input', () => narrowThePicks(narrow.parentElement));
  }

  for (const turn of $$('.lane-turn')) {
    turn.addEventListener('click', () => {
      const lane = $(`#${turn.getAttribute('aria-controls')}`);

      rememberHere(awayUnder(lane), lane.hidden ? null : 'yes');
      showTheLanes();
    });
  }

  const placeTheLanes = () => {
    lanesAreStacked = LANES_STACKED.matches;
    foldTheLanes(lanesAreStacked);
    showTheLanes();
  };

  placeTheLanes();
  LANES_STACKED.addEventListener('change', placeTheLanes);
}
