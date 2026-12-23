'use strict';

/*
 * The page's address: the screen on show, with the record that is open on it or
 * what it is asked for, so that a reload comes back to the same ticket and to the
 * same list, a link to either can be sent to somebody or opened in a tab of its
 * own, and Back leads to where a ticket was opened from.
 */

/**
 * The address of the screen on show: a place, with what it is asked for behind a
 * question mark - "tickets?text=printer" - or a record of one, "tickets/12".
 */
let addressShown = '';

/** How far down each place was scrolled when it was last left, by its address. */
const leftAt = new Map();

/** Whether the browser is on a way back the page itself asked for; see writeTheAddress. */
let goingBack = false;

/**
 * What the browser's tab is called while there is no ticket on it: what theme.js
 * named it before the first answer came, and what drawBranding names it after.
 */
let tabName = document.title;

/**
 * The places whose records have screens of their own, each with what shows the
 * record an address names after the place.
 */
const RECORD_SCREENS = {
  tickets: (record, how) => showTicketAt(record, how),
};

/**
 * The places that can be asked for something, each with what its address says it
 * is asked for and what shows it on what an address says.
 */
const ASKED_PLACES = {
  tickets: { says: () => ticketsInTheAddress(), show: (query, how) => showTicketsAt(query, how) },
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

/** Whether an address names a record rather than a place. */
function namesARecord(address) {
  return pathOf(address).includes('/');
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
function addressOfTheList(place) {
  const from = history.state?.from ?? '';

  return pathOf(from) === place ? from : addressOf(place);
}

/**
 * Goes to what an address names: a record, or a place on what it is asked for,
 * where the place is offered to the reader - and otherwise the screen this reader
 * starts on.
 */
async function goTo(address, how) {
  const path = pathOf(address);
  const [place, ...record] = path.split('/');
  const offered = viewIsOffered(place);

  if (offered && record.length && RECORD_SCREENS[place]) await RECORD_SCREENS[place](record.join('/'), how);
  else if (offered && !record.length && ASKED_PLACES[place]) await ASKED_PLACES[place].show(address.slice(path.length + 1), how);
  else switchView(startingView(place), how);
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

  if (left === address) return;

  if (history.state?.from === address) {
    goingBack = true;
    history.back();
  } else if (instead || !(record || namesARecord(left))) {
    history.replaceState(record ? history.state : null, '', `#${address}`);
  } else {
    history.pushState(record ? { from: left } : null, '', `#${address}`);
  }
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
  leftAt.clear();

  // replaceState rather than assigning: assigning pushes a history entry, and
  // Back would then return to a screen belonging to the session that ended.
  if (currentAddress()) history.replaceState(null, '', window.location.pathname + window.location.search);
}

/**
 * Takes the reader to where a screen just shown begins. A record begins at its
 * top, with the focus on its heading, because the link that opened it is out of
 * sight. Its place, come back to, is where they left it, with the focus on that
 * link; any other place begins at its top.
 */
function bringTheReader(view, address, from) {
  const back = from.startsWith(`${pathOf(address)}/`);

  window.scrollTo({ top: back ? leftAt.get(address) ?? 0 : 0, left: 0, behavior: 'instant' });

  const mark = namesARecord(address) ? 'h2[tabindex="-1"]' : back && `a[href="#${from}"]`;
  if (mark) $(mark, $(`#view-${view}`))?.focus({ preventScroll: true });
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
 * Names the browser's tab after the ticket on show or in the form, after what the
 * ticket list shows, and after the installation everywhere else. The ticket's
 * title comes first: a tab shows a couple of dozen characters, and the numbers of
 * two tickets of one day begin alike.
 */
function nameTheTab() {
  let ticket = null;
  let shown = '';

  if (!$('#view-ticket').hidden) ticket = openTicketShown;
  else if (!$('#view-ticket-form').hidden) ticket = ticketCorrected;

  if (ticket) shown = `${ticket.title} – ${ticketName(ticket.number)} – `;
  else if (pathOf(addressShown) === 'tickets') shown = `${t('nav.tickets', 'Tickets')}: ${listedAs()} – `;

  document.title = shown + tabName;
}

/** Listens for the ways an address is asked for. */
function wireTheAddress() {
  // The page brings a screen back to where it was scrolled itself: the browser
  // does it before that screen is shown, to the one still standing there.
  history.scrollRestoration = 'manual';

  window.addEventListener('hashchange', followTheAddressBar);
  document.addEventListener('click', followALink);
}
