'use strict';

/*
 * The tools over a formatted text: what each is called and drawn as, the key that
 * does the same, what it does, and the menus some of them open.
 *
 * A tool changes a text through textchange.js, texttable.js and textpicture.js, asked
 * with the two places something is selected between, and never by itself: the editor it
 * belongs to makes a step of it that can be taken back, see TextEditor.apply.
 */

/** The kinds of line, by the element each is written in. */
const LINE_KINDS = {
  p: () => t('editor.paragraph', 'Paragraph'),
  h1: () => t('editor.heading1', 'Heading 1'),
  h2: () => t('editor.heading2', 'Heading 2'),
  h3: () => t('editor.heading3', 'Heading 3'),
  h4: () => t('editor.heading4', 'Heading 4'),
  h5: () => t('editor.heading5', 'Heading 5'),
  h6: () => t('editor.heading6', 'Heading 6'),
  pre: () => t('editor.listing', 'Code block'),
  figcaption: () => t('editor.caption', 'Caption'),
};

/** The names of the colours words can have, and of those there can be behind them; see TEXT_TONES and TEXT_GROUNDS. */
const TONE_NAMES = {
  '': () => t('editor.noTone', 'No colour'),
  red: () => t('editor.red', 'Red'),
  orange: () => t('editor.orange', 'Orange'),
  yellow: () => t('editor.yellow', 'Yellow'),
  green: () => t('editor.green', 'Green'),
  teal: () => t('editor.teal', 'Teal'),
  blue: () => t('editor.blue', 'Blue'),
  violet: () => t('editor.violet', 'Violet'),
  grey: () => t('editor.grey', 'Grey'),
};

/** The ways a line can stand, the first of them said by saying nothing. */
const LINE_ALIGNMENTS = {
  '': () => t('editor.left', 'Align left'),
  center: () => t('editor.center', 'Centre'),
  right: () => t('editor.right', 'Align right'),
  justify: () => t('editor.justify', 'Justify'),
};

/** The ways a picture can stand among the words of its line, by the side of it they go on beside. */
const PICTURE_SIDES = {
  '': () => t('editor.among', 'In the text'),
  left: () => t('editor.wrappedLeft', 'Wrapped, on the left'),
  right: () => t('editor.wrappedRight', 'Wrapped, on the right'),
};

/** The widths a picture is offered in pixels, the first its own. */
const PICTURE_WIDTHS = [0, 400, 800];

/** What the boxes of a picture are called. */
const PICTURE_WORDS = () => t('editor.alternative', 'Alternative text');
const PICTURE_WIDTH = () => t('editor.width', 'Width in pixels');

/** The rows and columns a new table is offered with. */
const TABLE_SIZES = { rows: 6, columns: 8 };

/** What an address in the box of a link has to look like for linkAddress to take it. */
const LINK_PATTERN = '(https?://[^\\s\\/?#]|(mailto|tel):\\s*[^\\s?#]).*';

/**
 * The tools, in the groups they stand in. A tool is drawn as its `sign` or as the
 * icon named after it. `mark` puts what is selected under a mark or takes it off,
 * `change` is a change of the whole selection, `menu` opens one, and `run` does
 * anything else. `on` says when a tool is pressed in and `can` when it does
 * anything, both of what the cursor stands in; see TextEditor.standing. One that
 * `needs` something is there where the field says it has it. A group that is `rare`
 * waits behind the ⋯ where there is no room for all of them.
 */
