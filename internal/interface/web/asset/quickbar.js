'use strict';

/*
 * What the bar begins from every screen: a record of the place on show, and behind the
 * arrow beside it a record of any other place.
 */

/**
 * BAR_OBJECTS are the kinds of record the bar begins, in the order its menu lists them: the
 * place a record of it is kept at, the right making one takes, the mark and the name it goes
 * by, and the address of the form it is made with - or, while its form has none, the button
 * at its place that brings the form up.
 */
const BAR_OBJECTS = [
  {
    kind: 'ticket', place: 'tickets', right: 'tickets:create', address: 'tickets/new',
    icon: 'icon-tickets', name: () => t('entity.ticket', 'Ticket'),
  },
  {
    kind: 'asset', place: 'assets', right: 'assets:write', button: '#configitem-new',
    icon: 'icon-assets', name: () => t('entity.asset', 'Asset'),
  },
  {
    kind: 'organisation', place: 'customers', right: 'customers:write', button: '#organisation-new',
    icon: 'icon-customers', name: () => t('entity.organisation', 'Organisation'),
  },
  {
    kind: 'contact', place: 'customers', right: 'customers:write', button: '#contact-new',
    icon: 'icon-account', name: () => t('entity.contact', 'Contact'),
  },
  {
    kind: 'article', place: 'faq', right: 'faq:write', button: '#faq-article-new',
    icon: 'icon-faq', name: () => t('entity.faqarticle', 'FAQ article'),
  },
  {
    kind: 'change', place: 'changes', right: 'changes:write', button: '#itsmchange-new',
    icon: 'icon-changes', name: () => t('entity.change', 'Change'),
  },
];

/** The kinds of record this account may begin: at a place it is offered, with the right to make one there. */
function objectsToBegin() {
  return BAR_OBJECTS.filter(({ place, right }) => can(right) && viewIsOffered(place));
}

/** What the bar begins here: a record of the place on show, or else the first this account may begin at all. */
function objectOnTheBar() {
  const [place] = pathOf(addressShown).split('/');
  const objects = objectsToBegin();

  return objects.find((object) => object.place === place) ?? objects[0];
}

/** Brings up the form a record is made with, at the place it is kept at. */
function beginARecord({ address, place, button }) {
  if (address) return goTo(address);

  switchView(place);
  $(button).click();

  return Promise.resolve();
}

/** Begins what the bar names, for the key that stands for it, and answers whether there is anything to begin. */
function beginWhatTheBarNames() {
  const object = objectOnTheBar();
  if (object) beginARecord(object).catch((err) => toastFailure(err));

  return Boolean(object);
}

/** Offers on the bar what can be begun from here, and takes it away from whoever may begin nothing. */
function offerWhatToBegin() {
  const objects = objectsToBegin();
  const here = objectOnTheBar();
  const link = $('#create-here');

  $('#create').hidden = !here;
  if (!here) return;

  const said = fillIn(t('create.new', 'New: {0}'), [here.name()]);

  link.href = `#${here.address ?? here.place}`;
  link.title = said;
  link.setAttribute('aria-label', said);
  $('span', link).textContent = here.name();

  $('#create').classList.toggle('many', objects.length > 1);
  $('#create-menu').replaceChildren(...objects.map((object) => el('button', {
    type: 'button',
    class: 'link',
    role: 'menuitem',
    tabindex: '-1',
    'data-new': object.kind,
    onclick: () => beginARecord(object).catch((err) => toastFailure(err)),
  }, spriteIcon(object.icon), el('span', { class: 'row-menu-word', text: object.name() }))));
}

/** Wires the bar's own ways to a new record. */
function wireQuickBar() {
  menuBehind($('#create-more'), $('#create-menu'));

  // The address of a form is followed as every link is. Where a form has none yet the link
  // leads to its place, which is what a press for a tab of its own opens.
  $('#create-here').addEventListener('click', (e) => {
    if (objectOnTheBar().address || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;

    e.preventDefault();
    beginWhatTheBarNames();
  });
}
