'use strict';

/*
 * The field a formatted text is written in, <text-editor>: a row of tools over the
 * text, which is drawn as it will be read. How it stands in a form is textfield.js's.
 *
 * How the text changes is textchange.js's and texttable.js's. Here is who asks for
 * it: a tool, a key, or the browser, which says what it is about to do in a
 * beforeinput and is let through where that stays within a run of words.
 *
 * One whose form sends files says so, with `pictures`: pictures stand in its text then,
 * and any other file brought to it joins those chosen beside it.
 */

/** How many changes an editor can take back. */
const TEXT_STEPS = 200;

/** How long after one sign the next is still typed in the same step, in milliseconds. */
const TYPING_PAUSE = 1000;

/** TextEditor is the field; the tools ask it for what stands at the cursor and to make their changes. */
class TextEditor extends TextField {
  /** Puts the field together, once: a window that takes a form over the screen moves it there and back. */
  build() {
    if (this.surface) return;

    this.tools = new TextTools(this);
    this.surface = el('div', { class: 'text-surface prose', contenteditable: 'true', role: 'textbox', 'aria-multiline': 'true', tabindex: '0' });
    this.source = el('textarea', { class: 'text-source', form: '', spellcheck: 'false', hidden: true });
    this.chooser = el('input', { type: 'file', form: '', accept: Object.keys(PICTURE_STARTS).join(','), multiple: true, hidden: true });
    this.surface.style.setProperty('--rows', this.getAttribute('rows') ?? '4');

    this.append(this.tools.row, this.surface, this.source, this.chooser, this.tools.menu);
    this.write('');
    this.listen();
  }

  focus(options) {
    const { from, to } = this.places();

    if (this.source.hidden) {
      this.surface.focus(options);
      this.select(from, to);
    } else {
      this.source.focus(options);
    }
  }

  /** The two ends of what is selected in the text, or of what was when the focus went elsewhere. */
  places() {
    const selection = document.getSelection();
    const ranges = Array.from({ length: selection.rangeCount }, (_, i) => selection.getRangeAt(i));
    const [first] = ranges;
    const last = ranges.at(-1);

    if (first && this.surface.contains(first.startContainer) && this.surface.contains(last.endContainer)) {
      this.kept = {
        from: placeOf(this.surface, first.startContainer, first.startOffset),
        to: placeOf(this.surface, last.endContainer, last.endOffset),
      };
    }

    return this.kept;
  }

  /** Selects what stands between two places, and scrolls to the second unless it is in sight. */
  select(from, to, inSight = false) {
    this.kept = { from, to };
    if (document.activeElement !== this.surface) this.surface.focus({ preventScroll: true });

    document.getSelection().setBaseAndExtent(...pointAt(from), ...pointAt(to));
    if (!inSight) this.reveal(to);
    this.tools.draw();
  }

  /** Selects a picture, and answers whether it still stands in the text. */
  selectPicture(picture) {
    if (!this.surface.contains(picture)) return false;

    const { parentNode } = picture;
    const from = placeOf(this.surface, parentNode, [...parentNode.childNodes].indexOf(picture));

    this.select(from, { ...from, at: from.at + 1 }, true);

    return true;
  }

  /** Opens the menu of a picture that is pressed, where it is pressed, for as long as that spot is in sight. */
  pressPicture({ target, clientX, clientY, shiftKey }) {
    if (target.localName !== 'img' || shiftKey || this.disabled) return;

    const pressed = target.getBoundingClientRect();

    this.selectPicture(target);
    this.tools.open({ ...textTool('picture'), menu: pictureMenu }, false, () => {
      const { left, top } = target.getBoundingClientRect();
      const box = this.surface.getBoundingClientRect();
      const height = top + clientY - pressed.top;

      return height < box.top || height > box.bottom ? null : new DOMRect(left + clientX - pressed.left, height, 0, 0);
    });
  }

