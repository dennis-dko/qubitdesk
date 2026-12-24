'use strict';

/*
 * How a formatted text is changed: what each tool of the editor, each key and each
 * paste does to the elements a text is made of.
 *
 * The browsers' own commands are not used. Each writes a list, a highlight or a
 * line in the middle its own way, some with styles the page's policy refuses, and
 * what they leave behind is another text once it is saved. What is left to the
 * browser is what all of them do alike: typing and deleting within a line.
 *
 * Everything here keeps a text in the one shape formattedText writes it in. The
 * text, an entry of a list, a quote and a cell of a table hold blocks, and words
 * stand in a line - a paragraph, a heading, a listing - and nowhere else. Each
 * change is asked for with the two places something is selected between, see
 * textplace.js, and answers the two it leaves.
 */

/** Changes the marks of the words between two places. A listing's have none. */
function changeMarks(text, from, to, change) {
  for (const line of linesBetween(text, from, to)) {
    if (line.localName === 'pre') continue;

    const runs = runsOf(line);
    const start = line === from.line ? from.at : 0;
    const end = line === to.line ? to.at : Infinity;

    writeRuns(line, [
      ...cutRuns(runs, 0, start),
      ...cutRuns(runs, start, end).map((run) => ({ ...run, marks: change(run.marks) })),
      ...cutRuns(runs, end),
    ]);
  }

  return { from, to };
}

/** The marks some marks are with one of them set, or taken away with an empty value. Nothing stands both above and below a line. */
function withMark(marks, name, value) {
  const other = { sub: 'sup', sup: 'sub' }[name];

  return { ...marks, ...(other && value ? { [other]: '' } : {}), [name]: value };
}

/** Puts the words between two places under a mark, or takes it off them with an empty value. */
function setMark(text, from, to, name, value) {
  return changeMarks(text, from, to, (marks) => withMark(marks, name, value));
}

/**
 * Makes the words between two places a link, or none with an empty address. With
 * nothing selected it is the link at the cursor that changes, and where there is
 * none the address is written as one.
 */
function setLink(text, from, to, address) {
  if (!isBare(from, to)) return setMark(text, from, to, 'a', address);

  const link = linkAround(from);

  if (link) {
    setMark(text, { line: from.line, at: link.from }, { line: from.line, at: link.to }, 'a', address);

    return { from, to };
  }

  const words = addressSaid(address).replace(/^(mailto|tel):/i, '');
  const end = address ? insertWords(from, words, { ...marksAt(from), a: address }) : from;

  return { from: end, to: end };
}

/** Takes the formatting off a selection: its marks but the links, and what its lines are drawn as. */
function clearFormatting(text, from, to) {
  changeMarks(text, from, to, ({ a }) => ({ a }));
  alignLines(text, from, to, '');

  return setLineKind(text, from, to, 'p');
}

/** Writes a line as another kind of one, in its place. */
function rewriteLine(line, name) {
  const made = el(name, name !== 'pre' && line.className ? { class: line.className } : {});

  writeRuns(made, runsOf(line));
  line.replaceWith(made);

  return made;
}

/** Makes the lines of a selection paragraphs, headings of a level, words under a picture, or a listing, which has words where a picture stood. */
function setLineKind(text, from, to, name) {
  const places = { from: { ...from }, to: { ...to } };

  for (const line of linesBetween(text, from, to)) {
    if (line.localName === name) continue;

    const moved = [places.from, places.to].filter((place) => place.line === line);
    if (name === 'pre') for (const place of moved) place.at = wordsOfRuns(cutRuns(runsOf(line), 0, place.at)).length;

    const made = rewriteLine(line, name);
    for (const place of moved) place.line = made;
  }

  return places;
}

/** Sets how the lines of a selection stand: in the middle, to the right, to both sides, or to the left, said as nothing. */
function alignLines(text, from, to, alignment) {
  for (const line of linesBetween(text, from, to)) {
    if (alignment && line.localName !== 'pre') line.className = `align-${alignment}`;
    else line.removeAttribute('class');
  }

  return { from, to };
}