const TEXT_TOOLS = [
  {
    rare: true,
    tools: [
      { tool: 'undo', name: () => t('editor.undo', 'Undo'), key: 'z', can: (at, { past }) => past.length > 0, run: (editor) => editor.undo() },
      { tool: 'redo', name: () => t('editor.redo', 'Redo'), key: 'y', can: (at, { future }) => future.length > 0, run: (editor) => editor.redo() },
    ],
  },
  { tools: [{ tool: 'kind', name: () => t('editor.kind', 'Kind of line'), menu: kindMenu }] },
  {
    tools: [
      { tool: 'strong', name: () => t('editor.bold', 'Bold'), key: 'b', sign: 'B', mark: 'strong' },
      { tool: 'em', name: () => t('editor.italic', 'Italic'), key: 'i', sign: 'I', mark: 'em' },
      { tool: 'u', name: () => t('editor.underline', 'Underline'), key: 'u', sign: 'U', mark: 'u' },
    ],
  },
  {
    rare: true,
    tools: [
      { tool: 's', name: () => t('editor.strike', 'Strike through'), sign: 'S', mark: 's' },
      { tool: 'sub', name: () => t('editor.sub', 'Subscript'), sign: 'x₂', mark: 'sub' },
      { tool: 'sup', name: () => t('editor.sup', 'Superscript'), sign: 'x²', mark: 'sup' },
      { tool: 'code', name: () => t('editor.code', 'Code'), sign: '<>', mark: 'code' },
      { tool: 'tone', name: () => t('editor.tone', 'Text colour'), sign: 'A', shows: 'span', menu: (editor) => toneMenu(editor, 'span', TEXT_TONES) },
      { tool: 'ground', name: () => t('editor.ground', 'Highlight'), sign: 'A', shows: 'mark', menu: (editor) => toneMenu(editor, 'mark', TEXT_GROUNDS) },
    ],
  },
  {
    tools: [
      { tool: 'ul', name: () => t('editor.bullets', 'Bulleted list'), on: ({ list }) => list === 'ul', change: (...at) => toggleList(...at, 'ul') },
      { tool: 'ol', name: () => t('editor.numbers', 'Numbered list'), on: ({ list }) => list === 'ol', change: (...at) => toggleList(...at, 'ol') },
    ],
  },
  {
    rare: true,
    tools: [
      { tool: 'outdent', name: () => t('editor.outdent', 'One level out'), can: ({ entry }) => Boolean(entry), change: outdentEntries },
      { tool: 'indent', name: () => t('editor.indent', 'One level in'), can: ({ entry }, { surface }) => canIndent(surface, entry), change: indentEntries },
      { tool: 'align', name: () => t('editor.align', 'Alignment'), can: ({ kind }) => kind !== 'pre', menu: alignMenu },
    ],
  },
  {
    tools: [
      { tool: 'link', name: () => t('editor.link', 'Link'), key: 'k', on: ({ marks }) => Boolean(marks.a), can: ({ kind }) => kind !== 'pre', menu: linkBox },
      {
        tool: 'picture', name: () => t('editor.picture', 'Picture'), needs: 'pictures', on: ({ picture }) => Boolean(picture), can: ({ kind }) => kind !== 'pre',
        run: (editor, byKey) => editor.tools.choosePicture(byKey),
      },
    ],
  },
  {
    rare: true,
    tools: [
      { tool: 'quote', name: () => t('editor.quote', 'Quote'), on: ({ quote }) => quote, change: toggleQuote },
      { tool: 'table', name: () => t('editor.table', 'Table'), on: ({ cell }) => Boolean(cell), menu: tableMenu },
      { tool: 'rule', name: () => t('editor.rule', 'Dividing line'), change: (...at) => insertInto(...at, formattedText('<hr>')) },
      { tool: 'clear', name: () => t('editor.clear', 'Remove the formatting'), change: clearFormatting },
      { tool: 'source', name: () => t('editor.source', 'Edit the HTML'), sign: 'HTML', on: (at, { source }) => !source.hidden, run: (editor) => editor.toggleSource() },
    ],
  },
];

/** What a browser asks for in its own menus and keys that a tool does here, by the type of its beforeinput. */
const TOOLS_ASKED_FOR = {
  formatBold: 'strong', formatItalic: 'em', formatUnderline: 'u', formatStrikeThrough: 's',
  formatSubscript: 'sub', formatSuperscript: 'sup', formatIndent: 'indent', formatOutdent: 'outdent', formatRemove: 'clear',
  insertUnorderedList: 'ul', insertOrderedList: 'ol', insertHorizontalRule: 'rule', insertLink: 'link',
  historyUndo: 'undo', historyRedo: 'redo',
};

