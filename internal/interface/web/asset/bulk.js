'use strict';

/*
 * Several records changed at once, on a screen the ticked rows of a list lead to: what is changed
 * of them and what they are linked with, a line for each, over the records it is done to, each of
 * which can still be left out - and the run through them, one after another.
 */

/** What can be done to a property. Clearing it alone takes no value. */
const BULK_WAYS = {
  set: () => t('bulk.set', 'Change to'),
  add: () => t('bulk.add', 'Add'),
  clear: () => t('bulk.clearValue', 'Clear'),
};

/** Some values with more of them, each once. */
const withMore = (says, more) => [...new Set([...says, ...more])];

/** Words parted by commas with more of them behind, each once. */
const withMoreWords = (says, more) => withMore(...[says, more].map((words) => words.split(',').map((word) => word.trim()).filter(Boolean))).join(', ');

/** A text with a line more under it, or as it is where it has that line already. */
const withALineMore = (says, line) => (`\n${says}\n`.includes(`\n${line}\n`) ? says : [says, line].filter(Boolean).join('\n'));

/**
 * A property the form of its kind of record has a field for, called and bounded as that field is.
 * One whose text can be added to says how that is done, as `more`.
 */
function propertyIn(form, name, { ways = ['set', 'clear'], more } = {}) {
  const field = () => $(form).elements[name];

  return {
    name,
    ways: more ? ['set', 'add', 'clear'] : ways,
    called: () => leadingText(field().closest('label')).trim(),
    box: (value) => boxLike(field(), value),
    into: async (body, value = '', way, read) => {
      body[name] = way === 'add' ? more((await read())[name], value.trim()) : value;
    },
  };
}

/** A property chosen from what is offered now, called as the field of the form is, which offers it once the form is open. */
function choiceIn(form, name, offered, sent = (value) => value) {
  return {
    ...propertyIn(form, name, { ways: ['set'] }),
    box: (value) => choiceBox(value, offered(), true),
    into: (body, value) => { body[name] = sent(value); },
  };
}

/** How the values of one of the installation's own fields are added to, by the types whose can be. */
const OWN_FIELD_MORE = {
  multiselect: withMore,
  textarea: ([says = ''], [line = '']) => [withALineMore(says, line)],
};

/** The installation's own fields of a kind of record as properties, as long as they are offered. */
function ownProperties(object) {
  return cache.dynamicFields.filter((field) => field.object === object && field.valid).map((field) => ({
    name: `fields.${field.name}`,
    ways: ['set', ...(OWN_FIELD_MORE[field.type] ? ['add'] : []), ...(field.type === 'checkbox' ? [] : ['clear'])],
    called: () => fieldLabel(field),
    box: (value) => ownFieldBox(field, value),
    into: async (body, value, way, read) => {
      let says = ownFieldSays(field, value);
      if (way === 'add') says = OWN_FIELD_MORE[field.type]((await read()).fields?.[field.name] ?? [], says);

      body.fields = { ...body.fields, [field.name]: says };
    },
  }));
}

/** The boxes a value of one of the installation's own fields is written in or chosen in. */
function ownFieldBox(field, value) {
  const bounds = { required: true, maxLength: field.maxLength || MAX_FIELD_VALUE_LENGTH };
  const offered = field.options.map((option) => ({ value: option.key, label: fieldOptionLabel(field, option) }));

  switch (field.type) {
    case 'textarea': return linesBox(value, bounds);
    case 'selection': return choiceBox(value, offered, true);
    case 'multiselect': return choicesBox(value, offered, true);
    case 'date': return dayBox(value, true);
    case 'datetime': return momentBox(value, true);
    case 'checkbox': return yesOrNoBox(value, true);
    default: return textBox(value, bounds);
  }
}

/** What such a field is sent holding: every value there is, and a tick as a 1. */
function ownFieldSays(field, value = []) {
  if (field.type === 'checkbox') return value === 'true' ? ['1'] : [];

  return [value].flat().map((each) => each.trim()).filter(Boolean);
}

