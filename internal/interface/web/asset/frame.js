'use strict';

/*
 * What stands round every screen: the bar and the places to go, on a telephone its dock
 * and the sheet behind More, what is behind the account, and the way back to a page's top.
 */

/**
 * The navigation, folded away on a screen too narrow to hold it.
 *
 * Nine points do not fit beside anything on a telephone. They were a row that
 * scrolled sideways, which shows three and hides six with nothing to say the
 * others exist - so somebody looking for Roles had to discover it by dragging.
 * Folded into a list behind one control, the count is visible the moment it
 * opens.
 *
 * Closed by everything that means "I am done with this": choosing a point,
 * pressing Escape, and a press anywhere else. A menu that only closes by its own
 * button is a menu that ends up covering the screen somebody wanted to read.
 */
function wireNavigationMenu() {
  const bar = $('.topbar');
  const toggle = $('#nav-toggle');
  const tabs = $('#tabs');
  if (!bar || !toggle || !tabs) return;

  toggle.addEventListener('click', (e) => {
    e.stopPropagation();
    showNavigationMenu(!navigationMenuIsOpen());
  });

  // Choosing a point is the point of opening it.
  tabs.addEventListener('click', (e) => {
    if (e.target.closest('.tab')) showNavigationMenu(false);
  });

  document.addEventListener('keydown', (e) => {
    // A window one of its lines opened stands over it, and is put away first.
    if (e.key !== 'Escape' || !navigationMenuIsOpen() || topmostOverlay()) return;

    showNavigationMenu(false);

    // Back to the control that opened it, so a keyboard is not left with the
    // focus on something that is no longer there.
    toggle.focus();
  });

  // The shade around the menu is the bar's own ::after, so a press on it reaches
  // here as a press on the bar: what keeps the menu open is a press in it, on
  // More or in a window over it, not one anywhere in the bar.
  // Asked of the way the press came, because a line chosen may be drawn anew by it,
  // and a window put away.
  document.addEventListener('click', (e) => {
    if (!navigationMenuIsOpen()
      || e.composedPath().some((part) => part === tabs || part === toggle || part.classList?.contains('overlay'))) return;

    // Not while the walk through is running. It seals the page and opens this
    // fold itself, to point at something inside it - so the only press that can
    // reach here is on the tour's own bubble, and closing the fold under the
    // bubble describing it is not what pressing Next means.
    if (tour.active) return;

    showNavigationMenu(false);
  });

  // A window widened past the breakpoint has the points on screen again, and a
  // menu left open would be a second copy of them.
  window.addEventListener('resize', () => {
    if (window.innerWidth > 900) showNavigationMenu(false);
  });
}

/**
 * Opens or closes the fold, and says which it is.
 *
 * Out here rather than a closure inside the wiring because the walk through
 * opens the same fold before pointing into it. Two places setting the class
 * would be two places to remember that the control's aria-expanded says the
 * same thing - and a More that claims to be closed over an open menu is the
 * half a screen reader is given.
 */
function showNavigationMenu(open) {
  const bar = $('.topbar');
  const toggle = $('#nav-toggle');
  if (!bar || !toggle) return;

  // One of the two at a time: the account's controls open under the name, over
  // the top of the drawer, and a drawer left open beneath them is a second menu
  // somebody has to close. And the account where this width keeps it before the
  // sheet shows: see wireAccountPlacing.
  if (open) {
    showAccountMenu(false);
    placeTheAccount();
  }

  bar.classList.toggle('nav-open', open);
  toggle.setAttribute('aria-expanded', String(open));
}

/** navigationMenuIsOpen answers whether the fold is open. */
function navigationMenuIsOpen() {
  return $('.topbar')?.classList.contains('nav-open') === true;
}

/**
 * wirePlaceNames lets whoever reads the places rather than knowing their icons have the
 * names beside them for good, which is kept with the account in this browser.
 */
function wirePlaceNames() {
  $('#places-names').addEventListener('click', () => {
    const named = !$('#tabs').classList.contains('named');

    rememberHere('places', named ? 'named' : null);
    showPlaceNames(named);
  });
}