  /** Scrolls the text as far as a place in it, and the page as far as the text. */
  reveal(place) {
    const [node, offset] = pointAt(place);
    const spot = rangeBetween(place, place).getClientRects()[0] ?? (node.childNodes[offset] ?? place.line).getBoundingClientRect();
    const box = this.surface.getBoundingClientRect();
    const beside = 8;

    if (spot.top < box.top) this.surface.scrollTop -= box.top - spot.top + beside;
    else if (spot.bottom > box.bottom) this.surface.scrollTop += spot.bottom - box.bottom + beside;

    this.surface.scrollIntoView({ block: 'nearest' });
  }

  /** What the cursor stands in, or all of what is selected: what the tools say and offer is read off it. */
  standing() {
    const { surface } = this;
    const { from, to } = this.places();
    const lines = linesBetween(surface, from, to);
    const shared = (read) => (new Set(lines.map(read)).size === 1 ? read(lines[0]) : undefined);

    return {
      marks: this.held?.marks ?? marksBetween(surface, from, to),
      kind: shared((line) => line.localName),
      alignment: shared((line) => line.className.replace('align-', '')),
      list: shared((line) => entryAround(line)?.parentElement.localName),
      entry: entryAround(from.line),
      cell: cellAround(surface, from.line),
      quote: surface.contains(blocksBetween(surface, from, to)[0].parentElement.closest('blockquote')),
      picture: pictureBetween(from, to),
    };
  }

  /** Follows the cursor: the marks held for the next word are for the place they were chosen at alone. */
  follow() {
    const { from, to } = this.places();

    if (this.held && !(isBare(from, to) && isBare(from, this.held))) this.held = null;
    this.tools.draw();
  }

  /** Listens to what somebody does to the text, and to what the browser is about to do for them. */
  listen() {
    const { surface, source, chooser } = this;
    const keepIn = (e) => e.stopPropagation();

    // A press on the label is one on the field; a press in the field is none on the label, nor on a link in the text.
    this.addEventListener('click', (e) => {
      if (e.target === this) this.focus();
      else e.preventDefault();
    });

    // Tab finds the cursor where it was left, as it does in a field of the browser's, and a press puts it elsewhere.
    surface.addEventListener('mousedown', () => {
      this.pressed = true;
    });
    surface.addEventListener('blur', () => {
      this.pressed = false;
    });
    surface.addEventListener('focus', () => {
      if (!this.pressed) this.select(this.kept.from, this.kept.to);
    });

    surface.addEventListener('click', (e) => this.pressPicture(e));
    surface.addEventListener('keydown', (e) => this.press(e));
    surface.addEventListener('beforeinput', (e) => this.answer(e));
    surface.addEventListener('input', (e) => {
      keepIn(e);
      if (!this.composing) this.takeIn();
    });
    surface.addEventListener('compositionstart', () => this.compose());
    surface.addEventListener('compositionend', () => {
      const { from, marks } = this.composing;

      this.composing = null;
      this.takeIn(from, marks);
    });

    surface.addEventListener('copy', (e) => this.copy(e));
    surface.addEventListener('cut', (e) => this.copy(e));
    surface.addEventListener('paste', (e) => {
      e.preventDefault();
      this.paste(e.clipboardData);
    });
    surface.addEventListener('dragstart', (e) => e.preventDefault());
    surface.addEventListener('drop', (e) => this.drop(e));

    // A file let go over the text would have the browser leave the page for it.
    surface.addEventListener('dragover', (e) => {
      if (!e.dataTransfer.types.includes('Files')) return;

      e.preventDefault();
      e.dataTransfer.dropEffect = this.hasAttribute('pictures') ? 'copy' : 'none';
    });

    // The press that opens the files to choose from is none in the field either, which would undo it.
    chooser.addEventListener('click', keepIn);
    chooser.addEventListener('change', (e) => {
      keepIn(e);
      this.takeFiles([...chooser.files]);
      chooser.value = '';
    });

    source.addEventListener('input', (e) => {
      keepIn(e);
      this.fill(formattedText(source.value, this.pictures));
      this.changed();
    });
    source.addEventListener('change', keepIn);
  }

