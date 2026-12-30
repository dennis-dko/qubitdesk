'use strict';

/*
 * The page's address: the screen on show, with the record that is open on it or
 * what it is asked for, so that a reload comes back to the same ticket and to the
 * same list, a link to either can be sent to somebody or opened in a tab of its
 * own, and Back leads to where a ticket was opened from.
 */

/**
 * The address of the screen on show: a place, with what it is asked for behind a
 * question mark - "tickets?text=printer" - or a record, "tickets/12".
 */
let addressShown = '';

/** How each screen was when it was last left, by its address: how far down it was scrolled, and what had the focus. */
const leftAt = new Map();

/**
 * What the record on show was opened from, or nothing. Its entry in the browser's history
 * remembers it, but Back has left that entry by the time the page hears of it.
 */
let openedFrom = history.state?.from ?? '';

/** Whether the browser is on a way back the page itself asked for; see writeTheAddress. */
let goingBack = false;

/**
 * What the browser's tab is called where the screen on show says nothing of its own:
 * what theme.js named it before the first answer came, and what drawBranding names it
 * after.
 */
let tabName = document.title;

/**
 * The kinds of record that have screens of their own, by what an address calls them: the
 * place that keeps them, where that has another name, the screen a record is on, what shows
 * the one an address names behind its kind, on what it asks for behind that, what empties the
 * screen again, and what reads the place's list.
 */
const RECORD_SCREENS = {
  tickets: {
    screen: 'ticket',
    show: (record, how, query) => showTicketAt(record, how, query),
    forget: () => forgetTheOpenTicket(),
    list: () => loadTicketPage(),
  },
  assets: {
    screen: 'asset',
    show: (record, how, query) => showAssetAt(record, how, query),
    forget: () => forgetTheOpenAsset(),
    list: () => readAssetList(),
  },
  organisations: {
    place: 'customers',
    screen: 'organisation',
    show: (record, how, query) => showCustomerAt('organisation', record, how, query),
    forget: () => forgetTheOpenCustomer('organisation'),
    list: () => readCustomers(),
  },
  contacts: {
    place: 'customers',
    screen: 'contact',
    show: (record, how, query) => showCustomerAt('contact', record, how, query),
    forget: () => forgetTheOpenCustomer('contact'),
    list: () => readCustomers(),
  },
  faq: {
    screen: 'faq-article',
    show: (record, how) => showFAQArticleAt(record, how),
    forget: () => forgetTheOpenFAQArticle(),
    list: () => readFAQList(),
  },
  changes: {
    screen: 'change',
    show: (record, how) => showChangeAt(record, how),
    forget: () => forgetTheOpenChange(),
    list: () => readChangeList(),
  },
  portal: {
    screen: 'portal-ticket',
    show: (record, how) => showPortalTicketAt(record, how),
    forget: () => forgetTheOpenPortalTicket(),
    list: () => loadPortalTickets(),
  },
};

/**
 * Which record of a kind the newest open asked for, by the kind's name: the one on
 * show, or the one about to be while its open is on its way.
 */
const recordAsked = new Map();

/**
 * The places that can be asked for something, each with what its address says it
 * is asked for and what shows it on what an address says.
 */
const ASKED_PLACES = {
  tickets: { says: () => ticketsInTheAddress(), show: (query, how) => showTicketsAt(query, how) },
  assets: { says: () => assetList.inTheAddress(), show: (query, how) => assetList.showAt(query, how) },
  customers: { says: () => customersInTheAddress(), show: (query, how) => showCustomersAt(query, how) },
  faq: { says: () => faqList.inTheAddress(), show: (query, how) => faqList.showAt(query, how) },
  changes: { says: () => changeList.inTheAddress(), show: (query, how) => changeList.showAt(query, how) },
  portal: { says: () => portalInTheAddress(), show: (query, how) => showPortalAt(query, how) },
};