/**
 * Makes the lines of a selection entries of a list of a kind, or where all of them
 * are, lines of no list. A line in a list of the other kind turns that list.
 */
function toggleList(text, from, to, kind) {
  const lines = linesBetween(text, from, to);
  const listed = lines.every((line) => entryAround(line)?.parentElement.localName === kind);

  for (const line of lines) {
    const list = entryAround(line)?.parentElement;

    if (listed) {
      while (entryAround(line)) outdentEntry(entryAround(line));
    } else if (list && list.localName !== kind) {
      list.replaceWith(el(kind, {}, ...list.childNodes));
    } else if (!list && hasRoom(text, line.parentElement)) {
      const above = line.previousElementSibling;
      const below = line.nextElementSibling;
      const entry = el('li');

      if (above?.localName === kind) above.append(entry);
      else line.before(el(kind, {}, entry));

      entry.append(line);
      if (below?.localName === kind) {
        entry.after(...below.childNodes);
        below.remove();
      }
    }
  }

  return { from, to };
}

/** The lists somebody begins by writing the sign of their first entry at the start of a line. */
const LIST_STARTS = new Map([['-', 'ul'], ['*', 'ul'], ['1.', 'ol']]);

/** The kind of list a space typed at a place begins, or nothing. */
function listBegunAt(text, { line, at }) {
  const said = cutRuns(runsOf(line), 0, at).map((run) => run.said).join('');

  return line.localName === 'p' && !entryAround(line) && hasRoom(text, line.parentElement) ? LIST_STARTS.get(said) : undefined;
}

/** Makes a line the first entry of a list, without the sign before the place, which asked for it. */
function beginList(text, { line, at }, kind) {
  const start = { line, at: 0 };

  removeBetween(text, start, { line, at });

  return toggleList(text, start, start, kind);
}

/** The entries a selection is in, but for those inside another of them, which go where that one goes. */
function entriesBetween(text, from, to) {
  const entries = [...new Set(linesBetween(text, from, to).map(entryAround))].filter(Boolean);

  return entries.filter((entry) => !entries.some((other) => other !== entry && other.contains(entry)));
}

/** Whether an entry can go into the one above it. */
function canIndent(text, entry) {
  return Boolean(entry?.previousElementSibling) && hasRoom(text, entry.previousElementSibling);
}

/** Moves the entries of a selection into the ones above them. */
function indentEntries(text, from, to) {
  for (const entry of entriesBetween(text, from, to)) {
    if (!canIndent(text, entry)) continue;

    const above = entry.previousElementSibling;
    const kind = entry.parentElement.localName;

    if (above.lastElementChild.localName !== kind) above.append(el(kind));
    above.lastElementChild.append(entry);
  }

  return { from, to };
}

/** Moves the entries of a selection a level out, one of the outermost out of its list. */
function outdentEntries(text, from, to) {
  for (const entry of entriesBetween(text, from, to)) outdentEntry(entry);

  return { from, to };
}

/**
 * Moves an entry a level out: into the list around its own, or out of lists
 * altogether. The entries under it go on under it, as they would be read.
 */
function outdentEntry(entry) {
  const list = entry.parentElement;
  const outer = list.parentElement;
  const below = [...list.children].slice([...list.children].indexOf(entry) + 1);

  if (outer.localName === 'li') {
    const last = entry.lastElementChild;

    if (below.length && last?.localName === list.localName) last.append(...below);
    else if (below.length) entry.append(el(list.localName, {}, ...below));

    entry.append(...[...outer.children].slice([...outer.children].indexOf(list) + 1));
    outer.after(entry);
  } else {
    if (below.length) list.after(el(list.localName, {}, ...below));
    list.after(...entry.childNodes);
    entry.remove();
  }

  if (!list.hasChildNodes()) list.remove();
}