  /** Answers a key: a tool's, and Tab where a table or a list has something to do for it. */
  press(e) {
    if (e.isComposing) return;

    const tool = toolOfKey(e);

    if (tool) {
      e.preventDefault();
      if (!e.repeat || tool.run) this.tools.use(tool, true);
    } else if (e.key === 'Tab' && !e.ctrlKey && !e.altKey && !e.metaKey && this.tab(e.shiftKey)) {
      e.preventDefault();
    } else if (/^Arrow(Left|Right)$/.test(e.key) && !e.altKey && !e.metaKey && isWrapped(this.surface)) {
      e.preventDefault();
      this.walk(e);
    }
  }

  /** Answers an arrow to the side where words go on beside a picture, at which the browser would stop. */
  walk({ key, shiftKey, ctrlKey }) {
    const { from, to } = this.places();
    const way = key.slice('Arrow'.length);
    const end = way === 'Left' ? from : to;

    if (isBare(from, to) || shiftKey || ctrlKey) this.move(shiftKey ? 'extend' : 'move', way, ctrlKey ? 'word' : 'character');
    else this.select(end, end);

    const { focusNode, focusOffset } = document.getSelection();

    this.reveal(placeOf(this.surface, focusNode, focusOffset));
  }

  /**
   * Goes to the next cell of a table, one of a new row behind the last, or moves an
   * entry of a list into the one above it, and with Shift the other way, and answers
   * whether there was one to do. Where there was not, the key leaves the text as it
   * leaves any field: one that never did would keep whoever works with the keys alone
   * in it, and out of a table the arrows lead.
   */
  tab(back) {
    const { from } = this.places();
    const entry = entryAround(from.line);
    const cell = cellAround(this.surface, from.line);
    const beside = cell && besideCell(this.surface, from, back ? -1 : 1);

    if (beside) this.select(beside.from, beside.to);
    else if (cell && !back) this.apply(addRowBehind);
    else if (back && entry && entryAround(entry.parentElement)) this.apply(outdentEntries);
    else if (!back && canIndent(this.surface, entry)) this.apply(indentEntries);
    else return false;

    return true;
  }

  /**
   * Answers what the browser is about to do. It may type and delete within a run of
   * words by itself, which keeps the marks its spelling check has put under them, and
   * everything else is done here. What cannot be stopped - a word being composed - is
   * taken in, and mended, once it is there.
   */
  answer(e) {
    if (!e.cancelable || this.composing) {
      this.leaveToWrite();

      return;
    }

    const tool = textTool(TOOLS_ASKED_FOR[e.inputType]);
    const said = e.data ?? e.dataTransfer?.getData('text/plain') ?? '';

    if (e.inputType === 'insertText' && this.typesRight(said)) {
      this.letThrough('type');

      return;
    }

    if (e.inputType.startsWith('delete') && this.deletesRight(e)) {
      this.letThrough('delete');

      return;
    }

    e.preventDefault();

    if (tool) this.tools.use(tool, true);
    else if (e.inputType === 'insertParagraph') this.breakLine();
    else if (e.inputType === 'insertLineBreak') this.type('\n');
    else if (e.inputType.startsWith('delete')) this.delete(e);
    else if (e.inputType === 'insertReplacementText') this.type(said, this.asked(e));
    else if (e.inputType === 'insertText' && !said.includes('\n')) this.type(said);
    else if (e.inputType.startsWith('insert') && e.dataTransfer) this.paste(e.dataTransfer);
    else if (e.inputType.startsWith('insert') && said) this.apply((...at) => insertInto(...at, plainText(said)));
  }

