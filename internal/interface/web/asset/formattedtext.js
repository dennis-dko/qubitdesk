'use strict';

/*
 * A formatted text on the page: how its markup becomes elements, how plain words
 * become a text, and what a text says without its formatting.
 *
 * The server writes every text anew before it keeps it, in the elements and class
 * names of internal/support/richtext. The page trusts that as little as markup
 * from anywhere else: it is read in a document of its own, where nothing runs and
 * nothing is fetched, and only what a text can hold is built again from it. So
 * what somebody pastes - from a page, a mail, a word processor - goes the same
 * way, by the server's rules, and looks in the editor as it will once it is saved.
 *
 * Shares one scope with app.js, as every script of the page does.
 */

/** What an element says about the words in it, by the element the page writes for it. */
const WORD_MARKS = {
  b: 'strong', strong: 'strong',
  i: 'em', em: 'em', cite: 'em', dfn: 'em', var: 'em',
  u: 'u', ins: 'u',
  s: 's', strike: 's', del: 's',
  sub: 'sub', sup: 'sup',
  code: 'code', kbd: 'code', samp: 'code', tt: 'code',
};

/** The elements words stand in, the outermost first. */
const MARK_ORDER = ['a', 'strong', 'em', 'u', 's', 'sub', 'sup', 'code', 'span', 'mark'];

/** The colours a word can have, by the name each is kept under, with what a mail program is told for it. */
const TEXT_TONES = {
  red: '#b42318', orange: '#b54708', green: '#067647', blue: '#175cd3', violet: '#6941c6', grey: '#475467',
};

/** The colours there can be behind a word, the first where a mark names none. */
const TEXT_GROUNDS = { yellow: '#fdf0a8', green: '#c8f0d5', blue: '#cfe2ff', red: '#fbd8d3' };

/** How a line can stand but to the left, which is said by saying nothing. */
const TEXT_ALIGNMENTS = ['center', 'right', 'justify'];

/** What is no part of a text: what a page runs, draws, embeds or asks for. */
const UNREAD_ELEMENTS = new Set([
  'script', 'style', 'title', 'template', 'noscript', 'iframe', 'noembed', 'noframes', 'object', 'applet',
  'svg', 'math', 'canvas', 'audio', 'video', 'map', 'select', 'datalist', 'textarea', 'progress', 'meter',
]);

/** The elements that stand on lines of their own. */
const LINE_ELEMENTS = new Set([
  'p', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'pre', 'listing', 'xmp', 'plaintext', 'blockquote',
  'ul', 'ol', 'menu', 'dir', 'li', 'dl', 'dt', 'dd', 'table', 'caption', 'tr', 'td', 'th',
  'div', 'section', 'article', 'header', 'footer', 'main', 'nav', 'aside', 'address', 'center', 'figure', 'figcaption',
  'fieldset', 'legend', 'form', 'details', 'summary', 'hgroup', 'dialog',
]);

/** The elements a line of a text is written in. */
const TEXT_LINES = 'p, h1, h2, h3, h4, h5, h6, pre, figcaption';

/** The characters that are no text: control characters but for tabs and line ends, what an editor holds its cursor with, and the sign that stands for a picture, see PICTURE_SIGN. */
const NOT_TEXT = /[\0-\x08\x0B-\x1F\x7F-\x9F\u200B\uFEFF\uFFFC]/g;

/** How deep lists, quotes and tables may stand in each other before one more is read as part of the last. */
const DEEPEST_TEXT = 16;

/** A document nobody sees, in which a copy of a text is changed without its pictures being loaded once more. */
const UNSEEN = document.implementation.createHTMLDocument('');

/** The declarations of an element's style attribute, by property: read as text, because nothing applies them here. */
function styleOf(node) {
  const said = {};

  for (const declaration of (node.getAttribute('style') ?? '').toLowerCase().split(';')) {
    const colon = declaration.indexOf(':');
    if (colon > 0) said[declaration.slice(0, colon).trim()] = declaration.slice(colon + 1).trim();
  }

  return said;
}

/** Whether an element is no part of a text, or hidden, as the line many a newsletter carries for the list of mails alone. */
function isUnread(node) {
  return UNREAD_ELEMENTS.has(node.localName) || node.hasAttribute('hidden') || Boolean(styleOf(node).display?.startsWith('none'));
}

