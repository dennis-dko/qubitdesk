'use strict';

/*
 * Where something stands in a formatted text: its lines, what they say, and the
 * places in them.
 *
 * A place is a line and how many signs into it - a line break counts as one, and
 * what only holds a cursor as none - rather than a node and an offset, so that a
 * line can be written anew under the places in it. A browser's own cursor is read
 * into one with placeOf and put back with pointAt.
 */

/** Whether words under some marks look the same as words under some others. */
function sameMarks(marks, others) {
  return MARK_ORDER.every((name) => (marks[name] || '') === (others[name] || ''));
}

/**
 * What a line says, as runs of signs under the same marks, a line break within it
 * being one of the signs, and a picture one that is a run of its own. The line break
 * at the end of a line only holds it open, and what holds the cursor says nothing.
 */
function runsOf(line) {
  const listing = line.localName === 'pre';
  const runs = [];
  let open = false;

  const add = (said, marks) => {
    if (!said) return;

    open = false;
    if (runs.length && !runs.at(-1).picture && sameMarks(runs.at(-1).marks, marks)) runs.at(-1).said += said;
    else runs.push({ said, marks });
  };

  const read = (node, marks) => {
    for (const child of node.childNodes) {
      if (child.nodeType === Node.TEXT_NODE) {
        add(child.data.replace(NOT_TEXT, '').replace(/[\t\n]/g, (sign) => (listing ? sign : ' ')), marks);
        if (child.data) open = false;
      } else if (child.localName === 'br') {
        add('\n', marks);
        open = true;
      } else if (child.localName === 'img') {
        runs.push({ said: PICTURE_SIGN, marks, picture: child });
        open = false;
      } else if (child.nodeType === Node.ELEMENT_NODE) {
        read(child, listing ? marks : marksIn(child, marks));
      }
    }
  };

  read(line, {});

  return open ? cutRuns(runs, 0, signsIn(runs) - 1) : runs;
}

/** How many signs some runs have. */
function signsIn(runs) {
  return runs.reduce((sum, { said }) => sum + said.length, 0);
}

/** The part of some runs between two places of them. */
function cutRuns(runs, from, to = Infinity) {
  let at = 0;

  return runs.flatMap((run) => {
    const said = run.said.slice(Math.max(from - at, 0), Math.max(to - at, 0));
    at += run.said.length;

    return said ? [{ ...run, said }] : [];
  });
}

/** What some runs say in words alone, a picture by those that stand for it. */
function wordsOfRuns(runs) {
  return runs.map(({ said, picture }) => (picture ? pictureWords(picture) : said)).join('');
}

/**
 * Writes a line anew from its runs: a listing in words alone, and in any other with
 * the marks. A space no browser shows - at an end of the line, or beside another - is
 * written as one they all do, and a line that says nothing, or ends in a line break,
 * is held open by one more. A picture moves into the line as the element it is, so
 * that none is loaded again for a change beside it.
 */
function writeRuns(line, runs) {
  const listing = line.localName === 'pre';
  const said = listing ? wordsOfRuns(runs) : runs.map((run) => run.said).join('');
  const shown = said.replace(/^ | $| (?=\n)|(?<=[ \n]) /g, '\u00A0');
  let under = {};
  let at = 0;

  line.replaceChildren(listing ? said : '');

  for (const run of listing ? [] : runs) {
    const part = shown.slice(at, at + run.said.length);
    at += part.length;

    for (const piece of part.split(/(\n)/).filter(Boolean)) {
      holderIn(line, run.marks, under).append(run.picture ?? (piece === '\n' ? el('br') : piece));
      under = run.marks;
    }
  }

  if (!said || said.endsWith('\n')) line.append(el('br'));
  line.normalize();
}

/**
 * Runs something comes to stand beside: behind them with -1, before them with 0. The
 * space a line ends in is written as one that does not break, because no browser
 * shows another there, and between two words it is a plain one again.
 */
function runsBeside(runs, end) {
  const met = runs.at(end);

  return runs.map((run) => (run === met ? { ...run, said: run.said.replace(end ? /\u00A0$/ : /^\u00A0/, ' ') } : run));
}

/**
 * Makes the space before a place a plain one where a browser has typed it between two
 * words by itself; see runsBeside. In two steps, because a cursor behind a sign that is
 * replaced goes before it.
 */
function loosenSpace({ line, at }) {
  const said = runsOf(line).map((run) => run.said).join('');
  const [node, offset] = pointAt({ line, at });

  if (/^\S\u00A0\S$/.test(said.slice(at - 2, at + 1)) && node.data?.[offset - 1] === '\u00A0') {
    node.insertData(offset - 1, ' ');
    node.deleteData(offset, 1);
  }
}

/** The lines of a text, or of a part of it. */
function linesIn(node) {
  return node.matches?.(TEXT_LINES) ? [node] : [...node.querySelectorAll(TEXT_LINES)];
}