  /** The places a browser would change the text between, or those of the selection where it does not say. */
  asked(e) {
    const { from, to } = this.places();
    const [, unit, way] = /^delete(Content|Word)(Backward|Forward)$/.exec(e.inputType) ?? [];

    // What it says of a sign or a word beside a picture that words go on beside is wrong; see standAmong.
    if (way && isBare(from, to) && isWrapped(this.surface)) {
      const reached = this.move('extend', way, unit === 'Word' ? 'word' : 'character');

      this.select(from, to, true);

      return reached;
    }

    const [range] = e.getTargetRanges();
    if (!range) return { from, to };

    return {
      from: placeOf(this.surface, range.startContainer, range.startOffset),
      to: placeOf(this.surface, range.endContainer, range.endOffset),
    };
  }

  /** Whether a sign goes where it belongs if the browser types it: at the cursor alone, and under the marks that go on there. */
  typesRight(said) {
    const { anchorNode } = document.getSelection();
    const { from, to } = this.places();

    return said && !said.includes('\n') && !this.held && isBare(from, to) && from.line.contains(anchorNode)
      && sameMarks(marksAround(from.line, anchorNode), marksAt(from)) && !(said === ' ' && listBegunAt(this.surface, from));
  }

  /**
   * Whether the browser deletes no more than signs within a run of words. Taking the
   * whole of a run it would remember its marks, and write them its own way around
   * what is typed next.
   */
  deletesRight(e) {
    const { from, to } = this.places();
    const [range] = e.getTargetRanges();

    return Boolean(range) && isBare(from, to) && range.startContainer.nodeType === Node.TEXT_NODE
      && range.startContainer === range.endContainer && range.startOffset > 0 && !range.collapsed;
  }

  /** Lets the browser type or delete by itself, in one step with what it did just before. */
  letThrough(kind) {
    if (!this.goesOn(kind)) this.keep(this.step());

    this.typing = { kind, place: this.kept.from, time: Date.now() };
    this.leaveToWrite();
  }

  /** Has the browser write what it is about to with every picture among the words, until it draws the page next. */
  leaveToWrite() {
    if (isWrapped(this.surface)) requestAnimationFrame(standAmong(this.surface));
  }

  /** Moves the cursor by a sign or a word, or that end of what is selected, past a picture as well, and answers what is selected then. */
  move(how, way, unit) {
    const back = standAmong(this.surface);

    document.getSelection().modify(how, way, unit);

    // The browser says where that is by how the text looks as it is asked first.
    const reached = this.places();
    back();

    return reached;
  }

  /** Whether a sign typed or deleted here and now belongs to the same step as the one before it. */
  goesOn(kind) {
    const { from, to } = this.places();

    return Boolean(kind) && this.typing?.kind === kind && isBare(from, to) && isBare(from, this.typing.place)
      && Date.now() - this.typing.time < TYPING_PAUSE;
  }

  /** Takes in what the browser has done by itself, and puts under some marks what was composed from a place on. */
  takeIn(from, marks) {
    const { surface } = this;
    const { focusNode, focusOffset } = document.getSelection();
    let to;

    if (isSound(surface)) {
      ({ to } = this.places());
      settleText(surface, to);
    } else {
      const inside = surface.contains(focusNode);

      to = mendText(surface, this.pictures, inside ? focusNode : surface, inside ? focusOffset : surface.childNodes.length);
      settleText(surface, to);
      this.select(to, to);
    }

    if (from?.line === to.line && from.at < to.at && !sameMarks(marksBetween(surface, from, to), marks)) {
      changeMarks(surface, from, to, () => marks);
      this.select(to, to);
    }

    if (this.typing?.kind === 'type') {
      for (const place of [this.typing.place, to]) if (place.line === to.line) loosenSpace(place);
    }

    if (this.typing) Object.assign(this.typing, { place: { ...to }, time: Date.now() });
    this.changed();
  }

  /** Gets ready for a word that is put together sign by sign, as many keyboards do with every word: the browser writes it by itself. */
  compose() {
    const { from, to } = this.places();
    const marks = this.marksToGoOn(from, to);

    // Out of one cell and into another a browser would take what stands between them along.
    if (from.line !== to.line) this.apply(deleteSelected);

    this.letThrough('type');
    this.held = null;
    this.composing = { from: { ...this.kept.from }, marks };
    this.surface.setAttribute('data-hint', '');
  }