/** A tool by its name. */
function textTool(name) {
  return TEXT_TOOLS.flatMap(({ tools }) => tools).find(({ tool }) => tool === name);
}

/** The tools a key asks for with Ctrl held, or ⌘ on an Apple keyboard - and never with Alt, which on many another types a sign with it. */
function toolOfKey({ key, ctrlKey, metaKey, altKey, shiftKey }) {
  if (altKey || !(APPLE_KEYBOARD ? metaKey : ctrlKey)) return undefined;

  const pressed = shiftKey ? { z: 'y' }[key.toLowerCase()] : key.toLowerCase();

  return TEXT_TOOLS.flatMap(({ tools }) => tools).find((each) => each.key && each.key === pressed);
}

/** What a tool is drawn as: its sign - among the colours of a text, where it shows the one it sets - or the icon named after it. */
function toolFace({ tool, sign, shows }) {
  if (tool === 'kind') return el('span', { class: 'text-sign text-kind', 'aria-hidden': 'true' });
  if (sign) return el('span', { class: shows ? 'text-sign prose' : 'text-sign', 'aria-hidden': 'true' }, sign);

  return spriteIcon(`icon-text-${tool}`);
}

/** TextTools is the row of tools over a text, with the menu that opens under one of them. */
class TextTools {
  constructor(editor) {
    const button = (each) => el('button', {
      type: 'button', form: '', class: 'text-tool', 'data-tool': each.tool, tabindex: '-1', 'aria-haspopup': each.menu && 'true',
    }, toolFace(each));

    this.editor = editor;
    this.more = el('button', { type: 'button', form: '', class: 'text-tool', 'data-more': '', tabindex: '-1', 'aria-expanded': 'false' }, spriteIcon('icon-row-more'));
    this.row = el('div', { class: 'text-tools', role: 'toolbar' },
      ...TEXT_TOOLS.map(({ rare, tools }) => el('div', { class: rare ? 'text-group rare' : 'text-group' },
        ...tools.filter(({ needs }) => !needs || editor.hasAttribute(needs)).map(button))), this.more);
    this.menu = el('div', { class: 'row-menu text-menu', popover: 'manual', hidden: true });
    this.stopTabAt(this.buttonOf('kind'));
    this.listen();
  }

  buttonOf(tool) {
    return $(`[data-tool="${tool}"]`, this.row);
  }

  /** Says what each tool is called, in the language in force, and which field they are for. */
  nameThem(field) {
    this.row.setAttribute('aria-label', fillIn(t('editor.tools', 'Formatting: {0}'), [field]));

    for (const button of $$('button', this.row)) {
      const { name, key } = textTool(button.dataset.tool) ?? { name: () => t('editor.more', 'More tools') };

      button.setAttribute('aria-label', name());
      button.title = key ? `${name()} (${controlKey()}${APPLE_KEYBOARD ? '' : '+'}${key.toUpperCase()})` : name();
      if (key) button.setAttribute('aria-keyshortcuts', `${APPLE_KEYBOARD ? 'Meta' : 'Control'}+${key.toUpperCase()}`);
    }

    this.draw();
  }

  /** Has the tools say what the cursor stands in, once before the next picture however often it moved. */
  draw() {
    this.drawing ??= requestAnimationFrame(() => {
      this.drawing = null;

      const at = this.editor.standing();

      for (const button of $$('[data-tool]', this.row)) {
        const tool = textTool(button.dataset.tool);
        const { mark, shows, on, menu } = tool;
        const pressed = Boolean(on ? on(at, this.editor) : at.marks[mark ?? shows]);

        button.setAttribute('aria-disabled', String(!this.offers(tool, at)));
        button.classList.toggle('on', pressed);
        if (!menu && (mark || on)) button.setAttribute('aria-pressed', String(pressed));
        if (shows) button.firstElementChild.replaceChildren(el(pressed ? shows : 'span', { class: at.marks[shows] || '' }, tool.sign));
      }

      // What a browser draws over a picture that is selected goes once the focus is in its menu.
      for (const picture of $$('img', this.editor.surface)) picture.toggleAttribute('data-chosen', picture === at.picture);

      $('.text-kind', this.row).textContent = (LINE_KINDS[at.kind] ?? textTool('kind').name)();
      $('use', this.buttonOf('align')).setAttribute('href', `#icon-text-align-${at.alignment || 'left'}`);
    });
  }