/** The organisations a contact belongs to: made one alone, given one more, or taken away. */
const ORGANISATIONS_OF_A_CONTACT = {
  name: 'organisationIds',
  ways: ['set', 'add', 'clear'],
  called: () => t('field.organisationIds', 'Organisations'),
  box: (value) => recordBox(value, recordKindOf('Organisation'), { required: true, names: bulkShown.names }),
  into: async (body, value, way, read) => {
    if (way === 'clear') body.clearOrganisation = true;
    if (way === 'set') body.organisationIds = [Number(value)];
    if (way === 'add') body.organisationIds = withMore((await read()).organisations.map(({ id }) => id), [Number(value)]);
  },
};

/** Whether a contact sees its organisation's tickets, which is either way. */
const SEES_ITS_ORGANISATION = {
  name: 'seesOrganisation',
  ways: ['set'],
  called: () => t('customer.seesOrganisation', "Sees the organisation's tickets in the portal as well"),
  box: (value) => yesOrNoBox(value, true),
  into: (body, value) => { body.seesOrganisation = value === 'true'; },
};

/** The language an article is written in. That it is for readers of every one is chosen here like another, and sent as none. */
const LANGUAGE_OF_AN_ARTICLE = choiceIn('#form-faq-article', 'language',
  () => [{ value: 'every', label: t('faq.everyLanguage', 'every language') }, ...FAQ_CHOICES.language()],
  (value) => (value === 'every' ? '' : value));

/** Whether two classes ask for the same with an attribute each, as often and within the same bounds, which a section has none of. */
const asksTheSame = (one, other) => asksAlike(one, other) && (one.type === 'Section'
  || ['countMin', 'countMax', 'required', 'maxLength'].every((bound) => (one[bound] || 0) === (other[bound] || 0)));

/**
 * What every one of some classes asks for, each attribute behind those it stands beneath. One that
 * can occur several times with others beneath it is left out, and these with it: a line says one
 * value.
 */
function attributesInCommon([first = [], ...others], above = []) {
  return first.flatMap((attribute) => {
    const same = others.map((asked) => asked.find((other) => asksTheSame(attribute, other)));
    if (!same.every(Boolean) || (attribute.countMax > 1 && attribute.sub?.length)) return [];

    const path = [...above, attribute];
    const beneath = attributesInCommon([attribute, ...same].map(({ sub = [] }) => sub), path);

    return attribute.type === 'Section' ? beneath : [path, ...beneath];
  });
}

/** Reads what the classes of some assets ask for by now, by their ids, and what of it they have in common, with the lists that picks from. */
async function readWhatIsAsked(items) {
  const classes = [...new Set(items.map(({ classId }) => classId))];
  const asked = await Promise.all(classes.map(async (id) => (await classDefinitions(id, { anew: true }))[0]?.attributes ?? []));
  const common = attributesInCommon(asked);

  return { asked: new Map(classes.map((id, i) => [id, asked[i]])), common, lists: await readListsOf(common.map((path) => path.at(-1))) };
}

/**
 * What an asset says of an attribute, under the section it stands in. One that can occur several
 * times is made one alone or given one more; whatever stands beneath any other stays.
 */
function attributeProperty(path) {
  const attribute = path.at(-1);
  const { key, type, countMin, countMax, required } = attribute;
  const called = (section) => () => path.filter((each) => (each.type === 'Section') === section).map(attributeName).join(' › ');

  return {
    name: `data.${path.map((each) => each.key).join('.')}`,
    ways: ['set', ...(countMax > 1 || type === 'TextArea' ? ['add'] : []), ...(countMin && required ? [] : ['clear'])],
    under: called(true),
    called: called(false),
    box: (value) => valueBox({ ...attribute, required: true }, value, { lists: bulkShown.known.lists, names: bulkShown.names }),
    into: async (body, value = '', way, read) => {
      let { version: { data } } = await read();
      for (const above of path.slice(0, -1)) data = ((data[above.key] ??= [])[0] ??= {}).sub ??= {};

      const says = data[key] ?? [];
      const said = value.trim();

      if (countMax === 1) data[key] = [{ ...says[0], value: way === 'add' ? withALineMore(says[0]?.value ?? '', said) : said }];
      else if (way !== 'add') data[key] = [{ value: said }];
      else if (!says.some((each) => each.value === said)) data[key] = [...says, { value: said }];
    },
  };
}

