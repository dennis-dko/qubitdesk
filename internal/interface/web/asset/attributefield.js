'use strict';

/*
 * The fields of what an asset holds beyond its name and its states: one for each attribute of
 * its class, and one for each time that occurs, which somebody adds and takes away as often as
 * the class's definition lets them.
 */

/** What the fields know while no class is shown: nothing to fill in, and nothing to choose from. */
const NO_CLASS = { attributes: [], lists: new Map(), names: new Map() };

/**
 * AttributeFields is a field of its form by its name, as the browser's own are: emptied with it,
 * and written down with it while somebody fills it in. The boxes in it are the form's as well,
 * which holds them to what their attributes ask for, and have no names of their own.
 *
 * It keeps the lists its boxes choose from and what the records chosen are called itself. The
 * page reads both again whenever it loads its screens, and a box added after that would choose
 * from nothing.
 */
class AttributeFields extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();

    this.internals = this.attachInternals();
    this.forget();
  }

  formResetCallback() {
    stopRedrawing(`attributes:${this.name}`);
    this.forget();
    this.replaceChildren();
  }

  get name() {
    return this.getAttribute('name') ?? '';
  }

  get form() {
    return this.internals.form;
  }

  /** Forgets the class on show, with what was filled in for it and for any other. */
  forget() {
    this.classId = 0;
    this.known = NO_CLASS;
    this.parts = [];
    this.begun = null;
    this.left = new Map();
  }

  /**
   * What is filled in as it stands, empty boxes included, with the class it is said of and what
   * the records chosen are called, for whatever writes a form down and puts it back; see draftOf.
   * What is put back for a class that is not on show yet waits until it is.
   */
  get draft() {
    if (this.begun) return this.begun;

    const data = this.read();
    const names = [];

    for (const { attribute, value: id } of valuesSaid(this.known.attributes, data)) {
      const record = `${recordKindOf(attribute.type)?.path}/${id}`;
      if (this.known.names.has(record)) names.push([record, this.known.names.get(record)]);
    }

    return { classId: this.classId, data, names };
  }

  set draft(begun) {
    this.begun = begun;
    if (begun.classId === this.classId) this.show(begun.classId, this.known);
  }

  /** What the field hands over: whatever is said in it, by attribute, as the API takes it. */
  written() {
    return { [this.name]: saidOf(this.known.attributes, this.read()) };
  }

  /**
   * Shows what a class asks for - `known` is what readClass answers - holding what was begun for
   * it, or `held`, which is what the asset being changed holds, or else what is filled in for the
   * class on show as far as both ask alike. That one keeps what was filled in, for whoever comes
   * back to it.
   */
  show(classId, known, held = null) {
    const begun = this.begun?.classId === classId ? this.begun : null;
    const data = begun?.data ?? held ?? this.broughtTo(classId, known.attributes);

    this.begun = null;
    this.classId = classId;
    this.known = { ...known, names: new Map([...this.known.names, ...known.names, ...begun?.names ?? []]) };

    // What there is to hold now, and what is filled in by then in the language chosen next.
    let holding = [data, !begun && Boolean(held)];

    redrawable(`attributes:${this.name}`, () => {
      this.draw(...holding);
      holding = [];
    });
  }

  /** What is filled in for the class on show, as another class takes it. */
  broughtTo(classId, attributes) {
    const written = this.read();
    if (classId === this.classId) return written;

    this.left.set(this.classId, written);

    return carriedOver(attributes, this.known.attributes, written, this.left.get(classId));
  }

  /**
   * Draws a field for everything the class asks for, holding what `data` says of it. `kept` is
   * for what an asset holds, which is not asked for what it was kept without.
   */
  draw(data = this.read(), kept = false) {
    this.parts = this.known.attributes.map((attribute) => new AttributePart(this, attribute, data[attribute.key], kept));
    this.replaceChildren(...this.parts.map(({ box }) => box));
  }

  /** What is filled in, by attribute: each time one occurs, with what stands beneath it. */
  read() {
    return Object.fromEntries(this.parts.map((part) => [part.attribute.key, part.read()]));
  }

  /** Tells the form that a field was added or taken away, as the browser tells it of what is typed. */
  changed() {
    this.dispatchEvent(new Event('input', { bubbles: true }));
  }
}

/**
 * Which occurrences of an attribute are said, by their places. One that says nothing is left out
 * as long as enough of them are left: a box nobody wrote in is an offer to, and kept with the
 * asset it would make every untouched save another version.
 */