/** The blocks a selection is in, side by side in the one element that holds them all. */
function blocksBetween(text, from, to) {
  const lines = linesBetween(text, from, to);
  let holder = lines[0].parentElement;

  while (holder !== text && !(holder.matches('li, td, th, blockquote') && lines.every((line) => holder.contains(line)))) {
    holder = holder.parentElement;
  }

  return [...holder.children].filter((block) => lines.some((line) => block.contains(line)));
}

/** Puts what is selected into a quote, or where all of it is in one, takes it out. */
function toggleQuote(text, from, to) {
  const blocks = blocksBetween(text, from, to);
  const quote = blocks[0].parentElement.closest('blockquote');

  if (quote && text.contains(quote)) {
    liftOut(quote, [...quote.children].filter((child) => blocks.some((block) => child.contains(block))));
  } else if (hasRoom(text, blocks[0].parentElement)) {
    const made = el('blockquote');
    blocks[0].before(made);
    made.append(...blocks);
  }

  return { from, to };
}

/** Takes blocks out of a quote, what stands below them in it going on in a quote of its own. */
function liftOut(quote, blocks) {
  const below = [...quote.children].slice([...quote.children].indexOf(blocks.at(-1)) + 1);

  if (below.length) quote.after(el('blockquote', {}, ...below));
  quote.after(...blocks);
  if (!quote.hasChildNodes()) quote.remove();
}

/** Puts words at a place, under the marks of what they go on with, and answers the place behind them. */
function insertWords(place, said, marks = marksAt(place)) {
  const { line, at } = place;
  const runs = runsOf(line);

  writeRuns(line, [...runsBeside(cutRuns(runs, 0, at), -1), { said, marks }, ...runsBeside(cutRuns(runs, at), 0)]);

  return { line, at: at + said.length };
}

/**
 * Where a selection ends that something is put in the place of. Whole lines that
 * reach the start of the next one leave that line as it is.
 */
function endReplaced(text, from, to) {
  if (from.at || to.at || from.line === to.line) return to;

  const lines = linesIn(text);

  return endOf(lines[lines.indexOf(to.line) - 1]);
}

/**
 * Takes out what stands between two places, and answers the place that is left.
 * What is left of the last line goes on in the first - but not out of a cell: a
 * cell stays, whatever is taken out of it, and its table while a part of it is
 * left.
 */
function removeBetween(text, from, to) {
  const head = cutRuns(runsOf(from.line), 0, from.at);
  const rest = cutRuns(runsOf(to.line), to.at);

  if (from.line === to.line) {
    if (from.at < to.at) writeRuns(from.line, [...head, ...rest]);

    return from;
  }

  const lines = linesIn(text);

  if (from.line === lines[0] && !from.at && to.line === lines.at(-1) && !rest.length) {
    text.replaceChildren(blankLine());

    return { line: text.firstElementChild, at: 0 };
  }

  const cells = [cellAround(text, from.line), cellAround(text, to.line)];
  const tables = cells.map((cell) => cell?.closest('table'));

  for (const node of text.querySelectorAll('*')) {
    if (!text.contains(node) || !standsBetween(node, from.line, to.line)) continue;

    const cell = node.closest('td, th');

    if (!tables.includes(node.closest('table')) || (cell !== node && cells.includes(cell))) node.remove();
    else if (cell === node) node.replaceChildren(blankLine());
  }

  if (cells[0] === cells[1]) {
    writeRuns(from.line, [...runsBeside(head, -1), ...runsBeside(rest, 0)]);
    takeOut(text, to.line, from.line);
  } else {
    writeRuns(from.line, head);
    writeRuns(to.line, rest);
  }

  return from;
}

/** Whether an element stands wholly between two lines. */
function standsBetween(node, first, last) {
  return Boolean(first.compareDocumentPosition(node) & Node.DOCUMENT_POSITION_FOLLOWING) && !first.contains(node)
    && Boolean(last.compareDocumentPosition(node) & Node.DOCUMENT_POSITION_PRECEDING) && !node.contains(last);
}

