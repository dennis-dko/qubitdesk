'use strict';

/*
 * What stands beside a list, or beside a form, to be picked: cards of names, each asking for
 * something. Where the window has no room beside it they stand over it, folded to their
 * headings.
 */

/** Where the lanes stand under each other, as app.css puts them. */
const LANES_STACKED = window.matchMedia('(max-width: 1000px)');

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
  if (!LANES_STACKED.matches) return;

  const picked = document.activeElement.closest('.lane-side');

  foldTheLanes(true);
  if (picked) $('h2[tabindex="-1"]', card).focus({ preventScroll: true });
  card.scrollIntoView({ block: 'start' });
}

/** Folds the cards to pick from away, or out again. */
function foldTheLanes(away) {
  for (const card of $$('.lane-side > .fold-card')) card.open = !away;
}

/** Wires the cards to pick from, and the box over the names on one that has it. */
function wireLanes() {
  for (const narrow of $$('.lane-side > .fold-card > .list-narrow')) {
    narrow.addEventListener('submit', (e) => e.preventDefault());
    narrow.addEventListener('input', () => narrowThePicks(narrow.parentElement));
  }

  foldTheLanes(LANES_STACKED.matches);
  LANES_STACKED.addEventListener('change', () => foldTheLanes(LANES_STACKED.matches));
}