/** showPlaceNames shows every place's name beside its icon, or each as it is pointed at. */
function showPlaceNames(named) {
  const name = $('#places-names .tab-name');

  $('#tabs').classList.toggle('named', named);
  if (named) swapTheLabel(name, 'nav.hideNames', 'Hide the names');
  else swapTheLabel(name, 'nav.showNames', 'Show the names');
}

/**
 * wireDock makes a telephone's dock go where it says. More is the navigation's
 * own toggle, wired with the fold; the places in the dock go through switchView,
 * which asks of each the permission its tab carries.
 */
function wireDock() {
  const dock = $('#dock');
  if (!dock) return;

  dock.addEventListener('click', (e) => {
    const item = e.target.closest('.dock-item[data-view]');
    if (item) switchView(item.dataset.view);
  });
}

/** DOCK_REST_MS is how long the page has to be still, with no finger on it, before the dock comes back. */
const DOCK_REST_MS = 450;

/** DOCK_GESTURE_MS is how soon after a finger moving, a wheel or a key a scroll counts as theirs. */
const DOCK_GESTURE_MS = 600;

/** DOCK_PRESS_MS is how long a finger has to rest on the page before the dock gives way to it. */
const DOCK_PRESS_MS = 500;

/** The keys that scroll a page, which are a scroll somebody started as a finger is. */
const SCROLLING_KEYS = new Set(['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp', 'Home', 'End', ' ']);

/**
 * wireDockFading fades the dock out while somebody scrolls the page and back in
 * once the page has come to rest - asked for by the maintainer on 2026-12-03, for
 * a telephone and the app, so that what is being scrolled to is not read through
 * the dock.
 *
 * A scroll somebody started, and the glide that carries on after the finger has
 * left the glass: never one the page makes itself, bringing a card into view or
 * a new screen to its top - which every press on the dock does, so the dock went
 * out and came back under the very finger that had pressed it. Only where the
 * dock is drawn, which is a telephone's width; not while More's sheet is open,
 * whose own list is what moves then; and not for somebody whose system asks for
 * less motion, for whom a dock coming and going with every scroll is exactly the
 * motion they asked to be spared - for them it stays.
 *
 * And away while a finger rests on the glass - asked for by the maintainer on
 * 2026-12-07: a finger pressed on the page for DOCK_PRESS_MS makes the dock give
 * way as a scroll does, and somebody who stops scrolling with the finger down is
 * reading what they scrolled to, over which the dock came back. It waits for the
 * finger to be lifted. Not for a finger pressing one of the dock's own places,
 * which is somebody about to go there.
 */
function wireDockFading() {
  const dock = $('#dock');
  if (!dock) return;

  const calm = window.matchMedia('(prefers-reduced-motion: reduce)');
  let gesture = -Infinity;
  let held = false;
  let press = null;
  let rest = null;

  const mayFade = () => !calm.matches && !navigationMenuIsOpen() && dock.checkVisibility();
  const started = () => { gesture = performance.now(); };

  const backAtRest = () => {
    clearTimeout(rest);
    rest = setTimeout(() => { if (!held) dock.classList.remove('faded'); }, DOCK_REST_MS);
  };

  // Captured, so that nothing on the page can keep a lifted finger from being
  // heard and leave the dock away until the next touch.
  window.addEventListener('touchstart', (e) => {
    held = true;
    clearTimeout(press);

    if (dock.contains(e.target)) return;

    press = setTimeout(() => { if (mayFade()) dock.classList.add('faded'); }, DOCK_PRESS_MS);
  }, { passive: true, capture: true });

  for (const event of ['touchend', 'touchcancel']) {
    window.addEventListener(event, (e) => {
      held = e.touches.length > 0;
      if (held) return;

      clearTimeout(press);
      if (dock.classList.contains('faded')) backAtRest();
    }, { passive: true, capture: true });
  }

  // A finger that moves, not one that lands: a tap lands and leaves, and counted
  // as it landed, a tap on the dock faded it under the press after all.
  for (const event of ['touchmove', 'wheel']) {
    window.addEventListener(event, started, { passive: true });
  }

  // Not a key typed into a field, which moves the caret rather than the page.
  window.addEventListener('keydown', (e) => {
    if (SCROLLING_KEYS.has(e.key) && !e.target.closest?.('input, textarea, select, [contenteditable]')) started();
  });

  window.addEventListener('scroll', () => {
    if (!mayFade()) return;

    // Faded already means this is the same scroll gliding on.
    if (!dock.classList.contains('faded') && performance.now() - gesture > DOCK_GESTURE_MS) return;

    dock.classList.add('faded');
    backAtRest();
  }, { passive: true });
}