/** The attributes some assets have in common as properties, but for those naming what the reader may not see. */
function attributeProperties({ common }) {
  return common.filter((path) => can(recordKindOf(path.at(-1).type)?.right ?? 'assets:write')).map(attributeProperty);
}

/**
 * Keeps the next version of an asset: what it says now and what is said of it here, as far as its
 * class asks for it by now. One that says all of that already gets none. A refusal names an
 * attribute as it was sent.
 */
async function keepTheNextVersion({ path, read, known }, said) {
  const { classId, version: { id: basedOn, name, deploymentStateId, incidentStateId, data } } = await read();
  const attributes = known.asked.get(classId);
  const sent = { attributes, data: saidOf(attributes, data) };

  try {
    await api(`${path}/versions`, {
      method: 'POST',
      body: JSON.stringify({ basedOn, name, deploymentStateId, incidentStateId, ...said, data: sent.data }),
    });
  } catch (err) {
    if (err.refusal?.code === 'configItemUnchanged') return;
    if (err.refusal) err.refusal.sent = sent;

    throw err;
  }
}

/** Changes a record a request says nothing of but what is changed, with the version it was read in where it was read for that. */
function changeOne({ path, now }, said) {
  return api(path, { method: 'PUT', body: JSON.stringify({ ...said, version: now?.version }) });
}

const ADDRESS = ['street', 'postalCode', 'city', 'country'];

/**
 * The kinds of record that can be changed several at once, by what an address calls them: where
 * they are read and changed, the list they are chosen in with what its cells say, what one is
 * called where it stands alone and several are, whether the reader may change one and what is said
 * where they may not, and which of their properties can be changed, in the order the form asks for
 * them. What tells one from another, a name or a number, is not among those; several assets can be
 * called the same, and are.
 *
 * A kind says as well what its properties are worked out from, which is what it `reads` with the
 * records; which of them are `past` their use, where that is not said by their validity; how one is
 * changed, where that takes more than sending what is; and what it is called where it is `linked`,
 * which not every kind can be.
 */
const BULK_KINDS = {
  organisations: {
    path: '/organisations',
    list: '#table-organisation',
    cells: ORGANISATION_CELLS,
    called: organisationCalled,
    things: () => THINGS.organisations(),
    mayChange: () => can('customers:write'),
    readOnly: () => t('customer.readOnly', 'You may read the customers, but not change them.'),
    properties: () => [
      ...['url', ...ADDRESS].map((name) => propertyIn('#form-organisation', name)),
      propertyIn('#form-organisation', 'note', { more: withALineMore }),
      propertyIn('#form-organisation', 'validity', { ways: ['set'] }),
      ...ownProperties('organisation'),
    ],
  },
  contacts: {
    path: '/contacts',
    list: '#table-contact',
    cells: CONTACT_CELLS,
    called: contactCalled,
    things: () => THINGS.contacts(),
    mayChange: () => can('customers:write'),
    readOnly: () => t('customer.readOnly', 'You may read the customers, but not change them.'),
    properties: () => [
      ORGANISATIONS_OF_A_CONTACT,
      propertyIn('#form-contact', 'note', { more: withALineMore }),
      propertyIn('#form-contact', 'validity', { ways: ['set'] }),
      SEES_ITS_ORGANISATION,
      ...[...ADDRESS, 'phone', 'mobile', 'fax'].map((name) => propertyIn('#form-contact', name)),
      ...ownProperties('contact'),
    ],
  },
  faq: {
    path: '/faq/articles',
    list: '#table-faq',
    cells: FAQ_ARTICLE_CELLS,
    called: faqArticleCalled,
    things: () => THINGS.faqArticles(),
    mayChange: () => can('faq:write'),
    readOnly: () => t('faq.articlesReadOnly', 'You may read the articles, but not change them.'),
    properties: () => [
      choiceIn('#form-faq-article', 'categoryId', FAQ_CHOICES.categoryId, Number),
      choiceIn('#form-faq-article', 'visibility', FAQ_CHOICES.visibility),
      LANGUAGE_OF_AN_ARTICLE,
      propertyIn('#form-faq-article', 'keywords', { more: withMoreWords }),
      propertyIn('#form-faq-article', 'validity', { ways: ['set'] }),
    ],
  },
  assets: {
    path: '/cmdb/items',
    list: '#table-asset',
    cells: ASSET_CELLS,
    called: assetCalled,
    things: () => THINGS.assets(),
    mayChange: canChangeAsset,
    readOnly: () => t('asset.someReadOnly', 'You may read these assets, but not change them.'),
    reads: readWhatIsAsked,
    properties: (known) => [
      propertyIn('#form-asset', 'name', { ways: ['set'] }),
      choiceIn('#form-asset', 'deploymentStateId', () => catalogChoices(stillOffered(assetLists.deployment)), Number),
      choiceIn('#form-asset', 'incidentStateId', () => catalogChoices(stillOffered(assetLists.incident)), Number),
      ...attributeProperties(known),
    ],
    past: pastItsUse,
    change: keepTheNextVersion,
    linked: 'configitem',
  },
};

