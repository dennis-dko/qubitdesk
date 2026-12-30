'use strict';

/*
 * What an asset holds beyond its name and its states: the attributes its class's definition
 * names, each with the values said of it, and each value with the attributes beneath it. What
 * they are shown with is read here, and a version is written out.
 */

/**
 * What the attributes of the shipped definitions are called in them, by their keys. Where another
 * class calls the same attribute something else, that name stands behind the key and a word.
 */
const SHIPPED_ATTRIBUTE_NAMES = {
  SectionGeneral: 'General',
  SectionOwner: 'Owner',
  SectionNetwork: 'Network',
  SectionHardware: 'Hardware',
  SectionSoftware: 'Software',
  SectionWarranty: 'Warranty',
  SectionContacts: 'Contacts',
  SectionAddress: 'Address',
  SectionLicence: 'Licence',
  Type: 'Type',
  Vendor: 'Vendor',
  Model: 'Model',
  Location: 'Location',
  ParentLocation: 'Location',
  'ParentLocation.building': 'Building',
  Description: 'Description',
  Note: 'Note',
  OwnerOrganisation: 'Owner organisation',
  OwnerContact: 'Owner contact',
  FQDN: 'FQDN',
  NIC: 'Network interface',
  'NIC.adapter': 'Network adapter',
  IPoverDHCP: 'IP over DHCP',
  IPAddress: 'IP address',
  Network: 'Network',
  SerialNumber: 'Serial number',
  CPU: 'CPU',
  RAM: 'RAM',
  HardDisk: 'Hard disk',
  Capacity: 'Capacity',
  GraphicAdapter: 'Graphic adapter',
  OtherEquipment: 'Other equipment',
  FirmwareVersion: 'Firmware version',
  OperatingSystem: 'Operating system',
  InstalledSoftware: 'Installed software',
  WarrantyExpirationDate: 'Warranty expiration date',
  FirstUsageDate: 'First usage date',
  ContactRole: 'Contact role',
  Contact: 'Contact',
  Street: 'Street',
  Street2: 'Street 2',
  City: 'City',
  ZIP: 'ZIP',
  Region: 'Region',
  Country: 'Country',
  GLN: 'GLN',
  RoomType: 'Room type',
  Floor: 'Floor',
  RoomLabel: 'Room label',
  NetworkAddress: 'Network address',
  SubnetMask: 'Subnet mask',
  Gateway: 'Gateway',
  Product: 'Product',
  Version: 'Version',
  LicenceType: 'Licence type',
  LicenceKey: 'Licence key',
  Quantity: 'Quantity',
  ExpirationDate: 'Expiration date',
};

/**
 * What an attribute is called: in the reader's language as long as its class calls it what the
 * shipped definitions do, and otherwise what whoever wrote the definition called it.
 */
function attributeName({ key, name }) {
  const shipped = Object.keys(SHIPPED_ATTRIBUTE_NAMES)
    .find((word) => word.split('.')[0] === key && SHIPPED_ATTRIBUTE_NAMES[word] === name);

  return shipped ? t(`attribute.${shipped}`, name) : name;
}

/** A kind of customer an asset names, looked for among those still offered: the server takes no other that it does not name already. */
function customersToName(kind, address) {
  return { ...SEARCHED_KINDS[kind], asks: { ...SEARCHED_KINDS[kind].asks, valid: 'true' }, right: 'customers:read', address };
}

/**
 * The kind of record an attribute of a type names by its id - where one is read and looked
 * for, the right that takes, the address of its screen, and how one is written among others -
 * or nothing for a type that holds its value itself.
 */
function recordKindOf(type) {
  switch (type) {
    case 'Contact':
      return customersToName('contact', (id) => `contacts/${id}`);
    case 'Organisation':
      return customersToName('organisation', (id) => `organisations/${id}`);
    case 'CIClassReference':
      return LINK_KINDS.configitem;
    default:
      return null;
  }
}

/** Every value said of some attributes and of those beneath them, each with the attribute it is said of. */
function valuesSaid(attributes, data) {
  return attributes.flatMap((attribute) => (data?.[attribute.key] ?? []).flatMap(({ value, sub }) =>
    [...value ? [{ attribute, value }] : [], ...valuesSaid(attribute.sub ?? [], sub)]));
}

/** Whether anything is said the one time an attribute occurs, in it or beneath it. */
function saysSomething({ value = '', sub = {} }) {
  return value.trim() !== '' || Object.values(sub).some((occurrences) => occurrences.some(saysSomething));
}