function placesSaid({ countMin }, occurrences) {
  const places = [...occurrences.keys()];

  for (let i = places.length - 1; i >= 0 && places.length > countMin; i -= 1) {
    if (!saysSomething(occurrences[i])) places.splice(i, 1);
  }

  return places;
}

/** What of some attributes is said, as the API takes it. */
function saidOf(attributes, data) {
  const said = {};

  for (const attribute of attributes) {
    const { key, sub } = attribute;
    const occurrences = data[key] ?? [];
    const kept = placesSaid(attribute, occurrences).map((at) => (
      sub?.length ? { ...occurrences[at], sub: saidOf(sub, occurrences[at].sub ?? {}) } : occurrences[at]));

    if (kept.length) said[key] = kept;
  }

  return said;
}

/**
 * What an asset's form calls the field a refusal is about. The server names it by the keys that
 * lead to it, each with which of several it is among those that were said; the form by their
 * names, numbered as its fields are. A key the form knows nothing of stands for itself: its class
 * asks for it only since the form was opened.
 */
function attributePath(path) {
  const { data: fields } = $('#form-asset').elements;
  let { attributes } = fields.known;
  let data = fields.read();

  return path.split('::').map((step) => {
    const [key, place] = step.split('[');
    const attribute = attributes.find((known) => known.key === key);
    const occurrences = data[key] ?? [];
    const at = attribute ? placesSaid(attribute, occurrences)[(parseInt(place, 10) || 1) - 1] ?? 0 : 0;

    attributes = attribute?.sub ?? [];
    data = occurrences[at]?.sub ?? {};

    if (!attribute) return step;

    return occurrences.length > 1 ? `${attributeName(attribute)} ${at + 1}` : attributeName(attribute);
  }).join(' › ');
}

/**
 * What was filled in for one class as another takes it: whatever both ask for alike, section by
 * section, and of the rest what was filled in for the other before.
 */
function carriedOver(to, from, data, before = {}) {
  const carried = {};

  for (const attribute of to) {
    const { key, sub, countMax } = attribute;
    const alike = from.find((other) => asksAlike(attribute, other));
    const given = alike ? (data[key] ?? []).filter(saysSomething) : [];

    if (given.length) {
      carried[key] = given.slice(0, countMax).map((occurrence, i) => (sub?.length ? {
        ...occurrence, sub: carriedOver(sub, alike.sub ?? [], occurrence.sub ?? {}, before[key]?.[i]?.sub),
      } : occurrence));
    } else if (before[key]) {
      carried[key] = before[key];
    }
  }

  return carried;
}

/** Whether two classes ask for the same with an attribute each: by the same key, for the same kind of value out of the same choice. */
function asksAlike(one, other) {
  const asked = ({ key, type, catalog, classes }) => JSON.stringify([key, type, catalog ?? '', classes ?? []]);

  return asked(one) === asked(other);
}

/** AttributePart is one attribute of the class on show: a field for each time it occurs, and the ways to have one more and one fewer. */
class AttributePart {
  constructor(fields, attribute, given, kept) {
    this.fields = fields;
    this.attribute = attribute;
    this.occurrences = [];

    this.first = el('button', {
      type: 'button',
      class: 'link attribute-first',
      'data-does': 'add',
      'aria-label': fillIn(t('asset.addOne', 'Add: {0}'), [attributeName(attribute)]),
      onclick: () => this.more(),
    }, spriteIcon('icon-plus'), el('span', { text: attributeName(attribute) }));
    this.box = el('div', { class: 'attribute', 'data-key': attribute.key }, this.first);

    for (const said of given ?? []) this.add(said, kept);
    while (this.occurrences.length < this.fewest(given, kept)) this.add({}, kept);
    this.count();
  }

  /**
   * How often the attribute occurs to begin with: as often as its class starts it with - but where
   * an asset was kept without it and it may not be left empty, no more often than it has to, or
   * the asset could not be kept again before that was found out.
   */
  fewest(given, kept) {
    const { countMin, countDefault, required } = this.attribute;

    return given || (kept && required) ? countMin : Math.max(countMin, countDefault);
  }

  add(said, kept) {
    const occurrence = new AttributeOccurrence(this, said, kept);

    this.occurrences.push(occurrence);
    this.box.append(occurrence.box);

    return occurrence;
  }