/** WAY_UP_PX is how far a page is scrolled before the way back to its top is offered. */
const WAY_UP_PX = 200;

/**
 * wireTheWayUp offers the way back to the top of a page that has been scrolled.
 *
 * The focus goes there too, to the screen as a whole and only while it has it: the button
 * goes as the page arrives, and the next Tab would go on from where it stood, at the footer.
 */
function wireTheWayUp() {
  const up = $('#to-top');
  const calm = window.matchMedia('(prefers-reduced-motion: reduce)');

  window.addEventListener('scroll', () => { up.hidden = window.scrollY < WAY_UP_PX; }, { passive: true });

  up.addEventListener('click', () => {
    const screen = $('main');

    screen.tabIndex = -1;
    screen.addEventListener('blur', () => screen.removeAttribute('tabindex'), { once: true });
    screen.focus({ preventScroll: true });

    window.scrollTo({ top: 0, behavior: calm.matches ? 'instant' : 'smooth' });
  });
}

/**
 * The account's name opens its own places - My account, and Settings where the
 * role may open them - and the way out.
 *
 * They stand under the name on a wide screen, closed by the same things that
 * close the drawer: a press anywhere else and Escape. The appearance and the
 * language stood there too until 2026-12-04, when the maintainer moved them to
 * My account's profile.
 *
 * On a telephone they shared the burger's drawer, under the places to go, and
 * the name opened that drawer too. The maintainer asked for them apart on
 * 2026-11-30, after the drawer had cut them off: an account with ten places to
 * go filled it, and the controls broke into a second column past its edge.
 */
function wireAccountMenu() {
  const account = $('#account');
  const who = $('#who');
  if (!account || !who) return;

  who.addEventListener('click', (e) => {
    e.stopPropagation();
    showAccountMenu(!accountMenuIsOpen());
  });

  // Not while the walk through points into it, as the drawer is not: the only
  // press that reaches here then is on the tour's own bubble.
  document.addEventListener('click', (e) => {
    if (accountMenuIsOpen() && !account.contains(e.target) && !tour.active) showAccountMenu(false);
  });

  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || !accountMenuIsOpen()) return;

    showAccountMenu(false);
    who.focus();
  });
}

/** showAccountMenu opens or closes what is behind the account's name, and says which. */
function showAccountMenu(open) {
  if (open) {
    showNavigationMenu(false);
    placeTheAccount();
  }

  $('#account')?.classList.toggle('open', open);
  $('#who')?.setAttribute('aria-expanded', String(open));
}

/** accountMenuIsOpen answers whether what is behind the account's name is open. */
function accountMenuIsOpen() {
  return $('#account')?.classList.contains('open') === true;
}

/** TELEPHONE is the width the dock stands at the foot of the screen, and the account in it. */
const TELEPHONE = window.matchMedia('(max-width: 900px)');

/**
 * placeTheAccount puts the account's controls where the width keeps the account:
 * under its round mark on a wide screen, and in More's sheet on a telephone -
 * its name at the head of the sheet above the places, its own places and the
 * way out at the foot - so that More, carrying
 * the account's round, opens one sheet with everything the dock does not show.
 * The search and the counters of its tickets go with it, from beside the round to
 * under the name: a telephone's bar has no room beside the title.
 * Variant A of three drawn on the running page, the maintainer's choice on
 * 2026-12-03: the round at the top right was out of a thumb's reach, and a place
 * of its own in the dock would have taken one from the places.
 *
 * Moved rather than drawn twice, so each control keeps its listeners and its one
 * id wherever it stands, and nothing that finds one by name needs to know where.
 * The sheet scrolls rather than breaking into a second column, which is what cut
 * the controls off the last time they shared it, on 2026-11-30.
 */