/** The kinds of record the reader can link one with, each called and found as it is on the record's own screen. */
function kindsToLinkWith() {
  return Object.entries(LINK_KINDS).filter(([, { right }]) => can(right)).map(([name, kind]) => ({
    name,
    ways: Object.keys(LINKED_AS),
    called: kind.word,
    box: (value) => recordBox(value, kind, { required: true, names: bulkShown.names }),
  }));
}

// ---------------------------------------------------------------- what is changed and linked

/** What a line can name as options, those that stand `under` something together under its name. */
function groupedOptions(offered) {
  const groups = new Map([['', []]]);

  for (const { name, called, under = () => '' } of offered) {
    if (!groups.has(under())) groups.set(under(), []);
    groups.get(under()).push(el('option', { value: name, text: called() }));
  }

  return [...groups].flatMap(([label, options]) => (label ? el('optgroup', { label }, ...options) : options));
}

/**
 * A line saying what is changed, how, and what to - or what is linked with, as what, and which
 * one: nothing yet, or what it is given of that.
 */
class BulkLine {
  constructor(lines, { what = '', how = '', value } = {}) {
    const { offered, words } = lines;

    this.lines = lines;
    this.what = el('select', { class: 'bulk-what', 'aria-label': words.what() },
      el('option', { value: '', text: words.choose() }), ...groupedOptions(offered));
    this.how = el('select', { class: 'bulk-how', 'aria-label': words.how() });
    this.fewer = el('button', { type: 'button', class: 'link' }, spriteIcon('icon-minus'));
    this.row = el('div', { class: 'bulk-line' }, this.what, this.how, this.fewer);

    this.what.value = what;
    this.ask(how, value);

    this.what.addEventListener('change', () => { this.ask(this.how.value); lines.settle(); });
    this.how.addEventListener('change', () => this.askForAValue());
    this.fewer.addEventListener('click', () => lines.drop(this));
  }

  /** The property it says something of, or nothing. */
  get property() { return this.lines.offered.find(({ name }) => name === this.what.value); }

  /** What it says, to be run. */
  get said() { return { property: this.property, way: this.how.value, value: this.how.value === 'clear' ? undefined : this.says() }; }

  /** What it says, to be drawn again. */
  get held() { return { what: this.what.value, how: this.how.value, value: this.says?.() }; }

  /** Offers what can be done to its property, and asks for a value of that. */
  ask(how, value = '') {
    const { property } = this;

    this.how.hidden = !property;
    this.fewer.hidden = !property;
    this.value?.remove();
    if (!property) return;

    const called = [property.under?.(), property.called()].filter(Boolean).join(' › ');
    const { boxes, said, call } = property.box(value);

    this.says = said;
    this.value = el('label', { class: 'bulk-value' }, el('span', { class: 'visually-hidden', text: called }), ...boxes);
    enhanceDateFields(this.value, { kept: false });
    call(called);

    this.how.replaceChildren(...property.ways.map((way) => el('option', { value: way, text: this.lines.words.ways[way]() })));
    if (property.ways.includes(how)) this.how.value = how;
    this.fewer.setAttribute('aria-label', fillIn(t('asset.removeOne', 'Remove: {0}'), [called]));
    this.askForAValue();
  }