  /** Has the attribute occur once more, with the focus in what came. */
  more() {
    const added = this.add({}, false);

    this.count();
    this.fields.changed();
    added.focus();
  }

  /** Takes an occurrence away, with the focus on what the one in its place offers, or where the attribute is added again. */
  fewer(occurrence) {
    const at = this.occurrences.indexOf(occurrence);

    this.occurrences.splice(at, 1);
    occurrence.box.remove();
    this.count();
    this.fields.changed();

    const near = [this.occurrences[at], this.occurrences.at(-1)].filter(Boolean).flatMap(({ removes, adds }) => [removes, adds]);
    (near.find((button) => !button.hidden) ?? this.first).focus();
  }

  /** Offers one more and one fewer as the class allows it, and tells several of one apart by their numbers. */
  count() {
    const { countMin, countMax } = this.attribute;
    const { length } = this.occurrences;
    const name = attributeName(this.attribute);

    this.first.hidden = length > 0;
    this.occurrences.forEach((occurrence, i) => occurrence.stand(length > 1 ? `${name} ${i + 1}` : name, {
      more: i === length - 1 && length < countMax,
      fewer: length > countMin,
    }));
  }

  read() {
    return this.occurrences.map((occurrence) => occurrence.read());
  }
}

/** AttributeOccurrence is one time an attribute occurs: the box its value is written in, and the attributes beneath it. */
class AttributeOccurrence {
  constructor(part, { value = '', sub = {} }, kept) {
    const { attribute, fields } = part;
    const section = attribute.type === 'Section';

    this.attribute = attribute;
    this.parts = (attribute.sub ?? []).map((beneath) => new AttributePart(fields, beneath, sub[beneath.key], kept));
    this.removes = this.button('remove', 'icon-minus', () => part.fewer(this));
    this.adds = this.button('add', 'icon-plus', () => part.more());
    this.value = section ? null : valueBox(attribute, value, fields.known);

    const does = el('span', { class: 'attribute-does' }, this.removes, this.adds);
    const beneath = this.parts.map(({ box }) => box);

    if (section) {
      this.called = el('span');
      this.box = el('fieldset', { class: 'form-group' }, el('legend', {}, this.called, does),
        el('div', { class: 'form-grid' }, ...beneath));

      return;
    }

    this.called = el('label', {}, attributeName(attribute), ...this.value.boxes);
    this.box = el('div', { class: 'attribute-value' }, this.called, does);

    // By itself rather than kept for the next language, which these fields are drawn anew in.
    enhanceDateFields(this.called, { kept: false });

    if (attribute.type === 'TextArea') this.box.classList.add('wide');
    if (recordKindOf(attribute.type)) this.box.classList.add('broad');
    if (beneath.length) this.box = el('div', { class: 'attribute-with form-grid' }, this.box, ...beneath);
  }

  button(does, icon, onclick) {
    return el('button', { type: 'button', class: 'link', 'data-does': does, onclick }, spriteIcon(icon));
  }

  /** Has the occurrence stand where it is by now: called by its name and, among several, its number, and offering what can be done from there. */
  stand(called, { more, fewer }) {
    setLeadingText(this.called, called);
    this.value?.call(called);

    for (const [button, offered, words] of [
      [this.adds, more, fillIn(t('asset.addOne', 'Add: {0}'), [attributeName(this.attribute)])],
      [this.removes, fewer, fillIn(t('asset.removeOne', 'Remove: {0}'), [called])],
    ]) {
      button.hidden = !offered;
      button.title = words;
      button.setAttribute('aria-label', words);
    }
  }

  /** Takes the focus to the first box of it, or to what can be done with it where it has none. */
  focus() {
    ($('input:not(.date-native), select, textarea', this.box) ?? $('button:not([hidden])', this.box))?.focus();
  }

  read() {
    const value = this.value?.said() ?? '';

    return {
      ...(value ? { value } : {}),
      ...(this.parts.length ? { sub: Object.fromEntries(this.parts.map((part) => [part.attribute.key, part.read()])) } : {}),
    };
  }
}

/**
 * The boxes a value of an attribute's type is written in, which stand under its name: `said`
 * answers the value as the API takes it, and `call` names what their label does not name.
 */
