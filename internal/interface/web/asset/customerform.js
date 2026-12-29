'use strict';

/*
 * The forms an organisation and a contact are added with and corrected in, each on a screen of its
 * own.
 */

/** The organisation and the contact their forms were filled with to correct them, or nobody while they add one. */
const customersCorrected = { organisation: null, contact: null };

/**
 * What the two forms have of their own: the fields that hold words, the one that holds several, a
 * line each, and what is said over the form and once it was sent.
 */
const CUSTOMER_FORMS = {
  organisation: {
    words: ['number', 'name', 'url', 'street', 'postalCode', 'city', 'country', 'note'],
    several: 'domains',
    create: () => t('customer.organisationCreate', 'Add an organisation'),
    correct: () => t('customer.organisationForm', 'Organisation ({0})'),
    created: () => t('msg.organisationCreated', 'Organisation created'),
    saved: () => t('msg.organisationSaved', 'Organisation saved'),
  },
  contact: {
    words: ['title', 'firstName', 'lastName', 'email', 'phone', 'mobile', 'fax', 'street', 'postalCode', 'city', 'country', 'note'],
    several: 'otherEmails',
    create: () => t('customer.contactCreate', 'Add a contact'),
    correct: () => t('customer.contactForm', 'Contact ({0})'),
    created: () => t('msg.contactCreated', 'Contact created'),
    saved: () => t('msg.contactSaved', 'Contact saved'),
  },
};

/**
 * Shows the form for another organisation or another contact, as it was left where one was begun,
 * and for one like the one `copied` where it names one by its id. A contact belongs to the
 * organisation the address asks for in `query`. Whoever may only read the customers is led to
 * their lists, and told.
 */
async function beginACustomer(kind, { copied = '', query = '', ...how } = {}) {
  if (!can('customers:write')) {
    switchView('customers', how);
    toast(t('customer.readOnly', 'You may read the customers, but not change them.'), 'error');

    return;
  }

  const records = CUSTOMER_RECORDS[kind];
  const form = $(`#form-${kind}`);
  const organisation = kind === 'contact' ? idAskedFor(query, 'organisation') : '';
  const another = organisation ? `new?organisation=${organisation}` : 'new';
  const record = copied ? `${copied}/copy` : another;
  const begun = (form.dataset.writtenFor === record && beingEdited(form)) || draftKept(form, record);

  const said = await readRecord(records, null, async () => {
    if (begun) return {};
    if (copied) return whatAnotherSays(kind, copied);

    const theirs = organisation ? await api(`/organisations/${organisation}`) : null;

    return { organisations: theirs?.valid ? [theirs] : [] };
  });
  if (!said) return;

  const given = giveTheFormTo(form, record);

  if (!beingEdited(form)) holdCustomer(kind, null, said);
  if (given) restoreDraft(form);

  await showTheCustomerForm(kind, { record, ...how });
}

/**
 * What one like another starts with: what that one says, but for what is that one's alone, and of
 * what it chose no more than is still offered, because anything else is refused to a new one.
 */
async function whatAnotherSays(kind, id) {
  const [another, theirs] = await Promise.all([
    api(`/${CUSTOMER_RECORDS[kind]}/${id}`),
    kind === 'contact' ? api(`/organisations?contact=${id}&valid=true&limit=100`) : null,
  ]);

  const { validity: _, valid: __, ...said } = { ...another, fields: fieldsStillOffered(kind, another.fields) };

  return kind === 'contact'
    ? { ...said, email: '', otherEmails: [], organisations: theirs?.items ?? [] }
    : { ...said, number: '', domains: [], name: fillIn(t('customer.copyOf', 'Copy of {0}'), [another.name]) };
}

/**
 * Shows the form holding an organisation or a contact to correct, as the server has it now - or as
 * it was left, where a correction of it was begun. Whoever may only read the customers is led to
 * this one, and told.
 */
async function correctCustomer(kind, id, { instead = false } = {}) {
  const records = CUSTOMER_RECORDS[kind];
  const customer = await readRecord(records, null, () => api(`/${records}/${id}`));
  if (!customer) return;

  if (!can('customers:write')) {
    toast(t('customer.readOnly', 'You may read the customers, but not change them.'), 'error');
    await openCustomer(kind, customer.id, { instead: true });

    return;
  }

  const form = $(`#form-${kind}`);
  const given = giveTheFormTo(form, customer.id);

  if (!beingEdited(form)) {
    holdCustomer(kind, customer, customer);
    noteTheRecord(form);
    // Once the record is noted, so that a draft always says which version it was begun on.
    form.elements.version.value = customer.version;
  }
  if (given) restoreDraft(form);

  await showTheCustomerForm(kind, { record: `${customer.id}/edit`, instead });
}

/** Shows a form on its screen, and has a contact's offer the first of the organisations to choose from. */
async function showTheCustomerForm(kind, how) {
  const form = $(`#form-${kind}`);

  redrawable(`${kind}Form`, () => drawTheCustomerForm(kind));
  switchView(CUSTOMER_RECORDS[kind], { screen: `${kind}-form`, ...how });
  if (!customersCorrected[kind]) form.elements[CUSTOMER_FORMS[kind].words[1]].focus({ preventScroll: true });

  if (kind === 'contact') await searchChoices('contactOrganisations');
}