  /** Has the value asked for where what is done takes one. */
  askForAValue() {
    if (this.how.value === 'clear') this.value.remove();
    else this.how.after(this.value);
  }
}

/**
 * The lines of a bulk action in a block of its screen. One of them says nothing yet, for as long as
 * there is anything left to choose, and what can be said `once` is offered on no line but the one
 * that says it.
 */
class BulkLines {
  constructor(block, words, { once = false } = {}) {
    Object.assign(this, { block, words, once, offered: [], lines: [] });
  }

  get box() { return $(this.block); }

  /** What the lines say, but for the one that says nothing. */
  get said() { return this.lines.filter(({ property }) => property).map(({ said }) => said); }

  /** Offers some properties, and draws the lines anew in the reader's words, each saying of these what it said. */
  offer(offered) {
    const held = this.lines.map((line) => line.held).filter(({ what }) => offered.some(({ name }) => name === what));

    this.offered = offered;
    this.lines = held.map((said) => new BulkLine(this, said));
    this.box.replaceChildren(...this.lines.map(({ row }) => row));
    this.settle();
  }

  /** Takes every line away but one that says nothing. */
  empty() {
    this.lines = [];
    this.offer(this.offered);
  }

  /** Takes one line away, and leaves the focus on what takes its place. */
  drop(line) {
    const at = this.lines.indexOf(line);

    this.lines.splice(at, 1);
    line.row.remove();
    this.settle();
    this.lines[Math.min(at, this.lines.length - 1)].what.focus();
  }

  settle() {
    const taken = this.lines.map(({ what }) => what.value);
    const left = this.offered.length - (this.once ? taken.length : 0);

    if (left > 0 && !taken.includes('')) {
      const empty = new BulkLine(this);

      this.lines.push(empty);
      this.box.append(empty.row);
    }

    for (const { what } of this.lines) {
      for (const option of what.options) {
        option.disabled = option.value !== what.value && (!option.value || (this.once && taken.includes(option.value)));
        option.hidden = option.disabled;
      }
      for (const group of $$('optgroup', what)) group.hidden = [...group.children].every(({ hidden }) => hidden);
    }

    sayWhatIsChosen();
  }
}

/** The lines saying what is changed, a property each. */
const bulkLines = new BulkLines('#bulk-properties', {
  what: () => t('bulk.what', 'Property'),
  choose: () => t('bulk.choose', 'Choose a property'),
  how: () => t('bulk.how', 'What is done'),
  ways: BULK_WAYS,
}, { once: true });

/** The lines saying what is linked with, any number of the same kind among them, as the target of each link. */
const bulkLinks = new BulkLines('#bulk-links', {
  what: () => t('link.with', 'Link with'),
  choose: () => t('bulk.chooseKind', 'Choose a kind of object'),
  how: () => t('link.as', 'Linked as'),
  ways: Object.fromEntries(Object.entries(LINKED_AS).map(([type, { target }]) => [type, target])),
});

// ---------------------------------------------------------------- the screen

/**
 * What the screen is open on, or nothing: a `kind` of record, the `ids` its address names, the
 * `records` there are of these, what is `known` for their properties, the `names` of the records its
 * lines name, which were `refused` something when it was run, and whether it is `running`.
 */
let bulkShown = null;

/** What the screen is called. */
const bulkTitle = () => bulkShown && fillIn(t('bulk.pageTitle', 'Bulk action: {0}'), [BULK_KINDS[bulkShown.kind].things()]);

/** Leads from the ticked rows of a list to the screen they are changed on. */
function changeTicked(picked) {
  goTo(`${picked[0].changes}/bulk?ids=${picked.map(({ id }) => id).join(',')}`).catch((err) => toastFailure(err));
}

/**
 * Shows the screen for the records an address names by their ids, without those that are gone or that
 * its reader may not change. Come back to from one of the records, its lines say what they said, and
 * whichever was left out still is.
 */