  /** The marks something typed in the place of a selection goes under: those chosen for it, or those of what it replaces or goes on with. */
  marksToGoOn(from, to) {
    if (this.held && isBare(from, to)) return this.held.marks;

    const [replaced] = isBare(from, to) ? [] : cutRuns(runsOf(from.line), from.at, from.at + 1);

    return replaced ? { ...replaced.marks, a: marksAt(from).a } : marksAt(from);
  }

  /** Has the next word typed at the cursor go under some marks. */
  hold(marks) {
    const { from } = this.kept;

    this.held = from.line.localName === 'pre' || sameMarks(marks, marksAt(from)) ? null : { ...from, marks };
    this.tools.draw();
  }

  /** Types something in the place of what is selected. A list begun by it is a step of its own, so that one back leaves the sign that was typed. */
  type(said, { from, to } = this.places()) {
    const marks = this.marksToGoOn(from, to);
    const list = said === ' ' && isBare(from, to) && listBegunAt(this.surface, from);

    this.apply((text) => {
      const end = insertWords(removeBetween(text, from, endReplaced(text, from, to)), said, marks);

      return { from: end, to: end };
    }, 'type');

    if (list) this.apply((text, place) => beginList(text, place, list));
  }

  /** Goes on in a new line, which nothing is written in yet, under the marks of the one above. */
  breakLine() {
    const { from, to } = this.places();
    const marks = this.marksToGoOn(from, to);
    const heading = from.line.localName !== 'p';

    this.apply(breakLineAt);

    const { line } = this.kept.from;
    const above = line.nextElementSibling?.contains(from.line);
    if (!heading && !above && !endOf(line).at) this.hold({ ...marks, a: '' });
  }

  /** Deletes what is selected, or beside the cursor as much as the browser would, down to the end of the line it is in. */
  delete(e) {
    const { from, to } = this.places();
    const change = e.inputType.endsWith('Forward') ? deleteForward : deleteBackward;
    const range = this.asked(e);
    const start = range.from.line === from.line ? range.from : { line: from.line, at: 0 };
    const end = range.to.line === from.line ? range.to : endOf(from.line);
    const marks = isBare(from, to) ? this.marksToGoOn(start, end) : this.marksToGoOn(from, to);

    if (isBare(from, to) && start.at < end.at) {
      this.apply((text) => {
        const left = removeBetween(text, start, end);

        return { from: left, to: left };
      }, 'delete');
    } else {
      this.apply(change);
      if (isBare(from, to)) return;
    }

    this.hold({ ...marks, a: '' });
  }

  /**
   * Puts in what somebody pastes or drops: files, signs in a listing, an address as a
   * link - of the words it is meant for, where some are selected - and anything else as
   * the text it is.
   */
  paste(data) {
    const words = data.getData('text/plain').replace(/\r\n?/g, '\n');
    const markup = data.getData('text/html');
    const address = /^\S+$/.test(words.trim()) && linkAddress(words);
    const { from, to } = this.places();
    const listing = from.line.localName === 'pre';
    const { files, said } = filesMeant(data, markup, words);
    const folder = folderAmong(data);

    if (folder) {
      toast(cannotBeRead(folder), 'error');
    } else if (files.length) {
      this.takeFiles(files, said);
    } else if (address && !listing && from.line === to.line && !(isBare(from, to) && linkAround(from))) {
      this.apply((...at) => setLink(...at, address));
    } else if (words && (listing || !(markup || words.includes('\n')))) {
      this.type(words);
    } else {
      const given = pastedText(this.hasAttribute('pictures') ? takePictures(markup, this.pictures) : markup, words, this.pictures);

      if (given.hasChildNodes()) this.apply((...at) => insertInto(...at, given));
    }
  }

  /** Takes files in as bring does. `reading` is over once they are there, for whoever sends the text before that. */
  takeFiles(files, said) {
    this.reading = Promise.all([this.reading, this.bring(files, said)]);
  }

