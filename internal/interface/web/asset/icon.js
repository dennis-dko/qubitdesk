'use strict';

/*
 * The icon an entry is told apart by - a state, a team, a class of assets: how it
 * is drawn before the entry's name, and <icon-field>, the field of a form it is
 * chosen in.
 *
 * An icon is one of QubitDesk's drawings, in one of its colours or in that of the
 * words beside it, or a picture of the installation's own. The drawings are the
 * symbols of icon.svg in the order they stand there, each with its English name;
 * the other languages have theirs in their dictionaries, as drawing.<name>.
 */

/** The colours a drawing can have, which are the server's model.IconTones. What each looks like in either theme is app.css's. */
const ICON_TONES = ['red', 'orange', 'yellow', 'green', 'teal', 'blue', 'violet', 'grey'];

/** The largest side a picture is sent at for an icon, which the server writes out smaller still. */
const ICON_SEND_SIDE = 256;

/**
 * Puts the drawings into the document, once, where every icon drawn already finds
 * its own as well. The whole file rather than a link into it for each icon, because
 * a field reads out of it what there is to choose from and what each is called.
 */
async function loadDrawings() {
  if ($('#drawings')) return;

  const answer = await fetch('/icon.svg', { credentials: 'same-origin' });
  if (!answer.ok) throw new Error(`/icon.svg ${answer.status}`);

  const file = new DOMParser().parseFromString(await answer.text(), 'image/svg+xml').documentElement;

  file.id = 'drawings';
  file.setAttribute('class', 'sprite');
  file.setAttribute('aria-hidden', 'true');
  file.setAttribute('focusable', 'false');
  if (!$('#drawings')) $('.sprite').after(file);
}

/** An icon as it stands before a name, or nothing where there is none. A screen reader is told nothing of it, because it reads the name. */
function iconOf(icon) {
  if (icon?.picture) return el('img', { class: 'sign', src: icon.picture, alt: '' });
  if (!icon?.name) return null;

  const drawing = spriteIcon(`sign-${icon.name}`, 'sign');

  if (icon.tone) drawing.dataset.tone = icon.tone;

  return drawing;
}

/** An icon that stands for words of its own, which a pointer and a screen reader are told. */
function signInWords(icon, words, ...beside) {
  return el('span', { class: 'sign-alone', role: 'img', 'aria-label': words, title: words }, iconOf(icon), ...beside);
}

/** What a drawing is called, in the reader's language. */
function drawingName(name) {
  return t(`drawing.${name}`, $(`#sign-${name}`)?.dataset.name ?? name);
}

/** What an icon is, in words. */
function iconInWords({ name, tone, picture }) {
  if (picture) return t('icon.own', 'Own picture');
  if (!name) return t('icon.none', 'No icon');

  return tone ? `${drawingName(name)}, ${TONE_NAMES[tone]()}` : drawingName(name);
}

/**
 * IconField is a field of its form by its name, as the browser's own are: emptied
 * and disabled with it, and written down with it while somebody fills it in. It is
 * a button showing the icon chosen, which opens what there is to choose from.
 */