async function showBulkAt(kind, how, query) {
  const ids = [...new Set((new URLSearchParams(query).get('ids') ?? '').split(',').filter((id) => /^\d+$/.test(id)))];
  const answered = await readRecord(kind, null, () => readTheChosen(kind, ids));
  if (!answered) return;

  const { found, records, known } = answered;

  if (!records.length) {
    if (!found.length) return void showNothingAt(placeAt(kind), how);
    switchView(kind, how);
    toast(BULK_KINDS[kind].readOnly(), 'error');

    return;
  }

  if (bulkShown?.kind !== kind || bulkShown.ids.join() !== ids.join()) {
    forgetTheBulkPage();
    bulkShown = { kind, names: new Map(), refused: [], running: false };
  }

  Object.assign(bulkShown, { ids: records.map(({ id }) => id), records, known });
  redrawable('bulk', drawTheBulkPage);
  switchView(kind, { ...how, screen: 'bulk', record: `bulk?ids=${bulkShown.ids.join(',')}` });
}

/** Reads the records some ids name, in the order of these: those `found`, the `records` its reader may change, and what is `known` for the properties of these. */
async function readTheChosen(kind, ids) {
  const { path, mayChange, reads = () => null } = BULK_KINDS[kind];
  const place = new Map(ids.map((id, at) => [String(id), at]));
  const found = ids.length ? await everyRowFound($('#table-bulk'), path, new URLSearchParams({ id: ids.join(',') }), (record) => record) : [];
  const records = found.filter(mayChange).sort((one, other) => place.get(String(one.id)) - place.get(String(other.id)));

  return { found, records, known: await reads(records) };
}

/** Draws what the screen says beside its fixed words, in the reader's. */
function drawTheBulkPage() {
  const { properties, linked } = BULK_KINDS[bulkShown.kind];

  $('#bulk-title').textContent = bulkTitle();
  bulkLines.offer(properties(bulkShown.known));
  $('#bulk-linking').hidden = !linked;
  bulkLinks.offer(linked ? kindsToLinkWith() : []);
  drawTheChosen();
  sayWhatWasRefused();
}

/**
 * Draws the records under the headings of their list, but for what is done with one of them there,
 * one past its use paler as it is there. Each is ticked, unless it was there before and was not.
 */
function drawTheChosen() {
  const { kind, records } = bulkShown;
  const { cells, called, list, past = ({ valid }) => !valid } = BULK_KINDS[kind];
  const table = $('#table-bulk');
  const out = new Set($$('tbody .row-pick:not(:checked)', table).map(({ picks }) => picks.id));

  table.classList.toggle('by-name', $(list).matches('.by-name'));
  table.tHead.rows[0].replaceChildren(...cellsOf($(list).tHead.rows[0]).filter((heading) => !heading.matches('.actions'))
    .map((heading) => el('th', {
      'data-column': heading.dataset.sort ?? heading.dataset.column,
      text: leadingText(heading).trim(),
    })));

  const headings = cellsOf(table.tHead.rows[0]);
  const rows = records.map((record) => Object.assign(
    el('tr', { class: past(record) ? 'finished' : '', 'data-record': String(record.id) }, ...cellsUnder(headings, cells, record)),
    { picks: { id: record.id, label: called(record) } },
  ));

  fillTable(table.tBodies[0], rows, headings.length, t('faq.empty', 'Nothing found.'));
  tickAllBut(out);
}

/** Ticks every record but some, by their ids. */
function tickAllBut(out) {
  for (const box of $$('#table-bulk tbody .row-pick')) box.checked = !out.has(box.picks.id);

  refreshBulkBar($('#table-bulk'));
}

/** Says how many of the records it will be run for, and offers that once there is something to do to any. */
function sayWhatIsChosen() {
  if (!bulkShown) return;

  const ticked = tickedBoxes($('#table-bulk')).length;
  const { length } = [...bulkLines.said, ...bulkLinks.said];

  $('#bulk-chosen').textContent = fillIn(t('bulk.chosen', 'Chosen: {0} of {1}'), [fmtCount(ticked), fmtCount(bulkShown.records.length)]);
  $('#bulk-reset').disabled = !length;
  $('#bulk-run').disabled = !length || !ticked;
}