  /**
   * Puts files where the cursor is once they are read: pictures into the text, one below
   * the other, and what a text cannot show, or a listing hold, to the files that go along
   * with it. `said` are the words for a picture that came with some.
   */
  async bring(files, said) {
    if (!this.hasAttribute('pictures')) {
      toast(t('editor.noFiles', 'This text takes neither pictures nor files.'), 'error');

      return;
    }

    const { past } = this;
    let read;

    try {
      read = await Promise.all(files.map(pictureRead));
    } catch (err) {
      toastFailure(err);

      return;
    }

    // By now the field may have been given another text, which they were not meant for.
    if (this.past !== past) return;

    if (!this.source.hidden) this.toggleSource();
    if (this.places().from.line.localName === 'pre') read = [];

    const pictures = read.filter(Boolean);
    const others = files.filter((file, at) => !read[at]);

    if (pictures.length) {
      this.learn(pictures);
      this.apply((...at) => insertInto(...at, el('div', {}, ...pictures.map(([id, picture]) => el('p', {}, pictureShown(id, picture, said))))));
    }

    if (others.length) this.attach(others);
  }

  /** Puts files to those chosen beside the text, and says so: the names of these may be out of sight. */
  attach(files) {
    const { files: chooser } = this.form.elements;
    const chosen = new DataTransfer();

    for (const file of [...chooser.files, ...files]) chosen.items.add(file);

    chooser.files = chosen.files;
    chooser.dispatchEvent(new Event('change', { bubbles: true }));
    toast(fillIn(t('editor.attached', 'Attached as a file: {0}'), [files.map(({ name }) => name).join(', ')]));
  }

  /** Puts in a text somebody has chosen, where the cursor is or was left, to go on writing behind it. */
  putIn(given) {
    if (!this.source.hidden) this.toggleSource();

    this.apply((...at) => insertApart(...at, given));
  }

  /** Puts a text below all there is, and leaves the cursor where it is, and the focus: whoever asked for it may be in another field. */
  putBelow(given) {
    const { surface, source } = this;

    if (source.hidden) this.keep(this.step());

    this.learn(picturesShownIn(given));
    surface.append(given);
    settleText(surface, this.kept.from, this.kept.to);
    this.typing = null;
    if (!source.hidden) source.value = setInLines(markupOf(surface));

    this.changed();
  }

  /** Copies what is selected, or cuts it out. */
  copy(e) {
    const { from, to } = this.places();
    if (isBare(from, to)) return;

    const part = partBetween(this.surface, from, to);

    e.preventDefault();
    e.clipboardData.setData('text/plain', wordsForOthers(part));
    e.clipboardData.setData('text/html', markupForOthers(part));
    if (e.type === 'cut') this.apply(deleteSelected);
  }

  /** Puts in what is dropped on the text, where it is let go. */
  drop(e) {
    const spot = document.caretPositionFromPoint?.(e.clientX, e.clientY);
    const range = spot ? null : document.caretRangeFromPoint?.(e.clientX, e.clientY);
    const node = spot?.offsetNode ?? range?.startContainer;

    e.preventDefault();

    if (this.surface.contains(node)) {
      const place = placeOf(this.surface, node, spot?.offset ?? range.startOffset);
      this.select(place, place);
    }

    this.paste(e.dataTransfer);
  }

  /** The text as it stands, with what is selected in it, to be brought back. */
  step() {
    const { from, to } = this.places();
    const lines = linesIn(this.surface);

    return { markup: markupOf(this.surface), ends: [from, to].map(({ line, at }) => ({ line: lines.indexOf(line), at })) };
  }

  /** Keeps a step to go back to, which ends what could be brought back again. */
  keep(step) {
    this.past.push(step);
    if (this.past.length > TEXT_STEPS) this.past.shift();
    this.future = [];
  }