  /** Whether a tool does anything where the cursor stands. A listing takes no marks, and a text written as HTML none of the tools but the one that ends that. */
  offers({ tool, mark, shows, can }, at) {
    const { editor } = this;

    if (editor.disabled || !editor.source.hidden) return !editor.disabled && tool === 'source';
    if (can) return Boolean(can(at, editor));

    return at.kind !== 'pre' || !(mark || shows);
  }

  /** Does what a tool does, for a press on it, its key, or the browser's own menu. Pressed from outside the field, it is for the cursor that was left there, which comes back with it. */
  use(tool, byKey) {
    const at = this.editor.standing();
    if (!this.offers(tool, at)) return;

    if (!this.editor.contains(document.activeElement)) this.editor.focus();

    if (tool.menu) this.open(tool, byKey);
    else if (tool.mark) this.editor.mark(tool.mark, !at.marks[tool.mark]);
    else if (tool.change) this.editor.apply(tool.change);
    else tool.run(this.editor, byKey);
  }

  /** Opens the menu of the picture that is selected, or where none is, has some chosen from the files of whoever writes. */
  choosePicture(byKey) {
    if (this.editor.standing().picture) this.open({ ...textTool('picture'), menu: pictureMenu }, byKey);
    else this.editor.chooser.click();
  }