/** Says over the records what was refused, those with the same reason together. */
function sayWhatWasRefused() {
  const { kind, refused, names } = bulkShown;
  const { called } = BULK_KINDS[kind];

  $('#bulk-refused').hidden = !refused.length;
  $('#bulk-refused').replaceChildren(...refusedInWords(kind, refused).flatMap(({ says, those }) => {
    const reasons = new Map();

    for (const each of those) {
      const why = whyRefused(each, names);

      reasons.set(why, [...reasons.get(why) ?? [], called(each.record)]);
    }

    return [el('p', { text: says }), el('ul', {}, ...[...reasons].map(([why, whose]) => el('li', { text: `${whose.join(', ')}: ${why}` })))];
  }));
}

/** How many of a kind of record were not changed and how many not linked, in words, each with `those` it counts. */
function refusedInWords(kind, refused) {
  return [
    [t('bulk.notChanged', '{0} not changed: {1}'), refused.filter(({ link }) => !link)],
    [t('bulk.notLinked', '{0} not linked: {1}'), refused.filter(({ link }) => link)],
  ].filter(([, those]) => those.length).map(([words, those]) => ({ says: fillIn(words, [BULK_KINDS[kind].things(), those.length]), those }));
}

/** Why a record was not changed, or what it was not linked with and why. */
function whyRefused({ err, link }, names) {
  const why = err.refusal && !err.unreachable ? describeRefusal(err.refusal) : err.message;
  if (!link) return why;

  return fillIn(t('bulk.linkWith', 'with {0}: {1}'), [calledIn(names, LINK_KINDS[link.property.name], link.value).said, why]);
}

/** Empties the screen, for what is changed next and for whoever signs in next. */
function forgetTheBulkPage() {
  bulkShown = null;
  stopRedrawing('bulk');
  for (const lines of [bulkLines, bulkLinks]) lines.empty();
  $('#table-bulk tbody').replaceChildren();
  for (const words of ['#bulk-title', '#bulk-chosen', '#bulk-refused']) $(words).textContent = '';
  $('#bulk-refused').hidden = true;
  showTheRun(0, 0);
}

/** Wires the screen. */
function wireTheBulkPage() {
  const table = $('#table-bulk');

  // Ticked says here what it is run for, which takes no bar under the table.
  table.forTicked = [];
  table.whenTicked = sayWhatIsChosen;

  wireRecordForm($('#form-bulk'), () => runTheBulkAction().catch((err) => toastFailure(err)), forgetTheBulkPage);
  $('#bulk-reset').addEventListener('click', () => {
    for (const lines of [bulkLines, bulkLinks]) lines.empty();
    bulkLines.lines[0].what.focus();
  });
}

// ---------------------------------------------------------------- the run

/** Holds the screen still while it is run, and says how far that is, of how many. */
function showTheRun(done, all) {
  $('#bulk-work').disabled = all > 0;
  $('#bulk-progress').textContent = all ? fillIn(t('bulk.progress', '{0} of {1}'), [fmtCount(done), fmtCount(all)]) : '';
}

/**
 * Runs what the lines say for every record that is ticked, once that was asked. Whoever has gone on
 * to another screen meanwhile is told there what came of it; see showWhatCameOfIt for whoever waits.
 */
async function runTheBulkAction() {
  const shown = bulkShown;
  const { things, called } = BULK_KINDS[shown.kind];
  const ticked = new Set(tickedBoxes($('#table-bulk')).map(({ picks }) => picks.id));
  const records = shown.records.filter(({ id }) => ticked.has(id));
  const { said } = bulkLines;
  const { said: linked } = bulkLinks;

  if (!(said.length || linked.length) || !records.length || shown.running) return;

  const sure = await confirmDialog({
    title: t('bulk.runTitle', 'Run the bulk action?'),
    text: fillIn(t('bulk.runText', '{0} that are changed: {1}'), [things(), records.length]),
    confirmLabel: t('bulk.run', 'Run now'),
    danger: false,
  });
  if (!sure) return;

  shown.running = true;
  const refused = await runFor(shown, records, said, linked);
  if (!refused) return;

  Object.assign(shown, { refused, running: false });

  const changed = records.length - refused.filter(({ link }) => !link || !said.length).length;
  const waited = bulkShown === shown && !$('#view-bulk').hidden;
  const broken = refused.find(({ err }) => broke(err));
  const told = broken ?? (waited ? null : refused[0]);

  if (changed) toast(fillIn(t('bulk.changed', '{0} changed: {1}'), [things(), changed]), 'ok');
  if (told) {
    const { says } = refusedInWords(shown.kind, refused).find(({ those }) => those.includes(told));

    sayFailure(`${says} – ${called(told.record)}: ${whyRefused(told, shown.names)}`, told.err);
  }
  if (bulkShown === shown) await showWhatCameOfIt(waited);
  if (!waited && !$(`#view-${placeAt(shown.kind)}`).hidden) await RECORD_SCREENS[shown.kind].list();
}