function valueBox(attribute, value, known) {
  const { type, required, maxLength } = attribute;
  const plain = (box) => ({ boxes: [box], said: () => box.value, call: () => {} });

  switch (type) {
    case 'TextArea':
      return plain(el('textarea', { rows: '3', maxlength: '50000', required, text: value }));
    case 'Date': {
      const day = el('input', { type: 'date', required, value });

      return { ...plain(day), call: () => setDateField(day, day.value) };
    }
    case 'DateTime':
      return momentBox(value, required);
    case 'GeneralCatalog': {
      const entries = (known.lists.get(attribute.catalog) ?? [])
        .filter(({ id, valid }) => valid || (known.keeps && String(id) === value));
      const list = el('select', { required }, el('option', { value: '', text: '–' }),
        ...catalogChoices(entries).map(({ value: id, label }) => el('option', { value: id, text: label })));
      list.value = entries.some(({ id }) => String(id) === value) ? value : '';

      return plain(list);
    }
    case 'Contact':
    case 'Organisation':
    case 'CIClassReference':
      return recordBox(attribute, value, known);
    default:
      return plain(el('input', { type: 'text', maxlength: String(maxLength || 50000), required, value }));
  }
}

/** The boxes a moment is written in, its day and its time in the reader's zone. One left as it was is the moment it was, to the second. */
function momentBox(value, required) {
  const was = value ? dayAndTimeIn(value, readerZone()) : { day: '', time: '' };
  const day = el('input', { type: 'date', required, value: was.day });
  const time = el('input', { type: 'time', value: was.time });

  return {
    boxes: [el('span', { class: 'box-pair' }, day, time)],
    said: () => {
      if (day.value === was.day && time.value === was.time) return value;

      return day.value ? momentIn(day.value, time.value, readerZone()) : '';
    },
    call: () => setDateField(day, day.value),
  };
}

/**
 * The boxes a record is chosen in: a search, and the choice of what it finds, which always keeps
 * the one already chosen. Another asset is looked for among the classes the attribute names.
 * Whoever may not read the customers finds none of them: a sentence stands in the search's place,
 * and the choice holds what the asset names, to keep or to take away.
 */
function recordBox(attribute, value, known) {
  const kind = recordKindOf(attribute.type);
  const search = el('input', {
    type: 'search', maxlength: '255', 'data-not-an-edit': '', placeholder: t('asset.findHint', 'name or number'),
  });
  const choice = el('select', { required: attribute.required });

  const offer = (found) => {
    const chosen = choice.value;
    const options = found.map((record) => [String(record.id), kind.describe(record)]);

    if (chosen && !options.some(([id]) => id === chosen)) options.unshift([chosen, calledIn(known.names, kind, chosen).said]);
    choice.replaceChildren(el('option', { value: '', text: '–' }), ...options.map(([id, said]) => el('option', { value: id, text: said })));
    choice.value = chosen;
  };

  choice.append(el('option', { value, text: '' }));
  offer([]);

  choice.addEventListener('change', () => {
    if (choice.value) known.names.set(`${kind.path}/${choice.value}`, { said: choice.selectedOptions[0].textContent });
  });

  let pending;

  search.addEventListener('input', () => {
    clearTimeout(pending);
    pending = setTimeout(() => findRecords(attribute, search.value, choice, offer).catch((err) => toastFailure(err)), 250);
  });

  const unseen = el('span', { class: 'muted', text: t('asset.customersUnseen', 'You may not see customers, so you cannot choose one here.') });

  return {
    boxes: [el('span', { class: 'box-pair' }, can(kind.right) ? search : unseen, choice)],
    said: () => choice.value,
    call: (called) => {
      search.setAttribute('aria-label', fillIn(t('asset.searchFor', 'search for {0}'), [called]));
      choice.setAttribute('aria-label', called);
    },
  };
}

/** Looks for the records an attribute may name, and offers what the newest search for its choice found. */
async function findRecords(attribute, words, choice, offer) {
  const kind = recordKindOf(attribute.type);
  const query = new URLSearchParams({ q: words.trim(), limit: String(SEARCH_OFFERS), ...kind.asks });

  if (attribute.type === 'CIClassReference') {
    const classes = assetLists.classes.filter(({ name }) => (attribute.classes ?? []).includes(name));
    query.set('class', classes.map(({ id }) => id).join(',') || '0');
  }

  const newest = beginLoad(choice);
  const found = (await api(`${kind.path}?${query}`))?.items ?? [];

  if (newest()) offer(found);
}

/** Puts the attribute fields to work. */
function wireAttributeFields() {
  customElements.define('attribute-fields', AttributeFields);
}