  listen() {
    const { editor, row, menu } = this;

    // Wherever in the field the focus is, Escape puts away an open menu and nothing under it.
    editor.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape' || rowMenuOpen?.menu !== menu) return;

      e.preventDefault();
      e.stopPropagation();
      this.leaveMenu();
    });

    // The text keeps the focus, and with it what is selected in it, while a tool is pressed.
    row.addEventListener('mousedown', (e) => e.preventDefault());
    row.addEventListener('focusin', (e) => this.stopTabAt(e.target));
    row.addEventListener('keydown', (e) => this.walk(e));
    row.addEventListener('click', (e) => {
      const button = e.target.closest('button');

      if (button === this.more) this.showAll();
      else if (button) this.use(textTool(button.dataset.tool), !e.detail);
    });

    menu.addEventListener('mousedown', (e) => {
      if (e.target.localName !== 'input') e.preventDefault();
    });
    menu.addEventListener('keydown', (e) => this.walkMenu(e));
    menu.addEventListener('focusout', (e) => {
      if (e.relatedTarget && !menu.contains(e.relatedTarget)) closeRowMenu();
    });
    menu.addEventListener('beforetoggle', (e) => {
      if (e.newState === 'closed') CSS.highlights?.delete('text-held');
    });
    for (const event of ['input', 'change']) menu.addEventListener(event, (e) => e.stopPropagation());
  }

  /** The keys of the row, which is one stop of Tab: the arrows go along it. */
  walk(e) {
    const shown = $$('button', this.row).filter((button) => button.checkVisibility());
    const at = shown.indexOf(document.activeElement);
    const to = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: shown.length - 1 }[e.key];

    if (to === undefined) return;

    e.preventDefault();
    shown[(to + shown.length) % shown.length].focus();
  }

  /** Has Tab stop at one of the tools, the one the focus was last on. */
  stopTabAt(button) {
    for (const each of $$('button', this.row)) each.tabIndex = each === button ? 0 : -1;
  }

  /** Shows the tools that wait behind the ⋯, or puts them away again. */
  showAll() {
    this.more.setAttribute('aria-expanded', String(this.row.classList.toggle('all')));
    this.stopTabAt(this.more);
  }

  /**
   * Opens the menu of a tool under it, or on a spot in the text, or closes it. The focus
   * goes into it from the keys alone: on a telephone the keyboard would go down with it.
   */
  open({ tool, name, menu }, byKey, spot) {
    const button = this.buttonOf(tool);

    if (rowMenuOpen?.more === button) {
      closeRowMenu();

      return;
    }

    this.opener = this.row.contains(document.activeElement) ? document.activeElement : this.editor;
    this.menu.replaceChildren(...menu(this.editor));

    const box = $('input', this.menu);

    this.menu.setAttribute('role', box ? 'dialog' : 'menu');
    this.menu.setAttribute('aria-label', name());
    openRowMenu(button, this.menu, 0, false, spot);
    this.spot = spot;

    if (box) {
      // What a link is written for goes on looking selected while its address is: a
      // browser shows it only while the text has the focus.
      CSS.highlights?.set('text-held', new Highlight(rangeBetween(...Object.values(this.editor.places()))));
      box.select();
    } else if (byKey) {
      ($('[aria-checked="true"]', this.menu) ?? rowMenuItems(this.menu)[0]).focus({ preventScroll: true });
    }
  }

  /** Puts the open menu away, and the focus that was in it back to where it was opened. */
  leaveMenu() {
    const inside = this.menu.contains(document.activeElement);

    closeRowMenu();
    if (inside) this.opener.focus();
  }

  /** The keys of an open menu: the arrows walk it, a new table's sizes both ways, and Tab goes on from where it was opened. */
  walkMenu(e) {
    const items = rowMenuItems(this.menu);
    const at = items.indexOf(document.activeElement);
    const across = $('.size-grid', this.menu) ? TABLE_SIZES.columns - 1 : 1;
    const to = {
      ArrowDown: at + across, ArrowUp: at - across, ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: items.length - 1,
    }[e.key];

    if (e.key === 'Tab' && items.length) {
      e.stopPropagation();
      this.leaveMenu();
    } else if (items.length && to !== undefined) {
      e.preventDefault();
      items[(to + items.length) % items.length].focus();
    }
  }
}

/** A line of a tool's menu, with what choosing it does. One of several to choose from says whether it is the one there is. */
function toolEntry(content, act, { chosen, role = chosen === undefined ? 'menuitem' : 'menuitemradio', danger } = {}) {
  return el('button', {
    type: 'button', form: '', class: danger ? 'link danger' : 'link', tabindex: '-1', role, 'aria-checked': chosen?.toString(),
    onclick: () => {
      closeRowMenu();
      act();
    },
  }, ...content);
}

/** The menu of the kinds of line, each drawn as what it makes. */
function kindMenu(editor) {
  const { kind } = editor.standing();

  return Object.entries(LINE_KINDS).map(([name, said]) => toolEntry([el('span', { class: `kind-${name}`, text: said() })],
    () => editor.apply((...at) => setLineKind(...at, name)), { chosen: name === kind }));
}

/** The menu of the colours words can have, or there can be behind them, the first taking away the one there is. */
function toneMenu(editor, mark, colours) {
  const { marks } = editor.standing();

  return ['', ...Object.keys(colours)].map((colour) => {
    const tone = colour && `tone-${colour}`;
    const swatch = el(tone ? mark : 'span', { class: tone }, 'A');

    return toolEntry([el('span', { class: 'text-swatch prose', 'aria-hidden': 'true' }, swatch), TONE_NAMES[colour]()],
      () => editor.mark(mark, tone), { chosen: (marks[mark] || '') === tone });
  });
}

/** The menu of the ways a line can stand. */
function alignMenu(editor) {
  const { alignment } = editor.standing();

  return Object.entries(LINE_ALIGNMENTS).map(([name, said]) => toolEntry([spriteIcon(`icon-text-align-${name || 'left'}`), said()],
    () => editor.apply((...at) => alignLines(...at, name)), { chosen: name === alignment }));
}