/**
 * Changes some records as the lines say, and answers those that were refused something, each with the
 * error and with the link that was, where it is changed already and this alone is left - or nothing
 * where somebody signed out meanwhile, whose changes are not whoever's signs in next.
 *
 * One after another, and each through the request that changes it alone, so that it meets every rule a
 * change of its own meets. A refusal stops none of the others. A server that is not reached any more
 * stops the run, because every record after would wait for it as long.
 *
 * What is added to is read as the record's turn comes and sent back with the version it was read in,
 * or what a colleague wrote meanwhile would be taken back. A record is linked once it is changed.
 */
async function runFor(shown, records, said, linked) {
  const { path, change = changeOne, linked: object } = BULK_KINDS[shown.kind];
  const signedIn = signOuts;
  const refused = [];

  for (const [done, record] of records.entries()) {
    if (bulkShown === shown) showTheRun(done, records.length);

    const its = { path: `${path}/${record.id}`, known: shown.known, read: async () => (its.now ??= await api(its.path)) };
    let link;

    try {
      const body = {};
      for (const { property, way, value } of said) await property.into(body, value, way, its.read);
      if (said.length) await change(its, body);
      for (link of linked) await linkOne(object, record.id, link);
    } catch (err) {
      const rest = err.unreachable || err.tooSlow ? records.slice(done) : [record];

      refused.push(...rest.map((each) => ({ record: each, err, link: each === record || !said.length ? link : undefined })));
      if (rest.length > 1) break;
    }

    if (signOuts !== signedIn) return null;
  }

  return signOuts === signedIn ? refused : null;
}

/**
 * Links a record with what a line names, as the line says. One linked with it so already is left as
 * it is, and where one of those chosen is what the others are linked with, it is not with itself.
 */
async function linkOne(sourceObject, sourceId, { property: { name: targetObject }, way: type, value }) {
  const targetId = Number(value);
  if (targetObject === sourceObject && targetId === sourceId) return;

  try {
    await api('/links', { method: 'POST', body: JSON.stringify({ sourceObject, sourceId, targetObject, targetId, type }) });
  } catch (err) {
    if (err.refusal?.code !== 'linkTaken') throw err;

    const links = (await api(`/links?object=${sourceObject}&record=${sourceId}`))?.items ?? [];
    const standing = links.find(({ object, objectId }) => object === targetObject && objectId === targetId);
    if (standing?.type !== type || !(standing.outward || type === 'Normal')) throw err;
  }
}

/**
 * Shows what came of a run. Where nothing was refused, the screen is done with, and whoever `waited`
 * for it is led back to where it was opened from. Whatever was refused stays ticked under the reason,
 * to be run again, and every record says what it is by now.
 */
async function showWhatCameOfIt(waited) {
  const shown = bulkShown;
  const { kind, ids, refused } = shown;

  if (!refused.length) {
    forgetTheBulkPage();
    if (waited) await goBackFromTheRecord();

    return;
  }

  showTheRun(0, 0);

  const { records, known } = await readTheChosen(kind, ids).catch(() => shown);
  if (bulkShown !== shown) return;

  const left = new Set(refused.map(({ record }) => record.id));

  Object.assign(shown, { records, known });
  drawTheBulkPage();
  tickAllBut(new Set(records.map(({ id }) => id).filter((id) => !left.has(id))));
  if (waited) $('#bulk-refused').focus();
}