/** An empty line. */
function blankLine() {
  return el('p', {}, el('br'));
}

/** The place at the end of a line. */
function endOf(line) {
  return { line, at: signsIn(runsOf(line)) };
}

/**
 * The place in a text a browser's own is: in a line, or for one between two lines,
 * the start of the next, or the end of the last where none follows.
 */
function placeOf(text, node, offset) {
  const inside = (node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement).closest(TEXT_LINES);
  const range = document.createRange();

  if (inside && text.contains(inside)) {
    const walker = document.createTreeWalker(inside, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
    let at = 0;

    range.setStart(inside, 0);
    range.setEnd(node, offset);

    while (walker.nextNode() && range.intersectsNode(walker.currentNode)) {
      const { currentNode: before } = walker;

      if (before.nodeType === Node.TEXT_NODE) at += before.data.slice(0, before === node ? offset : Infinity).replace(NOT_TEXT, '').length;
      else if (before.matches('br, img')) at += 1;
    }

    return { line: inside, at: Math.min(at, endOf(inside).at) };
  }

  range.setStart(node, offset);

  const lines = linesIn(text);
  const next = lines.find((line) => range.comparePoint(line, 0) > 0);

  return next ? { line: next, at: 0 } : endOf(lines.at(-1));
}

/** Where a browser puts its cursor for a place: behind the sign before it, so that what is typed goes on with that. */
function pointAt({ line, at }) {
  const walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
  let left = at;

  while (walker.nextNode()) {
    const node = walker.currentNode;

    if (node.nodeType === Node.TEXT_NODE) {
      if (left <= node.length) return [node, left];
      left -= node.length;
    } else if (node.matches('br, img')) {
      if (!left) return [node.parentNode, [...node.parentNode.childNodes].indexOf(node)];
      left -= 1;
    }
  }

  return [line, line.childNodes.length];
}

/** What stands between two places, as a browser's own range. */
function rangeBetween(from, to) {
  const range = document.createRange();

  range.setStart(...pointAt(from));
  range.setEnd(...pointAt(to));

  return range;
}

/** Whether nothing is selected between two places, because they are one. */
function isBare(from, to) {
  return from.line === to.line && from.at === to.at;
}

/** The lines a selection is in. One it only reaches the start of is none of them. */
function linesBetween(text, from, to) {
  const lines = linesIn(text);
  const touched = lines.slice(lines.indexOf(from.line), lines.indexOf(to.line) + 1);

  return touched.length > 1 && !to.at ? touched.slice(0, -1) : touched;
}

/** The cell a line of a text stands in, or null. */
function cellAround(text, line) {
  const cell = line.closest('td, th');

  return text.contains(cell) ? cell : null;
}

/** The entry of a list a line stands in, or null. */
function entryAround(line) {
  return line.parentElement.localName === 'li' ? line.parentElement : null;
}

/** Whether one more list, quote or table may stand in an element of a text; see DEEPEST_TEXT. */
function hasRoom(text, holder) {
  let depth = 0;
  for (let at = holder; at !== text; at = at.parentElement) depth += { li: 2, td: 2, th: 2, blockquote: 1 }[at.localName] ?? 0;

  return depth < DEEPEST_TEXT;
}

/**
 * The marks something typed at a place is under: those of the sign before it, or
 * at the start of a line of the one behind. A link ends where it ends, and what is
 * typed at either end of one is no part of it.
 */
function marksAt({ line, at }) {
  const runs = runsOf(line);
  const { marks = {} } = cutRuns(runs, Math.max(at - 1, 0), Math.max(at, 1))[0] ?? {};
  const goesOn = at > 0 && cutRuns(runs, at, at + 1)[0]?.marks.a === marks.a;

  return goesOn ? marks : { ...marks, a: '' };
}

/** The marks all the words of a selection are under, each with the value they share. */
function marksBetween(text, from, to) {
  if (isBare(from, to)) return marksAt(from);

  const runs = linesBetween(text, from, to).flatMap((line) => cutRuns(
    runsOf(line), line === from.line ? from.at : 0, line === to.line ? to.at : Infinity,
  )).filter(({ said }) => said.trim());

  return Object.fromEntries(MARK_ORDER.map((name) => {
    const value = runs[0]?.marks[name] || '';

    return [name, runs.every(({ marks }) => (marks[name] || '') === value) ? value : ''];
  }));
}

/** The link a place is in or at an end of, with its address and where it begins and ends, or nothing. */
function linkAround({ line, at }) {
  let start = 0;
  let link;

  for (const { said, marks } of runsOf(line)) {
    if (link?.address === marks.a && link?.to === start) link.to += said.length;
    else if (link && link.from <= at && at <= link.to) return link;
    else link = marks.a ? { address: marks.a, from: start, to: start + said.length } : undefined;

    start += said.length;
  }

  return link && link.from <= at && at <= link.to ? link : undefined;
}