/**
 * Takes out a line whose words went on in another, with what it leaves empty. What
 * else stood in its entry of a list goes along, or it would be an entry of its own
 * with nothing to say.
 */
function takeOut(text, line, into) {
  let holder = line.parentElement;

  line.remove();
  if (holder.localName === 'li' && !holder.contains(into)) into.after(...holder.childNodes);

  while (holder !== text && !holder.hasChildNodes()) {
    const above = holder.parentElement;
    holder.remove();
    holder = above;
  }
}

/** Goes on in a line with the words of another, and answers the place they meet at. */
function joinLines(text, first, second) {
  const place = endOf(first);

  writeRuns(first, [...runsBeside(runsOf(first), -1), ...runsBeside(runsOf(second), 0)]);
  takeOut(text, second, first);

  return place;
}

/** The rule next to a line, above it with -1 and below it with 1, where no other line comes before one, and no cell ends. */
function ruleBeside(text, line, side) {
  const stops = [...text.querySelectorAll(`${TEXT_LINES}, hr`)];
  const next = stops[stops.indexOf(line) + side];

  return next?.localName === 'hr' && cellAround(text, next) === cellAround(text, line) ? next : null;
}

/**
 * What the key that deletes backwards does with a selection, or at the start of a
 * line. Whole lines go as lines; the first line of an entry leaves its list, and
 * of a quote the quote; a line with an empty one above it takes its place; and any
 * other goes on where the one above it ends.
 */
function deleteBackward(text, from, to) {
  if (!isBare(from, to)) return deleteSelected(text, from, to);

  const { line } = from;
  const holder = line.parentElement;
  const above = line.previousElementSibling;
  let left = { line, at: 0 };

  if (!above) {
    if (holder.localName === 'li') outdentEntry(holder);
    else if (holder.localName === 'blockquote') liftOut(holder, [line]);
    else left.line = rewriteLine(line, 'p');

    left.line.removeAttribute('class');
  } else if (ruleBeside(text, line, -1)) {
    ruleBeside(text, line, -1).remove();
  } else if (above.localName === 'table') {
    if (!endOf(line).at) line.remove();
    left = endOf(linesIn(above).at(-1));
  } else if (above.matches(TEXT_LINES) && !endOf(above).at) {
    above.remove();
  } else {
    left = joinLines(text, linesIn(above).at(-1), line);
  }

  return { from: left, to: left };
}

/** What the key that deletes forwards does with a selection, or at the end of a line, as deleteBackward does at the start of the next. */
function deleteForward(text, from, to) {
  if (!isBare(from, to)) return deleteSelected(text, from, to);

  const { line } = from;
  const lines = linesIn(text);
  const below = lines[lines.indexOf(line) + 1];

  if (ruleBeside(text, line, 1)) {
    ruleBeside(text, line, 1).remove();
  } else if (below && cellAround(text, below) === cellAround(text, line)) {
    if (from.at || line.nextElementSibling !== below) {
      joinLines(text, line, below);
    } else {
      line.remove();

      return { from: { line: below, at: 0 }, to: { line: below, at: 0 } };
    }
  }

  return { from, to };
}

/** Deletes what is selected. Whole lines go as lines, where the ones around them stand side by side. */
function deleteSelected(text, from, to) {
  const end = endReplaced(text, from, to);
  const left = removeBetween(text, from, end);

  if (end !== to && left.line.parentElement === to.line.parentElement) {
    left.line.remove();

    return { from: to, to };
  }

  return { from: left, to: left };
}

/**
 * What Enter does: a new line below, the rest of this one in it. In a list that is
 * a new entry, and an empty one leaves its list, as an empty last line leaves its
 * quote; behind a heading, or the words under a picture, comes plain text, and a
 * listing goes on in its next line.
 * At the start of a table or a listing nothing can be written above, it is a line
 * there, which no other key would make.
 */