function placeTheAccount() {
  const tabs = $('#tabs');
  const controls = $('#topbar-controls');
  const head = $('#account-head');
  const foot = $('#sheet-account');
  if (!tabs || !controls || !head || !foot) return;

  const parts = ['#account-places', '#logout'].map((part) => $(part)).filter(Boolean);
  const search = $('#form-quick-search');
  const lists = $('#bar-lists');

  if (TELEPHONE.matches) {
    tabs.prepend(head, search, lists);
    foot.append(...parts);
  } else {
    $('.topbar-side-end').before(search);
    $('.topbar-side-end').prepend(lists);
    controls.prepend(head);
    controls.append(...parts);
  }
}

/**
 * wireAccountPlacing places the account now and again whenever the width crosses
 * the telephone's - and the menus place it themselves as they open, because the
 * page is told of a new width a moment after the window has it, and a sheet
 * opened in that moment would have held the places without the account.
 */
function wireAccountPlacing() {
  placeTheAccount();

  TELEPHONE.addEventListener('change', () => {
    // The account's menu has no round to hang from on a telephone.
    if (TELEPHONE.matches) showAccountMenu(false);

    placeTheAccount();
  });
}

/**
 * fitTheBar has the counters beside the account give up their words for icons where the
 * bar is too narrow for everything on it as it is, and the search close to its mark where
 * that is not enough: a title folded or a logo drawn smaller for either would be the worse
 * of the two. A title that then takes a third line closes to its mark as well, because the
 * bar has the height of two, and is read as the mark is pointed at. The closed search is
 * told how far it may open without reaching past the title.
 *
 * Measured rather than given a width, because how much room they take depends on the
 * language, on the face the words are set in and on how long the installation's title is,
 * none of which a breakpoint knows. Always measured from the words in and the search open,
 * with nothing giving way, so that the answer cannot feed itself. On a telephone the
 * counters and the search stand in More's sheet, and there is nothing to ask.
 */
function fitTheBar() {
  const row = $('.topbar-row');
  const title = $('#app-title');
  if (!row || !title) return;

  title.removeAttribute('title');
  row.classList.remove('compact', 'tight', 'bare');
  if (window.innerWidth <= 900) return;

  row.classList.add('whole');
  for (const given of ['compact', 'tight']) {
    if (row.scrollWidth > row.clientWidth + 1) row.classList.add(given);
  }
  row.classList.remove('whole');

  const words = $('#app-title-text');
  if (words.offsetHeight >= 2.5 * parseFloat(getComputedStyle(words).lineHeight)) {
    row.classList.add('bare');
    title.title = words.textContent;
  }

  const room = $('#form-quick-search').getBoundingClientRect().right - title.getBoundingClientRect().left;
  row.style.setProperty('--search-open', `${Math.floor(room)}px`);
}

/** Asks fitTheBar again whenever what decides it may have changed, once a frame. */
function wireBarFitting() {
  let asked = false;

  const ask = () => {
    if (asked) return;

    asked = true;
    requestAnimationFrame(() => {
      asked = false;
      fitTheBar();
    });
  };

  window.addEventListener('resize', ask);

  if (typeof MutationObserver === 'function') {
    const watch = new MutationObserver(ask);

    for (const part of ['#form-quick-search', '#bar-lists', '#create-here', '#who', '#app-title', '#brand-logo']) {
      const element = $(part);

      if (element) {
        watch.observe(element, {
          attributes: true, attributeFilter: ['hidden', 'src'], characterData: true, childList: true, subtree: true,
        });
      }
    }
  }

  fitTheBar();
}