/** The menu of the table the cursor stands in, or where it stands in none, the size of a new one. */
function tableMenu(editor) {
  const { from } = editor.places();

  if (!cellAround(editor.surface, from.line)) return sizeGrid(editor);

  const entry = (said, change, more) => toolEntry([said], () => editor.apply(change), more);

  return [
    entry(t('editor.rowAbove', 'Insert a row above'), (text, place) => addRow(text, place, false)),
    entry(t('editor.rowBelow', 'Insert a row below'), (text, place) => addRow(text, place, true)),
    entry(t('editor.columnBefore', 'Insert a column before'), (text, place) => addColumn(text, place, false)),
    entry(t('editor.columnBehind', 'Insert a column behind'), (text, place) => addColumn(text, place, true)),
    entry(t('editor.headings', 'First row holds headings'), toggleHeadings,
      { chosen: hasHeadings(editor.surface, from), role: 'menuitemcheckbox' }),
    el('div', { class: 'row-menu-line', role: 'separator' }),
    entry(t('editor.removeRow', 'Delete the row'), removeRow),
    entry(t('editor.removeColumn', 'Delete the column'), removeColumn),
    entry(t('editor.removeTable', 'Delete the table'), removeTable, { danger: true }),
  ];
}

/** The size of a new table, chosen by its last cell. One column alone makes no table, so the first is only drawn. */
function sizeGrid(editor) {
  const said = el('div', { class: 'size-said', 'aria-hidden': 'true' });
  const cells = [];

  const point = (rows, columns) => {
    for (const { node, row, column } of cells) node.classList.toggle('in', row <= rows && column <= columns);
    said.textContent = `${columns} × ${rows}`;
  };

  for (let row = 1; row <= TABLE_SIZES.rows; row += 1) {
    for (let column = 1; column <= TABLE_SIZES.columns; column += 1) {
      const node = column === 1 ? el('span')
        : toolEntry([], () => editor.apply((...at) => insertTable(...at, row, column)));

      node.className = 'size-cell';
      if (column > 1) node.setAttribute('aria-label', fillIn(t('editor.size', '{0} columns, {1} rows'), [column, row]));
      for (const event of ['pointerenter', 'focus']) node.addEventListener(event, () => point(row, Math.max(column, 2)));
      cells.push({ node, row, column });
    }
  }

  point(3, 3);

  return [el('div', { class: 'size-grid' }, ...cells.map(({ node }) => node)), said];
}

/** The box a link is written in: its address, and a way to take off the link there is. */
function linkBox(editor) {
  const { from, to } = editor.places();
  const address = isBare(from, to) ? linkAround(from)?.address : editor.standing().marks.a;

  // No field of the form around it, which would save, refuse and remember it with its own.
  const box = el('input', {
    type: 'url', form: '', maxlength: '2000', pattern: LINK_PATTERN, placeholder: 'https://', autocomplete: 'off',
    value: addressSaid(address ?? ''), 'aria-label': t('editor.address', 'Address of the link'),
  });

  const set = (whole) => {
    box.value = whole;
    if (!box.reportValidity()) return;

    closeRowMenu();
    editor.apply((...at) => setLink(...at, linkAddress(whole)));
  };

  return writtenBox(box, t('editor.setLink', 'Set the link'), () => set(wholeAddress(box.value)),
    address && el('button', { type: 'button', form: '', class: 'secondary', onclick: () => set(''), text: t('editor.unlink', 'Remove the link') }));
}

/** A box something is written in, under what it takes, with what Enter in it and the button beside it do. */
function writtenBox(box, said, done, ...more) {
  box.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter') return;

    e.preventDefault();
    done();
  });

  return [el('div', { class: 'written-box' }, el('span', { 'aria-hidden': 'true', text: box.getAttribute('aria-label') }), box,
    el('button', { type: 'button', form: '', onclick: done, text: said }), ...more)];
}