/** Has a form hold an organisation or a contact to correct, or another one, with what is `said` of it. */
function holdCustomer(kind, corrected, said = {}) {
  const form = $(`#form-${kind}`);
  const { words, several } = CUSTOMER_FORMS[kind];

  customersCorrected[kind] = corrected;

  form.elements.id.value = corrected ? String(corrected.id) : '';
  form.elements.version.value = '';
  for (const name of words) form.elements[name].value = said[name] ?? '';
  form.elements[several].value = (said[several] ?? []).join('\n');
  form.elements.validity.value = validityOf(said);
  drawFieldControls(form, $(`#${kind}-fields`, form), kind, said.fields);

  if (kind === 'contact') holdWhatAContactHas(form, said);
}

/**
 * Has the form hold what a contact alone has: whose it is, and that its name and its address are
 * its account's, where it follows one - which the server refuses to change here. One like it is
 * nobody's account yet.
 */
function holdWhatAContactHas(form, contact) {
  const follows = customersCorrected.contact !== null && followsItsAccount(contact);

  form.elements.seesOrganisation.checked = Boolean(contact.seesOrganisation);
  offerFound('contactOrganisations', (contact.organisations ?? []).map(({ id, name }) => keptEntry(id, name)));
  offerPrimaryOrganisation(contact.organisationId);

  for (const name of ['firstName', 'lastName', 'email']) form.elements[name].readOnly = follows;
  $('#contact-follows-account', form).hidden = !follows;
}

/**
 * Offers the organisations chosen for a contact as its primary one: the one given, or the one it
 * was, for as long as that is among them, and else the first of them.
 */
function offerPrimaryOrganisation(id) {
  const { organisationIds, organisationId } = $('#form-contact').elements;
  const primary = String(id ?? organisationId.value);
  const chosen = chosenIn(organisationIds);

  fillSelect(organisationId, chosen, { placeholder: chosen.length ? '' : '–', labelKey: 'label', valueKey: 'value' });
  organisationId.value = (chosen.find(({ value }) => value === primary) ?? chosen[0])?.value ?? '';
}

/** Writes what a form is about, and its dynamic fields, in the reader's words. */
function drawTheCustomerForm(kind) {
  const form = $(`#form-${kind}`);
  const { create, correct } = CUSTOMER_FORMS[kind];
  const corrected = customersCorrected[kind];

  drawFieldControlsAgain(form, $(`#${kind}-fields`, form), kind);
  $(`#${kind}-form-title`).textContent = corrected ? fillIn(correct(), [corrected.name]) : create();
}

/** Puts a form back to holding nobody, throwing away what was begun in it. */
function resetCustomerForm(kind) {
  const form = $(`#form-${kind}`);

  form.reset();
  delete form.dataset.writtenFor;
  stopRedrawing(`${kind}Form`);
  holdCustomer(kind, null);
}

/**
 * Sends a form: another organisation or contact, or what was changed of the one it holds, which
 * says the version it was read with and is asked about where that is no longer the one there is.
 * Either ends on the record itself, unless the reader has gone on before the answer came; see
 * letGoOfTheForm.
 */
function saveCustomer(kind, form) {
  const { id: { value: id } } = form.elements;
  const { writtenFor } = form.dataset;
  const { created, saved } = CUSTOMER_FORMS[kind];
  const path = `/${CUSTOMER_RECORDS[kind]}`;

  const send = (what) => api(id ? `${path}/${id}` : path, { method: id ? 'PUT' : 'POST', body: JSON.stringify(what) });

  mutate(
    () => sendOpened(send, whatTheFormSays(kind, form), 'version'),
    id ? saved() : created(),
    async (customer) => {
      if (letGoOfTheForm(form, writtenFor, id ? null : () => resetCustomerForm(kind))) await openCustomer(kind, customer.id, { instead: true });
      else await readCustomers();

      // The account a contact signs in to the portal with is called what the contact is.
      if (customer.hasPortalAccount) await loadUsers();
    },
  );
}

/** What a form says of an organisation or a contact: everything of another one, and of one it corrects what was changed. */
function whatTheFormSays(kind, form) {
  const { words, several } = CUSTOMER_FORMS[kind];
  const changed = changedIn(form);
  const said = {};

  for (const name of words) if (name in changed) said[name] = changed[name].trim();
  for (const name of ['validity', 'seesOrganisation', 'version']) if (name in changed) said[name] = changed[name];

  // A line each, and forgiving of a list pasted with commas: neither a domain nor an address holds one.
  if (several in changed) said[several] = changed[several].split(/[\s,;]+/).filter(Boolean);

  if ('organisationIds' in changed || 'organisationId' in changed) Object.assign(said, whoseAContactIs(form));

  return Object.assign(said, fieldsSent(form, $(`#${kind}-fields`, form), kind, Boolean(form.elements.id.value)));
}

/**
 * Which organisations a contact's form has it belong to. That it belongs to none any more has to be
 * said, and of another contact it is not, because that one belongs to the organisation its address
 * is at.
 */
function whoseAContactIs(form) {
  const { id, organisationIds, organisationId } = form.elements;
  const chosen = chosenIn(organisationIds).map(({ value }) => Number(value));

  if (chosen.length) return { organisationIds: chosen, organisationId: Number(organisationId.value) };

  return id.value ? { clearOrganisation: true } : {};
}

/** Wires the two forms. */
function wireCustomerForms() {
  for (const kind of Object.keys(CUSTOMER_FORMS)) {
    wireRecordForm($(`#form-${kind}`), (form) => saveCustomer(kind, form), () => resetCustomerForm(kind));
  }

  $('#form-contact').elements.organisationIds.addEventListener('change', () => offerPrimaryOrganisation());
}