function breakLineAt(text, from, to) {
  const place = removeBetween(text, from, endReplaced(text, from, to));
  const { line, at } = place;
  const holder = line.parentElement;
  const listed = holder.localName === 'li';
  const runs = runsOf(line);
  const end = signsIn(runs);
  const heading = line.localName !== 'p';
  const block = line.closest('pre, table');

  if (!at && text.contains(block) && linesIn(block)[0] === line && (block.previousElementSibling?.matches('pre, table, hr') ?? true)) {
    const above = blankLine();
    block.before(above);

    return { from: { line: above, at: 0 }, to: { line: above, at: 0 } };
  }

  if (line.localName === 'pre') {
    const next = insertWords(place, '\n');

    return { from: next, to: next };
  }

  if (!end && listed && holder.firstElementChild === line) {
    outdentEntry(holder);
  } else if (!end && listed) {
    holder.after(el('li', {}, ...[...holder.children].slice([...holder.children].indexOf(line))));
  } else if (!end && holder.localName === 'blockquote' && holder.lastElementChild === line) {
    liftOut(holder, [line]);
  } else if (!at && end && heading && !listed) {
    line.before(blankLine());
  } else {
    const next = el(heading && at === end ? 'p' : line.localName, line.className ? { class: line.className } : {});

    writeRuns(line, cutRuns(runs, 0, at));
    writeRuns(next, cutRuns(runs, at));
    line.after(next);

    if (listed) holder.after(el('li', {}, ...[...holder.children].slice([...holder.children].indexOf(next))));

    return { from: { line: next, at: 0 }, to: { line: next, at: 0 } };
  }

  return { from: { line, at: 0 }, to: { line, at: 0 } };
}

/**
 * Puts another text in the place of what is selected. Its first paragraph goes on
 * in the line it is put into and the rest of that line behind its last; entries go
 * into a list of their kind one by one; and where only words can stand, only its
 * words are put in.
 */
function insertInto(text, from, to, given) {
  const place = removeBetween(text, from, endReplaced(text, from, to));
  const { line, at } = place;
  const plain = (block) => block?.localName === 'p' && !block.className;

  if (cellAround(text, line)) {
    for (const table of given.querySelectorAll('table')) table.replaceWith(...linesIn(table));
  }

  const blocks = [...given.children];
  let end = place;

  if (line.localName === 'pre') {
    end = insertWords(place, linesIn(given).map((each) => wordsOfRuns(runsOf(each))).join('\n'));
  } else if (blocks.length) {
    const runs = runsOf(line);
    const rest = el(line.localName, line.className ? { class: line.className } : {});
    const entry = entryAround(line);
    const last = blocks.at(-1);

    writeRuns(line, cutRuns(runs, 0, at));
    writeRuns(rest, cutRuns(runs, at));

    if (entry && blocks.length === 1 && last.localName === entry.parentElement.localName) {
      const below = [...entry.children].slice([...entry.children].indexOf(line) + 1);

      end = endOf(linesIn(last).at(-1));
      entry.after(...last.children);
      if (cutRuns(runs, at).length || below.length) end.line.closest('li').after(el('li', {}, rest, ...below));
      if (!at && entry.children.length === 1) entry.remove();
    } else {
      line.after(...blocks, rest);
      end = last.localName === 'hr' ? { line: rest, at: 0 } : endOf(linesIn(last).at(-1));

      if (plain(blocks[0])) {
        const met = joinLines(text, line, blocks[0]);
        if (last === blocks[0]) end = { line, at: met.at + end.at };
      } else if (!at) {
        line.remove();
      }

      if (plain(last)) joinLines(text, end.line, rest);
      else if (end.line !== rest && !endOf(rest).at) rest.remove();
    }
  }

  return { from: end, to: end };
}

