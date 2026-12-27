'use strict';

/*
 * What makes the text somebody formats a field of its form. It stands there as the
 * browser's own fields do - by its name, required, held to a length, emptied and
 * disabled with its form - so that a form does not need to know which of its fields
 * takes formatting. What it hands over is one of two things and never both: the
 * words where nobody formatted them, or the markup the server reads the words out
 * of (see written).
 *
 * How the text is written in is texteditor.js's.
 */

/** TextField is a formatted text as a field of a form. What it is put together from is the editor's to say; see TextEditor.build. */
class TextField extends HTMLElement {
  static formAssociated = true;

  static observedAttributes = ['maxlength', 'placeholder', 'required'];

  constructor() {
    super();

    this.internals = this.attachInternals();
    this.given = { words: '', markup: '' };
    this.pictures = new Map();
    this.refusal = '';
  }

  connectedCallback() {
    this.build();
    this.nameItself();
  }

  attributeChangedCallback() {
    this.check();
  }

  formResetCallback() {
    this.write('');
  }

  formDisabledCallback(disabled) {
    this.build();
    this.surface.contentEditable = String(!disabled);
    this.surface.tabIndex = disabled ? -1 : 0;
    this.source.disabled = disabled;
    this.tools.draw();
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

  get required() {
    return this.hasAttribute('required');
  }

  set required(required) {
    this.toggleAttribute('required', Boolean(required));
  }

  get disabled() {
    return this.matches(':disabled');
  }

  set disabled(disabled) {
    this.toggleAttribute('disabled', Boolean(disabled));
  }

  get maxLength() {
    return Number(this.getAttribute('maxlength') ?? -1);
  }

  get placeholder() {
    return this.getAttribute('placeholder') ?? '';
  }

  set placeholder(words) {
    this.setAttribute('placeholder', words);
  }

  get validity() {
    return this.internals.validity;
  }

  get validationMessage() {
    return this.internals.validationMessage;
  }

  get willValidate() {
    return this.internals.willValidate;
  }

  checkValidity() {
    return this.internals.checkValidity();
  }

  reportValidity() {
    return this.internals.reportValidity();
  }

  setCustomValidity(refusal) {
    this.refusal = refusal;
    this.check();
  }

  /** The words of the text, without their formatting: those it was given until somebody changes them. */
  get value() {
    return this.given ? this.given.words : wordsOfText(this.surface);
  }

  set value(words) {
    this.write(words);
  }

  /** The text as markup, or nothing where it has no formatting. */
  get markup() {
    if (this.given) return this.given.markup;

    return isPlain(this.surface) ? '' : markupOf(this.surface);
  }

  /** What stands in the field, to be put back over a reload as it stood, down to the line somebody was about to write in; see draftOf. */
  get draft() {
    return markupOf(this.surface);
  }

  set draft(markup) {
    const text = textAsWritten(markup, new Map([...picturesPutIn, ...this.pictures]));

    for (const { dataset: { cid } } of text.querySelectorAll('img')) if (!this.pictures.has(cid)) this.pictures.set(cid, picturesPutIn.get(cid));
    this.begin(text);
  }

  /**
   * What the field hands over, by the names a request knows it under: the words
   * where nothing is formatted, or the markup, whose words the server reads out of
   * it. A text that was emptied is handed over as no words, because markup that says
   * nothing takes the formatting away and leaves the words.
   */
  written(name = this.name) {
    const markup = this.value && this.markup;

    return markup ? { [`${name}Html`]: markup } : { [name]: this.value };
  }

  /**
   * The files of the pictures standing in the text, as a request takes them along with
   * it: each with the id its markup names it by, and none that is among `there`, which
   * the server has already. One of an article here is fetched, to be this text's as well.
   */
  pictureFiles(there = new Map()) {
    const shown = new Set($$('img', this.surface).map((picture) => picture.dataset.cid));

    return Promise.all([...shown].filter((id) => !there.has(id)).map(async (contentId) => {
      const { name, address } = this.pictures.get(contentId);
      const held = address.startsWith('data:');
      const [head, content] = (held ? address : await dataURLOf(await fetchFile(address))).split(',');

      return {
        filename: held ? name : decodeURIComponent(address.split('/').at(-1)),
        contentType: head.slice('data:'.length, head.indexOf(';')), contentId, content,
      };
    }));
  }

  /**
   * Puts a text into the field as a form's script does, with the pictures there are
   * files for, to be handed over as it was given until somebody writes in it.
   */
  write(words, markup, pictures = new Map()) {
    const text = textFrom(words, markup, pictures);

    this.pictures = new Map(pictures);
    this.begin(text, { words: words || wordsOfText(text), markup: markup || '' });
  }

  /** Tells the field of more pictures: a draft, a step back and the HTML of a text name theirs by the ids alone. */
  learn(pictures) {
    for (const [id, picture] of pictures) this.pictures.set(id, picture);
  }

  /** Begins with a text in the field nobody can go back behind: one it is given, or one somebody has written. */
  begin(text, given = null) {
    this.build();
    this.fill(text);
    this.given = given;
    this.past = [];
    this.future = [];
    this.typing = null;
    this.held = null;
    this.surface.hidden = false;
    this.source.hidden = true;
    this.check();
    this.tools.draw();
  }

  /** Has another text stand in the field, with the cursor at its start. */
  fill(text) {
    this.surface.replaceChildren(text);
    settleText(this.surface);

    const start = { line: linesIn(this.surface)[0], at: 0 };

    this.kept = { from: start, to: start };
  }

  /** Holds the text to the rules of the field, as the browser holds a field of its own. */
  check() {
    if (!this.surface) return;

    const words = this.value;
    const [first, ...others] = this.surface.children;
    const refused = {
      valueMissing: this.required && !words.trim(),
      tooLong: this.maxLength >= 0 && [...words].length > this.maxLength,
      customError: Boolean(this.refusal),
    };

    // What it is refused for is said by wireValidityMessages, in the language of the
    // screen; until then there has to be something.
    this.internals.setValidity(refused, Object.values(refused).includes(true) ? this.refusal || this.localName : '', this.surface);
    this.internals.setFormValue(words);
    this.surface.setAttribute('aria-required', String(this.required));
    this.surface.setAttribute('data-hint', !words && !others.length && first.localName === 'p' ? this.placeholder : '');
  }

  /** Takes the name of the label around the field, which names the field and not what it is put together from. */
  nameItself() {
    const [label] = this.internals.labels;
    const words = label ? leadingText(label).trim() : '';

    this.surface.setAttribute('aria-label', words);
    this.source.setAttribute('aria-label', words);
    this.tools.nameThem(words);
  }
}