/** Reads the lists of the general catalog that some attributes pick from, by their names. */
async function readListsOf(attributes) {
  const wanted = new Set();
  const walk = (list) => {
    for (const { type, catalog, sub } of list) {
      if (type === 'GeneralCatalog' && catalog) wanted.add(catalog);
      walk(sub ?? []);
    }
  };

  walk(attributes);

  return new Map(await Promise.all([...wanted].map(async (name) => [name, await catalogList(name)])));
}

/**
 * Reads what the records are called that some values name by their ids: a contact, an
 * organisation or another asset is searched for and never listed whole, so one already named
 * has to be read on its own. One that is gone or out of the reader's reach is left out; see
 * calledIn.
 */
async function readNamesOf(values) {
  const asked = new Map();

  for (const { attribute, value: id } of values) {
    const kind = recordKindOf(attribute.type);
    if (kind && can(kind.right)) asked.set(`${kind.path}/${id}`, kind);
  }

  const read = await Promise.all([...asked].map(async ([path, kind]) => {
    try {
      const record = await api(path);

      return [path, { name: record.name, said: kind.describe(record) }];
    } catch (err) {
      if (![403, 404].includes(err.status)) throw err;

      return null;
    }
  }));

  return new Map(read.filter(Boolean));
}

/** What a record named by its id is called, by the names read, or that nobody can say. */
function calledIn(names, kind, id) {
  return names.get(`${kind.path}/${id}`) ?? { said: fillIn(t('asset.notAvailable', '#{0}, not available'), [id]) };
}

/** Reads what some attributes are shown with: the lists they pick from, and what the records that data names for them are called. */
async function readKnown(attributes, data) {
  const [lists, names] = await Promise.all([readListsOf(attributes), readNamesOf(valuesSaid(attributes, data))]);

  return { attributes, lists, names };
}

/** Reads what a version is written out with, under what its class asked for when it was written. */
async function readVersion(version, definitions) {
  const asked = definitions.find(({ id }) => id === version.definitionId)?.attributes ?? [];

  return { version, ...await readKnown(asked, version.data) };
}

/** Reads what a class asks for by now, with what the fields for it take to show `data`. */
async function readClass(classId, data = {}) {
  const [newest] = await classDefinitions(classId, { anew: true });

  return readKnown(newest?.attributes ?? [], data);
}

/**
 * Writes a version out: what it is called and its states, with whatever stands in no section,
 * and below them its sections, each under a heading that folds it away. What it says nothing
 * about is left out.
 */
function versionSheet({ version, attributes, lists, names }) {
  const known = { lists, names };
  const isSection = ({ type }) => type === 'Section';

  return [
    el('dl', { class: 'record-facts' },
      recordFact(t('field.name', 'Name'), version.name),
      recordFact(t('field.deploymentStateId', 'Deployment state'), ...catalogEntryShown(assetLists.deployment, version.deploymentStateId)),
      recordFact(t('field.incidentStateId', 'Incident state'), ...catalogEntryShown(assetLists.incident, version.incidentStateId)),
      ...attributeFacts(attributes.filter((attribute) => !isSection(attribute)), version.data, known)),
    ...attributes.filter(isSection).map((section) => factGroup(attributeName(section),
      attributeFacts(section.sub ?? [], version.data?.[section.key]?.[0]?.sub, known), { folds: true })),
  ].filter(Boolean);
}

/** What is said of some attributes, as facts under their names: a value to a line, with what stands beneath it. */
function attributeFacts(attributes, data, known) {
  return attributes.map((attribute) => {
    const said = (data?.[attribute.key] ?? []).filter(saysSomething);
    if (!said.length) return null;

    const fact = el('div', {}, el('dt', { text: attributeName(attribute) }), ...said.map(({ value, sub }) => {
      const beneath = attributeFacts(attribute.sub ?? [], sub, known).filter(Boolean);

      return el('dd', {}, ...(value ? valueShown(attribute, value, known) : []),
        beneath.length ? el('dl', { class: 'record-facts' }, ...beneath) : null);
    }));

    fact.classList.toggle('long', attribute.type === 'TextArea' || Boolean(attribute.sub?.length));

    return fact;
  });
}

/** One value as it is read: a day and a moment as dates are, a value of a list by its icon and its name, another record by its link, and words as they are. */
function valueShown({ type, catalog }, value, { lists, names }) {
  switch (type) {
    case 'Date':
      return [fmtDate(value)];
    case 'DateTime':
      return [fmtMoment(value)];
    case 'GeneralCatalog':
      return catalogEntryShown(lists.get(catalog) ?? [], Number(value));
    case 'Contact':
    case 'Organisation':
    case 'CIClassReference': {
      const kind = recordKindOf(type);
      const { name, said } = calledIn(names, kind, value);

      return [name ? el('a', { class: 'link', href: `#${kind.address(value)}`, text: name }) : said];
    }
    default:
      return [value];
  }
}