/**
 * Puts in a text that was chosen rather than typed, which stands on lines of its own:
 * in the place of an empty line, or below everything the cursor is at the end of and
 * above everything it is at the start of - a whole list, or within one as an entry.
 * Within words, and in the place of a selection, it goes in as anything pasted does.
 */
function insertApart(text, from, to, given) {
  const { line, at } = from;
  const end = endOf(line).at;

  if (!isBare(from, to) || !end || (at && at < end)) return insertInto(text, from, to, given);

  const outermost = at ? 'lastElementChild' : 'firstElementChild';
  const room = blankLine();
  let block = line;

  while (block.parentElement !== text && !block.parentElement.matches('td, th') && block.parentElement[outermost] === block) {
    block = block.parentElement;
  }

  block[at ? 'after' : 'before'](block.localName === 'li' ? el('li', {}, room) : room);

  return insertInto(text, { line: room, at: 0 }, { line: room, at: 0 }, given);
}

/**
 * Brings a text back into shape after a change: a line to write in wherever there
 * is none, one below a last block no cursor could leave, and listings one under
 * another as the one they are read as. The places are moved with it.
 */
function settleText(text, ...places) {
  for (const holder of [text, ...text.querySelectorAll('li, td, th, blockquote')]) {
    if (!holder.querySelector(TEXT_LINES)) holder.append(blankLine());
  }

  for (const listing of text.querySelectorAll('pre + pre')) {
    const above = listing.previousElementSibling;
    const at = endOf(above).at + 1;

    writeRuns(above, [...runsOf(above), { said: '\n', marks: {} }, ...runsOf(listing)]);
    for (const place of places) if (place.line === listing) Object.assign(place, { line: above, at: at + place.at });
    listing.remove();
  }

  for (const line of linesIn(text)) {
    if (!line.textContent && !line.querySelector('br, img')) line.append(el('br'));
  }

  if (text.lastElementChild.matches('pre, blockquote, table, hr')) text.append(blankLine());
}

/**
 * Whether a text is still in the shape everything here keeps it in, asked after the
 * browser has changed it by itself: a word composed over several selected lines is
 * one it puts there without asking.
 */
function isSound(text) {
  const holds = (node, shape) => node.hasChildNodes()
    && [...node.childNodes].every((child) => child.nodeType === Node.ELEMENT_NODE && child.matches(shape) && isShaped(child));
  const isShaped = (node) => {
    if (node.hasAttribute('style')) return false;
    if (node.matches('ul, ol')) return holds(node, 'li');
    if (node.matches('table')) return holds(node, 'tbody');
    if (node.matches('tbody')) return holds(node, 'tr');
    if (node.matches('tr')) return holds(node, 'td, th');
    if (node.matches('li, td, th, blockquote')) return holds(node, `${TEXT_LINES}, ul, ol, blockquote, table, hr`);

    return [...node.childNodes].every((child) => child.nodeType === Node.TEXT_NODE
      || (child.matches('a, strong, em, u, s, sub, sup, code, span[class], mark, br, img[data-cid]') && isShaped(child)));
  };

  return holds(text, `${TEXT_LINES}, ul, ol, blockquote, table, hr`);
}

/** Reads a text out of shape again, as if it were pasted, and answers the place the cursor is at. */
function mendText(text, pictures, node, offset) {
  const sign = '\uE000';
  const range = document.createRange();

  range.setStart(node, offset);
  range.insertNode(document.createTextNode(sign));
  text.replaceChildren(formattedText(markupOf(text), pictures));

  for (const line of linesIn(text)) {
    const runs = runsOf(line);
    const at = runs.map(({ said }) => said).join('').indexOf(sign);
    if (at < 0) continue;

    writeRuns(line, [...cutRuns(runs, 0, at), ...cutRuns(runs, at + 1)]);

    return { line, at };
  }

  settleText(text);

  return endOf(linesIn(text).at(-1));
}
