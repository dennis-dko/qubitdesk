/*
 * What lets the installed application open without a network, shows a
 * notification pushed while no page is open, and is where a notification leads
 * back to - nothing else.
 *
 * It keeps the shell - the document, the script, the stylesheet, the pictures -
 * as last fetched, and hands it out when the installation cannot be reached.
 * Everything is asked of the network first, so a page that can reach the
 * installation always gets today's files; the copy is only for the moment it
 * cannot.
 *
 * Nothing the API answers is kept or handed out from here, ever. Who somebody is,
 * what a ticket says, where it stands: all of it is asked fresh or not shown,
 * because a state from an hour ago shown as if it were now is worse than none.
 */
const SHELL = 'qubitdesk-shell-v1';

/** What a page needs to draw itself at all, kept from the first visit. */
const ESSENTIALS = ['/', '/theme.js', '/formattedtext.js', '/textpicture.js', '/textplace.js', '/textchange.js',
  '/texttable.js', '/textclip.js', '/texttool.js', '/textfield.js', '/texteditor.js', '/icon.js', '/foldout.js', '/lane.js',
  '/ticked.js', '/pagedlist.js', '/askedlist.js', '/chart.js', '/ticketlist.js', '/ticketpreview.js', '/ticketsearch.js',
  '/ticketcounter.js', '/notification.js', '/record.js', '/csv.js', '/zip.js', '/link.js', '/file.js', '/conversation.js',
  '/tickethistory.js', '/ticketfile.js', '/ticketpromise.js', '/ticketaside.js', '/ticket.js', '/ticketform.js',
  '/ticketarticle.js', '/valuebox.js', '/attribute.js', '/attributefield.js', '/assetlist.js', '/assetchart.js',
  '/assethistory.js', '/asset.js', '/assetform.js', '/faqcategory.js', '/faqlist.js', '/faqarticle.js', '/faqform.js',
  '/customerlist.js', '/customer.js', '/customerform.js', '/changelist.js', '/change.js', '/changeform.js',
  '/workorder.js', '/workorderform.js', '/bulkkind.js', '/bulk.js', '/portal.js', '/address.js', '/frame.js',
  '/quickbar.js', '/help.js', '/app.js', '/app.css', '/icon.svg', '/favicon.svg'];

self.addEventListener('install', (event) => {
  // The shell is kept for opening offline and for nothing else, so a browser
  // whose storage refuses to keep it still installs the worker - which is also
  // what shows a pushed notification. As a condition of the install, a refusal
  // took every notification with the offline copy: measured in full runs of the
  // browser suite on Windows, where Cache Storage itself failed to open in a
  // fresh profile ("Unexpected internal error") while every file of the shell
  // answered 200, and the page never got a worker at all. The copy is made
  // again from the fetches below, where storage allows it.
  event.waitUntil(caches.open(SHELL).then((cache) => cache.addAll(ESSENTIALS)).catch(() => {}));

  // The new shell keeper takes over at once rather than at the next visit: what
  // it keeps is only ever a copy, and an older keeper has nothing to finish.
  self.skipWaiting();
});

self.addEventListener('activate', (event) => {
  // Storage that refuses to be read has no older shell to tidy, and the pages
  // are claimed all the same.
  event.waitUntil(caches.keys()
    .then((names) => Promise.all(names.filter((name) => name !== SHELL).map((name) => caches.delete(name))))
    .catch(() => {})
    .then(() => self.clients.claim()));
});

// A notification pushed by the installation, shown whether or not a page is
// open. The tag is the page's own for the same news, so one the page showed
// itself is replaced rather than shown twice.
//
// One that arrives late was held by the push service for a browser that was
// closed - for up to the hour it is sent to live - and what it says may have
// stopped being true meanwhile. So it is asked about again first, as the page
// asks about what it shows, and one that no longer holds - or that nothing here
// knows how to ask about - takes the notification shown for it before away with
// it.
self.addEventListener('push', (event) => {
  const message = event.data ? event.data.json() : {};
  if (!message.title) return;

  event.waitUntil(stillHolds(message).then(async (holds) => {
    if (holds) {
      await self.registration.showNotification(message.title, { body: message.body, tag: message.tag });

      return;
    }

    const shown = await self.registration.getNotifications({ tag: message.tag });
    shown.forEach((notification) => notification.close());
  }));
});

/** How late a pushed notification may arrive and still be shown unasked: the installation confirmed it as it sent it. */
const PUSHED_FRESH = 5 * 60 * 1000;

/**
 * What the installation is asked about each kind of notification, by the start
 * of its tag: the address to ask for what the notification is about, and whether
 * the answer bears it out. A kind not named here is shown while it is fresh and
 * not at all once it is late, because nothing can confirm it still holds.
 */
const ASKED_AGAIN = {
  // What an agent was told about a ticket, which holds while they have not read
  // it: once read, on this screen or another, it is news no longer.
  'qubitdesk-notification-': [
    (about) => `/api/v1/me/notifications/${encodeURIComponent(about)}`,
    (notification) => Boolean(notification) && !notification.readAt,
  ],
};

/** Whether a pushed notification still holds: at once where it is fresh, and otherwise as the installation answers now. */
async function stillHolds(message) {
  const at = Date.parse(message.at);
  if (!Number.isFinite(at) || Date.now() - at <= PUSHED_FRESH) return true;

  const [path, bearsOut] = Object.entries(ASKED_AGAIN)
    .find(([start]) => String(message.tag ?? '').startsWith(start))?.[1] ?? [];
  if (!path) return false;

  try {
    const response = await fetch(path(message.about),
      { credentials: 'same-origin', headers: { Accept: 'application/json' } });
    if (!response.ok) return false;

    const answer = await response.json();

    return bearsOut(answer?.data, message.about);
  } catch {
    return false;
  }
}

// A notification leads back to the page: the window already open where there is
// one, a new one otherwise.
self.addEventListener('notificationclick', (event) => {
  event.notification.close();

  event.waitUntil(self.clients.matchAll({ type: 'window', includeUncontrolled: true })
    .then((windows) => (windows.length > 0 ? windows[0].focus() : self.clients.openWindow('/'))));
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  const url = new URL(request.url);

  // Only reads of this installation's own shell. The API, a write, and anything
  // from elsewhere go to the network exactly as they would without this.
  if (request.method !== 'GET' || url.origin !== self.location.origin || url.pathname.startsWith('/api/')) {
    return;
  }

  // A page is one document whatever its address says: the interface is a single
  // page, and the server answers every path with it.
  const key = request.mode === 'navigate' ? '/' : request;

  event.respondWith(fetch(request)
    .then((response) => {
      if (response.ok && response.type === 'basic') {
        const copy = response.clone();

        event.waitUntil(caches.open(SHELL).then((cache) => cache.put(key, copy)).catch(() => {}));
      }

      return response;
    })
    .catch(() => caches.match(key).then((kept) => kept ?? Response.error(), () => Response.error())));
});
