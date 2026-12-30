'use strict';

/*
 * The kinds of record that can be changed several at once: where each is found and in which list
 * they are ticked, what can be changed of one, how, and what it can be linked with. The screen it
 * is done on is bulk.js's.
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

/**
 * The state changes are moved on to, among those one of them at least may go to from where it
 * stands: whichever may not is refused it, as it would be alone. Nothing where all of them are over.
 */
function movedOnTo(next) {
  const offered = changeLists.states.filter(({ id, valid }) => valid && next.includes(id));

  return offered.length ? [{
    name: 'stateId',
    ways: ['set'],
    called: () => t('field.stateId', 'State'),
    box: (value) => choiceBox(value, catalogChoices(offered), true),
    into: (body, value) => { body.stateId = Number(value); },
  }] : [];
}

/** How urgent changes are. That their category and their impact say so is chosen here like another, as in the form of one. */
const PRIORITY_OF_A_CHANGE = {
  ...choiceIn('#form-change', 'priorityId',
    () => [{ value: 'matrix', label: t('itsmchange.byMatrix', 'from category and impact') }, ...CHANGE_CHOICES.priorityId()]),
  into: (body, value) => Object.assign(body, value === 'matrix' ? { clearPriority: true } : { priorityId: Number(value) }),
};

/** Who manages or builds changes, or that nobody does. */
function personOfAChange(name) {
  return {
    ...choiceIn('#form-change', name, CHANGE_CHOICES[name]),
    ways: ['set', 'clear'],
    into: (body, value, way) => Object.assign(body, way === 'clear' ? { [NAMED_BY_A_CHANGE[name]]: true } : { [name]: Number(value) }),
  };
}

/** The moment changes are asked for by, or none. */
const REQUESTED_FOR = {
  ...propertyIn('#form-change', 'requestedDay'),
  box: (value) => momentBox(value, true),
  into: (body, value, way) => Object.assign(body, way === 'clear' ? { clearRequestedAt: true } : { requestedAt: value }),
};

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
  changes: {
    path: '/changes',
    list: '#table-change',
    cells: CHANGE_CELLS,
    called: changeCalled,
    things: () => THINGS.changes(),
    mayChange: () => can('changes:write'),
    readOnly: () => t('itsmchange.readOnly', 'You may read the changes, but not change them.'),
    reads: (changes) => changes.flatMap(({ nextStateIds }) => nextStateIds),
    properties: (next) => [
      ...movedOnTo(next),
      choiceIn('#form-change', 'categoryId', CHANGE_CHOICES.categoryId, Number),
      choiceIn('#form-change', 'impactId', CHANGE_CHOICES.impactId, Number),
      PRIORITY_OF_A_CHANGE,
      personOfAChange('managerId'),
      personOfAChange('builderId'),
      REQUESTED_FOR,
      ...['description', 'justification'].map((name) => propertyIn('#form-change', name, { more: withALineMore })),
    ],
    past: changeIsOver,
    linked: 'change',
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