/**
 * The menu of the picture that is selected: the words under it and those that stand for
 * it, how it stands among the others of its line, how wide it is drawn, and the way to
 * take it out.
 */
function pictureMenu(editor) {
  const { picture } = editor.standing();
  const width = pixelsOf(picture.getAttribute('width'));
  const beside = runsOf(editor.places().from.line).some((run) => run.picture !== picture && run.said.trim());

  const line = () => el('div', { class: 'row-menu-line', role: 'separator' });
  const entry = (said, change, more) => toolEntry([said], () => changePicture(editor, picture, change), more);
  const itself = (said, change, chosen) => toolEntry([said], () => changePictureItself(editor, picture, change), { chosen });
  const box = (name, menu, chosen) => toolEntry([`${name()}…`], () => editor.tools.open({ tool: 'picture', name, menu }, true, editor.tools.spot), { chosen });

  return [
    entry(LINE_KINDS.figcaption(), captionPicture),
    box(PICTURE_WORDS, alternativeBox),
    line(),
    ...Object.entries(PICTURE_SIDES).map(([side, said]) => itself(said(), () => wrapPicture(picture, side), picture.className.replace('align-', '') === side)),
    ...beside ? [entry(t('editor.alone', 'On its own'), standAlone)] : [],
    line(),
    ...PICTURE_WIDTHS.map((pixels) => itself(
      pixels ? fillIn(t('editor.pixels', '{0} pixels wide'), [fmtCount(pixels)]) : t('editor.originalSize', 'Original size'),
      () => widenPicture(picture, pixels), width === pixels,
    )),
    box(PICTURE_WIDTH, widthBox, !PICTURE_WIDTHS.includes(width)),
    line(),
    entry(t('editor.removePicture', 'Delete the picture'), deleteSelected, { danger: true }),
  ];
}

/** Makes a change to a picture a menu was opened for, unless that has gone from the text meanwhile. */
function changePicture(editor, picture, change) {
  if (editor.selectPicture(picture)) editor.apply(change);
}

/** Changes how such a picture is drawn or what it says, and leaves it selected for the next change. */
function changePictureItself(editor, picture, change) {
  changePicture(editor, picture, (text, from, to) => {
    change();

    return { from, to };
  });
}

/** The box for the words that stand for a picture where nobody can see it. Left empty, it is its file's name that does. */
function alternativeBox(editor) {
  const { picture } = editor.standing();
  const { name } = editor.pictures.get(picture.dataset.cid);
  const box = el('input', { type: 'text', form: '', maxlength: '500', autocomplete: 'off', value: picture.alt, placeholder: name, 'aria-label': PICTURE_WORDS() });

  return writtenBox(box, t('editor.apply', 'Apply'), () => {
    closeRowMenu();
    changePictureItself(editor, picture, () => {
      picture.alt = box.value;
      picture.alt = pictureSaid(picture) || name;
    });
  });
}

/** The box a picture's width is written in, which begins with the width it is drawn at. */
function widthBox(editor) {
  const { picture } = editor.standing();
  const box = el('input', {
    type: 'number', form: '', min: '10', max: '2000', required: true, value: Math.round(picture.getBoundingClientRect().width), 'aria-label': PICTURE_WIDTH(),
  });

  return writtenBox(box, t('editor.apply', 'Apply'), () => {
    if (!box.reportValidity()) return;

    closeRowMenu();
    changePictureItself(editor, picture, () => widenPicture(picture, box.valueAsNumber));
  });
}

/** What somebody wrote as an address, whole: with what a page's or a mailbox's begins with, where that was left off. */
function wholeAddress(written) {
  const address = written.trim().replace(/^(https?|mailto|tel):/i, (scheme) => scheme.toLowerCase());

  if (!address || /^((https?|mailto|tel):|[a-z][a-z0-9+.-]*:(?!\d+(\/|$)))/i.test(address)) return address;

  return `${/^[^\s/@]+@[^\s/@]+$/.test(address) ? 'mailto:' : 'https://'}${address}`;
}