/**
 * An address a link may lead to - a page, a mailbox or a telephone, whole - or
 * nothing. A script is none of them, and neither is a path, which would lead
 * somewhere else in every program that shows the text. The angle brackets of a
 * placeholder are escaped in it, as the server fills one there, and how long it is
 * counts with everything escaped.
 */
function linkAddress(written) {
  const address = (written ?? '').trim().replaceAll('<', '%3C').replaceAll('>', '%3E');
  const whole = /^(https?:\/\/[^\s/?#]|(mailto|tel):\s*[^\s?#])/i.test(address) && !/\p{Cc}/u.test(address);

  return whole && URL.canParse(address) && new URL(address).href.length <= 2000 ? address : '';
}

/** An address as somebody reads and writes it, the placeholders in it as they stand in a text. */
function addressSaid(address) {
  return address.replace(/%3C(QBD_\w+)%3E/gi, '<$1>');
}

/** The class of the colour a value is, among those a text can have, or nothing. */
function toneOf(value, colours) {
  const hex = (value ?? '').replace(/\s/g, '').replace(/^rgb\((\d+),(\d+),(\d+)\)$/, (whole, ...parts) =>
    `#${parts.slice(0, 3).map((part) => Number(part).toString(16).padStart(2, '0')).join('')}`);
  const name = Object.keys(colours).find((colour) => colours[colour] === hex.toLowerCase());

  return name ? `tone-${name}` : '';
}

/** The class of a colour an element has, among those a text can have, or nothing. */
function toneNamed(node, colours) {
  return Object.keys(colours).map((colour) => `tone-${colour}`).find((name) => node.classList.contains(name)) ?? '';
}

/** What the words in an element are under: what they were around it, and what it adds or takes away. */
function marksIn(node, around) {
  const marks = { ...around };
  const name = node.localName;
  const style = styleOf(node);

  if (name === 'sub' || name === 'sup') delete marks[name === 'sub' ? 'sup' : 'sub'];
  if (WORD_MARKS[name]) marks[WORD_MARKS[name]] = true;
  if (name === 'a') marks.a = linkAddress(node.getAttribute('href')) || marks.a;

  marks.span = toneOf(style.color ?? (name === 'font' ? node.getAttribute('color') : ''), TEXT_TONES)
    || (name === 'span' && toneNamed(node, TEXT_TONES)) || marks.span;
  marks.mark = toneOf(style['background-color'], TEXT_GROUNDS)
    || (name === 'mark' && (toneNamed(node, TEXT_GROUNDS) || `tone-${Object.keys(TEXT_GROUNDS)[0]}`)) || marks.mark;

  // A heading is heavy by itself, a table's as well, and a browser says so on one it copies.
  const weight = /^(h[1-6]|th)$/.test(name) ? undefined : style['font-weight'];
  if (weight === 'bold' || Number(weight) >= 600) marks.strong = true;
  else if (weight === 'normal' || Number(weight)) marks.strong = false;

  if (style['font-style'] === 'italic') marks.em = true;
  else if (style['font-style'] === 'normal') marks.em = false;

  const lines = `${style['text-decoration'] ?? ''} ${style['text-decoration-line'] ?? ''}`;
  if (lines.includes('underline')) marks.u = true;
  if (lines.includes('line-through')) marks.s = true;

  // A link is underlined anyway, and a mail program says so on many of them.
  if (marks.a) marks.u = false;

  return marks;
}

/** How what an element holds stands: as it says, or as what is around it. */
function alignmentIn(node, around) {
  const named = [...node.classList].find((name) => name.startsWith('align-'))?.slice('align-'.length);
  const said = styleOf(node)['text-align'] ?? named
    ?? (node.localName === 'center' ? 'center' : node.getAttribute('align')?.trim().toLowerCase());

  if (TEXT_ALIGNMENTS.includes(said)) return said;

  return said === 'left' || said === 'start' ? '' : around;
}

/** Whether a paragraph stands under the one above it without a space, as Outlook's do, and others' by their style. */
function standsClose(node) {
  if ([...node.classList].some((name) => name.startsWith('Mso'))) return true;

  const style = styleOf(node);
  const sides = (style.margin ?? '').split(/\s+/);
  const none = (length) => Number.parseFloat(length) < 0.1;

  return none(style['margin-top'] ?? sides[0]) && none(style['margin-bottom'] ?? sides[2] ?? sides[0]);
}

/** The cells of a table a page shows, row by row. */
function shownCells(table) {
  return [...table.rows].filter((row) => !isUnread(row)).map((row) => [...row.cells].filter((cell) => !isUnread(cell)));
}

/** Whether there is a word anywhere in an element, as a page shows it. */
function saysAnything(node) {
  return [...node.childNodes].some((child) => (child.nodeType === Node.TEXT_NODE ? child.data.trim()
    : child.nodeType === Node.ELEMENT_NODE && !isUnread(child) && saysAnything(child)));
}

/** Whether a table is one, rather than what a page or a mail is laid out with. */
function isTabular(table) {
  const rows = shownCells(table);

  if (['presentation', 'none'].includes(table.getAttribute('role')?.toLowerCase()) || table.querySelector('table')
    || !rows.some((cells) => cells.length > 1)) return false;

  const set = `${table.getAttribute('cellspacing') ?? ''}${table.getAttribute('cellpadding') ?? ''}`;
  const border = table.getAttribute('border')?.trim() ?? '';
  if (!set || (border && border !== '0')) return true;

  return rows.some((cells) => cells.filter(saysAnything).length > 1);
}

/** Has a cell cover some more places in one direction, colspan or rowspan, or fewer. */
function widenCell(cell, span, by) {
  const covered = Number(cell.getAttribute(span) ?? 1) + by;

  if (covered > 1) cell.setAttribute(span, String(covered));
  else cell.removeAttribute(span);
}

/**
 * Has the cells of a table cover the rows there are: one with no cell of its own,
 * because all that stand in it reach in from above, goes, and no cell goes on below
 * the last.
 */
function fitRows(body) {
  const rows = [...body.rows];

  for (const cell of body.querySelectorAll('[rowspan]')) {
    const y = rows.indexOf(cell.parentElement);
    const covered = rows.slice(y, y + cell.rowSpan).filter(({ cells }) => cells.length).length;

    widenCell(cell, 'rowspan', covered - cell.rowSpan);
  }

  for (const row of rows) if (!row.cells.length) row.remove();
}

/** Whether a line is an empty one, which is written with the line break that holds it open. */
function isBlank(line) {
  return line?.localName === 'p' && !line.textContent.replace(NOT_TEXT, '').trim() && !line.querySelector('img');
}

/** Takes the empty lines off the end of a listing, where the last block is one. */
function endListing(block) {
  if (block?.localName === 'pre') block.textContent = block.textContent.replace(/\n+$/, '');
}

/** The element the last words of a line stand in, or the line break or the picture at its end. */
function lastHolder(line) {
  let holder = line;
  while (holder.lastChild.nodeType === Node.ELEMENT_NODE && !holder.lastChild.matches('br, img')) holder = holder.lastChild;

  return holder;
}

/** TextReader walks markup and adds the lines, lists, quotes and tables it says to an element. */
class TextReader {
  constructor(into, pictures, depth = 0) {
    this.into = into;
    this.pictures = pictures;
    this.depth = depth;

    // The line words go on in, what it says so far, the marks the last of that is
    // under, and the space or the line breaks after it, each by its marks: they are
    // written once something follows them.
    this.line = null;
    this.said = '';
    this.under = {};
    this.space = null;
    this.breaks = [];

    // What the next line is: its element, how it stands, and whether it stands
    // apart from the line above, as a paragraph does, or close under it, as text
    // in a div does.
    this.next = 'p';
    this.align = '';
    this.apart = false;

    // The last block, while it is a line another may stand close under.
    this.close = null;
  }

  /** Reads everything an element holds. */
  read(node, marks) {
    for (const child of node.childNodes) {
      if (child.nodeType === Node.TEXT_NODE) this.say(child.data, marks);
      else if (child.nodeType === Node.ELEMENT_NODE) this.element(child, marks);
    }
  }

  element(node, around) {
    if (isUnread(node)) return;

    const name = node.localName;
    const marks = marksIn(node, around);
    const holds = this.depth < DEEPEST_TEXT;

    if (LINE_ELEMENTS.has(name)) this.finish();

    if (name === 'br') this.breakLine(around);
    else if (name === 'img') this.picture(node, marks);
    else if (name === 'hr') this.block(el('hr'));
    else if (/^(pre|listing|xmp|plaintext)$/.test(name)) this.listing(node);
    else if (/^(p|h[1-6]|figcaption)$/.test(name)) this.lines(node, marks, name, !standsClose(node));
    else if (/^(ul|ol)$/.test(name) && holds) this.list(node, marks);
    else if (name === 'blockquote' && holds) this.quote(node, marks);
    else if (name === 'table' && holds) this.table(node, marks);
    else if (LINE_ELEMENTS.has(name)) this.lines(node, marks, this.next, false);
    else this.read(node, marks);
  }

  /** Reads what stands on lines of its own. */
  lines(node, marks, next, apart) {
    const around = { next: this.next, align: this.align, apart: this.apart };
    Object.assign(this, { next, apart, align: alignmentIn(node, this.align) });
    this.read(node, marks);
    this.finish();
    Object.assign(this, around);
  }

  /** Adds words to the open line, any run of spaces and line ends in them as the one space a browser shows. */
  say(words, marks) {
    let shown = words.replace(NOT_TEXT, '').replace(/[ \t\n]+/g, ' ');
    if (!this.said || this.space || this.breaks.length) shown = shown.replace(/^ /, '');
    if (!shown) return;

    this.goOn();
    this.space = shown.endsWith(' ') ? marks : null;

    shown = shown.replace(/ $/, '');
    if (shown) this.holder(marks).append(shown);
    this.said += shown;
  }

  /** Adds a picture to the open line, or the words that stand for one the text has no file for. */
  picture(node, marks) {
    const shown = pictureFrom(node, this.pictures);

    if (!shown) {
      this.say(pictureWords(node), marks);

      return;
    }

    this.goOn();
    this.holder(marks).append(shown);
    this.said += PICTURE_SIGN;
  }

  /** Writes what was waiting for something to follow it: the line breaks, or the space. */
  goOn() {
    this.breakLines();
    if (this.space) this.holder(this.space).append(' ');
    this.space = null;
  }

  breakLine(marks) {
    this.open();
    this.space = null;
    this.breaks.push(marks);
  }

  /** Writes the line breaks that were waiting for what follows them. */
  breakLines() {
    for (const marks of this.breaks.splice(0)) this.holder(marks).append(el('br'));
  }

  /** Opens the next line where none is open. */
  open() {
    if (this.line) return;

    this.line = el(this.next, this.align ? { class: `align-${this.align}` } : {});
    this.under = {};
  }

  /** The element the next words go into, opening a line for them where none is open. */
  holder(marks) {
    this.open();

    const holder = holderIn(this.line, marks, this.under);
    this.under = marks;

    return holder;
  }

  /** Closes the open line. The line break at the end of one only holds it open; a second one is meant. */
  finish() {
    if (!this.line) return;

    if (this.said && this.breaks.length > 1) this.breakLines();

    const made = this.said.trim() ? this.line : el('p', {}, el('br'));
    Object.assign(this, { line: null, said: '', space: null, breaks: [] });
    this.block(made, this.next === 'p' && !this.apart);
  }

  /**
   * Adds a block under those read before it. Lines standing close are one
   * paragraph, and the empty line that sets two of them apart is the space there
   * is between two paragraphs anyway: kept, it would be twice the space. One under
   * a listing is the listing's, while another listing follows.
   */
  block(made, close = false) {
    this.finish();

    const empty = close && isBlank(made);
    const last = this.into.lastElementChild;

    if (empty && last?.localName === 'pre') {
      last.append('\n');

      return;
    }

    endListing(last);

    const above = this.close;
    this.close = close ? made : null;

    if (above && !empty) {
      if (isBlank(above)) {
        above.remove();
      } else if (close && made.className === above.className) {
        const end = lastHolder(above);
        if (end.lastChild.localName !== 'br') end.append(el('br'));
        above.append(...made.childNodes);
        this.close = above;

        return;
      }
    }

    this.into.append(made);
  }

  /** Reads preformatted words: their lines as they stand, and no marks. Two with nothing between them are one. */
  listing(node) {
    let said = '';
    const endLine = (own) => {
      if (own && said && !said.endsWith('\n')) said += '\n';
    };
    const read = (from) => {
      for (const child of from.childNodes) {
        if (child.nodeType === Node.TEXT_NODE) said += child.data;
        if (child.nodeType !== Node.ELEMENT_NODE || isUnread(child)) continue;

        const own = LINE_ELEMENTS.has(child.localName);
        endLine(own);
        if (child.localName === 'br') said += '\n';
        if (child.localName === 'img') said += pictureWords(child);
        read(child);
        endLine(own);
      }
    };

    read(node);
    said = said.replace(NOT_TEXT, '').replace(/[ \t\n]+$/, '');
    if (!said.trim()) said = '';

    const last = this.into.lastElementChild;
    if (last?.localName === 'pre') last.append(`\n${said}`);
    else if (said) this.block(el('pre', { text: said }));
  }

  /** Reads what an element holds into a holder of its own, a quote or a table's cell, and answers the holder. */
  within(holder, node, marks, depth) {
    const reader = new TextReader(holder, this.pictures, depth);

    reader.align = alignmentIn(node, '');
    reader.read(node, marks);
    reader.end();

    return holder;
  }

  /** Ends what is read into, without the empty lines an editor leaves around a text. */
  end() {
    this.finish();

    while (isBlank(this.into.firstElementChild)) this.into.firstElementChild.remove();
    while (isBlank(this.into.lastElementChild)) this.into.lastElementChild.remove();
    endListing(this.into.lastElementChild);
  }

  quote(node, marks) {
    const quote = this.within(el('blockquote'), node, marks, this.depth + 1);
    if (quote.hasChildNodes()) this.block(quote);
  }

  /**
   * Reads a list. What stands loose in one is an entry with what stands beside
   * it, but for another list, which some editors write there for an entry moved
   * in: that one belongs to the entry above it.
   */
  list(node, marks) {
    const list = el(node.localName);
    let loose = null;

    for (const child of [...node.childNodes]) {
      if (child.nodeType === Node.ELEMENT_NODE && isUnread(child)) {
        child.remove();
      } else if (/^(li|ul|ol)$/.test(child.localName)) {
        loose = null;
      } else {
        if (!loose) {
          loose = el('li');
          child.before(loose);
        }

        loose.append(child);
      }
    }

    for (const child of node.children) {
      let entry = el('li');

      if (child.localName === 'li') {
        this.within(entry, child, marksIn(child, marks), this.depth + 2);
      } else {
        entry = list.lastElementChild ?? entry;

        const reader = new TextReader(entry, this.pictures, this.depth + 2);
        reader.element(child, marks);
        reader.end();
      }

      if (entry.hasChildNodes()) list.append(entry);
    }

    if (list.hasChildNodes()) this.block(list);
  }

  /** Reads a table, or where one only lays something out, what it holds. */
  table(node, marks) {
    if (!isTabular(node)) {
      this.lines(node, marks, this.next, false);

      return;
    }

    if (node.caption) this.element(node.caption, marks);

    const body = el('tbody');

    for (const cells of shownCells(node)) {
      const line = el('tr');

      for (const cell of cells) {
        const holder = el(cell.localName);

        for (const span of ['colspan', 'rowspan']) {
          const covered = Number.parseInt(cell.getAttribute(span) ?? '', 10);
          if (covered >= 2 && covered <= 50) holder.setAttribute(span, String(covered));
        }

        line.append(this.within(holder, cell, marksIn(cell, marksIn(cell.parentElement, marks)), this.depth + 2));
      }

      body.append(line);
    }

    fitRows(body);
    if (body.querySelector(':is(td, th) > *')) this.block(el('table', {}, body));
  }
}

/** The element a mark is written as: a link by its address, a colour by its class, and any other by its name alone. */
function markElement(name, said = true) {
  if (name === 'a') return el('a', { href: said });

  return el(name, typeof said === 'string' ? { class: said } : {});
}

/** The element the next words of a line go into: the one the last went into, as far as their marks are the same. */
function holderIn(line, marks, under) {
  let holder = line;
  let same = true;

  for (const name of MARK_ORDER) {
    same &&= (marks[name] || '') === (under[name] || '');
    if (!marks[name]) continue;

    if (!same) holder.append(markElement(name, marks[name]));
    holder = holder.lastElementChild;
  }

  return holder;
}

/**
 * A formatted text as the elements it is shown and edited in, read from its markup or
 * from what somebody pastes, with those of its pictures it has files for.
 */
function formattedText(markup, pictures = new Map()) {
  const text = document.createDocumentFragment();
  const reader = new TextReader(text, pictures);

  reader.read(new DOMParser().parseFromString(markup, 'text/html').body, {});
  reader.end();

  return text;
}

/**
 * Plain words as a text of their own: a paragraph for each part an empty line
 * sets off, its lines as they stand, and every space of several written so that
 * it is shown.
 */
function plainText(words) {
  const text = document.createDocumentFragment();
  const rows = (words ?? '').replace(/\r\n?/g, '\n').replace(/\t/g, '    ').replace(/ +$/gm, '').trim();

  for (const part of rows ? rows.split('\n\n') : []) {
    const line = el('p');

    part.split('\n').forEach((row, i) => {
      if (i) line.append(el('br'));
      line.append(row.replaceAll('  ', ' \u00A0').replace(/^ /, '\u00A0'));
    });

    if (!part) line.append(el('br'));
    text.append(line);
  }

  return text;
}

/** A text as the elements it is shown and edited in: from its markup where it was formatted, or else from its words. */
function textFrom(words, markup, pictures) {
  return markup ? formattedText(markup, pictures) : plainText(words);
}

/** Whether nothing in a text is formatted: paragraphs alone, none of them aligned and nothing marked in them. */
function isPlain(text) {
  return !text.querySelector('*:not(p, br), [class]');
}

/**
 * The markup a text is handed over as, its pictures written by the ids of their files
 * unless they are to be `written` otherwise. The line break a listing starts with is
 * none of its own to whoever reads markup, so one that is meant is written twice.
 */
function markupOf(text, written = pictureWritten) {
  const copy = UNSEEN.createElement('div');

  copy.append(...UNSEEN.importNode(text, true).childNodes);
  for (const picture of copy.querySelectorAll('img[data-cid]')) picture.replaceWith(written(picture));

  for (const listing of copy.querySelectorAll('pre')) {
    if (listing.textContent.startsWith('\n')) listing.prepend('\n');
  }

  return copy.innerHTML;
}

/**
 * What markupOf has written, as the elements it was, for going back to a text as it
 * stood: read as any other markup is, it would lose what somebody was about to write
 * in - an empty heading, a list's first entry, the line above a signature. For markup
 * from here and nowhere else.
 */
function textAsWritten(markup, pictures) {
  const text = document.createDocumentFragment();
  const written = new DOMParser().parseFromString(markup, 'text/html').body;

  for (const picture of written.querySelectorAll('img')) picture.replaceWith(pictureFrom(picture, pictures) ?? pictureWords(picture));
  text.append(...written.childNodes);

  return text;
}

/**
 * What a text says without its formatting, its lines apart by an empty one: for
 * whether there is a text at all, how long it is and what it holds. The words
 * that are kept beside a formatted text are the server's to read out of it.
 */
function wordsOfText(text) {
  const said = [...text.querySelectorAll(TEXT_LINES)].map((line) => {
    const walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
    let words = '';

    while (walker.nextNode()) {
      const { currentNode: node } = walker;

      if (node.nodeType === Node.TEXT_NODE) words += node.data;
      else if (node.localName === 'br') words += '\n';
      else if (node.localName === 'img') words += `[${node.alt || node.dataset.cid}]`;
    }

    // The line break at the end of a line only holds it open.
    return words.replace(NOT_TEXT, '').replaceAll('\u00A0', ' ').replace(/\n$/, '').replace(/[ \t]+$/gm, '');
  });

  return said.join('\n\n').replace(/^\n+|\n+$/g, '');
}

/**
 * Shows a text in an element: as it was formatted, with the pictures there are files
 * for, or its words as they were typed where nobody formatted it. A link to a page
 * opens beside this one rather than in its place, and a table wider than the screen
 * scrolls in a box of its own.
 */
function showText(node, words, markup, pictures) {
  node.classList.toggle('prose', Boolean(markup));

  if (!markup) {
    node.textContent = words ?? '';

    return node;
  }

  const text = formattedText(markup, pictures);

  for (const link of text.querySelectorAll('a')) {
    if (!/^https?:/i.test(link.getAttribute('href'))) continue;

    link.target = '_blank';
    link.rel = 'noopener noreferrer';
  }

  for (const table of text.querySelectorAll('table')) {
    const box = el('div', { class: 'prose-table' });
    table.replaceWith(box);
    box.append(table);
  }

  node.replaceChildren(text);

  return node;
}