/** What the address bar names, or nothing. */
function currentAddress() {
  return window.location.hash.replace(/^#/, '');
}

/** The part of an address that names a place or a record of one, without what the place is asked for. */
function pathOf(address) {
  return address.split('?', 1)[0];
}

/** The id behind an address that asks for a record by a name - "contact=7" - or nothing. */
function idAskedFor(query, name) {
  return new URLSearchParams(query).get(name)?.match(/^\d+$/)?.[0] ?? '';
}

/** Whether an address names a record rather than a place. */
function namesARecord(address) {
  return pathOf(address).includes('/');
}

/** The place an address leads to: the one it names, or the one that keeps the kind of record it names. */
function placeAt(address) {
  const [named] = pathOf(address).split('/');

  return RECORD_SCREENS[named]?.place ?? named;
}

/** A place's address: its name, with what it is asked for behind it. */
function addressOf(place) {
  const query = ASKED_PLACES[place]?.says();

  return query ? `${place}?${query}` : place;
}

/**
 * The address of the list the record on show belongs to: the one it was opened
 * from, which the history alone knows once the page was loaded again, or the list
 * as it was left.
 */
function addressOfTheList(kind) {
  const from = history.state?.from ?? '';
  const place = placeAt(kind);

  return pathOf(from) === place ? from : addressOf(place);
}

/** Goes to what an address names: a record, or a place on what it is asked for. */
async function goTo(address, how) {
  const path = pathOf(address);
  const query = address.slice(path.length + 1);
  const [kind, ...record] = path.split('/');
  const place = placeAt(address);

  if (!viewIsOffered(place)) turnAway(address, place, how);
  else if (record.join('/') === 'bulk' && BULK_KINDS[kind]) await showBulkAt(kind, how, query);
  else if (record.length && RECORD_SCREENS[kind]) await RECORD_SCREENS[kind].show(record.join('/'), how, query);
  else if (record.length) showNothingAt(place, how);
  else if (ASKED_PLACES[place]) await ASKED_PLACES[place].show(query, how);
  else switchView(place, how);
}

/**
 * Says why the place an address names does not open, and leaves the reader where they are -
 * or, where the address bar names it already, on the screen they start on. An address that is
 * empty asked for nothing, and while the initial password stands its banner says why.
 */
function turnAway(address, place, how) {
  if (!addressShown || currentAddress() !== addressShown) switchView(startingView(), how);
  if (address && !initialPasswordPending()) toast(whyNotOffered(place), 'error');
}

/** Why a place is not offered to the reader: no role of theirs opens it, or there is none of that name. */
function whyNotOffered(place) {
  const named = $$('.tab').find((tab) => tab.dataset.view === place)?.textContent.trim();
  if (!named) return t('address.nothing', 'There is nothing at this address.');

  return fillIn(t('address.closed', 'You cannot open “{0}”: none of your roles has the right to.'),
    [isSettingsArea(place) ? `${t('nav.admin', 'Settings')} › ${named}` : named]);
}

/** Shows a place for an address naming nothing in it, and says so. */
function showNothingAt(place, how) {
  switchView(place, how);
  toast(t('address.nothing', 'There is nothing at this address.'), 'error');
}

/**
 * Asks for what a record is opened with, and answers what came, or nothing where the
 * open came to nothing. `id` is the record's, and null for a form about one, which no
 * save asks to be read again.
 *
 * The record opened last is the one shown. An open overtaken by a later one, by the
 * reader going to another screen or by a sign-out draws nothing, or the record pressed
 * first came back over the one pressed after it.
 */
async function readRecord(kind, id, read, { keepPlace = false } = {}) {
  const newest = beginLoad($(`#view-${RECORD_SCREENS[kind].screen}`));
  recordAsked.set(kind, id);

  try {
    const answered = await read();

    return newest() ? answered : null;
  } catch (err) {
    if (newest()) await recordNotOpened(kind, err, keepPlace && [403, 404].includes(err.status));

    return null;
  }
}

/**
 * Shows the record just drawn on its screen, with the way back to the list it belongs
 * to. `keepPlace` is for one read again under the reader's eyes, and `instead` is
 * writeTheAddress's.
 */
function showRecord(kind, id, { keepPlace = false, instead = false } = {}) {
  const { screen } = RECORD_SCREENS[kind];

  if (!keepPlace) switchView(kind, { screen, record: String(id), instead });
  $(`#${screen}-close`).href = `#${addressOfTheList(kind)}`;
}

/**
 * Says why a record did not open, and leaves on screen what was there: the list, read
 * again because the record may be gone from it, the record a link in it did not open,
 * or the one that could not be read again for want of a connection. The list takes the
 * screen where there is nothing to stay on: the record shown is `gone`, or the address
 * bar leads to one this reader cannot read.
 */
async function recordNotOpened(kind, err, gone) {
  const { screen, forget, list } = RECORD_SCREENS[kind];
  toastFailure(err);

  if (gone || currentAddress() !== addressShown) {
    forget();
    switchView(kind, { instead: true });

    return;
  }

  recordAsked.set(kind, $(`#view-${screen}`).hidden ? null : Number(addressShown.split('/')[1]));
  if (!$(`#view-${placeAt(kind)}`).hidden) await list();
}

/** Gives up a record on its way to its screen, for a reader who has gone on to another, or it comes over that one. */
function giveUpTheRecord(kind) {
  dropLoads($(`#view-${RECORD_SCREENS[kind].screen}`));
  recordAsked.delete(kind);
}

/**
 * Leads from a record that was deleted on its screen to the list it is gone from, and answers
 * whether its reader was still there: one who went on before the answer came stays where they
 * went.
 */
function leaveTheDeleted(kind, id) {
  if (recordAsked.get(kind) !== id) return false;

  RECORD_SCREENS[kind].forget();
  switchView(kind, { instead: true });

  return true;
}

/** Goes back to where the record on show was opened from, or where nothing says, to what it is a part of. */
function goBackFromTheRecord() {
  return goTo(history.state?.from || currentAddress().replace(/\/[^/]*$/, ''), { instead: true });
}

/**
 * Writes the address of the screen now on show into the address bar.
 *
 * Going from one place to another replaces the entry in the browser's history,
 * and so does asking a place for something else, or Back would walk through
 * everything that was looked at instead of leaving the page. A record gets an
 * entry of its own, which remembers what it was opened from: that is where Back
 * leads, and going there any other way goes back as well rather than on, or a
 * ticket put away would open again on the next Back. A place remembers nothing,
 * because somebody going to a record from it a second time wants to come back to
 * it. `instead` gives a record's entry to what follows it - the form a ticket was
 * opened with is no place to come back to.
 */
function writeTheAddress(address, { instead = false } = {}) {
  const left = currentAddress();
  const record = namesARecord(address);
  addressShown = address;

  if (left !== address) {
    if (history.state?.from === address) {
      goingBack = true;
      history.back();

      return;
    }

    if (instead || !(record || namesARecord(left))) {
      history.replaceState(record ? history.state : null, '', `#${address}`);
    } else {
      history.pushState(record ? { from: left } : null, '', `#${address}`);
    }
  }

  openedFrom = history.state?.from ?? '';
}

/** Says in its address, and in what the tab is called, what a place on show is asked for by now. */
function sayWhatIsAskedOf(place) {
  if ($(`#view-${place}`).hidden) return;

  const address = addressOf(place);
  if (address !== addressShown) writeTheAddress(address, { instead: true });

  nameTheTab();
}

/**
 * Takes the address bar back to naming nothing, for a session that has ended. The
 * tab follows as the sign-in screen's language is applied, which names it anew.
 */
function forgetTheAddress() {
  addressShown = '';
  openedFrom = '';
  leftAt.clear();

  // replaceState rather than assigning: assigning pushes a history entry, and
  // Back would then return to a screen belonging to the session that ended.
  if (currentAddress()) history.replaceState(null, '', window.location.pathname + window.location.search);
}

/**
 * Takes the reader to where a screen just shown begins. A record begins at its
 * top, with the focus on its heading, because the link that opened it is out of
 * sight. What it was opened from, come back to, is where they left it, with the
 * focus on that link; and where no link led away, because the bar begins a
 * record from everywhere, a place has it on what did, and a record on its
 * heading. Any other place begins at its top.
 */
function bringTheReader(view, address, from) {
  const back = address === openedFrom || from.startsWith(`${pathOf(address)}/`)
    || (namesARecord(from) && placeAt(from) === pathOf(address));
  const { scrolled = 0, focused } = (back && leftAt.get(address)) || {};
  const screen = $(`#view-${view}`);
  const ledAway = `a[href="#${from}"]`;

  window.scrollTo({ top: scrolled, left: 0, behavior: 'instant' });

  const link = back && (focused?.isConnected && focused.matches(ledAway) ? focused : $(ledAway, screen));
  const mark = link || (namesARecord(address) ? $('h2[tabindex="-1"]', screen) : focused);
  if (mark) mark.focus({ preventScroll: true });
}

/**
 * Follows a link to an address of the page: the screen changes once there is
 * something to show on it, and the address with the screen. A press asking for a
 * tab or a window of its own is the browser's.
 */
function followALink(e) {
  const link = e.target.closest?.('a[href^="#"]:not([target])');
  if (!link || e.defaultPrevented || e.button || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;

  e.preventDefault();
  goTo(link.getAttribute('href').slice(1)).catch((err) => toastFailure(err));
}

/** Follows the address bar: Back and Forward, and an address somebody typed. */
function followTheAddressBar() {
  // A way back the page asked for ends at a screen it shows already, and the
  // entry arrived at says so, whatever it named when it was left.
  if (goingBack) {
    goingBack = false;
    openedFrom = history.state?.from ?? '';
    if (addressShown && currentAddress() !== addressShown) {
      history.replaceState(history.state, '', `#${addressShown}`);
    }

    return;
  }

  // Only once there is a session; before that the sign-in screen is the whole
  // interface and switching underneath it would change what appears after it.
  if (!$('#login-screen').hidden || currentAddress() === addressShown) return;

  goTo(currentAddress(), { instead: true }).catch((err) => toastFailure(err));
}

/**
 * What the browser's tab is called while a screen is on show, by the screen's name: a
 * record's by the record, on show or in its form, and a list that can be asked for
 * something by what it shows.
 */
const SAID_ON_THE_TAB = {
  tickets: () => `${t('nav.tickets', 'Tickets')}: ${listedAs()}`,
  ticket: () => onTheTab(openTicketShown, ticketName),
  'ticket-form': () => onTheTab(ticketCorrected, ticketName),
  assets: () => `${t('nav.assets', 'Assets')}: ${assetList.called}`,
  asset: () => onTheTab(openAssetShown?.item, assetName),
  'asset-form': () => onTheTab(assetCorrected, assetName) || t('asset.new', 'New asset'),
  customers: () => [t('nav.customers', 'Organisations'), foundBySearch()].filter(Boolean).join(': '),
  organisation: () => customersShown.organisation?.name,
  'organisation-form': () => customersCorrected.organisation?.name || t('customer.newOrganisation', 'New organisation'),
  contact: () => customersShown.contact?.name,
  'contact-form': () => customersCorrected.contact?.name || t('customer.newContact', 'New contact'),
  faq: () => `${t('nav.faq', 'FAQ')}: ${faqList.called}`,
  'faq-article': () => onTheTab(openFAQArticleShown, faqArticleName),
  'faq-article-form': () => onTheTab(faqArticleCorrected, faqArticleName) || t('faq.newArticle', 'New FAQ article'),
  changes: () => `${t('nav.changes', 'Changes')}: ${changeList.called}`,
  change: () => onTheTab(openChangeShown, changeName),
  'change-form': () => onTheTab(changeCorrected, changeName) || t('itsmchange.newChange', 'New change'),
  'workorder-form': () => onTheTab(workOrderCorrected, (number) => fillIn(t('workorder.edit', 'Work order {0}'), [number]))
    || t('workorder.new', 'New work order'),
  'portal-ticket': () => onTheTab(portalTicketShown, ticketName),
  bulk: () => bulkTitle(),
};

/**
 * A record as a tab names it, or nothing: what it is called before its number, as `named` writes
 * one of its kind, because a tab shows a couple of dozen characters and the numbers of two
 * tickets of one day begin alike.
 */
function onTheTab(record, named) {
  return record ? `${record.title ?? record.name} – ${named(record.number)}` : '';
}

/** Names the browser's tab after what the screen on show says of itself, and after the installation. */
function nameTheTab() {
  const view = $('.view:not([hidden])')?.id.replace('view-', '');
  const said = addressShown ? SAID_ON_THE_TAB[view]?.() : '';

  document.title = said ? `${said} – ${tabName}` : tabName;
}

/** Listens for the ways an address is asked for. */
function wireTheAddress() {
  // The page brings a screen back to where it was scrolled itself: the browser
  // does it before that screen is shown, to the one still standing there.
  history.scrollRestoration = 'manual';

  window.addEventListener('hashchange', followTheAddressBar);
  document.addEventListener('click', followALink);
}
