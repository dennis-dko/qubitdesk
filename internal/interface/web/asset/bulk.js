'use strict';

/*
 * Several records changed at once, on a screen the ticked rows of a list lead to: what is changed
 * of them, a line for each property, over the records it is done to, each of which can still be
 * left out - and the run through them, one after another.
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
const withALineMore = (says, line) => (`\n${says}\n`.includes(`\n${line}\n`) ? says : `${says}\n${line}`);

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

const ADDRESS = ['street', 'postalCode', 'city', 'country'];

/**
 * The kinds of record that can be changed several at once, by what an address calls them: where
 * they are read and changed, the list they are chosen in with what its cells say, what one is
 * called where it stands alone and several are, whether the reader may change one and what is said
 * where they may not, and which of their properties can be changed, in the order the form asks for
 * them. What tells one from another, a name or a number, is not among those.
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
};

// ---------------------------------------------------------------- what is changed

/** A line saying what is changed, how, and what to: nothing yet, or what it is given of that. */
class BulkLine {
  constructor(lines, { what = '', how = '', value } = {}) {
    this.lines = lines;
    this.what = el('select', { class: 'bulk-what', 'aria-label': t('bulk.what', 'Property') },
      el('option', { value: '', text: t('bulk.choose', 'Choose a property') }),
      ...lines.offered.map(({ name, called }) => el('option', { value: name, text: called() })));
    this.how = el('select', { class: 'bulk-how', 'aria-label': t('bulk.how', 'What is done') });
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

    const called = property.called();
    const { boxes, said, call } = property.box(value);

    this.says = said;
    this.value = el('label', { class: 'bulk-value' }, el('span', { class: 'visually-hidden', text: called }), ...boxes);
    enhanceDateFields(this.value, { kept: false });
    call(called);

    this.how.replaceChildren(...property.ways.map((way) => el('option', { value: way, text: BULK_WAYS[way]() })));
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
 * The lines of a bulk action. One of them says nothing yet, for as long as there is a property left
 * to choose, and what one says is offered on none of the others.
 */
const bulkLines = {
  offered: [],
  lines: [],

  get box() { return $('#bulk-properties'); },

  /** What the lines say, but for the one that says nothing. */
  get said() { return this.lines.filter(({ property }) => property).map(({ said }) => said); },

  /** Offers some properties, and draws the lines anew in the reader's words, each saying of these what it said. */
  offer(offered) {
    const held = this.lines.map((line) => line.held).filter(({ what }) => offered.some(({ name }) => name === what));

    this.offered = offered;
    this.lines = held.map((said) => new BulkLine(this, said));
    this.box.replaceChildren(...this.lines.map(({ row }) => row));
    this.settle();
  },

  /** Takes every line away but one that says nothing. */
  empty() {
    this.lines = [];
    this.offer(this.offered);
  },

  /** Takes one line away, and leaves the focus on what takes its place. */
  drop(line) {
    const at = this.lines.indexOf(line);

    this.lines.splice(at, 1);
    line.row.remove();
    this.settle();
    this.lines[Math.min(at, this.lines.length - 1)].what.focus();
  },

  settle() {
    const taken = this.lines.map(({ what }) => what.value);

    if (!taken.includes('') && taken.length < this.offered.length) {
      const empty = new BulkLine(this);

      this.lines.push(empty);
      this.box.append(empty.row);
    }

    for (const { what } of this.lines) {
      for (const option of what.options) {
        option.disabled = option.value !== what.value && (!option.value || taken.includes(option.value));
        option.hidden = option.disabled;
      }
    }

    sayWhatIsChosen();
  },
};

// ---------------------------------------------------------------- the screen

/**
 * What the screen is open on, or nothing: a `kind` of record, the `ids` its address names, the
 * `records` there are of these, the `names` of the records its lines name, which were `refused` when
 * it was run, each with the error, and whether it is `running`.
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
  const { mayChange, readOnly } = BULK_KINDS[kind];
  const found = await readRecord(kind, null, () => readInOrder(kind, ids));
  if (!found) return;

  const records = found.filter(mayChange);

  if (!records.length) {
    if (!found.length) return void showNothingAt(placeAt(kind), how);
    switchView(kind, how);
    toast(readOnly(), 'error');

    return;
  }

  if (bulkShown?.kind !== kind || bulkShown.ids.join() !== ids.join()) {
    forgetTheBulkPage();
    bulkShown = { kind, names: new Map(), refused: [], running: false };
  }

  Object.assign(bulkShown, { ids: records.map(({ id }) => id), records });
  redrawable('bulk', drawTheBulkPage);
  switchView(kind, { ...how, screen: 'bulk', record: `bulk?ids=${bulkShown.ids.join(',')}` });
}

/** Reads the records some ids name, in the order of these. */
async function readInOrder(kind, ids) {
  if (!ids.length) return [];

  const found = await everyRowFound($('#table-bulk'), BULK_KINDS[kind].path, new URLSearchParams({ id: ids.join(',') }), (record) => record);
  const place = new Map(ids.map((id, at) => [String(id), at]));

  return found.sort((one, other) => place.get(String(one.id)) - place.get(String(other.id)));
}

/** Draws what the screen says beside its fixed words, in the reader's. */
function drawTheBulkPage() {
  $('#bulk-title').textContent = bulkTitle();
  bulkLines.offer(BULK_KINDS[bulkShown.kind].properties());
  drawTheChosen();
  sayWhatWasRefused();
}

/**
 * Draws the records under the headings of their list, but for what is done with one of them there,
 * one no longer offered paler as it is there. Each is ticked, unless it was there before and was not.
 */
function drawTheChosen() {
  const { kind, records } = bulkShown;
  const { cells, called, list } = BULK_KINDS[kind];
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
    el('tr', { class: record.valid === false ? 'finished' : '', 'data-record': String(record.id) }, ...cellsUnder(headings, cells, record)),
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
  const { length } = bulkLines.said;

  $('#bulk-chosen').textContent = fillIn(t('bulk.chosen', 'Chosen: {0} of {1}'), [fmtCount(ticked), fmtCount(bulkShown.records.length)]);
  $('#bulk-reset').disabled = !length;
  $('#bulk-run').disabled = !length || !ticked;
}

/** Says over the records which were not changed, those with the same reason together. */
function sayWhatWasRefused() {
  const { kind, refused } = bulkShown;
  const { called } = BULK_KINDS[kind];
  const reasons = new Map();

  for (const { record, err } of refused) {
    const why = err.refusal && !err.unreachable ? describeRefusal(err.refusal) : err.message;

    reasons.set(why, [...reasons.get(why) ?? [], called(record)]);
  }

  $('#bulk-refused').hidden = !refused.length;
  $('#bulk-refused').replaceChildren(el('p', { text: notChanged(kind, refused.length) }),
    el('ul', {}, ...[...reasons].map(([why, whose]) => el('li', { text: `${whose.join(', ')}: ${why}` }))));
}

/** How many of a kind of record were not changed, in words. */
const notChanged = (kind, count) => fillIn(t('bulk.notChanged', '{0} not changed: {1}'), [BULK_KINDS[kind].things(), count]);

/** Empties the screen, for what is changed next and for whoever signs in next. */
function forgetTheBulkPage() {
  bulkShown = null;
  stopRedrawing('bulk');
  bulkLines.empty();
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
    bulkLines.empty();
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

  if (!said.length || !records.length || shown.running) return;

  const sure = await confirmDialog({
    title: t('bulk.runTitle', 'Run the bulk action?'),
    text: fillIn(t('bulk.runText', '{0} that are changed: {1}'), [things(), records.length]),
    confirmLabel: t('bulk.run', 'Run now'),
    danger: false,
  });
  if (!sure) return;

  shown.running = true;
  const refused = await runFor(shown, records, said);
  if (!refused) return;

  Object.assign(shown, { refused, running: false });

  const changed = records.length - refused.length;
  const waited = bulkShown === shown && !$('#view-bulk').hidden;
  const broken = refused.find(({ err }) => broke(err));
  const told = broken ?? (waited ? null : refused[0]);

  if (changed) toast(fillIn(t('bulk.changed', '{0} changed: {1}'), [things(), changed]), 'ok');
  if (told) sayFailure(`${notChanged(shown.kind, refused.length)} – ${called(told.record)}: ${told.err.message}`, told.err);
  if (bulkShown === shown) await showWhatCameOfIt(waited);
  if (!waited && !$(`#view-${placeAt(shown.kind)}`).hidden) await RECORD_SCREENS[shown.kind].list();
}

/**
 * Changes some records as the lines say, and answers those that were not, each with the error - or
 * nothing where somebody signed out meanwhile, whose changes are not whoever's signs in next.
 *
 * One after another, and each through the request that changes it alone, so that it meets every rule a
 * change of its own meets. A refusal stops none of the others. A server that is not reached any more
 * stops the run, because every record after would wait for it as long.
 *
 * What is added to is read as the record's turn comes and sent back with the version it was read in,
 * or what a colleague wrote meanwhile would be taken back.
 */
async function runFor(shown, records, said) {
  const { path } = BULK_KINDS[shown.kind];
  const signedIn = signOuts;
  const refused = [];

  for (const [done, record] of records.entries()) {
    if (bulkShown === shown) showTheRun(done, records.length);

    const its = `${path}/${record.id}`;
    let now;
    const read = async () => (now ??= await api(its));

    try {
      const body = {};
      for (const { property, way, value } of said) await property.into(body, value, way, read);

      await api(its, { method: 'PUT', body: JSON.stringify({ ...body, version: now?.version }) });
    } catch (err) {
      const rest = err.unreachable || err.tooSlow ? records.slice(done) : [record];

      refused.push(...rest.map((each) => ({ record: each, err })));
      if (rest.length > 1) break;
    }

    if (signOuts !== signedIn) return null;
  }

  return signOuts === signedIn ? refused : null;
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

  const again = await readInOrder(kind, ids).catch(() => shown.records);
  if (bulkShown !== shown) return;

  const left = new Set(refused.map(({ record }) => record.id));

  shown.records = again;
  drawTheChosen();
  tickAllBut(new Set(again.map(({ id }) => id).filter((id) => !left.has(id))));
  sayWhatWasRefused();
  if (waited) $('#bulk-refused').focus();
}