  /** Makes a change to what is selected: a step that can be taken back, unless it changed nothing or goes on with the last one. */
  apply(change, kind = '') {
    const { surface } = this;
    const { from, to } = this.places();
    const step = this.step();
    const goesOn = this.goesOn(kind);
    const left = change(surface, from, to);

    settleText(surface, left.from, left.to);
    this.held = null;
    this.select(left.from, left.to);
    this.typing = { kind, place: { ...left.to }, time: Date.now() };

    if (markupOf(surface) === step.markup) return;

    if (!goesOn) this.keep(step);
    this.changed();
  }

  /** Puts what is selected under a mark, or takes one off it, and with nothing selected does so with what is typed next. */
  mark(name, value) {
    const { from, to } = this.places();

    if (isBare(from, to)) {
      const marks = withMark(this.marksToGoOn(from, to), name, value);

      this.select(from, to);
      this.hold(marks);
    } else {
      this.apply((...at) => setMark(...at, name, value));
    }
  }

  undo() {
    this.travel(this.past, this.future);
  }

  redo() {
    this.travel(this.future, this.past);
  }

  /** Goes a step back, or forward again, keeping the way there. */
  travel(steps, back) {
    const step = steps.pop();
    if (!step) return;

    back.push(this.step());
    this.surface.replaceChildren(textAsWritten(step.markup, this.pictures));

    const lines = linesIn(this.surface);
    const [from, to] = step.ends.map(({ line, at }) => ({ line: lines[line] ?? lines.at(-1), at }));

    this.held = null;
    this.typing = null;
    this.select(from, to);
    this.changed();
  }

  /** Says that somebody has changed the text, as a field of the browser's says it. A menu that is open is about the text as it was. */
  changed() {
    if (rowMenuOpen?.menu === this.tools.menu) closeRowMenu();

    this.given = null;
    this.check();
    this.tools.draw();
    this.dispatchEvent(new Event('input', { bubbles: true }));
  }

  /**
   * Shows the text as the HTML it is kept as, to be written so, or as it looks. What
   * is written there is read into the text sign by sign, so that a form saved
   * meanwhile saves what is on the screen, and is one step to take back.
   */
  toggleSource() {
    const { surface, source } = this;

    if (source.hidden) {
      this.unwritten = this.step();
      source.value = setInLines(this.unwritten.markup);
    } else if (markupOf(surface) !== this.unwritten.markup) {
      this.keep(this.unwritten);
    }

    source.hidden = !source.hidden;
    surface.hidden = !source.hidden;

    if (source.hidden) {
      this.select(this.kept.from, this.kept.to);
    } else {
      source.setSelectionRange(0, 0);
      source.focus();
    }

    this.tools.draw();
  }
}

/** The marks around a node of a line, as they are written. */
function marksAround(line, node) {
  if (node === line) return {};

  const around = marksAround(line, node.parentNode);

  return node.nodeType === Node.ELEMENT_NODE ? marksIn(node, around) : around;
}

/** Markup with each block, entry and row on a line of its own, for somebody to read. */
function setInLines(markup) {
  return markup.replace(/(?<=>)(?=<(?:li|tr|tbody|\/(?:ul|ol|table|tbody|blockquote))\b)/g, '\n')
    .replace(/(?<=<(?:\/(?:p|h\d|pre|figcaption|ul|ol|blockquote|table)|hr|blockquote)>)(?=<(?:p|h\d|pre|figcaption|ul|ol|blockquote|table|hr)\b)/g, '\n');
}

/** Puts the editors to work, those on the page and those that come. */
function wireTextEditors() {
  customElements.define('text-editor', TextEditor);

  document.addEventListener('selectionchange', () => {
    const { anchorNode } = document.getSelection();

    (anchorNode?.closest ? anchorNode : anchorNode?.parentElement)?.closest('.text-surface')?.parentElement.follow();
  });

  // Before the text itself hears of it, which cuts out of itself what is cut.
  for (const event of ['copy', 'cut']) document.addEventListener(event, notePicturesCopied, true);

  redrawable('text-editors', () => $$('text-editor').forEach((editor) => editor.nameItself()), { installation: true });
}