class IconField extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();

    this.internals = this.attachInternals();
    this.icon = {};
    this.tone = '';
  }

  connectedCallback() {
    this.build();
    this.nameItself();
  }

  formResetCallback() {
    this.write(null);
  }

  formDisabledCallback(disabled) {
    this.build();
    this.face.disabled = disabled;
  }

  get name() {
    return this.getAttribute('name') ?? '';
  }

  get type() {
    return this.localName;
  }

  get form() {
    return this.internals.form;
  }

  get disabled() {
    return this.matches(':disabled');
  }

  set disabled(disabled) {
    this.toggleAttribute('disabled', Boolean(disabled));
  }

  /** The icon as text, for whatever writes a form down and puts it back; see draftOf. */
  get value() {
    return Object.keys(this.icon).length ? JSON.stringify(this.icon) : '';
  }

  set value(text) {
    this.write(text ? JSON.parse(text) : null);
  }

  /** What the field hands over: the icon, or one that is nothing, which takes away the one there was. */
  written() {
    return { [this.name]: this.icon };
  }

  /** Puts an icon into the field as a form's script does, and nothing where there is none. */
  write(icon) {
    this.icon = Object.fromEntries(['name', 'tone', 'picture'].filter((part) => icon?.[part]).map((part) => [part, icon[part]]));
    this.tone = this.icon.tone ?? '';
    this.draw();
  }

  /** Takes what somebody chose, and tells the form of it as a field of the browser's does. */
  choose(icon) {
    this.write(icon);
    for (const type of ['input', 'change']) this.dispatchEvent(new Event(type, { bubbles: true }));
  }

  focus(options) {
    this.build();
    this.face.focus(options);
  }

  /** Puts the field together, once: a window that takes a form over the screen moves it there and back. */
  build() {
    if (this.face) return;

    this.face = el('button', {
      type: 'button', form: '', class: 'icon-face', 'aria-haspopup': 'dialog', 'aria-expanded': 'false', onclick: () => this.open(),
    });
    this.file = el('input', { type: 'file', form: '', accept: 'image/png,image/jpeg', hidden: true });
    this.menu = el('div', { class: 'row-menu icon-menu', role: 'dialog', popover: 'manual', hidden: true });
    this.append(this.face, this.file, this.menu);
    this.listen();
  }

  listen() {
    const { menu, file } = this;

    // A press on the label is one on the field, and a press in the field none on the label.
    this.addEventListener('click', (e) => {
      if (e.target === this) this.focus();
      else if (e.target !== file) e.preventDefault();
    });

    menu.addEventListener('keydown', (e) => this.walk(e));
    menu.addEventListener('focusout', (e) => {
      if (e.relatedTarget && !menu.contains(e.relatedTarget)) closeRowMenu();
    });

    file.addEventListener('input', (e) => e.stopPropagation());
    file.addEventListener('change', (e) => {
      e.stopPropagation();
      this.takePicture(file.files[0]).catch((err) => toastFailure(err));
      file.value = '';
    });
  }

  /** Takes a picture somebody chose from their files, in place of a drawing. */
  async takePicture(file) {
    if (!file) return;

    this.choose({ picture: await pictureToSend(file, ICON_SEND_SIDE) });
    closeRowMenu({ focus: true });
  }

  /** Says which field it is in the language in force, by the label around it. */
  nameItself() {
    const [label] = this.internals.labels;

    this.label = label ? leadingText(label).trim() : '';
    this.draw();
  }

  /** Shows the icon chosen on the button, and which it is among those there are to choose from. */
  draw() {
    this.build();

    const said = iconInWords(this.icon);

    this.face.replaceChildren(iconOf(this.icon) ?? '', el('span', {}, said));
    this.face.setAttribute('aria-label', `${this.label}: ${said}`);

    for (const group of $$('[role="radiogroup"]', this.menu)) {
      const cells = $$('[role="radio"]', group);
      const chosen = cells.find((cell) => ('drawing' in cell.dataset ? cell.dataset.drawing === this.icon.name : cell.dataset.tone === this.tone));

      for (const cell of cells) {
        cell.setAttribute('aria-checked', String(cell === chosen));
        cell.tabIndex = cell === (chosen ?? cells[0]) ? 0 : -1;
      }

      if (group.matches('.icon-grid')) group.dataset.tone = this.tone;
    }
  }

  /** Opens what there is to choose from under the button, with the focus on what is chosen, or puts it away. */
  async open() {
    if (rowMenuOpen?.more === this.face) {
      closeRowMenu();

      return;
    }

    try {
      await loadDrawings();
    } catch (err) {
      toastFailure(err);

      return;
    }

    const cell = (said, face, data) => el('button', {
      type: 'button', form: '', class: 'icon-cell', role: 'radio', title: said, 'aria-label': said, ...data,
      onclick: (e) => this.take(e.currentTarget, true),
    }, face);
    const action = (words, act) => el('button', { type: 'button', form: '', class: 'link', onclick: act, text: words });

    this.menu.setAttribute('aria-label', this.label);
    this.menu.replaceChildren(
      el('div', { class: 'icon-tones', role: 'radiogroup', 'aria-label': t('icon.tone', 'Colour') },
        ...['', ...ICON_TONES].map((tone) => cell(TONE_NAMES[tone](), el('span', { class: 'icon-swatch' }), { 'data-tone': tone }))),
      el('div', { class: 'icon-grid', role: 'radiogroup', 'aria-label': t('icon.drawing', 'Drawing') },
        ...$$('#drawings symbol').map(({ id }) => id.replace('sign-', ''))
          .map((name) => cell(drawingName(name), iconOf({ name }), { 'data-drawing': name }))),
      el('div', { class: 'icon-foot' },
        action(t('icon.choose', 'Own picture…'), () => this.file.click()),
        action(t('icon.none', 'No icon'), () => {
          this.choose(null);
          closeRowMenu({ focus: true });
        })),
    );
    this.draw();

    openRowMenu(this.face, this.menu, 0, false);
    $('.icon-grid [tabindex="0"]', this.menu).focus();
  }

  /**
   * Takes what a cell stands for: a drawing, in the colour chosen, or a colour, for
   * the drawing there is and for the next. A drawing pressed is what was looked for,
   * and puts the choice away; a colour, or a drawing the arrows came to, leaves it open.
   */
  take({ dataset: { drawing, tone } }, pressed = false) {
    if (drawing) this.choose({ name: drawing, tone: this.tone });
    else if (this.icon.name) this.choose({ ...this.icon, tone });
    else this.tone = tone;

    this.draw();
    if (drawing && pressed) closeRowMenu({ focus: true });
  }

  /** The keys of the choice: the arrows take the next in the group the focus is in, up and down a row at a time, and Escape puts away the choice and nothing under it. */
  walk(e) {
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      closeRowMenu({ focus: true });

      return;
    }

    const cells = $$('[role="radio"]', e.target.closest('[role="radiogroup"]') ?? this.face);
    const at = cells.indexOf(e.target);
    if (at < 0) return;

    const row = Math.max(1, cells.findIndex((cell) => cell.offsetTop > cells[0].offsetTop));
    const to = { ArrowRight: at + 1, ArrowLeft: at - 1, ArrowDown: at + row, ArrowUp: at - row, Home: 0, End: cells.length - 1 }[e.key];
    if (to === undefined) return;

    e.preventDefault();
    if (!cells[to]) return;

    this.take(cells[to]);
    cells[to].focus();
  }
}

/** Puts the icon fields to work, those on the page and those that come. */
function wireIconFields() {
  customElements.define('icon-field', IconField);

  // An entry keeps its name where the drawings do not arrive, and opening a field asks for them again.
  loadDrawings().catch(() => {});

  redrawable('icon-fields', () => $$('icon-field').forEach((field) => field.nameItself()), { installation: true });
}
