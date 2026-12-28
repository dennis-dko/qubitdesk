'use strict';

/*
 * What the screen of one record is made of, whichever kind of record it is: its facts,
 * each under the word for it and in the group it belongs to, and what can be done with
 * it, on one line.
 */

/** One fact of a record, its value under the word for it, or null where there is no value to show. */
function recordFact(term, ...said) {
  const value = said.filter((part) => part !== null && part !== undefined && part !== '');

  return value.length ? el('div', {}, el('dt', { text: term }), el('dd', {}, ...value)) : null;
}

/** A fact with a line of its own, for a value that is seldom short. */
function longFact(term, ...said) {
  const fact = recordFact(term, ...said);
  fact?.classList.add('long');

  return fact;
}

/**
 * The facts that belong together, under what they have in common - which folds them away where
 * the group `folds` - or null where none of them has a value.
 */
function factGroup(heading, facts, { folds = false } = {}) {
  const held = facts.filter(Boolean);
  if (!held.length) return null;

  const said = el('h3', { text: heading });
  const list = el('dl', { class: 'record-facts' }, ...held);

  return folds
    ? el('details', { class: 'record-group', open: true }, el('summary', {}, said), list)
    : el('div', { class: 'record-group' }, said, list);
}

/**
 * Keeps what can be done with a record on one line. What the line has no room for waits
 * behind a ⋯ at its end, the last of it first, in the menu a table's row keeps its own
 * in - as a line that presses the button it stands for, because the button is where
 * whatever changes its word or takes it away finds it.
 */
function keepOnOneLine(line) {
  const actions = $$(':scope > button:not(.row-more)', line);
  const offered = actions.filter((action) => !action.hidden);
  const focused = line.contains(document.activeElement) ? document.activeElement : null;
  let behind = [];

  if (rowMenuOpen && line.contains(rowMenuOpen.menu)) closeRowMenu();

  const lay = (folded) => {
    behind = folded;
    for (const action of actions) action.classList.toggle('behind', behind.includes(action));
    for (const part of $$(':scope > :is(.row-more, .row-menu)', line)) part.remove();
    if (behind.length) line.append(...rowMenu(line, behind.map(standIn), $('h2', line.closest('.record-head')).textContent));
  };

  lay([]);
  while (line.scrollWidth > line.clientWidth && behind.length < offered.length) lay(offered.slice(-behind.length - 1));

  // Whoever stood on the ⋯, or on a button that is behind it now, stands on the new one.
  if (focused && (!focused.isConnected || behind.includes(focused))) $('.row-more', line)?.focus({ preventScroll: true });
}

/** The line in the menu that stands for a button the line of actions has no room for. */
function standIn(button) {
  return el('button', {
    class: button.classList.contains('danger') ? 'link danger' : 'link',
    'data-action': button.dataset.action,
    'data-for': button.id,
    text: button.textContent,
    onclick: () => button.click(),
  });
}

/** Has every line of actions laid out again whenever it is given another width, which it is as its screen is shown as well. */
function wireRecordActions() {
  const watch = new ResizeObserver((lines) => {
    for (const { target } of lines) keepOnOneLine(target);
  });

  for (const line of $$('.record-actions')) watch.observe(line);
}
