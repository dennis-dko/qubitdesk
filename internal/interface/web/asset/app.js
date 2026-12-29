'use strict';

/**
 * Single-page UI for the QubitDesk API.
 *
 * Plain DOM APIs on purpose: the assets are embedded in the Go binary, so
 * keeping the UI build-step-free means `go build` is the only build there is.
 *
 * Permission checks here only decide what to *show*. Every rule is enforced
 * again by the server, so hiding a control is convenience, never security.
 */

const API = '/api/v1';

/** Cached lookups so tables can show names instead of raw ids. */
const cache = {
  users: [], roles: [], permissions: [], queues: [],
  ticketQueues: [], states: [], priorities: [], types: [], savedSearches: [],
  found: {}, sysconfig: [], calendars: [], levels: [], ticketStates: [], overviewDays: [],
  macros: [], macroSteps: [], stepChoices: filterChoicesOf(null),
  plans: [], planEvents: [], jobs: [],
  notifying: notifyingNothing(),
  templates: [], templateQueues: [], ticketTemplates: [], systemAddresses: [], systemAddressQueues: [],
  widgets: [], widgetSearches: [],
  told: nothingTold(), failures: [],
  queueSenders: [],
  dynamicFields: [],
  mailboxes: [], mailboxQueues: [],
  mailFilters: [],
  mailOAuthProfiles: [],
  mailFilterLists: { queues: [], states: [], priorities: [], types: [], accounts: [], levels: [] },
  faqCategories: [], faqCounted: [],
};

/**
 * The branding as it was last read.
 *
 * Kept because the configured texts can refer to it - a footer saying "{instance}
 * {version}" is drawn from here - and because a language change redraws those
 * texts without asking the server again.
 */
let lastBranding = {};

/**
 * The version this document came from, read once and never moved.
 *
 * Not lastBranding.version, which follows the process the page is talking to -
 * so after an update it becomes the new version, and a comparison against it
 * would say nothing changed at the one moment everything did.
 *
 * What it answers is a different question: which build wrote the script, the
 * stylesheet and the markup this tab is running. Nothing can change that but a
 * load, which is exactly why it is worth knowing.
 */
let loadedVersion = null;

/** The signed-in user, their permissions, and whether auth is on at all. */
let me = { user: null, permissions: [], authEnabled: false };

// ---------------------------------------------------------------- transport

/**
 * Reads a cookie the server left for this page.
 *
 * Only non-HttpOnly cookies are visible here, which is exactly the CSRF token
 * and never the session token.
 */
function readCookie(name) {
  const prefix = `${name}=`;

  for (const part of document.cookie.split(';')) {
    const entry = part.trim();
    if (entry.startsWith(prefix)) return decodeURIComponent(entry.slice(prefix.length));
  }

  return '';
}

/** Requests that cannot change anything need no token. */
const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS']);

/**
 * How long a read may hang before this side gives up on it.
 *
 * A request that never comes back holds the in-flight counter above zero for as
 * long as the connection lives, and nothing recovers from that on its own: the
 * loading strip stays up, and every screen that was waiting on the answer waits
 * for ever. The browser does eventually drop a dead connection, but "eventually"
 * is minutes of a page that looks broken.
 *
 * Generous on purpose. This is meant to catch a server that has stopped
 * answering, not a query that is merely slow - the slowest real read here is a
 * long period of entries, which is seconds.
 */
const READ_TIMEOUT_MS = 60000;

/**
 * The loading strip, driven by how many requests are in flight.
 *
 * Counted rather than toggled: three requests starting together and finishing
 * apart would otherwise switch it off while two were still running.
 *
 * Nothing appears for a request that finishes quickly. A strip that flashes for
 * 40ms is noise, and the screen it flashes over is already answering - so it
 * waits, and only says something when there is something to wait for.
 */
const progress = { inFlight: 0, showTimer: null, hideTimer: null };

/** How long a request may take before it is worth mentioning. */
const PROGRESS_DELAY_MS = 140;

/**
 * How long the strip takes to run to the end and fade once nothing is waiting.
 *
 * Named rather than written into the one setTimeout that uses it, because a test
 * has to wait longer than this to see the strip actually go - and a test carrying
 * its own copy of the number starts blaming the wrong thing the day this changes.
 * It matches the transition under .progress.done span in app.css.
 */
const PROGRESS_FADE_MS = 460;

function progressStart() {
  progress.inFlight += 1;

  if (progress.inFlight > 1 || progress.showTimer) return;

  clearTimeout(progress.hideTimer);

  progress.showTimer = setTimeout(() => {
    progress.showTimer = null;

    const bar = $('#progress');
    if (!bar) return;

    // Removed and re-added so the creep animation restarts rather than
    // continuing from where the last request left it.
    bar.classList.remove('done');
    bar.hidden = false;
    void bar.offsetWidth;
  }, PROGRESS_DELAY_MS);
}

function progressDone() {
  progress.inFlight = Math.max(0, progress.inFlight - 1);

  if (progress.inFlight > 0) return;

  // Nothing is waiting any more, so a pending "show it" is dropped: this is the
  // common case, a request that finished before it was worth mentioning.
  if (progress.showTimer) {
    clearTimeout(progress.showTimer);
    progress.showTimer = null;
  }

  // Deliberately not a `return` above. The strip could still be on screen from an
  // earlier request, and then dropping the show timer is only half the job:
  //
  //   a slow request is shown, finishes, and starts fading out;
  //   inside that fade another request starts, which cancels it;
  //   that one finishes quickly, before it was itself worth showing.
  //
  // The fade had been cancelled and nothing re-armed it, so the strip sat there
  // with hidden still false - invisible, because the inner span had already faded,
  // but present, and the counter out of step with the screen. It stayed that way
  // until some later request outlived the delay and put the strip up again, which
  // on a quiet screen is a long time. A browser test caught it as "showing with no
  // request in flight", which is exactly what it was.
  const bar = $('#progress');
  if (!bar || bar.hidden) return;

  bar.classList.add('done');

  // Belt and braces. Under the only traffic there is - api(), which pairs these two
  // - progressStart has already cleared this on the way up from zero, so there is
  // nothing live to cancel here. Nothing enforces that pairing though, and a stray
  // timer would hide a strip that a later request has just put up.
  clearTimeout(progress.hideTimer);

  progress.hideTimer = setTimeout(() => {
    // Only if nothing started again while it was fading out.
    if (progress.inFlight === 0) bar.hidden = true;
  }, PROGRESS_FADE_MS);
}

/**
 * What a refusal means beyond its message.
 *
 * Lifted out of api() so the requests that cannot go through it share it. Three
 * cannot: the download needs the response as a blob, and the two imports need the
 * browser to set a multipart boundary only it knows. Each had written out the
 * part it needed and stopped at the message, so all three missed the two answers
 * that are about the installation rather than about the request - a session that
 * has ended, and maintenance mode - and an upload, the longest-running thing here
 * and so the likeliest to be the request that finds the session gone, showed a
 * red toast on a screen that still looked signed in.
 *
 * The caller throws it. This builds it, and does what the status obliges on the
 * way, which is why it is not simply a constructor.
 */
function refusalFrom(res, body) {
  const err = new Error(errorMessage(body) || `${t('msg.error', 'Error')} ${res.status}`);

  // A 503 from maintenance mode is not a failure of this request, it is the
  // state of the installation. Showing the banner here means every screen
  // reports it the same way rather than each one growing its own handling.
  if (res.status === 503 && body?.error?.maintenance) {
    const banner = $('#maintenance-banner');
    if (banner) {
      banner.textContent = err.message;
      banner.hidden = false;
    }

    // And whoever may not be here while it lasts goes back to the sign-in
    // screen, where the same sentence is waiting.
    //
    // Everything an ordinary account can reach is refused for as long as
    // maintenance is on, so what they had was a signed-in screen where every
    // card was an error and every click another one - the interface insisting
    // they were working while nothing worked. Two clicks after an
    // administrator flipped the switch, and no way to tell it was deliberate.
    //
    // Told to the server rather than only forgotten here: an account signed
    // out by this should have to sign in again afterwards, and a session left
    // standing would let the screen come back by itself the moment maintenance
    // ended.
    //
    // Not for whoever may administer the installation - they are the ones who
    // end it, and the request that brought this back was some other 503.
    if (me.user && !can('settings:manage') && !endingTheSession) {
      endingTheSession = true;

      try {
        void endTheSessionQuietly();
        handBackTheScreen(err.message);
      } finally {
        endingTheSession = false;
      }
    }
  }
  // The status alongside the message, so a caller can tell "you are not
  // signed in" from "that did not work" without parsing prose. The log
  // viewer's poller needs exactly that distinction: on a 401 it has to stop
  // rather than keep asking every few seconds forever.
  err.status = res.status;

  // The refusal itself, kept whole beside the sentence made from it. The
  // sentence is what a person reads; the object holds what could not be turned
  // into one - the words of whatever actually failed, and the reference that
  // finds the matching log line. A caller that has somewhere to fold that away
  // wants it, and every caller that does not can go on using err.message.
  err.refusal = body?.error ?? null;

  // A session that is no longer accepted takes the screen with it.
  //
  // Only where this page believed it had one: the first load asks before
  // anybody has signed in and is answered exactly like this, and treating that
  // as an ending would clear the drafts of a session that never started.
  //
  // Guarded against re-entry, because the ending itself makes requests fail -
  // the pollers it stops are stopped by it, and each of their failures would
  // otherwise arrive here and start the same ending again.
  if (res.status === 401 && me.user && !endingTheSession) {
    endingTheSession = true;

    try {
      handBackTheScreen(t('err.sessionExpired',
        'The session has ended. Please sign in again.'));
    } finally {
      endingTheSession = false;
    }

    // And the Android app is told, which signs in with its token rather than a
    // password and cannot see this for itself: it opens a new session where the
    // token is still good, and asks for a new token where it was taken back. Not
    // on signing out, which the app sees in the requests and answers by
    // disconnecting - told then too, it would sign straight back in.
    window.QubitDeskSession?.ended();
  }

  return err;
}

/**
 * fetch, with a request that never arrived put into words.
 *
 * fetch failing before there is an answer - the server stopped, the connection
 * dropped - throws the browser's own exception, worded in its language and its
 * own way: "Failed to fetch" in one, "NetworkError when attempting to fetch
 * resource." in another. The sentence is ours; the browser's words go where a
 * refusal's original words go, under it. Every request goes through here - api(),
 * and the four that want something api() does not give, which reach_test.go
 * names - so none of them can forget.
 *
 * An aborted request goes back as it came: whoever aborted it asked for it, and
 * api() tells its own timeout from a caller's.
 */
async function reach(url, options) {
  // A write that is already on its way is not sent a second time.
  //
  // A double click, or Enter held down, submits a form twice before the first
  // answer has come back - and a record sent twice is written twice, an import
  // sent twice every row written twice. Measured: two entries, created in the
  // same second, from one form pressed twice. Asked here because
  // every request passes through here, so no form has to remember it.
  const key = writeKey(url, options);

  if (key && writesInFlight.has(key)) {
    const repeated = new Error(t('msg.alreadySending', 'This is already being sent.'));
    repeated.repeated = true;

    throw repeated;
  }

  if (key) writesInFlight.add(key);

  try {
    return await fetch(url, options);
  } catch (err) {
    if (options?.signal?.aborted) throw err;

    const unreachable = new Error(t('msg.unreachable',
      'The server could not be reached. Check the connection and try again.'));
    unreachable.refusal = { detail: err.message };
    unreachable.cause = err;

    // Which the sign-in screen tells apart from a refusal: see showSignInOffline.
    unreachable.unreachable = true;

    throw unreachable;
  } finally {
    if (key) writesInFlight.delete(key);
  }
}

/** The writes on their way now, by what they would change; see reach. */
const writesInFlight = new Set();

/**
 * What a write would change - its method, its address and what it carries - or
 * null for a read, which does no harm twice. A file stands for itself by name,
 * size and time of change, which is what a second press of the same import sends.
 */
function writeKey(url, options) {
  const method = (options?.method ?? 'GET').toUpperCase();
  if (SAFE_METHODS.has(method)) return null;

  const body = options?.body;
  const carried = body instanceof FormData
    ? [...body.entries()].map(([name, value]) => (value instanceof File
      ? `${name}=${value.name}:${value.size}:${value.lastModified}`
      : `${name}=${value}`)).join('&')
    : String(body ?? '');

  return `${method} ${url} ${carried}`;
}

/** When somebody last did something on the page, by its own clock. Opening it is somebody's doing. */
let lastTouched = 0;

/**
 * How long after that a request still counts as theirs: a press reads one list
 * after another, and the last of them is asked for seconds later.
 */
const THEIR_REQUESTS_MS = 10_000;

/** Notices somebody at the page: a press, a key, a wheel, a file dropped, or the browser's way back. */
function wireWhoeverIsThere() {
  for (const event of ['pointerdown', 'click', 'keydown', 'input', 'wheel', 'drop', 'popstate']) {
    window.addEventListener(event, () => { lastTouched = performance.now(); }, { capture: true, passive: true });
  }
}

/**
 * Calls the API and unwraps GoFr's {data, error} envelope.
 *
 * State-changing calls echo the CSRF cookie back in a header. Another site can
 * make the browser send the session cookie, but it can neither read this cookie
 * nor set a custom header, so the echo is what proves the call came from here.
 *
 * @throws {Error} with the server-provided message on a non-2xx response.
 */
async function api(path, options = {}) {
  const method = (options.method ?? 'GET').toUpperCase();

  // A file goes as multipart, whose Content-Type only the browser can write:
  // only it knows the boundary it generated.
  const headers = options.body instanceof FormData
    ? { ...(options.headers ?? {}) }
    : { 'Content-Type': 'application/json', ...(options.headers ?? {}) };

  if (!SAFE_METHODS.has(method)) {
    headers['X-CSRF-Token'] = readCookie('qubitdesk_csrf');
  }

  // A request this page makes by itself says so, and the server then does not
  // count it as anybody being there. Counted, the minute's check kept every session
  // with a page in view open, so the idle timeout never ended the one it is for: a
  // screen left open at lunch. A check on a timer always is one, and so is whatever
  // is asked for while nobody touches the page: the tickets a colleague changed
  // are read again wherever they are shown, all day long.
  if (options.background || performance.now() - lastTouched > THEIR_REQUESTS_MS) {
    headers['X-Background-Request'] = '1';
  }

  // Reads only, and this is the whole reason the distinction is drawn here.
  //
  // Aborting in the browser does not stop the server: it finishes the work either
  // way. Giving up on a write would therefore report a failure for something that
  // succeeded - and somebody would do it again, which for an import means writing
  // every row twice. A read costs nothing but a second attempt.
  //
  // A caller that brought its own signal keeps it: it has a reason of its own for
  // wanting to cancel, and two things aborting one request cannot both be right.
  const giveUp = SAFE_METHODS.has(method) && !options.signal ? new AbortController() : null;
  const countdown = giveUp ? setTimeout(() => giveUp.abort(), READ_TIMEOUT_MS) : null;

  progressStart();

  let res;

  try {
    res = await reach(API + path, {
      ...options,
      headers,
      signal: giveUp ? giveUp.signal : options.signal,
      // Without this a cross-origin deployment would drop the cookies entirely.
      credentials: 'same-origin',
    });
  } catch (err) {
    // Only our own abort is reported as a timeout. A caller's signal firing is
    // their business, and "the server did not answer" would be a lie about it.
    if (giveUp?.signal.aborted) {
      const late = new Error(t('msg.tooSlow',
        'The server did not answer in time. Please try again.'));
      late.tooSlow = true;

      throw late;
    }

    throw err;
  } finally {
    // Cleared whatever happened, so a fast request does not leave a timer holding
    // a controller it has no further use for.
    clearTimeout(countdown);

    // In a finally, so a refused connection does not leave the strip running for
    // as long as the page is open.
    progressDone();
  }

  noticePermissionChange(res.headers.get('X-Permissions-Revision'));

  let body = null;
  try {
    body = await res.json();
  } catch {
    // A 204 or an error page has no JSON body; fall through to the status.
  }

  if (!res.ok) {
    throw refusalFrom(res, body);
  }

  return body ? body.data : null;
}

/**
 * The message to show for a failed request, in the reader's language where the
 * server said which rule was broken.
 *
 * The server writes its refusals in English at the point the rule is enforced,
 * which is right for the log and wrong for the person who tripped over it. Errors
 * that name themselves carry a code and the values the sentence interpolated, so
 * the sentence is looked up here and the values put back in German word order.
 * Anything without a code falls back to the server's own wording, which is what
 * every error did before.
 */
function errorMessage(body) {
  const err = body && body.error;
  if (!err) return '';
  if (typeof err === 'string') return err;

  return describeRefusal(err);
}

/**
 * FIELD_NAMES is the English a refused field is named by, in the words the forms
 * and tables use.
 *
 * Refusals name fields by their column names. German has field.<name> for each,
 * and English has no dictionary, so English is whatever the lookup falls back to -
 * which was the name itself: an English refusal read "Invalid field(s):
 * sessionIdleMinutes" about a box labelled Sign out after inactivity. The same
 * arrangement as PERMISSION_TITLES, for the same reason.
 */
const FIELD_NAMES = {
  access: 'Access',
  actions: 'Steps',
  actualEndAt: 'Actual end',
  actualStartAt: 'Actual start',
  agentId: 'Agent',
  allClasses: 'All asset classes',
  allTeams: 'All teams',
  area: 'Made to',
  article: 'Article',
  articles: 'Which articles',
  attachment: 'Attachment',
  authUrl: 'Sign-in address',
  autoReply: 'Receipt',
  banner: 'Banner text',
  baseDn: 'Base DN',
  bcc: 'Bcc',
  before: 'Older than',
  body: 'Text',
  breakdown: 'Counted by',
  builderId: 'Change builder',
  by: 'Counted by',
  calendarId: 'Calendar',
  category: 'Category',
  categoryId: 'Category',
  cc: 'Cc',
  changedTo: 'Changed until',
  channel: 'Channel',
  city: 'City',
  class: 'Class',
  classId: 'Class',
  classes: 'Asset classes',
  clientId: 'Client ID',
  clientSecret: 'Client secret',
  code: 'Code',
  comment: 'Comment',
  companyName: 'Company',
  companyUrl: 'Company website',
  conditions: 'Conditions',
  confirmed: 'Confirmed accounts',
  contact: 'Contact',
  contactId: 'Contact',
  country: 'Country',
  createdTo: 'Opened until',
  critical: 'Only critical assets',
  customerVisible: 'Visible in the customer portal',
  defaultRole: 'Default role',
  deploymentState: 'Deployment state',
  deploymentStateId: 'Deployment state',
  description: 'Description',
  displayName: 'Display name',
  domains: 'Mail domains',
  email: 'Email',
  end: 'Last day',
  events: 'Events',
  fax: 'Fax',
  field: 'Field',
  expiresInDays: 'Valid for (days)',
  filter: 'Which tickets',
  finished: 'Finished tickets',
  firstName: 'First name',
  firstResponseMinutes: 'First response (minutes)',
  folder: 'Folder',
  followed: 'Teams you follow',
  followUp: 'Answer to a closed ticket',
  followUpRejection: 'Rejection',
  footerText: 'Footer',
  forwards: 'Forwarded article',
  freeDays: 'Free days',
  from: 'From',
  functionality: 'Functionality',
  header: 'Header',
  holidayPlace: 'Public holidays',
  host: 'Host',
  hours: 'Working hours',
  icon: 'Icon',
  id: 'ID',
  ids: 'Records on the page',
  impactId: 'Impact',
  incidentState: 'Incident state',
  incidentStateId: 'Incident state',
  inUse: 'Only assets in use',
  instruction: 'Instruction',
  intoId: 'Merge into',
  issuer: 'Issuer address',
  justification: 'Justification',
  keep: 'Backups kept',
  keywords: 'Keywords',
  kind: 'Shown as',
  label: 'Name shown',
  language: 'Language',
  lastName: 'Last name',
  ldapSyncMaxDeleteRatio: 'Deletion limit',
  legalNotice: 'Legal notice',
  level: 'Level',
  limit: 'Per page',
  linkType: 'Kind of link',
  locked: 'Locked',
  logLevel: 'Log level',
  macroIds: 'Macros',
  mailOff: 'Not by mail',
  managerId: 'Change manager',
  maxLength: 'Longest text',
  messages: 'Texts',
  mine: 'Only my tickets',
  minutes: 'Minutes',
  mobile: 'Mobile',
  name: 'Name',
  nextStateId: 'Moves on to',
  note: 'Comment',
  number: 'Number',
  oauthProfileId: 'Sign-in profile',
  object: 'Kind of record',
  options: 'Options',
  order: 'Direction',
  organisation: 'Organisation',
  organisationId: 'Organisation',
  organisationIds: 'Organisations',
  organisations: 'Organisations',
  otherEmails: 'Other email addresses',
  overdue: 'Only overdue tickets',
  covering: 'Only tickets I cover for somebody away',
  owner: 'Owner',
  ownerId: 'Owner',
  page: 'Page',
  parentId: 'Under',
  password: 'Password',
  pattern: 'Looks for',
  pendingMinutes: 'Waits for (minutes)',
  pendingUntil: 'Pending until',
  phone: 'Phone',
  planIds: 'Execution plans',
  plannedEndAt: 'Planned end',
  plannedMinutes: 'Planned effort (minutes)',
  plannedStartAt: 'Planned start',
  port: 'Port',
  position: 'Position in the form',
  postalCode: 'Postal code',
  priority: 'Priority',
  priorityId: 'Priority',
  q: 'Search',
  query: 'The search',
  queue: 'Team',
  queueId: 'Team',
  rateLimit: 'Rate limit',
  rateLimitWindowSeconds: 'Rate limit window (seconds)',
  recipient: 'To',
  recipients: 'Recipients',
  record: 'Record',
  refreshSeconds: 'Asked again',
  region: 'State or region',
  report: 'Report',
  requestedAt: 'Requested for',
  responsible: 'Responsible',
  responsibleId: 'Responsible',
  role: 'Role',
  roles: 'Roles',
  rows: 'Tickets shown',
  schedule: 'Schedule',
  scope: 'Scope',
  searchId: 'Saved search',
  security: 'Encryption',
  serviceLevel: 'SLA/service agreement',
  serviceLevelId: 'SLA/service agreement',
  sessionIdleMinutes: 'Sign out after inactivity (minutes)',
  sessionLifetimeHours: 'Session lifetime (hours)',
  set: 'What it does',
  signature: 'Signature',
  skip: 'Rows left out',
  solutionMinutes: 'Solution (minutes)',
  sort: 'Sorted by',
  sourceObject: 'From',
  start: 'First day',
  state: 'State',
  stateId: 'State',
  street: 'Street',
  subject: 'Subject',
  substituteId: 'Substitute',
  switchedOff: 'Notifications you take',
  syncSchedule: 'Schedule',
  systemAddressId: 'Sends from',
  tabTitle: 'Browser tab',
  targetObject: 'To',
  text: 'Words in the ticket',
  theme: 'Appearance',
  ticket: 'Ticket',
  tiles: 'Tiles',
  times: 'Times',
  timezone: 'Timezone',
  title: 'Title',
  to: 'To',
  tokenUrl: 'Token address',
  traceExporter: 'Trace exporter',
  tracerRatio: 'Share of traces recorded',
  tracerUrl: 'Collector',
  type: 'Type',
  typeId: 'Type',
  types: 'State types',
  unlockMinutes: 'Unlock after (minutes)',
  updateMinutes: 'Between responses (minutes)',
  url: 'Website',
  usageContext: 'Usage context',
  userFilter: 'User filter',
  username: 'User name',
  valid: 'Only valid entries',
  validity: 'Validity',
  value: 'Value',
  visibility: 'Who may read it',
  warnPercent: 'Warn after (% of the time)',
  watched: 'Only tickets I watch',
  unread: 'Only tickets with new articles',
  weekdays: 'Weekdays',
  workOrderTypeId: 'Work order type',
  zone: 'Timezone',
};

/**
 * fieldName names a refused field the way the screen names it, in the reader's
 * language. A dynamic field is refused as fields.<name>, the path the request
 * named it by, and is named by its label - which is the installation's own, in
 * whatever language it was written in. What formats a text is refused as bodyHtml
 * and named as the text is, because the two stand in one box.
 */
function fieldName(field) {
  const dynamic = field.startsWith('fields.') ? field.slice('fields.'.length) : null;
  if (dynamic !== null) {
    const known = cache.dynamicFields.find((one) => one.name === dynamic);

    return known ? fieldLabel(known) : dynamic;
  }

  const name = field.replace(/Html$/, '');

  return t(`field.${name}`, FIELD_NAMES[name] ?? name);
}

/**
 * The validity an entry has, in all three states. An answer from before the
 * third state carries valid alone, which says one of the other two.
 */
function validityOf(entry) {
  return entry?.validity ?? (entry?.valid === false ? 'invalid' : 'valid');
}

/** An entry's validity as a table cell says it, in the reader's language. */
function validityWord(entry) {
  const validity = validityOf(entry);
  if (validity === 'invalid-temporarily') return t('validity.invalidTemporarily', 'invalid-temporarily');

  return validity === 'invalid' ? t('validity.invalid', 'invalid') : t('validity.valid', 'valid');
}

/**
 * One refusal, in the reader's language where the server said which rule it was.
 *
 * Split out of errorMessage because a refusal does not always arrive as an error
 * status. The connection test answers 200 with the reason inside it - a database
 * that cannot be reached is information about what somebody typed, not a fault -
 * and that put it outside this path, so it was shown as the English prose the
 * server wrote. Two renderings of one thing is one too many. A synchronisation
 * that a guard refuses answers 200 the same way, with its reason in the report.
 */
function describeRefusal(err) {
  // Maintenance is the one refusal whose sentence may not be ours: an
  // administrator who wrote the notice wrote it for the people who will read it.
  // The server sends this code only when nobody did, so the default is the one
  // thing translated here - and it is the sentence the banner already carries, so
  // both say the same words.
  if (err.code === 'maintenance') {
    return t('err.maintenance',
      'This installation is temporarily unavailable for maintenance.');
  }

  // The named fields first, and before the code, which is the ordering this got
  // wrong the moment a code was added to them: a rejection that says which fields
  // is strictly more use than the sentence it would otherwise fall back to, and
  // the sentence was winning simply because it was tested for first.
  //
  // The fields are labelled the way the form labels them rather than by their
  // column names, which is the whole reason they travel as data.
  if (Array.isArray(err.param) && err.param.length) {
    const named = err.param.map(fieldName);

    return `${t('err.invalidFields', 'Invalid field(s)')}: ${named.join(', ')}`;
  }

  if (err.code) {
    const translated = t(`err.${err.code}`, '');
    if (translated) return fillIn(translated, refusalValues(err.code, err.values));
  }

  if (err.message) return serversSentence(err.message, err.code, err.values);

  return JSON.stringify(err);
}

/**
 * The part of a refusal that was never going to be translatable.
 *
 * A driver's "dial tcp 10.0.0.4:5432: connect: connection refused", a directory
 * library's own wording, a file system's "permission denied". None of it is this
 * application's prose - it is written by somebody else, in English, and the list
 * of sentences it can produce has no end, so no dictionary here can cover it.
 *
 * Which leaves two bad options and one good one. Showing it is showing a German
 * reader a line they cannot use, on the screen where the problem is. Hiding it
 * is throwing away the only text that says what actually happened. Folding it
 * away serves both: the sentence on screen is in the reader's language, and the
 * words an administrator needs are one click below it.
 *
 * The reference goes with it. The same string is in the log line the server
 * wrote, so somebody reading a screenshot and somebody reading the log are
 * looking at the same occurrence - which is exactly what a generic message
 * otherwise costs.
 */
function refusalDetail(err) {
  if (!err || typeof err !== 'object') return '';

  const parts = [];

  if (err.detail) parts.push(err.detail);

  if (err.ref) {
    parts.push(fillIn(t('detail.reference', 'Reference: {0}'), [err.ref]));
  }

  return parts.join('\n\n');
}

/**
 * A block of text that is not in the reader's language, open to begin with as
 * every fold is since the maintainer asked on 2026-12-04, and folded away by
 * whoever does not want it.
 */
function detailDisclosure(detail) {
  const box = el('details', { class: 'refusal-detail' },
    el('summary', { text: t('detail.show', 'Technical details') }),
    el('pre', { class: 'refusal-text', text: detail }));

  box.open = true;

  return box;
}

/**
 * Writes a refusal into an element: the sentence, and the detail under it.
 *
 * One function because there are two places a refusal lands - a notice in the
 * corner and a line under a form - and they had drifted into saying the same
 * thing two different ways.
 */
function showRefusal(target, err) {
  if (!target) return;

  target.replaceChildren(el('span', { class: 'refusal-sentence', text: describeRefusal(err) }));

  const detail = refusalDetail(err);
  if (detail) target.append(detailDisclosure(detail));
}

/**
 * Which values of which refusal the screen writes in words of its own.
 *
 * fillIn writes a number the way the tables beside it do, and a string as it
 * arrives. Some strings arrive in a form nobody on this screen reads: a day in
 * the order the wire uses, a state as the word it is stored under, the kind of
 * record a "not found" names, a field by its name on the wire. So a German
 * refusal would say "ist closed_successful" beside a badge saying "erfolgreich
 * geschlossen" - a word the reader could look for and find nowhere.
 *
 * Named by code and position, because on the wire the values are plain strings
 * and stay so: an API client reads them too. Which of them is a day or a state is
 * known here, beside the sentences, and in the call that sends it.
 * TestARefusalWritesItsValuesTheWayTheScreenDoes reads every such call and fails
 * on one this does not name.
 */
const REFUSAL_VALUES = {
  accountLocked: { 0: fmtDate },
  notFound: { 0: entityName },
  stateShipped: { 0: statusName },
  stateInUse: { 0: statusName },
  stateRetired: { 0: statusName },
  stateEndsAWait: { 0: statusName },
  priorityShipped: { 0: priorityName },
  priorityInUse: { 0: priorityName },
  priorityRetired: { 0: priorityName },
  typeShipped: { 0: ticketTypeName },
  typeInUse: { 0: ticketTypeName },
  typeRetired: { 0: ticketTypeName },
  systemRoleUnrenamable: { 0: roleTitle },
  systemRoleRightsFixed: { 0: roleTitle },
  systemRoleDescriptionFixed: { 0: roleTitle },
  systemRoleUsageFixed: { 0: roleTitle },
  systemRoleUndeletable: { 0: roleTitle },
  defaultRoleUndeletable: { 0: roleTitle },
  roleStillAssigned: { 0: roleTitle },
  directoryRoleAdministers: { 0: roleTitle },
  adminRoleMustAdminister: { 0: roleTitle },
  portalAccountAdministers: { 1: roleTitle },
  roleHeldByPortalAccounts: { 0: roleTitle },
  macroStepInvalid: { 1: fieldName },
  mailConditionInvalid: { 1: fieldName },
  catalogValueRetired: { 0: catalogValueTitle },
  configItemClassRetired: { 0: catalogValueTitle },
  classReadOnly: { 0: catalogValueTitle },
  configItemNoDefinition: { 0: catalogValueTitle },
  configItemAttributeUnknown: { 0: attributePath },
  configItemCountInvalid: { 0: attributePath },
  configItemValueRequired: { 0: attributePath },
  configItemValueTooLong: { 0: attributePath },
  configItemValueInvalid: { 0: attributePath },
  configItemValueGone: { 0: attributePath },
  changeStateNotAllowed: { 0: catalogValueTitle, 1: catalogValueTitle },
  workOrderStateNotAllowed: { 0: catalogValueTitle, 1: catalogValueTitle },
};

/** The values of one refusal, each written the way the rest of the screen writes it. */
function refusalValues(code, values) {
  const written = REFUSAL_VALUES[code];
  if (!written || !Array.isArray(values)) return values;

  return values.map((value, i) => (written[i] && typeof value === 'string'
    ? written[i](value)
    : value));
}

/**
 * The server's own sentence for a refusal, which is what a reader of English is shown, with its
 * values written the way the rest of the screen writes them as well. The server puts a name in
 * quotes, by which a state called "open" is told from the word; a day is found as it stands.
 */
function serversSentence(sentence, code, values) {
  return (refusalValues(code, values) ?? []).reduce((said, written, i) => {
    if (written === values[i]) return said;

    return REFUSAL_VALUES[code][i] === fmtDate
      ? said.replaceAll(values[i], () => written)
      : said.replaceAll(`"${values[i]}"`, () => `"${written}"`);
  }, sentence);
}

/**
 * Puts {0}, {1} ... back into a translated sentence.
 *
 * A fractional number is shown to two places, which is how hours are written
 * everywhere else on screen - a refusal saying 6.5 next to a table saying 6.50
 * would read as two different figures.
 */
function fillIn(text, values) {
  if (!Array.isArray(values) || !values.length) return text;

  return text.replace(/\{(\d+)\}/g, (whole, index) => {
    const value = values[Number(index)];
    if (value === undefined || value === null) return whole;
    if (typeof value !== 'number') return String(value);

    return Number.isInteger(value) ? String(value) : fmtNumber(value);
  });
}

// -------------------------------------------------------------------- utils

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];

/**
 * The languages this installation speaks, each by what it calls itself, English
 * first: written into the document by the server, from the dictionaries the
 * binary carries, so a language is offered here as soon as its file is there and
 * nothing in this script has to be told.
 *
 * Read from the document rather than asked of the API, because the document is
 * what the service worker keeps - offline, this is still known. Here rather than
 * beside the dictionaries because the appearance texts' languages are read from
 * it while this script is still loading.
 */
const LANGUAGES = (() => {
  const offered = {};

  for (const tag of $$('meta[name="language"]')) {
    if (tag.content && tag.dataset.name) offered[tag.content] = tag.dataset.name;
  }

  // The served document always carries them; only a page opened some other way
  // does not, and that page speaks English.
  return typeof offered.en === 'string' ? offered : { en: 'English' };
})();

/** Whether the signed-in user holds at least one of the given permissions. */
function can(...permissions) {
  if (!me.authEnabled) return true;

  // None while the initial password stands: the server refuses every right until
  // it is replaced (Authorizer.permittedPrincipal), and a place or a button that
  // answers only with that refusal is worse than none - see holdForTheInitialPassword.
  if (initialPasswordPending()) return false;

  return permissions.some((p) => me.permissions.includes(p));
}

/**
 * Whether the reader is one of the staff: the portal is a customer's, and any other right
 * the staff's. Asked of the rights themselves, because can() allows everything for as long
 * as nobody is known to be there.
 */
const isOfTheStaff = () => me.permissions.some((right) => right !== 'portal:use');

/**
 * Whether the account signed in still has the password it was given rather than
 * one of its own: an account created without one, or one whose password an
 * administrator reset.
 */
function initialPasswordPending() {
  return Boolean(me.authEnabled && me.user?.mustChangePassword);
}

/**
 * Tells somebody their rights changed while they were signed in.
 *
 * The server has always applied the change on the very next request - it resolves
 * who is calling from the database every time - but the interface read /me once at
 * start-up and kept whatever it was given. So a right taken away showed up as a
 * refusal on a button that was still on screen, and a right granted showed up as
 * nothing at all until the next sign-in.
 *
 * Three things arrive here, and all of them arrive as a revision to compare with
 * the one /me gave: the header on every response, the once-a-minute poll below,
 * and the announcement stream, which is the only one of the three that reaches a
 * page nobody is touching. Once per change, whichever of them got here first -
 * the recorded value moves forward, so the next one through is already in
 * agreement and says nothing.
 *
 * A banner rather than a toast. The case this is written for is a screen somebody
 * is reading rather than working in, and a notice that takes itself down after a
 * few seconds is one that a person who stepped away never sees - they come back
 * to a screen that looks right and is not. It is a state, like the two notices
 * above it: true until the page is loaded again.
 *
 * A reload rather than re-reading /me in place: what a role opens is more than a
 * set of tabs - it is which screens were loaded at all - and reloading is the one
 * way to be sure the whole interface agrees about it.
 */
function noticePermissionChange(revision) {
  if (!revision || !me.user || !me.permissionsRevision) return;
  if (revision === me.permissionsRevision) return;

  me.permissionsRevision = revision;

  showRightsChanged();
}

/** Puts the notice up, where it stays until the page is loaded again. */
function showRightsChanged() {
  const banner = $('#rights-banner');
  if (banner) banner.hidden = false;
}

/**
 * Takes it down.
 *
 * For a screen that is about to belong to somebody else: a session that ends
 * leaves every card behind it, and the previous account's news is the one thing
 * that must not be waiting for whoever signs in next.
 */
function hideRightsChanged() {
  const banner = $('#rights-banner');
  if (banner) banner.hidden = true;
}

/**
 * How often to ask whether this account may still do what it could a minute ago.
 *
 * The revision travels on every response, so anybody clicking around finds out
 * without this. Somebody reading a screen is not clicking around, and the case
 * that matters is exactly that one: a right is withdrawn while the person it was
 * withdrawn from is looking at the screen it opened.
 *
 * The stream is what covers that case now - the server checks the account behind
 * an open connection and writes down it when the answer moves, so the notice
 * arrives within seconds of the change and without anybody doing anything. This
 * is the fallback underneath it: a browser with no EventSource, a connection a
 * proxy has quietly dropped, a stream that has not reconnected yet.
 *
 * A minute is right for a fallback. This is a notice rather than an enforcement -
 * the API refuses a withdrawn right on the very next call whatever the interface
 * believes - so the only thing at stake is how long somebody looks at a screen
 * that has stopped being true.
 */
const PERMISSION_POLL_MS = 60000;

let permissionPoll = null;

/**
 * Asks periodically, and at once whenever the tab is looked at again.
 *
 * /me rather than a dedicated endpoint: every authenticated response carries the
 * revision header, api() compares it, and this one also happens to be the answer
 * to "what may I do", so nothing new had to be built or kept in step.
 *
 * Not while the tab is hidden. A window left open overnight would otherwise ask
 * five hundred times to tell nobody anything, and the check on becoming visible
 * again covers the whole gap in one request - which is the moment somebody would
 * find out anyway.
 */
function startPermissionPolling() {
  stopPermissionPolling();

  permissionPoll = setInterval(askWhetherTheScreenIsStillTrue, PERMISSION_POLL_MS);
}

/**
 * The two background questions, asked together.
 *
 * They answer one worry from opposite sides: what this account may do, and
 * whether the installation is open to it at all. Both are for the screen somebody
 * is reading rather than working in, which is the case neither the revision
 * header nor a refused click covers.
 *
 * One function because they are asked from two places - the minute beat, and the
 * moment a hidden tab is looked at again - and written out twice is how the
 * second place came to ask only the first of them. The interval is allowed to
 * skip while the tab is hidden precisely because coming back covers the gap in
 * one go, so a return that asked half the question left the interface standing
 * through a maintenance switch for up to a minute.
 *
 * The guard belongs here rather than at each caller: visibilitychange fires on
 * the way out as well as the way back.
 */
function askWhetherTheScreenIsStillTrue() {
  if (document.hidden || !me.user) return;

  // Failures are ignored on purpose. This is a background check nobody asked
  // for, and a toast about it - on a screen somebody is reading, once a minute
  // for as long as the network is unhappy - would be worse than the thing it
  // is watching for.
  api('/me', { background: true }).catch(() => {});

  // The announcement stream notices maintenance within seconds; this is what
  // covers a browser that has no EventSource at all.
  void checkWhetherStillWelcome();

  // And whether there is a newer version, for the same reason the two above are
  // asked here. The hourly watch says "A day left open should notice a release",
  // and a day left open is usually a day spent hidden - where its interval skips
  // by its own guard, and where browsers throttle timers heavily in any case.
  //
  // Asked of the watch rather than of the permission: startReleaseWatch already
  // decides who is offered this news and returns without starting for everybody
  // else, so a poll that is not running is the same answer without a second copy
  // of the rule.
  if (releasePoll) checkForRelease();
}

/**
 * Asks whether this installation is still open to whoever is looking at it, and
 * hands the screen back if it is not.
 *
 * Maintenance mode refuses everything an ordinary account does, which is the
 * point - but what it left behind was the whole interface standing, every card
 * an error and every click another one, with nothing saying that was deliberate.
 *
 * /maintenance is one of the endpoints maintenance mode deliberately keeps
 * answering, so this works from inside it - which is the whole reason the
 * question can be asked at all.
 *
 * Not for whoever may administer the installation. They are the ones who end it,
 * and signing them out of the screen with the switch on it would be the trap
 * this mode is written to avoid.
 */
async function checkWhetherStillWelcome() {
  if (!me.user || can('settings:manage') || endingTheSession) return;

  let state;

  try {
    state = await api('/maintenance', { background: true });
  } catch {
    // Unreachable, or refused. Either way this is a background question and the
    // answer to a failed one is to ask again next time.
    return;
  }

  if (!state?.enabled || endingTheSession) return;

  endingTheSession = true;

  try {
    void endTheSessionQuietly();
    handBackTheScreen(state.message || t('err.maintenance',
      'This installation is temporarily unavailable for maintenance.'));
  } finally {
    endingTheSession = false;
  }
}

function stopPermissionPolling() {
  clearInterval(permissionPoll);
  permissionPoll = null;
}

/** How often an open tab asks again. A day left open should notice a release. */
const RELEASE_POLL_MS = 60 * 60 * 1000;

let releasePoll = null;

/**
 * Tells whoever may install one that a newer version exists.
 *
 * The version card says the same thing and says it on one screen, which nobody
 * visits to find out. An installation can sit three releases behind because the
 * only place that mentions it is the place you go once a quarter.
 *
 * A banner rather than a toast, because a toast fades and this is worth not
 * losing - and not dismissable, which it once was. Dismissing read as a
 * courtesy and worked out as the same three releases behind, arrived at by
 * clicking a cross once on a busy morning. It is a state rather than news: a
 * newer version exists whether or not anybody wants to hear it, and it goes
 * when it stops being true.
 *
 * Only for the people who can act on it. Everybody else would be told about
 * work they cannot do, by an application that will not stop mentioning it.
 */
function startReleaseWatch() {
  stopReleaseWatch();

  // Only for the people who can act on it. Everybody else would be told about
  // work they cannot do, by an application that will not stop mentioning it.
  if (!can('settings:manage')) return;

  checkForRelease();

  releasePoll = setInterval(() => {
    if (document.hidden) return;

    checkForRelease();
  }, RELEASE_POLL_MS);
}

function stopReleaseWatch() {
  clearInterval(releasePoll);
  releasePoll = null;

  const banner = $('#release-banner');
  if (banner) banner.hidden = true;
}

async function checkForRelease() {
  let state;

  try {
    state = await api('/settings/update', { background: true });
  } catch {
    // Taken down, not left standing. A feed that cannot be reached is not this
    // installation being broken, and the version card says so where somebody has
    // gone looking - but the refusal that matters here is the other one: this
    // endpoint needs settings:manage, so an ordinary account is answered 403.
    //
    // Returning without hiding left whatever was on screen. Sign out of an
    // administrator and in as somebody who only works here, in the same page,
    // and the banner stayed - the previous account's news, with a working link
    // to a screen the new one may not have.
    hideReleaseBanner();

    return;
  }

  showReleaseState(state);
}

/**
 * Puts an answer about the newest version on screen, or takes the notice down.
 *
 * Its own function because two things ask that question and both have to end at
 * the same banner: the hourly watch above, and the button on the version card.
 * The button redrew only the card, so the one moment somebody is certainly
 * looking - they pressed it to find out - was the one moment the stripe across
 * the top of every screen went on saying nothing. An hour later it agreed with
 * the card, which is a long time to be told two things at once.
 */
function showReleaseState(state) {
  // Newer rather than installable: a container cannot install it from here, and
  // the person reading this is still the one who should know.
  if (!state?.newer || !state.latest) {
    hideReleaseBanner();

    return;
  }

  // Through the redraw registry, so the sentence follows a language change like
  // everything else the script writes.
  redrawable('release', () => drawReleaseBanner(state));
}

// hideReleaseBanner takes the notice down and stops it being redrawn.
//
// One function because there are three reasons to do it - refused, nothing
// newer, nobody signed in - and a banner that is only hidden on two of them is
// a banner that survives the third.
function hideReleaseBanner() {
  const banner = $('#release-banner');
  if (banner) banner.hidden = true;

  stopRedrawing('release');
}

function drawReleaseBanner(state) {
  const banner = $('#release-banner');
  if (!banner) return;

  const text = $('#release-text');

  text.textContent = '';

  // The version is the link, and the sentence is built around it rather than
  // followed by a button.
  //
  // There was a button beside this reading "Open Settings". Two things to read
  // where one would do, and the one it left out is the one somebody actually
  // wants to press: a release has a number, and the number is what they are
  // deciding about. So the sentence is split at the place the number goes and
  // the number is put there as the control.
  //
  // Split on the placeholder itself rather than on a marker put through the
  // filler: where the number falls in the sentence is the translator's
  // business, and the two halves are whatever they wrote around it.
  const [before, after] = t('update.available',
    'Version {0} is available. This installation runs {1}.').split('{0}');

  // Both halves through fillIn, not only the one after the split. The freedom the
  // comment above buys is where the *new* version falls; the running one has to
  // be as free, and a sentence naming it first - ordinary word order in plenty of
  // languages - put a literal {1} across the top of every screen. German happens
  // to put them the other way round, so nothing showed it, and nothing would:
  // the placeholder check compares which values a translation carries, not where.
  text.append(fillIn(before ?? '', [state.latest, state.running]));

  const link = el('button', {
    type: 'button',
    class: 'link-button',
    id: 'release-open',
    text: state.latest,
  });

  link.addEventListener('click', openTheVersionCard);
  text.append(link);

  text.append(fillIn(after ?? '', [state.latest, state.running]));

  banner.hidden = false;
}

/** Takes whoever pressed it to the card that installs the new version. */
function openTheVersionCard() {
  bringIntoView('admin', $('#update-card'), 'center');
}

/**
 * What this browser remembers of the account that is signed in, or null: the screen it
 * was on, how it likes something laid out. Per account, so that two people sharing a
 * browser do not inherit each other's; and it outlives the sign-out, or coming back
 * tomorrow would begin at the start.
 *
 * A browser can refuse to keep anything, as some do in private browsing, which costs the
 * choice and nothing else.
 */
function rememberedHere(name) {
  try {
    return localStorage.getItem(keyHere(name));
  } catch {
    return null;
  }
}

/** What this browser keeps something of the account under; see rememberedHere. */
function keyHere(name) {
  return `qubitdesk_${name}_${me.user?.id ?? 0}`;
}

/** Has this browser remember something of the account, or forget it for null; see rememberedHere. */
function rememberHere(name, value) {
  try {
    if (value === null) localStorage.removeItem(keyHere(name));
    else localStorage.setItem(keyHere(name), value);
  } catch {
    // The choice holds for as long as the page is open.
  }
}

// --------------------------------------------------------------- announcements

/**
 * The open connection the server writes down when something is about to happen
 * to the application itself.
 *
 * Everything else here is a question this page asked. This is the one thing that
 * cannot be: an update replaces the binary underneath and, where the platform
 * allows it, restarts into it seconds later. Somebody in the middle of typing an
 * entry finds out by the application vanishing.
 *
 * EventSource rather than a shorter poll. A poll fast enough to be a warning is a
 * request per second per open tab, for ever, to say "nothing" - and it would
 * still be late. This costs one idle connection and arrives at once. It also
 * reconnects by itself, which is what turns the restart into something the page
 * can notice and recover from rather than a wall of failed requests.
 */
let announcements = null;

/** What was last announced, so a reconnection knows what it is coming back from. */
let announced = null;

function startAnnouncements() {
  stopAnnouncements();

  if (!me.user || typeof EventSource !== 'function') return;

  announcements = new EventSource('/api/v1/events');

  announcements.addEventListener('announcement', (event) => {
    let announcement;

    try {
      announcement = JSON.parse(event.data);
    } catch {
      return;
    }

    applyAnnouncement(announcement);
  });

  // The other thing this connection carries, and the only one that is about the
  // account holding it rather than about the installation.
  //
  // Here rather than in a poll of its own because the connection is already open
  // and already belongs to this account, so the answer costs nothing to receive
  // and arrives at the moment it becomes true. That is the whole point: the
  // person a right was taken from is, by definition, not the person clicking
  // around to find out.
  announcements.addEventListener('permissions', (event) => {
    let change;

    try {
      change = JSON.parse(event.data);
    } catch {
      return;
    }

    noticePermissionChange(change.revision);
  });

  // The connection dropping is not an error to report. It is the ordinary way a
  // restart looks from here, and the browser is already reconnecting - which is
  // handled where the reconnection succeeds rather than here, because a failure
  // to reconnect means the application is not back yet and there is nothing to
  // say to anybody about that.
  //
  // It is, however, the first thing a screen notices when the installation goes
  // out of service: this stream is one of the requests maintenance mode refuses,
  // and the browser retries it every few seconds. Everything else an idle screen
  // asks for is exempt - who you are, what the branding is - so without this a
  // screen nobody is touching would sit there working-looking until its next
  // click, or until the once-a-minute permission poll came round.
  announcements.addEventListener('error', () => { void checkWhetherStillWelcome(); });

  // The first open is the connection this page asked for; every later one is the
  // browser coming back after it dropped.
  let opened = false;

  announcements.addEventListener('open', () => {
    // Back. If the last thing said was that a restart was coming, this is the
    // other side of it: the application is answering again, and it is a different
    // version from the one this page was loaded from.
    //
    // Reloading is the only honest thing to do. The script, the stylesheet and
    // the markup in this tab all came from the previous version, and carrying on
    // with them against a new API is how a page ends up half working in ways
    // nobody can reproduce.
    if (announced === 'update.restarting') {
      announced = null;
      window.location.reload();

      return;
    }

    if (!opened) {
      opened = true;

      return;
    }

    // What still stands is replayed to every connection, right after this, so
    // what was said before is taken down and the replay puts back what is still
    // true. A retraction is not replayed - the hub forgets the update it takes
    // back - so a page away when an installation was abandoned kept "a new
    // version is being installed" up for good.
    forgetTheUpdateNotice();

    // And the restart is asked of the process rather than of what this page
    // heard: an announcement lives in the memory of the process that made it, so
    // a page asleep through an update, or offline the moment the restart was
    // said, came back to the new version with nothing to tell it.
    void theVersionChanged().then((changed) => {
      if (changed) window.location.reload();
    });
  });
}

function stopAnnouncements() {
  if (announcements) announcements.close();
  announcements = null;

  forgetTheUpdateNotice();
}

/** Takes down what was said about an update, and forgets that it was said. */
function forgetTheUpdateNotice() {
  announced = null;

  stopRedrawing('announcement');

  const banner = $('#update-banner');
  if (banner) banner.hidden = true;
}

/**
 * Puts an announcement on screen.
 *
 * A banner rather than a toast: a toast fades, and this has to be true for as
 * long as it is true. Nothing is dismissable either - what it describes does not
 * stop being the case because somebody closed it.
 */
function applyAnnouncement(announcement) {
  // Maintenance is not one of the update banner's messages and must not be
  // written into it - nor recorded as the last thing announced, which is what
  // the reconnection handler reads to decide whether a restart just finished.
  //
  // It carries nothing of its own on purpose: what the state is, and what the
  // administrator wrote about it, is read from /maintenance, which keeps
  // answering while everything else is refused.
  if (announcement.kind === 'instance.maintenance') {
    void checkWhetherStillWelcome();
    void loadMaintenance({ background: true });

    return;
  }

  // Neither is a ticket's change a banner, nor is it remembered: it is a nudge
  // to ask again what is on screen.
  if (announcement.kind === 'tickets.changed') {
    ticketsChanged();

    return;
  }

  announced = announcement.kind;

  // Through the redraw registry, so a language change reaches it like everything
  // else the script writes. Without this the banner kept whatever words it was
  // built with while the page around it changed language - and this is the one
  // message on the screen that somebody may be reading precisely because they do
  // not understand what is happening.
  redrawable('announcement', () => drawAnnouncement(announcement));
}

/** The timer gathering the nudges a run of ticket changes gives into one. */
let ticketsChangedTimer = null;

/**
 * Counts the reader's tickets again and asks what they were told, and asks again what
 * the overview shows, its widgets with it, and what the ticket list does, once tickets
 * stopped changing for a moment - a job that changes a hundred tickets nudges a hundred
 * times, and is answered once. The counters and the bell are on every screen, and the
 * two others are asked for while they are the one shown; another asks when it is opened.
 */
function ticketsChanged() {
  clearTimeout(ticketsChangedTimer);

  ticketsChangedTimer = setTimeout(() => {
    loadTicketCounters().catch((err) => toastFailure(err));
    loadTold().catch((err) => toastFailure(err));
    if ($('#view-overview')?.hidden === false) loadOverview().catch((err) => toastFailure(err));
    ticketListChanged();
  }, 1500);
}

/** Writes one announcement into the banner, in the language now in force. */
function drawAnnouncement(announcement) {
  const banner = $('#update-banner');
  if (!banner) return;

  const version = announcement.version || '';

  const words = {
    'update.installing': () => t('announce.installing',
      'A new version ({0}) is being installed. You can carry on working; ' +
      'the application will restart shortly.'),
    'update.restarting': () => t('announce.restarting',
      'The application is restarting into version {0}. This page will reload ' +
      'by itself in a moment.'),
    'update.pending': () => t('announce.pending',
      'Version {0} has been installed and takes effect the next time the ' +
      'application is started. Nothing changes until then.'),
    'update.cancelled': () => t('announce.cancelled',
      'The update was not installed and nothing has changed. The application ' +
      'keeps running as before.'),
  }[announcement.kind];

  if (!words) {
    banner.hidden = true;

    return;
  }

  banner.textContent = fillIn(words(), [version]);
  banner.hidden = false;

  // The two that are over: an update that was abandoned, and one that will not
  // happen until somebody restarts the application by hand. Both are worth
  // saying once and neither is worth a permanent stripe across the screen.
  if (announcement.kind === 'update.cancelled' || announcement.kind === 'update.pending') {
    setTimeout(() => {
      if (announced !== announcement.kind) return;

      banner.hidden = true;
      stopRedrawing('announcement');
      announced = null;
    }, 30000);
  }
}

/**
 * Whether a failed request is the restart everybody was just warned about.
 *
 * During those few seconds every request fails, and each one would otherwise
 * raise its own red toast on top of a banner that already explains it. The
 * banner is the message; the toasts would be noise on top of it.
 */
function duringARestart() {
  return announced === 'update.restarting';
}

/**
 * Where a sentence ends inside a banner's words: its mark, with any closing quote
 * after it, and the space before a capital, a figure or an opening quote. The
 * space stays with the sentence it follows, so a banner's text reads the same to
 * anything that reads it as text.
 */
const SENTENCE_END = /([.!?…][“”"»’)]*)(\s+)(?=[\p{Lu}\p{N}„"“«‚(])/gu;

/**
 * A full stop that ends nothing: after a figure, a single letter or an
 * abbreviation a banner may carry. "am 3. Dezember", "z. B. Drucker" and
 * "nach 8 Std. Servicezeit" are each one sentence, and breaking one wrongly cuts it in
 * two where leaving one together only puts two sentences on a line.
 */
const NOT_A_SENTENCE_END = /(?:^|[\s(„"“])(?:\p{N}+|\p{L}|std|min|nr|ca|bzw|ggf|usw|vgl|inkl|evtl|etc|vs|approx)\.$/iu;

/**
 * breakBannerSentences puts every sentence of a banner on a line of its own, as
 * the maintainer asked on 2026-12-02: running on, a notice of three sentences
 * read as one long one. Text inside the banner's controls is left alone.
 */
function breakBannerSentences(banner) {
  const walker = document.createTreeWalker(banner, NodeFilter.SHOW_TEXT, {
    acceptNode: (node) => (node.parentElement?.closest('button, select, option, code')
      ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
  });
  const texts = [];

  while (walker.nextNode()) texts.push(walker.currentNode);

  for (const text of texts) {
    const cuts = [];

    for (const end of text.data.matchAll(SENTENCE_END)) {
      if (end[1].startsWith('.') && NOT_A_SENTENCE_END.test(text.data.slice(0, end.index + 1))) continue;

      cuts.push(end.index + end[0].length);
    }

    let rest = text;
    let taken = 0;

    for (const cut of cuts) {
      rest = rest.splitText(cut - taken);
      taken = cut;
      rest.before(el('br', { class: 'sentence-break' }));
    }
  }
}

/**
 * wireBannerSentences breaks every banner's sentences now and again whenever
 * anything writes into it, so a banner filled by any of the dozen places that
 * fill one - a translation, a count, the administrator's announcement - is
 * broken without that place having to know.
 */
function wireBannerSentences() {
  const watch = { characterData: true, childList: true, subtree: true };
  const banners = () => document.querySelectorAll('.banner');

  const observer = new MutationObserver((records) => {
    // Not watching while it breaks them: its own line breaks are writes too.
    observer.disconnect();

    const written = new Set();

    for (const record of records) {
      const at = record.target.nodeType === Node.ELEMENT_NODE ? record.target : record.target.parentElement;
      const banner = at?.closest('.banner');

      if (banner) written.add(banner);
    }

    for (const banner of written) breakBannerSentences(banner);
    for (const banner of banners()) observer.observe(banner, watch);
  });

  for (const banner of banners()) {
    breakBannerSentences(banner);
    observer.observe(banner, watch);
  }
}

/**
 * Reports news in a notice that floats over the page for as long as it takes to
 * read: what was saved, what was sent, what failed. A state that goes on being
 * true is a banner instead, in #standing-notices.
 *
 * At the foot of the window, and transparent to the pointer but for its cross
 * and its detail, so a press on a notice reaches what it lies over; app.css says
 * why. It still holds still while it is being read - while the pointer is over
 * it, which followPointerOverNotices works out, or while the keyboard is in it -
 * and goes at once when it is closed. The line along its foot runs down for the
 * time it stays, so how long that is can be seen.
 *
 * The same sentence again while it is still up takes its place rather than
 * being stacked under it: a loop of failures used to fill the corner with one
 * sentence four times, which reads as four different things having gone wrong.
 * Nor is it counted. A "×3" beside the answer to a button pressed three times
 * made a tally out of one piece of news, and the maintainer asked on 2026-12-01
 * that the repeat overwrite the notice instead - its detail with it, so what is
 * shown is what happened last.
 */
function toast(message, kind = 'ok', detail = '') {
  const stack = $('#toast');
  if (!stack) return;

  const twin = [...stack.children].find((other) => other.dataset.message === message
    && other.dataset.kind === kind && !other.classList.contains('leaving'));

  if (twin) {
    twin.renewToast?.(detail);

    return;
  }

  const note = el('div', { class: `toast-note ${kind}`, 'data-message': message, 'data-kind': kind });

  // Errors are announced assertively and successes politely: an error is worth
  // interrupting whatever a screen reader was saying, and "Saved" is not.
  note.setAttribute('role', kind === 'error' ? 'alert' : 'status');

  const body = el('div', { class: 'toast-body' }, el('span', { class: 'toast-text', text: message }));

  // The words of whatever actually failed, under the sentence. Left out
  // altogether they would be gone by the time the person who can use them is
  // asked. Open, as every fold is since the maintainer asked on 2026-12-04, even
  // though they are somebody else's English: the reader folds them away.
  if (detail) body.append(detailDisclosure(detail));

  const dismiss = el('button', {
    class: 'toast-close',
    type: 'button',
    'aria-label': t('action.dismiss', 'Dismiss'),
    onclick: () => leave(),
  }, spriteIcon('icon-close'));

  const timer = el('span', { class: 'toast-timer', 'aria-hidden': 'true' });

  const mark = { error: 'icon-toast-error', info: 'icon-toast-info' }[kind] ?? 'icon-toast-ok';

  note.append(spriteIcon(mark, 'toast-icon'), body, dismiss, timer);
  stack.append(note);

  // Stacked rather than replaced. A single slot meant two failures in a row
  // showed only the second, which is the case where the first one mattered.
  // Bounded, because a loop of failures should not fill the screen.
  while (stack.children.length > TOAST_LIMIT) stack.firstElementChild.remove();

  // Long enough to read what is there. A fixed five seconds is fine for "Saved"
  // and not for a sentence explaining why a directory refused a bind.
  const linger = Math.min(TOAST_MAX_MS, TOAST_MIN_MS + message.length * TOAST_MS_PER_CHAR);

  let remaining = linger;
  let since = 0;
  let pending = null;
  let holds = 0;

  function leave() {
    clearTimeout(pending);
    note.classList.add('leaving');

    // Away at once where nothing moves, and after its way out where it does.
    const motion = !window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    setTimeout(() => note.remove(), motion ? TOAST_LEAVE_MS : 0);
  }

  function run() {
    since = Date.now();
    // Whether its detail is open says nothing about whether anybody is reading
    // it, now that every detail starts open; the pointer and the keyboard on the
    // notice do, and hold it.
    pending = setTimeout(leave, remaining);
  }

  function hold() {
    if (note.classList.contains('leaving')) return;

    holds += 1;
    if (holds > 1) return;

    clearTimeout(pending);
    remaining = Math.max(0, remaining - (Date.now() - since));
    note.classList.add('held');
  }

  function release() {
    holds = Math.max(0, holds - 1);
    if (holds > 0 || note.classList.contains('leaving') || !note.isConnected) return;

    note.classList.remove('held');
    run();
  }

  // The same news again: its detail in place of the last one's, and its full
  // time again.
  note.renewToast = (again) => {
    body.querySelector('details')?.remove();
    if (again) body.append(detailDisclosure(again));

    clearTimeout(pending);
    remaining = linger;

    timer.style.animation = 'none';
    void timer.offsetWidth;
    timer.style.animation = '';
    timer.style.animationDuration = `${linger}ms`;

    if (holds === 0) run();
  };

  note.holdToast = hold;
  note.releaseToast = release;
  note.addEventListener('focusin', hold);
  note.addEventListener('focusout', release);

  timer.style.animationDuration = `${linger}ms`;
  run();
}

/**
 * Holds a notice still while the pointer is over it, worked out from where the
 * pointer is: a notice is transparent to the pointer, so it never hears the
 * pointer arrive or leave - the page under it does. A finger has no hover, and
 * one that only scrolled past would hold a notice nothing then lets go of.
 */
function followPointerOverNotices() {
  let over = new Set();

  const follow = (x, y) => {
    const notes = document.querySelectorAll('#toast .toast-note');
    if (!notes.length && !over.size) return;

    const now = new Set([...notes].filter((note) => {
      const box = note.getBoundingClientRect();

      return x >= box.left && x <= box.right && y >= box.top && y <= box.bottom;
    }));

    for (const note of now) if (!over.has(note)) note.holdToast?.();
    for (const note of over) if (!now.has(note)) note.releaseToast?.();

    over = now;
  };

  document.addEventListener('pointermove', (event) => {
    if (event.pointerType !== 'touch') follow(event.clientX, event.clientY);
  }, { passive: true });

  // Out of the window altogether, which no pointermove reports.
  document.documentElement.addEventListener('pointerleave', () => follow(-1, -1));
}

/** A drawing from the sprite in the document, for script that builds a control. */
function spriteIcon(id, className = '') {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');

  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('focusable', 'false');

  if (className) svg.setAttribute('class', className);

  const use = document.createElementNS(ns, 'use');
  use.setAttribute('href', `#${id}`);
  svg.append(use);

  return svg;
}

/**
 * Reports a failed request in the corner: the sentence, and folded away under it
 * what could not be turned into one.
 *
 * toast takes that as its third argument, and most callers left it out - so an
 * internal failure, whose sentence says the technical details are underneath,
 * arrived with nothing underneath and without the reference that finds its log
 * line. One function builds both halves, so a caller cannot pass the first and
 * forget the second. lead names what failed, in front of the refusal's own
 * sentence.
 */
function toastFailure(err, lead = '') {
  sayFailure(lead ? `${lead}: ${err.message}` : err.message, err);
}

/** Says of a failed request what its caller made of it, and keeps it at the bell where it broke. */
function sayFailure(message, err) {
  const detail = refusalDetail(err.refusal);

  toast(message, 'error', detail);
  if (broke(err)) keepFailure(message, detail);
}

/** Whether a request broke rather than being refused: the server failed over it, could not be reached, or did not answer in time. */
const broke = (err) => err.status >= 500 || Boolean(err.unreachable || err.tooSlow);

/** How many notices may be on screen, and how long each one stays. */
const TOAST_LIMIT = 4;
const TOAST_MIN_MS = 4000;
const TOAST_MAX_MS = 20000;
const TOAST_MS_PER_CHAR = 60;

/** How long a notice takes to leave. */
const TOAST_LEAVE_MS = 200;

/**
 * The placeholders an administrator may put in the texts they configure.
 *
 * The banner, the footer and the legal notice are written once and then read for
 * years, and the things that date them are exactly the things nobody remembers to
 * come back and change: a copyright year, a version number, the instance's own
 * name after somebody renames it. So those are written as a placeholder and
 * worked out when the page is drawn.
 *
 * Deliberately few. Every one of these is a thing somebody would otherwise type
 * as a literal and be wrong about later; anything else belongs in the text
 * itself.
 */
function placeholderValues() {
  const now = new Date();

  return {
    year: String(now.getFullYear()),
    date: fmtDate(todayISO()),
    time: new Intl.DateTimeFormat(activeLocale(), {
      hour: '2-digit', minute: '2-digit',
    }).format(now),
    version: lastBranding.version ?? '',
    instance: named(lastBranding.title),
  };
}

/**
 * Writes a configured text into an element: placeholders filled in, links made
 * into links, and everything else left as the words somebody typed.
 *
 * Not a rich text editor, and not HTML. The three texts this renders are shown on
 * the sign-in screen, before anybody has authenticated - so whatever an
 * administrator writes here is rendered for every visitor, including the next
 * administrator. Accepting HTML would mean accepting a script tag from anyone
 * holding settings:manage, and sanitising HTML correctly is a problem that is
 * never finished.
 *
 * What is actually wanted is a date that stays current and the occasional link.
 * Both fit in a grammar small enough to read in one line: [words](address). It is
 * built as DOM nodes rather than markup, so there is no parser to be wrong and
 * nothing is ever assigned as innerHTML.
 */
function renderConfiguredText(target, text) {
  if (!target) return;

  target.replaceChildren();

  const filled = fillPlaceholders(text ?? '');

  if (!filled) {
    target.hidden = true;

    return;
  }

  target.hidden = false;

  // [label](url), and everything between the matches as plain text.
  const pattern = /\[([^\]]+)\]\(([^)\s]+)\)/g;
  let at = 0;

  for (const match of filled.matchAll(pattern)) {
    if (match.index > at) {
      target.append(document.createTextNode(filled.slice(at, match.index)));
    }

    target.append(configuredLink(match[1], match[2]));
    at = match.index + match[0].length;
  }

  if (at < filled.length) target.append(document.createTextNode(filled.slice(at)));
}

/** Replaces {year} and its companions with what they mean right now. */
function fillPlaceholders(text) {
  const values = placeholderValues();

  return String(text).replace(/\{(\w+)\}/g, (whole, name) => (
    Object.hasOwn(values, name) ? values[name] : whole
  ));
}

/**
 * One link, or the words on their own where the address is not one this should
 * follow.
 *
 * Three schemes and no others. javascript: is the obvious one to refuse and data:
 * is the one that gets forgotten - both would turn a line of configured text into
 * something that runs.
 */
function configuredLink(label, url) {
  let parsed;

  try {
    parsed = new URL(url, window.location.origin);
  } catch {
    return document.createTextNode(label);
  }

  if (!['http:', 'https:', 'mailto:'].includes(parsed.protocol)) {
    return document.createTextNode(label);
  }

  return el('a', {
    href: parsed.href,
    text: label,
    // Somebody else's page opened from ours has no business reaching back into
    // it, and an administrator's link is still somebody else's page.
    rel: 'noreferrer noopener',
    target: '_blank',
  });
}

/**
 * The attributes whose presence is the whole of their meaning.
 *
 * setAttribute('disabled', false) disables the control: the value is never read,
 * only whether the attribute is there at all. Every right on the roles screen was
 * rendered with disabled="false" and could not be ticked - so no role could be
 * given a permission through the interface, which is a feature that had simply
 * stopped working.
 */
const BOOLEAN_ATTRIBUTES = new Set([
  'disabled', 'readonly', 'required', 'hidden', 'multiple', 'selected',
  'autofocus', 'open', 'novalidate',
]);

/** Builds an element; text is assigned via textContent, never innerHTML. */
function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key === 'class') node.className = value;
    else if (key === 'text') node.textContent = value;
    else if (key === 'checked') node.checked = value;
    else if (key.startsWith('on')) node.addEventListener(key.slice(2), value);
    // Present or absent, never "false". aria-* is deliberately not in that set:
    // there the string is read, and aria-current="false" means something.
    else if (BOOLEAN_ATTRIBUTES.has(key)) { if (value) node.setAttribute(key, ''); }
    else if (value !== null && value !== undefined) node.setAttribute(key, value);
  }
  for (const child of children) {
    if (child !== null && child !== undefined) node.append(child);
  }
  return node;
}

/**
 * Puts lines into a list, the `first` of them until the rest is asked for, which then stays for as
 * long as the `card` they stand on keeps it; a single one more is there at once, because the way to
 * it would take its place. Answers the list with what stands under it: the way to the rest, or what
 * is `said` once every line is there. Whoever asks goes on at the first line that brought.
 */
function firstOf(card, list, lines, first, said = '') {
  const rest = lines.slice(first);
  const more = el('button', {
    type: 'button',
    class: 'link',
    'data-rest': '',
    text: fillIn(t('action.showMore', 'Show {0} more'), [fmtCount(rest.length)]),
    onclick: () => {
      card.dataset.whole = '';
      list.append(...rest);
      more.replaceWith(said);
      (rest[0].matches('a, button') ? rest[0] : $('a, button', rest[0])).focus();
    },
  });

  list.append(...lines.slice(0, first));
  if (rest.length > 1 && !('whole' in card.dataset)) return [list, more];

  list.append(...rest);

  return [list, said];
}

/**
 * Gives the focus back to a button that is turned off while its request runs.
 *
 * A focused button that becomes disabled loses the focus to the page, so
 * somebody who pressed it from the keyboard was afterwards nowhere, and the next
 * Tab began again at the top. Asked before the button is turned off; what it
 * returns is called once the button is back, and leaves the focus alone if it
 * has gone somewhere on purpose in the meantime.
 */
function holdFocus(button) {
  const had = document.activeElement === button;

  return () => {
    if (had && (!document.activeElement || document.activeElement === document.body)) {
      button.focus();
    }
  };
}

/**
 * Turns a button off while what it started is under way, gives it back its focus as
 * holdFocus says, and answers what came of it.
 */
async function turnOffWhile(button, run) {
  const giveBack = holdFocus(button);
  button.disabled = true;

  try {
    return await run();
  } finally {
    button.disabled = false;
    giveBack();
  }
}

/**
 * What a ticket's state is called, in the reader's language.
 *
 * The states that ship are named by identifiers - pending-reminder - which the
 * dictionaries translate and SHIPPED_STATE_TITLES gives the English of; a state
 * an installation adds is shown as it was typed, which is the only sensible
 * answer for a word this application has never seen.
 */
function statusName(status) {
  return t(`status.${status}`, SHIPPED_STATE_TITLES[status] ?? status);
}

/**
 * What a kind of record is called, in the reader's language - the word a
 * refusal names when what it looked for is not there. The server's own word is
 * the English, so a language without the entry still says something true.
 */
function entityName(entity) {
  return t(`entity.${entity}`, entity);
}

/** The colour of a state whose icon has none, by its type: an installation names its own states, and a colour chosen for a name would know none of them. */
const STATE_TONES = {
  new: 'green',
  open: 'blue',
  'pending-reminder': 'violet',
  'pending-auto': 'violet',
  closed: 'grey',
  removed: 'red',
  merged: 'grey',
};

/** A ticket's state as a badge: its icon, and its name in the reader's language, in the icon's colour. The portal is told no type. */
function statusBadge({ name, type, icon }) {
  return el('span', { class: 'status', 'data-tone': icon?.tone ?? STATE_TONES[type] ?? 'grey' }, iconOf(icon), statusName(name));
}

/**
 * Keeps a stylesheet property equal to the height of something that other parts
 * of the page make room for.
 *
 * Four things are: the sticky bar, which the stylesheet reserves scroll-padding-top
 * for so that anything scrolled to the top of the window lands below it rather
 * than behind it - a click, a keyboard focus, an in-page anchor, scrollIntoView -
 * the head of an open record, which stays under the bar and is reserved for with
 * it, what stands beside a record, which stays only from its last line on where it
 * is higher than the window, and the footer, which the sign-in screen stops short of
 * while the footer is raised above it. The first reservation was a number somebody
 * measured once.
 *
 * All of them are wrapping rows. Their height depends on the width of the window and on
 * everything in them, so a narrow window turns one row into three, and the
 * reservation silently stops covering it. What that looks like is a tab that does
 * not open: the click lands on the bar sitting over it.
 *
 * So it is measured, and re-measured whenever the element changes shape.
 */
function trackHeight(element, property) {
  if (!element) return;

  const apply = () => {
    const height = Math.ceil(element.getBoundingClientRect().height);
    if (height > 0) document.documentElement.style.setProperty(property, `${height}px`);
  };

  apply();

  // Everything that changes it: the window's width, a logo arriving, a tab
  // appearing when rights change, a language whose words are longer, a footer
  // text configured in the settings.
  if (typeof ResizeObserver === 'function') {
    new ResizeObserver(apply).observe(element);

    return;
  }

  window.addEventListener('resize', apply);
}

/**
 * One of the configured texts, in the language the reader is being served.
 *
 * The rule is the one that governs everything else about language here: what the
 * switcher says, and the browser's own setting when nobody has switched. A
 * language with nothing written for it falls back to the base text rather than to
 * nothing - an installation that works in one language wrote that one, and a
 * German reader is better served by a German company's German banner than by a
 * blank strip.
 */
function brandingIn(branding, field) {
  const written = branding.translations?.[activeLanguage()]?.[field];

  return written || branding[field] || '';
}

/** What a language is called, in its own words. */
function languageName(language) {
  return LANGUAGES[language] ?? language;
}

/**
 * Choosing which part of the logo the bar draws.
 *
 * A logo is uploaded once and drawn in one place, the left of the bar, and the
 * part worth showing there is not always the whole: a wordmark with a symbol at
 * one end can read better as the symbol alone. Nobody can guess which part, so
 * it is chosen here. It is filed under the banner's name, because the bar draws
 * the copy the sign-in card used to draw.
 *
 * The selection is free: any part, in any shape, from any corner. It opens on
 * the shape of the copy the bar draws, because that is the one selection nothing
 * has to be done to, but nothing holds it there.
 *
 * A chosen part that is not that shape is fitted into the place rather than
 * stretched to fill it - scaled until it fits and left at its own proportions,
 * which is what the bar does with it. So the preview shows it fitted too, and
 * what is on this screen is what will be on the bar.
 */
const CROP_SHAPES = {
  banner: { width: 656, height: 192, label: () => t('admin.logoInHeader', 'In the header') },
  picture: { width: 1, height: 1, label: () => t('picture.title', 'Profile picture') },
};

/** What has been chosen, per place, while the form is open. */
let logoCrops = {};

/** Which place the chooser is currently open for. */
let croppingFor = '';

/** The selection, in fractions of the image, while it is being dragged. */
let cropBox = { x: 0, y: 0, w: 1, h: 1 };

/**
 * The smallest selection either side may be dragged to.
 *
 * Not a matter of taste: a selection dragged to nothing is one that cannot be
 * seen, cannot be grabbed again, and would be scaled up into a place from almost
 * no pixels at all.
 */
const MIN_CROP = 0.02;

/**
 * Places an opening's first selection once the chooser's image can be measured -
 * at once where it already can - and leaves its load nothing else to do.
 *
 * Both choosers draw into the one image, and a data URI can be complete the
 * moment it is set. An opening that placed its selection at once used to leave
 * the handler an earlier opening had set, and the load that still followed ran
 * that opening's selection over this one's: the picture's part chosen before was
 * gone as its chooser opened, and the logo's chooser opened on the picture's
 * square.
 */
function whenCropImageIsReady(image, begin) {
  image.onload = null;

  if (image.complete && image.naturalWidth) begin();
  else image.onload = begin;
}

function openCropChooser(use) {
  const overlay = $('#crop-overlay');
  const image = $('#crop-image');
  if (!overlay || !image || !pendingLogo) return;

  croppingFor = use;
  image.src = pendingLogo;

  // The logo's words, which a picture chosen before may have left.
  swapTheLabel($('#crop-title'), 'crop.title', 'Which part of the logo?');
  swapTheLabel($('#crop-whole'), 'crop.whole', 'Use the whole logo');
  $('#crop-text').textContent = fillIn(
    t('crop.text', 'Drag to choose the part of the logo used here: {0}.'),
    [CROP_SHAPES[use]?.label() ?? use]);

  // Shown first, and measured after.
  //
  // A hidden element has no size, so a selection drawn before this line came out
  // as the two pixels of its own border - present, correct in every way a test
  // could ask about, and impossible to aim at.
  overlay.hidden = false;

  // Whatever was chosen before, or - with nothing chosen yet - the largest box
  // of this place's shape that fits, which for a wide header is the whole logo
  // and for a tab is a square of it. A starting point rather than a rule: it is
  // the one selection that needs no fitting, and every corner drags away from it.
  whenCropImageIsReady(image, () => {
    cropBox = logoCrops[use] ?? largestBoxOfShape(use, image);
    drawCropBox();
  });

  // Again on the next frame: the image may be decoded already while the overlay
  // it was just put into has not been laid out yet, and the first measurement
  // would then be of a box with no width.
  requestAnimationFrame(() => {
    if (croppingFor === use && image.naturalWidth) drawCropBox();
  });
}

/**
 * Opens the same chooser for the picture an account is shown by: its part is
 * chosen as a logo's is, starting from the part chosen before where there is
 * one, and otherwise from the largest square, which is what the round on the bar
 * shows of it.
 */
function openPictureChooser(chosen = null) {
  const overlay = $('#crop-overlay');
  const image = $('#crop-image');
  if (!overlay || !image || !pendingPicture) return;

  croppingFor = 'picture';
  image.src = pendingPicture.image;

  swapTheLabel($('#crop-title'), 'crop.pictureTitle', 'Which part of the picture?');
  swapTheLabel($('#crop-whole'), 'crop.pictureWhole', 'Use the whole picture');
  $('#crop-text').textContent = t('crop.pictureText', 'Drag to choose the part of the picture that shows you.');

  overlay.hidden = false;

  whenCropImageIsReady(image, () => {
    cropBox = chosen ?? largestBoxOfShape('picture', image);
    drawCropBox();
  });

  requestAnimationFrame(() => {
    if (croppingFor === 'picture' && image.naturalWidth) drawCropBox();
  });
}

/**
 * The largest box of the wanted shape that fits inside the image, centred.
 *
 * The starting point when nothing has been chosen, and what "the whole logo"
 * means for a place whose shape the logo does not have: a square tab cannot show
 * a two-to-one wordmark whole, so the honest answer is as much of it as a square
 * can hold.
 */
function largestBoxOfShape(use, image) {
  const shape = CROP_SHAPES[use];

  if (!shape || !image.naturalWidth || !image.naturalHeight) {
    return { x: 0, y: 0, w: 1, h: 1 };
  }

  const wanted = shape.width / shape.height;
  const actual = image.naturalWidth / image.naturalHeight;

  if (actual > wanted) {
    const w = wanted / actual;

    return { x: (1 - w) / 2, y: 0, w, h: 1 };
  }

  const h = actual / wanted;

  return { x: 0, y: (1 - h) / 2, w: 1, h };
}

/** Puts the selection on screen, where the image actually is. */
function drawCropBox() {
  const image = $('#crop-image');
  const box = $('#crop-box');
  if (!image || !box) return;

  // Measured against the drawn image rather than its element: object-fit leaves
  // bands at the sides or the top, and a selection placed against the element
  // would be off by exactly those bands.
  const area = drawnImageArea(image);

  box.style.left = `${area.left + cropBox.x * area.width}px`;
  box.style.top = `${area.top + cropBox.y * area.height}px`;
  box.style.width = `${cropBox.w * area.width}px`;
  box.style.height = `${cropBox.h * area.height}px`;
}

/** Where inside its element the image is actually drawn. */
function drawnImageArea(image) {
  const width = image.clientWidth;
  const height = image.clientHeight;

  if (!image.naturalWidth || !image.naturalHeight) {
    return { left: 0, top: 0, width, height };
  }

  const scale = Math.min(width / image.naturalWidth, height / image.naturalHeight);
  const drawnWidth = image.naturalWidth * scale;
  const drawnHeight = image.naturalHeight * scale;

  return {
    left: image.offsetLeft + (width - drawnWidth) / 2,
    top: image.offsetTop + (height - drawnHeight) / 2,
    width: drawnWidth,
    height: drawnHeight,
  };
}

function wireCropChooser() {
  const overlay = $('#crop-overlay');
  const stage = $('#crop-stage');
  const box = $('#crop-box');
  const handles = $$('.crop-handle');
  if (!overlay || !stage || !box || !handles.length) return;

  // The logo's previews. The picture's is wired with its card, because it asks
  // the server for what another part is chosen from before the chooser opens.
  for (const button of $$('.crop-use-button[data-crop]')) {
    button.addEventListener('click', () => openCropChooser(button.dataset.crop));
  }

  const close = () => {
    // A picture not kept is forgotten; keepPicture has taken it if it was.
    if (croppingFor === 'picture') pendingPicture = null;

    overlay.hidden = true;
    croppingFor = '';
  };

  $('#crop-cancel').addEventListener('click', close);

  $('#crop-whole').addEventListener('click', () => {
    if (croppingFor === 'picture') {
      keepPicture(null);
      close();

      return;
    }

    // The whole logo for this place, which for a square tab means as much of it
    // as a square can hold rather than a squashed wordmark.
    delete logoCrops[croppingFor];
    setLogoPreview(pendingLogo);
    close();
  });

  $('#crop-apply').addEventListener('click', () => {
    if (croppingFor === 'picture') {
      keepPicture({ ...cropBox });
      close();

      return;
    }

    logoCrops[croppingFor] = { ...cropBox };
    setLogoPreview(pendingLogo);
    close();
  });

  // Dragging the box moves it; dragging a corner resizes it from that corner.
  // Both stay inside the image, and neither constrains the shape.
  let mode = '';
  let corner = '';
  let from = { x: 0, y: 0 };
  let start = cropBox;

  const grab = (kind) => (e) => {
    mode = kind;
    corner = e.currentTarget.dataset.corner ?? '';
    from = { x: e.clientX, y: e.clientY };
    start = { ...cropBox };

    e.preventDefault();
    e.stopPropagation();
    stage.setPointerCapture(e.pointerId);
  };

  box.addEventListener('pointerdown', grab('move'));

  for (const grip of handles) {
    grip.addEventListener('pointerdown', grab('resize'));
  }

  stage.addEventListener('pointermove', (e) => {
    if (!mode) return;

    const area = drawnImageArea($('#crop-image'));
    if (!area.width || !area.height) return;

    const dx = (e.clientX - from.x) / area.width;
    const dy = (e.clientY - from.y) / area.height;

    cropBox = mode === 'move'
      ? moveCropBox(start, dx, dy)
      : resizeCropBox(start, dx, dy, corner);

    drawCropBox();
  });

  for (const ending of ['pointerup', 'pointercancel']) {
    stage.addEventListener(ending, () => { mode = ''; });
  }

  // The stage is a share of the window, so the selection has to be redrawn when
  // that changes - otherwise it keeps the pixels it had and points at the wrong
  // part of the logo.
  window.addEventListener('resize', () => {
    if (croppingFor) drawCropBox();
  });
}

/** Moves the selection, keeping it inside the image. */
function moveCropBox(start, dx, dy) {
  return {
    ...start,
    x: Math.min(Math.max(start.x + dx, 0), 1 - start.w),
    y: Math.min(Math.max(start.y + dy, 0), 1 - start.h),
  };
}

/**
 * Resizes the selection from one of its corners, freely.
 *
 * The corner being dragged follows the pointer on both axes and the opposite one
 * stays where it is, so any part of the logo can be enclosed in any shape. The
 * two axes are worked out separately - a corner is two edges, and holding one of
 * them back because the other ran into the image's edge would make the drag stick
 * for reasons nothing on the screen explains.
 */
function resizeCropBox(start, dx, dy, corner) {
  const right = start.x + start.w;
  const bottom = start.y + start.h;

  // Held between the image's edge and the smallest selection worth having, which
  // is what keeps a corner dragged past its opposite from turning the selection
  // inside out.
  const [x, w] = corner.includes('w')
    ? (() => {
      const moved = Math.min(Math.max(start.x + dx, 0), right - MIN_CROP);

      return [moved, right - moved];
    })()
    : [start.x, Math.min(Math.max(start.w + dx, MIN_CROP), 1 - start.x)];

  const [y, h] = corner.includes('n')
    ? (() => {
      const moved = Math.min(Math.max(start.y + dy, 0), bottom - MIN_CROP);

      return [moved, bottom - moved];
    })()
    : [start.y, Math.min(Math.max(start.h + dy, MIN_CROP), 1 - start.y)];

  return { x, y, w, h };
}

/** The languages the appearance texts can be written in: every one there is. */
const BRANDING_LANGUAGES = Object.keys(LANGUAGES);

/**
 * Offers the appearance texts in each of those languages, each by what it calls
 * itself - so a language whose dictionary arrives is a language its texts can be
 * written in, with nothing in the markup to add.
 */
function offerBrandingLanguages() {
  $('#branding-language')?.replaceChildren(...BRANDING_LANGUAGES.map((language) =>
    el('option', { value: language, text: languageName(language) })));
}

/** The texts that translate, per language, while the form is open. */
let brandingDraft = {};

/**
 * The texts as they were before any translation existed.
 *
 * They stay the base: what a reader gets when their language has nothing written
 * for it, and what the server puts in the document before anybody has chosen a
 * language. An installation working in one language fills these in and never
 * opens the switcher.
 */
let brandingBase = {};

/** The fields the language switcher swaps. */
const BRANDING_TEXT_FIELDS = ['title', 'tabTitle', 'banner', 'footerText', 'legalNotice'];

/**
 * Puts one language's texts into the form, keeping whatever was typed in the one
 * being left.
 */
function showBrandingLanguage(language) {
  // What is in the boxes belongs to the language it was typed in, and has to be
  // taken back into the draft before another language's words replace it.
  rememberBrandingDraft();
  fillBrandingBoxes(language);
}

/**
 * Puts one language's words into the boxes, without taking anything back first.
 *
 * Split out of showBrandingLanguage for the one caller that must not take
 * anything back: restoring a draft after a reload has just put the whole set of
 * languages into place, and the boxes at that moment hold the server's copy.
 * Capturing them would file the server's words under whichever language was
 * about to be shown and lose what had actually been written - which is what it
 * did, silently, in the half of this that was not being looked at.
 */
function fillBrandingBoxes(language) {
  const form = $('#form-branding');
  const picker = $('#branding-language');
  if (!form || !picker) return;

  const chosen = BRANDING_LANGUAGES.includes(language) ? language : BRANDING_LANGUAGES[0];

  picker.value = chosen;
  brandingLanguage = chosen;

  for (const field of BRANDING_TEXT_FIELDS) {
    // The base where this language has nothing of its own, so somebody adding a
    // translation starts from what is already on the screen rather than from an
    // empty box.
    form.elements[field].value = brandingDraft[chosen]?.[field] || brandingBase[field] || '';
  }
}

/** Which language the form is currently showing. */
let brandingLanguage = 'en';

/**
 * What a reader gets in a language nothing has been written for.
 *
 * The first language's box is the base itself, so it is read from there while
 * the form is open and from what was loaded before anybody typed.
 */
function brandingFallback(field) {
  return brandingDraft[BRANDING_LANGUAGES[0]]?.[field] || brandingBase[field] || '';
}

/** Takes what is in the form back into the draft for the language it belongs to. */
function rememberBrandingDraft() {
  const form = $('#form-branding');
  if (!form || !brandingDraft[brandingLanguage]) return;

  for (const field of BRANDING_TEXT_FIELDS) {
    const typed = form.elements[field].value;

    // The first language is the base, so whatever is in the form is it.
    if (brandingLanguage === BRANDING_LANGUAGES[0]) {
      brandingDraft[brandingLanguage][field] = typed;

      continue;
    }

    // Any other language holds a translation, and one that says exactly what
    // the base says is not a translation - it is the base, copied.
    //
    // Storing it froze the language. The form fills each language with the base
    // so that somebody switching to German sees what a German reader currently
    // gets; saving then wrote that back as German's own answer, and renaming the
    // installation afterwards reached every language except the ones that had
    // been looked at. Leaving a field as it was found has to mean what it looks
    // like it means: nothing written here, so the default applies - the same
    // rule the logo follows.
    brandingDraft[brandingLanguage][field] = typed === brandingFallback(field) ? '' : typed;
  }
}

/**
 * A date in the reader's own language.
 *
 * Was hard-coded to d.m.Y, which is right in German and wrong everywhere else -
 * an English reader saw 03.08.2026 and had to work out which number was the
 * month. Intl knows every locale's order, and the date is built in UTC so a zone
 * behind the line cannot shift it to the previous day: the string is a calendar
 * day, not a moment.
 */
function fmtDate(iso) {
  if (!iso) return '–';

  const [y, m, d] = iso.split('-').map(Number);
  const at = new Date(Date.UTC(y, m - 1, d));

  if (Number.isNaN(at.getTime())) return iso;

  return new Intl.DateTimeFormat(activeLocale(), {
    day: '2-digit', month: '2-digit', year: 'numeric', timeZone: 'UTC',
  }).format(at);
}

/**
 * A moment - a day and a time of day - in the reader's own convention.
 *
 * Deliberately not fmtDate, and the difference is not cosmetic. That one renders a
 * calendar day and pins the zone to UTC, because a stored day carries no zone and
 * must not be shifted by one. These are instants, and the question they answer
 * - when was this credential last used - only means anything in the zone the
 * reader lives in.
 *
 * fmtDate cannot be reused for them in any case: it splits an ISO string on its
 * hyphens, so a timestamp makes its third field NaN and the raw wire format
 * reaches the screen.
 *
 * Minutes and no finer. A token's last use is read to work out whether somebody
 * else has it, and seconds add nothing to that while making the column wider than
 * the answer. The zone is named where `zoned` asks for it, beside what is counted
 * in another one.
 */
function fmtMoment(iso, zoned = false) {
  if (!iso) return '–';

  const at = new Date(iso);

  if (Number.isNaN(at.getTime())) return iso;

  return new Intl.DateTimeFormat(activeLocale(), {
    day: '2-digit', month: '2-digit', year: 'numeric',
    hour: '2-digit', minute: '2-digit',
    // The account's own zone, falling back to the browser's before sign-in and on
    // an installation that never chose one.
    timeZone: me.user?.effectiveTimezone || undefined,
    timeZoneName: zoned ? 'short' : undefined,
  }).format(at);
}

/**
 * A figure with two decimal places, written the way the reader writes one.
 *
 * toFixed always produces a dot, so every hour figure on screen read 5.00 h to a
 * German reader looking at a screen that was otherwise entirely German - beside
 * date fields that did use the right convention, which is what made it look like
 * a rendering fault rather than a decision.
 *
 * Display only. Nothing here goes back to the server or into a form field: a
 * comma would be a different number to JSON, and the one place a comma is read
 * *in* is the spreadsheet importer, which handles both conventions on the way
 * through.
 */
function fmtNumber(n) {
  if (typeof n !== 'number' || !Number.isFinite(n)) return String(n ?? '');

  return new Intl.NumberFormat(activeLocale(), {
    minimumFractionDigits: 2, maximumFractionDigits: 2,
  }).format(n);
}

/**
 * A share between none and all, written the way the reader writes a number and
 * in full.
 *
 * Not fmtNumber: two fixed places turn a limit of 0.125 into 0,13, which is a
 * setting nobody made. Fifteen significant digits are what a decimal typed into
 * a configuration file survives as a double, so 0.1 comes back as 0,1 rather
 * than as the binary fraction under it. Display only, like fmtNumber.
 */
function fmtShare(n) {
  if (typeof n !== 'number' || !Number.isFinite(n)) return String(n ?? '');

  return new Intl.NumberFormat(activeLocale(), { maximumSignificantDigits: 15 }).format(n);
}

/**
 * A number of hours, with the unit the reader uses for one.
 *
 * The unit was a literal "h" appended here, which is a word - a short one that
 * happens to be the same in English and German, which is exactly why it survived
 * every pass over the translations. It is looked up like anything else now, so a
 * language that abbreviates hours differently has somewhere to say so.
 */
const fmtHours = (n) => `${fmtNumber(n)} ${t('unit.hours', 'h')}`;

/**
 * Replaces a tbody with rows, or a single "empty" row when there are none.
 *
 * A table that pages in the browser keeps every row it is given and shows a
 * page of them; see pagerOf.
 */
function fillTable(tbody, rows, columnCount, emptyText) {
  // Before the rows go in, while they can still be read for delete buttons.
  const picking = prepareSelection(tbody, rows);

  const kept = rowMenuToKeep(tbody);
  foldRowActions(rows);

  const table = tbody.closest('table');
  const pager = table ? pagerOf(table) : null;

  if (table) sizeColumnsToTheirValues(table, rows);

  if (pager && !pager.server) {
    pager.rows = rows;
    pager.texts = rows.map(searchTextOf);
    pager.columnCount = columnCount + (picking ? 1 : 0);
    pager.emptyText = emptyText;
    showPage(table, pager);
    reopenRowMenu(tbody, kept);

    return;
  }

  layLines(tbody, rows, { columns: columnCount + (picking ? 1 : 0), nothing: emptyText });
  reopenRowMenu(tbody, kept);

  // Only now, with the new rows in the document. The bar reads how many checkboxes
  // are ticked out of the table, so refreshing it before this line counted the rows
  // of the previous render: delete two of three, and the bar stayed up saying
  // "3 selected" over a table where nothing was ticked at all.
  if (picking) refreshBulkBar(table);
}

/**
 * A row's cells, one under each heading: what the table says there, by the name the
 * heading carries - the word the server sorts it by, or its data-column - so that the
 * cells follow the headings, whichever there are. Each cell says which it is, for a table
 * read down on a telephone.
 */
function cellsUnder(headings, cells, ...said) {
  return headings.map((heading) => {
    const column = heading.dataset.sort ?? heading.dataset.column;
    const cell = cells[column](...said);

    cell.dataset.column = column;
    cell.dataset.label = heading.textContent.trim();
    cell.hidden = heading.hidden;

    return cell;
  });
}

/**
 * Opens a row's record where it was pressed beside its link, unless words are being marked there to
 * be copied, or the press was for the row's tick box or for its menu and landed beside either.
 */
function openFromTheRow(e, open) {
  if (e.target.closest('a, button, .pick, .row-menu') || String(window.getSelection())) return;

  open();
}

/**
 * The length up to which a value is short - a date, a figure, a status, a yes -
 * and the most a column of text claims: a readable line for a cell, which keeps a
 * column of descriptions from taking the whole card. An icon before a value takes
 * the room of so many characters more.
 */
const SHORT_VALUE = 14;
const TEXT_MEASURE = 32;
const ICON_MEASURE = 3;

/**
 * sizeColumnsToTheirValues works out the room each column of a table asks for, as
 * the maintainer asked on 2026-12-02: a column of short values keeps each on one
 * line, and a column whose longest value wraps claims that value's length, up to
 * a readable measure - which is also where a single word starts to wrap. Every
 * row is read rather than the page on screen, so a column keeps its width from
 * page to page. Whether the claims are made is fitOrClaim's to say.
 */
function sizeColumnsToTheirValues(table, rows) {
  const columns = table.tHead?.rows[0]?.cells.length ?? 0;
  if (!columns) return;

  const whole = rows.filter((row) => row.cells.length === columns);
  const longest = Array.from({ length: columns }, () => ({ value: '', room: 0 }));

  for (const row of whole) {
    [...row.cells].forEach((cell, i) => {
      if (cell.matches('.actions, .pick') || (cell.querySelector('input, select, textarea, button') && !opensItsRecord(cell))) return;

      const lines = linesOf(cell);
      const value = lines.reduce((widest, line) => (line.length > widest.length ? line : widest));
      const room = value.length + (cell.querySelector('.sign') ? ICON_MEASURE : 0);

      if (room > longest[i].room) longest[i] = { value, room };
      cell.classList.toggle('long-word', lines.some((line) => line.split(/\s+/).some((word) => word.length > TEXT_MEASURE)));
    });
  }

  // On the cells rather than the heading, whose letters are smaller: a ch is the
  // width of a character in the face it is measured in.
  for (const row of whole) {
    [...row.cells].forEach((cell, i) => {
      const { value, room } = longest[i];
      const text = value.length > SHORT_VALUE && /\s/.test(value) || room > TEXT_MEASURE;

      cell.classList.toggle('claims', text);
      if (text) cell.style.setProperty('--claim', `${Math.min(room, TEXT_MEASURE)}ch`);
      cell.classList.toggle('short', value.length > 0 && value.length <= SHORT_VALUE);
    });
  }

  watchTableWidth(table);
  requestAnimationFrame(() => fitOrClaim(table));
}

/** What a cell says, line by line: its value, and the line that stands under it where there is one. */
function linesOf(cell) {
  const said = cell.textContent.trim();
  const under = cell.querySelector(':scope > .under')?.textContent.trim() ?? '';

  return under ? [said.slice(0, -under.length).trim(), under] : [said];
}

/**
 * opensItsRecord says whether a cell is a title or a number pressed to open what
 * it names. Its words are the cell's value and the button only the way in, so it
 * is measured as text: left out with the cells of controls, a knowledge base
 * article's title stood a word to a line on a telephone.
 */
function opensItsRecord(cell) {
  return cell.childElementCount === 1 && cell.firstElementChild.matches('button.link:not([data-action])');
}

/**
 * fitOrClaim lets a table that has to scroll anyway give its columns of text the
 * room their words ask for, and leaves one that fits its card by folding its text
 * folding, as decided on 2026-10-17 for tables of ordinary data. A table wider
 * than its window stands every column at its narrowest, its longest word: the
 * check of a file of roles stood each description in a hundred pixels beside
 * twenty columns of yes and no. Its pinned actions stand on a ground of their
 * own then, because the other columns pass beneath them; how much of the box
 * they and the headings cover is noted for what is gone to from the keyboard,
 * which has to stand clear of them. Asked again whenever the box it scrolls in
 * changes width, which is also when a table on a hidden tab comes into view, and
 * whenever another page of it is shown.
 */
function fitOrClaim(table) {
  const wrap = table.closest('.table-wrap');
  if (!wrap?.clientWidth) return;

  table.classList.remove('claiming');
  table.classList.toggle('claiming', table.scrollWidth > wrap.clientWidth + 1);

  const headings = table.tHead?.rows[0];
  table.style.setProperty('--pinned-top', `${headings?.offsetHeight ?? 0}px`);
  table.style.setProperty('--pinned-end', `${headings?.querySelector('.actions')?.offsetWidth ?? 0}px`);
}

/** The width each table's box was last asked about at, so a change of height alone asks nothing. */
const tableWidths = new WeakMap();

const tableWidthWatch = new ResizeObserver((entries) => {
  for (const entry of entries) {
    const width = Math.round(entry.contentRect.width);
    if (tableWidths.get(entry.target) === width) continue;

    tableWidths.set(entry.target, width);

    const table = entry.target.querySelector('table');
    if (table) fitOrClaim(table);
  }
});

/** Asks fitOrClaim about a table again whenever the box it scrolls in changes width. */
function watchTableWidth(table) {
  const wrap = table.closest('.table-wrap');
  if (wrap) tableWidthWatch.observe(wrap);
}

/**
 * Brings what was gone to from the keyboard clear of the cells its table pins.
 * Chrome leaves what has the focus where it is as long as some of it lies in its
 * box from side to side, and beneath a pinned cell is in the box. Not for a press,
 * which would find that what it is on has moved away under it.
 */
document.addEventListener('focusin', ({ target }) => {
  if (target.closest('.table-wrap') && target.matches(':focus-visible')) target.scrollIntoView({ block: 'nearest', inline: 'nearest' });
});

// ------------------------------------------------------------------ long tables

/**
 * The page sizes a long table offers. The first is also the length from which it
 * offers them: a table of ten rows or fewer is shown whole, because a search box
 * and a row of page buttons over something that fits in a glance are furniture.
 */
const PAGE_SIZES = [10, 25, 50, 100];

/** The page size a table starts on until its reader chooses another. */
const DEFAULT_PAGE_SIZE = 25;

/**
 * The paging of each table that pages, by table.
 *
 * Every table filled through fillTable pages, so a list nobody expected to grow
 * cannot become an endless card - unless it says data-pager="off", because its
 * length is fixed: twelve months are twelve rows whatever happens, and a pager
 * over them would offer to split a year in two. A table whose rows live on the
 * server says data-pager="server": its loader asks pageWindow which part to
 * fetch, draws the answer only while beginLoad says no later load has
 * begun, and reports what matched with pagedOnServer, and its own form does the
 * searching, because only the server can search what it has not sent. Every
 * other table is given all its rows and searches, filters and pages them here.
 */
const pagers = new Map();

/**
 * What reloads a server-paged table, by its id, for a page button or a page
 * size to call. Each loader reads pageWindow itself.
 */
const SERVER_PAGE_LOADERS = {};

function pagerOf(table) {
  if (table.dataset.pager === 'off') return null;

  let pager = pagers.get(table);

  if (!pager) {
    pager = {
      server: table.dataset.pager === 'server',
      rows: [],
      texts: [],
      columnCount: 1,
      emptyText: '',
      query: '',
      choice: '',
      page: 0,
      size: storedPageSize(table),
      total: 0,
      tools: null,
      nav: null,
      sort: null,
    };

    pagers.set(table, pager);
  }

  return pager;
}

/** The page size this reader chose for a table. */
function storedPageSize(table) {
  const size = Number(rememberedHere(`pagesize_${table.id}`));

  return PAGE_SIZES.includes(size) ? size : DEFAULT_PAGE_SIZE;
}

/** Text as a search compares it: lower case, and without accents. */
function folded(text) {
  return text.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();
}

/**
 * What a row is found by: the text of its cells, without its tick box and its
 * buttons. With the buttons, every row of a list would contain "delete", and a
 * search for it would find them all.
 */
function searchTextOf(row) {
  return folded(cellsOf(row)
    .filter((cell) => !cell.classList.contains('actions'))
    .map(shownText)
    .join(' '));
}

/**
 * What a cell shows, which is what a search, a filter and a sort read: a sign
 * shows the words it stands for, and a picker the one value chosen, where its
 * text is every value it offers.
 * Read as its text, the role picker in an administrator's accounts table was
 * every role run together, so the role filter offered that as one choice, a
 * search for a role found every account and sorting by role changed nothing.
 */
function shownText(node) {
  if (!node) return '';
  if (node instanceof HTMLSelectElement) return node.selectedOptions[0]?.textContent ?? '';
  if (node.nodeType !== Node.ELEMENT_NODE) return node.textContent;
  if (node.getAttribute('role') === 'img') return node.getAttribute('aria-label') ?? '';

  return [...node.childNodes].map(shownText).join('');
}

/** A row's own cells, without the tick box the selection puts in front of them. */
function cellsOf(row) {
  return [...(row.cells ?? [])].filter((cell) => !cell.classList.contains('pick'));
}

/**
 * The column a table can be narrowed by, which its heading names with
 * data-filter: the kind of value a list is sorted into, such as a role or a
 * status. -1 for a table with none, which is searched only.
 */
function filterColumnOf(table) {
  const headings = cellsOf(table.tHead?.rows[0] ?? {});

  return headings.findIndex((heading) => heading.hasAttribute('data-filter'));
}

function filterValueOf(row, column) {
  return shownText(cellsOf(row)[column]).trim();
}

/** Whether a table is long enough to search and page. */
function pagesAtAll(pager) {
  return (pager.server ? pager.total : pager.rows.length) > PAGE_SIZES[0];
}

/** The rows a table's search and filter let through, on every page. */
function matchingRows(table, pager) {
  const column = filterColumnOf(table);

  return pager.rows.filter((row, i) => (!pager.query || pager.texts[i].includes(pager.query))
    && (!pager.choice || column < 0 || filterValueOf(row, column) === pager.choice));
}

/**
 * The rows in the order the table's sorted heading asks for, or as they came.
 *
 * Read from what each cell says, in the reader's own conventions, rather than
 * from a value every loader would have to attach: a column whose every filled
 * cell begins with a date sorts by date, one whose every filled cell is a
 * figure sorts by figure - 1.234,50 € and 8.25 h alike - one of file sizes by
 * what they weigh, and anything else as text, numbers inside it counted as
 * numbers. An empty cell or a dash comes
 * last either way, and equal cells keep the list's own order.
 */
function sortedRows(pager, rows) {
  if (!pager.sort || pager.server) return rows;

  const { column, descending } = pager.sort;
  const texts = rows.map((row) => shownText(cellsOf(row)[column]).trim());
  const { keyOf, compare } = sortKeys(texts);

  return rows
    .map((row, i) => ({ row, i, key: keyOf(texts[i]) }))
    .sort((a, b) => {
      if (a.key === null || b.key === null) {
        return Number(a.key === null) - Number(b.key === null) || a.i - b.i;
      }

      return (descending ? -compare(a.key, b.key) : compare(a.key, b.key)) || a.i - b.i;
    })
    .map(({ row }) => row);
}

/** What a table lists, on every page and in its order: the rows its search and its filter leave. */
function listedRows(table, pager) {
  return sortedRows(pager, pagesAtAll(pager) ? matchingRows(table, pager) : pager.rows);
}

/** What a column of texts is sorted as, and how two of its keys compare. */
function sortKeys(texts) {
  const filled = texts.filter((text) => !blankCell(text));
  const order = dateOrder();
  const separators = numberSeparators();
  const byNumber = (a, b) => a - b;

  if (filled.length && filled.every((text) => dateKey(text, order) !== null)) {
    return { keyOf: (text) => (blankCell(text) ? null : dateKey(text, order)), compare: byNumber };
  }

  if (filled.length && filled.every((text) => numberKey(text, separators) !== null)) {
    return { keyOf: (text) => (blankCell(text) ? null : numberKey(text, separators)), compare: byNumber };
  }

  const units = sizeUnits();

  if (filled.length && filled.every((text) => sizeKey(text, separators, units) !== null)) {
    return { keyOf: (text) => (blankCell(text) ? null : sizeKey(text, separators, units)), compare: byNumber };
  }

  const collator = new Intl.Collator(activeLocale(), { numeric: true, sensitivity: 'base' });

  return { keyOf: (text) => (blankCell(text) ? null : text), compare: collator.compare };
}

function blankCell(text) {
  return text === '' || text === '–' || text === '-' || text === '—';
}

/**
 * The bar belonging to one table.
 *
 * Found by the table's own id rather than by position, so a card that grows a
 * second table later cannot end up driving the wrong bar.
 */
function bulkBarOf(table) {
  const home = table.closest('.card') ?? tableAnchor(table).parentElement;

  return home ? home.querySelector(`.bulk-bar[data-for="${table.id}"]`) : null;
}

/**
 * Gives a table a leading column of checkboxes, when any of its rows can be
 * ticked, plus the bar that acts on them.
 *
 * Driven entirely by what the rows contain, so there is no list anywhere of which
 * tables have this: a row can be ticked where it offers its deletion, or where it
 * says itself what ticking it takes - its `picks`, with a label at the least - in a
 * table whose ticked rows are for something else. A table of rows nobody may delete -
 * the preview of a file about to be imported, the runs of the directory
 * synchronisation - is left exactly as it was, and a table that grows a delete button
 * later gets this without being told.
 *
 * Returns whether the column is there, because the empty row's colspan has to
 * know.
 */
function prepareSelection(tbody, rows) {
  const table = tbody.closest('table');
  if (!table) return false;

  // Which rows can be ticked, and what that takes. Every .danger button is
  // considered, not just the first: a row may offer more than one dangerous
  // thing, and only one of them is the deletion.
  const pickable = new Map();
  for (const row of rows) {
    const picks = row.picks ?? $$('button.danger', row).find((button) => button.deletes)?.deletes;

    if (picks) pickable.set(row, picks);
  }

  // This selection's column is the one holding its select-all box. An import's
  // preview ticks its rows too, for what to write rather than what to delete,
  // and took its heading for this column's: it was removed, and the headings
  // stood one column to the left of their cells.
  const head = table.tHead && table.tHead.rows[0];
  const column = head?.querySelector('.pick-all')?.closest('th') ?? null;

  if (pickable.size === 0) {
    // Nothing to tick this time round - a filter that matched only other
    // people's entries, say. The column goes rather than standing there with
    // nothing in it.
    if (column) column.remove();

    const bar = bulkBarOf(table);
    if (bar) bar.remove();

    return false;
  }

  for (const row of rows) {
    const picks = pickable.get(row);

    // A row that cannot be ticked still gets the cell, so the columns line up. It
    // simply has nothing in it to tick.
    const cell = el('td', { class: 'pick' });

    if (picks) {
      const box = el('input', {
        type: 'checkbox',
        class: 'row-pick',
        'aria-label': `${t('bulk.pick', 'Select')}: ${picks.label}`,
        onchange: () => refreshBulkBar(table),
      });

      box.picks = picks;

      // In a label, which passes a tap on to its box: the room around the box is
      // what makes it something a finger can hit, and the box keeps its size.
      cell.append(el('label', { class: 'pick-hit' }, box));
    }

    row.prepend(cell);
  }

  if (!column && head) {
    // Made once and kept by every later fill, so the key goes with it: the label
    // is translated with the page rather than staying in the first fill's words.
    head.prepend(el('th', { class: 'pick' }, el('label', { class: 'pick-hit' }, el('input', {
      type: 'checkbox',
      class: 'pick-all',
      'aria-label': t('bulk.pickAll', 'Select all'),
      'data-i18n-aria': 'bulk.pickAll',
      'data-i18n-aria-source': 'Select all',
      onchange: (event) => {
        for (const box of table.querySelectorAll('tbody .row-pick')) {
          box.checked = event.target.checked;
        }

        refreshBulkBar(table);
      },
    }))));
  }

  ensureBulkBar(table);

  // The bar is left to fillTable to refresh, once the rows are actually in the
  // document. The rows are new, so nothing is ticked and the bar hides itself:
  // carrying a selection across a reload would be worse than losing it, because
  // the rows underneath it need not be the same rows.
  return true;
}

/**
 * What ticked rows are for in a table that says nothing else as its `forTicked`: the word
 * on the bar's button, the button's class, and what a press runs, given what the ticked
 * rows take and the button.
 */
const DELETE_TICKED = { word: () => t('bulk.delete', 'Delete selected'), kind: 'danger', run: deleteTicked };

/** What the ticked rows of a table are for. */
const forTicked = (table) => table.forTicked ?? DELETE_TICKED;

/** Does with a table's ticked rows what they are for. */
function useTicked(table, button) {
  const picked = $$('tbody .row-pick', table).filter((box) => box.checked).map((box) => box.picks);

  if (picked.length > 0) forTicked(table).run(picked, button);
}

/** The bar that says how many rows are ticked and offers what they are for. */
function ensureBulkBar(table) {
  const existing = bulkBarOf(table);
  if (existing) return existing;

  const anchor = tableAnchor(table);
  if (!anchor.parentElement) return null;

  // No words here: refreshBulkBar writes them, and writes them again every time
  // the bar is refreshed. Set once at creation they survived a language change
  // as the old language's, over a count beside them in the new one.
  const bar = el('div', { class: 'bulk-bar', 'data-for': table.id },
    el('button', { type: 'button', class: 'secondary bulk-clear', onclick: () => clearBulkSelection(table) },
      spriteIcon('icon-close')),
    el('span', { class: 'bulk-count' }));

  // What they are for last, at the end of the bar, away from the way out.
  const { kind } = forTicked(table);
  bar.append(el('button', { type: 'button', class: kind, 'data-for-ticked': '', onclick: (e) => useTicked(table, e.currentTarget) }));

  // Under the table rather than above it. Above, it came in with the first tick
  // and pushed the table down under the pointer that had just ticked a row, which
  // the maintainer asked to be rid of on 2026-12-06. A long table keeps it in view
  // all the same, because it floats at the window's foot while the card reaches
  // past it (see .bulk-bar). After the page steps where there are any, because it
  // stands in for them while rows are ticked; a pager made later goes in directly
  // after the table, so it still ends up before the bar.
  const steps = anchor.nextElementSibling?.classList.contains('pager') ? anchor.nextElementSibling : null;
  (steps ?? anchor).after(bar);

  return bar;
}

/**
 * Unticks every row of a table: the bar's own way out. The focus goes to the box
 * that ticks them all, because the button that had it goes with the bar, and a
 * focus left on nothing starts the next Tab at the top of the page.
 */
function clearBulkSelection(table) {
  for (const box of table.querySelectorAll('tbody .row-pick')) box.checked = false;

  refreshBulkBar(table);
  table.querySelector('thead .pick-all')?.focus();
}

function refreshBulkBar(table) {
  const bar = bulkBarOf(table);
  if (!bar) return;

  const boxes = [...table.querySelectorAll('tbody .row-pick')];
  const picked = boxes.filter((box) => box.checked);

  bar.classList.toggle('shown', picked.length > 0);
  bar.querySelector('.bulk-clear').setAttribute('aria-label', t('bulk.clear', 'Clear the selection'));
  bar.querySelector('.bulk-count').textContent = t('bulk.count', '{n} selected')
    .replace('{n}', String(picked.length));
  bar.querySelector('[data-for-ticked]').textContent = forTicked(table).word();

  const all = table.querySelector('thead .pick-all');
  if (all) {
    all.checked = boxes.length > 0 && picked.length === boxes.length;

    // Some but not all: neither ticked nor empty is the truth, and the browser
    // draws that third state itself.
    all.indeterminate = picked.length > 0 && picked.length < boxes.length;
  }
}

/**
 * Deletes what the ticked rows take, one after another.
 *
 * Sequentially, and through the ordinary single-row endpoint. There is no bulk
 * endpoint on purpose: each row goes through the same rules, ownership check and
 * audit entry as a single deletion, so a batch can never delete something the
 * reader could not have deleted on its own. Firing them all at once would race
 * for the same rows and, on SQLite, mostly queue behind each other anyway.
 *
 * A refusal partway does not stop the rest. Eight of ten deleted, with the two
 * refusals named, is more use than eight silently undone.
 */
async function deleteTicked(picked) {
  const shown = picked.slice(0, 5).map((item) => item.label);
  if (picked.length > shown.length) shown.push('…');

  const ok = await confirmDialog({
    title: t('bulk.title', 'Delete the selected rows?'),
    text: t('bulk.text', 'This cannot be undone.'),
    detail: shown.join(', '),
    confirmLabel: t('bulk.delete', 'Delete selected'),
  });

  if (!ok) return;

  const refused = [];
  let done = 0;

  for (const item of picked) {
    try {
      await api(item.path, { method: 'DELETE' });
      done += 1;
    } catch (err) {
      refused.push({ item, err });
    }
  }

  // Both, when some went and some did not: reporting only the refusals left the
  // rows that had gone unmentioned.
  const things = (picked[0].things ?? THINGS.rows)();

  if (done > 0) toast(fillIn(t('bulk.done', '{0} deleted: {1}'), [things, done]), 'ok');

  if (refused.length > 0) {
    const [{ item, err }] = refused;

    sayFailure(`${fillIn(t('bulk.refused', '{0} not deleted: {1}'), [things, refused.length])} – ${item.label}: ${err.message}`, err);
  }

  // One reload for the batch, along the row's own reload path: whatever a single
  // deletion refreshes is what a batch of them refreshes.
  if (picked[0].after) await picked[0].after();
}

/**
 * What each table's rows are, in the plural, for a notice that counts them:
 * "Templates deleted: 3". Counted as a label and a figure, the way the other
 * notices that count are, so no language needs a rule for one and more than
 * one. A function each, so the words are looked up in the language of the
 * moment they are said.
 */
const THINGS = {
  users: () => t('things.users', 'Users'),
  roles: () => t('things.roles', 'Roles'),
  tokens: () => t('things.tokens', 'Tokens'),
  backups: () => t('things.backups', 'Backups'),
  passkeys: () => t('things.passkeys', 'Passkeys'),
  queues: () => t('things.queues', 'Teams'),
  states: () => t('things.states', 'States'),
  priorities: () => t('things.priorities', 'Priorities'),
  types: () => t('things.types', 'Types'),
  calendars: () => t('things.calendars', 'Calendars'),
  serviceLevels: () => t('things.serviceLevels', 'SLAs'),
  macros: () => t('things.macros', 'Macros'),
  plans: () => t('things.plans', 'Execution plans'),
  jobs: () => t('things.jobs', 'Jobs'),
  notifications: () => t('things.notifications', 'Notifications'),
  templates: () => t('things.templates', 'Text modules'),
  systemAddresses: () => t('things.systemAddresses', 'System addresses'),
  dynamicFields: () => t('things.dynamicFields', 'Fields of your own'),
  widgets: () => t('things.widgets', 'Widgets'),
  searches: () => t('things.searches', 'Saved searches'),
  faqArticles: () => t('things.faqArticles', 'Articles'),
  faqCategories: () => t('things.faqCategories', 'Categories'),
  organisations: () => t('things.organisations', 'Organisations'),
  contacts: () => t('things.contacts', 'Contacts'),
  mailboxes: () => t('things.mailboxes', 'Mailboxes'),
  mailfilters: () => t('things.mailfilters', 'Mail filters'),
  mailoauth: () => t('things.mailoauth', 'Sign-in profiles'),
  rows: () => t('things.rows', 'Rows'),
};

/**
 * The "delete" button of a single row - and with it the row's ticket to being
 * deleted in a batch.
 *
 * Every table built this button at its own call site, which was fine while
 * deletion was one row at a time. Selecting several needs to know which rows may
 * be deleted at all, and that question is already answered precisely here: this
 * button exists only where the row builder decided the reader is allowed to
 * delete that row. Deriving the checkbox from the button means the two cannot
 * disagree - no second copy of "is this allowed?", no checkbox offering a
 * deletion the server would refuse.
 *
 * `ask` replaces the confirmation for a row whose single deletion asks something
 * extra; the batch still takes the plain path. `text` is for a table that calls
 * it something else, like revoking a token. `things` is what the table's rows
 * are, one of THINGS, so a batch of them says what it deleted.
 *
 * The details ride on the node as a property rather than an attribute, so
 * `after` can stay a function.
 */
function deleteButton({ label, path, message, after, ask, text, things }) {
  const button = el('button', {
    class: 'link danger',
    'data-action': 'delete',
    text: text || t('action.delete', 'delete'),
    onclick: ask || (() => removeAfterConfirm(label, path, message, after)),
  });

  button.deletes = { label, path, message, after, things };

  return button;
}

/**
 * The mark each row action carries in a row's menu, by its data-action, from the
 * sprite in the document. An action without one is drawn with an empty place, so
 * the words of a menu still start in one line.
 */
const ROW_ACTION_ICONS = {
  edit: 'icon-action-edit',
  view: 'icon-action-view',
  'reset-password': 'icon-action-key',
  'remove-second-factor': 'icon-action-factor',
  access: 'icon-action-access',
  away: 'icon-action-away',
  'portal-give': 'icon-action-portal-give',
  'portal-password': 'icon-action-key',
  'portal-take': 'icon-action-portal-take',
  download: 'icon-action-download',
  write: 'sign-chat',
  lock: 'sign-lock',
  unlock: 'sign-unlock',
  watch: 'sign-eye',
  link: 'sign-network',
  merge: 'sign-merge',
  delete: 'icon-action-delete',
};

/**
 * Folds a table's row actions behind one ⋯ per row where its rows offer more than
 * one - the maintainer's choice on 2026-12-07 of five drawn on the running page,
 * C, everything in the menu. The accounts table's four actions stood as words
 * wrapped over three lines, 250 pixels of every row; the ⋯ takes 30. A table whose
 * rows offer one action keeps it as a word, which is hardly wider than the ⋯ and
 * one press shorter.
 *
 * Decided per table rather than per row, so that a column holds one kind of
 * control: a row of a folded table that offers one thing offers it behind its ⋯
 * as well.
 *
 * The buttons are moved rather than copied, so each keeps its listeners, its
 * data-action and, for the delete, the deletes the selection column reads off it:
 * that column asks the row for its red button, and the button is still in the
 * row. Driven by what the rows contain, like that column, so a table that grows
 * a second action is folded without being told.
 */
function foldRowActions(rows) {
  const cells = rows.map((row) => [...(row.cells ?? [])].find((cell) => cell.classList.contains('actions')))
    .filter(Boolean);
  const actionsOf = (cell) => [...cell.children].filter((node) => node.matches('button'));

  if (!cells.some((cell) => actionsOf(cell).length > 1)) return;

  for (const cell of cells) {
    const actions = actionsOf(cell);
    if (actions.length) cell.append(...rowMenu(cell.closest('tr'), actions));
  }
}

/**
 * What a row is called: read off its delete where there is one - which already says the
 * row in words, "Robin Keller <robin@example.com>" - and else its first cell.
 */
function rowName(row, actions) {
  return actions.find((button) => button.deletes)?.deletes.label
    ?? cellsOf(row).find((cell) => !cell.classList.contains('actions'))?.textContent.trim();
}

/**
 * A row's ⋯ and the menu it opens: the actions in the order the row offered them,
 * the destructive one last and apart, each with its mark and its word. The menu
 * stands in the top layer the page draws popovers in, over the card and past the
 * edge of the table's box, which cut a menu under the last row in half.
 *
 * Named after the row, so that a screen reader going down the column hears whose
 * actions each ⋯ opens.
 */
function rowMenu(row, actions, said = rowName(row, actions)) {
  const more = el('button', {
    type: 'button',
    class: 'row-more',
    'aria-haspopup': 'menu',
    'aria-expanded': 'false',
    'aria-label': said ? fillIn(t('rowMenu.label', 'Actions for {0}'), [said]) : t('rowMenu.plain', 'Actions'),
  }, spriteIcon('icon-row-more'));

  const menu = el('div', { class: 'row-menu', role: 'menu', popover: 'manual', hidden: true });
  const safe = actions.filter((button) => !button.classList.contains('danger'));
  const dangerous = actions.filter((button) => button.classList.contains('danger'));

  for (const button of [...safe, ...dangerous]) {
    if (dangerous.includes(button) && menu.childElementCount && !menu.querySelector('.row-menu-line')) {
      menu.append(el('div', { class: 'row-menu-line', role: 'separator' }));
    }

    const word = el('span', { class: 'row-menu-word' }, ...button.childNodes);
    const mark = ROW_ACTION_ICONS[button.dataset.action];

    button.type = 'button';
    button.setAttribute('role', 'menuitem');
    button.tabIndex = -1;
    button.replaceChildren(mark ? spriteIcon(mark) : el('span', { class: 'row-menu-blank', 'aria-hidden': 'true' }), word);
    menu.append(button);
  }

  menuBehind(more, menu);

  return [more, menu];
}

/**
 * Opens a menu behind its button at a press, or at an arrow key, which goes to the end of
 * the menu it points at, and closes it once one of its lines was chosen - all but a line
 * that says with data-keeps-open that others may be pressed after it.
 */
function menuBehind(more, menu) {
  more.addEventListener('click', () => {
    if (rowMenuOpen?.menu === menu) closeRowMenu({ focus: true });
    else openRowMenu(more, menu);
  });

  more.addEventListener('keydown', (e) => {
    // The focus stays here while the menu holds no line to go to.
    if (e.key === 'Escape' && rowMenuOpen?.menu === menu) return walkRowMenu(e, menu);
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;

    e.preventDefault();
    openRowMenu(more, menu, e.key === 'ArrowUp' ? -1 : 0);
  });

  menu.addEventListener('keydown', (e) => walkRowMenu(e, menu));

  // Before the line's own listener, and so before whatever it opens: the menu
  // goes and the focus goes back to its button, so that a window or a confirmation
  // the line opens takes the focus from there, and gives it back there.
  menu.addEventListener('click', (e) => {
    if (e.target.closest('[role^="menuitem"]:not([data-keeps-open])')) closeRowMenu({ focus: true });
  }, true);
}

/** The row menu that is open, with the ⋯ that opened it, or null. */
let rowMenuOpen = null;

function openRowMenu(more, menu, index = 0, focus = true, spot = () => more.getBoundingClientRect()) {
  closeRowMenu();

  menu.hidden = false;
  if (typeof menu.showPopover === 'function') menu.showPopover();
  more.setAttribute('aria-expanded', 'true');
  rowMenuOpen = { more, menu, spot };
  placeRowMenu();

  if (focus) rowMenuItems(menu).at(index)?.focus({ preventScroll: true });
}

/**
 * What a table's redraw needs to keep a row's menu open across it: the record the
 * menu was for, and the action the focus was on. A table is drawn again whenever
 * what it shows may have changed - an answer arriving, a change announced - and
 * the menu went with the old rows, from under the pointer, and the focus with it
 * to the page. A row with no record cannot be found again, and its menu closes.
 */
function rowMenuToKeep(tbody) {
  if (!rowMenuOpen || !tbody.contains(rowMenuOpen.menu)) return null;

  const { more, menu } = rowMenuOpen;
  const record = more.closest('tr')?.dataset.record;
  const focused = menu.contains(document.activeElement) ? document.activeElement.dataset.action : null;

  closeRowMenu();

  return record ? { record, focused } : null;
}

/** Opens the menu of the redrawn row that rowMenuToKeep kept, where that row is on show. */
function reopenRowMenu(tbody, kept) {
  if (!kept) return;

  const more = tbody.querySelector(`tr[data-record="${CSS.escape(kept.record)}"] .row-more`);
  if (!more?.checkVisibility()) return;

  const menu = more.nextElementSibling;
  const index = rowMenuItems(menu).findIndex((item) => item.dataset.action === kept.focused);

  openRowMenu(more, menu, Math.max(index, 0), kept.focused !== null);
}

/**
 * Closes the row menu that is open. With focus, the focus goes back to its ⋯ -
 * where it was in the menu, since an item that disappears leaves the focus on
 * the page, and the next Tab would begin again at the top.
 */
function closeRowMenu({ focus = false } = {}) {
  if (!rowMenuOpen) return;

  const { more, menu } = rowMenuOpen;
  const inside = menu.contains(document.activeElement);

  rowMenuOpen = null;
  if (typeof menu.hidePopover === 'function' && menu.matches(':popover-open')) menu.hidePopover();
  menu.hidden = true;
  more.setAttribute('aria-expanded', 'false');

  if (focus && inside && more.isConnected) more.focus({ preventScroll: true });
}

function rowMenuItems(menu) {
  return [...menu.querySelectorAll('[role^="menuitem"]')];
}

/**
 * Puts the open menu under its ⋯, its right edge on the ⋯'s - or its left edge on
 * that of a tool over a text, of the field an icon is chosen in or of what the bar
 * looks through, which begin at the start of their row, or on the spot a picture in a
 * text was pressed at - or over
 * it where only there is room for it. Where neither side has any it takes the larger
 * one and scrolls. It closes once what it was opened at is out of sight, which a menu
 * left standing in the top layer would no longer point at.
 */
function placeRowMenu() {
  if (!rowMenuOpen) return;

  const { more, menu, spot } = rowMenuOpen;
  const at = more.isConnected && more.checkVisibility() ? spot() : null;

  if (!at || at.bottom < 0 || at.top > window.innerHeight) {
    closeRowMenu();

    return;
  }

  const gap = 6;
  const margin = 8;
  const under = window.innerHeight - margin - at.bottom - gap;
  const over = at.top - gap - margin;
  const needed = menu.scrollHeight + menu.offsetHeight - menu.clientHeight;
  const below = needed <= under || under >= over;

  menu.style.maxHeight = `${below ? under : over}px`;
  menu.style.top = `${below ? at.bottom + gap : at.top - gap - Math.min(needed, over)}px`;

  const left = menu.matches('.text-menu, .icon-menu, #search-in-menu') ? at.left : at.right - menu.offsetWidth;
  menu.style.left = `${Math.max(margin, Math.min(left, window.innerWidth - margin - menu.offsetWidth))}px`;
}

/**
 * The keys of an open row menu: the arrows walk its items round, Home and End go
 * to either end, Escape closes it back to its ⋯ and nothing else - a window under
 * it stays open - and Tab closes it and walks on from the ⋯.
 */
function walkRowMenu(e, menu) {
  const items = rowMenuItems(menu);
  const at = items.indexOf(document.activeElement);
  const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: items.length - 1 }[e.key];

  if (to !== undefined) {
    e.preventDefault();
    items[(to + items.length) % items.length]?.focus();
  } else if (e.key === 'Escape') {
    e.preventDefault();
    e.stopPropagation();
    closeRowMenu({ focus: true });
  } else if (e.key === 'Tab') {
    closeRowMenu({ focus: true });
  }
}

/**
 * What every row menu shares, listened for once rather than per row: a table of
 * a hundred rows would otherwise leave two hundred listeners on the document at
 * every redraw. A press anywhere but on the menu and its ⋯ closes it, and the
 * menu follows its ⋯ while the page or a table's box scrolls.
 */
function wireRowMenus() {
  document.addEventListener('pointerdown', (e) => {
    if (rowMenuOpen && !rowMenuOpen.menu.contains(e.target) && !rowMenuOpen.more.contains(e.target)) {
      closeRowMenu();
    }
  }, true);

  for (const event of ['scroll', 'resize']) {
    window.addEventListener(event, () => requestAnimationFrame(placeRowMenu), { capture: true, passive: true });
  }
}

/** Fills a <select> with options, preserving the current selection if possible. */
function fillSelect(select, items, { placeholder, labelKey = 'name', valueKey = 'id' } = {}) {
  if (!select) return;

  // Marked by the thing that fills it, so signing out knows which lists hold an
  // account's own data and which came with the markup. See forgetTheLastAccount:
  // emptying every select there would take the log levels, the languages and the
  // appearance with them, and nothing refills those.
  select.dataset.filled = '';

  const previous = select.value;
  select.replaceChildren();
  if (placeholder) select.append(el('option', { value: '', text: placeholder }));
  for (const item of items) {
    select.append(el('option', { value: String(item[valueKey]), text: item[labelKey] }));
  }
  if (previous && [...select.options].some((o) => o.value === previous)) {
    select.value = previous;
  }
}

/**
 * What each right is called, in words.
 *
 * The identifiers are what the API takes and what a role's rights are stored as -
 * "tickets:write" - and they were what the ticking boxes said. That asks
 * somebody deciding what a colleague may do to read a namespace: the difference
 * between "tickets:create" and "tickets:write" is plain once you know the
 * system and a guess before that.
 *
 * The identifier stays beside the words rather than being replaced by them. It is
 * what an API caller and a directory configuration deal in, so the screen that
 * hands rights out is the one place it has to stay readable.
 *
 * English here, translated through perm.<right>; the fallback is what an
 * installation without a translation sees.
 */
const PERMISSION_TITLES = {
  'users:read': 'See accounts',
  'users:write': 'Create and change accounts',
  'users:delete': 'Delete accounts',
  'roles:read': 'See roles',
  'roles:write': 'Create and change roles',
  'settings:manage': 'Administer the installation',
  'queues:write': 'Set up teams',
  'automation:write': 'Set up the automation',
  'communication:write': 'Set up communication',
  'textmodules:write': 'Set up text modules',
  'tickets:read': 'See tickets',
  'tickets:create': 'Open tickets',
  'tickets:write': 'Work on tickets',
  'tickets:delete': 'Delete tickets',
  'customers:read': 'See customers',
  'customers:write': 'Create and change customers',
  'faq:read': 'Read the knowledge base',
  'faq:write': 'Write the knowledge base',
  'faqcategories:write': 'Keep the FAQ categories',
  'reports:read': 'Evaluate tickets',
  'catalog:write': 'Set up the general catalog',
  'assets:read': 'See the assets',
  'assets:write': 'Create and change assets',
  'changes:read': 'See the changes',
  'changes:write': 'Create, move and change changes',
  'portal:use': 'Use the customer portal',
};

/**
 * What each right actually allows, for the legend.
 *
 * One sentence, and specific: "See tickets" leaves open whether that is every
 * ticket there is, which is exactly the question somebody handing out rights
 * is trying to answer.
 */
const PERMISSION_DETAILS = {
  'users:read': 'The list of accounts, their addresses and the roles each holds.',
  'users:write': 'Add an account, change its name, address and roles, give somebody else a new password or take their second factor away, and take an account out of use.',
  'users:delete': 'Remove an account. The tickets it owned stay and lose their owner, and what it wrote in them stays without its name.',
  'roles:read': 'The roles on this screen and what each grants.',
  'roles:write': 'Make a role, change what it grants, remove one nobody holds. Superuser, System Admin, Agent User and Customer stay as they are; every other role that ships can be changed.',
  'settings:manage': 'The installation itself: the database connection, the directory, appearance, fields of its own, the backups, maintenance mode, telemetry, the log and the restart. This is the right that makes somebody an administrator.',
  'queues:write': 'Make and change teams and decide which role reaches each - and with them the states, priorities and types tickets are sorted by, the calendars and the SLAs. Whoever holds it reaches every team.',
  'automation:write': 'Make and change the macros and what runs them. A macro acts as the application on every ticket it is given, in any team and deleting included - so this reaches further than any right on tickets.',
  'communication:write': 'Make and change the notifications the agents around a ticket are told, and set up the mail: the mailboxes, the system addresses, the outgoing server and the mail filters.',
  'textmodules:write': 'Make and change the text modules an article starts from, offered in one team or in every team.',
  'tickets:read': 'The tickets in the teams this role reaches, with everything written in them. A team the role does not reach is not there for it.',
  'tickets:create': 'Open a ticket for a customer - one who called, or one to write to - in a team this role may work in.',
  'tickets:write': 'Answer, note, change state and priority, take a ticket and hand it over, move it to another team - in the teams this role may work in.',
  'tickets:delete': 'Remove a ticket for good, with everything written in it. For what should never have been one; a ticket that is done is closed instead.',
  'customers:read': 'The organisations and the contacts tickets come from.',
  'customers:write': 'Add and change organisations and contacts, and give a contact access to the customer portal.',
  'faq:read': 'The knowledge base, its internal articles included.',
  'faq:write': 'Write, change and remove knowledge base articles, and decide who may read each.',
  'faqcategories:write': 'Make, change and retire the categories the knowledge base articles are filed under.',
  'reports:read': 'Figures over the tickets of the teams this role reaches: how many arrived, how many were closed, how long they took.',
  'catalog:write': 'Add to and change the general catalog - the classes an asset can be of, its deployment and incident states and what each means, and the lists its details pick from - and retire a value nobody should pick any more.',
  'assets:read': 'The assets of the asset classes this role reaches, with every version of each. An asset of a class the role does not reach is not there for it.',
  'assets:write': 'Create an asset, write its next version and delete it - in the asset classes this role may maintain.',
  'changes:read': 'Every change and its work orders, whatever it is about and whoever manages it - and report on a work order given to the account: what was done, its state, when it ran and how long it took.',
  'changes:write': 'Create a change, correct it, move it on as its states allow, and delete it - and plan, hand out and correct its work orders.',
  'portal:use': 'As a customer: open tickets, read and answer one’s own - and those of the organisation where the contact is set to see them - and read the knowledge base articles meant for customers.',
};

/** The areas rights are grouped under, in the order they are shown. */
const PERMISSION_GROUPS = {
  users: 'Accounts',
  roles: 'Roles',
  settings: 'Settings',
  queues: 'Teams',
  automation: 'Automation',
  communication: 'Communication',
  textmodules: 'Text modules',
  tickets: 'Tickets',
  customers: 'Customers',
  faq: 'Knowledge base',
  faqcategories: 'FAQ categories',
  reports: 'Evaluations',
  catalog: 'General catalog',
  assets: 'Assets',
  changes: 'Changes',
  portal: 'Customer portal',
};

/** What a right is called, in the reader's language. */
function permissionTitle(right) {
  return t(`perm.${right}`, PERMISSION_TITLES[right] ?? right);
}

/** What a right allows, in the reader's language. */
function permissionDetail(right) {
  return t(`perm.desc.${right}`, PERMISSION_DETAILS[right] ?? '');
}

/** Which area a right belongs to, from the identifier's first part. */
function permissionGroup(right) {
  const area = String(right).split(':')[0];

  return { key: area, label: t(`perm.group.${area}`, PERMISSION_GROUPS[area] ?? area) };
}

/**
 * What a role is called: its name, in every language.
 *
 * The roles that ship are named as the help desk QubitDesk follows names them -
 * Superuser, Ticket Agent, FAQ Reader - and a name is not translated, there or
 * here; what a role is for is, by roleDescription. A role an installation named
 * itself is shown as it was named, which is the only sensible answer for a word
 * this application has never seen.
 *
 * Takes the name rather than the role, because most of the places that show one
 * have only the name - an account carries the names of its roles, not the roles.
 */
function roleTitle(name) {
  return name ?? '';
}

/** The roles an account is given where nobody chooses others, by name. */
function rolesGivenByDefault() {
  return cache.roles.filter((role) => role.givenByDefault).map((role) => role.name);
}

/**
 * What a role is for, in the reader's language.
 *
 * The description lives in the database, in English, because an administrator writes
 * their own there. One a shipped role still carries as it shipped is translated,
 * keyed on the name; any other is shown as it was written - a custom role's, and a
 * shipped role's somebody rewrote, which the translation would otherwise hide behind
 * the words it replaced.
 */
function roleDescription(role) {
  return role.descriptionShipped ? t(`role.desc.${role.name}`, role.description || '') : (role.description || '');
}

/**
 * The roles as something to choose from, each with what it is for.
 *
 * A dropdown of bare identifiers asks somebody to guess: "agent" against "customer" is
 * a difference you can only infer, and the difference is whether that person works on
 * the staff side or only reaches the portal. The list on the Roles screen has always shown the
 * descriptions; the place where the choice is actually made did not.
 *
 * The value stays the identifier, because that is what the API takes.
 */
function roleChoices() {
  // The list comes from /roles, which is only fetched by somebody holding
  // roles:read. Without it the account form offers no roles and sends none, so
  // a new account is given the roles a new account is given, and the
  // directory's picker offers that same answer as its empty choice.
  return cache.roles.map((role) => {
    const title = roleTitle(role.name);
    const purpose = roleDescription(role);

    return { name: role.name, label: purpose ? `${title} — ${purpose}` : title };
  });
}

/**
 * The roles an account from the directory may start with.
 *
 * None holding any of the administration - the accounts, the roles or the
 * installation: the server refuses to store one as the directory's default,
 * because every entry anybody writes to the directory would arrive holding it,
 * so offering it would be offering a refusal. All six of the built-in
 * administrator's rights since the maintainer's decision of 2026-12-03, a role
 * of one's own that only reads the accounts included. The rights are the
 * server's model.SystemAdminPermissions, copied because the page cannot ask for
 * them and held to them by a test. The empty choice is the roles a new account
 * is given, which is also the one choice left without the role list - which
 * somebody holding settings:manage but not roles:read never loads.
 */
function directoryRoleChoices() {
  const administering = ['users:read', 'users:write', 'users:delete', 'roles:read', 'roles:write', 'settings:manage'];

  const allowed = new Set(cache.roles
    .filter((role) => !(role.permissions ?? []).some((right) => administering.includes(right)))
    .map((role) => role.name));

  return [
    { name: '', label: t('admin.defaultRoleNew', 'the roles a new account is given') },
    ...roleChoices().filter((choice) => allowed.has(choice.name)),
  ];
}

/**
 * Where a form's unfinished contents wait out a page load.
 *
 * Reloading is not always a decision. It is a stray F5, a browser deciding the
 * tab has been idle long enough, a certificate prompt, a laptop coming back from
 * sleep - and whatever the reason, everything typed into a form and not yet
 * saved was simply gone, with the form coming back filled from the server as
 * though nobody had touched it. Losing twenty minutes of a legal notice that way
 * is not a small thing, and there is nothing on screen afterwards to say it
 * happened.
 *
 * sessionStorage rather than localStorage, and that is the whole of the rule
 * about how long this lasts: it survives a reload of this tab and dies with the
 * tab. Closing the page is the one way of saying "I am finished with this" that
 * cannot be done by accident, so it is the one that throws the draft away.
 *
 * Cleared on the way out as well, because a draft is the property of whoever
 * typed it and this application does not leave one person's half-written work on
 * screen for the next.
 */
const DRAFT_PREFIX = 'qubitdesk.draft.';

/**
 * Where one account's drafts are kept, apart from anybody else's.
 *
 * A draft is what somebody was part way through writing, and it belongs to
 * them. The store is a browser's, though, and a browser is shared: signing out
 * and letting a colleague sign in on the same machine is an ordinary thing to
 * do at a shared desk, and half a form somebody else had been filling in is
 * theirs to see rather than the next person's.
 *
 * Signing out clears them, which is the first answer and not a complete one: a
 * tab that is closed by a crash, a machine put to sleep and woken by somebody
 * else, a session that ended without anybody pressing anything. So the key
 * carries who wrote it, and a draft belonging to another account is simply not
 * found - whatever did or did not get cleared.
 *
 * Before anybody has signed in there is no account and therefore no draft to
 * restore, which is right: the only form on screen then is the sign-in one, and
 * that one keeps nothing on purpose.
 */
function draftsOf() {
  const who = me.user?.id;

  return who ? `${DRAFT_PREFIX}${who}.` : '';
}

/**
 * The controls a draft is made of.
 *
 * Named ones only: an unnamed control decides what the form shows rather than
 * what it would save, and there is nothing about it worth carrying across a
 * load. Passwords never - a draft is written to storage, and nothing is worth
 * putting a password there for. Files cannot be restored at all: a file input's
 * value is not something a page is allowed to set, for good reasons.
 */
function draftableFields(form) {
  return [...form.elements].filter((field) => field.name
    && !['password', 'file', 'submit', 'button', 'reset'].includes(field.type));
}

/**
 * A form's own identifier, which is not always what form.id answers with.
 *
 * A form exposes its controls as named properties of itself, and those come
 * first: a form holding <input name="id"> answers form.id with that input. Two
 * forms did - the role's, and a time entry's in the time recording this was cloned
 * from - so both wrote their draft under
 * the key "qubitdesk.draft.[object HTMLInputElement]", which is one key for two forms.
 * They overwrote each other, and on the way back in the first of them restored
 * whatever the other had left, then wrote its own emptiness over the top.
 *
 * The attribute is not shadowed by anything.
 *
 * A form that is written for one record at a time names the record in
 * data-written-for, and keeps a draft for each: the article form serves every
 * ticket, and one draft for all of them came back under whichever ticket was
 * open - see giveTheFormTo.
 */
function formKey(form, record = form?.dataset.writtenFor) {
  const id = form?.getAttribute('id') ?? '';

  return id && record ? `${id}.${record}` : id;
}

/**
 * Whether a name belongs to several controls rather than to one.
 *
 * A form's elements answer to a name with the control itself where there is one
 * and with a list where there are several - which is how a set of switches is
 * told from a single switch, without either of them having to declare it.
 */
function sharedName(form, name) {
  const found = form.elements[name];

  return Boolean(found) && !('tagName' in found);
}

/** What a form holds by its fields' names, in a shape that can be written down, compared and put back. */
function valuesOf(form) {
  const values = {};

  for (const field of draftableFields(form)) {
    if (field.type === 'radio') {
      if (field.checked) values[field.name] = field.value;

      continue;
    }

    // Several boxes under one name are a set, and what is worth keeping is which
    // of them are ticked. A role's rights are fifteen boxes all called
    // "permissions", told apart by what they carry, so writing down one true or
    // false under that name kept whichever box happened to be last - and put
    // every box in the set back agreeing with it. Ticking the rights for a new
    // role and reloading came back with none of them, which is what this was
    // reported as.
    if (field.type === 'checkbox') {
      if (sharedName(form, field.name)) {
        const ticked = values[field.name] ?? [];

        if (field.checked) ticked.push(field.value);

        // Assigned even when nothing is ticked, so an empty set is written down
        // as one rather than as an absence that restores nothing.
        values[field.name] = ticked;
      } else {
        values[field.name] = field.checked;
      }

      continue;
    }

    // Where several can be chosen of a list, its value is the first of them alone - and which
    // they are, not the order a search left them standing in.
    values[field.name] = field.type === 'select-multiple'
      ? chosenIn(field).map((entry) => entry.value).sort() : field.draft ?? field.value;
  }

  return values;
}

/** What each form correcting a record held once that record was put into it; see changedIn. */
const filledWith = new WeakMap();

/** Notes what a form holds now that a record has been put into it, until the form is reset; see changedIn. */
function noteTheRecord(form) {
  filledWith.set(form, valuesOf(form));
}

/**
 * What was changed in a form since a record was put into it, by the fields'
 * names - everything it holds, where it makes a record.
 *
 * What was not changed is not the form's to say. Somebody else may have changed
 * it since, and a form that sent everything it held, or put everything back after
 * a reload, took their change away without a word.
 */
function changedIn(form) {
  const before = filledWith.get(form) ?? {};

  return Object.fromEntries(Object.entries(valuesOf(form))
    .filter(([name, value]) => JSON.stringify(value) !== JSON.stringify(before[name])));
}

/** Reads what somebody wrote in a form into something that can be written down and put back. */
function draftOf(form) {
  const values = changedIn(form);

  // What a search found stands in its list only as long as the search does, so
  // whoever was chosen is written down with the words the list showed for them.
  const found = Object.fromEntries(Object.entries(SEARCHED)
    .filter(([, choice]) => form.matches(choice.form) && choice.select in values)
    .map(([name, choice]) => [name, chosenIn(form.elements[choice.select])]));

  // Stamped with the version that wrote it.
  //
  // A draft is a snapshot of a form, and a form is not a fixed thing: fields are
  // added, a default changes, a card starts filling something in that it used to
  // leave blank. A draft written before such a change is not a record of what
  // somebody typed any more - it is a record of how the screen used to behave,
  // and putting it back re-creates that behaviour on top of the new screen.
  //
  // Which is exactly what happened. The connection card learnt to name the
  // database this process is connected to; a draft from the version before that
  // still held the empty type it used to leave, and restoring it put the card
  // back to naming nothing - on an installation that had just been updated to
  // fix precisely that.
  //
  // Dropped rather than migrated. What is lost is one form somebody had half
  // filled in at the moment they updated, and the alternative is carrying every
  // past shape of every form around for ever.
  // The appearance card keeps more than its boxes.
  //
  // Its texts exist once per language, and only the chosen language's are on
  // screen; the rest are held in memory, so a draft made of the boxes alone
  // would come back as the right words filed under the wrong language. What is
  // carried is therefore the whole set and which one is being looked at, and
  // restoring puts the chooser back before the boxes.
  const version = lastBranding.version ?? '';

  // Which controls were chosen rather than merely filled in.
  //
  // One control cares, and the reason is worth stating here rather than only
  // where it is read: the connection card's type decides which other fields
  // exist, so it follows what this installation is actually connected to until
  // somebody picks something else. That marker lives on the element, and an
  // element does not survive a reload - so without carrying it, a card somebody
  // had set to PostgreSQL came back describing the SQLite the environment
  // happens to run, with their host and user still in the boxes beneath it.
  const chosen = draftableFields(form)
    .filter((field) => field.dataset.chosen !== undefined)
    .map((field) => field.name);

  if (formKey(form) === 'form-branding') {
    return { version, values, found, chosen, brandingDraft, brandingLanguage };
  }

  return { version, values, found, chosen };
}

/** Writes down what is in a form, for the next load of this tab. */
function rememberDraft(form) {
  const key = formKey(form);

  if (!key || form.dataset.noDraft !== undefined) return;

  try {
    const mine = draftsOf();
    if (!mine) return;

    window.sessionStorage.setItem(mine + key, JSON.stringify(draftOf(form)));
  } catch {
    // Storage refused, or full. Nothing to do and nothing to say: the form on
    // screen is unaffected, and this was only ever insurance against a reload.
  }
}

/** Throws away a form's draft, once it is no longer unfinished - or the draft of the record named. */
function forgetDraft(form, record) {
  const key = formKey(form, record);

  if (!key) return;

  try {
    window.sessionStorage.removeItem(draftsOf() + key);
  } catch {
    // Same reasoning as above.
  }
}

/** Throws away every draft in this tab, with the pictures that were put into them. */
function forgetEveryDraft() {
  forgetPictures();

  try {
    for (const key of Object.keys(window.sessionStorage)) {
      if (key.startsWith(DRAFT_PREFIX)) window.sessionStorage.removeItem(key);
    }
  } catch {
    // Same reasoning as above.
  }
}

/**
 * Puts back what was in the forms when this tab was last loaded.
 *
 * After the loaders and not before: they fill every form from the server, so a
 * draft restored first would be overwritten by the very thing it exists to
 * survive. Marking the form as being edited is what keeps the loaders off it
 * from here on - see beingEdited.
 *
 * The values are announced the way typing announces them, so everything a form
 * derives from a field follows: which database fields are on screen, which
 * collector box the exporter allows, whether an SSL mode applies at all.
 */
function restoreDrafts() {
  // Whose drafts these are. Nobody's before anybody has signed in, and then
  // there is nothing to put back - see draftsOf.
  if (!draftsOf()) return;

  for (const form of $$('form')) restoreDraft(form);
}

/** What was last written down of a form, for the record it is written for or another, or null where there is nothing to put back. */
function draftKept(form, record) {
  const mine = draftsOf();
  const key = formKey(form, record);

  if (!mine || !key || form.dataset.noDraft !== undefined) return null;

  let draft = null;

  try {
    draft = JSON.parse(window.sessionStorage.getItem(mine + key) ?? 'null');
  } catch {
    // Unreadable or not there. Either way there is nothing to put back.
  }

  if (!draft?.values) return null;

  // Written by a version that is no longer running - see draftOf. Cleared as
  // well as skipped, so it does not sit there being skipped for ever.
  if ((draft.version ?? '') !== (lastBranding.version ?? '')) {
    forgetDraft(form, record);

    return null;
  }

  return draft;
}

/** Puts back what was last written down of one form; see restoreDrafts. */
function restoreDraft(form) {
  const draft = draftKept(form);
  if (!draft) return;

  // The appearance card's language first, so the boxes below land in the
  // language they were typed in rather than over the one the loader chose.
  if (formKey(form) === 'form-branding' && draft.brandingDraft) {
    brandingDraft = draft.brandingDraft;

    // Filled rather than shown: showBrandingLanguage takes the boxes back into
    // the draft on its way past, and the boxes here hold what the loader just
    // put in them - so it would file the server's words under the language
    // being restored and throw away the ones that were written.
    fillBrandingBoxes(draft.brandingLanguage ?? brandingLanguage);
  }

  for (const [name, entries] of Object.entries(draft.found ?? {})) {
    offerFound(name, SEARCHED[name].multiple ? entries : entries[0] ?? null);
  }

  const restored = [];

  for (const field of draftableFields(form)) {
    // A disabled control is not somebody's unsaved work; it is something the
    // screen has put beyond reach - a shipped role's rights - and putting a
    // draft into one would be writing over what the server said.
    if (field.disabled || !(field.name in draft.values)) continue;

    const was = draft.values[field.name];

    if (field.type === 'checkbox') {
      field.checked = Array.isArray(was) ? was.includes(field.value) : Boolean(was);
    } else if (field.type === 'radio') {
      field.checked = field.value === was;
    } else if (field.type === 'select-multiple') {
      for (const option of field.options) option.selected = was.includes(option.value);
    } else {
      // A formatted text is written down with its markup; see TextField.draft.
      field['draft' in field ? 'draft' : 'value'] = was;
    }

    restored.push(field);
  }

  // Announced once every value is in rather than as each one lands. Handlers
  // derive one field from another here - the database port from the dialect,
  // which fields are on screen at all from the same - and one that runs part
  // way through reads a form half restored.
  for (const field of restored) {
    field.dispatchEvent(new Event('input', { bubbles: true }));
    field.dispatchEvent(new Event('change', { bubbles: true }));
  }

  // And which of them were chosen rather than filled in - see draftOf. Put
  // back after the events above rather than before: those are dispatched from
  // here, so the listeners that would otherwise set this mark deliberately
  // ignore them.
  for (const name of draft.chosen ?? []) {
    const field = form.elements[name];
    if (field) field.dataset.chosen = 'yes';
  }

  form.dataset.editing = 'yes';
}

/**
 * Gives a form that serves many records to one of them, and keeps what was
 * written in it with the record it was written for: another begins on an empty
 * form, or on its own draft, for the caller to fill and to put back. What the
 * article form held went into whichever ticket was opened next - with an answer
 * by mail, to the address typed for the last customer. Answers whether the form
 * was another's until now.
 */
function giveTheFormTo(form, record) {
  if (form.dataset.writtenFor === String(record)) return false;

  // Put back under no record's name, so the reset throws away no record's draft.
  delete form.dataset.writtenFor;
  form.reset();
  form.dataset.writtenFor = String(record);

  return true;
}

/**
 * Empties such a form of what was written in it for a record, once that is sent - or
 * takes back the draft it left alone, where the reader has gone on and the form is
 * another record's by now. Answers whether it was still that record's.
 */
function emptyTheFormOf(form, record) {
  if (form.dataset.writtenFor !== String(record)) {
    forgetDraft(form, String(record));

    return false;
  }

  form.reset();

  return true;
}

/**
 * Decides what stands in each of the two mark slots.
 *
 * The bar has three columns and the outer two mean different things: the left
 * one is the installation, the middle one is the application. They used to
 * share a single drawing and show one of it - so a fresh installation wore the
 * application's mark on the left and had a bare title in the middle, and an
 * installation with a logo had it the other way round. The title lost its mark
 * to a slot that was never about the application.
 *
 * Both are always filled now:
 *
 *   middle  the application's own mark, beside the title, always
 *   left    the uploaded logo, or a chip with QubitDesk's Q where there is none
 *
 * The chip carried the first letter of the configured title while that title
 * was the installation's whole name. Every installation is called QubitDesk now
 * and the title only follows it, so the first letter of the title was a letter
 * of the addition - an H beside QubitDesk | htp.net - and the chip carries the
 * name's own initial instead. It still never reads as a picture that failed to
 * load, which is what a generic glyph would.
 */
function showBrandMark(ownLogo) {
  const mark = $('#brand-mark');

  // The attribute rather than the property, because this is an SVG element and
  // `hidden` is defined on HTMLElement: assigning it here creates a property
  // nobody reads and leaves the chip on screen beside the logo that replaced it.
  if (mark) {
    if (ownLogo) mark.setAttribute('hidden', '');
    else mark.removeAttribute('hidden');
  }

  const initial = $('#brand-initial');
  if (initial) initial.textContent = BRAND.charAt(0);
}

/**
 * Whether somebody is part way through filling this form in.
 *
 * Every screen in this application is refilled from the server by loaders that
 * run for reasons having nothing to do with the person in front of them: a
 * language chosen, a neighbouring card saved, a directory synchronised. Each of
 * those refills every form on the way past, and anything typed and not yet saved
 * was replaced by the server's copy without a word.
 *
 * It is not a rare window either. Choosing a language reloads every screen, so
 * an administrator half way through a database connection who switched to German
 * to read a label lost the lot - and the form that came back looked like one
 * nobody had touched, so there was nothing to notice.
 *
 * Somebody who has started typing is answering a question, and the server's copy
 * is what they are answering it against. Replacing their answer with it
 * mid-sentence is the one thing a background refresh must not do. So a form that
 * has been changed and not saved is left alone until it is.
 */
function beingEdited(form) {
  return form?.dataset.editing === 'yes';
}

/** The forms a person has pressed, typed, pasted or dropped something in; see watchForEditing. */
const handledForms = new WeakSet();

/**
 * Notices that somebody has started filling a form in.
 *
 * Both events, because they cover different fields: input is typing, and change
 * is what a picker, a checkbox and a file field report. Only what a person did -
 * setting a value from script fires neither, which is exactly the distinction
 * this rests on, and is why the loaders can go on filling forms nobody has
 * touched.
 */
function watchForEditing(form) {
  // What a person does in a form before changing anything in it.
  for (const event of ['keydown', 'pointerdown', 'paste', 'drop', 'compositionstart']) {
    form.addEventListener(event, () => handledForms.add(form), true);
  }

  for (const event of ['input', 'change']) {
    form.addEventListener(event, (e) => {
      // Unless the control only decides what the form shows. The appearance
      // card's language chooser is one: it swaps which language's words are in
      // the boxes, and looking at a translation is not writing one - a card
      // somebody glanced at would otherwise stop following the server for as
      // long as they left the screen open.
      if (e.target?.dataset?.notAnEdit !== undefined) return;

      // Nor when the browser filled the form in itself. Firefox's password
      // manager puts the saved sign-in into every pair of a text field and a
      // password field the moment the page loads, and announces it as typing is
      // announced - so the directory, provider and database cards counted as
      // being filled in, their loaders left them alone, and after every reload
      // they showed nothing that was saved but the sign-in's address in one box.
      // What the browser does is trusted and comes with no key, press, paste or
      // drop first; what a script announces - a restored draft - is not trusted,
      // and counts as it always did.
      if (e.isTrusted && !handledForms.has(form)) return;

      form.dataset.editing = 'yes';

      // And written down, so a reload does not take it. Here rather than on the
      // way out of the page: a tab that is closed by the browser, by a crash or
      // by a machine going to sleep never runs anything on the way out.
      rememberDraft(form);
    });
  }

  // Discarding is finishing too: a form put back to what it was holds nothing
  // worth protecting, and nothing worth carrying across a load - nor a record.
  form.addEventListener('reset', () => {
    delete form.dataset.editing;
    filledWith.delete(form);
    forgetDraft(form);
  });
}

/**
 * Puts the browser's own refusals of a field into the screen's language.
 *
 * The forms state their rules in the markup - required, a minimum, a maximum, a
 * length, an address - and the browser holds a form to them before anything is
 * sent, in its own words: on a German screen in an English browser, "Value must
 * be less than or equal to 24." Each refusal is written here instead, from the
 * same rule, in the language the screen is in.
 *
 * A refusal set this way makes a field invalid until it is taken back, which is
 * the part to be careful with. It is taken back when the value changes, when a
 * form is reset, and before every attempt to send one - because a value the
 * script puts in raises no event, and the field would go on refusing a figure its
 * own rule accepts.
 */
function wireValidityMessages() {
  // Captured, because invalid does not bubble.
  document.addEventListener('invalid', (event) => {
    const field = event.target;
    if (typeof field.setCustomValidity !== 'function') return;

    field.setCustomValidity('');

    const message = validityMessage(field);
    if (message) field.setCustomValidity(message);
  }, true);

  const takeBack = (field) => {
    if (typeof field?.setCustomValidity === 'function') field.setCustomValidity('');
  };

  for (const type of ['input', 'change']) {
    document.addEventListener(type, (event) => takeBack(event.target), true);
  }

  document.addEventListener('reset', (event) => {
    for (const field of event.target.elements ?? []) takeBack(field);
  }, true);

  // A button's click comes before its form is checked - Enter in a field presses
  // the form's button too - so the fields are checked afresh, by their own rules.
  document.addEventListener('click', (event) => {
    const form = event.target.closest?.('button, input[type="submit"]')?.form;

    for (const field of form?.elements ?? []) takeBack(field);
  }, true);
}

/**
 * HOURS_PATTERN is what a calendar's box for a weekday takes: stretches such as
 * 08:00–12:00, either kind of dash, apart by commas, or nothing for a day off.
 * The dash is escaped because the browser reads a pattern in its v mode, where
 * an unescaped one in a class is no pattern at all - and an unreadable pattern
 * is ignored, which would let anything through.
 */
const HOURS_PATTERN = '\\d{2}:\\d{2}\\s*[\\-–]\\s*\\d{2}:\\d{2}(\\s*,\\s*\\d{2}:\\d{2}\\s*[\\-–]\\s*\\d{2}:\\d{2})*';

/**
 * What each pattern a field is held to asks for, in words. The browser can only
 * call a pattern "the requested format", which says nothing about what to type,
 * and says it in its own language rather than the screen's - so every pattern
 * the markup uses is named here, and TestEveryPatternSaysWhatItAsksFor fails on
 * one that is not.
 */
const PATTERN_MESSAGES = {
  [HOURS_PATTERN]: () => t('calendar.hoursFormat', 'Write the hours as 08:00–12:00, 13:00–17:00.'),
  '[0-9]{6}': () => t('valid.code', 'Please enter the six digits your authenticator app shows.'),
  '[0-9]{2}:[0-9]{2}( *, *[0-9]{2}:[0-9]{2})*': () => t('plan.timesFormat', 'Write the times as 08:00, 12:30.'),
  // A web address as the server takes it: the browser's url type also takes
  // mailto: and ftp:, which the server refuses.
  'https?://.+': () => t('valid.httpUrl', 'Please enter an address beginning with http:// or https://.'),
  [LINK_PATTERN]: () => t('valid.linkAddress', 'Please enter an address beginning with http://, https://, mailto: or tel:.'),
  '.*%s.*': () => t('valid.userFilter', 'Please put %s where the login name goes.'),
  // A dynamic field's name, as model.ValidFieldName takes it.
  '[A-Za-z][A-Za-z0-9]*': () => t('valid.fieldName', 'Please use letters and digits only, beginning with a letter.'),
};

/** What a field's rule says about its value, or nothing where it has no objection. */
function validityMessage(field) {
  const { validity } = field;
  const limit = (value) => (field.type === 'date' ? fmtDate(value) : Number(value));

  if (validity.valueMissing) return t('valid.required', 'Please fill in this field.');
  if (validity.badInput) return t('valid.number', 'Please enter a number.');
  if (validity.typeMismatch && field.type === 'email') return t('valid.email', 'Please enter an email address.');
  if (validity.typeMismatch && field.type === 'url') return t('valid.url', 'Please enter a web address.');

  // Before the lengths: a pattern says the whole of what the field takes, and
  // "at least 6 characters" is true of a code and less use than what the six are.
  if (validity.patternMismatch && PATTERN_MESSAGES[field.getAttribute('pattern')]) {
    return PATTERN_MESSAGES[field.getAttribute('pattern')]();
  }

  if (validity.rangeUnderflow) return fillIn(t('valid.min', 'At least {0}.'), [limit(field.min)]);
  if (validity.rangeOverflow) return fillIn(t('valid.max', 'At most {0}.'), [limit(field.max)]);
  if (validity.tooLong) return fillIn(t('valid.maxLength', 'At most {0} characters.'), [field.maxLength]);
  if (validity.tooShort) return fillIn(t('valid.minLength', 'At least {0} characters.'), [field.minLength]);

  // The steps that are left are the server's: whole numbers, and a rate in the
  // hundredths it is kept in.
  if (validity.stepMismatch) {
    return Number(field.step) === 1
      ? t('valid.wholeNumber', 'Please enter a whole number.')
      : fillIn(t('valid.step', 'In steps of {0}.'), [Number(field.step)]);
  }

  // Whatever a later browser checks: its own words are better than a wrong
  // sentence of ours.
  return '';
}

/**
 * Saves a form, and stops protecting what is in it once the save has landed.
 *
 * The same as mutate, with the one thing every form that is refilled from the
 * server has to do afterwards. Cleared here rather than when the form is
 * submitted, because a refused save is not finished: the values stay on screen
 * beside the complaint about them, and they are still the reader's to correct.
 *
 * Before `after` rather than after it, because `after` is where the reload is -
 * and the whole point of clearing is that this reload may fill the form again.
 */
function saveForm(form, fn, successMessage, after) {
  return mutate(fn, successMessage, async (result) => {
    if (form) delete form.dataset.editing;

    // The draft with it: what it held is on the server now, so keeping it would
    // only mean putting yesterday's copy back over today's on the next load.
    forgetDraft(form);

    if (after) await after(result);
  });
}

/** Reads a form into a plain object, dropping empty optional fields. */
function formData(form) {
  const out = {};
  for (const [key, raw] of new FormData(form).entries()) {
    const value = typeof raw === 'string' ? raw.trim() : raw;
    if (value !== '') out[key] = value;
  }
  return out;
}

/**
 * Makes every date field read and accept the reader's own convention.
 *
 * <input type="date"> renders in the *browser's* UI language and ignores the
 * page entirely - measured in Chrome 151 with the same value in three inputs,
 * one of them carrying lang="de-DE" itself: started with --lang=en-US all three
 * read 08/12/2026, with --lang=de-DE all three read 12.08.2026. So an English
 * screen on a German machine asked for a date as TT.MM.JJJJ, and a German screen
 * on an English one asked American-first.
 *
 * The native field is kept rather than replaced. It is what a phone turns into a
 * date wheel and what a screen reader already knows how to announce, and writing
 * a calendar that does both of those as well as the browser does is not a trade
 * worth making for a format string. It becomes the picker: off-screen, opened by
 * the button beside the field, and its value is still the value.
 *
 * What is added is the part that was wrong - a text field, written and read in
 * the reader's own convention. Typing is honoured, because a date field somebody
 * cannot type into is worse than one in the wrong order.
 *
 * The named element stays the native one, so every form read, every
 * form.elements lookup and every getElementById keeps working unchanged. Setting
 * one from code goes through setDateField.
 *
 * Unless they are `kept`, the fields are drawn once and whoever put them there
 * draws them anew in another language: a field drawn anew with its form would
 * otherwise be kept beside every one that was drawn before it, for good.
 */
function enhanceDateFields(root = document, { kept = true } = {}) {
  for (const native of $$('input[type="date"]', root)) {
    if (native.dataset.enhanced) continue;

    native.dataset.enhanced = '1';
    native.classList.add('date-native');
    native.tabIndex = -1;
    native.setAttribute('aria-hidden', 'true');

    const shown = el('input', {
      type: 'text',
      class: 'date-shown',
      // A date is digits and separators; on a phone this is the difference
      // between the number pad and the whole keyboard.
      inputmode: 'numeric',
      autocomplete: 'off',
      spellcheck: 'false',
    });

    const open = el('button', {
      type: 'button',
      class: 'date-open',
      tabindex: '-1',
      'aria-hidden': 'true',
    });

    open.append(calendarIcon());

    const wrap = el('span', { class: 'date-wrap' });
    native.replaceWith(wrap);
    wrap.append(shown, native, open);

    if (native.required) shown.required = true;

    // A moment's time stands beside its day under the same label, which names the first box alone.
    const time = wrap.closest('label')?.querySelector('input[type="time"]');

    const draw = () => {
      const called = dateFieldLabel(wrap);

      shown.value = native.value ? fmtDate(native.value) : '';
      shown.placeholder = datePattern();
      shown.setAttribute('aria-label', called);
      time?.setAttribute('aria-label', fillIn(t('field.timeOf', '{0}, time'), [called]));
    };

    native.addEventListener('change', draw);
    native.addEventListener('input', draw);

    // Typed by hand. Parsed on every keystroke so a complete date takes effect
    // at once, and left alone while it is still half-written.
    shown.addEventListener('input', () => {
      const iso = parseTypedDate(shown.value);
      if (iso !== null) native.value = iso;
      else if (shown.value.trim() === '') native.value = '';
    });

    // On the way out, the box is made to agree with what is stored - so half a
    // date, or one nobody could parse, does not sit there looking accepted.
    shown.addEventListener('blur', draw);

    const showPicker = () => {
      if (typeof native.showPicker !== 'function') return;

      try {
        native.showPicker();
      } catch {
        // Chrome throws without a user gesture. Not worth a message: typing
        // still works, which is why this is a text field.
      }
    };

    // mousedown rather than click: focus would move first and close the picker
    // in the same breath.
    open.addEventListener('mousedown', (event) => {
      event.preventDefault();
      shown.focus();
      showPicker();
    });

    // The keyboard way in, on the field itself - the button is out of the tab
    // order because it would double every date field's stops for no gain.
    shown.addEventListener('keydown', (event) => {
      if (event.key === 'ArrowDown' && (event.altKey || event.metaKey)) {
        event.preventDefault();
        showPicker();
      }
    });

    // Drawn now and again whenever the language changes, like everything else
    // written into the page rather than translated in it - and kept across a
    // sign-out with the installation's own draws, because a date field holds
    // nothing of an account's and outlives all of them. Forgotten with the
    // account's draws, every field nobody had touched went on reading in the
    // convention of the language before the sign-out.
    //
    // Numbered rather than keyed on the registry's size, which shrinks whenever
    // a draw is forgotten and would hand the next field a key already in use.
    if (kept) {
      dateFieldsDrawn += 1;
      redrawable(`dateField:${dateFieldsDrawn}`, draw, { installation: true });
    } else {
      draw();
    }
  }
}

/** How many date fields have been given a drawing; it names the next one's. */
let dateFieldsDrawn = 0;

/** The pattern a date is written in here, as a placeholder. */
function datePattern() {
  // Read off a date whose parts cannot be mistaken for one another, so the order
  // and the separators come from the locale rather than from a guess.
  return new Intl.DateTimeFormat(activeLocale(), {
    day: '2-digit', month: '2-digit', year: 'numeric', timeZone: 'UTC',
  }).formatToParts(new Date(Date.UTC(2026, 10, 22))).map((part) => {
    if (part.type === 'day') return t('date.day', 'DD');
    if (part.type === 'month') return t('date.month', 'MM');
    if (part.type === 'year') return t('date.year', 'YYYY');

    return part.value;
  }).join('');
}

/** Which of day, month and year comes first, second and third here. */
function dateOrder() {
  return new Intl.DateTimeFormat(activeLocale(), {
    day: '2-digit', month: '2-digit', year: 'numeric', timeZone: 'UTC',
  }).formatToParts(new Date(Date.UTC(2026, 10, 22)))
    .filter((part) => ['day', 'month', 'year'].includes(part.type))
    .map((part) => part.type);
}

/**
 * A text that begins with a date - a day, a moment, or the first day of a
 * period - as a number that sorts by it; null for any other text. A twelve-hour
 * clock's afternoon counts as the afternoon.
 */
function dateKey(text, order) {
  const match = text.match(/^(\d{1,4})\D{1,3}(\d{1,4})\D{1,3}(\d{1,4})(?:\D{1,3}(\d{1,2})[:.](\d{2}))?/);
  if (!match) return null;

  const part = Object.fromEntries(order.map((name, i) => [name, Number(match[i + 1])]));

  if (!(part.year >= 1000 && part.month >= 1 && part.month <= 12 && part.day >= 1 && part.day <= 31)) {
    return null;
  }

  let hour = Number(match[4] ?? 0);

  if (/\bpm\b/i.test(text) && hour < 12) hour += 12;
  if (/\bam\b/i.test(text) && hour === 12) hour = 0;

  return ((part.year * 100 + part.month) * 100 + part.day) * 10000 + hour * 100 + Number(match[5] ?? 0);
}

/**
 * The characters this reader groups thousands and marks decimals with, and the
 * word fmtHours writes after an hour for them.
 */
function numberSeparators() {
  const parts = new Intl.NumberFormat(activeLocale()).formatToParts(12345.6);

  return {
    group: parts.find((part) => part.type === 'group')?.value ?? ',',
    decimal: parts.find((part) => part.type === 'decimal')?.value ?? '.',
    hours: t('unit.hours', 'h'),
  };
}

/**
 * A figure as this reader writes it - signed, with a currency, an hour or a
 * per cent beside it - as a number; null for anything that is not one.
 *
 * An hour in the reader's own word as well as "h": German writes "Std.", and
 * every German hour was text - a column of balances sorted with a deficit of
 * four hours after one of one and a half, and a workbook that could not add
 * its hours up.
 */
function numberKey(text, { group, decimal, hours = '' }) {
  const bare = hours && text.endsWith(` ${hours}`) ? text.slice(0, -hours.length - 1) : text;
  const match = bare.match(/^([+\-−]?)\s*\p{Sc}?\s*(\d[\d\s  .,']*?)\s*(?:h|%|\p{Sc}|[A-Z]{3})?$/u);
  if (!match) return null;

  const value = Number(match[2].replace(/[\s  ']/g, '').split(group).join('').replace(decimal, '.'));
  if (!Number.isFinite(value)) return null;

  return match[1] === '-' || match[1] === '−' ? -value : value;
}

/** The words fmtFileSize ends a size with for this reader, and the bytes each stands for. */
function sizeUnits() {
  return new Map([['kilobyte', 1024], ['megabyte', 1024 * 1024]].map(([unit, bytes]) => [
    new Intl.NumberFormat(activeLocale(), { style: 'unit', unit }).formatToParts(1)
      .find((part) => part.type === 'unit')?.value,
    bytes,
  ]));
}

/**
 * A file size as fmtFileSize writes it - 900 kB, 1,5 MB - as the bytes it
 * stands for; null for anything else. As text, or as its figure alone, a
 * backup of 900 kB came after one of 12 MB.
 *
 * For sorting only, never for numberKey: a workbook keeps the figure the reader
 * was shown, and a count of bytes is not one.
 */
function sizeKey(text, separators, units) {
  const match = text.match(/^(.*\d)\s*(\p{L}+)$/u);
  const bytes = match && units.get(match[2]);
  if (!bytes) return null;

  const figure = numberKey(match[1], separators);

  return figure === null ? null : figure * bytes;
}

/**
 * The headings a table can be sorted by: every heading of a column of data in
 * a table paged here, and in a table paged on the server the ones that name
 * the server's word for their column with data-sort - the server can only
 * sort by what it keeps.
 */
function sortableHeadings(table, pager) {
  return cellsOf(table.tHead?.rows[0] ?? {})
    .map((heading, column) => ({ heading, column }))
    .filter(({ heading }) => !heading.classList.contains('actions')
      && (pager.server ? Boolean(heading.dataset.sort) : heading.textContent.trim() !== ''));
}

/**
 * Makes a table's headings sort it, once, and says on each which way it sorts.
 *
 * A press sorts ascending, the next descending, the third goes back to the
 * list's own order. The button covers its heading, so the whole cell is what is
 * pressed, and carries no text of its own: what a heading says is read for a
 * document and for the filter's label, and an arrow there would be read too.
 */
function drawSortHeadings(table, pager) {
  for (const { heading, column } of sortableHeadings(table, pager)) {
    // Asked of the button rather than of a mark beside it: a heading the script
    // writes itself - a weekday's name over a schedule - is written with
    // textContent, which takes the button with it and leaves the mark behind.
    if (!heading.querySelector(':scope > .sort-toggle')) {
      heading.classList.add('sortable');
      heading.append(el('button', {
        type: 'button',
        class: 'sort-toggle',
        // The table's pager as it is at the press, never the one this button
        // was made beside: a sign-out forgets every pager and keeps the
        // buttons, and the forgotten one still holds the last account's rows.
        onclick: () => {
          const now = pagerOf(table);

          turnPage(table, now, () => {
            const current = now.sort?.column === column ? now.sort : null;

            now.sort = !current ? { column, key: heading.dataset.sort ?? '', descending: false }
              : current.descending ? null
                : { ...current, descending: true };
            now.page = 0;
          });
        },
      }));
    }

    const sorted = pager.sort?.column === column;

    if (sorted) heading.setAttribute('aria-sort', pager.sort.descending ? 'descending' : 'ascending');
    else heading.removeAttribute('aria-sort');

    heading.querySelector('.sort-toggle').setAttribute('aria-label',
      fillIn(t('pager.sortBy', 'Sort by {0}'), [heading.textContent.trim()]));
  }
}

/**
 * What a server-paged table is sorted by, as the server's parameters: its
 * column's word and the direction, or nothing for the list's own order. A
 * heading marked data-sort-turned stands for a column the server counts the
 * other way round than it is read.
 */
function serverSort(table) {
  const sort = pagerOf(table).sort;
  if (!sort) return null;

  const turned = cellsOf(table.tHead.rows[0])[sort.column].hasAttribute('data-sort-turned');

  return { sort: sort.key, order: sort.descending === turned ? 'asc' : 'desc' };
}

/**
 * Sorts a server-paged table by the heading that stands for an order, as serverSort
 * says one, and answers whether there is a heading for it. Where there is none the
 * table is in the list's own order.
 */
function sortLike(table, key, falling) {
  const headings = cellsOf(table.tHead.rows[0]);
  const column = headings.findIndex((heading) => heading.dataset.sort === key);

  pagerOf(table).sort = column < 0 ? null
    : { column, key, descending: falling !== headings[column].hasAttribute('data-sort-turned') };

  return column >= 0;
}

/**
 * Draws the page a browser-paged table is on.
 *
 * A changed search, filter, page or page size unticks every row first. A
 * selection that outlived the page it was made on would delete rows nobody can
 * see, which is the reason a reload drops one too.
 */
function showPage(table, pager) {
  // Short again - most of a list deleted - leaves nothing narrowed behind a
  // search box that is about to disappear.
  if (!pagesAtAll(pager)) {
    pager.query = '';
    pager.choice = '';
    pager.page = 0;

    const search = pager.tools?.querySelector('.pager-query');
    if (search) search.value = '';
  }

  // A filter value the reloaded rows no longer hold - the last account of a
  // role deleted - would narrow the list to nothing under a choice that is not
  // offered any more.
  if (pager.choice && !filterValuesOf(table, pager).includes(pager.choice)) pager.choice = '';

  const matching = listedRows(table, pager);
  const pages = Math.max(1, Math.ceil(matching.length / pager.size));

  pager.page = Math.min(pager.page, pages - 1);

  const shown = pagesAtAll(pager)
    ? matching.slice(pager.page * pager.size, (pager.page + 1) * pager.size)
    : matching;

  layLines(table.tBodies[0], shown, {
    columns: pager.columnCount,
    nothing: pager.rows.length === 0 ? pager.emptyText : t('pager.none', 'Nothing in this list matches.'),
    held: pager.rows,
  });
  drawPager(table, pager, matching.length);

  // After the rows are in, for the reason fillTable gives.
  if (bulkBarOf(table)) refreshBulkBar(table);
}

/** Unticks every row a table holds, on every page. */
function untickAll(pager) {
  for (const row of pager.rows) {
    for (const box of row.querySelectorAll?.('.row-pick') ?? []) box.checked = false;
  }
}

/** Moves a table to another page, page size, search or filter. */
function turnPage(table, pager, change) {
  change();

  if (pager.server) {
    SERVER_PAGE_LOADERS[table.id]?.();

    return;
  }

  untickAll(pager);
  showPage(table, pager);
  requestAnimationFrame(() => fitOrClaim(table));
}

/**
 * Turns a list to the page that one of its lines stands on. A search or a filter
 * that leaves the line out is taken back.
 */
function turnToLine(table, line) {
  const pager = pagerOf(table);

  turnPage(table, pager, () => {
    if (!listedRows(table, pager).includes(line)) {
      pager.query = '';
      pager.choice = '';
      $('.pager-query', pager.tools).value = '';
    }

    pager.page = Math.floor(listedRows(table, pager).indexOf(line) / pager.size);
  });
}

/**
 * The part of a server-paged table to fetch: how many rows to skip and how
 * many to ask for.
 */
function pageWindow(table) {
  const pager = pagerOf(table);

  return { offset: pager.page * pager.size, limit: pager.size };
}

/**
 * The part of a server-paged table to fetch, added to a list's query, for a
 * list the server counts in pages rather than rows: how many rows a page holds,
 * and which page, from one. The change log reads the offset itself.
 */
function serverPageQuery(table, query = new URLSearchParams()) {
  const { offset, limit } = pageWindow(table);

  query.set('limit', String(limit));
  query.set('page', String(offset / limit + 1));

  return query;
}

/**
 * Tells a server-paged table how many rows match altogether, once its page has
 * been drawn. A page that came back empty although rows remain - the last few
 * deleted from the last page - goes back to the page that is now last.
 */
function pagedOnServer(table, total) {
  const pager = pagerOf(table);

  pager.total = total;

  const pages = Math.max(1, Math.ceil(total / pager.size));

  if (pager.page > pages - 1) {
    pager.page = pages - 1;
    SERVER_PAGE_LOADERS[table.id]?.();

    return;
  }

  drawPager(table, pager, total);
}

/** Starts a server-paged table again at its first page, for a changed filter. */
function firstPage(table) {
  pagerOf(table).page = 0;
}

/** How many loads of what each place shows have begun, by the place. */
const loadsBegun = new WeakMap();

/** How many times somebody has signed out of this page. */
let signOuts = 0;

/**
 * beginLoad counts a load of what a place on the screen shows as begun - a list
 * a search fills, the options of a choice, the record a card holds - and hands
 * back whether it is still the newest, for the loader to ask once each answer
 * is in and before it draws anything. A search answers once its typing pauses
 * and a page step at once, and a record opens at a press, so two loads of one
 * place can be under way together, and the older answer arriving last drew
 * itself over the newer one. Nor is a load the newest once somebody has signed
 * out since it began: the server answered whoever asked, and what it drew would
 * fill the places the sign-out had just emptied.
 */
function beginLoad(list) {
  const begun = (loadsBegun.get(list) ?? 0) + 1;
  const asked = signOuts;
  loadsBegun.set(list, begun);

  return () => loadsBegun.get(list) === begun && signOuts === asked;
}

/**
 * dropLoads drops the answer of every load of a place still on its way, for a
 * place put back by hand: what it was asked for is no longer what it shows.
 */
function dropLoads(list) {
  loadsBegun.set(list, (loadsBegun.get(list) ?? 0) + 1);
}

/**
 * Builds a table's controls the first time it is long enough to need them, and
 * writes every word on them each time it is drawn - written once, they kept the
 * language they were made in.
 */
function drawPager(table, pager, matched) {
  const long = pagesAtAll(pager);

  // Every table sorts, however short: ten rows are still easier to read in the
  // order somebody is looking for.
  drawSortHeadings(table, pager);

  if (long) ensurePagerControls(table, pager);

  const anchor = tableAnchor(table);

  if (anchor !== table) {
    anchor.classList.toggle('paged', long);
    markScrollEdge(anchor);
  }

  if (pager.tools) {
    pager.tools.hidden = !long;

    const search = pager.tools.querySelector('.pager-query');
    search.setAttribute('placeholder', t('pager.searchHint', 'a name, a word, a date'));
    pager.tools.querySelector('.pager-query-label').textContent = t('pager.search', 'Search this list');

    const choice = pager.tools.querySelector('.pager-choice');
    if (choice) drawFilterChoices(table, pager, choice);
  }

  if (!pager.nav) return;

  pager.nav.hidden = !long;
  if (!long) return;

  const pages = Math.max(1, Math.ceil(matched / pager.size));
  const first = matched === 0 ? 0 : pager.page * pager.size + 1;
  const last = Math.min(matched, (pager.page + 1) * pager.size);
  const count = (n) => new Intl.NumberFormat(activeLocale()).format(n);

  pager.nav.querySelector('.pager-size-label').textContent = t('pager.size', 'Per page');
  pager.nav.querySelector('.pager-range').textContent = fillIn(t('pager.range', '{0}–{1} of {2}'),
    [count(first), count(last), count(matched)]);
  pager.nav.querySelector('.pager-page').textContent = fillIn(t('pager.page', 'Page {0} of {1}'),
    [count(pager.page + 1), count(pages)]);
  pager.nav.querySelector('.pager-size').value = String(pager.size);

  // One page has nowhere to step to. The size stays, which is how somebody who
  // wants fewer rows at a time asks for them, and so does the count.
  pager.nav.querySelector('.pager-buttons').hidden = pages <= 1;

  const buttons = {
    first: [t('pager.first', 'First page'), pager.page === 0],
    previous: [t('pager.previous', 'Previous page'), pager.page === 0],
    next: [t('pager.next', 'Next page'), pager.page >= pages - 1],
    last: [t('pager.last', 'Last page'), pager.page >= pages - 1],
  };

  for (const [which, [label, off]] of Object.entries(buttons)) {
    const button = pager.nav.querySelector(`[data-page="${which}"]`);

    button.setAttribute('aria-label', label);
    button.title = label;
    button.disabled = off;
  }

  fitThePager(pager.nav);
}

/**
 * The search above a table and the pages below it.
 *
 * The search goes above the selection bar and the bar above the table, so what
 * narrows the list, what acts on it and the list itself read in that order. A
 * table whose rows live on the server has no search here: its own form is
 * where it is searched.
 */
function ensurePagerControls(table, pager) {
  const anchor = tableAnchor(table);
  if (!anchor.parentElement) return;

  if (!pager.tools && !pager.server) {
    const search = el('input', {
      type: 'search',
      class: 'pager-query',
      autocomplete: 'off',
      oninput: (event) => turnPage(table, pager, () => {
        pager.query = folded(event.target.value.trim());
        pager.page = 0;
      }),
    });

    const column = filterColumnOf(table);
    const choice = column < 0 ? null : el('select', {
      class: 'pager-choice',
      onchange: (event) => turnPage(table, pager, () => {
        pager.choice = event.target.value;
        pager.page = 0;
      }),
    });

    pager.tools = el('div', { class: 'list-tools' },
      el('label', {}, el('span', { class: 'pager-query-label' }), search),
      choice ? el('label', {}, el('span', { class: 'pager-choice-label' }), choice) : null);

    anchor.before(pager.tools);
    markShortcutKeys(pager.tools);
  }

  if (!pager.nav) {
    const step = (which, sign) => el('button', {
      type: 'button',
      class: 'secondary',
      'data-page': which,
      text: sign,
      onclick: () => turnPage(table, pager, () => {
        const pages = Math.max(1, Math.ceil((pager.server ? pager.total
          : matchingRows(table, pager).length) / pager.size));

        pager.page = {
          first: 0,
          previous: Math.max(0, pager.page - 1),
          next: Math.min(pages - 1, pager.page + 1),
          last: pages - 1,
        }[which];
      }),
    });

    const size = el('select', {
      class: 'pager-size',
      onchange: (event) => turnPage(table, pager, () => {
        pager.size = Number(event.target.value);
        pager.page = 0;

        rememberHere(`pagesize_${table.id}`, String(pager.size));
      }),
    }, ...PAGE_SIZES.map((n) => el('option', { value: String(n), text: String(n) })));

    pager.nav = el('div', { class: 'pager' },
      el('label', {}, el('span', { class: 'pager-size-label' }), size),
      el('span', { class: 'pager-range muted' }),
      el('span', { class: 'pager-buttons' },
        step('first', '«'), step('previous', '‹'),
        el('span', { class: 'pager-page' }),
        step('next', '›'), step('last', '»')));

    anchor.after(pager.nav);
    pagerUnder.set(anchor, pager.nav);
    pagerFitWatch().observe(anchor);

    // The fading edge follows the box: scrolled, shown on a tab that hid it, or
    // narrowed with the window. Once per box, which outlives the controls a
    // sign-out takes away.
    if (anchor !== table && !watchedEdges.has(anchor)) {
      watchedEdges.add(anchor);
      anchor.addEventListener('scroll', () => markScrollEdge(anchor), { passive: true });
      scrollEdgeWatch().observe(anchor);
    }
  }
}

/** Says whether a long table's box holds more rows below what it shows. */
function markScrollEdge(box) {
  box.classList.toggle('more-below',
    box.classList.contains('paged') && box.scrollTop + box.clientHeight < box.scrollHeight - 1);
}

/** The boxes whose edge is already followed. */
const watchedEdges = new WeakSet();

let scrollEdges = null;

/** The one observer that marks a box's edge again when the box changes size. */
function scrollEdgeWatch() {
  scrollEdges ??= new ResizeObserver((changed) => {
    for (const { target } of changed) markScrollEdge(target);
  });

  return scrollEdges;
}

/**
 * Puts a pager's page on a line of its own above the steps between pages where
 * the steps and the page do not fit on one line, and leaves them one row where
 * they do.
 *
 * The row stands at the pager's right, so a row wider than the pager ran out
 * past its left edge, where nothing scrolls: on a telephone 320 pixels wide the
 * first step stood half off the screen. Measured rather than given a width, as
 * the bar is - the room the row needs depends on the language, the face and how
 * many pages there are to count - and always measured on one line, so the
 * answer cannot feed itself.
 */
function fitThePager(nav) {
  const row = nav.querySelector('.pager-buttons');
  if (!row) return;

  row.classList.remove('stacked');

  if (!row.hidden && row.getBoundingClientRect().width > nav.clientWidth + 0.5) row.classList.add('stacked');
}

/** The pager under each box, for the observer that fits it. */
const pagerUnder = new WeakMap();

let pagerFits = null;

/**
 * The one observer that fits a pager again when the box above it changes size:
 * the window narrowed, or the tab it stands on shown. The box rather than the
 * pager, because fitting changes the pager's height: an observer of the pager
 * that fitted it in its own turn would set off the browser's "loop completed
 * with undelivered notifications" error, and one that waited for the next frame
 * left the row off the screen for that frame - measured, both.
 */
function pagerFitWatch() {
  pagerFits ??= new ResizeObserver((changed) => {
    for (const { target } of changed) {
      const nav = pagerUnder.get(target);
      if (nav) fitThePager(nav);
    }
  });

  return pagerFits;
}

/**
 * Fills a table's filter with the values its column holds now, keeping the one
 * chosen while it is still among them.
 */
function drawFilterChoices(table, pager, choice) {
  const heading = cellsOf(table.tHead.rows[0])[filterColumnOf(table)];

  pager.tools.querySelector('.pager-choice-label').textContent = heading?.textContent.trim() ?? '';
  choice.replaceChildren(
    el('option', { value: '', text: t('pager.all', 'All') }),
    ...filterValuesOf(table, pager).map((value) => el('option', { value, text: value })));
  choice.value = pager.choice;
}

/** The values a table's filter column holds, each once, in the reader's order. */
function filterValuesOf(table, pager) {
  const column = filterColumnOf(table);
  if (column < 0) return [];

  const collator = new Intl.Collator(activeLocale(), { numeric: true, sensitivity: 'base' });

  return [...new Set(pager.rows.map((row) => filterValueOf(row, column)))]
    .filter(Boolean)
    .sort(collator.compare);
}

/** Forgets a table's search, filter, order and page. */
function forgetPager(table) {
  const pager = pagers.get(table);
  if (!pager) return;

  pager.tools?.remove();
  pager.nav?.remove();
  tableAnchor(table).classList.remove('paged', 'more-below');
  for (const heading of $$('th[aria-sort]', table)) heading.removeAttribute('aria-sort');

  pagers.delete(table);
}

/** Forgets that of every table for whoever signs in next: what somebody searched for is theirs. */
function forgetPagers() {
  for (const table of pagers.keys()) forgetPager(table);
}

/** Empties a table, with what is folded out in it, and forgets what was asked of it. */
function emptyTheList(table) {
  for (const line of [...outUnder(table.getAttribute('id')).keys()]) foldAway(table.getAttribute('id'), line);
  table.tBodies[0].replaceChildren();
  forgetPager(table);
}

/**
 * What a table's bars stand beside: the box it scrolls in, or the table itself
 * where it stands in its card directly.
 *
 * Never simply the table's parent. The backup table had no box, so its parent
 * was the card, and a bar put above the parent stood between two cards on the
 * page's background, with nothing beside it saying which list it counted.
 */
function tableAnchor(table) {
  const wrap = table.parentElement;

  return wrap && wrap.classList.contains('table-wrap') ? wrap : table;
}

/**
 * Reads a date somebody typed, in the order this locale writes them.
 *
 * Null for anything incomplete, which is what leaves a half-typed date alone
 * instead of storing a guess at it.
 */
function parseTypedDate(text) {
  const groups = String(text).match(/\d+/g);
  if (!groups || groups.length < 3) return null;

  const order = dateOrder();
  const read = {};
  order.forEach((type, index) => { read[type] = groups[index]; });

  // A two-digit year is ambiguous and this is not the place to decide it.
  if (!read.year || read.year.length !== 4) return null;

  const year = Number(read.year);
  const month = Number(read.month);
  const day = Number(read.day);

  if (!year || !month || !day) return null;

  // Round-tripped through a real date, so the thirtieth of February is refused
  // rather than silently becoming the second of March.
  const at = new Date(Date.UTC(year, month - 1, day));
  if (at.getUTCFullYear() !== year || at.getUTCMonth() !== month - 1
    || at.getUTCDate() !== day) {
    return null;
  }

  return `${String(year).padStart(4, '0')}-${String(month).padStart(2, '0')}`
    + `-${String(day).padStart(2, '0')}`;
}

/** What to call a date field to a screen reader, taken from its own label. */
function dateFieldLabel(wrap) {
  const label = wrap.closest('label');
  const text = label ? leadingText(label).trim() : '';

  return text || t('field.date', 'Date');
}

/** Sets a date field from code, so both halves of it agree. */
function setDateField(native, iso) {
  if (!native) return;

  native.value = iso ?? '';
  native.dispatchEvent(new Event('change'));
}

function calendarIcon() {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('width', '18');
  svg.setAttribute('height', '18');
  svg.setAttribute('aria-hidden', 'true');

  const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  path.setAttribute('fill', 'currentColor');
  path.setAttribute('d', 'M7 2v2H5a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2h-2V2h-2v2H9V2H7zm12 7v10H5V9h14z');

  svg.append(path);

  return svg;
}

/** Shows or hides every element that declares a data-perm requirement. */
function applyPermissionVisibility(root = document) {
  for (const node of $$('[data-perm]', root)) {
    node.hidden = !can(...node.dataset.perm.split(','));
  }
}

/**
 * Holds back what cannot be used before the initial password is replaced, and
 * gives it back once it is - asked for by the maintainer on 2026-12-07.
 *
 * An account signing in on the password somebody gave it was offered every place
 * and card its role opens, and each answered with the refusal that the password
 * has to be changed first. What a right gates goes with can(), which holds none
 * meanwhile. This is for what no right gates: the help, whose screen My account
 * stands in for until then, and the cards on My account that are refused (a token)
 * or never filled before the password is replaced (the holidays, the managers, the
 * app) - and any card still showing what the account signed in before had. A card
 * that works before the password is replaced says so with
 * data-before-password; one that does not waits, so a card added later is held back
 * until somebody decides otherwise.
 *
 * Only what is shown is held, and marked as held, so giving it back shows nothing
 * that something else had hidden: a passkey card in a browser without passkeys,
 * the app's card inside the app.
 */
function holdForTheInitialPassword() {
  if (!initialPasswordPending()) {
    for (const node of $$('[data-held-for-password]')) {
      node.hidden = false;
      delete node.dataset.heldForPassword;
    }

    return;
  }

  for (const node of $$('#account-places [data-view="welcome"], #view-settings [data-tab]')) {
    if (node.hidden || 'beforePassword' in node.dataset) continue;

    node.hidden = true;
    node.dataset.heldForPassword = '';
  }
}

// ---------------------------------------------------------------------- i18n

/**
 * What the screen says in each language but English, by language: the
 * dictionaries loaded so far.
 *
 * Each lives in a file of its own, /i18n/<language>.json, which the server hands
 * out from the dictionaries the binary carries - the ones the installer and the
 * Android app read as well - and is fetched the first time its language is
 * spoken. English has none and needs none: it is the source, in the markup and in
 * the fallbacks passed to t(), so a key a dictionary lacks degrades to English
 * rather than to a language nobody asked for.
 */
const dictionaries = { en: {} };

/** The dictionaries on their way, so a language asked for twice is fetched once. */
const fetchingDictionaries = {};

/**
 * Loads a language's dictionary the first time it is spoken.
 *
 * English, and a language this installation does not speak, answer at once with
 * none. One that cannot be fetched - offline, and never fetched before, so the
 * service worker holds no copy of it - is not remembered as empty: the next time
 * the language is spoken it is asked for again.
 */
function loadDictionary(language) {
  if (dictionaries[language]) return Promise.resolve(dictionaries[language]);
  if (!(language in LANGUAGES)) return Promise.resolve(dictionaries.en);

  fetchingDictionaries[language] ??= (async () => {
    try {
      const response = await reach(`/i18n/${encodeURIComponent(language)}.json`);
      if (!response.ok) return dictionaries.en;

      dictionaries[language] = await response.json();

      return dictionaries[language];
    } catch {
      return dictionaries.en;
    } finally {
      delete fetchingDictionaries[language];
    }
  })();

  return fetchingDictionaries[language];
}

/** How many languages have been asked for, so the last one asked draws the screen. */
let languagesAsked = 0;

/**
 * Applies a language to the page.
 *
 * Elements carry their English text in the markup, so a key with no
 * translation - including every key when English itself is selected - leaves
 * the English in place. That is what makes English the fallback rather than
 * merely one more translation.
 *
 * The language's dictionary is loaded first, the first time it is spoken. A
 * second change of language can overtake the first while its dictionary is on
 * the way; the one asked for last draws the screen, and the other stands down
 * when its dictionary arrives rather than drawing the screen in the language
 * just left. Last asked, not the active language: a guard comparing with
 * activeLanguage() would make the argument mean nothing, and a page told to
 * speak German would stay English.
 */
async function applyLanguage(language) {
  const asked = ++languagesAsked;
  const dict = await loadDictionary(language);
  if (asked !== languagesAsked) return;

  document.documentElement.lang = language;

  for (const node of $$('[data-i18n]')) {
    const translated = dict[node.dataset.i18n];
    if (translated === undefined) {
      // Restore the English source from the copy taken on first run.
      if (node.dataset.i18nSource !== undefined) {
        setLeadingText(node, node.dataset.i18nSource);
      }

      continue;
    }

    if (node.dataset.i18nSource === undefined) {
      node.dataset.i18nSource = leadingText(node);
    }

    setLeadingText(node, translated);
  }

  for (const node of $$('[data-i18n-placeholder]')) {
    const translated = dict[node.dataset.i18nPlaceholder];
    if (node.dataset.i18nPlaceholderSource === undefined) {
      node.dataset.i18nPlaceholderSource = node.placeholder;
    }

    node.placeholder = translated ?? node.dataset.i18nPlaceholderSource;
  }

  // The English source kept and put back, as the three above do it. This one
  // only ever assigned, and English has no dictionary - so English is
  // exactly the case where there is nothing to assign, and going to German and
  // back left every one of these in German on an otherwise English page. Only
  // the readers who cannot see the label beside the control were told, and one of
  // the seven is the language picker itself.
  for (const node of $$('[data-i18n-aria]')) {
    if (node.dataset.i18nAriaSource === undefined) {
      node.dataset.i18nAriaSource = node.getAttribute('aria-label') ?? '';
    }

    const words = dict[node.dataset.i18nAria] ?? node.dataset.i18nAriaSource;

    // Still only when there is something to say: an empty aria-label is worse
    // than none, because it names the control as having no name.
    if (words) node.setAttribute('aria-label', words);
  }

  // The tooltip, for an element whose meaning is a picture. A mark on its own
  // says what it is to somebody who already knows it and nothing to anybody
  // else, and pointing at it is how the second group finds out.
  for (const node of $$('[data-i18n-title]')) {
    if (node.dataset.i18nTitleSource === undefined) {
      node.dataset.i18nTitleSource = node.title;
    }

    node.title = dict[node.dataset.i18nTitle] ?? node.dataset.i18nTitleSource;
  }

  redrawAll();
}

/**
 * How to draw each screen that only renders when somebody asks it to.
 *
 * Everything above translates the markup, which is most of the interface and not
 * the part that goes wrong. What goes wrong is what the script has already
 * written into the page: an import preview, a synchronisation's preview, the
 * version check. Those are drawn once, from an answer that arrived once, and
 * nothing translated them again - so switching the language left a screen whose
 * table heading was German beside a total still reading "5.01 h in total". Every
 * key was translated; none of them was looked up a second time.
 *
 * The screens that refreshAll reloads do not need this - they are drawn again
 * from a new request. These are the ones nobody asked to reload, and re-fetching
 * them on a language change would fire requests somebody did not ask for and
 * could fail on a form they have since edited. So the answer is kept and drawn
 * again from what is already in hand.
 *
 * Keyed, so a second answer for the same screen replaces the first rather than
 * accumulating closures over responses nobody can see any more.
 */
const redraws = new Map();

/** The keys of the draws that belong to the installation; see forgetEveryRedraw. */
const installationDraws = new Set();

/**
 * Draws a screen now, and again whenever the language changes.
 *
 * Forgotten when its account signs out, unless it is declared as the
 * installation's - the name and mark the sign-in screen shows, and the page's own
 * date fields.
 */
function redrawable(key, draw, { installation = false } = {}) {
  redraws.set(key, draw);

  if (installation) installationDraws.add(key);
  else installationDraws.delete(key);

  draw();
}

/** Forgets a screen's last answer, for one that has been emptied. */
function stopRedrawing(key) {
  redraws.delete(key);
}

/**
 * Forgets every screen drawn for whoever just signed out.
 *
 * Each draw keeps the answer it was made from, and the sign-out applies the
 * language to the screen it hands back - which redrew them all: the import
 * verdicts went back into the tables just emptied, and stood there for whoever
 * signed in next.
 */
function forgetEveryRedraw() {
  for (const key of [...redraws.keys()]) {
    if (!installationDraws.has(key)) redraws.delete(key);
  }
}

function redrawAll() {
  for (const draw of redraws.values()) draw();

  // The words on a long table's search and pages, for a table no draw above
  // refills: they are written when the table is drawn, and some tables are drawn
  // only when their own data changes.
  for (const [table, pager] of pagers) {
    drawPager(table, pager, pager.server ? pager.total : matchingRows(table, pager).length);
  }

  // The greeting is written entirely by the script and is drawn on arrival
  // rather than by any loader, so nothing else would put it back into the
  // language now in force. Only while it is the screen somebody is looking at:
  // drawing a hidden one costs a request for today's figures that nobody asked
  // for.
  if (me.user && !$('#view-welcome')?.hidden) renderWelcome();
}

/**
 * Reads the label text of a node, ignoring any nested elements.
 *
 * Labels wrap their input, so the text lives in the first text node; using
 * textContent would pull the field's own content in as well. A banner's words
 * are a text node a sentence with a line break between - see
 * breakBannerSentences - and that run is the one text it was written as: read as
 * its first piece, a translation took the place of the first sentence and left
 * the rest of the English after it.
 */
function leadingText(node) {
  const run = leadingRun(node);

  return run.length ? run.map((piece) => piece.nodeValue ?? '').join('') : node.textContent;
}

function setLeadingText(node, value) {
  const [first, ...rest] = leadingRun(node);

  if (!first) {
    node.textContent = value;

    return;
  }

  first.nodeValue = value;
  for (const piece of rest) piece.remove();
}

/** The text a node opens with, and the line breaks between its sentences. */
function leadingRun(node) {
  const run = [];

  if (node.firstChild?.nodeType !== Node.TEXT_NODE) return run;

  for (let at = node.firstChild; at; at = at.nextSibling) {
    if (at.nodeType !== Node.TEXT_NODE && !at.matches?.('br.sentence-break')) break;

    run.push(at);
  }

  return run;
}

/**
 * The language to render in.
 *
 * A signed-in user's stored choice wins. Before anyone has signed in - which
 * is exactly the sign-in screen - the browser's own preference decides, so a
 * first-time visitor is not greeted in a language they may not read.
 *
 * This is the question "which dictionary", so the answer has to be a language
 * this application actually ships words for. For "which conventions to write a
 * date and a figure in", which is a different question with a better answer,
 * see activeLocale.
 */
function activeLanguage() {
  if (me.user?.language) return me.user.language;

  return detectBrowserLanguage();
}

/**
 * The locale to format dates, times and figures with.
 *
 * The same rule in the same order - a chosen language wins, the browser decides
 * otherwise - but the browser's answer is taken whole rather than reduced to a
 * language this application has a dictionary for.
 *
 * That reduction is right for choosing words and wrong for choosing conventions.
 * There is one English dictionary and there is not one English date: an en-GB
 * browser was being formatted as plain "en", which Intl reads as the American
 * order - so the twelfth of August was shown as 08/12/2026 to somebody whose own
 * browser would have written 12/08/2026. Nothing was mistranslated; the date was
 * simply wrong by five months for half the year.
 *
 * Where the two disagree about the language, the chosen one wins outright:
 * picking EN on a German browser is a decision about how this application should
 * read, and a date is part of how it reads.
 *
 * Where they agree about the language, the browser's tag is used, because it is
 * the same answer with a region on it. That case is not an edge: the first
 * sign-in stores the detected language on the account, so an account whose
 * language nobody ever chose looks exactly like one where somebody did. Treating
 * the stored value as a decision there would take the region away permanently,
 * on the strength of a choice that was never made.
 */
function activeLocale() {
  const chosen = me.user?.language;

  if (!chosen) return BROWSER_LOCALE || detectBrowserLanguage();

  if (BROWSER_LOCALE && primarySubtag(BROWSER_LOCALE) === primarySubtag(chosen)) {
    return BROWSER_LOCALE;
  }

  return chosen;
}

/** The language half of a tag: "de" for "de-AT", "de" for "de". */
function primarySubtag(tag) {
  return String(tag).toLowerCase().split('-')[0];
}

/**
 * The browser's own first preference, if Intl can use it.
 *
 * Validated once, here, rather than at each call: an unusable tag makes every
 * Intl constructor throw a RangeError, and a date formatter that throws takes
 * the screen it was rendering with it. Falling back to the language is the same
 * answer as before this existed, which is a worse date and not a broken page.
 */
const BROWSER_LOCALE = (() => {
  const tag = navigator.languages?.[0] ?? navigator.language ?? '';

  try {
    return tag && Intl.getCanonicalLocales(tag).length ? tag : '';
  } catch {
    return '';
  }
})();

/** The language shown when nothing better is known. */
const FALLBACK_LANGUAGE = 'en';

/**
 * Picks the best supported language from the browser's preference list.
 *
 * Only the primary subtag is compared, so "en-GB" and "en-US" both match "en".
 * A browser asking for something this application does not speak gets English,
 * which is the language the markup itself is written in.
 */
function detectBrowserLanguage() {
  const supported = Object.keys(LANGUAGES);
  const preferences = navigator.languages?.length
    ? navigator.languages
    : [navigator.language ?? FALLBACK_LANGUAGE];

  for (const preference of preferences) {
    if (supported.includes(primarySubtag(preference))) return primarySubtag(preference);
  }

  return FALLBACK_LANGUAGE;
}

/**
 * Translates one key for use in code-generated text: in English, the fallback,
 * until the language's dictionary has arrived - which applyLanguage waits for
 * before it draws anything again.
 */
function t(key, fallback) {
  return dictionaries[activeLanguage()]?.[key] ?? fallback;
}

/**
 * Remembers, per account and per browser, that the zone has been offered.
 *
 * An empty stored zone means "follow the instance", which is a real choice - so
 * adopting the browser's zone every time the page loaded would make that choice
 * impossible to keep. The marker is what makes it a one-time suggestion rather
 * than a standing override.
 *
 * The zone only. A language has no "follow the browser" to protect, so it is not
 * kept behind this - see adoptBrowserDefaults.
 */
function adoptionMarker(userID) {
  return `qubitdesk.adopted.${userID}`;
}

/**
 * Writes the browser's zone and language into the account.
 *
 * The browser knows two things the server cannot: which zone the person is
 * actually in, and which language they read. Until this, the language was
 * detected for the current page and thrown away on every load, and the zone was
 * not detected at all - so somebody in Vancouver saw their evening's work land on
 * the instance's tomorrow until they found the setting.
 *
 * The two are not decided the same way, and the difference is the point.
 *
 * A zone is a one-time suggestion. An empty stored zone means "follow the
 * instance", which is a real choice somebody can make and see offered - so
 * adopting the browser's on every load would make it impossible to keep. It is
 * offered once per account per browser and never again, and only when it differs
 * from the instance's, because writing the same value would take the choice away
 * to no effect at all.
 *
 * A language is not. The picker offers no "follow the browser" line, so an
 * account with none stored is not an account that chose anything - it is one
 * nobody has decided for yet, and nothing on screen could put it back. So it is
 * decided on sight, every time it is found undecided: the browser's language
 * where this interface speaks it, English where it does not.
 *
 * Returns whether anything was written, so the caller can read the account back.
 */
async function adoptBrowserDefaults() {
  if (!me.user) return false;

  let adopted = false;

  // The language first, and outside the marker below on purpose. Under it, an
  // adoption that was missed once - storage switched off, or a first sign-in on
  // a browser that had already recorded one for this account - left the account
  // with no language for ever, and its picker blank.
  if (!me.user.language) {
    try {
      await api('/me/language', {
        method: 'PUT',
        body: JSON.stringify({ language: detectBrowserLanguage() }),
      });

      adopted = true;
    } catch {
      // It still reads in the detected language for this page; it is simply not
      // remembered, and the next sign-in asks again.
    }
  }

  const marker = adoptionMarker(me.user.id);

  try {
    if (window.localStorage.getItem(marker)) return adopted;
  } catch {
    // Private browsing, or storage switched off. Suggesting the zone once per
    // load is worse than never suggesting it, so that half stops here.
    return adopted;
  }

  // The zone, when the browser's differs from what this account currently
  // resolves to. effectiveTimezone is the instance's while nothing is stored.
  const zone = guessTimezone();
  if (!me.user.timezone && zone && zone !== me.user.effectiveTimezone) {
    try {
      await api('/me/timezone', { method: 'PUT', body: JSON.stringify({ timezone: zone }) });
      adopted = true;
    } catch {
      // A zone this server does not know is not worth a message: the account
      // keeps following the instance, which is what it did before.
    }
  }

  try {
    window.localStorage.setItem(marker, '1');
  } catch {
    // Nothing to do. Worst case the zone is suggested again on the next load,
    // and the conditions above make that a no-op.
  }

  return adopted;
}

// -------------------------------------------------------------------- views

/**
 * initialsOf is what stands for an account on a bar with no room for its name:
 * the first letters of its first and last word, or of the one word there is.
 * Array.from rather than an index, so a name beginning outside the basic plane
 * is not cut in half.
 */
function initialsOf(name) {
  const words = String(name ?? '').trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return '';

  const letter = (word) => Array.from(word)[0].toLocaleUpperCase();

  return words.length === 1 ? letter(words[0]) : letter(words[0]) + letter(words[words.length - 1]);
}

/**
 * drawAccount writes the account into the bar: its name and role, kept for a
 * screen reader, the initials or the picture the bar draws in their place, and
 * the head of its controls, which shows the name and the role.
 */
function drawAccount() {
  const who = $('#who');
  const head = $('#account-head');
  if (!who || !me) return;

  if (me.authEnabled) {
    const role = roleTitle(me.user.role) || t('role.none', 'no role');

    who.replaceChildren(el('strong', { text: me.user.name }), el('span', { text: ` · ${role}` }));
    head?.replaceChildren(
      el('span', { class: 'account-head-mark', 'aria-hidden': 'true' }),
      el('span', { class: 'account-head-words' }, el('strong', { text: me.user.name }), el('span', { text: role })));
  } else {
    who.replaceChildren(el('span', { text: t('auth.disabled', 'Authentication disabled') }));
    head?.replaceChildren();
  }

  // The bar cuts the line short where it has no room; the whole of it is here.
  who.title = who.textContent;

  // What the bar draws in place of the name: an attribute the stylesheet draws
  // from, so the button's words stay the whole name - and the picture over it
  // where the account has one.
  const initials = me.authEnabled ? initialsOf(me.user.name) : '';
  if (initials) who.dataset.initials = initials;
  else delete who.dataset.initials;

  if (initials && accountPicture) {
    who.dataset.picture = 'yes';
    who.prepend(el('img', { class: 'who-picture', src: accountPicture, alt: '' }));
  } else {
    delete who.dataset.picture;
  }

  // And the same round where a telephone keeps the account: in More's place in
  // the dock, and at the head of the sheet More opens.
  drawAccountMark($('#dock-account'), initials);
  drawAccountMark(head?.querySelector('.account-head-mark'), initials);

  drawPictureCard();
}

/**
 * drawAccountMark draws the account's round into node: the picture where the
 * account has one, its initials otherwise, which the stylesheet draws from the
 * attribute as it does on the bar - and nothing where nobody is signed in.
 */
function drawAccountMark(node, initials) {
  if (!node) return;

  node.replaceChildren();

  if (initials) node.dataset.initials = initials;
  else delete node.dataset.initials;

  if (initials && accountPicture) {
    node.dataset.picture = 'yes';
    node.append(el('img', { class: 'who-picture', src: accountPicture, alt: '' }));
  } else {
    delete node.dataset.picture;
  }
}

/**
 * The picture this account is shown by, as the data URI the server keeps, and
 * the version of it on screen - so the picture is asked for once, and again only
 * when /me says it has changed.
 */
let accountPicture = '';
let accountPictureVersion = 0;

/** Asks for the account's picture where /me says it has a newer one than the one shown. */
async function loadAccountPicture() {
  const version = me.authEnabled ? Number(me.pictureVersion) || 0 : 0;

  if (version === accountPictureVersion) return;

  if (version === 0) {
    accountPicture = '';
  } else {
    try {
      accountPicture = (await api('/me/picture'))?.image ?? '';
    } catch {
      // The initials stand in for a picture that could not be read just now.
      accountPicture = '';
    }
  }

  accountPictureVersion = version;
  drawAccount();
}

/** Forgets the picture of an account that has signed out. */
function forgetTheAccountPicture() {
  accountPicture = '';
  accountPictureVersion = 0;
  pendingPicture = null;
  chosenPicture = null;
}

/**
 * Draws the picture on My account - the one chosen there while it waits for the
 * card to be saved, and otherwise the one saved - or the initials where there is
 * none, which leave no part to choose, so the preview is pressable only beside a
 * picture.
 */
function drawPictureCard() {
  const preview = $('#picture-preview');
  if (!preview) return;

  const shown = chosenPicture ? chosenPicture.image ?? '' : accountPicture;

  if (shown) {
    const picture = el('img', { alt: '' });

    // A chosen part is cut here, as the logo's is, because the server has not
    // seen it yet.
    picture.src = chosenPicture ? cropPreview(shown, chosenPicture.crop, picture) : shown;
    preview.replaceChildren(picture);
  } else {
    preview.replaceChildren(me?.authEnabled && me.user ? initialsOf(me.user.name) : '');
  }

  $('#picture-remove').hidden = !shown;
  $('#picture-crop-hint').hidden = !shown;
  $('#picture-recrop').disabled = !shown;
}

/**
 * The largest side a picture is sent at, and the size past which a PNG is sent
 * as a JPEG instead. A photograph leaves a telephone at several megabytes, more
 * than an installation takes; drawn through a canvas it arrives at a few
 * hundred kilobytes, and leaves its camera's notes behind on the way.
 */
const PICTURE_SEND_SIDE = 1024;
const PICTURE_SEND_BYTES = 900 * 1024;

/**
 * The picture whose part is being chosen, while it is: its image, and whether it
 * is the picture the server already keeps. Null while nothing is being chosen.
 */
let pendingPicture = null;

/**
 * What saving the picture card will do, once something was chosen on it: keep a
 * picture with the part chosen of it - the part alone where the picture is the
 * one the server keeps - or, where it says removed, take the picture away. Null
 * while the card shows what is saved.
 */
let chosenPicture = null;

/** Reads a file of a picture as a copy small enough to send, no larger than side either way. */
async function pictureToSend(file, side = PICTURE_SEND_SIDE) {
  const read = await dataURLOf(file);

  const image = await new Promise((done, fail) => {
    const img = new Image();

    img.onload = () => done(img);
    img.onerror = () => fail(new Error(t('err.pictureNotRaster', 'A picture must be a PNG or a JPEG.')));
    img.src = read;
  });

  const scale = Math.min(1, side / Math.max(image.naturalWidth, image.naturalHeight));
  const canvas = document.createElement('canvas');

  canvas.width = Math.max(1, Math.round(image.naturalWidth * scale));
  canvas.height = Math.max(1, Math.round(image.naturalHeight * scale));
  canvas.getContext('2d').drawImage(image, 0, 0, canvas.width, canvas.height);

  if (file.type === 'image/png') {
    const png = canvas.toDataURL('image/png');
    if (png.length <= PICTURE_SEND_BYTES) return png;
  }

  // A JPEG has nothing to see through, so what was see-through stands on white
  // rather than on the black a canvas would give it.
  const flat = document.createElement('canvas');
  flat.width = canvas.width;
  flat.height = canvas.height;

  const ground = flat.getContext('2d');
  ground.fillStyle = '#ffffff';
  ground.fillRect(0, 0, flat.width, flat.height);
  ground.drawImage(canvas, 0, 0);

  return flat.toDataURL('image/jpeg', 0.9);
}

/** Takes the part chosen of the picture being chosen from as what saving the card keeps, and shows it there. */
function keepPicture(crop) {
  const chosen = pendingPicture;
  if (!chosen) return;

  pendingPicture = null;
  chosenPicture = { image: chosen.image, crop, kept: chosen.kept };
  drawPictureCard();
}

/**
 * Saves what was chosen on the picture card. Another part of the picture already
 * kept is sent alone: the server cuts it from the picture it keeps, and sending
 * that again would only have it written out a second time. The choice stays on
 * the card until the save has landed, so a refused one can be saved again.
 */
function savePictureCard(form) {
  const chosen = chosenPicture;

  if (!chosen) {
    delete form.dataset.editing;
    toast(t('picture.unchanged', 'Nothing to save: the picture is as it was.'), 'info');

    return;
  }

  // Forgotten only while it is still what was sent: a picture chosen while the
  // save was on its way is the next thing to save.
  const saved = (kept) => {
    if (chosenPicture === chosen) chosenPicture = null;

    accountPicture = kept?.image ?? '';
    accountPictureVersion = Number(kept?.version) || 0;
    me.pictureVersion = accountPictureVersion;
    drawAccount();
  };

  if (chosen.removed) {
    saveForm(form, () => api('/me/picture', { method: 'DELETE' }), t('picture.removed', 'Picture removed'),
      () => saved(null));

    return;
  }

  const body = chosen.kept ? { crop: chosen.crop } : { image: chosen.image, crop: chosen.crop };

  saveForm(form, () => api('/me/picture', { method: 'PUT', body: JSON.stringify(body) }),
    t('picture.saved', 'Picture saved'), saved);
}

function wirePictureCard() {
  // Opened by the button naming it in data-file, as every file chooser is.
  const picker = $('#picture-file');
  const form = $('#picture-card');
  if (!picker || !form) return;

  form.addEventListener('submit', (event) => {
    event.preventDefault();
    savePictureCard(form);
  });

  // A sign-out resets every form, and what was chosen here was the account's.
  form.addEventListener('reset', () => {
    pendingPicture = null;
    chosenPicture = null;
    drawPictureCard();
  });

  picker.addEventListener('change', async () => {
    const chosen = picker.files?.[0];
    picker.value = '';
    if (!chosen) return;

    // The accept list on the input is a filter in the file dialog and nothing
    // more, as on the logo: a file can be chosen past it.
    if (!['image/png', 'image/jpeg'].includes(chosen.type)) {
      toast(t('err.pictureNotRaster', 'A picture must be a PNG or a JPEG.'), 'error');

      return;
    }

    try {
      pendingPicture = { image: await pictureToSend(chosen), kept: false };
    } catch (err) {
      toastFailure(err);

      return;
    }

    openPictureChooser();
  });

  // Pressed to choose another part, as the logo's preview is, from the picture
  // the server keeps for it - asked for only now, because it is many times the
  // size of what the bar draws and only the chooser wants it.
  $('#picture-recrop').addEventListener('click', async () => {
    // A picture not saved yet is chosen from as it is on the card: the server has
    // not seen it, so it has nothing to cut another part from.
    if (chosenPicture?.image) {
      pendingPicture = { image: chosenPicture.image, kept: chosenPicture.kept };
      openPictureChooser(chosenPicture.crop ?? null);

      return;
    }

    if (chosenPicture || !accountPicture) return;

    let kept;

    try {
      kept = await api('/me/picture/source');
    } catch (err) {
      toastFailure(err);

      return;
    }

    if (!kept?.image) return;

    pendingPicture = { image: kept.image, kept: true };
    openPictureChooser(kept.crop ?? null);
  });

  // Taken off the card, and off the account once the card is saved. Where
  // nothing is saved yet, removing what was chosen is only putting it back.
  $('#picture-remove').addEventListener('click', () => {
    chosenPicture = accountPicture ? { removed: true } : null;
    drawPictureCard();
  });
}

async function loadMe() {
  me = await api('/me');
  me.permissions = me.permissions ?? [];

  // Drawn again on a change of language, because the role is a word in it.
  // Written once, before the new language's words had arrived, the bar went on
  // naming the role in the language just left until the next reload.
  redrawable('account', drawAccount);

  // Not waited for: the bar has the initials until the picture arrives.
  loadAccountPicture();

  $("#password-banner").hidden = !me.user.mustChangePassword;
  $("#logout").hidden = !me.authEnabled;
  showPlaceNames(rememberedHere('places') === 'named');
  redrawable('lanes', showTheLanes);

  await applyLanguage(activeLanguage());
  applyAccountTheme();
  applyPermissionVisibility();
  holdForTheInitialPassword();

  // What the bar begins and looks for after the rights as well, which take places away.
  redrawable('quickbar', drawTheQuickBar);

  // The legend after the rights and the initial password, because the digits
  // count the places those two leave, and again on a change of language, which
  // renames them.
  redrawable('shortcuts', drawShortcuts);

  // Not over an enrolment under way. The account is not enrolled until its first
  // code is confirmed, so drawn from it the card went back to "not enabled" -
  // taking the QR code somebody was scanning and the field for its first code -
  // on every reload, which a saved card or a change of language is. Leaving the
  // screen and signing out close it, on purpose.
  if ($('#totp-setup').hidden) renderTOTPState();
}

/**
 * An e-mail address that may fold after its @ and nowhere else.
 *
 * An address has no space, so a table cell holding one could not fold at all and
 * was as wide as the longest address in the column - room the row's actions did
 * not then have. After the @ is the one place a reader expects it to break.
 */
function foldableAddress(address) {
  const at = String(address ?? '').indexOf('@');
  if (at < 0) return [address ?? ''];

  return [address.slice(0, at + 1), el('wbr'), address.slice(at + 1)];
}

// ------------------------------------------------------------------- offline

/**
 * Lets the installed application open without a network: sw.js keeps the shell
 * of the page and hands it out when the installation cannot be reached, and
 * nothing the API answers. Browsers allow it on HTTPS and on this machine only,
 * so an installation reached over plain HTTP simply goes without.
 */
function keepTheShell() {
  if (!('serviceWorker' in navigator)) return;

  navigator.serviceWorker.register('/sw.js').catch(() => {
    // Not kept: the page works exactly as it did, it only cannot open offline.
  });
}

/**
 * The page's side of being offline: the sign-in screen says so while there is no
 * connection, and a page that could not even load for want of one starts again
 * by itself once it is back.
 */
function wireOffline() {
  window.addEventListener('offline', () => showSignInOffline(true));

  window.addEventListener('online', () => {
    if (!$('#login-offline')?.hidden) startAgain();
  });
}

/**
 * Loads the page again, once: the connection coming back and the next round of
 * asking can both notice it, and a second reload replaced the page that was in the
 * middle of sending what had waited.
 */
function startAgain() {
  clearInterval(reachingAgain);

  if (startingAgain) return;

  startingAgain = true;
  window.location.reload();
}

/** Whether the page is already being loaded again. */
let startingAgain = false;

/** How often a page that could not reach the installation asks it again. */
const REACH_AGAIN_MS = 10000;

/** The asking, while it goes on. */
let reachingAgain = null;

/**
 * Says on the sign-in screen that the installation cannot be reached, where that
 * is why nobody is signed in - the form on its own reads as a session that ended,
 * and invites a password that cannot be checked - and asks it again until it
 * answers, then starts the page again.
 *
 * Told by the load that failed rather than by navigator.onLine alone, which says
 * whether there is a network and not whether the installation answers on it: an
 * installation that is down behind a working network is the same wait.
 */
function showSignInOffline(unreachable) {
  const note = $('#login-offline');
  if (!note) return;

  note.hidden = !unreachable || Boolean(me.user);

  if (note.hidden || reachingAgain) return;

  reachingAgain = setInterval(async () => {
    try {
      const answer = await reach(`${API}/branding`, { credentials: 'same-origin' });

      if (answer.ok) startAgain();
    } catch {
      // Still not there: the next round asks again.
    }
  }, REACH_AGAIN_MS);
}

/**
 * One of the installation's switches - managers, push - as the server at path
 * last said it, unless its form is being changed.
 */
async function loadSwitch(selector, path) {
  const form = $(selector);
  if (!form || beingEdited(form)) return;

  const state = await api(path);

  form.elements.enabled.checked = Boolean(state.enabled);
  form.elements.enabled.defaultChecked = Boolean(state.enabled);
}

// ------------------------------------------------------- push notifications

/**
 * Whether this browser can be pushed to at all: a service worker to show what
 * arrives, and a push manager to subscribe through. The Android app's WebView
 * has neither.
 */
function pushable() {
  return 'serviceWorker' in navigator && 'PushManager' in window;
}

/**
 * The notification card's part about pushing to this browser: offered where the
 * installation pushes and the browser can be pushed to, and saying so where this
 * browser is already among the reader's subscribed ones.
 */
async function drawPushState() {
  const box = $('#push-mine');
  const pushed = $('#push-state');
  if (!box || !pushed) return;

  box.hidden = true;
  pushed.hidden = true;

  // Where it cannot be asked, nothing is offered that could only fail; the
  // card's other parts stand either way.
  try {
    const state = pushable() && can('tickets:read') ? await api('/me/push') : null;
    if (!state?.enabled) return;

    const registration = await navigator.serviceWorker.getRegistration();
    const subscription = await registration?.pushManager.getSubscription();
    const mine = Boolean(subscription && (state.endpoints ?? []).includes(subscription.endpoint));

    $('#push-subscribe').hidden = mine;
    $('#push-unsubscribe').hidden = !mine;
    pushed.hidden = !mine;
    box.hidden = false;
  } catch {
    box.hidden = true;
  }
}

/** The key a browser subscribes with, from the base64url the server writes to the bytes the browser takes. */
function pushKeyBytes(key) {
  const padded = key.replaceAll('-', '+').replaceAll('_', '/').padEnd(Math.ceil(key.length / 4) * 4, '=');

  return Uint8Array.from(atob(padded), (c) => c.charCodeAt(0));
}

/**
 * Subscribes this browser and hands its subscription to the installation. The
 * browser's own leave to notify is asked for first, because a push it could not
 * show is one nobody sees; a refusal is said by the card's line about it.
 */
async function subscribeThisBrowser() {
  const state = await api('/me/push');
  if (!state.enabled) return;

  if (Notification.permission === 'default') await Notification.requestPermission();

  drawNotifyState();

  if (Notification.permission !== 'granted') return;

  const registration = await navigator.serviceWorker.ready;
  const subscription = await registration.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: pushKeyBytes(state.publicKey),
  });

  await api('/me/push', { method: 'POST', body: JSON.stringify(subscription.toJSON()) });
}

/**
 * Takes this browser out of the pushes: the installation forgets it, and the
 * browser drops the subscription. Where the installation cannot be told, the
 * push service is, by the browser, and answers the next push as gone.
 */
async function unsubscribeThisBrowser() {
  const registration = await navigator.serviceWorker?.getRegistration();
  const subscription = await registration?.pushManager?.getSubscription();
  if (!subscription) return;

  try {
    await api('/me/push', { method: 'DELETE', body: JSON.stringify({ endpoint: subscription.endpoint }) });
  } finally {
    await subscription.unsubscribe();
  }
}

/**
 * Takes the browser out of the pushes when somebody signs out of it, so whoever
 * uses it next is not pushed the notifications of whoever left. A sign-out goes
 * ahead whatever this answers.
 */
async function forgetThisBrowsersPush() {
  try {
    await unsubscribeThisBrowser();
  } catch {
    // Signing out is not held up by a push channel; the browser dropped it either way.
  }
}

function wirePush() {
  const form = $('#form-push');

  form?.addEventListener('submit', (event) => {
    event.preventDefault();

    const enabled = form.elements.enabled.checked;

    saveForm(form, () => api('/settings/push', {
      method: 'PUT', body: JSON.stringify({ enabled }),
    }), t('push.switchSaved', 'Push notifications saved'), refreshAll);
  });

  $('#push-subscribe')?.addEventListener('click', () => mutate(
    () => subscribeThisBrowser(), null, drawPushState));

  $('#push-unsubscribe')?.addEventListener('click', () => mutate(
    () => unsubscribeThisBrowser(), null, drawPushState));
}

// ------------------------------------------------------- accounts and roles

async function loadUsers() {
  // Listing accounts is a permission, and administering them is what this list
  // is for.
  //
  // Emptied rather than left alone on the way out: a session that loses the right -
  // its role changed while it was signed in - must not go on showing the accounts it
  // read a moment ago.
  if (!can('users:read')) {
    cache.users = [];

    return;
  }

  cache.users = (await api('/users'))?.items ?? [];

  const rows = cache.users.map((u) => {
    const actions = el('td', { class: 'actions' });

    // Whose account this is somebody else's to correct.
    //
    // Not the built-in administrator: it is the way back into an installation,
    // and its name and address are what an operator looks for when everything
    // else has gone wrong. Not the row somebody is reading their own name in
    // either - an administration screen is for other people's accounts, and a
    // person changing their own address here would be doing it in the one place
    // that cannot ask them for their password first.
    //
    // Not a directory account, and that one is the server's rule rather than
    // this screen's: the name and the address are copied from the entry on every
    // synchronisation, so a change made here holds until the next run and then
    // reverts. It is refused for exactly that reason, and a button that asks for
    // a refusal teaches somebody the screen is broken.
    if (can('users:write') && !u.isSystem && !u.isExternal && u.id !== me.user?.id) {
      actions.append(el('button', {
        class: 'link',
        'data-action': 'edit',
        text: t('action.edit', 'edit'),
        onclick: () => editUser(u),
      }));
    }

    // Letting somebody back in who has forgotten their password.
    //
    // The same three rows are left out as for editing, and for the same reasons
    // the server gives: their own account is changed under My account, which
    // asks for the password they have; the built-in administrator is the way
    // back into an installation; and a directory account's password lives in the
    // directory, so one set here could never be used.
    if (can('users:write') && !u.isSystem && !u.isExternal && u.id !== me.user?.id) {
      actions.append(el('button', {
        class: 'link',
        'data-action': 'reset-password',
        text: t('user.resetPassword', 'reset password'),
        onclick: () => resetPassword(u),
      }));
    }

    // For somebody who lost the phone their second factor was on, and only where
    // there is one to remove. Their own account turns it off under My account,
    // asking for a code; the built-in administrator is recovered from the
    // server's command line instead, so the way back is not one more button.
    if (can('users:write') && !u.isSystem && u.id !== me.user?.id && (u.totpEnabled || u.hasPasskeys)) {
      // A plain link like the reset beside it, not a red one: the column that
      // selects rows for deletion is derived from a row's red button.
      actions.append(el('button', {
        class: 'link',
        'data-action': 'remove-second-factor',
        text: t('user.removeFactor', 'remove second factor'),
        onclick: () => removeSecondFactor(u),
      }));
    }

    // Whether the account may be used - active, deactivated, locked to a day -
    // which keeps its tickets where deleting it releases them. Neither the
    // built-in administrator nor your own, which the server refuses: the one is
    // the way back into the installation, and the other would lock out whoever
    // pressed it.
    if (can('users:write') && !u.isSystem && u.id !== me.user?.id) {
      actions.append(el('button', {
        class: 'link',
        'data-action': 'access',
        text: t('access.action', 'access'),
        onclick: () => openAccessForm(u),
      }));
    }

    // When the account is away and who covers for it, for an agent who cannot
    // say so themselves. Not your own, which you say on My account, and not the
    // built-in administrator's, which is never told anything to be covered for.
    if (can('users:write') && !u.isSystem && u.id !== me.user?.id) {
      actions.append(el('button', {
        class: 'link',
        'data-action': 'away',
        text: t('away.action', 'absence'),
        onclick: () => openUserAwayForm(u),
      }));
    }

    // Not your own, which the server refuses too: deleting it would end the
    // session the request arrived on and leave whoever pressed it looking at a
    // sign-in screen for an account that no longer exists.
    // Not a directory account either: removing it here removes a person, and the
    // next synchronisation creates them again from the entry that is still
    // there - so the account is new, and nothing it held comes back.
    if (can('users:delete') && !u.isSystem && !u.isExternal && u.id !== me.user?.id) {
      actions.append(deleteButton({
        label: `${u.name} <${u.email}>`,
        path: `/users/${u.id}`,
        message: t('msg.userDeleted', 'User deleted'),
        things: THINGS.users,
        after: refreshAll,
        // Deleting one account asks something extra - what to do instead, and
        // whether its tickets may lose their owner - so the row keeps its own
        // dialog. A batch takes the plain deletion, which the server refuses for
        // an account owning tickets.
        ask: () => deleteUser(u),
      }));
    }

    // What this row is, where it is not simply another account. The two are
    // different facts and were being told apart by whichever came first: the
    // built-in administrator is the installation's own account, and the row
    // somebody is reading their own name in is theirs. Both can be true, and the
    // one that matters to the person looking is which one is theirs.
    if (u.id === me.user?.id) {
      actions.append(el('span', {
        class: 'muted',
        text: t('user.ownAccount', 'Your account'),
      }));
    } else if (u.isSystem) {
      actions.append(el('span', {
        class: 'muted',
        text: t('user.systemAccount', 'System account'),
      }));
    }

    // Every role the account holds, by title alone: the account form, where they
    // are chosen, says what each is for.
    const roleCell = el('td', {
      text: (u.roles?.length ? u.roles : [u.role]).filter(Boolean).map(roleTitle).join(', ') || '–',
    });

    return el('tr', { class: me.user && u.id === me.user.id ? 'self' : '', 'data-record': String(u.id) },
      el('td', { class: 'text' }, u.name, ...accessNote(u), ...awayNote(u)),
      el('td', {}, ...foldableAddress(u.email)),
      roleCell,
      // Where the account is kept. It decides what may be done to it here, and
      // was only visible as a note beside the buttons - which is the wrong place
      // for the thing that explains why two of them are missing. Both answers in
      // the table's ink: the directory's came along from the note still grey, and
      // read as a lesser answer to the same question.
      el('td', {
        text: u.isExternal
          ? t('user.fromDirectory', 'Directory')
          : t('user.local', 'Local'),
        title: u.isExternal
          ? t('user.directoryHint',
            'Managed in LDAP. The password lives there, and removing the entry there removes this account.')
          : '',
      }),
      actions,
    );
  });

  fillTable($('#table-users tbody'), rows, 5, t('user.empty', 'No users yet.'));
}

/**
 * accessNote is how an account out of use stands, under its name, and nothing
 * for one in use. Under the name rather than in a column of its own, because the
 * accounts table was already as wide as its card with German words and the
 * fonts a Linux browser draws them in - a column more pushed it 236 pixels past
 * the card - and because nearly every account is in use and a column would say
 * so on every row.
 */
function accessNote(user) {
  if (!user.access || user.access === 'active') return [];

  return [el('span', { class: 'access-state', text: accessLabel(user) })];
}

/** awayNote is when an account is away, under its name as accessNote is, while that stands. */
function awayNote(user) {
  return user.outOfOffice ? [el('span', { class: 'away-state', text: awayWhen(user.outOfOffice) })] : [];
}

/**
 * Gives an account a password it can get back in with.
 *
 * Asked before it is done, and the question names the person: an administrator
 * with a table of accounts open is one mis-click away from resetting the wrong
 * one, and "are you sure" would not have said which.
 *
 * What the dialog says is what actually happens, both halves of it. The account
 * has to replace this password before it can use anything, and every session it
 * has open ends now - a cookie is not re-checked against the password that
 * opened it, so a reset that left them running would leave the door it was
 * closing wide open.
 */
async function resetPassword(user) {
  const chosen = await confirmDialog({
    title: t('user.resetTitle', 'Reset password'),
    text: fillIn(t('user.resetText',
      'Give {0} a password to sign in with once. They have to choose their own '
      + 'before they can use anything, and any session this account has open ends '
      + 'now.'), [user.name]),
    confirmLabel: t('user.resetConfirm', 'Reset password'),
    danger: false,
    field: {
      id: 'reset-password-field',
      generateID: 'reset-password-generate',
      label: t('field.newPassword', 'New password'),
      hint: fillIn(t('user.resetHint', 'At least {0} characters.'), [MIN_PASSWORD_LENGTH]),
      minLength: MIN_PASSWORD_LENGTH,
      generate: t('action.generate', 'Generate'),
    },
  });

  if (!chosen) return;

  await patch(`/users/${user.id}/password`, { password: chosen },
    fillIn(t('msg.passwordReset', 'Password reset for {0}'), [user.name]), refreshAll);
}

/**
 * Takes away the second factor somebody lost with their phone.
 *
 * The code from the authenticator app goes, every passkey goes with it - most
 * likely on the same phone, and a way in for whoever holds it now - and every
 * session the account has open ends, because that phone may still be signed
 * in. The dialog says all three, since all three happen.
 */
async function removeSecondFactor(user) {
  const sure = await confirmDialog({
    title: t('user.removeFactorTitle', 'Remove the second factor'),
    text: fillIn(t('user.removeFactorText',
      'For {0}, who has lost the phone it was on: the code from the authenticator app and '
      + 'every passkey are removed, and every session this account has open ends. They sign '
      + 'in with their password and can set the second factor up again.'), [user.name]),
    confirmLabel: t('user.removeFactorConfirm', 'Remove'),
  });

  if (!sure) return;

  await mutate(() => api(`/users/${user.id}/second-factor`, { method: 'DELETE' }),
    fillIn(t('msg.secondFactorRemoved', 'Second factor removed for {0}'), [user.name]), refreshAll);
}

/**
 * Opens a form that corrects a record over the screen, and puts it back in its
 * place once the correction is saved or given up.
 *
 * Asked for by the maintainer on 2026-12-01, after the import's window: popups
 * like it wherever they make sense. A correction opened from a list is where -
 * the form stood elsewhere on its screen, so correcting a row took somebody
 * away from the list they were working through, and back to the top of it
 * afterwards. The same element moves, every handler with it, so it is still one
 * form with two jobs, and startCreating opens it here for the other one. An
 * overlay like every question the application asks, under the notices, so a
 * refusal is read where it happens; Escape gives the correction up as the
 * form's own cancel does. The form's reset is what puts it back, so a save, a
 * cancel and a sign-out all close it.
 */
function openFormPopup(form, giveUp) {
  if (!form || formPopups.has(form)) return;

  const place = document.createComment(`the place of ${form.id}`);
  const title = form.querySelector('h2[id], h3[id]');

  // As wide as what it asks: a form says so with data-popup, narrow for a short
  // question and wide for the role's columns of switches.
  const size = form.dataset.popup ? ` ${form.dataset.popup}` : '';
  const holder = el('div', { class: `form-popup${size}`, role: 'dialog', 'aria-modal': 'true' });

  // A card in the window, as every form there is: a form that stands inside
  // another card on its screen is no card of its own.
  const madeACard = !form.classList.contains('card');
  if (madeACard) form.classList.add('card');
  const overlay = el('div', { class: 'overlay form-overlay', 'data-escape': '' }, holder);

  if (title) holder.setAttribute('aria-labelledby', title.id);

  // The window on top only: a correction opened from a day's window stands over
  // it, a question asked from either stands over both, and one Escape closed
  // every window listening for it.
  const onKey = (e) => {
    if (e.key === 'Escape' && overlay === topmostOverlay()) giveUp();
  };

  // Not once something has been typed into it, which a press that missed the
  // form would throw away; Escape is a deliberate key, and stays as it was.
  pressBeside(overlay, () => {
    if (!beingEdited(form)) giveUp();
  });

  form.before(place);
  holder.append(form);
  document.body.append(overlay);
  document.addEventListener('keydown', onKey);

  formPopups.set(form, { place, overlay, onKey, madeACard, giveUp, opener: document.activeElement });
}

/**
 * pressBeside calls close for a press on the dimmed screen around a window, as
 * the maintainer asked on 2026-12-01: a window closes with a press beside it as
 * well as with its own way out. Only a press that began there too - one that
 * began in a field and ended beside the window is a selection that overshot.
 */
function pressBeside(overlay, close) {
  let began = null;

  overlay.addEventListener('pointerdown', (e) => {
    began = e.target;
  });

  overlay.addEventListener('click', (e) => {
    if (e.target === overlay && began === overlay) close();
  });
}

/** closeFormPopup puts a form opened over the screen back in its place, and the focus where it was. */
function closeFormPopup(form) {
  const popup = formPopups.get(form);
  if (!popup) return;

  formPopups.delete(form);
  document.removeEventListener('keydown', popup.onKey);
  popup.place.replaceWith(form);
  popup.overlay.remove();
  if (popup.madeACard) form.classList.remove('card');

  if (popup.opener instanceof HTMLElement && popup.opener.isConnected && popup.opener.offsetParent !== null) {
    popup.opener.focus();
  }
}

/** The forms open over the screen, each with its place, its overlay, its way out and what had the focus. */
const formPopups = new Map();

/** The window drawn over every other, the one last put on the page. */
function topmostOverlay() {
  return [...document.querySelectorAll('.overlay')].filter((overlay) => !overlay.hidden).at(-1) ?? null;
}

/**
 * Keeps Tab inside the window on top, both ways round.
 *
 * Every window says it is modal - aria-modal on its card - and a screen reader
 * keeps to it, but the keyboard did not: Tab from a window's last control
 * walked on into the page under the dimming, to controls nobody could see, and
 * Enter pressed whatever it had found there. One listener for every window,
 * because which window is on top is already one question. A window the tour
 * has sealed is left alone: inert, it has nowhere to stop, and the keys belong
 * to the tour's bubble then.
 */
function keepTabInTheWindowOnTop() {
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Tab' || e.defaultPrevented) return;

    const top = topmostOverlay();
    if (!top || top.closest('[inert]') || top.getClientRects().length === 0) return;

    const stops = tabStopsIn(top);
    const at = document.activeElement;
    const first = stops[0];
    const last = stops.at(-1);

    if (!first) {
      e.preventDefault();
    } else if (!top.contains(at) || at === (e.shiftKey ? first : last)) {
      e.preventDefault();
      (e.shiftKey ? last : first).focus();
    }
  });
}

/**
 * The controls Tab stops at inside an element, in order.
 *
 * A group of radio buttons is one stop - the one ticked, or the first while
 * none is - because that is where the browser's Tab goes; counting the others
 * would put the last stop on a button Tab never reaches, and the walk out of
 * the window would happen from the one before it.
 */
function tabStopsIn(root) {
  return [...root.querySelectorAll('a[href], button, input, select, textarea, summary, [tabindex]')]
    .filter((stop) => !stop.disabled && stop.tabIndex >= 0 && !stop.closest('[inert]')
      && stop.getClientRects().length > 0)
    .filter((stop) => {
      if (stop.type !== 'radio' || !stop.name) return true;

      const group = [...root.querySelectorAll(`input[type="radio"][name="${CSS.escape(stop.name)}"]`)];

      return stop.checked || (!group.some((radio) => radio.checked) && group[0] === stop);
    });
}

/**
 * startCreating opens a form that creates a record, empty, over the screen,
 * from the button on the card listing the records - asked for by the
 * maintainer on 2026-12-01 from pictures of both: the form stood above the list
 * and pushed it half off the screen. Its way out says Cancel rather than "cancel
 * editing", because nothing is being edited yet.
 */
function startCreating(form, reset, cancel) {
  if (!form) return;

  // A new record somebody had begun - a draft brought back after a reload -
  // opens as it was left rather than emptied.
  if (!beingEdited(form) || form.elements.id?.value) reset();

  if (cancel) {
    swapTheLabel(cancel, 'action.cancel', 'Cancel');
    cancel.hidden = false;
  }

  openFormPopup(form, reset);
  form.querySelector('input:not([type="hidden"]), select, textarea, text-editor')?.focus();
}

/**
 * correctInAWindow opens a form holding a record to correct over the screen,
 * its way out saying "cancel editing" where startCreating's says Cancel. It
 * is the same button, so a correction opened after a new record was given up
 * would otherwise offer to cancel what is not being made.
 */
function correctInAWindow(form, reset, cancel) {
  swapTheLabel(cancel, 'action.cancelEdit', 'cancel editing');
  cancel.hidden = false;
  openFormPopup(form, reset);
}

/** Opens an existing account in the form above the table. */
function editUser(user) {
  const form = $('#form-user');
  if (!form) return;

  form.elements.id.value = String(user.id);
  form.elements.version.value = user.version ?? '';
  form.elements.name.value = user.name;
  form.elements.email.value = user.email;
  form.dataset.mainRole = user.role ?? '';
  tickRoles(form, user.roles?.length ? user.roles : [user.role]);

  showUserCreationFields(false);

  swapTheLabel($('#user-form-title'), 'user.edit', 'Edit user');
  swapTheLabel($('#user-submit'), 'action.save', 'Save');
  swapTheLabel($('#user-cancel'), 'action.cancelEdit', 'cancel editing');
  $('#user-cancel').hidden = false;

  openFormPopup(form, resetUserForm);
  form.elements.name.focus();
}

/** Puts the form back to adding somebody. */
function resetUserForm() {
  const form = $('#form-user');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  form.elements.version.value = '';
  delete form.dataset.mainRole;
  tickRoles(form, rolesGivenByDefault());

  showUserCreationFields(true);

  swapTheLabel($('#user-form-title'), 'user.create', 'Add user');
  swapTheLabel($('#user-submit'), 'action.create', 'Create');
  $('#user-cancel').hidden = true;
  closeFormPopup(form);
}

/** Shows or hides the password, which only a new account is given here. */
function showUserCreationFields(shown) {
  const password = $('#user-password-field');
  if (password) password.hidden = !shown;
}

/**
 * Draws a switch for every role in the account form, each saying what the role
 * is for as well as its name: whether somebody can administer the installation
 * is not something to infer from a name. What is ticked stays ticked, because
 * this runs on every reload of the screens and an account half set up keeps the
 * roles chosen for it; the first drawing ticks a new account's role.
 */
function drawRoleChoices() {
  const form = $('#form-user');
  const list = $('#user-roles');
  if (!form || !list) return;

  const ticked = list.childElementCount > 0 ? tickedRoles(form) : rolesGivenByDefault();

  list.replaceChildren(...roleChoices().map((role) =>
    choiceSwitch({ name: 'roles', value: role.name }, role.label, ticked.includes(role.name))));
}

/** Ticks exactly these roles in the account form. */
function tickRoles(form, names) {
  for (const input of $$('input[name=roles]', form)) input.checked = names.includes(input.value);
}

/**
 * The roles the account form sends: none where it offers none - somebody who
 * cannot read the roles is shown no switches, and an empty list would be
 * refused - and otherwise the roles ticked.
 */
function rolesChosen(form) {
  return $$('input[name=roles]', form).length > 0 ? { roles: tickedRoles(form) } : {};
}

/**
 * The roles ticked in the account form, the account's main role first while it
 * stays ticked: the main role is the one whose dashboard the account starts
 * with, and ticking a role beside it should not quietly change that.
 */
function tickedRoles(form) {
  const ticked = $$('input[name=roles]:checked', form).map((input) => input.value);
  const main = form.dataset.mainRole;

  return ticked.includes(main) ? [main, ...ticked.filter((name) => name !== main)] : ticked;
}

async function loadRoles() {
  if (!can('roles:read')) return;

  cache.roles = (await api('/roles'))?.items ?? [];

  // Its own failure, rather than everybody's. This runs early in the sequence
  // that loads every screen, so a refusal here used to abort the rest of it -
  // and the screens further down, the directory card among them, were left
  // holding whatever the markup shipped with. The rights editor is the only
  // thing that needs this list; nothing else on the page should go dark because
  // it could not be had.
  try {
    cache.permissions = (await api('/permissions'))?.permissions ?? [];
  } catch {
    cache.permissions = [];
  }

  drawRoleChoices();

  // Not over a role somebody is part way through. This runs on every reload of
  // the screens - a language chosen, a neighbouring card saved - and it rebuilds
  // the switches from nothing, so the rights ticked for a role that has not been
  // saved were swept away without a reload being involved at all.
  //
  // Only this call. Opening a role and starting a new one both redraw these on
  // purpose, and are somebody asking for it.
  //
  // Nor over a role opened for correcting, before anybody has ticked anything:
  // these are a new role's switches, so every right of the open role went off,
  // and one ticked afterwards was saved as the only right it held.
  const roleForm = $('#form-role');
  if (!beingEdited(roleForm) && !roleForm.elements.id.value) renderPermissionCheckboxes();

  // Its words in the reader's language, keeping what is chosen; and the asset
  // classes a role can reach one by one, which a session may read.
  fillUsageChoices(roleForm);

  if (can('roles:read')) ciClasses = (await api('/cmdb/classes'))?.items ?? [];
  if (!beingEdited(roleForm) && !roleForm.elements.id.value) drawClassReach(roleForm);

  const rows = cache.roles.map((role) => {
    const actions = el('td', { class: 'actions' });

    // A fixed role - four of those that ship - cannot be changed in any part,
    // so the way in says "view". "Edit" was an offer the server refuses, which
    // is a button that teaches somebody the screen is broken.
    const shipped = role.isSystem || role.isDefault;

    if (can('roles:write')) {
      actions.append(el('button', {
        class: 'link',
        'data-action': shipped ? 'view' : 'edit',
        text: shipped ? t('action.view', 'view') : t('action.edit', 'edit'),
        onclick: () => editRole(role),
      }));

      // Nor is a fixed role offered a delete, because the server refuses one.
      if (!shipped) {
        actions.append(deleteButton({
          label: `${t('field.role', 'Role')} "${roleTitle(role.name)}"`,
          path: `/roles/${role.id}`,
          message: t('msg.roleDeleted', 'Role deleted'),
          things: THINGS.roles,
          after: refreshAll,
        }));
      }
    }

    if (role.isSystem) {
      actions.append(el('span', { class: 'muted', text: t('role.systemRole', 'System role') }));
    } else if (role.isDefault) {
      actions.append(el('span', {
        class: 'muted',
        text: t('role.shippedRole', 'Shipped role'),
      }));
    }

    return el('tr', { 'data-record': String(role.id) },
      // The title, and the identifier under it for the three that have both: the
      // identifier is what the API takes and what the directory configuration stores,
      // so the screen that administers roles is the one place it has to stay visible.
      el('td', { class: 'text' }, el('span', { text: roleTitle(role.name) }),
        ...(roleTitle(role.name) === role.name
          ? []
          : [el('span', { class: 'muted', text: ` ${role.name}` })])),
      el('td', { class: 'text', text: roleDescription(role) || '–' }),
      el('td', { text: usageName(role.usageContext) }),
      el('td', { text: role.allTeams ? accessName(role.allTeams) : '–' }),
      el('td', { text: classReachShown(role) }),
      el('td', { class: 'num', text: String(role.permissions.length) }),
      actions,
    );
  });

  fillTable($('#table-roles tbody'), rows, 7, t('role.empty', 'No roles available.'));
}

/** How far a role reaches into an asset class, in English; see classAccessName. */
const CLASS_ACCESS_TITLES = {
  read: 'reads its assets',
  write: 'maintains its assets',
};

/** How far a role reaches into an asset class, in the reader's language. */
function classAccessName(level) {
  return t(`classaccess.${level}`, CLASS_ACCESS_TITLES[level] ?? level);
}

/** A role's reach into the asset classes, as its row says it: every class, the classes by name, or none. */
function classReachShown(role) {
  if (role.allClasses) return classAccessName(role.allClasses);

  const named = new Map(ciClasses.map((entry) => [entry.id, catalogValueTitle(entry.name)]));

  return (role.classes ?? []).map((entry) => named.get(entry.classId) ?? `#${entry.classId}`).join(', ') || '–';
}

/**
 * Draws a choice for every asset class in the role form, each holding how far
 * the role reaches into it one by one; fixed for a role nothing changes.
 */
function drawClassReach(form, classes = [], fixed = false) {
  const box = $('#role-classes');
  if (!box) return;

  const levels = new Map(classes.map((entry) => [String(entry.classId), entry.level]));

  box.replaceChildren(...[...ciClasses]
    .sort((a, b) => catalogValueTitle(a.name).localeCompare(catalogValueTitle(b.name)))
    .map((entry) => {
      const choice = el('select', { 'data-class': String(entry.id), disabled: fixed },
        el('option', { value: '', text: '–' }),
        ...Object.keys(CLASS_ACCESS_TITLES).map((level) => el('option', { value: level, text: classAccessName(level) })));
      choice.value = levels.get(String(entry.id)) ?? '';

      return el('label', {}, catalogValueTitle(entry.name), choice);
    }));
  $('#role-classes-field').hidden = ciClasses.length === 0;
}

/** The asset classes the role form reaches one by one. */
function classesChosen(form) {
  return $$('#role-classes select[data-class]', form)
    .filter((choice) => choice.value)
    .map((choice) => ({ classId: Number(choice.dataset.class), level: choice.value }));
}

/** Where a role can be used, in English; see usageName. */
const USAGE_TITLES = {
  agent: 'Agent',
  customer: 'Customer',
  both: 'Agent and customer',
};

/**
 * Where a role is used, in the reader's language: by the agents, by customers
 * in the portal, or by both. A role the agents use is what makes an account one
 * of the staff.
 */
function usageName(usage) {
  return t(`roleusage.${usage}`, USAGE_TITLES[usage] ?? usage);
}

/**
 * Offers the contexts a role can be used in and how far it can reach into every
 * team, keeping what is chosen.
 */
function fillUsageChoices(form) {
  const chosen = form.elements.usageContext.value || 'agent';
  const reach = form.elements.allTeams.value;
  const classes = form.elements.allClasses.value;

  fillSelect(form.elements.usageContext,
    Object.keys(USAGE_TITLES).map((usage) => ({ value: usage, label: usageName(usage) })),
    { labelKey: 'label', valueKey: 'value' });
  form.elements.usageContext.value = chosen;

  fillSelect(form.elements.allTeams, [
    { value: '', label: t('role.allTeamsNone', 'only the teams that name it') },
    ...Object.keys(ACCESS_TITLES).map((level) => ({ value: level, label: accessName(level) })),
  ], { labelKey: 'label', valueKey: 'value' });
  form.elements.allTeams.value = reach;

  fillSelect(form.elements.allClasses, [
    { value: '', label: t('role.allClassesNone', 'only the classes it names one by one') },
    ...Object.keys(CLASS_ACCESS_TITLES).map((level) => ({ value: level, label: classAccessName(level) })),
  ], { labelKey: 'label', valueKey: 'value' });
  form.elements.allClasses.value = classes;
}

/**
 * The rights to tick, and whether they can be ticked at all.
 *
 * fixed is for a role nothing changes (model.FixedRoles). Its permissions are
 * neither given nor taken, because each of the four is the answer to a question
 * asked elsewhere. A role that should grant something else is a new role.
 *
 * Shown as unavailable rather than left clickable and refused on save. The name and
 * the description of such a role are read-only in this form for the same reason:
 * a control that looks usable and answers "no" is worse than one that says so first.
 */
function renderPermissionCheckboxes(selected = [], { fixed = false } = {}) {
  const list = $('#permission-list');
  list.replaceChildren();

  // Grouped by area, in the order the rights arrive. Fifteen boxes in one run
  // is a wall to read; six short groups is a list to scan, and the grouping is
  // already in the identifiers rather than invented here.
  let group = '';

  for (const permission of cache.permissions) {
    const area = permissionGroup(permission);

    if (area.key !== group) {
      group = area.key;
      list.append(el('h3', { class: 'perm-group', text: area.label }));
    }

    // A switch, like every other on-or-off control in this interface. A right is
    // held or it is not, which is the question a switch asks - and fifteen of
    // them read as settings rather than as a form to fill in.
    list.append(el('label', { class: `switch perm-switch${fixed ? ' muted' : ''}` },
      el('input', {
        type: 'checkbox',
        name: 'permissions',
        value: permission,
        checked: selected.includes(permission),
        disabled: fixed,
      }),
      el('span', { class: 'switch-track' }),
      el('span', { class: 'perm-name', text: permissionTitle(permission) }),
      // The identifier stays: it is what the API takes and what a directory
      // configuration stores, so this screen is where it has to remain readable.
      el('code', { class: 'perm-id', text: permission }),
    ));
  }

  renderPermissionLegend();

  // Why they cannot be set, next to them rather than in a notice after the fact,
  // and beside it the thing that can be done instead.
  const note = $('#role-fixed-note');

  if (note) note.hidden = !fixed;

  const startNew = $('#role-start-new');

  if (startNew) startNew.hidden = !fixed;
}

/** The legend: every right, and one sentence on what it actually allows. */
function renderPermissionLegend() {
  const list = $('#permission-legend-list');
  if (!list) return;

  list.replaceChildren();

  for (const permission of cache.permissions) {
    const detail = permissionDetail(permission);
    if (!detail) continue;

    // A right and its sentence as one item, one cell of the legend's rows, so a
    // name is never parted from what it allows.
    list.append(el('div', {},
      el('dt', {},
        el('span', { text: permissionTitle(permission) }),
        el('code', { class: 'perm-id', text: permission })),
      el('dd', { text: detail })));
  }
}

function editRole(role) {
  const form = $('#form-role');

  // Every fixed role, not only the administrator's: the server refuses a
  // rename, a changed right and a changed description on all four, and a form
  // that offers what the server refuses is worse than one that does not.
  const shipped = role.isSystem || role.isDefault;

  form.elements.id.value = String(role.id);
  form.elements.version.value = role.version ?? '';

  // Shown in the reader's language, because this is a reading screen. The
  // identifier and the English description in the database are what a role is
  // stored as; what a person is looking at here is the role, and it has a name
  // and a purpose in their own language everywhere else on this screen.
  form.elements.name.value = shipped ? roleTitle(role.name) : role.name;
  form.elements.description.value = shipped
    ? roleDescription(role)
    : (role.description ?? '');

  form.elements.name.readOnly = shipped;
  form.elements.description.readOnly = shipped;
  fillUsageChoices(form);
  form.elements.usageContext.value = role.usageContext || 'agent';
  form.elements.usageContext.disabled = shipped;
  form.elements.allTeams.value = role.allTeams ?? '';
  form.elements.allTeams.disabled = shipped;
  form.elements.allClasses.value = role.allClasses ?? '';
  form.elements.allClasses.disabled = shipped;
  drawClassReach(form, role.classes ?? [], shipped);

  renderPermissionCheckboxes(role.permissions, { fixed: shipped });

  // Nothing to save, so nothing offering to. The way out is "New", which is
  // still there beside it.
  const save = $('#role-submit');
  if (save) save.hidden = shipped;
  swapTheLabel(save, 'action.save', 'Save');

  // Drawn again on a language change rather than declared with a key, which is
  // how the other form titles do it: this message carries the role's name, and
  // applyLanguage would put the pattern back with its {0} showing. The key the
  // markup gave the heading has to come off for the same reason - left on, it
  // translates "Create role" over a form that has a role open.
  //
  // The English used to read "Edit role" while the German named the role, so the
  // name reached one set of readers and not the other, on the one screen where a
  // single form serves every role and the heading is what says which one is
  // open. role.view beside it already named it in both.
  const heading = $('#role-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('roleFormTitle', () => {
    heading.textContent = shipped
      ? t('role.view', 'Role {0}').replace('{0}', roleTitle(role.name))
      : t('role.edit', 'Edit role {0}').replace('{0}', roleTitle(role.name));
  });

  // A fixed role is only read, so its window closes with Done, as the other
  // windows that change nothing do, rather than offering to give up a change
  // nobody can make.
  $('#role-done').hidden = !shipped;
  swapTheLabel($('#role-reset'), 'action.cancelEdit', 'cancel editing');
  $('#role-reset').hidden = shipped;

  // Over the screen, the rights just under the name, which is what somebody
  // pressed the button for: the form stood a long way down a screen that starts
  // with the table of roles, and opening a role scrolled down to them.
  openFormPopup(form, resetRoleForm);
}

function resetRoleForm() {
  const form = $('#form-role');
  form.reset();
  form.elements.id.value = '';
  form.elements.version.value = '';
  form.elements.name.readOnly = false;
  form.elements.description.readOnly = false;
  form.elements.usageContext.disabled = false;
  form.elements.usageContext.value = '';
  form.elements.allTeams.disabled = false;
  form.elements.allTeams.value = '';
  form.elements.allClasses.disabled = false;
  form.elements.allClasses.value = '';
  fillUsageChoices(form);
  drawClassReach(form);

  // Made with Create, as every other new record is; Save is for one that exists.
  const save = $('#role-submit');
  if (save) save.hidden = false;
  swapTheLabel(save, 'action.create', 'Create');

  renderPermissionCheckboxes();

  // The heading goes back to being the markup's, key and English source with it,
  // and stops being drawn from a role that is no longer open.
  stopRedrawing('roleFormTitle');
  swapTheLabel($('#role-form-title'), 'role.create', 'Create role');
  $('#role-done').hidden = true;
  closeFormPopup(form);
}

/**
 * Puts words on an element that says two different things, and says which.
 *
 * The key travels with the words. An element whose message depends on what the
 * screen is doing - a form title that creates or corrects, its submit button, the
 * label that names a database or a file - carries the data-i18n it was written
 * with in the markup, and applyLanguage translates every one of those from its
 * key. So changing the language put the declared message back over the shown one:
 * a correction went back to reading "Add user" above a form still holding the
 * account it had opened, with a button offering to add it. The heading disagreed
 * with the form, and the button disagreed with what pressing it would do.
 *
 * The English source travels too, and that half is easy to miss. applyLanguage
 * keeps a copy of the source the first time it translates an element and puts
 * that copy back when the dictionary has nothing for the key - and
 * English has no dictionary, so English is exactly the case that
 * restores the copy. A copy taken while the old key was declared would come back
 * as the old message the next time somebody read the page in English.
 *
 * Not for a message with a value in it: applyLanguage would put the pattern back
 * with its {0} showing. Those are drawn again through redrawable instead.
 */
function swapTheLabel(node, key, english) {
  if (!node) return;

  node.dataset.i18n = key;
  node.dataset.i18nSource = english;

  setLeadingText(node, t(key, english));
}

// --------------------------------------------------------------- calendars

/** The weekdays in the order a working week is written, Monday first; 0 is Sunday. */
const CALENDAR_WEEK = [1, 2, 3, 4, 5, 6, 0];

/** A weekday's name in the reader's language, in full or as short as it is written. */
function weekdayName(weekday, width = 'long') {
  // The 7th of January 2024 was a Sunday, so the 7th plus the weekday is that day.
  return new Intl.DateTimeFormat(activeLocale(), { weekday: width, timeZone: 'UTC' })
    .format(new Date(Date.UTC(2024, 0, 7 + weekday)));
}

/** Whose public holidays a calendar keeps, in words. */
function calendarHolidays(place) {
  if (!place) return t('calendar.installation', "the installation's");
  if (place === 'none') return t('holiday.noRegion', 'No public holidays');

  return place.includes('-') ? regionName(place) : countryName(place);
}

/**
 * Reads the calendars and draws their card, for whoever sets up queues; the
 * countries their public holidays are chosen from come with them, for somebody
 * whose screens never loaded the installation's holiday card.
 */
async function loadCalendars() {
  const page = await api('/calendars');
  cache.calendars = page?.items ?? [];
  if (page?.holidayCountries?.length) holidayCountries = page.holidayCountries;

  fillTable($('#table-calendar tbody'), cache.calendars.map(calendarRow), 5,
    t('calendar.empty', 'No calendars yet.'));

  const form = $('#form-calendar');
  if (form && !beingEdited(form) && !form.elements.id.value) fillCalendarForm(form, null);
}

/** One calendar as a row of its card's table. */
function calendarRow(calendar) {
  return el('tr', { 'data-record': String(calendar.id) },
    el('td', { class: 'text', text: calendar.name }),
    el('td', { class: 'text', text: calendar.zone || t('calendar.installation', "the installation's") }),
    el('td', { class: 'text', text: calendarHolidays(calendar.holidayPlace) }),
    el('td', { text: validityWord(calendar) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editCalendar(calendar) }),
      deleteButton({
        label: `${t('entity.calendar', 'Calendar')} "${calendar.name}"`,
        path: `/calendars/${calendar.id}`,
        message: t('msg.calendarDeleted', 'Calendar deleted'),
        after: refreshAll,
        things: THINGS.calendars,
      })),
  );
}

/**
 * Fills the calendar form from a calendar, or for a new one: the zone and the
 * public holidays offering the installation's own first, a box for each
 * weekday's hours and a row for each free day.
 */
function fillCalendarForm(form, calendar) {
  fillTimezoneSelect(form.elements.zone, calendar?.zone ?? '', t('calendar.installation', "the installation's"));
  fillHolidayPickers(form, calendar?.holidayPlace ?? '', '',
    el('option', { value: '', text: t('calendar.installation', "the installation's") }),
    el('option', { value: 'none', text: t('holiday.noRegion', 'No public holidays') }));

  $('#calendar-hours').replaceChildren(...CALENDAR_WEEK.map((weekday) => el('label', {},
    weekdayName(weekday),
    el('input', {
      type: 'text',
      name: `hours${weekday}`,
      maxlength: '120',
      pattern: HOURS_PATTERN,
      placeholder: '08:00–12:00, 13:00–17:00',
      value: (calendar?.hours ?? []).filter((stretch) => stretch.weekday === weekday)
        .map((stretch) => `${stretch.from}–${stretch.to}`).join(', '),
    }))));

  $('#calendar-free-days').replaceChildren(...(calendar?.freeDays ?? []).map(freeDayRow));
}

/**
 * One free day as a row of the calendar form: its date, whether it comes every
 * year, its name. Filled before it is put into the form, so that filling it is
 * not taken for somebody editing.
 */
function freeDayRow(free = { day: '', recurring: false, name: '' }) {
  const date = el('input', { type: 'date', name: 'freeDay', required: true });
  const row = el('div', { class: 'row calendar-day' },
    el('label', {}, t('calendar.day', 'Date'), date),
    el('label', { class: 'switch' },
      el('input', { type: 'checkbox', name: 'freeDayRecurring', checked: free.recurring }),
      el('span', { class: 'switch-track' }),
      el('span', { class: 'switch-label', text: t('calendar.everyYear', 'every year') })),
    el('label', {}, t('field.name', 'Name'),
      el('input', { type: 'text', name: 'freeDayName', maxlength: '255', value: free.name })),
    el('button', { type: 'button', class: 'link', text: t('calendar.removeDay', 'remove'), onclick: () => row.remove() }));

  enhanceDateFields(row);
  setDateField(date, free.day);

  return row;
}

/**
 * The hours the weekday boxes say. Each box is held to HOURS_PATTERN, which the
 * browser checks before the form is sent, so every stretch here reads; whether
 * stretches overlap or run backwards is the server's to refuse, which it does by
 * naming the hours.
 */
function calendarHoursOf(form) {
  const hours = [];

  for (const weekday of CALENDAR_WEEK) {
    for (const part of form.elements[`hours${weekday}`].value.split(',')) {
      const found = part.trim().match(/^(\d{2}:\d{2})\s*[-–]\s*(\d{2}:\d{2})$/);
      if (found) hours.push({ weekday, from: found[1], to: found[2] });
    }
  }

  return hours;
}

/** The free days the form's rows say. */
function calendarFreeDaysOf(form) {
  return $$('.calendar-day', form).map((row) => ({
    day: $('input[name="freeDay"]', row).value,
    recurring: $('input[name="freeDayRecurring"]', row).checked,
    name: $('input[name="freeDayName"]', row).value.trim(),
  }));
}

/** Sends the calendar form, making a calendar or correcting one. */
function saveCalendar(form) {
  const hours = calendarHoursOf(form);
  const id = form.elements.id.value;
  const body = JSON.stringify({
    name: form.elements.name.value.trim(),
    description: form.elements.description.value.trim(),
    zone: form.elements.zone.value,
    holidayPlace: chosenPlace(form),
    hours,
    freeDays: calendarFreeDaysOf(form),
    validity: form.elements.validity.value,
  });

  mutate(
    () => (id ? api(`/calendars/${id}`, { method: 'PUT', body }) : api('/calendars', { method: 'POST', body })),
    id ? t('msg.calendarSaved', 'Calendar saved') : t('msg.calendarCreated', 'Calendar created'),
    async () => { resetCalendarForm(); await refreshAll(); },
  );
}

/** Opens a calendar in the form, to correct it. */
function editCalendar(calendar) {
  const form = $('#form-calendar');

  form.elements.id.value = String(calendar.id);
  form.elements.name.value = calendar.name;
  form.elements.description.value = calendar.description;
  form.elements.validity.value = validityOf(calendar);
  fillCalendarForm(form, calendar);

  // Drawn rather than declared with a key, because it carries the calendar's
  // name; see editRole for why the key has to come off.
  const heading = $('#calendar-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('calendarFormTitle', () => {
    heading.textContent = t('calendar.edit', 'Edit the calendar {0}').replace('{0}', calendar.name);
  });

  swapTheLabel($('#calendar-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetCalendarForm, $('#calendar-cancel'));
  form.elements.name.focus();
}

/** Puts the calendar form back to making a new one. */
function resetCalendarForm() {
  const form = $('#form-calendar');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  fillCalendarForm(form, null);

  stopRedrawing('calendarFormTitle');
  swapTheLabel($('#calendar-form-title'), 'calendar.create', 'Add a calendar');
  swapTheLabel($('#calendar-submit'), 'action.create', 'Create');
  $('#calendar-cancel').hidden = true;
  closeFormPopup(form);
}

/** Wires the calendar form. */
function wireCalendars() {
  const form = $('#form-calendar');

  form.addEventListener('submit', (e) => { e.preventDefault(); saveCalendar(form); });
  form.elements.country.addEventListener('change', () => fillRegions(form));
  $('#calendar-add-day').addEventListener('click', () => $('#calendar-free-days').append(freeDayRow()));
  $('#calendar-cancel').addEventListener('click', resetCalendarForm);
}

// ---------------------------------------------------------- service levels

/** A service level's name, or "none" for a ticket or queue owed nothing. */
function levelName(id) {
  if (!id) return t('sla.none', 'none');

  return cache.levels.find((level) => level.id === id)?.name ?? `#${id}`;
}

/**
 * Fills a choice of service level: those still offered, and the one already
 * chosen, retired or not, because it may stay. What choosing nothing means is
 * the caller's to say - no level for a queue, the queue's for a new ticket.
 */
function fillLevelChoices(select, current, nothing) {
  fillSelect(select,
    cache.levels.filter((level) => level.valid || level.id === current)
      .map((level) => ({ value: String(level.id), label: level.name })),
    { placeholder: nothing, labelKey: 'label', valueKey: 'value' });
  select.value = current ? String(current) : '';
}

/** Draws the service levels' card, for whoever sets up queues. */
function loadSlaCard() {
  const calendarOf = (id) => cache.calendars.find((calendar) => calendar.id === id)?.name ?? `#${id}`;
  const minutes = (value) => (value ? String(value) : '–');

  fillTable($('#table-sla tbody'), cache.levels.map((level) => el('tr', { 'data-record': String(level.id) },
    el('td', { class: 'text', text: level.name }),
    el('td', { class: 'text', text: level.calendarId ? calendarOf(level.calendarId) : t('sla.aroundTheClock', 'around the clock') }),
    el('td', { text: minutes(level.firstResponseMinutes) }),
    el('td', { text: minutes(level.solutionMinutes) }),
    el('td', { text: validityWord(level) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editSla(level) }),
      deleteButton({
        label: `${t('entity.sla', 'SLA')} "${level.name}"`,
        path: `/service-levels/${level.id}`,
        message: t('msg.slaDeleted', 'SLA deleted'),
        after: refreshAll,
        things: THINGS.serviceLevels,
      })),
  )), 6, t('sla.empty', 'No SLAs yet.'));

  const form = $('#form-sla');
  if (form && !beingEdited(form) && !form.elements.id.value) fillSlaCalendars(form, null);
}

/** Fills the service level form's choice of calendar, around the clock first. */
function fillSlaCalendars(form, current) {
  fillSelect(form.elements.calendarId,
    cache.calendars.filter((calendar) => calendar.valid || calendar.id === current)
      .map((calendar) => ({ value: String(calendar.id), label: calendar.name })),
    { placeholder: t('sla.aroundTheClock', 'around the clock'), labelKey: 'label', valueKey: 'value' });
  form.elements.calendarId.value = current ? String(current) : '';
}

/** Opens a service level in the form, to correct it. */
function editSla(level) {
  const form = $('#form-sla');

  form.elements.id.value = String(level.id);
  form.elements.name.value = level.name;
  form.elements.description.value = level.description ?? '';
  form.elements.firstResponseMinutes.value = String(level.firstResponseMinutes);
  form.elements.updateMinutes.value = String(level.updateMinutes);
  form.elements.solutionMinutes.value = String(level.solutionMinutes);
  form.elements.warnPercent.value = String(level.warnPercent ?? 0);
  form.elements.validity.value = validityOf(level);
  fillSlaCalendars(form, level.calendarId);

  // Drawn rather than declared with a key, because it carries the level's name;
  // see editRole for why the key has to come off.
  const heading = $('#sla-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('slaFormTitle', () => {
    heading.textContent = t('sla.edit', 'Edit the SLA {0}').replace('{0}', level.name);
  });

  swapTheLabel($('#sla-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetSlaForm, $('#sla-cancel'));
  form.elements.name.focus();
}

/** Puts the service level form back to making a new one. */
function resetSlaForm() {
  const form = $('#form-sla');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  fillSlaCalendars(form, null);

  stopRedrawing('slaFormTitle');
  swapTheLabel($('#sla-form-title'), 'sla.create', 'Add an SLA');
  swapTheLabel($('#sla-submit'), 'action.create', 'Create');
  $('#sla-cancel').hidden = true;
  closeFormPopup(form);
}

/** Sends the service level form, making a level or correcting one. */
function saveSla(form) {
  const id = form.elements.id.value;
  const calendar = form.elements.calendarId.value;
  const body = JSON.stringify({
    name: form.elements.name.value.trim(),
    description: form.elements.description.value.trim(),
    firstResponseMinutes: Number(form.elements.firstResponseMinutes.value),
    updateMinutes: Number(form.elements.updateMinutes.value),
    solutionMinutes: Number(form.elements.solutionMinutes.value),
    warnPercent: Number(form.elements.warnPercent.value),
    validity: form.elements.validity.value,

    // Said out loud when there is none: a calendar sent as nothing cannot be
    // told apart from one that was not sent, and a correction would keep it.
    ...(calendar ? { calendarId: Number(calendar) } : { clearCalendar: true }),
  });

  mutate(
    () => (id ? api(`/service-levels/${id}`, { method: 'PUT', body }) : api('/service-levels', { method: 'POST', body })),
    id ? t('msg.slaSaved', 'SLA saved') : t('msg.slaCreated', 'SLA created'),
    async () => { resetSlaForm(); await refreshAll(); },
  );
}

/** Wires the service level form. */
function wireSla() {
  const form = $('#form-sla');

  form.addEventListener('submit', (e) => { e.preventDefault(); saveSla(form); });
  $('#sla-cancel').addEventListener('click', resetSlaForm);
}

// -------------------------------------------------------------- automation

/**
 * What each step a macro can take is called. The server names them as QubitDesk
 * names its ticket macro actions, which is right for the wire and nobody's word
 * on a screen.
 */
const MACRO_STEP_TITLES = {
  StateSet: 'Set the state',
  PrioritySet: 'Set the priority',
  TypeSet: 'Set the type',
  TeamSet: 'Move to a team',
  OwnerSet: 'Set the owner',
  ResponsibleSet: 'Set the responsible',
  LockSet: 'Lock or unlock',
  TitleSet: 'Set the title',
  ContactSet: 'Set the contact',
  OrganisationSet: 'Set the organisation',
  ArticleCreate: 'Add an article',
  TicketDelete: 'Delete the ticket',
  DynamicFieldSet: 'Set a field',
};

/** A step a macro can take, in the reader's language. */
function macroStepName(type) {
  return t(`macrostep.${type}`, MACRO_STEP_TITLES[type] ?? type);
}

/**
 * How many steps one macro holds, as model.MaxMacroActions says. Written here
 * because the form needs it before it has asked anything;
 * TestTheRowsAFormAddsStopWhereTheServerDoes holds the two together.
 */
const MAX_MACRO_STEPS = 50;

/**
 * Fills the automation screen, for whoever may set it up. What a step and a
 * job's criteria can name is read through the automation's own choices, which
 * the right to set it up reads alone: a role allowed the automation and not the
 * tickets, the accounts or the customers was offered nothing to choose, while
 * the server took a step naming any record that is there.
 */
async function loadAutomation() {
  if (!can('automation:write')) {
    cache.macros = [];
    cache.macroSteps = [];
    cache.plans = [];
    cache.planEvents = [];
    cache.jobs = [];

    return;
  }

  const [macros, plans, jobs, choices] = await Promise.all(
    ['/macros', '/exec-plans', '/jobs', '/automation/choices'].map((path) => api(path)),
  );

  cache.macros = macros?.items ?? [];
  cache.macroSteps = macros?.steps ?? [];
  cache.plans = plans?.items ?? [];
  cache.planEvents = plans?.events ?? [];
  cache.jobs = jobs?.items ?? [];
  cache.stepChoices = filterChoicesOf(choices);

  fillTable($('#table-macro tbody'), cache.macros.map(macroRow), 4, t('macro.empty', 'No macros yet.'));
  fillSelect($('#macro-step-kind'),
    cache.macroSteps.map((step) => ({ value: step.type, label: macroStepName(step.type) })),
    { labelKey: 'label', valueKey: 'value' });

  const form = $('#form-macro');
  if (form && !beingEdited(form) && !form.elements.id.value) fillMacroSteps([]);

  fillTable($('#table-plan tbody'), cache.plans.map(planRow), 4, t('plan.empty', 'No execution plans yet.'));

  const planForm = $('#form-plan');
  if (planForm && !beingEdited(planForm) && !planForm.elements.id.value) fillPlanForm(planForm, null);

  fillTable($('#table-job tbody'), cache.jobs.map(jobRow), 6, t('job.empty', 'No jobs yet.'));
  fillSelect($('#job-macro-kind'),
    cache.macros.filter((macro) => macro.valid).map((macro) => ({ value: String(macro.id), label: macro.name })),
    { labelKey: 'label', valueKey: 'value' });

  const jobForm = $('#form-job');
  if (jobForm && !beingEdited(jobForm) && !jobForm.elements.id.value) fillJobForm(jobForm, null);
  showRowBounds();

  fillSelect($('#form-run')?.elements.job,
    cache.jobs.map((job) => ({ value: String(job.id), label: job.name })),
    { labelKey: 'label', valueKey: 'value' });
  await loadRuns();
}

/** One macro as a row of its card's table, its steps named in their order. */
function macroRow(macro) {
  const steps = macro.actions.map((action) => macroStepName(action.type)).join(', ');

  return el('tr', { 'data-record': String(macro.id) },
    el('td', { class: 'text', text: macro.name }),
    el('td', { class: 'text', text: steps || t('macro.noSteps', 'none') }),
    el('td', { text: validityWord(macro) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editMacro(macro) }),
      deleteButton({
        label: `${t('entity.macro', 'Macro')} "${macro.name}"`,
        path: `/macros/${macro.id}`,
        message: t('msg.macroDeleted', 'Macro deleted'),
        after: refreshAll,
        things: THINGS.macros,
      })),
  );
}

/** Puts a macro's steps into the form in their order, or none for a new one. */
function fillMacroSteps(actions) {
  $('#macro-steps').replaceChildren(...actions.map((action) => macroStepRow(action.type, action.parameters)));
  showRowBounds();
}

/**
 * Turns a button that adds a row off once its list holds as many as the server
 * keeps - a macro's steps, a job's macros - rather than letting somebody add one
 * more and be refused the whole record on Save, and while there is nothing to
 * add.
 */
function showRowBounds() {
  for (const [button, choice, rows, most] of [
    ['#macro-add-step', '#macro-step-kind', '#macro-steps > li', MAX_MACRO_STEPS],
    ['#job-add-macro', '#job-macro-kind', '#job-macros > li', MAX_JOB_MACROS],
  ]) {
    const add = $(button);
    if (add) add.disabled = !$(choice)?.options.length || $$(rows).length >= most;
  }
}

/**
 * Marks a form as being filled in once the rows it keeps in order change.
 * Adding, moving and taking out a row raise no input event, and a reload would
 * otherwise put the form back to what the server holds and take the rows with
 * it.
 */
function rowsChanged(form) {
  form.dataset.editing = 'yes';
  showRowBounds();
}

/**
 * One step of the macro form: what it does, a field for each value it reads in
 * the order its definition gives them, and the buttons that move it and take it
 * out. A step stays the kind it was added as; another kind is another step.
 */
function macroStepRow(type, parameters = {}) {
  const definition = cache.macroSteps.find((step) => step.type === type);
  const row = el('li', { 'data-step': type });
  const name = el('strong', {});

  // Declared with its key, so that a change of language reaches a step drawn
  // before it.
  swapTheLabel(name, `macrostep.${type}`, MACRO_STEP_TITLES[type] ?? type);

  row.append(
    orderedHead(row, name, '#macro-step-kind'),
    el('div', { class: 'grid' },
      ...(definition?.parameters ?? []).map((parameter) => stepField(parameter, parameters[parameter.name] ?? '', parameters[`${parameter.name}Html`]))),
  );

  if (type === 'StateSet') showWaiting(row);
  if (type === 'DynamicFieldSet') showFieldValue(row);

  return row;
}

/**
 * The line heading a row of a list a form keeps in order: what the row is, and
 * the buttons that move it and take it out. The buttons are declared with their
 * keys, so that a change of language reaches a row drawn before it; a row taken
 * out hands the focus to the choice of the next one to add.
 */
function orderedHead(row, name, next) {
  const button = (mark, press) => {
    const made = el('button', { type: 'button', class: `link ${mark}` });
    made.addEventListener('click', () => press(made));

    return made;
  };
  const up = button('ordered-up', (pressed) => moveRow(row, pressed, -1));
  const down = button('ordered-down', (pressed) => moveRow(row, pressed, 1));
  const out = button('ordered-remove', () => {
    const form = row.closest('form');

    row.remove();
    rowsChanged(form);
    $(next).focus();
  });

  swapTheLabel(up, 'macro.up', 'move up');
  swapTheLabel(down, 'macro.down', 'move down');
  swapTheLabel(out, 'macro.removeStep', 'remove');

  return el('div', { class: 'row ordered-head' }, name, up, down, out);
}

/**
 * Moves a row one place up or down. Moving a node takes the focus off it, so the
 * button that was pressed is given it back: somebody moving a row from the
 * keyboard presses again to move it further - or, at an end, where that move is
 * no longer offered, the move the row can still make is.
 */
function moveRow(row, button, by) {
  const neighbour = by < 0 ? row.previousElementSibling : row.nextElementSibling;
  if (!neighbour) return;

  if (by < 0) neighbour.before(row);
  else neighbour.after(row);

  const atTheEnd = getComputedStyle(button).visibility === 'hidden';
  (atTheEnd ? row.querySelector(by < 0 ? '.ordered-down' : '.ordered-up') : button).focus();
  rowsChanged(row.closest('form'));
}

/**
 * A step's field for one value it reads, as the value's kind asks: a record
 * chosen by its id, a channel, a switch, a number of minutes or a text, bounded
 * as the server bounds it, one of several lines with the markup it was formatted
 * with. A person, a contact or an organisation can be left empty, which is how a
 * step takes the ticket's away; a record a step needs is chosen rather than
 * defaulted to whichever comes first.
 *
 * The fields carry no name, so that a draft of the form leaves them alone: a
 * step is a row the script makes, and a draft can only put values back into
 * fields that are there.
 */
function stepField(parameter, value, markup) {
  if (parameter.kind === 'switch') return stepSwitch(parameter, value);
  if (parameter.kind === 'fieldValue') return stepFieldValue(parameter, value);
  if (parameter.kind === 'contact' || parameter.kind === 'organisation') return searchedStep(parameter, value);

  let control;

  if (parameter.kind === 'text') {
    control = el('input', { type: 'text', maxlength: String(parameter.max), required: parameter.required, value });
  } else if (parameter.kind === 'longText') {
    control = el('text-editor', { rows: '4', maxlength: String(parameter.max), required: parameter.required });
    control.write(value, markup);
  } else if (parameter.kind === 'minutes') {
    control = el('input', {
      type: 'number', min: '0', max: String(parameter.max), step: '1', required: parameter.required, value,
    });
  } else {
    let placeholder = t('ticket.nobody', 'nobody');
    if (parameter.required) placeholder = parameter.kind === 'channel' ? undefined : t('macro.choose', 'Choose one');

    control = el('select', { required: parameter.required });
    fillSelect(control, stepChoices(parameter.kind, value), { placeholder, labelKey: 'label', valueKey: 'value' });
    if (value || placeholder) control.value = value;
  }

  control.dataset.parameter = parameter.name;

  return fieldLabelled(parameter.name, control, parameter.kind === 'text' || parameter.kind === 'longText');
}

/** A label naming a field as FIELD_NAMES does, around its control. */
function fieldLabelled(name, control, wide = false) {
  const label = el('label', wide ? { class: 'wide' } : {});

  swapTheLabel(label, `field.${name}`, FIELD_NAMES[name] ?? name);
  label.append(control);

  return label;
}

/**
 * What a step can name of one kind: the records still offered, and the one it
 * names already, retired or not, so that opening a macro does not quietly change
 * it - the server refuses a retired one on Save and says which step names it.
 */
function stepChoices(kind, current) {
  const { queues, states, priorities, types } = cache.stepChoices;
  const kept = (items) => items.filter((item) => item.valid || String(item.id) === current);
  const byId = new Map(queues.map((queue) => [queue.id, queue]));

  const choices = {
    state: () => kept(states).filter((state) => state.type !== 'merged')
      .map((state) => ({ value: String(state.id), label: statusName(state.name) })),
    priority: () => kept(priorities)
      .map((priority) => ({ value: String(priority.id), label: priorityName(priority.name) })),
    type: () => kept(types).map((type) => ({ value: String(type.id), label: ticketTypeName(type.name) })),
    queue: () => kept(queues).map((queue) => ({ value: String(queue.id), label: queuePath(queue, byId) }))
      .sort((a, b) => a.label.localeCompare(b.label)),
    user: () => cache.stepChoices.accounts.map((user) => ({ value: String(user.id), label: user.name })),
    channel: () => AGENT_CHANNELS.map((channel) => ({ value: channel, label: channelName(channel) })),
    field: () => cache.stepChoices.ticketFields
      .filter((field) => field.field.startsWith('dynamic.') && (field.valid || field.field === `dynamic.${current}`))
      .map((field) => ({
        value: field.field.slice('dynamic.'.length),
        label: fieldLabel({ name: field.field.slice('dynamic.'.length), label: field.label }),
      })),
  }[kind]?.() ?? [];

  if (current && !choices.some((choice) => choice.value === current)) {
    choices.unshift({ value: current, label: `#${current}` });
  }

  return choices;
}

/**
 * Where a step setting a dynamic field keeps what it writes: a field nobody
 * sees, carrying the value as the server reads it - several of a list one per
 * line - beside the control showFieldValue draws for the field chosen.
 */
function stepFieldValue(parameter, value) {
  const kept = el('input', { type: 'hidden', value });
  const label = el('label', { class: 'step-field-value' });

  kept.dataset.parameter = parameter.name;
  swapTheLabel(label, `field.${parameter.name}`, FIELD_NAMES[parameter.name] ?? parameter.name);
  label.append(kept);

  return label;
}

/**
 * Draws the value a step setting a dynamic field writes as the field chosen
 * takes it - one of its list or nothing, several of it, ticked or not, a day,
 * a moment, or a text - and draws it again whenever another field is chosen;
 * what the control holds goes into the field beside it.
 */
function showFieldValue(row) {
  const field = $('[data-parameter="field"]', row);
  const kept = $('[data-parameter="value"]', row);
  const label = kept?.closest('label');
  if (!field || !kept || !label) return;

  const keep = (values) => { kept.value = values.join('\n'); };

  const draw = () => {
    const chosen = cache.stepChoices.ticketFields.find((one) => one.field === `dynamic.${field.value}`);
    const held = kept.value ? kept.value.split('\n') : [];
    const options = () => (chosen?.options ?? []).map((option) => el('option', { value: option.key, text: option.label }));
    let control;

    for (const old of $$(':scope > :not([data-parameter])', label)) old.remove();

    switch (chosen?.type) {
      case 'selection':
        control = el('select', {}, el('option', { value: '', text: t('ticket.nobody', 'nobody') }), ...options());
        control.value = held[0] ?? '';
        control.addEventListener('change', () => keep(control.value ? [control.value] : []));
        break;
      case 'multiselect':
        control = el('select', { multiple: true, size: '4' }, ...options());
        for (const option of control.options) option.selected = held.includes(option.value);
        control.addEventListener('change', () => keep([...control.selectedOptions].map((option) => option.value)));
        break;
      case 'checkbox':
        control = el('select', {},
          el('option', { value: '', text: t('filter.no', 'no') }), el('option', { value: '1', text: t('filter.yes', 'yes') }));
        control.value = held[0] === '1' ? '1' : '';
        control.addEventListener('change', () => keep(control.value ? ['1'] : []));
        break;
      case 'date':
        control = el('input', { type: 'date', value: held[0] ?? '' });
        control.addEventListener('change', () => keep(control.value ? [control.value] : []));
        break;
      case 'datetime': {
        const moment = held[0] ? dayAndTimeIn(held[0], readerZone()) : { day: '', time: '' };
        const day = el('input', { type: 'date', value: moment.day });
        const time = el('input', { type: 'time', value: moment.time });
        const write = () => keep(day.value ? [momentIn(day.value, time.value, readerZone()).replace('.000Z', 'Z')] : []);

        day.addEventListener('change', write);
        time.addEventListener('change', write);
        control = el('span', { class: 'box-pair' }, day, time);
        break;
      }
      case 'textarea':
        control = el('textarea', { rows: '3', maxlength: String(chosen.maxLength || MAX_FIELD_VALUE_LENGTH) });
        control.value = held[0] ?? '';
        control.addEventListener('input', () => keep(control.value.trim() ? [control.value] : []));
        break;
      default:
        control = el('input', { type: 'text', maxlength: String(MAX_FIELD_VALUE_LENGTH), value: held[0] ?? '' });
        control.addEventListener('input', () => keep(control.value.trim() ? [control.value.trim()] : []));
    }

    label.append(control);
    enhanceDateFields(label);
  };

  field.addEventListener('change', () => { keep([]); draw(); });
  draw();
}

/** A step's switch, which the server reads as "true" or "false". */
function stepSwitch(parameter, value) {
  const box = el('input', { type: 'checkbox', checked: value === 'true' });
  const words = el('span', { class: 'switch-label' });

  box.dataset.parameter = parameter.name;
  swapTheLabel(words, `field.${parameter.name}`, FIELD_NAMES[parameter.name] ?? parameter.name);

  return el('label', { class: 'switch' }, box, el('span', { class: 'switch-track' }), words);
}

/** What the search beside a step's contact or organisation is called. */
const STEP_SEARCHES = {
  contact: { label: ['ticket.contactSearch', 'Find the contact'], hint: ['ticket.contactSearchHint', 'name or address'] },
  organisation: {
    label: ['customer.organisationSearch', 'Find the organisation'],
    hint: ['customer.organisationSearchHint', 'name or number'],
  },
};

/**
 * Where a step searches for a contact or an organisation: the automation's own
 * searches, which the right to set it up reads. The paths alone: how an entry
 * is written is SEARCHED_KINDS', which is declared further down and read when a
 * step is drawn, because reading it here, while the script is still being run,
 * stopped the whole script before anything was wired.
 */
const STEP_SEARCH_PATHS = {
  contact: '/automation/contacts',
  organisation: '/automation/organisations',
};

/**
 * A step's choice of contact or organisation, each of which runs to thousands:
 * a box to search in and a select of what it finds, as every such choice is -
 * see SEARCHED_KINDS. The one the step names is kept among the options whatever
 * a search finds, and named once its record has been read.
 */
function searchedStep(parameter, value) {
  const kind = { path: STEP_SEARCH_PATHS[parameter.kind], describe: SEARCHED_KINDS[parameter.kind].describe };
  const words = STEP_SEARCHES[parameter.kind];
  const select = el('select', {});
  const reads = can('automation:write');
  let asked = 0;
  let typing;

  select.dataset.parameter = parameter.name;

  const offer = (entries, keep) => {
    const choices = entries.map((entry) => ({ value: String(entry.id), label: kind.describe(entry) }));
    if (keep && !choices.some((choice) => choice.value === keep.value)) choices.unshift(keep);

    fillSelect(select, choices, { placeholder: t('ticket.nobody', 'nobody'), labelKey: 'label', valueKey: 'value' });
    select.value = keep?.value ?? '';
  };

  offer([], keptEntry(value, ''));

  if (value && reads) {
    api(`${kind.path}?id=${encodeURIComponent(value)}`)
      .then((found) => {
        const record = found?.items?.[0];
        if (record && select.value === value) offer([], keptEntry(value, kind.describe(record)));
      })
      .catch((err) => toastFailure(err));
  }

  if (!reads) return fieldLabelled(parameter.name, select);

  const search = el('input', {
    type: 'search',
    maxlength: '255',
    placeholder: t(...words.hint),
    'data-i18n-placeholder': words.hint[0],
    'data-i18n-placeholder-source': words.hint[1],
  });
  const searchLabel = el('label', {});

  swapTheLabel(searchLabel, ...words.label);
  searchLabel.append(search);

  search.addEventListener('input', () => {
    clearTimeout(typing);
    typing = setTimeout(async () => {
      const mine = ++asked;
      const query = new URLSearchParams({ limit: String(SEARCH_OFFERS), valid: 'true' });
      if (search.value.trim()) query.set('q', search.value.trim());

      try {
        const entries = (await api(`${kind.path}?${query}`))?.items ?? [];
        const kept = select.value
          ? { value: select.value, label: select.selectedOptions[0]?.textContent ?? `#${select.value}` }
          : null;

        // A later search, or a form put back in the meantime, has the say.
        if (mine === asked && select.isConnected) offer(entries, kept);
      } catch (err) {
        toastFailure(err);
      }
    }, 300);
  });

  return el('div', { class: 'grid-passthrough' }, searchLabel, fieldLabelled(parameter.name, select));
}

/**
 * Shows the minutes a waiting state waits for beside a state that waits, and
 * asks for them there: the server wants them for such a state and refuses them
 * for any other.
 */
function showWaiting(row) {
  const state = $('[data-parameter="stateId"]', row);
  const minutes = $('[data-parameter="pendingMinutes"]', row);
  if (!state || !minutes) return;

  const show = () => {
    const chosen = cache.stepChoices.states.find((candidate) => String(candidate.id) === state.value);
    const waits = chosen?.type === 'pending-reminder' || chosen?.type === 'pending-auto';

    minutes.closest('label').hidden = !waits;
    minutes.required = waits;
    minutes.min = waits ? '1' : '0';
    if (!waits) minutes.value = '';
  };

  state.addEventListener('change', show);
  show();
}

/** The steps the form holds, in order, with what each of their fields says. */
function macroStepsOf() {
  return $$('#macro-steps > li').map((row) => {
    const parameters = {};

    for (const field of $$('[data-parameter]', row)) {
      const name = field.dataset.parameter;
      const value = field.type === 'checkbox' ? String(field.checked) : field.value.trim();

      if (value) Object.assign(parameters, field.written?.(name) ?? { [name]: value });
    }

    return { type: row.dataset.step, parameters };
  });
}

/**
 * EXPERT_MODES are the forms that can be written as the JSON they send, beside
 * their fields: the expert mode for whatever the fields do not say, and for
 * copying a whole record from one installation to another. Both edit one
 * document - opening the JSON writes what the fields hold, closing it fills the
 * fields from what was written - and the server checks what is sent either
 * way, so the JSON can keep nothing the fields could not.
 */
const EXPERT_MODES = new WeakMap();

/**
 * Lets form be written as its JSON. bodyOf is what the form would send, fill
 * puts a document into its fields. The JSON stands under the form's heading and
 * the switch beside its buttons; while it is open every field is put away and
 * the browser's own checks with them, which the server makes instead.
 */
function expertMode(form, { bodyOf, fill }) {
  const area = el('textarea', {
    class: 'expert-json', rows: '18', spellcheck: 'false', autocomplete: 'off', 'data-expert-json': '',
  });
  const toggle = el('button', { type: 'button', class: 'link', 'data-expert': '' });
  const open = () => form.classList.contains('expert');

  const draw = () => {
    toggle.textContent = open() ? t('expert.hide', 'back to the form') : t('expert.show', 'expert mode (JSON)');
    area.setAttribute('aria-label', t('expert.json', 'What this form sends, as JSON'));
  };

  redrawable(`expert-${form.getAttribute('id')}`, draw);

  const close = () => {
    form.classList.remove('expert');
    form.noValidate = false;
    draw();
  };

  form.querySelector(':scope > h3')?.after(area);
  form.querySelector(':scope > .row:last-child')?.append(toggle);

  toggle.addEventListener('click', () => {
    if (!open()) {
      area.value = JSON.stringify(bodyOf(form), null, 2);
      form.classList.add('expert');
      form.noValidate = true;
      draw();

      // A value set from script leaves the caret at its end, and focusing it
      // there scrolls a long document to its foot.
      area.setSelectionRange(0, 0);
      area.focus();
      area.scrollTop = 0;

      return;
    }

    const body = writtenJSON(area);
    if (!body) return;

    fill(form, body);
    close();
  });

  EXPERT_MODES.set(form, { body: () => (open() ? writtenJSON(area) : bodyOf(form)), close });
}

/**
 * What form sends: its JSON where the expert mode is open, which is null after
 * saying why where it cannot be read, and otherwise what its fields hold.
 */
function sentBody(form, bodyOf) {
  return EXPERT_MODES.get(form)?.body() ?? bodyOf(form);
}

/** Puts a form's expert mode away, back to its fields. */
function closeExpertMode(form) {
  EXPERT_MODES.get(form)?.close();
}

/** writtenJSON is the object a JSON field holds, or null after saying why it holds none. */
function writtenJSON(area) {
  let value;

  try {
    value = JSON.parse(area.value);
  } catch (err) {
    toastFailure(err, t('expert.unreadable', 'The JSON cannot be read'));

    return null;
  }

  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    toast(t('expert.notAnObject', 'The JSON has to be one object, in braces.'), 'error');

    return null;
  }

  return value;
}

/** What the macro form's fields would send. */
function macroBodyOf(form) {
  return {
    name: form.elements.name.value.trim(),
    description: form.elements.description.value.trim(),
    actions: macroStepsOf(),
    validity: form.elements.validity.value,
  };
}

/** Puts a macro, or what is written of one, into the macro form's fields. */
function fillMacroForm(form, macro) {
  form.elements.name.value = macro.name ?? '';
  form.elements.description.value = macro.description ?? '';
  form.elements.validity.value = validityOf(macro);
  fillMacroSteps(Array.isArray(macro.actions) ? macro.actions : []);
}

/** Sends the macro form, making a macro or correcting one. */
function saveMacro(form) {
  const id = form.elements.id.value;
  const sent = sentBody(form, macroBodyOf);
  if (!sent) return;

  const body = JSON.stringify(sent);

  mutate(
    () => (id ? api(`/macros/${id}`, { method: 'PUT', body }) : api('/macros', { method: 'POST', body })),
    id ? t('msg.macroSaved', 'Macro saved') : t('msg.macroCreated', 'Macro created'),
    async () => { resetMacroForm(); await refreshAll(); },
  );
}

/** Opens a macro in the form, to correct it. */
function editMacro(macro) {
  const form = $('#form-macro');

  closeExpertMode(form);
  form.elements.id.value = String(macro.id);
  fillMacroForm(form, macro);

  // Drawn rather than declared with a key, because it carries the macro's name;
  // see editRole for why the key has to come off.
  const heading = $('#macro-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('macroFormTitle', () => {
    heading.textContent = t('macro.edit', 'Edit the macro {0}').replace('{0}', macro.name);
  });

  swapTheLabel($('#macro-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetMacroForm, $('#macro-cancel'));
  form.elements.name.focus();
}

/** Puts the macro form back to making a new one. */
function resetMacroForm() {
  const form = $('#form-macro');
  if (!form) return;

  closeExpertMode(form);
  form.reset();
  form.elements.id.value = '';
  fillMacroSteps([]);

  stopRedrawing('macroFormTitle');
  swapTheLabel($('#macro-form-title'), 'macro.create', 'Add a macro');
  swapTheLabel($('#macro-submit'), 'action.create', 'Create');
  $('#macro-cancel').hidden = true;
  closeFormPopup(form);
}

/**
 * What each ticket event is called: those a plan can run on, and the ones only
 * the application raises, which a notification is sent on alone. The server
 * names them as QubitDesk names its ticket events.
 */
const PLAN_EVENT_TITLES = {
  TicketCreate: 'Ticket opened',
  TicketTitleUpdate: 'Title changed',
  TicketQueueUpdate: 'Moved to another team',
  TicketStateUpdate: 'State changed',
  TicketPriorityUpdate: 'Priority changed',
  TicketTypeUpdate: 'Type changed',
  TicketOwnerUpdate: 'Owner changed',
  TicketResponsibleUpdate: 'Responsible changed',
  TicketCustomerUpdate: 'Contact or organisation changed',
  TicketLockUpdate: 'Locked or unlocked',
  TicketPendingTimeUpdate: 'Waiting time changed',
  ArticleCreate: 'Article added',
  TicketPendingReminderReached: 'Reminder due',
  TicketLockTimeout: 'Lock ran out',
  TicketFirstResponseWarning: 'First response due soon',
  TicketFirstResponseOverdue: 'First response overdue',
  TicketUpdateWarning: 'Next response due soon',
  TicketUpdateOverdue: 'Next response overdue',
  TicketSolutionWarning: 'Solution due soon',
  TicketSolutionOverdue: 'Solution overdue',
};

/** An event a plan can run on, in the reader's language. */
function planEventName(event) {
  return t(`planevent.${event}`, PLAN_EVENT_TITLES[event] ?? event);
}

/** When a plan runs, in words: its weekdays and times, or the events it waits for. */
function planWhen(plan) {
  if (plan.type === 'EventBased') return plan.events.map(planEventName).join(', ');

  const days = CALENDAR_WEEK.filter((day) => plan.weekdays.includes(day)).map((day) => weekdayName(day, 'short'));

  return fillIn(t('plan.atTimes', '{0} at {1}'), [days.join(', '), plan.times.join(', ')]);
}

/** One plan as a row of its card's table. */
function planRow(plan) {
  return el('tr', { 'data-record': String(plan.id) },
    el('td', { class: 'text', text: plan.name }),
    el('td', { class: 'text', text: planWhen(plan) }),
    el('td', { text: validityWord(plan) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editPlan(plan) }),
      deleteButton({
        label: `${t('entity.plan', 'Execution plan')} "${plan.name}"`,
        path: `/exec-plans/${plan.id}`,
        message: t('msg.planDeleted', 'Execution plan deleted'),
        after: refreshAll,
        things: THINGS.plans,
      })),
  );
}

/**
 * Fills the plan form from a plan, or for a new one: a switch for each weekday,
 * Monday first, and one for each event the server lists, on as the plan has
 * them. The switches carry no name, for the reason the steps of a macro carry
 * none.
 */
function fillPlanForm(form, plan) {
  form.elements.type.value = plan?.type ?? 'TimeBased';
  form.elements.times.value = (plan?.times ?? []).join(', ');

  $('#plan-weekdays').replaceChildren(...CALENDAR_WEEK.map((day) =>
    choiceSwitch({ 'data-weekday': String(day) }, weekdayName(day), plan?.weekdays.includes(day) ?? false)));
  $('#plan-events').replaceChildren(...cache.planEvents.map((event) =>
    choiceSwitch({ 'data-event': event }, planEventName(event), plan?.events.includes(event) ?? false)));

  showPlanKind(form);
}

/** One switch of a form's choice of several - a weekday, an event - on or off, told apart by its mark. */
function choiceSwitch(mark, words, on) {
  return el('label', { class: 'switch perm-switch' },
    el('input', { type: 'checkbox', checked: on, ...mark }),
    el('span', { class: 'switch-track' }),
    el('span', { class: 'perm-name', text: words }));
}

/**
 * Shows what the plan's kind reads and puts the other kind's away. A hidden
 * field that is still required cannot be submitted past, so the times are
 * required only while they are on screen.
 */
function showPlanKind(form) {
  const timed = form.elements.type.value === 'TimeBased';

  $('#plan-time').hidden = !timed;
  $('#plan-event').hidden = timed;
  form.elements.times.required = timed;
}

/**
 * Sends the plan form, making a plan or correcting one. The other kind's values
 * go as nothing, because the server refuses them for a plan they do not apply
 * to rather than keeping them to look as if they did.
 */
function savePlan(form) {
  const id = form.elements.id.value;
  const timed = form.elements.type.value === 'TimeBased';
  const on = (selector) => $$(selector, form).filter((box) => box.checked);
  const body = JSON.stringify({
    name: form.elements.name.value.trim(),
    description: form.elements.description.value.trim(),
    type: form.elements.type.value,
    weekdays: timed ? on('[data-weekday]').map((box) => Number(box.dataset.weekday)) : [],
    times: timed ? form.elements.times.value.split(',').map((time) => time.trim()).filter(Boolean) : [],
    events: timed ? [] : on('[data-event]').map((box) => box.dataset.event),
    validity: form.elements.validity.value,
  });

  mutate(
    () => (id ? api(`/exec-plans/${id}`, { method: 'PUT', body }) : api('/exec-plans', { method: 'POST', body })),
    id ? t('msg.planSaved', 'Execution plan saved') : t('msg.planCreated', 'Execution plan created'),
    async () => { resetPlanForm(); await refreshAll(); },
  );
}

/** Opens a plan in the form, to correct it. */
function editPlan(plan) {
  const form = $('#form-plan');

  form.elements.id.value = String(plan.id);
  form.elements.name.value = plan.name;
  form.elements.description.value = plan.description;
  form.elements.validity.value = validityOf(plan);
  fillPlanForm(form, plan);

  // Drawn rather than declared with a key, because it carries the plan's name;
  // see editRole for why the key has to come off.
  const heading = $('#plan-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('planFormTitle', () => {
    heading.textContent = t('plan.edit', 'Edit the execution plan {0}').replace('{0}', plan.name);
  });

  swapTheLabel($('#plan-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetPlanForm, $('#plan-cancel'));
  form.elements.name.focus();
}

/** Puts the plan form back to making a new one. */
function resetPlanForm() {
  const form = $('#form-plan');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  fillPlanForm(form, null);

  stopRedrawing('planFormTitle');
  swapTheLabel($('#plan-form-title'), 'plan.create', 'Add an execution plan');
  swapTheLabel($('#plan-submit'), 'action.create', 'Create');
  $('#plan-cancel').hidden = true;
  closeFormPopup(form);
}

/**
 * How many macros one job runs, as model.MaxJobMacros says; written here for
 * the reason MAX_MACRO_STEPS is.
 */
const MAX_JOB_MACROS = 20;

/** What started a run, in words. */
const RUN_TRIGGER_TITLES = {
  manual: 'by hand',
  time: "at its plan's time",
  event: 'on an event',
};

/** What started a run, in the reader's language. */
function runTriggerName(trigger) {
  return t(`runtrigger.${trigger}`, RUN_TRIGGER_TITLES[trigger] ?? trigger);
}

/** A macro's name, or its number where it is gone. */
function macroName(id) {
  return cache.macros.find((macro) => macro.id === id)?.name ?? `#${id}`;
}

/** One job as a row of its card's table. */
function jobRow(job) {
  const planName = (id) => cache.plans.find((plan) => plan.id === id)?.name ?? `#${id}`;

  return el('tr', { 'data-record': String(job.id) },
    el('td', { class: 'text', text: job.name }),
    el('td', { class: 'text', text: job.macroIds.map(macroName).join(', ') }),
    el('td', { class: 'text', text: job.planIds.map(planName).join(', ') || t('job.byHandOnly', 'by hand only') }),
    el('td', { text: fmtMoment(job.lastRunAt) }),
    el('td', { text: validityWord(job) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editJob(job) }),
      el('button', { class: 'link', text: t('job.run', 'run now'), onclick: (e) => runJob(job, e.currentTarget) }),
      deleteButton({
        label: `${t('entity.job', 'Job')} "${job.name}"`,
        path: `/jobs/${job.id}`,
        message: t('msg.jobDeleted', 'Job deleted'),
        after: refreshAll,
        things: THINGS.jobs,
      })),
  );
}

/**
 * Runs a job now, says what it did, and shows its runs below. On a few hundred
 * tickets the run takes a while.
 */
function runJob(job, button) {
  turnOffWhile(button, () => mutate(
    () => api(`/jobs/${job.id}/run`, { method: 'POST' }),
    null,
    async (run) => {
      toast(fillIn(t('job.ran', 'The job ran on {0} ticket(s): {1} changed, {2} refused.'),
        [run.tickets, run.changed, run.failed]), 'ok');
      $('#form-run').elements.job.value = String(job.id);
      await refreshAll();
    },
  ));
}

/**
 * Fills the job form from a job, or for a new one: the filter its tickets are
 * found by, the macros in the order the job runs them, and a switch for every
 * plan still offered and every plan the job already names.
 */
function fillJobForm(form, job) {
  fillFilter($('#job-filter'), cache.stepChoices, job?.filter);

  $('#job-macros').replaceChildren(...(job?.macroIds ?? []).map(jobMacroRow));
  $('#job-plans').replaceChildren(...cache.plans
    .filter((plan) => plan.valid || job?.planIds.includes(plan.id))
    .map((plan) => choiceSwitch({ 'data-plan': String(plan.id) }, plan.name, job?.planIds.includes(plan.id) ?? false)));

  showRowBounds();
}

/**
 * The automation's choices as a filter offers them: the records each field can
 * name - retired ones among them, because something may well be about the
 * tickets still carrying one - and the fields themselves, each with its kind
 * and the operators it is compared with. Nothing read yet is every list empty.
 */
function filterChoicesOf(choices) {
  return {
    queues: choices?.queues ?? [],
    states: choices?.states ?? [],
    priorities: choices?.priorities ?? [],
    types: choices?.types ?? [],
    accounts: choices?.accounts ?? [],
    serviceLevels: choices?.serviceLevels ?? [],
    ticketFields: choices?.ticketFields ?? [],
  };
}

/** What a filter's fields ask, in words. The server names them as QubitDesk names its fields. */
const FILTER_FIELD_TITLES = {
  queue: 'Team',
  state: 'State',
  stateType: 'State type',
  priority: 'Priority',
  type: 'Ticket type',
  owner: 'Owner',
  responsible: 'Responsible agent',
  ownerOutOfOffice: 'Owner away',
  ownerSubstitute: 'Owner\'s substitute',
  responsibleOutOfOffice: 'Responsible agent away',
  responsibleSubstitute: 'Responsible agent\'s substitute',
  serviceLevel: 'SLA/service agreement',
  channel: 'Way in',
  locked: 'Locked',
  title: 'Title',
  escalated: 'Overdue',
  pendingOver: 'Waiting time over',
};

/** How a filter's conditions compare, in words. */
const FILTER_OPERATOR_TITLES = {
  in: 'is one of',
  notIn: 'is none of',
  empty: 'is not set',
  notEmpty: 'is set',
  is: 'is',
  contains: 'contains',
  notContains: 'does not contain',
};

/** A field a filter asks, in the reader's words. */
function filterFieldName(field) {
  return t(`filterfield.${field}`, FILTER_FIELD_TITLES[field] ?? field);
}

/** How a condition compares, in the reader's words. */
function filterOperatorName(operator) {
  return t(`filterop.${operator}`, FILTER_OPERATOR_TITLES[operator] ?? operator);
}

/** The values a field naming records or names offers, as value and words, in the screen's order. */
function filterOptions(field, choices) {
  const named = (list, words) => list.map((item) => ({ value: String(item.id), label: words(item) }));
  const definition = choices.ticketFields.find((candidate) => candidate.field === field);

  switch (field) {
    case 'queue': {
      const byId = new Map(choices.queues.map((queue) => [queue.id, queue]));

      return named(choices.queues, (queue) => queuePath(queue, byId)).sort((a, b) => a.label.localeCompare(b.label));
    }
    case 'state': return named(choices.states, (state) => statusName(state.name));
    case 'priority': return named(choices.priorities, (priority) => priorityName(priority.name));
    case 'type': return named(choices.types, (type) => ticketTypeName(type.name));
    case 'owner':
    case 'responsible':
    case 'ownerSubstitute':
    case 'responsibleSubstitute': return named(choices.accounts, (account) => account.name);
    case 'serviceLevel': return named(choices.serviceLevels, (level) => level.name);
    case 'stateType': return (definition?.names ?? []).map((name) => ({ value: name, label: stateTypeName(name) }));
    case 'channel': return (definition?.names ?? []).map((name) => ({ value: name, label: channelName(name) }));
    // A dynamic field's list, in the words the installation gave its values.
    default: return (definition?.options ?? []).map((option) => ({ value: option.key, label: option.label }));
  }
}

/** FILTER_CHOICES are what each filter box offers, kept beside it rather than on it. */
const FILTER_CHOICES = new WeakMap();

/**
 * Draws a filter into its box: each group the tickets may match, a group's
 * conditions one row each, and the buttons that add a condition and a group.
 * choices are what filterChoicesOf makes of the automation's choices.
 */
function fillFilter(box, choices, filter) {
  if (!box) return;

  FILTER_CHOICES.set(box, choices);
  box.replaceChildren();

  for (const group of filter?.groups ?? []) {
    box.append(filterGroup(box, group));
  }

  showFilter(box);
}

/**
 * Puts the words between a filter's groups and under its last one: "or"
 * between groups, a sentence where nothing is asked, and the button for
 * another group under them all.
 */
function showFilter(box) {
  for (const stale of $$(':scope > .filter-or, :scope > .filter-none, :scope > [data-filter-add-group]', box)) stale.remove();

  const groups = $$(':scope > .filter-group', box);

  groups.slice(1).forEach((group) => group.before(el('p', { class: 'filter-or muted', text: t('filter.or', 'or') })));

  if (groups.length === 0) {
    box.append(el('p', { class: 'filter-none muted', text: t('filter.none', 'Nothing is asked yet.') }));
  }

  box.append(el('button', {
    type: 'button', class: 'secondary', 'data-filter-add-group': '',
    text: groups.length === 0 ? t('filter.addFirst', '+ Ask something') : t('filter.addGroup', '+ Or else'),
    onclick: () => {
      const group = filterGroup(box, { conditions: [{}] });
      $(':scope > [data-filter-add-group]', box).before(group);
      showFilter(box);
      rowsChanged(box.closest('form'));
    },
  }));
}

/** One group of a filter: its conditions, and the buttons that add one and take the group away. */
function filterGroup(box, group) {
  const rows = el('div', { class: 'filter-conditions' });
  const section = el('div', { class: 'filter-group' }, rows);

  for (const condition of group.conditions ?? []) rows.append(filterCondition(box, condition));

  section.append(el('div', { class: 'row' },
    el('button', {
      type: 'button', class: 'link', 'data-filter-add': '', text: t('filter.addCondition', '+ and also'),
      onclick: () => { rows.append(filterCondition(box, {})); rowsChanged(box.closest('form')); },
    }),
    el('button', {
      type: 'button', class: 'link', 'data-filter-remove-group': '', text: t('filter.removeGroup', 'remove this group'),
      onclick: () => { section.remove(); showFilter(box); rowsChanged(box.closest('form')); },
    })));

  return section;
}

/**
 * One condition of a filter: the field it asks, how it compares, and its
 * values - several records or names, yes or no, or a text, as the field's kind
 * has it, and none where the operator asks for none.
 */
function filterCondition(box, condition) {
  const choices = FILTER_CHOICES.get(box) ?? filterChoicesOf(null);
  const fields = choices.ticketFields;
  const field = el('select', { 'data-filter-field': '', 'aria-label': t('filter.field', 'Field') });
  const operator = el('select', { 'data-filter-operator': '', 'aria-label': t('filter.operator', 'How it compares') });
  const values = el('span', { class: 'filter-values' });
  const row = el('div', { class: 'filter-condition' }, field, operator, values);

  for (const definition of fields) {
    field.append(el('option', { value: definition.field, text: definition.label || filterFieldName(definition.field) }));
  }

  field.value = condition.field ?? fields[0]?.field ?? '';

  const drawOperators = (chosen) => {
    const definition = fields.find((candidate) => candidate.field === field.value);
    operator.replaceChildren(...(definition?.operators ?? []).map((name) =>
      el('option', { value: name, text: filterOperatorName(name) })));
    operator.value = definition?.operators.includes(chosen) ? chosen : (definition?.operators[0] ?? '');
  };

  const drawValues = (chosen) => {
    const definition = fields.find((candidate) => candidate.field === field.value);
    values.replaceChildren();

    if (['empty', 'notEmpty'].includes(operator.value)) return;

    if (definition?.kind === 'bool') {
      const yesNo = el('select', { 'data-filter-value': '', 'aria-label': t('filter.values', 'Values') },
        el('option', { value: 'true', text: t('filter.yes', 'yes') }),
        el('option', { value: 'false', text: t('filter.no', 'no') }));
      yesNo.value = chosen?.[0] === 'false' ? 'false' : 'true';
      values.append(yesNo);

      return;
    }

    if (definition?.kind === 'text') {
      values.append(el('input', {
        type: 'text', maxlength: '255', 'data-filter-value': '', value: chosen?.[0] ?? '',
        'aria-label': t('filter.values', 'Values'), placeholder: t('filter.text', 'a word or a phrase'),
      }));

      return;
    }

    const many = el('select', { multiple: true, size: '4', 'data-filter-value': '', 'aria-label': t('filter.values', 'Values') });
    for (const option of filterOptions(field.value, choices)) {
      const item = el('option', { value: option.value, text: option.label });
      item.selected = (chosen ?? []).includes(option.value);
      many.append(item);
    }

    values.append(many);
  };

  drawOperators(condition.operator);
  drawValues(condition.values);

  field.addEventListener('change', () => { drawOperators(operator.value); drawValues([]); });
  operator.addEventListener('change', () => drawValues(conditionValues(row)));

  row.append(el('button', {
    type: 'button', class: 'link', 'data-filter-remove': '',
    'aria-label': t('filter.removeCondition', 'remove this condition'), text: '×',
    onclick: () => {
      const group = row.closest('.filter-group');
      row.remove();
      if (group && !$('.filter-condition', group)) group.remove();
      showFilter(box);
      rowsChanged(box.closest('form'));
    },
  }));

  return row;
}

/** The values a condition's row holds, as the API takes them. */
function conditionValues(row) {
  const control = $('[data-filter-value]', row);
  if (!control) return [];

  if (control.multiple) return [...control.selectedOptions].map((option) => option.value);

  const value = control.value.trim();

  return value ? [value] : [];
}

/** The filter a box's groups say, as the API takes it: every group with at least one condition. */
function filterOf(box) {
  return {
    groups: $$(':scope > .filter-group', box).map((group) => ({
      conditions: $$('.filter-condition', group).map((row) => ({
        field: $('[data-filter-field]', row).value,
        operator: $('[data-filter-operator]', row).value,
        values: conditionValues(row),
      })),
    })).filter((group) => group.conditions.length > 0),
  };
}

/** One macro of the job form, in the place the job runs it. */
function jobMacroRow(id) {
  const row = el('li', { 'data-macro': String(id) });

  row.append(orderedHead(row, el('strong', { text: macroName(id) }), '#job-macro-kind'));

  return row;
}

/**
 * Sends the job form, making a job or correcting one.
 */
function saveJob(form) {
  const id = form.elements.id.value;
  const sent = sentBody(form, jobBodyOf);
  if (!sent) return;

  const body = JSON.stringify(sent);

  mutate(
    () => (id ? api(`/jobs/${id}`, { method: 'PUT', body }) : api('/jobs', { method: 'POST', body })),
    id ? t('msg.jobSaved', 'Job saved') : t('msg.jobCreated', 'Job created'),
    async () => { resetJobForm(); await refreshAll(); },
  );
}

/** What the job form's fields would send. */
function jobBodyOf(form) {
  return {
    name: form.elements.name.value.trim(),
    description: form.elements.description.value.trim(),
    filter: filterOf($('#job-filter')),
    macroIds: $$('#job-macros > li').map((row) => Number(row.dataset.macro)),
    planIds: $$('[data-plan]', form).filter((box) => box.checked).map((box) => Number(box.dataset.plan)),
    validity: form.elements.validity.value,
  };
}

/** Puts a job, or what is written of one, into the job form's fields. */
function fillJobFields(form, job) {
  form.elements.name.value = job.name ?? '';
  form.elements.description.value = job.description ?? '';
  form.elements.validity.value = validityOf(job);
  fillJobForm(form, { ...job, macroIds: job.macroIds ?? [], planIds: job.planIds ?? [] });
}

/** Opens a job in the form, to correct it. */
function editJob(job) {
  const form = $('#form-job');

  closeExpertMode(form);
  form.elements.id.value = String(job.id);
  fillJobFields(form, job);

  // Drawn rather than declared with a key, because it carries the job's name;
  // see editRole for why the key has to come off.
  const heading = $('#job-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('jobFormTitle', () => {
    heading.textContent = t('job.edit', 'Edit the job {0}').replace('{0}', job.name);
  });

  swapTheLabel($('#job-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetJobForm, $('#job-cancel'));
  form.elements.name.focus();
}

/** Puts the job form back to making a new one. */
function resetJobForm() {
  const form = $('#form-job');
  if (!form) return;

  closeExpertMode(form);
  form.reset();
  form.elements.id.value = '';
  fillJobForm(form, null);

  stopRedrawing('jobFormTitle');
  swapTheLabel($('#job-form-title'), 'job.create', 'Add a job');
  swapTheLabel($('#job-submit'), 'action.create', 'Create');
  $('#job-cancel').hidden = true;
  closeFormPopup(form);
}

/**
 * Draws what the chosen job's latest runs did: when each ran, what started it,
 * how many tickets it took and changed, and every step it could not take, in
 * the reader's words. Drawn again from the answer in hand when the language
 * changes, and dropped when a later choice of job has the say.
 */
async function loadRuns() {
  const tbody = $('#table-run tbody');
  const id = $('#form-run')?.elements.job.value;
  if (!tbody) return;

  if (!id) {
    stopRedrawing('jobRuns');
    fillTable(tbody, [], 6, t('run.noJob', 'There is no job yet.'));

    return;
  }

  const runs = (await api(`/jobs/${id}/runs`))?.items ?? [];
  if ($('#form-run').elements.job.value !== id) return;

  redrawable('jobRuns', () => fillTable(tbody, runs.map(runRow), 6, t('run.empty', 'This job has not run yet.')));
}

/** One run as a row of its card's table, with every line it kept. */
function runRow(run) {
  const lines = run.lines.map((line) => {
    const where = [
      line.macroId ? macroName(line.macroId) : '',
      line.step ? fillIn(t('run.step', 'step {0}'), [line.step]) : '',
    ].filter(Boolean).join(' · ');
    const said = el('span', {});

    showRefusal(said, runLineRefusal(line));

    return el('li', {},
      line.ticketId ? ticketLink(line.ticketId, fillIn(t('run.ticket', 'Ticket {0}'), [`#${line.ticketId}`])) : null,
      el('span', { text: line.ticketId ? ` · ${where}: ` : `${where}: ` }),
      said);
  });

  return el('tr', {},
    el('td', { text: fmtMoment(run.startedAt) }),
    el('td', { class: 'text', text: runTriggerName(run.trigger) }),
    el('td', { text: String(run.tickets) }),
    el('td', { text: String(run.changed) }),
    el('td', { text: String(run.failed) }),
    el('td', { class: 'text' }, lines.length ? el('ul', { class: 'run-lines' }, ...lines) : '–'),
  );
}

/**
 * A line of a run as the refusal it keeps, shaped as the API would have
 * answered it, so that it is said the way any other refusal is: the fields of
 * an invalid request named as their form names them, a code in the reader's
 * words with its values written as the screen writes them, and the English of a
 * failure nobody translated folded away under it.
 */
function runLineRefusal(line) {
  if (line.code === 'invalidFields') return { param: line.values };

  return {
    code: line.code, values: line.values, message: line.message, detail: line.code === 'internal' ? line.message : '',
  };
}

/** Wires the automation screen's forms. */
function wireAutomation() {
  const macroForm = $('#form-macro');
  const planForm = $('#form-plan');
  const jobForm = $('#form-job');
  const runForm = $('#form-run');

  jobForm.addEventListener('submit', (e) => { e.preventDefault(); saveJob(jobForm); });
  $('#job-cancel').addEventListener('click', resetJobForm);
  expertMode(jobForm, { bodyOf: jobBodyOf, fill: fillJobFields });
  $('#job-add-macro').addEventListener('click', () => {
    const id = Number($('#job-macro-kind').value);
    if (!id) return;

    const row = jobMacroRow(id);
    $('#job-macros').append(row);
    rowsChanged(jobForm);
    $('button', row)?.focus();
  });

  // A choice of what to look at rather than something to send.
  runForm.addEventListener('submit', (e) => e.preventDefault());
  runForm.elements.job.addEventListener('change', () => loadRuns().catch((err) => toastFailure(err)));

  planForm.addEventListener('submit', (e) => { e.preventDefault(); savePlan(planForm); });
  planForm.elements.type.addEventListener('change', () => showPlanKind(planForm));
  $('#plan-cancel').addEventListener('click', resetPlanForm);

  macroForm.addEventListener('submit', (e) => { e.preventDefault(); saveMacro(macroForm); });
  $('#macro-cancel').addEventListener('click', resetMacroForm);
  expertMode(macroForm, { bodyOf: macroBodyOf, fill: fillMacroForm });

  $('#macro-add-step').addEventListener('click', () => {
    const type = $('#macro-step-kind').value;
    if (!type) return;

    const row = macroStepRow(type);
    $('#macro-steps').append(row);
    rowsChanged(macroForm);
    $('select, input, textarea', row)?.focus();
  });
}

// ------------------------------------------------------------ notifications

/** What a notification has to work with before anything has been read: nothing. */
function notifyingNothing() {
  return {
    items: [], events: [], recipients: [], senders: [], channels: [], languages: [], subjectLimit: 0, bodyLimit: 0,
    lists: filterChoicesOf(null),
  };
}

/**
 * Who a notification can be sent to, in words. The server names them as QubitDesk
 * names its recipients.
 */
const RECIPIENT_TITLES = {
  AgentOwner: 'The owner',
  AgentResponsible: 'The responsible agent',
  AgentWatcher: 'Those watching the ticket',
  AgentMyQueues: 'Those who chose its team',
  AgentWritePermissions: 'Those who work in its team',
  AgentReadPermissions: 'Those who can read its team',
};

/** Who a notification can be sent to, in the reader's language. */
function recipientName(recipient) {
  return t(`recipient.${recipient}`, RECIPIENT_TITLES[recipient] ?? recipient);
}

/**
 * Who wrote an article, in words, for a notification naming the articles it is
 * about. The server names them as QubitDesk names its senders.
 */
const SENDER_TITLES = {
  agent: 'An agent',
  customer: 'The customer',
  system: 'The application',
};

/** Who wrote an article, in the reader's language. */
function senderName(sender) {
  return t(`sender.${sender}`, SENDER_TITLES[sender] ?? sender);
}

/**
 * Draws the notifications' card from the list the server sent: the table, and
 * the form where nobody is filling it in. lists are the queues, states,
 * priorities and types a notification's tickets can be named by.
 */
function drawNotifications(page, lists) {
  cache.notifying = {
    items: page?.items ?? [],
    events: page?.events ?? [],
    recipients: page?.recipients ?? [],
    senders: page?.senders ?? [],
    channels: page?.channels ?? [],
    languages: page?.languages ?? [],
    subjectLimit: page?.subjectLimit ?? 0,
    bodyLimit: page?.bodyLimit ?? 0,
    lists,
  };

  fillTable($('#table-notification tbody'), cache.notifying.items.map(notificationRow), 5,
    t('notification.empty', 'No notifications yet.'));

  const form = $('#form-notification');
  if (form && !beingEdited(form) && !form.elements.id.value) fillNotificationForm(form, null);
}

/** One notification as a row of its card's table. */
function notificationRow(definition) {
  return el('tr', { 'data-record': String(definition.id) },
    el('td', { class: 'text', text: definition.name }),
    el('td', { class: 'text', text: definition.events.map(planEventName).join(', ') }),
    el('td', { class: 'text', text: definition.recipients.map(recipientName).join(', ') }),
    el('td', { text: validityWord(definition) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editNotification(definition) }),
      deleteButton({
        label: `${t('entity.notification', 'Notification')} "${definition.name}"`,
        path: `/notification-definitions/${definition.id}`,
        message: t('msg.notificationDeleted', 'Notification deleted'),
        after: refreshAll,
        things: THINGS.notifications,
      })),
  );
}

/**
 * Fills the notification form from a notification, or for a new one: a switch
 * for every event and every recipient the server lists, the tickets it is about,
 * and a subject and a text for every language the installation speaks.
 */
function fillNotificationForm(form, definition) {
  const { events, recipients, senders, channels, languages, lists } = cache.notifying;

  $('#notification-events').replaceChildren(...events.map((event) =>
    choiceSwitch({ 'data-event': event }, planEventName(event), definition?.events.includes(event) ?? false)));
  $('#notification-recipients').replaceChildren(...recipients.map((recipient) =>
    choiceSwitch({ 'data-recipient': recipient }, recipientName(recipient),
      definition?.recipients.includes(recipient) ?? false)));

  fillFilter($('#notification-filter'), lists, definition?.filter);

  const articles = definition?.articles;
  $('#notification-senders').replaceChildren(...senders.map((sender) =>
    choiceSwitch({ 'data-sender': sender }, senderName(sender), articles?.senders.includes(sender) ?? false)));
  $('#notification-channels').replaceChildren(...channels.map((channel) =>
    choiceSwitch({ 'data-channel': channel }, channelName(channel), articles?.channels.includes(channel) ?? false)));
  form.elements.customerVisible.value = articles?.customerVisible === true ? 'true'
    : articles?.customerVisible === false ? 'false' : '';

  $('#notification-messages').replaceChildren(...languages.map((language) =>
    notificationMessage(language, definition?.messages.find((message) => message.language === language))));
}

/**
 * What a notification says in one language: a subject and a text, bounded as
 * the server bounds them. Either asks for the other once it holds something, so
 * that a language half written is not sent to be refused; a language left empty
 * is not spoken.
 */
function notificationMessage(language, message) {
  const subject = el('input', {
    type: 'text', maxlength: String(cache.notifying.subjectLimit), value: message?.subject ?? '',
    'data-language': language, 'data-part': 'subject',
  });
  const body = el('text-editor', {
    rows: '4', maxlength: String(cache.notifying.bodyLimit), 'data-language': language, 'data-part': 'body',
  });
  const pair = () => {
    const spoken = Boolean(subject.value.trim() || body.value.trim());
    subject.required = spoken;
    body.required = spoken;
  };

  body.write(message?.body, message?.bodyHtml);
  subject.addEventListener('input', pair);
  body.addEventListener('input', pair);
  pair();

  return el('fieldset', { class: 'notification-message' },
    el('legend', { text: LANGUAGES[language] ?? language }),
    el('div', { class: 'grid' }, fieldLabelled('subject', subject, true), fieldLabelled('body', body, true)));
}

/** What the notification form says, in each language it speaks. */
function notificationMessagesOf(form) {
  return cache.notifying.languages.map((language) => ({
    language,
    subject: $(`[data-language="${language}"][data-part="subject"]`, form)?.value.trim() ?? '',
    ...$(`[data-language="${language}"][data-part="body"]`, form)?.written('body'),
  })).filter((message) => message.subject || message.body || message.bodyHtml);
}

/** What the notification form's fields would send. */
function notificationBodyOf(form) {
  const on = (mark) => $$(`[data-${mark}]`, form).filter((box) => box.checked)
    .map((box) => box.getAttribute(`data-${mark}`));

  return {
    name: form.elements.name.value.trim(),
    description: form.elements.description.value.trim(),
    events: on('event'),
    recipients: on('recipient'),
    filter: filterOf($('#notification-filter')),
    articles: {
      senders: on('sender'),
      channels: on('channel'),
      customerVisible: { true: true, false: false }[form.elements.customerVisible.value] ?? null,
    },
    oncePerDay: form.elements.oncePerDay.checked,
    optional: form.elements.optional.checked,
    byMail: form.elements.byMail.checked,
    despiteOutOfOffice: form.elements.despiteOutOfOffice.checked,
    messages: notificationMessagesOf(form),
    validity: form.elements.validity.value,
  };
}

/** Puts a notification, or what is written of one, into the notification form's fields. */
function fillNotificationFields(form, definition) {
  const given = {
    ...definition,
    events: definition.events ?? [],
    recipients: definition.recipients ?? [],
    messages: definition.messages ?? [],
    articles: {
      senders: definition.articles?.senders ?? [],
      channels: definition.articles?.channels ?? [],
      customerVisible: definition.articles?.customerVisible ?? null,
    },
  };

  form.elements.name.value = given.name ?? '';
  form.elements.description.value = given.description ?? '';
  form.elements.oncePerDay.checked = given.oncePerDay ?? false;
  form.elements.optional.checked = given.optional ?? false;
  form.elements.byMail.checked = given.byMail ?? false;
  form.elements.despiteOutOfOffice.checked = given.despiteOutOfOffice ?? false;
  form.elements.validity.value = validityOf(given);
  fillNotificationForm(form, given);
}

/** Sends the notification form, making a notification or correcting one. */
function saveNotification(form) {
  const id = form.elements.id.value;
  const sent = sentBody(form, notificationBodyOf);
  if (!sent) return;

  const body = JSON.stringify(sent);

  mutate(
    () => (id
      ? api(`/notification-definitions/${id}`, { method: 'PUT', body })
      : api('/notification-definitions', { method: 'POST', body })),
    id ? t('msg.notificationSaved', 'Notification saved') : t('msg.notificationCreated', 'Notification created'),
    async () => { resetNotificationForm(); await refreshAll(); },
  );
}

/** Opens a notification in the form, to correct it. */
function editNotification(definition) {
  const form = $('#form-notification');

  closeExpertMode(form);
  form.elements.id.value = String(definition.id);
  fillNotificationFields(form, definition);

  // Drawn rather than declared with a key, because it carries the notification's
  // name; see editRole for why the key has to come off.
  const heading = $('#notification-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('notificationFormTitle', () => {
    heading.textContent = t('notification.edit', 'Edit the notification {0}').replace('{0}', definition.name);
  });

  swapTheLabel($('#notification-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetNotificationForm, $('#notification-cancel'));
  form.elements.name.focus();
}

/** Puts the notification form back to making a new one. */
function resetNotificationForm() {
  const form = $('#form-notification');
  if (!form) return;

  closeExpertMode(form);
  form.reset();
  form.elements.id.value = '';
  fillNotificationForm(form, null);

  stopRedrawing('notificationFormTitle');
  swapTheLabel($('#notification-form-title'), 'notification.create', 'Add a notification');
  swapTheLabel($('#notification-submit'), 'action.create', 'Create');
  $('#notification-cancel').hidden = true;
  closeFormPopup(form);
}

/** Wires the notification form. */
function wireNotifications() {
  const form = $('#form-notification');

  form.addEventListener('submit', (e) => { e.preventDefault(); saveNotification(form); });
  $('#notification-cancel').addEventListener('click', resetNotificationForm);
  expertMode(form, { bodyOf: notificationBodyOf, fill: fillNotificationFields });

  // Asked for rather than done by the installation, and harmless to ask twice:
  // a notification whose name is taken is left as it is.
  $('#notification-usual').addEventListener('click', () => mutate(
    () => api('/notification-definitions/usual', { method: 'POST' }),
    t('msg.notificationsUsual', 'The usual notifications are set up'),
    refreshAll,
  ));
}

// --------------------------------------------------------- text modules

/**
 * Draws the text modules' card, and the form where nobody is filling it in.
 * queues are the ones a template can be offered in.
 */
function drawTemplates(page, queues) {
  cache.templates = page?.items ?? [];
  cache.templateQueues = queues;

  const byId = new Map(queues.map((queue) => [queue.id, queue]));
  const queueName = (id) => {
    if (!id) return t('template.everyQueue', 'every team');

    return byId.has(id) ? queuePath(byId.get(id), byId) : `#${id}`;
  };

  fillTable($('#table-template tbody'), cache.templates.map((template) => el('tr', { 'data-record': String(template.id) },
    el('td', { class: 'text', text: template.name }),
    el('td', { class: 'text', text: queueName(template.queueId) }),
    el('td', { text: validityWord(template) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editTemplate(template) }),
      deleteButton({
        label: `${t('entity.template', 'Text module')} "${template.name}"`,
        path: `/response-templates/${template.id}`,
        message: t('msg.templateDeleted', 'Text module deleted'),
        after: refreshAll,
        things: THINGS.templates,
      })),
  )), 4, t('template.empty', 'No text modules yet.'));

  const form = $('#form-template');
  if (form && !beingEdited(form) && !form.elements.id.value) fillTemplateQueues(form, null);
}

/**
 * Fills the template form's choice of queue: every queue, or one of those still
 * offered, and the one the template names already, retired or not.
 */
function fillTemplateQueues(form, current) {
  const queues = cache.templateQueues.filter((queue) => queue.valid || queue.id === current);
  const byId = new Map(cache.templateQueues.map((queue) => [queue.id, queue]));

  fillSelect(form.elements.queueId,
    queues.map((queue) => ({ value: String(queue.id), label: queuePath(queue, byId) }))
      .sort((a, b) => a.label.localeCompare(b.label)),
    { placeholder: t('template.everyQueue', 'every team'), labelKey: 'label', valueKey: 'value' });
  form.elements.queueId.value = current ? String(current) : '';
}

/** Sends the template form, making a template or correcting one. */
function saveTemplate(form) {
  const id = form.elements.id.value;
  const queue = form.elements.queueId.value;
  const body = JSON.stringify({
    name: form.elements.name.value.trim(),
    subject: form.elements.subject.value.trim(),
    ...form.elements.body.written(),
    comment: form.elements.comment.value.trim(),
    validity: form.elements.validity.value,
    ...(queue ? { queueId: Number(queue) } : { clearQueue: true }),
  });

  mutate(
    () => (id ? api(`/response-templates/${id}`, { method: 'PUT', body }) : api('/response-templates', { method: 'POST', body })),
    id ? t('msg.templateSaved', 'Text module saved') : t('msg.templateCreated', 'Text module created'),
    async () => { resetTemplateForm(); await refreshAll(); },
  );
}

/** Opens a template in the form, to correct it. */
function editTemplate(template) {
  const form = $('#form-template');

  form.elements.id.value = String(template.id);
  form.elements.name.value = template.name;
  form.elements.subject.value = template.subject;
  form.elements.body.write(template.body, template.bodyHtml);
  form.elements.comment.value = template.comment ?? '';
  form.elements.validity.value = validityOf(template);
  fillTemplateQueues(form, template.queueId);

  // Drawn rather than declared with a key, because it carries the template's
  // name; see editRole for why the key has to come off.
  const heading = $('#template-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('templateFormTitle', () => {
    heading.textContent = t('template.edit', 'Edit the text module {0}').replace('{0}', template.name);
  });

  swapTheLabel($('#template-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetTemplateForm, $('#template-cancel'));
  form.elements.name.focus();
}

/** Puts the template form back to making a new one. */
function resetTemplateForm() {
  const form = $('#form-template');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  fillTemplateQueues(form, null);

  stopRedrawing('templateFormTitle');
  swapTheLabel($('#template-form-title'), 'template.create', 'Add a text module');
  swapTheLabel($('#template-submit'), 'action.create', 'Create');
  $('#template-cancel').hidden = true;
  closeFormPopup(form);
}

/**
 * Offers the templates of the ticket that is open in the article form, over an
 * article being written too: a template is used the moment it is chosen and the
 * choice goes back to none, so there is no choice to keep - and a draft put
 * back marks its form as being written, which left the choice empty beside it.
 */
function offerTemplates(templates) {
  const article = $('#form-article');
  cache.ticketTemplates = templates;

  if (!article) return;

  fillSelect(article.elements.template,
    templates.map((template) => ({ value: String(template.id), label: template.name })),
    { placeholder: t('ticket.noTemplate', 'none'), labelKey: 'label', valueKey: 'value' });
  article.elements.template.value = '';
  article.elements.template.closest('label').hidden = templates.length === 0;
}

/**
 * Puts the template chosen into the article: its subject where the article has none
 * yet, and its text where the cursor is or was left, so that choosing a template never
 * takes away what somebody wrote, and goes above the signature. The choice goes back
 * to none, so that the same template can be chosen again - before the text goes in,
 * which is written down as a draft at once: one holding the choice would choose it
 * again when it is put back, and the text would be there twice.
 */
function useTemplate(article) {
  const chosen = cache.ticketTemplates.find((template) => String(template.id) === article.elements.template.value);
  if (!chosen) return;

  article.elements.template.value = '';
  if (!article.elements.subject.value.trim()) article.elements.subject.value = chosen.subject;

  article.elements.body.putIn(textFrom(chosen.body, chosen.bodyHtml));
}

/** Wires the template form, and the choice of template in the article form. */
function wireTemplates() {
  const form = $('#form-template');
  const article = $('#form-article');

  form.addEventListener('submit', (e) => { e.preventDefault(); saveTemplate(form); });
  $('#template-cancel').addEventListener('click', resetTemplateForm);
  article.elements.template.addEventListener('change', () => useTemplate(article));
  wireSystemAddresses();
  wireMailboxes();
  wireMailFilters();
  wireMailOAuth();
  wireMailServer();
}

// --------------------------------------------------------- system addresses

/**
 * Draws the system addresses' card, and the form where nobody is filling it in.
 * queues are the ones an address can take mail into.
 */
function drawSystemAddresses(page, queues) {
  cache.systemAddresses = page?.items ?? [];
  cache.systemAddressQueues = queues;

  const byId = new Map(queues.map((queue) => [queue.id, queue]));
  const queueName = (id) => {
    if (!id) return t('sysaddress.mailboxQueue', "the mailbox's team");

    return byId.has(id) ? queuePath(byId.get(id), byId) : `#${id}`;
  };

  fillTable($('#table-sysaddress tbody'), cache.systemAddresses.map((address) => el('tr', { 'data-record': String(address.id) },
    el('td', { class: 'text', text: address.email }),
    el('td', { class: 'text', text: address.displayName || '–' }),
    el('td', { class: 'text', text: queueName(address.queueId) }),
    el('td', { text: validityWord(address) }),
    el('td', { class: 'actions' },
      el('button', {
        class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editSystemAddress(address),
      }),
      deleteButton({
        label: `${t('entity.systemaddress', 'System address')} "${address.email}"`,
        path: `/system-addresses/${address.id}`,
        message: t('msg.systemAddressDeleted', 'System address deleted'),
        after: refreshAll,
        things: THINGS.systemAddresses,
      })),
  )), 5, t('sysaddress.empty', 'No system addresses yet.'));

  const form = $('#form-sysaddress');
  if (form && !beingEdited(form) && !form.elements.id.value) fillSystemAddressQueues(form, null);
}

/**
 * Fills the address form's choice of queue: the mailbox's, or one of those still
 * taking tickets, and the one the address names already, retired or not.
 */
function fillSystemAddressQueues(form, current) {
  const queues = cache.systemAddressQueues.filter((queue) => queue.valid || queue.id === current);
  const byId = new Map(cache.systemAddressQueues.map((queue) => [queue.id, queue]));

  fillSelect(form.elements.queueId,
    queues.map((queue) => ({ value: String(queue.id), label: queuePath(queue, byId) }))
      .sort((a, b) => a.label.localeCompare(b.label)),
    { placeholder: t('sysaddress.mailboxQueue', "the mailbox's team"), labelKey: 'label', valueKey: 'value' });
  form.elements.queueId.value = current ? String(current) : '';
}

/** Sends the address form, making an address or correcting one. */
function saveSystemAddress(form) {
  const id = form.elements.id.value;
  const queue = form.elements.queueId.value;
  const body = JSON.stringify({
    email: form.elements.email.value.trim(),
    displayName: form.elements.displayName.value.trim(),
    comment: form.elements.comment.value.trim(),
    validity: form.elements.validity.value,
    ...(queue ? { queueId: Number(queue) } : { clearQueue: true }),
  });

  mutate(
    () => (id ? api(`/system-addresses/${id}`, { method: 'PUT', body }) : api('/system-addresses', { method: 'POST', body })),
    id ? t('msg.systemAddressSaved', 'System address saved') : t('msg.systemAddressCreated', 'System address created'),
    async () => { resetSystemAddressForm(); await refreshAll(); },
  );
}

/** Opens an address in the form, to correct it. */
function editSystemAddress(address) {
  const form = $('#form-sysaddress');

  form.elements.id.value = String(address.id);
  form.elements.email.value = address.email;
  form.elements.displayName.value = address.displayName ?? '';
  form.elements.comment.value = address.comment ?? '';
  form.elements.validity.value = validityOf(address);
  fillSystemAddressQueues(form, address.queueId);

  // Drawn rather than declared with a key, because it carries the address; see
  // editRole for why the key has to come off.
  const heading = $('#sysaddress-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('systemAddressFormTitle', () => {
    heading.textContent = t('sysaddress.edit', 'Edit the system address {0}').replace('{0}', address.email);
  });

  swapTheLabel($('#sysaddress-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetSystemAddressForm, $('#sysaddress-cancel'));
  form.elements.email.focus();
}

/** Puts the address form back to making a new one. */
function resetSystemAddressForm() {
  const form = $('#form-sysaddress');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  fillSystemAddressQueues(form, null);

  stopRedrawing('systemAddressFormTitle');
  swapTheLabel($('#sysaddress-form-title'), 'sysaddress.create', 'Add a system address');
  swapTheLabel($('#sysaddress-submit'), 'action.create', 'Create');
  $('#sysaddress-cancel').hidden = true;
  closeFormPopup(form);
}

/** Wires the address form. */
function wireSystemAddresses() {
  const form = $('#form-sysaddress');

  form.addEventListener('submit', (e) => { e.preventDefault(); saveSystemAddress(form); });
  $('#sysaddress-cancel').addEventListener('click', resetSystemAddressForm);
}

/**
 * Fills the queue form's choice of the address it sends from: the outgoing
 * server's own, or one of those still offered, and the one the queue sends from
 * already, retired or not.
 */
function fillQueueSenders(form, current) {
  fillSelect(form.elements.systemAddressId,
    cache.queueSenders.filter((address) => address.valid || address.id === current)
      .map((address) => ({
        value: String(address.id),
        label: address.displayName ? `${address.displayName} <${address.email}>` : address.email,
      })),
    { placeholder: t('queue.serverSender', "the outgoing server's address"), labelKey: 'label', valueKey: 'value' });
  form.elements.systemAddressId.value = current ? String(current) : '';
}

// ---------------------------------------------------- system configuration

/**
 * The value an option of the system configuration has, as the server last said.
 * Every account signed in is handed the external options, which are the ones a
 * screen needs; whoever administers is handed all of them.
 */
function configValue(name) {
  return cache.sysconfig.find((option) => option.name === name)?.value;
}

/**
 * A ticket's number as the installation writes it, QubitDesk's way: after the word
 * it calls a ticket and the divider, Ticket::Hook and Ticket::HookDivider.
 */
function ticketName(number) {
  return `${configValue('Ticket::Hook') ?? ''}${configValue('Ticket::HookDivider') ?? ''}${number}`;
}

/** What an option does, in the reader's language; the English is the server's. */
function configDescription(option) {
  return t(`sysconfig.${option.name}`, option.description);
}

/**
 * A value of an option as the card shows it: a switch as on or off, a number as
 * the reader writes one, a calendar by its name - none counts around the clock -
 * addresses each after its language, and nothing as a word.
 */
function configShown(option, value) {
  if (option.type === 'bool') return value ? t('change.on', 'on') : t('change.off', 'off');
  if (option.type === 'number') return fmtCount(value);

  if (option.type === 'calendar') {
    if (value === null || value === undefined) return t('sla.aroundTheClock', 'around the clock');

    return (cache.calendars ?? []).find((calendar) => calendar.id === value)?.name ?? `#${value}`;
  }

  const said = option.type === 'addresses'
    ? Object.entries(value ?? {}).map(([language, address]) => `${languageName(language)}: ${address}`).join(' · ')
    : value;

  return said === '' ? t('sysconfig.nothing', 'nothing') : said;
}

/** Reads the system configuration, and draws its card for whoever administers. */
async function loadSysConfig() {
  cache.sysconfig = (await api('/settings/sysconfig'))?.items ?? [];

  const tbody = $('#table-sysconfig tbody');
  if (!tbody || !can('settings:manage')) return;

  // The names of the calendars an option may name, read here as well because
  // nothing on this screen reads them otherwise; whoever cannot set up queues
  // sees an option's calendar by its number.
  if (cache.sysconfig.some((option) => option.type === 'calendar') && can('queues:write')) {
    cache.calendars = (await api('/calendars'))?.items ?? [];
  }

  fillTable(tbody, cache.sysconfig.map(sysconfigRow), 4, t('sysconfig.none', 'No options.'));
}

/** One option as a row of the card's table. */
function sysconfigRow(option) {
  const value = configShown(option, option.value);

  return el('tr', { 'data-record': option.name },
    el('td', { class: 'text' },
      el('strong', { text: configDescription(option) }),
      el('br', {}),
      el('code', { class: 'muted', text: option.name })),
    el('td', { class: 'text', text: option.modified ? `${value} · ${t('sysconfig.changed', 'changed')}` : value }),
    el('td', { class: 'text', text: configShown(option, option.default) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editSysConfig(option) })),
  );
}

/**
 * How an option of each type is changed in the card's form: how its fields - those
 * marked with the type - take its value, bounded as the server bounds it, and what
 * they send.
 */
const CONFIG_FIELDS = {
  string: {
    fill: ({ text }, option) => { text.maxLength = option.maxLength; text.value = option.value; },
    // As it was typed, not trimmed: a colon and a space can be the point.
    read: ({ text }) => text.value,
  },
  bool: {
    fill: ({ enabled }, option) => { enabled.checked = option.value; },
    read: ({ enabled }) => enabled.checked,
  },
  calendar: {
    // Around the clock first, then the calendars still offered - and the one the
    // option names, offered or not, so that opening it does not quietly change it.
    fill: ({ calendar }, option) => {
      fillSelect(calendar, (cache.calendars ?? []).filter((entry) => entry.valid || entry.id === option.value),
        { placeholder: t('sla.aroundTheClock', 'around the clock') });
      calendar.value = option.value ?? '';
    },
    read: ({ calendar }) => calendar.value,
  },
  choice: {
    fill: ({ choice }, option) => {
      fillSelect(choice, option.choices.map((name) => ({ id: name, name })));
      choice.value = option.value;
    },
    read: ({ choice }) => choice.value,
  },
  number: {
    fill: ({ number }, option) => { number.min = option.minimum; number.max = option.maximum; number.value = option.value; },
    read: ({ number }) => Number(number.value),
  },
  addresses: {
    fill: (fields, option) => {
      for (const language of Object.keys(LANGUAGES)) {
        const field = fields[`address.${language}`];
        field.maxLength = option.maxLength;
        field.value = option.value?.[language] ?? '';
      }
    },
    read: (fields) => Object.fromEntries(Object.keys(LANGUAGES)
      .map((language) => [language, fields[`address.${language}`].value])),
  },
};

/** Opens an option in the card's form, to change it in the fields for its type. */
function editSysConfig(option) {
  const form = $('#form-sysconfig');

  form.elements.id.value = option.name;

  for (const label of $$('[data-config-type]', form)) label.hidden = label.dataset.configType !== option.type;

  // Asked only where it is seen: a hidden field that has to be filled keeps the
  // form from being sent and cannot say so.
  form.elements.number.required = option.type === 'number';
  CONFIG_FIELDS[option.type].fill(form.elements, option);

  $('#sysconfig-default').hidden = !option.modified;
  correctInAWindow(form, resetSysConfigForm, $('#sysconfig-cancel'));

  // Drawn rather than declared with a key, because it carries the option; see
  // editRole for why the key has to come off.
  const heading = $('#sysconfig-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('sysconfigForm', () => {
    heading.textContent = option.name;
    $('#sysconfig-description').textContent = configDescription(option);
  });

  $('[data-config-type]:not([hidden]) :is(input, select)', form).focus();
}

/** Puts the card's form away, holding no option. */
function resetSysConfigForm() {
  const form = $('#form-sysconfig');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';

  stopRedrawing('sysconfigForm');
  swapTheLabel($('#sysconfig-form-title'), 'sysconfig.formTitle', 'Change an option');
  $('#sysconfig-description').textContent = '';
  $('#sysconfig-default').hidden = true;
  $('#sysconfig-cancel').hidden = true;
  closeFormPopup(form);
}

/** Sends the option in the card's form. */
function saveSysConfig(form) {
  const option = cache.sysconfig.find((candidate) => candidate.name === form.elements.id.value);
  if (!option) return;

  const value = CONFIG_FIELDS[option.type].read(form.elements);

  mutate(
    () => api(`/settings/sysconfig/${encodeURIComponent(option.name)}`, { method: 'PUT', body: JSON.stringify({ value }) }),
    t('msg.sysconfigSaved', 'Option saved'),
    async () => { resetSysConfigForm(); await refreshAll(); },
  );
}

/** Puts the option in the card's form back to its default. */
function putSysConfigBack(form) {
  const name = form.elements.id.value;
  if (!name) return;

  mutate(
    () => api(`/settings/sysconfig/${encodeURIComponent(name)}`, { method: 'DELETE' }),
    t('msg.sysconfigReset', 'Option put back to its default'),
    async () => { resetSysConfigForm(); await refreshAll(); },
  );
}

/** Wires the system configuration's form. */
function wireSysConfig() {
  const form = $('#form-sysconfig');

  // An address for each language there is, which the markup does not know.
  $('.grid', form).append(...Object.entries(LANGUAGES).map(([language, name]) =>
    el('label', { class: 'wide', 'data-config-type': 'addresses', hidden: true, text: name },
      el('input', { type: 'url', name: `address.${language}`, pattern: 'https?://.+', placeholder: 'https://' }))));

  form.addEventListener('submit', (e) => { e.preventDefault(); saveSysConfig(form); });
  $('#sysconfig-default').addEventListener('click', () => putSysConfigBack(form));
  $('#sysconfig-cancel').addEventListener('click', resetSysConfigForm);
}

// ----------------------------------------------------------- dynamic fields

/** What a dynamic field can be kept on, in words, as the server names it. */
const FIELD_OBJECT_TITLES = {
  ticket: 'Ticket',
  contact: 'Contact',
  organisation: 'Organisation',
  faq: 'Knowledge base article',
};

/** What a dynamic field can hold, in words, as the server names it. */
const FIELD_TYPE_TITLES = {
  text: 'One line of text',
  textarea: 'Text of several lines',
  selection: 'One of a list',
  multiselect: 'Any of a list',
  date: 'Date',
  datetime: 'Date and time',
  checkbox: 'Checkbox',
};

/** The longest value a field keeps where it names no bound: model.MaxFieldValueLength. */
const MAX_FIELD_VALUE_LENGTH = 4000;

/** The kind of record a field is kept on, in the reader's language. */
function fieldObjectName(object) {
  return t(`fieldobject.${object}`, FIELD_OBJECT_TITLES[object] ?? object);
}

/** What a field holds, in the reader's language. */
function fieldTypeName(type) {
  return t(`fieldtype.${type}`, FIELD_TYPE_TITLES[type] ?? type);
}

/** Whether a field's values are chosen from its options. */
function choosesFromOptions(type) {
  return type === 'selection' || type === 'multiselect';
}

/** The English labels of the fields that ship, by name - the words the screen translates while a field keeps them. */
const SHIPPED_FIELD_LABELS = {
  WorkOrder: 'Work Order',
  RiskAssumptionRemark: 'Risk Assumption Remark',
  PlanBegin: 'Plan Begin',
  PlanEnd: 'Plan End',
  Source: 'Source',
  Type: 'Type',
};

/** The English of the options the shipped fields offer, by field and key, as for their labels. */
const SHIPPED_FIELD_OPTIONS = {
  Type: {
    customer: 'customer',
    'supplier-partner-external': 'supplier/partner (external)',
    'supplier-partner-internal': 'supplier/partner (internal)',
    'service-provider': 'service provider',
  },
};

/**
 * What a field is called, in the reader's language where it ships and still
 * carries the label it shipped with - a label the installation gave it is
 * shown as typed, as an added state is.
 */
function fieldLabel(field) {
  return SHIPPED_FIELD_LABELS[field.name] === field.label ? t(`fieldlabel.${field.name}`, field.label) : field.label;
}

/** What an option of a field is called, as fieldLabel says for the field. */
function fieldOptionLabel(field, option) {
  const shipped = SHIPPED_FIELD_OPTIONS[field.name]?.[option.key];

  return shipped === option.label ? t(`fieldoption.${field.name}.${option.key}`, option.label) : option.label;
}

/**
 * Reads the dynamic fields, for whoever is shown a record that holds them or
 * enters them, and draws their card for whoever administers.
 */
async function loadDynamicFields() {
  if (!['tickets:read', 'customers:read', 'faq:read', 'settings:manage'].some((right) => can(right))) return;

  cache.dynamicFields = (await api('/dynamic-fields'))?.items ?? [];

  const tbody = $('#table-dynfield tbody');
  if (!tbody || !can('settings:manage')) return;

  fillTable(tbody, cache.dynamicFields.map((field) => el('tr', { 'data-record': String(field.id) },
    el('td', { class: 'text', text: fieldLabel(field) }),
    el('td', { class: 'text' }, el('code', { text: field.name })),
    el('td', { class: 'text', text: fieldObjectName(field.object) }),
    el('td', { class: 'text', text: fieldTypeName(field.type) }),
    el('td', { text: field.internal ? t('catalog.validYes', 'yes') : t('catalog.validNo', 'no') }),
    el('td', { text: validityWord(field) }),
    el('td', { class: 'actions' },
      el('button', {
        class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editDynamicField(field),
      }),
      // An internal field is the installation's own and never deleted, so it is offered no way to be.
      field.internal ? null : deleteButton({
        label: `${t('entity.field', 'Field')} "${fieldLabel(field)}"`,
        path: `/dynamic-fields/${field.id}`,
        message: t('msg.fieldDeleted', 'Field deleted'),
        after: refreshAll,
        things: THINGS.dynamicFields,
      })),
  )), 7, t('dynfield.empty', 'No fields of your own yet.'));

  const form = $('#form-dynfield');
  if (form && !beingEdited(form) && !form.elements.id.value) fillDynamicFieldChoices(form);
}

/** Fills the field form's choices of what a field is kept on and holds, choosing field's or the first. */
function fillDynamicFieldChoices(form, field = null) {
  fillSelect(form.elements.object,
    Object.keys(FIELD_OBJECT_TITLES).map((object) => ({ value: object, label: fieldObjectName(object) })),
    { labelKey: 'label', valueKey: 'value' });
  fillSelect(form.elements.type,
    Object.keys(FIELD_TYPE_TITLES).map((type) => ({ value: type, label: fieldTypeName(type) })),
    { labelKey: 'label', valueKey: 'value' });

  form.elements.object.value = field?.object ?? 'ticket';
  form.elements.type.value = field?.type ?? 'text';
  showDynamicFieldType(form);
}

/**
 * Shows the parts of the field form its type takes - options for a list, a bound
 * for a text - and the options stop being required with their box, because a
 * hidden control that is still required cannot be submitted past.
 */
function showDynamicFieldType(form) {
  const type = form.elements.type.value;
  const listed = choosesFromOptions(type);

  $('#dynfield-options').hidden = !listed;
  form.elements.options.required = listed;
  $('#dynfield-length').hidden = type !== 'text' && type !== 'textarea';
}

/** The options the field form's lines name: key = words shown, or a key that is its own words. */
function optionsOf(text) {
  return text.split('\n').map((line) => line.trim()).filter(Boolean).map((line) => {
    const at = line.indexOf('=');
    if (at < 0) return { key: line, label: line };

    return { key: line.slice(0, at).trim(), label: line.slice(at + 1).trim() };
  });
}

/** A field's options as the form's lines write them. */
function optionLines(options) {
  return (options ?? []).map((option) => (option.key === option.label ? option.key : `${option.key} = ${option.label}`))
    .join('\n');
}

/** Sends the field form, adding a field or correcting one - never its name, kind or type. */
function saveDynamicField(form) {
  const id = form.elements.id.value;
  const type = form.elements.type.value;
  const body = JSON.stringify({
    ...(id ? {} : { name: form.elements.name.value.trim(), object: form.elements.object.value, type }),
    label: form.elements.label.value.trim(),
    options: choosesFromOptions(type) ? optionsOf(form.elements.options.value) : [],
    maxLength: type === 'text' || type === 'textarea' ? Number(form.elements.maxLength.value) || 0 : 0,
    customer: form.elements.customer.checked,
    comment: form.elements.comment.value.trim(),
    validity: form.elements.validity.value,
    position: Number(form.elements.position.value) || 0,
  });

  mutate(
    () => (id ? api(`/dynamic-fields/${id}`, { method: 'PUT', body }) : api('/dynamic-fields', { method: 'POST', body })),
    id ? t('msg.fieldSaved', 'Field saved') : t('msg.fieldCreated', 'Field created'),
    async () => { resetDynamicFieldForm(); await refreshAll(); },
  );
}

/** Opens a field in the form, to correct it: its name, kind and type stand as they are. */
function editDynamicField(field) {
  const form = $('#form-dynfield');

  form.elements.id.value = String(field.id);
  form.elements.name.value = field.name;
  form.elements.name.readOnly = true;
  form.elements.label.value = field.label;
  fillDynamicFieldChoices(form, field);
  form.elements.object.disabled = true;
  form.elements.type.disabled = true;
  form.elements.options.value = optionLines(field.options);
  form.elements.maxLength.value = field.maxLength ? String(field.maxLength) : '';
  form.elements.position.value = String(field.position ?? 0);
  form.elements.customer.checked = field.customer;
  form.elements.comment.value = field.comment ?? '';
  form.elements.validity.value = validityOf(field);

  // Drawn rather than declared with a key, because it carries the field's
  // label; see editRole for why the key has to come off.
  const heading = $('#dynfield-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('dynamicFieldFormTitle', () => {
    heading.textContent = t('dynfield.edit', 'Edit the field {0}').replace('{0}', fieldLabel(field));
  });

  swapTheLabel($('#dynfield-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetDynamicFieldForm, $('#dynfield-cancel'));
  form.elements.label.focus();
}

/** Puts the field form back to adding one. */
function resetDynamicFieldForm() {
  const form = $('#form-dynfield');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  form.elements.name.readOnly = false;
  form.elements.object.disabled = false;
  form.elements.type.disabled = false;
  fillDynamicFieldChoices(form);

  stopRedrawing('dynamicFieldFormTitle');
  swapTheLabel($('#dynfield-form-title'), 'dynfield.create', 'Add a field');
  swapTheLabel($('#dynfield-submit'), 'action.create', 'Create');
  $('#dynfield-cancel').hidden = true;
  closeFormPopup(form);
}

/** Wires the field form. */
function wireDynamicFields() {
  const form = $('#form-dynfield');

  form.addEventListener('submit', (e) => { e.preventDefault(); saveDynamicField(form); });
  form.elements.type.addEventListener('change', () => showDynamicFieldType(form));
  $('#dynfield-cancel').addEventListener('click', resetDynamicFieldForm);
}

/** A list's values a record holds that its field no longer offers, as options of their own. */
function optionsNoLongerOffered(field, values = []) {
  if (!choosesFromOptions(field.type)) return [];

  return values.filter((value) => !field.options.some((option) => option.key === value))
    .map((value) => ({ key: value, label: value }));
}

/**
 * The controls a dynamic field is entered with, named dynamic.<name> - never the
 * bare name, which may be one the form's own controls have, id among them. A
 * moment is a day and a time of day in the reader's zone, as a ticket's wait is.
 */
function fieldControls(field) {
  const name = `dynamic.${field.name}`;
  const longest = String(field.maxLength || MAX_FIELD_VALUE_LENGTH);
  const options = () => field.options.map((option) => el('option', { value: option.key, text: fieldOptionLabel(field, option) }));
  const label = fieldLabel(field);

  switch (field.type) {
    case 'textarea':
      return [el('label', { class: 'wide' }, label, el('textarea', { name, rows: '3', maxlength: longest }))];
    case 'selection':
      return [el('label', {}, label, el('select', { name }, el('option', { value: '', text: '–' }), ...options()))];
    case 'multiselect':
      return [el('label', {}, label,
        el('select', { name, multiple: true, size: String(Math.min(Math.max(field.options.length, 2), 5)) }, ...options()))];
    case 'date':
      return [el('label', {}, label, el('input', { type: 'date', name }))];
    case 'datetime':
      return [el('label', {}, label, el('span', { class: 'box-pair' },
        el('input', { type: 'date', name }), el('input', { type: 'time', name: `${name}.time` })))];
    case 'checkbox':
      return [el('label', { class: 'switch' }, el('input', { type: 'checkbox', name }),
        el('span', { class: 'switch-track' }), el('span', { class: 'switch-label', text: label }))];
    default:
      return [el('label', {}, label, el('input', { type: 'text', name, maxlength: longest }))];
  }
}

/** Fills a dynamic field's controls with the values a record holds. */
function fillFieldControls(form, field, values) {
  const control = form.elements[`dynamic.${field.name}`];
  if (!control) return;

  switch (field.type) {
    case 'selection':
    case 'multiselect':
      for (const option of control.options) option.selected = values.includes(option.value);
      if (field.type === 'selection' && !values.length) control.value = '';
      break;
    case 'checkbox':
      control.checked = values[0] === '1';
      break;
    case 'date':
      setDateField(control, values[0] ?? '');
      break;
    case 'datetime': {
      const moment = values[0] ? dayAndTimeIn(values[0], readerZone()) : { day: '', time: '' };
      setDateField(control, moment.day);
      form.elements[`dynamic.${field.name}.time`].value = moment.time;
      break;
    }
    default:
      control.value = values[0] ?? '';
  }
}

/** What a dynamic field's controls hold, as the field keeps it. */
function fieldValuesOf(form, field) {
  const control = form.elements[`dynamic.${field.name}`];
  if (!control) return [];

  switch (field.type) {
    case 'multiselect':
      return [...control.selectedOptions].map((option) => option.value);
    case 'checkbox':
      return control.checked ? ['1'] : [];
    case 'datetime':
      return control.value
        ? [momentIn(control.value, form.elements[`dynamic.${field.name}.time`].value, readerZone()).replace('.000Z', 'Z')]
        : [];
    default: {
      const value = control.value.trim();

      return value ? [value] : [];
    }
  }
}

/** Draws the controls of a ticket's dynamic fields into its form; see drawFieldControls. */
function drawTicketFields(form, ticket) {
  drawFieldControls(form, $('#ticket-fields', form), 'ticket', ticket?.fields ?? {});
}

/**
 * Draws the controls of a record's dynamic fields into the box of its form:
 * every field kept on its kind that is still offered and, on a correction,
 * every one the record holds a value of, retired or not, because a value may
 * stay - an option taken off its field among them. One the form has a place for,
 * named in data-field, stands there. Drawn anew only when that changes, because
 * every date field is drawn in the reader's convention for good; what the record
 * holds is filled in every time, and kept beside the controls so that a
 * correction sends only what changed.
 */
function drawFieldControls(form, box, object, held = {}) {
  if (!box) return;

  const fields = cache.dynamicFields
    .filter((field) => field.object === object && (field.valid || held[field.name]?.length))
    .map((field) => ({ ...field, options: [...field.options, ...optionsNoLongerOffered(field, held[field.name])] }));

  // The language with the fields, because a shipped field is named in the
  // reader's: a language chosen after the form was drawn is a change of what
  // its fields are called.
  const drawn = JSON.stringify([activeLanguage(), fields]);
  if (box.dataset.drawn !== drawn) {
    const places = $$('[data-field]', form);

    for (const each of [box, ...places]) each.replaceChildren();
    for (const field of fields) {
      (places.find(({ dataset }) => dataset.field === field.name) ?? box).append(...fieldControls(field));
    }
    for (const each of [box, ...places]) enhanceDateFields(each);

    box.dataset.drawn = drawn;
  }

  for (const field of fields) fillFieldControls(form, field, held[field.name] ?? []);

  box.dataset.held = JSON.stringify(held);
  box.hidden = !box.children.length;
}

/** Draws them again for a reader who chose another language, holding what is filled in. */
function drawFieldControlsAgain(form, box, object) {
  const [language] = JSON.parse(box.dataset.drawn || '[]');
  if (language === activeLanguage()) return;

  const filled = cache.dynamicFields
    .filter((field) => field.object === object && form.elements[`dynamic.${field.name}`])
    .map((field) => [field, fieldValuesOf(form, field)]);

  drawFieldControls(form, box, object, JSON.parse(box.dataset.held || '{}'));
  for (const [field, values] of filled) fillFieldControls(form, field, values);
}

/** What a ticket's form sends of its dynamic fields; see fieldsSent. */
function ticketFieldsSent(form, correcting) {
  return fieldsSent(form, $('#ticket-fields', form), 'ticket', correcting);
}

/**
 * What a record's form sends of its dynamic fields: on making it, every field
 * given a value; on a correction only what changed from what the record held -
 * as a set, because the order a list shows its options in is not the order
 * they were chosen in - so that a value somebody else changed meanwhile is not
 * put back.
 */
function fieldsSent(form, box, object, correcting) {
  const held = JSON.parse(box?.dataset.held || '{}');
  const fields = {};

  for (const field of cache.dynamicFields) {
    if (field.object !== object || !form.elements[`dynamic.${field.name}`]) continue;

    const values = fieldValuesOf(form, field);
    const before = held[field.name] ?? [];
    const same = values.length === before.length && values.every((value) => before.includes(value));

    if (correcting ? !same : values.length > 0) fields[field.name] = values;
  }

  return Object.keys(fields).length ? { fields } : {};
}

/**
 * What a record like another one starts with of its dynamic fields: the values that one `held` in
 * the fields still offered, and of a list's those it still offers.
 */
function fieldsStillOffered(object, held = {}) {
  return Object.fromEntries(cache.dynamicFields
    .filter((field) => field.object === object && field.valid && held[field.name])
    .map((field) => {
      const gone = optionsNoLongerOffered(field, held[field.name]).map(({ key }) => key);

      return [field.name, held[field.name].filter((value) => !gone.includes(value))];
    }));
}

/** A dynamic field's values as a reader is shown them: an option by its words, a day and a moment as dates are. */
function shownFieldValues(field, values) {
  return values.map((value) => {
    if (field.type === 'checkbox') return t('catalog.validYes', 'yes');
    if (field.type === 'date') return fmtDate(value);
    if (field.type === 'datetime') return fmtMoment(value);

    const option = field.options.find((one) => one.key === value);

    return option ? fieldOptionLabel(field, option) : value;
  }).join(', ');
}

/**
 * What the dynamic fields of a record hold, as facts by the fields' names: every one it
 * holds a value of, by its label, in the fields' order - and by its name where the
 * reader's list does not have it.
 */
function fieldFacts(object, record) {
  const held = record.fields ?? {};
  const known = cache.dynamicFields.filter((field) => field.object === object && held[field.name]?.length);
  const unknown = Object.keys(held).filter((name) => !known.some((field) => field.name === name)).sort();

  return new Map([
    ...known.map((field) => [field.name,
      (field.type === 'textarea' ? longFact : recordFact)(fieldLabel(field), shownFieldValues(field, held[field.name]))]),
    ...unknown.map((name) => [name, recordFact(name, held[name].join(', '))]),
  ]);
}

// -------------------------------------------------------- searched choices

/**
 * What a searched choice can name, and how a choice reads.
 *
 * Contacts and organisations run to thousands where accounts and queues run to
 * dozens, and a listing answers two hundred at most - so a select filled from
 * one cannot hold them all, and a select missing the entry a record names
 * saves the record as naming nobody: filled that way, the organisation came off
 * every contact and every ticket of an organisation past the two hundredth the
 * moment either was saved. Each such choice is therefore a select with a search
 * box beside it. Whoever types into it types a name, so the listing is asked, by
 * `asks`, for those called so before those found by the rest of what they say.
 */
const SEARCHED_KINDS = {
  contact: {
    path: '/contacts',
    asks: { sort: 'relevance' },
    describe: (contact) => (contact.email ? `${contact.name} <${contact.email}>` : contact.name),
  },
  organisation: {
    path: '/organisations',
    asks: { sort: 'relevance' },
    describe: (organisation) => (organisation.number
      ? `${organisation.name} (${organisation.number})` : organisation.name),
  },
};

/**
 * Every searched choice: its form, its search box, its select, what it names,
 * and what it says while it names nothing - or, for one of several, what follows
 * from which are `chosen`. Only what may still be chosen is offered.
 */
const SEARCHED = {
  // Several of them, chosen in one list that keeps what is chosen whatever a
  // search finds, with one of those its primary.
  contactOrganisations: {
    form: '#form-contact', search: 'organisationSearch', select: 'organisationIds', kind: 'organisation',
    multiple: true, chosen: () => offerPrimaryOrganisation(),
  },
  ticketContact: {
    form: '#form-ticket', search: 'contactSearch', select: 'contactId', kind: 'contact',
    none: () => t('ticket.nobody', 'nobody'),
  },
  ticketOrganisation: {
    form: '#form-ticket', search: 'organisationSearch', select: 'organisationId', kind: 'organisation',
    none: () => t('ticket.nobody', 'nobody'),
  },
  // A mail filter's, searched where the right to set communication up reads,
  // which is not the customers' own list and has the one order.
  mailFilterContact: {
    form: '#form-mailfilter', search: 'contactSearch', select: 'contactId', kind: 'contact',
    path: '/automation/contacts', none: () => t('mailfilter.sendersContact', 'the sender'),
  },
  mailFilterOrganisation: {
    form: '#form-mailfilter', search: 'organisationSearch', select: 'organisationId', kind: 'organisation',
    path: '/automation/organisations', none: () => t('mailfilter.asItComes', 'as it comes'),
  },
};

/** How many entries a search offers: more wants better words, not scrolling. */
const SEARCH_OFFERS = 20;

/** The entries chosen in a list, each with the words it shows; the one standing for none is none. */
function chosenIn(select) {
  return [...select.selectedOptions].filter((option) => option.value)
    .map((option) => ({ value: option.value, label: option.textContent }));
}

/** A record's own entry, kept by its choice whatever a search finds, or none. */
function keptEntry(id, name) {
  return id ? { value: String(id), label: name || `#${id}` } : null;
}

/**
 * Fills a searched choice with what its search last found, and keeps the entry
 * given - a record's own, or null for a new record - or, given nothing, the one
 * it names now. The kept entry stays among the options, retired or not, so no
 * search can take away what the form was going to keep. A choice of several
 * keeps a list of entries the same way, every one of them chosen.
 */
function offerFound(name, keep) {
  const choice = SEARCHED[name];
  const select = $(choice.form)?.elements[choice.select];
  if (!select) return;

  if (choice.multiple) {
    offerFoundToChooseSeveral(name, select, keep);

    return;
  }

  const kept = keep === undefined ? chosenIn(select)[0] : keep;
  const choices = (cache.found[name]?.entries ?? []).map((entry) => ({
    value: String(entry.id), label: SEARCHED_KINDS[choice.kind].describe(entry),
  }));

  if (kept && !choices.some((offered) => offered.value === kept.value)) choices.unshift(kept);

  fillSelect(select, choices, { placeholder: choice.none(), labelKey: 'label', valueKey: 'value' });
  select.value = kept?.value ?? '';
}

/** offerFound for a choice of several, whose chosen entries are all kept. */
function offerFoundToChooseSeveral(name, select, keep) {
  const kept = keep ?? chosenIn(select);
  const choices = (cache.found[name]?.entries ?? []).map((entry) => ({
    value: String(entry.id), label: SEARCHED_KINDS[SEARCHED[name].kind].describe(entry),
  }));

  for (const entry of [...kept].reverse()) {
    if (!choices.some((offered) => offered.value === entry.value)) choices.unshift(entry);
  }

  fillSelect(select, choices, { labelKey: 'label', valueKey: 'value' });

  for (const option of select.options) option.selected = kept.some((entry) => entry.value === option.value);

  SEARCHED[name].chosen?.();
}

/**
 * Searches what a choice may name for the words in its search box, and offers
 * the first of them. An answer that arrives after a later search was sent, or
 * after a sign-out, is dropped: it would offer what the box no longer says, or
 * somebody else's customers.
 */
async function searchChoices(name) {
  const choice = SEARCHED[name];
  const form = $(choice.form);
  if (!form) return;

  const search = { entries: cache.found[name]?.entries ?? [] };
  cache.found[name] = search;

  const kind = SEARCHED_KINDS[choice.kind];
  const query = new URLSearchParams({ limit: String(SEARCH_OFFERS), valid: 'true', ...choice.path ? {} : kind.asks });

  const words = form.elements[choice.search].value.trim();
  if (words) query.set('q', words);

  const entries = (await api(`${choice.path ?? kind.path}?${query}`))?.items ?? [];
  if (cache.found[name] !== search) return;

  search.entries = entries;
  offerFound(name);
}

/** Has every search box fill its choice as somebody types. */
function wireSearches() {
  for (const [name, choice] of Object.entries(SEARCHED)) {
    let typing;

    $(choice.form).elements[choice.search].addEventListener('input', () => {
      clearTimeout(typing);
      typing = setTimeout(() => searchChoices(name).catch((err) => toastFailure(err)), 300);
    });
  }
}

// --------------------------------------------------------- published faq

/**
 * The categories each place reading the published knowledge base has been
 * told, for naming an article's by its place in the tree.
 */
const publishedCategories = { portal: [], public: [] };

/**
 * Fills one of the two places the knowledge base is read from outside the
 * staff - the portal's card, for a customer, and the sign-in screen's panel,
 * for anybody - with its categories and what its search finds. Both ask the
 * same routes, and the server decides what the asker may read: the places
 * differ only in where they are.
 */
async function loadPublishedFAQ(place) {
  publishedCategories[place] = (await api('/portal/faq/categories'))?.items ?? [];

  const form = $(`#form-${place}-faq`);
  if (!beingEdited(form)) {
    const choices = publishedCategories[place]
      .map((category) => ({ value: String(category.id), label: publishedCategoryPath(place, category.id) }))
      .sort((a, b) => a.label.localeCompare(b.label));

    fillSelect(form.elements.category, choices,
      { placeholder: t('faq.everyCategory', 'every category'), labelKey: 'label', valueKey: 'value' });
  }

  await findPublishedFAQ(place);
}

/** A published category named by its place in the tree, as a queue is. */
function publishedCategoryPath(place, id) {
  const byId = new Map(publishedCategories[place].map((category) => [category.id, category]));
  const category = byId.get(id);

  return category ? queuePath(category, byId) : '';
}

/** A published category as it is shown: its icon before its path. */
function publishedCategoryShown(place, id) {
  return [iconOf(publishedCategories[place].find((category) => category.id === id)?.icon), publishedCategoryPath(place, id)];
}

/** Draws what the place's search finds, a line each. */
async function findPublishedFAQ(place) {
  const form = $(`#form-${place}-faq`);
  const query = new URLSearchParams();

  if (form.elements.q.value.trim()) query.set('q', form.elements.q.value.trim());
  if (form.elements.category.value) query.set('category', form.elements.category.value);

  const list = $(`#${place}-faq-list`);
  const newest = beginLoad(list);
  const found = (await api(`/portal/faq/articles?${query}`))?.items ?? [];
  if (!newest()) return;

  list.replaceChildren(...(found.length
    ? found.map((article) => el('li', {},
      el('button', {
        type: 'button', class: 'link', text: article.title, onclick: () => openPublishedFAQ(place, article.id),
      }),
      el('span', { class: 'muted' }, ' · ', ...publishedCategoryShown(place, article.categoryId))))
    : [el('li', { class: 'muted', text: t('faq.empty', 'Nothing found.') })]));
}

/** Opens an article of the place's list below it: the one opened last, as a ticket is. */
async function openPublishedFAQ(place, id) {
  const newest = beginLoad($(`#${place}-faq-article`));
  const article = await api(`/portal/faq/articles/${id}`);
  if (!newest()) return;

  $(`#${place}-faq-article-title`).textContent = article.title;
  $(`#${place}-faq-article-facts`).textContent = [
    publishedCategoryPath(place, article.categoryId),
    article.keywords,
    fillIn(t('faq.writtenOn', 'written {0}'), [fmtMoment(article.updatedAt)]),
  ].filter(Boolean).join(' · ');
  showText($(`#${place}-faq-article-body`), article.body, article.bodyHtml);
  $(`#${place}-faq-article`).hidden = false;
}

/** Puts the place's article away, and what it said with it, and an open still on its way. */
function closePublishedFAQ(place) {
  dropLoads($(`#${place}-faq-article`));
  $(`#${place}-faq-article`).hidden = true;
  $(`#${place}-faq-article-title`).textContent = '';
  $(`#${place}-faq-article-facts`).textContent = '';
  $(`#${place}-faq-article-body`).textContent = '';
}

/**
 * Offers the knowledge base on the sign-in screen where something is public,
 * and says nothing where nothing is - or where the installation does not answer,
 * which is not a reason to hold up signing in.
 */
async function offerPublicFAQ() {
  let found = [];

  try {
    found = (await api('/portal/faq/articles'))?.items ?? [];
  } catch {
    found = [];
  }

  $('#login-faq-offer').hidden = found.length === 0;
}

/** Shows the sign-in screen's knowledge base in place of its form. */
async function openPublicFAQ() {
  $('#form-login').hidden = true;
  $('#login-faq-offer').hidden = true;
  $('#public-faq').hidden = false;

  try {
    await loadPublishedFAQ('public');
  } catch (err) {
    toastFailure(err);
  }
}

/** Puts the sign-in screen's knowledge base away, and the form back. */
function closePublicFAQ() {
  $('#public-faq').hidden = true;
  closePublishedFAQ('public');
  $('#form-public-faq').reset();
  $('#public-faq-list').replaceChildren();
  $('#form-login').hidden = false;
  offerPublicFAQ();
}

/** Wires the two places the knowledge base is read from outside the staff. */
function wirePublishedFAQ() {
  for (const place of ['portal', 'public']) {
    const form = $(`#form-${place}-faq`);
    let typing;

    form.addEventListener('submit', (e) => { e.preventDefault(); findPublishedFAQ(place).catch((err) => toastFailure(err)); });
    form.elements.category.addEventListener('change', () => findPublishedFAQ(place).catch((err) => toastFailure(err)));
    form.elements.q.addEventListener('input', () => {
      clearTimeout(typing);
      typing = setTimeout(() => findPublishedFAQ(place).catch((err) => toastFailure(err)), 300);
    });
    $(`#${place}-faq-article-close`).addEventListener('click', () => closePublishedFAQ(place));
  }

  $('#login-faq-open').addEventListener('click', openPublicFAQ);
  $('#public-faq-close').addEventListener('click', closePublicFAQ);
}

/** The classes of the general catalog that ship, in the reader's words; one an installation made is shown as it was typed. */
const CATALOG_CLASS_TITLES = {
  'ITSM::ConfigItem::Class': 'Asset classes',
  'ITSM::ConfigItem::DeploymentState': 'Deployment states',
  'ITSM::Core::IncidentState': 'Incident states',
  'ITSM::ConfigItem::YesNo': 'Yes or no',
  'ITSM::ConfigItem::Computer::Type': 'Computer types',
  'ITSM::ConfigItem::Hardware::Type': 'Hardware types',
  'ITSM::ConfigItem::Location::Type': 'Location types',
  'ITSM::ConfigItem::Network::Type': 'Network types',
  'ITSM::ConfigItem::Software::Type': 'Software types',
  'ITSM::ConfigItem::Software::LicenceType': 'Licence types',
  'ITSM::ChangeManagement::Category': 'Change categories',
  'ITSM::ChangeManagement::Impact': 'Change impacts',
  'ITSM::ChangeManagement::Priority': 'Change priorities',
  'ITSM::ChangeManagement::Change::State': 'Change states',
  'ITSM::ChangeManagement::WorkOrder::State': 'Work order states',
  'ITSM::ChangeManagement::WorkOrder::Type': 'Work order types',
};

/** The values of the general catalog that ship, by the identifier they are kept under. */
const SHIPPED_CATALOG_TITLES = {
  operational: 'Operational',
  warning: 'Warning',
  incident: 'Incident',
  computer: 'Computer',
  hardware: 'Hardware',
  location: 'Location',
  building: 'Building',
  room: 'Room',
  network: 'Network',
  software: 'Software',
  expired: 'Expired',
  inactive: 'Inactive',
  maintenance: 'Maintenance',
  pilot: 'Pilot',
  planned: 'Planned',
  production: 'Production',
  repair: 'Repair',
  retired: 'Retired',
  review: 'Review',
  'test-qa': 'Test/QA',
  yes: 'Yes',
  no: 'No',
  desktop: 'Desktop',
  phone: 'Phone',
  server: 'Server',
  other: 'Other',
  laptop: 'Laptop',
  monitor: 'Monitor',
  printer: 'Printer',
  switch: 'Switch',
  router: 'Router',
  'wlan-access-point': 'WLAN access point',
  'security-device': 'Security device',
  'backup-device': 'Backup device',
  mouse: 'Mouse',
  keyboard: 'Keyboard',
  camera: 'Camera',
  beamer: 'Projector',
  modem: 'Modem',
  'usb-device': 'USB device',
  'docking-station': 'Docking station',
  scanner: 'Scanner',
  office: 'Office',
  floor: 'Floor',
  rack: 'Rack',
  workplace: 'Workplace',
  outlet: 'Outlet',
  'it-facility': 'IT facility',
  lan: 'LAN',
  wlan: 'WLAN',
  telco: 'Telephony',
  gsm: 'GSM',
  'client-application': 'Client application',
  middleware: 'Middleware',
  'server-application': 'Server application',
  'client-os': 'Client operating system',
  'server-os': 'Server operating system',
  'admin-tool': 'Administration tool',
  'user-tool': 'User tool',
  embedded: 'Embedded',
  'single-licence': 'Single licence',
  'per-user': 'Per user',
  'concurrent-users': 'Concurrent users',
  'per-processor': 'Per processor',
  'per-server': 'Per server',
  'per-node': 'Per node',
  'volume-licence': 'Volume licence',
  'enterprise-licence': 'Enterprise licence',
  'developer-licence': 'Developer licence',
  demo: 'Demo',
  'time-restricted': 'Time restricted',
  freeware: 'Freeware',
  unlimited: 'Unlimited',
  'open-source': 'Open source',
  '1-very-low': '1 very low',
  '2-low': '2 low',
  '3-normal': '3 normal',
  '4-high': '4 high',
  '5-very-high': '5 very high',
  'requested': 'requested',
  'pending-approval': 'pending approval',
  'rejected': 'rejected',
  'approved': 'approved',
  'in-progress': 'in progress',
  'pending-pir': 'pending PIR',
  'successful': 'successful',
  'failed': 'failed',
  'canceled': 'canceled',
  'retracted': 'retracted',
  'created': 'created',
  'accepted': 'accepted',
  'ready': 'ready',
  'closed': 'closed',
  'approval': 'approval',
  'workorder': 'work order',
  'backout': 'backout',
  'decision': 'decision',
  'pir': 'PIR',
};

/** What a deployment or an incident state means to the code, in the reader's words. */
const FUNCTIONALITY_TITLES = {
  preproductive: 'before use',
  productive: 'in use',
  postproductive: 'after use',
  operational: 'Operational',
  warning: 'Warning',
  incident: 'Incident',
};

/** A class of the general catalog in the reader's words, or as it was typed. */
function catalogClassTitle(name) {
  return CATALOG_CLASS_TITLES[name] ? t(`catalogclass.${name}`, CATALOG_CLASS_TITLES[name]) : name;
}

/** A value of the general catalog in the reader's words where it shipped, or as it was typed. */
function catalogValueTitle(name) {
  return SHIPPED_CATALOG_TITLES[name] ? t(`catalogvalue.${name}`, SHIPPED_CATALOG_TITLES[name]) : name;
}

/** What a value means to the code, in the reader's words. */
function functionalityTitle(name) {
  return name ? t(`functionality.${name}`, FUNCTIONALITY_TITLES[name] ?? name) : '–';
}

/** A catalog value by its id among those read, in the reader's words. */
function catalogEntryTitle(entries, id) {
  const entry = entries.find((candidate) => candidate.id === id);

  return entry ? catalogValueTitle(entry.name) : `#${id}`;
}

/** A catalog value as it is shown: its icon before its title. */
function catalogEntryShown(entries, id) {
  return [iconOf(entries.find((candidate) => candidate.id === id)?.icon), catalogEntryTitle(entries, id)];
}

/** Those of a list's values still offered, and the one that is kept, which may since have been retired. */
function stillOffered(entries, kept) {
  return entries.filter(({ id, valid }) => valid || id === kept);
}

/** Some values of a list of the catalog as choices, in the order of their names in the reader's words. */
function catalogChoices(entries) {
  return entries
    .map(({ id, name }) => ({ value: String(id), label: catalogValueTitle(name) }))
    .sort((a, b) => a.label.localeCompare(b.label));
}

/** The classes of the general catalog, with what a value of each may mean. */
let generalCatalogClasses = [];

/**
 * Fills the general catalog's card for whoever may change it: the classes to
 * choose a list from, and the values of the one chosen.
 */
async function loadGeneralCatalog() {
  if (!can('catalog:write')) return;

  generalCatalogClasses = (await api('/general-catalog/classes'))?.items ?? [];

  const chooser = $('#form-catalog-class');
  if (!beingEdited(chooser)) {
    fillSelect(chooser.elements.class, generalCatalogClasses
      .map((entry) => ({ value: entry.name, label: catalogClassTitle(entry.name) }))
      .sort((a, b) => a.label.localeCompare(b.label)), { labelKey: 'label', valueKey: 'value' });
  }

  $('#catalog-classes').replaceChildren(...generalCatalogClasses.map((entry) => el('option', { value: entry.name })));

  const form = $('#form-catalog');
  if (!beingEdited(form) && !form.elements.id.value) {
    form.elements.class.value = chooser.elements.class.value;
    offerFunctionalities(form);
  }

  await loadGeneralCatalogItems();
}

/** Draws the values of the chosen class. */
async function loadGeneralCatalogItems() {
  const chosen = $('#form-catalog-class').elements.class.value;
  const items = chosen ? (await api(`/general-catalog?class=${encodeURIComponent(chosen)}`))?.items ?? [] : [];

  fillTable($('#table-catalog tbody'), items.map((item) => el('tr', { 'data-record': String(item.id) },
    el('td', { class: 'text' }, iconOf(item.icon), catalogValueTitle(item.name)),
    el('td', { text: functionalityTitle(item.functionality) }),
    el('td', { class: 'text', text: item.comment || '–' }),
    el('td', { text: validityWord(item) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editGeneralCatalogItem(item) })),
  )), 5, t('gencatalog.empty', 'No values.'));
}

/**
 * Offers the functionalities of the class the form names, and puts the field
 * away for a class whose values mean nothing to the code - where the server
 * refuses one, so a field left showing would be a question with no right answer.
 */
function offerFunctionalities(form, chosen = '') {
  const offered = generalCatalogClasses.find((entry) => entry.name === form.elements.class.value.trim())?.functionalities ?? [];

  fillSelect(form.elements.functionality, offered.map((name) => ({ value: name, label: functionalityTitle(name) })),
    { labelKey: 'label', valueKey: 'value' });
  form.elements.functionality.value = chosen || offered[0] || '';

  $('#catalog-functionality').hidden = offered.length === 0;
  form.elements.functionality.required = offered.length > 0;
}

/** Opens a value in the form, to correct it; its class stays the one it is in. */
function editGeneralCatalogItem(item) {
  const form = $('#form-catalog');

  form.elements.id.value = String(item.id);
  form.elements.class.value = item.class;
  form.elements.class.readOnly = true;
  form.elements.name.value = item.name;
  form.elements.comment.value = item.comment;
  form.elements.validity.value = validityOf(item);
  form.elements.icon.write(item.icon);
  offerFunctionalities(form, item.functionality);

  // Drawn rather than declared with a key, because it carries the value's name;
  // see editRole for why the key has to come off.
  const heading = $('#catalog-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('catalogFormTitle', () => {
    heading.textContent = fillIn(t('gencatalog.edit', 'Edit the value {0}'), [catalogValueTitle(item.name)]);
  });

  swapTheLabel($('#catalog-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetGeneralCatalogForm, $('#catalog-cancel'));
  form.elements.name.focus();
}

/** Puts the form back to adding a value to the class chosen above it. */
function resetGeneralCatalogForm() {
  const form = $('#form-catalog');

  form.reset();
  form.elements.id.value = '';
  form.elements.class.readOnly = false;
  form.elements.class.value = $('#form-catalog-class').elements.class.value;
  offerFunctionalities(form);

  stopRedrawing('catalogFormTitle');
  swapTheLabel($('#catalog-form-title'), 'gencatalog.create', 'Add a value');
  swapTheLabel($('#catalog-submit'), 'action.create', 'Create');
  $('#catalog-cancel').hidden = true;
  closeFormPopup(form);
}

/** Sends the form: a new value, or the correction of the one it holds. */
function saveGeneralCatalogItem(form) {
  const id = form.elements.id.value;
  const offered = !$('#catalog-functionality').hidden;
  const sent = {
    name: form.elements.name.value.trim(),
    comment: form.elements.comment.value.trim(),
    validity: form.elements.validity.value,
    functionality: offered ? form.elements.functionality.value : '',
    ...form.elements.icon.written(),
    ...(id ? {} : { class: form.elements.class.value.trim() }),
  };
  const body = JSON.stringify(sent);

  mutate(
    () => (id ? api(`/general-catalog/${id}`, { method: 'PUT', body }) : api('/general-catalog', { method: 'POST', body })),
    id ? t('msg.catalogSaved', 'Value saved') : t('msg.catalogCreated', 'Value added'),
    async (item) => {
      const chooser = $('#form-catalog-class');
      resetGeneralCatalogForm();
      await loadGeneralCatalog();

      if (item?.class && chooser.elements.class.value !== item.class) {
        chooser.elements.class.value = item.class;
        await loadGeneralCatalogItems();
      }
    },
  );
}

/** Wires the general catalog's card. */
function wireGeneralCatalog() {
  $('#form-catalog-class').addEventListener('change', () => {
    resetGeneralCatalogForm();
    loadGeneralCatalogItems().catch((err) => toastFailure(err));
  });
  $('#form-catalog-class').addEventListener('submit', (e) => e.preventDefault());
  $('#form-catalog').addEventListener('submit', (e) => { e.preventDefault(); saveGeneralCatalogItem(e.target); });
  $('#form-catalog').elements.class.addEventListener('input', (e) => offerFunctionalities(e.target.form));
  $('#catalog-cancel').addEventListener('click', resetGeneralCatalogForm);
}

// ------------------------------------------------------- class definitions

/** The classes of the assets, with the version each definition stands at. */
let ciClasses = [];

/**
 * Fills the class definitions' card for whoever may write one: the classes to
 * choose from, keeping the one chosen, and the versions of its definition.
 */
async function loadClassDefinitions() {
  if (!can('catalog:write')) return;

  ciClasses = (await api('/cmdb/classes'))?.items ?? [];

  const form = $('#form-classdef');
  const chosen = form.elements.classId.value;

  fillSelect(form.elements.classId, ciClasses
    .map((entry) => ({ value: String(entry.id), label: catalogValueTitle(entry.name) }))
    .sort((a, b) => a.label.localeCompare(b.label)), { labelKey: 'label', valueKey: 'value' });

  if (ciClasses.some((entry) => String(entry.id) === chosen)) form.elements.classId.value = chosen;

  await loadClassDefinitionVersions();
}

/**
 * Draws the versions of the chosen class's definition, and puts the standing
 * one in the box - unless somebody is writing in it, whose words a reload must
 * not take.
 */
async function loadClassDefinitionVersions() {
  const form = $('#form-classdef');
  const id = form.elements.classId.value;
  const versions = id ? (await api(`/cmdb/classes/${id}/definitions`))?.items ?? [] : [];

  if (!beingEdited(form)) {
    form.elements.attributes.value = versions.length ? JSON.stringify(versions[0].attributes, null, 2) : '';
  }

  redrawable('classDefinitionVersion', () => {
    $('#classdef-version').textContent = versions.length
      ? fillIn(t('classdef.standing', 'Version {0} stands now.'), [versions[0].version])
      : t('classdef.none', 'This class has no definition yet.');
  });

  fillTable($('#table-classdef-versions tbody'), versions.map((version) => el('tr', {},
    el('td', { class: 'num', text: String(version.version) }),
    el('td', { text: fmtMoment(version.createdAt) }),
    el('td', { class: 'num', text: String(countClassAttributes(version.attributes)) }),
  )), 3, t('classdef.noVersions', 'No version yet.'));
}

/** How many attributes a definition holds, those below others included. */
function countClassAttributes(attributes) {
  return (attributes ?? []).reduce((count, attribute) => count + 1 + countClassAttributes(attribute.sub), 0);
}

/**
 * Sends the box as the class's next version. What is not JSON, or not a list,
 * is said here; whether it is a definition an item can be written under is the
 * server's to answer.
 */
function saveClassDefinition(form) {
  let attributes;

  try {
    attributes = JSON.parse(form.elements.attributes.value);
  } catch {
    toast(t('classdef.notJSON', 'The definition is not JSON.'), 'error');

    return;
  }

  if (!Array.isArray(attributes)) {
    toast(t('classdef.notAList', 'The definition is a list of attributes.'), 'error');

    return;
  }

  const id = form.elements.classId.value;

  saveForm(form,
    () => api(`/cmdb/classes/${id}/definitions`, { method: 'POST', body: JSON.stringify({ attributes }) }),
    t('msg.classDefinitionSaved', 'Kept as a new version'),
    loadClassDefinitions);
}

/** Wires the class definitions' card. */
function wireClassDefinitions() {
  const form = $('#form-classdef');

  form.elements.classId.addEventListener('change', () => {
    // Another class is another document: what was being written was the last
    // one's, and stays only as long as nobody chooses away from it.
    delete form.dataset.editing;
    loadClassDefinitionVersions().catch((err) => toastFailure(err));
  });
  form.addEventListener('submit', (e) => { e.preventDefault(); saveClassDefinition(e.target); });
}

// ------------------------------------------------------------------ changes

/**
 * The lists the Changes screen picks from and the people it can name, read on
 * each load: a change's category, impact, priority and state, and a work
 * order's state and type.
 */
const itsmChangeLists = {
  categories: [], impacts: [], priorities: [], states: [], orderStates: [], orderTypes: [], people: [],
};

/** The change open below the list, or null. */
let itsmChangeShown = null;

/** The work order open in its form, or null while the form adds one or is closed. */
let workOrderShown = null;

/**
 * The people a field can name, as choices: those who may work on changes for a
 * manager or a builder, anybody who may see them for a work order's agent -
 * and the one named already, who may since have lost the right.
 */
function peopleChoices(working, kept, keptName) {
  const people = itsmChangeLists.people
    .filter((person) => !working || person.works)
    .map((person) => ({ value: String(person.id), label: person.name }));

  if (kept && !people.some((person) => person.value === String(kept))) {
    people.push({ value: String(kept), label: keptName || `#${kept}` });
  }

  return people;
}

/** From when to when something is planned or ran, since when where it goes on, or a dash. */
function momentSpan(start, end) {
  if (start && end) return fillIn(t('itsmchange.span', '{0} to {1}'), [fmtMoment(start), fmtMoment(end)]);
  if (start) return fillIn(t('workorder.since', 'since {0}'), [fmtMoment(start)]);

  return '–';
}

/**
 * Fills the Changes screen for whoever may read changes: the lists a change and
 * its work orders pick from, the people they can name, the page of changes,
 * and the open change, read again - unless somebody is writing in it or in one
 * of its work orders.
 */
async function loadItsmChanges() {
  if (!can('changes:read')) return;

  const list = (name) => api(`/general-catalog?class=${encodeURIComponent(`ITSM::ChangeManagement::${name}`)}`);
  const [categories, impacts, priorities, states, orderStates, orderTypes, people] = await Promise.all([
    list('Category'), list('Impact'), list('Priority'), list('Change::State'), list('WorkOrder::State'),
    list('WorkOrder::Type'), api('/changes/people'),
  ]);

  Object.assign(itsmChangeLists, {
    categories: categories?.items ?? [],
    impacts: impacts?.items ?? [],
    priorities: priorities?.items ?? [],
    states: states?.items ?? [],
    orderStates: orderStates?.items ?? [],
    orderTypes: orderTypes?.items ?? [],
    people: people?.items ?? [],
  });

  fillSelect($('#form-itsmchange-filter').elements.state,
    itsmChangeLists.states.map((entry) => ({ value: String(entry.id), label: catalogValueTitle(entry.name) })),
    { placeholder: t('itsmchange.everyState', 'every state'), labelKey: 'label', valueKey: 'value' });

  await loadItsmChangePage();

  if (itsmChangeShown && !beingEdited($('#form-itsmchange')) && !beingEdited($('#form-workorder'))) {
    await openItsmChange(itsmChangeShown.id);
  }
}

/** Reads the page of changes the filter asks for, and draws it. */
async function loadItsmChangePage() {
  const table = $('#table-itsmchange');
  const filter = $('#form-itsmchange-filter');
  const query = serverPageQuery(table);

  if (filter.elements.state.value) query.set('state', filter.elements.state.value);
  if (filter.elements.q.value.trim()) query.set('q', filter.elements.q.value.trim());

  const newest = beginLoad(table);
  const page = await api(`/changes?${query}`);
  if (!newest()) return;

  fillTable(table.tBodies[0], (page?.items ?? []).map(itsmChangeRow), 7,
    t('itsmchange.empty', 'No changes.'));
  pagedOnServer(table, page?.totalCount ?? 0);
}

/** One change as a row of the list. */
function itsmChangeRow(change) {
  return el('tr', {},
    el('td', { class: 'text' },
      el('button', { class: 'link', text: change.number, onclick: () => openItsmChange(change.id) })),
    el('td', { class: 'text', text: change.title }),
    el('td', { class: 'text' }, ...catalogEntryShown(itsmChangeLists.states, change.stateId)),
    el('td', { class: 'text' }, ...catalogEntryShown(itsmChangeLists.priorities, change.priorityId)),
    el('td', { class: 'text', text: change.managerName || '–' }),
    el('td', { text: momentSpan(change.plannedStartAt, change.plannedEndAt) }),
    el('td', { class: 'num', text: String(change.workOrders) }),
  );
}

/** Fills the change form's lists, keeping what a change already names. */
function fillItsmChangeForm(form, change) {
  const choose = { labelKey: 'label', valueKey: 'value' };
  const nobody = { ...choose, placeholder: t('ticket.nobody', 'nobody') };

  const offered = (list, kept) => catalogChoices(stillOffered(itsmChangeLists[list], kept));

  fillSelect(form.elements.categoryId, offered('categories', change?.categoryId), choose);
  fillSelect(form.elements.impactId, offered('impacts', change?.impactId), choose);
  fillSelect(form.elements.priorityId, offered('priorities', change?.priorityId),
    { ...choose, placeholder: t('itsmchange.byMatrix', 'from category and impact') });
  fillSelect(form.elements.managerId, peopleChoices(true, change?.managerId, change?.managerName), nobody);
  fillSelect(form.elements.builderId, peopleChoices(true, change?.builderId, change?.builderName), nobody);
}

/** Opens the form for a new change, ranked in the middle of the scale where nobody ranks it. */
function startItsmChange() {
  const form = $('#form-itsmchange');
  const normal = (entries) => String(entries.find((entry) => entry.name === '3-normal')?.id ?? '');

  dropLoads($('#itsmchange-detail'));
  resetItsmChangeForm();
  $('#itsmchange-detail').hidden = false;
  fillItsmChangeForm(form, null);
  form.elements.categoryId.value = normal(itsmChangeLists.categories);
  form.elements.impactId.value = normal(itsmChangeLists.impacts);
  form.elements.priorityId.value = '';
  form.elements.managerId.value = '';
  form.elements.builderId.value = '';

  $('#itsmchange-detail').scrollIntoView({ block: 'start' });
  form.elements.title.focus();
}

/**
 * Opens a change below the list: its form, read only for whoever may not work
 * on changes; where it stands and where it may go; its work orders; and what it
 * is linked to.
 *
 * The change opened last is the one shown: an open overtaken by a later one, by
 * a new change begun or by the change being put away stops at its next answer,
 * as a ticket's does - see openTicket.
 */
async function openItsmChange(id) {
  const newest = beginLoad($('#itsmchange-detail'));
  let change;
  let orders;

  try {
    [change, orders] = await Promise.all([api(`/changes/${id}`), api(`/changes/${id}/work-orders`)]);
  } catch (err) {
    if (!newest()) return;

    toastFailure(err);
    closeItsmChange();
    await loadItsmChangePage();

    return;
  }

  if (!newest()) return;

  const form = $('#form-itsmchange');

  resetItsmChangeForm({ keepShown: true });
  itsmChangeShown = change;
  $('#itsmchange-detail').hidden = false;

  form.elements.id.value = String(change.id);
  fillItsmChangeForm(form, change);
  form.elements.title.value = change.title;
  form.elements.description.value = change.description;
  form.elements.justification.value = change.justification;
  form.elements.categoryId.value = String(change.categoryId);
  form.elements.impactId.value = String(change.impactId);
  form.elements.priorityId.value = String(change.priorityId);
  form.elements.managerId.value = change.managerId ? String(change.managerId) : '';
  form.elements.builderId.value = change.builderId ? String(change.builderId) : '';

  const requested = change.requestedAt ? dayAndTimeIn(change.requestedAt, readerZone()) : { day: '', time: '' };
  setDateField(form.elements.requestedDay, requested.day);
  form.elements.requestedTime.value = requested.time;

  $('#itsmchange-fields').disabled = !can('changes:write');

  // Drawn rather than declared with a key, because it carries the change's
  // number; see editRole for why the key has to come off.
  const heading = $('#itsmchange-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('itsmChangeFormTitle', () => {
    heading.textContent = fillIn(t('itsmchange.edit', 'Change {0}'), [change.number]);
  });

  swapTheLabel($('#itsmchange-submit'), 'itsmchange.save', 'Save the change');
  $('#itsmchange-delete').hidden = !can('changes:write');

  drawItsmChangeStanding(change);
  drawWorkOrders(orders?.items ?? []);

  const linked = $('#itsmchange-links');
  linked.hidden = false;
  await drawLinks(linked, 'change', change.id, can('changes:write'));
}

/**
 * Says where the open change stands and what its work orders say of when it
 * runs, and offers the states the machine lets it move on to - nothing where
 * its state ends it, or the reader may not work on changes.
 */
function drawItsmChangeStanding(change) {
  const minutes = (count) => fillIn(t('ticket.minutes', '{0} minutes'), [count]);
  const move = $('#form-itsmchange-move');
  const next = change.nextStateIds ?? [];

  $('#itsmchange-standing').textContent = fillIn(t('itsmchange.standing',
    'State: {0}. Planned: {1}. Ran: {2}. {3} planned and {4} accounted over {5} work orders.'), [
    catalogEntryTitle(itsmChangeLists.states, change.stateId),
    momentSpan(change.plannedStartAt, change.plannedEndAt),
    momentSpan(change.actualStartAt, change.actualEndAt),
    minutes(change.plannedMinutes), minutes(change.accountedMinutes), change.workOrders,
  ]);

  fillSelect(move.elements.stateId,
    next.map((id) => ({ value: String(id), label: catalogEntryTitle(itsmChangeLists.states, id) })),
    { labelKey: 'label', valueKey: 'value' });
  move.hidden = !next.length || !can('changes:write');
  $('#itsmchange-state').hidden = false;
}

/**
 * Writes the change: a new one, or what the open one says now. Its priority is
 * sent only where it was chosen, so that a category or an impact changed here
 * is ranked by the matrix rather than kept at the priority it had.
 */
async function saveItsmChange(form) {
  const id = form.elements.id.value;
  const number = (name) => Number(form.elements[name].value) || 0;
  const priority = number('priorityId');
  const day = form.elements.requestedDay.value;
  const body = {
    title: form.elements.title.value,
    description: form.elements.description.value,
    justification: form.elements.justification.value,
    categoryId: number('categoryId'),
    impactId: number('impactId'),
    ...(priority && priority !== itsmChangeShown?.priorityId ? { priorityId: priority } : {}),
    ...(number('managerId') ? { managerId: number('managerId') } : { clearManager: true }),
    ...(number('builderId') ? { builderId: number('builderId') } : { clearBuilder: true }),
    ...(day ? { requestedAt: momentIn(day, form.elements.requestedTime.value, readerZone()) }
      : { clearRequestedAt: true }),
  };

  await mutate(() => api(id ? `/changes/${id}` : '/changes',
    { method: id ? 'PUT' : 'POST', body: JSON.stringify(body) }),
  id ? t('msg.itsmChangeSaved', 'Change saved') : t('msg.itsmChangeAdded', 'Change added'),
  async (change) => {
    delete form.dataset.editing;
    await loadItsmChangePage();
    await openItsmChange(change.id);
  });
}

/** Moves the open change on to the state chosen. */
async function moveItsmChange(form) {
  if (!itsmChangeShown) return;

  const { id } = itsmChangeShown;

  await mutate(() => api(`/changes/${id}`,
    { method: 'PUT', body: JSON.stringify({ stateId: Number(form.elements.stateId.value) || 0 }) }),
  t('msg.itsmChangeMoved', 'Change moved on'),
  async () => {
    await loadItsmChangePage();
    await openItsmChange(id);
  });
}

/** Deletes the open change with its work orders and its links, once asked. */
async function deleteItsmChange() {
  if (!itsmChangeShown) return;

  const change = itsmChangeShown;
  const sure = await confirmDialog({
    title: t('itsmchange.deleteTitle', 'Delete the change?'),
    text: fillIn(t('itsmchange.deleteText', '{0} {1} goes with its work orders and its links.'),
      [change.number, change.title]),
    confirmLabel: t('itsmchange.deleteConfirm', 'Delete it'),
  });

  if (!sure) return;

  await mutate(() => api(`/changes/${change.id}`, { method: 'DELETE' }),
    t('msg.itsmChangeDeleted', 'Change deleted'),
    async () => {
      closeItsmChange();
      await loadItsmChangePage();
    });
}

/**
 * Puts the change form back to adding one, empty, with nothing below it.
 * keepShown leaves which change is open alone, for opening another in its
 * place.
 */
function resetItsmChangeForm({ keepShown = false } = {}) {
  const form = $('#form-itsmchange');

  form.reset();
  form.elements.id.value = '';
  delete form.dataset.editing;
  $('#itsmchange-fields').disabled = false;
  stopRedrawing('itsmChangeFormTitle');
  swapTheLabel($('#itsmchange-form-title'), 'itsmchange.create', 'Add a change');
  swapTheLabel($('#itsmchange-submit'), 'itsmchange.add', 'Add the change');
  $('#itsmchange-submit').hidden = !can('changes:write');
  $('#itsmchange-delete').hidden = true;
  $('#itsmchange-state').hidden = true;
  $('#itsmchange-standing').textContent = '';
  $('#itsmchange-workorders').hidden = true;
  $('#table-workorder tbody').replaceChildren();
  resetWorkOrderForm();
  $('#itsmchange-links').hidden = true;
  forgetLinks($('#itsmchange-links'));

  if (!keepShown) itsmChangeShown = null;
}

/** Closes the change below the list. */
function closeItsmChange() {
  dropLoads($('#itsmchange-detail'));
  resetItsmChangeForm();
  $('#itsmchange-detail').hidden = true;
}

/** Draws the open change's work orders, in the order of its plan. */
function drawWorkOrders(orders) {
  fillTable($('#table-workorder tbody'), orders.map(workOrderRow), 8, t('workorder.empty', 'No work orders yet.'));
  $('#itsmchange-workorders').hidden = false;
}

/** One work order as a row of its change's table. */
function workOrderRow(order) {
  return el('tr', {},
    el('td', { class: 'num', text: String(order.number) }),
    el('td', { class: 'text' },
      el('button', { type: 'button', class: 'link', text: order.title, onclick: () => openWorkOrder(order) })),
    el('td', { class: 'text' }, ...catalogEntryShown(itsmChangeLists.orderStates, order.stateId)),
    el('td', { class: 'text' }, ...catalogEntryShown(itsmChangeLists.orderTypes, order.workOrderTypeId)),
    el('td', { class: 'text', text: order.agentName || '–' }),
    el('td', { text: momentSpan(order.plannedStartAt, order.plannedEndAt) }),
    el('td', { text: momentSpan(order.actualStartAt, order.actualEndAt) }),
    el('td', { class: 'num', text: fillIn(t('ticket.minutes', '{0} minutes'), [order.accountedMinutes]) }),
  );
}

/**
 * Fills the work order form from a work order, or empty and of the default
 * type for a new one. Its state offers where it stands and where the machine
 * lets it go from there.
 */
function fillWorkOrderForm(form, order) {
  const choose = { labelKey: 'label', valueKey: 'value' };
  const states = order ? [order.stateId, ...(order.nextStateIds ?? [])] : [];

  fillSelect(form.elements.workOrderTypeId,
    catalogChoices(stillOffered(itsmChangeLists.orderTypes, order?.workOrderTypeId)), choose);
  fillSelect(form.elements.agentId, peopleChoices(false, order?.agentId, order?.agentName),
    { ...choose, placeholder: t('ticket.nobody', 'nobody') });
  fillSelect(form.elements.stateId,
    states.map((id) => ({ value: String(id), label: catalogEntryTitle(itsmChangeLists.orderStates, id) })), choose);

  const plain = itsmChangeLists.orderTypes.find((entry) => entry.name === 'workorder')?.id;

  form.elements.workOrderTypeId.value = String(order?.workOrderTypeId ?? plain ?? '');
  form.elements.agentId.value = order?.agentId ? String(order.agentId) : '';
  form.elements.stateId.value = order ? String(order.stateId) : '';
  form.elements.title.value = order?.title ?? '';
  form.elements.instruction.value = order?.instruction ?? '';
  form.elements.report.value = order?.report ?? '';
  form.elements.plannedMinutes.value = order ? String(order.plannedMinutes) : '';
  form.elements.minutes.value = '';

  for (const [field, at] of [
    ['plannedStart', order?.plannedStartAt], ['plannedEnd', order?.plannedEndAt],
    ['actualStart', order?.actualStartAt], ['actualEnd', order?.actualEndAt],
  ]) {
    const moment = at ? dayAndTimeIn(at, readerZone()) : { day: '', time: '' };

    setDateField(form.elements[`${field}Day`], moment.day);
    form.elements[`${field}Time`].value = moment.time;
  }
}

/** Opens the form for a new work order of the open change, without the report a new one has nothing for. */
function startWorkOrder() {
  const form = $('#form-workorder');

  resetWorkOrderForm();
  form.hidden = false;
  fillWorkOrderForm(form, null);
  form.scrollIntoView({ block: 'nearest' });
  form.elements.title.focus();
}

/**
 * Opens a work order in its form: all of it for whoever may work on changes,
 * the report alone for its agent - whom the server lets write nothing else -
 * and read only for anybody else.
 */
function openWorkOrder(order) {
  const form = $('#form-workorder');
  const plans = can('changes:write');
  const reports = plans || (Boolean(order.agentId) && order.agentId === me.user?.id);

  resetWorkOrderForm();
  workOrderShown = order;
  form.hidden = false;
  form.elements.id.value = String(order.id);
  fillWorkOrderForm(form, order);

  $('#workorder-plan').disabled = !plans;
  $('#workorder-report').hidden = false;
  $('#workorder-report').disabled = !reports;
  $('#workorder-submit').hidden = !reports;
  $('#workorder-delete').hidden = !plans;

  // Drawn rather than declared with a key, because it carries the work
  // order's number; see editRole for why the key has to come off.
  const heading = $('#workorder-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('workOrderFormTitle', () => {
    heading.textContent = fillIn(t('workorder.edit', 'Work order {0}'), [order.number]);
  });

  swapTheLabel($('#workorder-submit'), 'workorder.save', 'Save the work order');
  form.scrollIntoView({ block: 'nearest' });
}

/**
 * Writes the work order: a new one of the open change, or what the open one
 * says now - only what the reader may write of it, so that its agent's report
 * is not refused for the plan beside it.
 */
async function saveWorkOrder(form) {
  if (!itsmChangeShown) return;

  const changeId = itsmChangeShown.id;
  const order = workOrderShown;
  const moment = (field) => {
    const day = form.elements[`${field}Day`].value;

    return day ? momentIn(day, form.elements[`${field}Time`].value, readerZone()) : null;
  };
  const moments = (startField, endField, startKey, endKey, clearKey) => {
    const [start, end] = [moment(startField), moment(endField)];

    if (!start && !end) return { [clearKey]: true };

    return { ...(start ? { [startKey]: start } : {}), ...(end ? { [endKey]: end } : {}) };
  };
  const body = {};

  if (!$('#workorder-plan').disabled) {
    const agent = Number(form.elements.agentId.value) || 0;

    Object.assign(body, {
      title: form.elements.title.value,
      instruction: form.elements.instruction.value,
      workOrderTypeId: Number(form.elements.workOrderTypeId.value) || 0,
      plannedMinutes: Number(form.elements.plannedMinutes.value) || 0,
      ...(agent ? { agentId: agent } : { clearAgent: true }),
      ...moments('plannedStart', 'plannedEnd', 'plannedStartAt', 'plannedEndAt', 'clearPlanned'),
    });
  }

  if (order && !$('#workorder-report').disabled) {
    const state = Number(form.elements.stateId.value) || 0;

    Object.assign(body, {
      report: form.elements.report.value,
      minutes: Number(form.elements.minutes.value) || 0,
      ...(state && state !== order.stateId ? { stateId: state } : {}),
      ...moments('actualStart', 'actualEnd', 'actualStartAt', 'actualEndAt', 'clearActual'),
    });
  }

  await mutate(() => api(order ? `/work-orders/${order.id}` : `/changes/${changeId}/work-orders`,
    { method: order ? 'PUT' : 'POST', body: JSON.stringify(body) }),
  order ? t('msg.workOrderSaved', 'Work order saved') : t('msg.workOrderAdded', 'Work order added'),
  async () => {
    resetWorkOrderForm();
    await loadItsmChangePage();
    await openItsmChange(changeId);
  });
}

/** Deletes the open work order, once asked. */
async function deleteWorkOrder() {
  const order = workOrderShown;
  if (!order || !itsmChangeShown) return;

  const changeId = itsmChangeShown.id;
  const sure = await confirmDialog({
    title: t('workorder.deleteTitle', 'Delete the work order?'),
    text: fillIn(t('workorder.deleteText', '{0} goes, with its report and the time accounted on it.'),
      [order.title]),
    confirmLabel: t('workorder.deleteConfirm', 'Delete it'),
  });

  if (!sure) return;

  await mutate(() => api(`/work-orders/${order.id}`, { method: 'DELETE' }),
    t('msg.workOrderDeleted', 'Work order deleted'),
    async () => {
      resetWorkOrderForm();
      await loadItsmChangePage();
      await openItsmChange(changeId);
    });
}

/** Puts the work order form back to adding one, empty and closed. */
function resetWorkOrderForm() {
  const form = $('#form-workorder');

  form.reset();
  form.elements.id.value = '';
  delete form.dataset.editing;
  workOrderShown = null;
  $('#workorder-plan').disabled = false;
  $('#workorder-report').disabled = false;
  $('#workorder-report').hidden = true;
  stopRedrawing('workOrderFormTitle');
  swapTheLabel($('#workorder-form-title'), 'workorder.create', 'Add a work order');
  swapTheLabel($('#workorder-submit'), 'workorder.add', 'Add the work order');
  $('#workorder-submit').hidden = false;
  $('#workorder-delete').hidden = true;
  form.hidden = true;
}

function wireItsmChanges() {
  const filter = $('#form-itsmchange-filter');
  const reload = () => loadItsmChangePage().catch((err) => toastFailure(err));
  // From the first page, because a page of the old answer is not a page of the new one.
  const narrowed = () => {
    firstPage($('#table-itsmchange'));
    reload();
  };
  let pending;

  SERVER_PAGE_LOADERS['table-itsmchange'] = reload;

  filter.addEventListener('submit', (e) => {
    e.preventDefault();
    clearTimeout(pending);
    narrowed();
  });
  filter.elements.state.addEventListener('change', narrowed);
  filter.elements.q.addEventListener('input', () => {
    clearTimeout(pending);
    pending = setTimeout(narrowed, 250);
  });

  $('#itsmchange-new').addEventListener('click', startItsmChange);
  $('#form-itsmchange').addEventListener('submit', (e) => { e.preventDefault(); saveItsmChange(e.target); });
  $('#itsmchange-cancel').addEventListener('click', closeItsmChange);
  $('#itsmchange-delete').addEventListener('click', () => deleteItsmChange());
  $('#form-itsmchange-move').addEventListener('submit', (e) => { e.preventDefault(); moveItsmChange(e.target); });

  $('#workorder-new').addEventListener('click', startWorkOrder);
  $('#form-workorder').addEventListener('submit', (e) => { e.preventDefault(); saveWorkOrder(e.target); });
  $('#workorder-close').addEventListener('click', resetWorkOrderForm);
  $('#workorder-delete').addEventListener('click', () => deleteWorkOrder());

  wireLinkForm($('#itsmchange-links'));
}

// ----------------------------------------------------------------- tickets

/** The zone a moment is read and written in: the account's, or the browser's before it has one. */
function readerZone() {
  return me.user?.effectiveTimezone || Intl.DateTimeFormat().resolvedOptions().timeZone;
}

/**
 * A day and a time of day in a zone, as the moment they name.
 *
 * Intl reads a moment in a zone but cannot write one, so the offset is found by
 * reading back: the wall clock taken as UTC, read in the zone, says how far off it
 * is, and reading once more at the corrected moment settles a day the zone moves
 * its clocks on.
 */
function momentIn(day, time, zone) {
  const [y, m, d] = day.split('-').map(Number);
  const [h, mi] = (time || '00:00').split(':').map(Number);
  const wall = Date.UTC(y, m - 1, d, h, mi);

  const offset = (at) => {
    const parts = Object.fromEntries(new Intl.DateTimeFormat('en-US', {
      timeZone: zone, hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit',
      hour: '2-digit', minute: '2-digit',
    }).formatToParts(new Date(at)).map((part) => [part.type, part.value]));

    return Date.UTC(Number(parts.year), Number(parts.month) - 1, Number(parts.day),
      Number(parts.hour), Number(parts.minute)) - at;
  };

  const first = wall - offset(wall);

  return new Date(wall - offset(first)).toISOString();
}

/** A moment as the day and the time of day it is in a zone, as date and time fields hold them. */
function dayAndTimeIn(iso, zone) {
  const parts = Object.fromEntries(new Intl.DateTimeFormat('en-US', {
    timeZone: zone, hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit',
  }).formatToParts(new Date(iso)).map((part) => [part.type, part.value]));

  return { day: `${parts.year}-${parts.month}-${parts.day}`, time: `${parts.hour}:${parts.minute}` };
}

/**
 * Fills the ticket screens, for whoever may read tickets: the lists a ticket is
 * described by, the list with what it is asked by, and the ticket that is open,
 * read again.
 */
async function loadTickets() {
  if (!can('tickets:read')) return;

  const [queues, states, priorities, types, levels] = await Promise.all(
    ['/queues', CATALOGS.state.path, CATALOGS.priority.path, CATALOGS.type.path, '/service-levels']
      .map((path) => api(path)),
  );

  cache.levels = levels?.items ?? [];
  cache.ticketQueues = queues?.items ?? [];
  cache.states = states?.items ?? [];
  cache.priorities = priorities?.items ?? [];
  cache.types = types?.items ?? [];

  fillTicketSearch();

  const form = $('#form-ticket');
  if (!beingEdited(form) && !form.elements.id.value) {
    fillTicketForm(form, null, []);
    showTicketJob(form, false);
  }

  if (!beingEdited(form) && can('customers:read')) {
    await Promise.all([searchChoices('ticketContact'), searchChoices('ticketOrganisation')]);
  }

  await loadSavedSearches();
  await readTicketList();
  await loadNotifyChoices();

  if (!$('#view-ticket').hidden && openTicketShown) await readTheTicketAgain(openTicketShown.id);
  if (!$('#view-ticket-form').hidden && form.elements.id.value && !beingEdited(form)) {
    await correctTicket(form.elements.id.value);
  }
}

// ---------------------------------------------------------------- overview

/** The overview's tiles, each opening the ticket list on what it counts. */
const OVERVIEW_TILES = [
  { key: 'owned', label: () => t('counter.ownedList', 'My tickets'), query: `owner=me&${TO_DO}` },
  { key: 'responsible', label: () => t('overview.responsible', 'My responsibility'), query: `responsible=me&${TO_DO}` },
  { key: 'watched', label: () => t('counter.watchedList', 'My watched tickets'), query: `watched=true&${TO_DO}` },
  { key: 'overdue', label: () => t('overview.overdueTile', 'Overdue'), query: `overdue=true&${TO_DO}` },
];

/** Fills the overview for whoever reads tickets. */
async function loadOverview() {
  if (!can('tickets:read')) return;

  await loadWidgets();

  const overview = await api('/tickets/overview');
  if (!overview) return;

  cache.overviewDays = overview.days ?? [];

  drawOverviewTiles(overview);
  drawQueueLoads(overview.queues ?? []);
  drawDayLoads(cache.overviewDays);
}

// ------------------------------------------------------------------ widgets

/**
 * Reads the agent's widgets and the searches they may put up, and draws them:
 * the board, and the form where nobody is filling it in.
 */
async function loadWidgets() {
  const [widgets, searches, roles] = await Promise.all([api('/me/dashboard-widgets'), api('/me/ticket-searches'),
    can('roles:write') ? api('/roles') : null]);

  cache.widgets = widgets?.items ?? [];
  cache.widgetSearches = searches?.items ?? [];

  const form = $('#form-widget');
  if (form && !beingEdited(form) && !form.elements.id.value) fillWidgetSearches(form, null);

  const offer = $('#form-widget-role');
  if (offer && roles && !beingEdited(offer)) {
    fillSelect(offer.elements.roleId,
      (roles.items ?? []).map((role) => ({ value: String(role.id), label: roleTitle(role.name) })),
      { placeholder: t('widget.pickRole', 'a role…'), labelKey: 'label', valueKey: 'value' });
  }

  const inherited = cache.widgets.some((widget) => widget.inherited);
  $('#widget-inherited').hidden = !inherited;
  $('#widget-adopt').hidden = !inherited;
  $('#widget-reset').hidden = inherited || !cache.widgets.length;

  drawWidgets();
}

/** What the board was drawn from, to tell a widget changed from one asked again. */
let widgetsDrawn = '';

/**
 * Draws the board, each widget filled as it answers. Where the widgets are the
 * ones on the board already, as on every nudge, only what they show is asked
 * again: a board drawn anew closed the menu of a widget somebody had open.
 */
function drawWidgets() {
  const board = $('#overview-widgets');
  if (!board) return;

  // Whose they are as well: a role's widget can carry the id of one of the
  // agent's own, and a board kept across a sign-out the last account's menus.
  const drawn = JSON.stringify([me.user?.id ?? null, ...cache.widgets.map((widget) => [widget.id, widget.inherited,
    widget.kind, widget.title, widget.rows, widget.breakdown, widget.refreshSeconds, widget.search?.name ?? null,
    widget.search?.query ?? null])]);

  if (drawn === widgetsDrawn && board.querySelector('.widget')) {
    for (const widget of cache.widgets) fillWidget(widget).catch((err) => toastFailure(err));

    return;
  }

  widgetsDrawn = drawn;
  if (rowMenuOpen && board.contains(rowMenuOpen.menu)) closeRowMenu();
  board.replaceChildren(...cache.widgets.map((widget, at) => widgetCard(widget, at)));

  if (!cache.widgets.length) {
    board.append(el('p', { class: 'muted', text: t('widget.none', 'No widgets yet.') }));
  }

  for (const widget of cache.widgets) fillWidget(widget).catch((err) => toastFailure(err));
}

/** A widget's frame: its title, the way to change, move and take it away, and its body. */
function widgetCard(widget, at) {
  const title = widget.title || widget.search?.name || t('widget.untitled', 'A widget');
  const move = (by) => {
    const ids = cache.widgets.map((each) => each.id);
    const [moved] = ids.splice(at, 1);
    ids.splice(at + by, 0, moved);

    mutate(() => api('/me/dashboard-widgets/order', { method: 'PUT', body: JSON.stringify({ ids }) }),
      null, loadWidgets);
  };

  const remove = deleteButton({
    label: `${t('entity.widget', 'Widget')} "${title}"`,
    path: `/me/dashboard-widgets/${widget.id}`,
    message: t('widget.removed', 'The widget was taken away.'),
    after: loadWidgets,
    text: t('widget.remove', 'take away'),
    things: THINGS.widgets,
  });

  const actions = [
    el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editWidget(widget) }),
    at > 0 ? el('button', { class: 'link', 'data-action': 'earlier', text: t('widget.earlier', 'earlier'),
      onclick: () => move(-1) }) : null,
    at < cache.widgets.length - 1 ? el('button', { class: 'link', 'data-action': 'later',
      text: t('widget.later', 'later'), onclick: () => move(1) }) : null,
    remove,
  ].filter(Boolean);

  const card = el('section', { class: 'widget', 'data-widget': String(widget.id) });

  // A role's widget is changed by making the role's dashboard one's own first,
  // so it offers nothing to change in its place.
  card.append(
    el('div', { class: 'widget-head' }, el('h3', { text: title }), ...(widget.inherited ? [] : rowMenu(card, actions))),
    el('div', { class: 'widget-body', 'aria-live': 'polite' }));

  return card;
}

/**
 * Asks what a widget's search finds, as the agent, and draws it in its body:
 * the count, the first tickets, or how many by one field. A widget whose
 * search is no longer shared with the agent says so instead.
 */
async function fillWidget(widget) {
  const body = $(`#overview-widgets [data-widget="${widget.id}"] .widget-body`);
  if (!body) return;

  widget.filledAt = Date.now();

  if (!widget.search) {
    body.replaceChildren(el('p', { class: 'muted',
      text: t('widget.unavailable', 'Its saved search is no longer shared with you.') }));

    return;
  }

  const query = new URLSearchParams(widget.search.query);

  if (widget.kind === 'chart') {
    query.set('by', widget.breakdown);
    const counted = (await api(`/tickets/breakdown?${query}`))?.items ?? [];
    for (const { id, name } of counted) rememberAgent(id, name);
    body.replaceChildren(widgetChart(widget, counted));

    return;
  }

  query.set('limit', widget.kind === 'list' ? String(widget.rows) : '1');
  const page = await api(`/tickets?${inListOrder(query)}`);

  if (widget.kind === 'count') {
    body.replaceChildren(el('button', {
      type: 'button', class: 'overview-tile',
      onclick: () => openTicketList(widget.search.query),
    }, el('span', { class: 'overview-value', text: fmtCount(page?.totalCount ?? 0) }),
    el('span', { class: 'overview-label', text: t('widget.found', 'tickets found') })));

    return;
  }

  const tickets = page?.items ?? [];

  body.replaceChildren(tickets.length
    ? el('ul', { class: 'widget-list' }, ...tickets.map((ticket) => el('li', {},
      ticketLink(ticket.id, ticket.number),
      el('span', { class: 'widget-ticket-title', text: ticket.title }))))
    : el('p', { class: 'muted', text: t('ticket.empty', 'No tickets.') }));
}

/**
 * How many of what a search finds stand with each value of one field, as
 * bars, the most first: each bar opens the ticket list on what it counts.
 */
function widgetChart(widget, counted) {
  if (!counted.length) return el('p', { class: 'muted', text: t('ticket.empty', 'No tickets.') });

  return el('div', { class: 'count-bars' }, ...countBars(counted.map((item) => ({
    name: breakdownLabel(widget.breakdown, item),
    sign: iconOf(breakdownEntry(widget.breakdown, item)?.icon),
    count: item.count,
    open: () => openTicketList(breakdownQuery(widget, item)),
  }))));
}

/** A chart's search narrowed to what one of its bars counts: the value it stands for, or none for what nobody has. */
function breakdownQuery(widget, { id }) {
  const query = new URLSearchParams(widget.search.query);
  query.set(widget.breakdown, id == null ? 'none' : String(id));

  return query.toString();
}

/** The team, state, priority or type a value a chart counts by is, where it counts by one of them. */
function breakdownEntry(by, item) {
  const lists = { queue: cache.ticketQueues, state: cache.states, priority: cache.priorities, type: cache.types };

  return lists[by]?.find((entry) => entry.id === item.id);
}

/** The words a value a chart counts by is shown with, in the reader's language. */
function breakdownLabel(by, item) {
  if (item.id == null) return t('widget.nobody', 'nobody');

  const entry = breakdownEntry(by, item);
  if (!entry) return item.name || `#${item.id}`;

  switch (by) {
    case 'queue': return queuePath(entry, new Map(cache.ticketQueues.map((queue) => [queue.id, queue])));
    case 'state': return statusName(entry.name);
    case 'priority': return priorityName(entry.name);
    default: return ticketTypeName(entry.name);
  }
}

/**
 * Fills the widget form's choice of search: the agent's own, then those the
 * other agents share, and the one the widget shows already.
 */
function fillWidgetSearches(form, current) {
  const options = cache.widgetSearches.map((search) => ({
    value: String(search.id),
    label: search.mine ? search.name : `${search.name} – ${search.ownerName}`,
  }));

  if (current && !options.some((option) => option.value === String(current))) {
    options.push({ value: String(current), label: t('widget.unavailableSearch', 'a search no longer shared with you') });
  }

  fillSelect(form.elements.searchId, options,
    { placeholder: t('widget.pickSearch', 'a saved search…'), labelKey: 'label', valueKey: 'value' });
  form.elements.searchId.value = current ? String(current) : '';
}

/** Shows the fields of the kind of widget chosen, and only those. */
function showWidgetKind(form) {
  for (const label of $$('[data-widget-for]', form)) {
    label.hidden = label.dataset.widgetFor !== form.elements.kind.value;
  }
}

/** Sends the widget form, putting a widget up or changing one. */
function saveWidget(form) {
  const id = form.elements.id.value;
  const kind = form.elements.kind.value;
  const body = JSON.stringify({
    searchId: Number(form.elements.searchId.value),
    kind,
    title: form.elements.title.value.trim(),
    rows: Number(form.elements.rows.value),
    breakdown: kind === 'chart' ? form.elements.breakdown.value : '',
    refreshSeconds: Number(form.elements.refreshSeconds.value),
  });

  mutate(
    () => (id ? api(`/me/dashboard-widgets/${id}`, { method: 'PUT', body })
      : api('/me/dashboard-widgets', { method: 'POST', body })),
    id ? t('widget.saved', 'Widget saved') : t('widget.created', 'Widget added'),
    async () => { resetWidgetForm(); await loadWidgets(); },
  );
}

/** Opens a widget in the form, to change it. */
function editWidget(widget) {
  const form = $('#form-widget');

  form.elements.id.value = String(widget.id);
  fillWidgetSearches(form, widget.searchId);
  form.elements.kind.value = widget.kind;
  form.elements.title.value = widget.title ?? '';
  form.elements.rows.value = String(widget.rows);
  form.elements.breakdown.value = widget.breakdown || 'state';
  form.elements.refreshSeconds.value = String(widget.refreshSeconds);
  showWidgetKind(form);

  swapTheLabel($('#widget-form-title'), 'widget.edit', 'Change the widget');
  swapTheLabel($('#widget-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetWidgetForm, $('#widget-cancel'));
  form.elements.searchId.focus();
}

/** Puts the widget form back to adding a new one. */
function resetWidgetForm() {
  const form = $('#form-widget');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  fillWidgetSearches(form, null);
  showWidgetKind(form);

  swapTheLabel($('#widget-form-title'), 'widget.create', 'Add a widget');
  swapTheLabel($('#widget-submit'), 'action.create', 'Create');
  $('#widget-cancel').hidden = true;
  closeFormPopup(form);
}

/**
 * Asks again every widget whose interval has run out, while the overview is
 * on screen; one asked only when tickets change waits for that.
 */
function refreshDueWidgets() {
  if ($('#view-overview')?.hidden !== false) return;

  const now = Date.now();

  for (const widget of cache.widgets) {
    if (widget.refreshSeconds > 0 && now - (widget.filledAt ?? 0) >= widget.refreshSeconds * 1000) {
      fillWidget(widget).catch((err) => toastFailure(err));
    }
  }
}

/** Wires the widget form, the role's dashboard's ways in and out, and the clock that asks widgets again. */
function wireWidgets() {
  const form = $('#form-widget');
  if (!form) return;

  form.addEventListener('submit', (e) => { e.preventDefault(); saveWidget(form); });
  form.elements.kind.addEventListener('change', () => showWidgetKind(form));
  $('#widget-cancel').addEventListener('click', resetWidgetForm);
  showWidgetKind(form);

  $('#widget-adopt').addEventListener('click', () => mutate(
    () => api('/me/dashboard-widgets/adopt', { method: 'POST' }),
    t('widget.adopted', 'The dashboard is yours now.'), loadWidgets));

  $('#widget-reset').addEventListener('click', async () => {
    const back = await confirmDialog({
      title: t('widget.resetTitle', "Go back to your role's dashboard?"),
      text: t('widget.resetText', 'Your own widgets are taken away, and your role\'s dashboard is shown again.'),
      confirmLabel: t('widget.reset', "go back to my role's dashboard"),
    });

    if (back) {
      await mutate(() => api('/me/dashboard-widgets', { method: 'DELETE' }),
        t('widget.wentBack', "Your role's dashboard is shown again."), loadWidgets);
    }
  });

  const offer = $('#form-widget-role');
  offer.addEventListener('submit', (e) => {
    e.preventDefault();

    saveForm(offer, () => api(`/roles/${offer.elements.roleId.value}/dashboard`, { method: 'PUT' }),
      t('widget.offered', 'The role starts its agents with this dashboard now.'), () => { offer.reset(); });
  });

  $('#widget-role-clear').addEventListener('click', () => {
    const role = offer.elements.roleId.value;
    if (!role) return;

    mutate(() => api(`/roles/${role}/dashboard`, { method: 'DELETE' }),
      t('widget.roleCleared', 'The role offers no dashboard now.'), () => { offer.reset(); });
  });

  setInterval(refreshDueWidgets, 10_000);
}

/** A count, written the way the reader writes a whole number. */
function fmtCount(n) {
  return new Intl.NumberFormat(activeLocale(), { maximumFractionDigits: 0 }).format(n ?? 0);
}

/** The four tiles of the agent's own work. */
function drawOverviewTiles(overview) {
  const row = $('#overview-tiles');
  if (!row) return;

  row.replaceChildren(...OVERVIEW_TILES.map((tile) => el('button', {
    type: 'button',
    class: 'overview-tile',
    'data-tile': tile.key,
    onclick: () => openTicketList(tile.query),
  },
  el('span', { class: 'overview-value', text: fmtCount(overview[tile.key]) }),
  el('span', { class: 'overview-label', text: tile.label() }))));
}

/** Each reached queue's unfinished tickets by where they stand. */
function drawQueueLoads(loads) {
  const tbody = $('#table-overview-queues tbody');
  if (!tbody) return;

  const byId = new Map(cache.ticketQueues.map((queue) => [queue.id, queue]));

  fillTable(tbody, loads.map((load) => {
    const queue = byId.get(load.queueId);

    return el('tr', {},
      el('td', { class: 'text' }, el('button', {
        type: 'button',
        class: 'link',
        onclick: () => openTicketList(teamQuery(load.queueId)),
      }, iconOf(queue?.icon), queue ? queuePath(queue, byId) : `#${load.queueId}`)),
      el('td', { class: 'num', text: fmtCount(load.new) }),
      el('td', { class: 'num', text: fmtCount(load.open) }),
      el('td', { class: 'num', text: fmtCount(load.waiting) }),
      el('td', { class: 'num', text: fmtCount(load.overdue) }));
  }), 5, t('overview.noQueues', 'No team reaches you.'));
}

/** The overview's last two weeks, day by day. */
function drawDayLoads(days) {
  drawColumns($('#overview-chart'), $('#table-overview-days tbody'), dailyBuckets(days));
}

// ------------------------------------------------------------- statistics

/** The report the statistics last answered, to draw again at a new width. */
let reportShown = null;

/** What the statistics count by, as its column is headed: the key and the English. */
const REPORT_BY = {
  queue: ['field.queue', 'Team'],
  priority: ['field.priority', 'Priority'],
  type: ['field.type', 'Type'],
  owner: ['ticket.owner', 'Owner'],
  organisation: ['field.organisationId', 'Organisation'],
  serviceLevel: ['field.serviceLevelId', 'SLA/service agreement'],
};

/** The days a period choice covers, as the report's from and to. */
function reportPeriod(form) {
  const today = todayISO();
  const [y, m, d] = today.split('-').map(Number);
  const back = (days) => ISO_DAY(new Date(y, m - 1, d - days));

  switch (form.elements.period.value) {
    case '7': return { from: back(6), to: today };
    case '90': return { from: back(89), to: today };
    case 'month': return { from: ISO_DAY(new Date(y, m - 1, 1)), to: today };
    case 'lastMonth': return { from: ISO_DAY(new Date(y, m - 2, 1)), to: ISO_DAY(new Date(y, m - 1, 0)) };
    case 'year': return { from: ISO_DAY(new Date(y, 0, 1)), to: today };
    case 'custom': return { from: form.elements.from.value, to: form.elements.to.value };
    default: return { from: back(29), to: today };
  }
}

/** Reads the statistics the form asks for, and draws them. */
async function loadReport() {
  const form = $('#form-report');
  if (!form || !can('reports:read')) return;

  const custom = form.elements.period.value === 'custom';
  $$('.report-custom', form).forEach((label) => { label.hidden = !custom; });

  const { from, to } = reportPeriod(form);
  if (custom && (!from || !to)) return;

  const query = new URLSearchParams({ from, to, by: form.elements.by.value });

  reportShown = await api(`/reports/tickets?${query}`);
  if (!reportShown) return;

  drawReport(reportShown, form);
}

/** A share kept of what was owed, as a figure and in words; a dash where nothing was owed. */
function keptShare(kept, owed) {
  if (!owed) return { value: '–', of: '' };

  return {
    value: new Intl.NumberFormat(activeLocale(), { style: 'percent', maximumFractionDigits: 0 }).format(kept / owed),
    of: t('report.keptOf', '{0} of {1}').replace('{0}', fmtCount(kept)).replace('{1}', fmtCount(owed)),
  };
}

/** Whole minutes as the screen writes a span of time: minutes under an hour, hours above it. */
function fmtMinutesTaken(minutes) {
  if (minutes === null || minutes === undefined) return '–';
  if (minutes < 60) return t('ticket.minutes', '{0} minutes').replace('{0}', fmtCount(minutes));

  return fmtHours(minutes / 60);
}

/** What a row of the statistics is the tickets of, in words. */
function reportRowName(row, by) {
  if (row.id === 0) return by === 'owner' ? t('ticket.nobody', 'nobody') : t('report.none', 'none');
  if (!row.name) return `#${row.id}`;
  if (by === 'priority') return priorityName(row.name);
  if (by === 'type') return ticketTypeName(row.name);

  return row.name;
}

/** The statistics: the figures of the whole span, its columns and its rows. */
function drawReport(report, form) {
  const total = report.total ?? {};
  const answers = keptShare(total.responseKept, total.responseOwed);
  const solutions = keptShare(total.solutionKept, total.solutionOwed);

  $('#report-tiles').replaceChildren(...[
    [fmtCount(total.opened), t('overview.opened', 'Opened'), ''],
    [fmtCount(total.closed), t('overview.closed', 'Finished'), ''],
    [answers.value, t('report.responseKept', 'First responses in time'), answers.of],
    [solutions.value, t('report.solutionKept', 'Solutions in time'), solutions.of],
    [fmtMinutesTaken(total.averageResponseMinutes), t('report.responseAverage', 'Average first response'), ''],
    [fmtMinutesTaken(total.averageResolutionMinutes), t('report.resolutionAverage', 'Average time to finish'), ''],
  ].map(([value, label, detail]) => el('div', { class: 'report-tile' },
    el('span', { class: 'overview-value', text: value }),
    el('span', { class: 'overview-label', text: label }),
    detail ? el('span', { class: 'overview-label', text: detail }) : null)));

  drawColumns($('#report-chart'), $('#table-report-days tbody'), spanBuckets(report.days ?? []));

  const by = form.elements.by.value;
  swapTheLabel($('#report-rows-by'), ...(REPORT_BY[by] ?? REPORT_BY.queue));

  fillTable($('#table-report-rows tbody'), (report.rows ?? []).map((row) => {
    const rowAnswers = keptShare(row.responseKept, row.responseOwed);
    const rowSolutions = keptShare(row.solutionKept, row.solutionOwed);

    return el('tr', {},
      el('td', { class: 'text', text: reportRowName(row, by) }),
      el('td', { class: 'num', text: fmtCount(row.opened) }),
      el('td', { class: 'num', text: fmtCount(row.closed) }),
      el('td', { class: 'num', text: rowAnswers.value, title: rowAnswers.of }),
      el('td', { class: 'num', text: rowSolutions.value, title: rowSolutions.of }),
      el('td', { class: 'num', text: fmtMinutesTaken(row.averageResponseMinutes) }),
      el('td', { class: 'num', text: fmtMinutesTaken(row.averageResolutionMinutes) }));
  }), 7, t('report.noRows', 'No tickets in this span.'));
}

/** Wires the statistics' form: every change asks again. */
function wireReport() {
  const form = $('#form-report');
  if (!form) return;

  form.addEventListener('submit', (e) => { e.preventDefault(); loadReport().catch((err) => toastFailure(err)); });
  form.addEventListener('change', () => loadReport().catch((err) => toastFailure(err)));
}

// ------------------------------------------------- what tickets are sorted by

/** The English for the states a ticket ships with, by the identifier each is stored under. */
const SHIPPED_STATE_TITLES = {
  new: 'new',
  open: 'open',
  'pending-reminder': 'pending reminder',
  'pending-auto-close': 'pending auto close',
  closed: 'closed',
  removed: 'removed',
  merged: 'merged',
};

/** The English for the priorities that ship, as for the states: their rank in front, as a help desk names them. */
const SHIPPED_PRIORITY_TITLES = {
  '1-very-high': '1 very high',
  '2-high': '2 high',
  '3-normal': '3 normal',
  '4-low': '4 low',
  '5-very-low': '5 very low',
};

/** The English for the ticket types that ship, as for the states. */
const SHIPPED_TYPE_TITLES = {
  unclassified: 'unclassified',
  incident: 'incident',
  'service-request': 'service request',
};

/**
 * The English for the types a state can have, which are the server's
 * model.StateTypes: what the code does with a ticket in such a state. The type
 * field offers exactly these, so a state the server would refuse cannot be
 * chosen.
 */
const STATE_TYPE_TITLES = {
  new: 'new',
  open: 'open',
  'pending-reminder': 'pending, with a reminder',
  'pending-auto': 'pending, then moving by itself',
  closed: 'closed',
  removed: 'removed',
  merged: 'merged',
};

/** What a priority is called, in the reader's language, as statusName says for a state. */
function priorityName(name) {
  return t(`priority.${name}`, SHIPPED_PRIORITY_TITLES[name] ?? name);
}

/** What a ticket type is called, in the reader's language, as statusName says for a state. */
function ticketTypeName(name) {
  return t(`tickettype.${name}`, SHIPPED_TYPE_TITLES[name] ?? name);
}

/** What a state's type is called, in the reader's language. */
function stateTypeName(type) {
  return t(`statetype.${type}`, STATE_TYPE_TITLES[type] ?? type);
}

/**
 * The three cards of the ticket setup screen - states, priorities, types - each a
 * table and one form that makes a value or corrects one.
 *
 * What differs between them is one column and one field - a state's type, a
 * priority's level - and their words; the rest is the same and lives here once.
 * A shipped value the code relies on (isSystem) is offered its icon alone, because
 * the server refuses everything else: a button that is always refused teaches
 * somebody the screen is broken.
 */
const CATALOGS = {
  state: {
    path: '/ticket-states',
    things: 'states',
    columns: 5,
    create: ['catalog.stateCreate', 'Add a state'],
    title: (name) => statusName(name),
    editing: (name) => t('catalog.stateEdit', 'Edit the state {0}').replace('{0}', name),
    kind: () => t('field.state', 'State'),
    empty: () => t('catalog.statesEmpty', 'No states.'),
    created: () => t('msg.stateCreated', 'State created'),
    saved: () => t('msg.stateSaved', 'State saved'),
    deleted: () => t('msg.stateDeleted', 'State deleted'),
    cells: (entry) => [el('td', { class: 'text', text: stateTypeAndNext(entry) })],
    fill: (form, entry) => {
      form.elements.type.value = entry.type;
      form.elements.nextStateId.value = entry.nextStateId ? String(entry.nextStateId) : '';
      showNextState(form);
    },
    sent: (form) => (form.elements.type.value === 'pending-auto'
      ? { type: 'pending-auto', nextStateId: Number(form.elements.nextStateId.value) }
      : { type: form.elements.type.value }),
    reset: (form) => showNextState(form),
  },
  priority: {
    path: '/ticket-priorities',
    things: 'priorities',
    columns: 5,
    create: ['catalog.priorityCreate', 'Add a priority'],
    title: (name) => priorityName(name),
    editing: (name) => t('catalog.priorityEdit', 'Edit the priority {0}').replace('{0}', name),
    kind: () => t('field.priority', 'Priority'),
    empty: () => t('catalog.prioritiesEmpty', 'No priorities.'),
    created: () => t('msg.priorityCreated', 'Priority created'),
    saved: () => t('msg.prioritySaved', 'Priority saved'),
    deleted: () => t('msg.priorityDeleted', 'Priority deleted'),
    cells: (entry) => [el('td', { class: 'num', text: String(entry.level) })],
    fill: (form, entry) => { form.elements.level.value = String(entry.level); },
    sent: (form) => ({ level: Number(form.elements.level.value) }),
    reset: () => {},
  },
  type: {
    path: '/ticket-types',
    things: 'types',
    columns: 4,
    create: ['catalog.typeCreate', 'Add a type'],
    title: (name) => ticketTypeName(name),
    editing: (name) => t('catalog.typeEdit', 'Edit the type {0}').replace('{0}', name),
    kind: () => t('field.type', 'Type'),
    empty: () => t('catalog.typesEmpty', 'No types.'),
    created: () => t('msg.typeCreated', 'Type created'),
    saved: () => t('msg.typeSaved', 'Type saved'),
    deleted: () => t('msg.typeDeleted', 'Type deleted'),
    cells: () => [],
    fill: () => {},
    sent: () => ({}),
    reset: () => {},
  },
};

/**
 * Fills the ticket setup screen, for whoever may set it up. The three lists are
 * read by anybody who works tickets as well, but this screen is where they are
 * changed, and it is behind the same right.
 */
async function loadTicketSetup() {
  if (!can('queues:write')) return;

  const [queues, states, priorities, types, levels, unlocking, senders] = await Promise.all(
    ['/queues', CATALOGS.state.path, CATALOGS.priority.path, CATALOGS.type.path, '/service-levels',
      '/unlock-state-types', '/system-addresses']
      .map((path) => api(path)),
  );

  cache.levels = levels?.items ?? [];
  cache.queueSenders = senders?.items ?? [];
  loadQueueCard(queues?.items ?? []);

  const lists = { state: states?.items ?? [], priority: priorities?.items ?? [], type: types?.items ?? [] };

  // Not over a state somebody is part way through choosing a type for: this runs
  // on every reload of the screens, and refilling the select puts it back on its
  // first entry.
  const stateForm = $('#form-state');
  cache.ticketStates = lists.state;
  if (stateForm && !beingEdited(stateForm)) {
    fillSelect(stateForm.elements.type,
      Object.keys(STATE_TYPE_TITLES).map((type) => ({ value: type, label: stateTypeName(type) })),
      { labelKey: 'label', valueKey: 'value' });
    fillSelect(stateForm.elements.nextStateId,
      lists.state.filter(endsAWait).map((state) => ({ value: String(state.id), label: statusName(state.name) })),
      { labelKey: 'label', valueKey: 'value' });
    showNextState(stateForm);
  }

  for (const [kind, catalog] of Object.entries(CATALOGS)) {
    const tbody = $(`#table-${kind} tbody`);
    if (!tbody) continue;

    fillTable(tbody, lists[kind].map((entry) => catalogRow(kind, entry)), catalog.columns, catalog.empty());
  }

  drawUnlockTypes(unlocking?.items ?? []);
  await loadCalendars();
  loadSlaCard();
}

/**
 * Fills the communication screen, for whoever may set communication up: the
 * notifications and the text modules, QubitDesk's communication area. What a
 * notification's filter and a template's queue name is read through the
 * rules' own choices, which this right reads as the automation's does, so that
 * setting communication up takes no right to set the queues up.
 */
async function loadCommunication() {
  // The text modules have a right of their own, so the screen is filled for
  // either right with what that right reads, and nothing it does not.
  const communicates = can('communication:write');
  const keepsTexts = can('textmodules:write');
  if (!communicates && !keepsTexts) return;

  const asked = (allowed, path) => (allowed ? api(path) : null);
  const [notifying, templates, choices, mailboxes, mailServer, mailFilters, mailOAuth, addresses, levels] =
    await Promise.all([
      asked(communicates, '/notification-definitions'),
      asked(keepsTexts, '/response-templates'),
      api('/automation/choices'),
      ...['/mail-accounts', '/mail-server', '/mail-filters', '/mail-oauth-profiles', '/system-addresses']
        .map((path) => asked(communicates, path)),
      // The service levels a filter can choose are read with the tickets or the
      // queues; without either the choice is offered empty.
      communicates && (can('tickets:read') || can('queues:write')) ? api('/service-levels') : null,
    ]);

  if (keepsTexts) drawTemplates(templates, choices?.queues ?? []);
  if (!communicates) return;

  drawNotifications(notifying, filterChoicesOf(choices));
  drawSystemAddresses(addresses, choices?.queues ?? []);
  drawMailOAuth(mailOAuth);
  drawMailboxes(mailboxes, choices?.queues ?? []);
  drawMailServer(mailServer);
  drawMailFilters(mailFilters, {
    queues: choices?.queues ?? [], states: choices?.states ?? [], priorities: choices?.priorities ?? [],
    types: choices?.types ?? [], accounts: choices?.accounts ?? [], levels: levels?.items ?? [],
  });
}

// ---------------------------------------------------------------- mailboxes

/**
 * The mailboxes and when each was last read - or what that failed on, the
 * words the reading gave kept as they came, because they are the mail server's
 * and what somebody would search for.
 */
function drawMailboxes(page, queues) {
  cache.mailboxes = page?.items ?? [];
  cache.mailboxQueues = queues;

  const byId = new Map(queues.map((queue) => [queue.id, queue]));

  fillTable($('#table-mailbox tbody'), cache.mailboxes.map((mailbox) => el('tr', { 'data-record': String(mailbox.id) },
    el('td', { class: 'text', text: mailbox.name }),
    el('td', { class: 'text', text: `${mailbox.username} · ${mailbox.host}:${mailbox.port}` }),
    el('td', { class: 'text', text: byId.has(mailbox.queueId) ? queuePath(byId.get(mailbox.queueId), byId) : `#${mailbox.queueId}` }),
    el('td', { class: 'text' }, ...mailboxLastRead(mailbox)),
    el('td', { class: 'actions' },
      el('button', {
        class: 'link',
        'data-action': 'read',
        text: t('mailbox.readNow', 'read now'),
        onclick: (e) => readMailbox(mailbox, e.currentTarget, 'read'),
      }),
      el('button', {
        class: 'link',
        'data-action': 'reread',
        text: t('mailbox.rereadNow', 'read again what failed'),
        onclick: (e) => readMailbox(mailbox, e.currentTarget, 'reread'),
      }),
      el('button', {
        class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editMailbox(mailbox),
      }),
      deleteButton({
        label: `${t('entity.mailbox', 'Mailbox')} "${mailbox.name}"`,
        path: `/mail-accounts/${mailbox.id}`,
        message: t('msg.mailboxDeleted', 'Mailbox deleted'),
        after: refreshAll,
        things: THINGS.mailboxes,
      })),
  )), 5, t('mailbox.empty', 'No mailboxes yet.'));

  const form = $('#form-mailbox');
  if (form && !beingEdited(form) && !form.elements.id.value) {
    fillMailboxQueues(form, null);
    fillSignInChoice(form, null);
  }
}

/**
 * When a mailbox was last read, and whether that failed. Why it failed is the
 * mail server's or a message's own words, which nobody can translate, so they
 * are folded away under a sentence in the reader's language, as a connection
 * test's are.
 */
function mailboxLastRead(mailbox) {
  if (!mailbox.active) return [t('mailbox.notRead', 'not read')];
  if (!mailbox.lastFetchAt) return [t('mailbox.never', 'not read yet')];
  if (!mailbox.lastError) return [fmtMoment(mailbox.lastFetchAt)];

  return [`${fmtMoment(mailbox.lastFetchAt)} · ${t('mailbox.failed', 'failed')}`, detailDisclosure(mailbox.lastError)];
}

/** Fills the mailbox form's choice of queue: those still offered, and the one it names. */
function fillMailboxQueues(form, current) {
  const queues = cache.mailboxQueues.filter((queue) => queue.valid || queue.id === current);
  const byId = new Map(cache.mailboxQueues.map((queue) => [queue.id, queue]));

  fillSelect(form.elements.queueId,
    queues.map((queue) => ({ value: String(queue.id), label: queuePath(queue, byId) }))
      .sort((a, b) => a.label.localeCompare(b.label)),
    { labelKey: 'label', valueKey: 'value' });

  if (current) form.elements.queueId.value = String(current);
}

/**
 * Fills a form's choice of how it signs in - with its password, or through one
 * of the sign-in profiles still offered or the one it names already - and shows
 * the password only where it is the password.
 */
function fillSignInChoice(form, current) {
  const select = form.elements.oauthProfileId;

  fillSelect(select, [
    { value: '', label: t('mailbox.byPassword', 'its password') },
    ...cache.mailOAuthProfiles.filter((profile) => profile.valid || profile.id === current)
      .map((profile) => ({ value: String(profile.id), label: profile.name }))
      .sort((a, b) => a.label.localeCompare(b.label)),
  ], { labelKey: 'label', valueKey: 'value' });

  select.value = current ? String(current) : '';
  showThePasswordFor(form);
}

/** Shows a form's password only while it signs in with one, emptied once it does not. */
function showThePasswordFor(form) {
  const throughProfile = form.elements.oauthProfileId.value !== '';

  form.elements.password.closest('label').hidden = throughProfile;
  if (throughProfile) form.elements.password.value = '';
}

/**
 * What the mailbox form says, as the API takes it: the profile it signs in
 * through, or else the password where one was typed - and then no profile,
 * which only clearOAuthProfile can say to a mailbox that had one.
 */
function mailboxBody(form) {
  const body = {
    name: form.elements.name.value.trim(),
    host: form.elements.host.value.trim(),
    port: Number(form.elements.port.value),
    username: form.elements.username.value.trim(),
    security: form.elements.security.value,
    folder: form.elements.folder.value.trim() || 'INBOX',
    queueId: Number(form.elements.queueId.value),
    active: form.elements.active.checked,
    comment: form.elements.comment.value.trim(),
  };

  if (form.elements.oauthProfileId.value) {
    body.oauthProfileId = Number(form.elements.oauthProfileId.value);
  } else {
    body.clearOAuthProfile = true;
    if (form.elements.password.value) body.password = form.elements.password.value;
  }

  return body;
}

/** Saves the mailbox form: a new mailbox, or the one it corrects. */
function saveMailbox(form) {
  const id = form.elements.id.value;
  const body = JSON.stringify(mailboxBody(form));

  mutate(
    () => (id ? api(`/mail-accounts/${id}`, { method: 'PUT', body }) : api('/mail-accounts', { method: 'POST', body })),
    id ? t('msg.mailboxSaved', 'Mailbox saved') : t('msg.mailboxCreated', 'Mailbox set up'),
    async () => { resetMailboxForm(); await refreshAll(); },
  );
}

/** Signs in to the mailbox as the form has it, keeping nothing, and says what it found. */
function checkMailbox(form) {
  const id = form.elements.id.value;
  const body = JSON.stringify({ ...mailboxBody(form), ...(id ? { id: Number(id) } : {}) });

  mutate(() => api('/mail-accounts/check', { method: 'POST', body }), null, (found) => {
    toast(fillIn(t('mailbox.checked', 'Signed in: {0} messages in the folder.'), [found?.messages ?? 0]));
  });
}

/**
 * Reads a mailbox now - its unseen messages, or with how 'reread' those a
 * reading could not take in - and says what came of it.
 */
function readMailbox(mailbox, button, how) {
  turnOffWhile(button, () => mutate(
    async () => {
      try {
        return await api(`/mail-accounts/${mailbox.id}/${how}`, { method: 'POST' });
      } catch (err) {
        // A reading that failed is noted on the mailbox as well, and its row
        // would otherwise go on showing the last reading that worked. A list
        // that cannot be had leaves the table as it was rather than hiding why.
        await api('/mail-accounts').then((page) => drawMailboxes(page, cache.mailboxQueues), () => {});
        throw err;
      }
    },
    null,
    async (reading) => {
      toast(fillIn(t('mailbox.read', '{0} ticket(s) opened, {1} answer(s) written.'),
        [reading?.opened ?? 0, reading?.answered ?? 0]), 'ok');
      await refreshAll();
    },
  ));
}

/** Opens a mailbox in the form, to correct it; its password stays unless one is typed. */
function editMailbox(mailbox) {
  const form = $('#form-mailbox');

  form.elements.id.value = String(mailbox.id);
  form.elements.name.value = mailbox.name;
  form.elements.host.value = mailbox.host;
  form.elements.port.value = String(mailbox.port);
  form.elements.username.value = mailbox.username;
  form.elements.password.value = '';
  form.elements.password.placeholder = mailbox.passwordSet ? t('mailbox.passwordKept', 'kept unless typed again') : '';
  form.elements.security.value = mailbox.security;
  form.elements.folder.value = mailbox.folder;
  form.elements.active.checked = mailbox.active;
  form.elements.comment.value = mailbox.comment ?? '';
  fillMailboxQueues(form, mailbox.queueId);
  fillSignInChoice(form, mailbox.oauthProfileId ?? null);

  const heading = $('#mailbox-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('mailboxFormTitle', () => {
    heading.textContent = t('mailbox.edit', 'Change the mailbox {0}').replace('{0}', mailbox.name);
  });

  swapTheLabel($('#mailbox-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetMailboxForm, $('#mailbox-cancel'));
  form.elements.name.focus();
}

/** Puts the mailbox form back to setting up a new one. */
function resetMailboxForm() {
  const form = $('#form-mailbox');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  form.elements.password.placeholder = '';
  fillMailboxQueues(form, null);
  fillSignInChoice(form, null);

  stopRedrawing('mailboxFormTitle');
  swapTheLabel($('#mailbox-form-title'), 'mailbox.create', 'Set up a mailbox');
  swapTheLabel($('#mailbox-submit'), 'action.create', 'Create');
  $('#mailbox-cancel').hidden = true;
  closeFormPopup(form);
}

// ------------------------------------------------------------ outgoing mail

/**
 * Fills the outgoing server's card from what the server keeps - never its
 * password, of which the card says only whether one is kept - unless somebody
 * is filling the card in.
 */
function drawMailServer(server) {
  const form = $('#form-mailserver');
  if (!form || beingEdited(form)) return;

  form.elements.host.value = server?.host ?? '';
  form.elements.port.value = String(server?.port || 587);
  form.elements.security.value = server?.security || 'starttls';
  form.elements.username.value = server?.username ?? '';
  form.elements.password.value = '';
  form.elements.password.placeholder = server?.passwordSet ? t('mailbox.passwordKept', 'kept unless typed again') : '';
  form.elements.from.value = server?.from ?? '';
  fillSignInChoice(form, server?.oauthProfileId ?? null);
}

/** What the outgoing server's card says, as the API takes it: a profile, or else the password. */
function mailServerBody(form) {
  const profile = form.elements.oauthProfileId.value;

  return JSON.stringify({
    host: form.elements.host.value.trim(),
    port: Number(form.elements.port.value) || 0,
    security: form.elements.security.value,
    username: form.elements.username.value.trim(),
    password: profile ? '' : form.elements.password.value,
    from: form.elements.from.value.trim(),
    oauthProfileId: profile ? Number(profile) : null,
  });
}

/**
 * Wires the outgoing server's card: kept when it is saved, and tried at a
 * press, which sends nothing. Saved, the card is put back and drawn from the
 * answer, so that the password typed is not left in its field.
 */
function wireMailServer() {
  const form = $('#form-mailserver');
  if (!form) return;

  form.elements.oauthProfileId.addEventListener('change', () => showThePasswordFor(form));
  form.addEventListener('submit', (e) => {
    e.preventDefault();
    mutate(() => api('/mail-server', { method: 'PUT', body: mailServerBody(form) }),
      t('msg.mailServerSaved', 'Outgoing mail saved'),
      async (server) => {
        form.reset();
        drawMailServer(server);

        // Whether an answer by mail can go out is the server's to say, and it
        // says it with the account: asked again, so that the channel is offered
        // from the moment the server is set up rather than from the next sign-in.
        me.sendsMail = (await api('/me'))?.sendsMail === true;
        offerArticleChannels();
      });
  });
  $('#mailserver-check').addEventListener('click', () => {
    mutate(() => api('/mail-server/check', { method: 'POST', body: mailServerBody(form) }), null,
      () => toast(t('mailserver.checked', 'Signed in: the server takes mail from that address.')));
  });
}

/** Wires the mailbox form. */
function wireMailboxes() {
  const form = $('#form-mailbox');
  if (!form) return;

  form.addEventListener('submit', (e) => { e.preventDefault(); saveMailbox(form); });
  form.elements.oauthProfileId.addEventListener('change', () => showThePasswordFor(form));
  $('#mailbox-check').addEventListener('click', () => checkMailbox(form));
  $('#mailbox-cancel').addEventListener('click', resetMailboxForm);
}

// ------------------------------------------------------------- mail filters

/**
 * How many conditions the mail filter form holds at most, the server's
 * model.MaxMailFilterConditions; TestTheRowsAFormAddsStopWhereTheServerDoes holds
 * the two together.
 */
const MAX_MAIL_CONDITIONS = 20;

/**
 * The mail filters, in the order they run in, each saying in words what it
 * tests and what it does - so that the list reads as the run does.
 */
function drawMailFilters(page, lists) {
  cache.mailFilters = page?.items ?? [];
  cache.mailFilterLists = lists;

  fillTable($('#table-mailfilter tbody'), cache.mailFilters.map((filter) => el('tr', { 'data-record': String(filter.id) },
    el('td', { class: 'text', text: filter.name }),
    el('td', { class: 'text', text: filter.conditions.map(conditionInWords).join(' · ') }),
    el('td', { class: 'text', text: mailFilterDoes(filter) }),
    el('td', { text: validityWord(filter) }),
    el('td', { class: 'actions' },
      el('button', {
        class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editMailFilter(filter),
      }),
      deleteButton({
        label: `${t('entity.mailfilter', 'Mail filter')} "${filter.name}"`,
        path: `/mail-filters/${filter.id}`,
        message: t('msg.mailFilterDeleted', 'Mail filter deleted'),
        after: refreshAll,
        things: THINGS.mailfilters,
      })),
  )), 5, t('mailfilter.empty', 'No mail filters yet.'));

  const form = $('#form-mailfilter');
  if (form && !beingEdited(form) && !form.elements.id.value) fillMailFilterChoices(form, {}, {});
}

/** A condition of a mail filter in words: the header, how it is tested, and what for. */
function conditionInWords(condition) {
  const header = condition.header === 'Body' ? t('mailfilter.body', 'the text') : condition.header;
  let sentence = t('mailfilter.contains', '{0} contains {1}');

  if (condition.address && condition.negate) sentence = t('mailfilter.isNot', '{0} is not {1}');
  else if (condition.address) sentence = t('mailfilter.is', '{0} is {1}');
  else if (condition.negate) sentence = t('mailfilter.lacks', '{0} does not contain {1}');

  return fillIn(sentence, [header, condition.pattern]);
}

/** What a mail filter does to a message it takes, in words: what it ignores or chooses, and whether it ends the run. */
function mailFilterDoes(filter) {
  const lists = cache.mailFilterLists;
  const { set } = filter;
  const said = [];

  if (set.ignore) said.push(t('mailfilter.ignores', 'ignores the message'));

  for (const [field, list, word] of [
    ['queueId', lists.queues, (entry) => entry.name],
    ['stateId', lists.states, (entry) => statusName(entry.name)],
    ['priorityId', lists.priorities, (entry) => priorityName(entry.name)],
    ['typeId', lists.types, (entry) => ticketTypeName(entry.name)],
    ['ownerId', lists.accounts, (entry) => entry.name],
    ['responsibleId', lists.accounts, (entry) => entry.name],
    ['serviceLevelId', lists.levels, (entry) => entry.name],
  ]) {
    if (!set[field]) continue;

    const entry = list.find((candidate) => candidate.id === set[field]);
    said.push(`${fieldName(field)}: ${entry ? word(entry) : `#${set[field]}`}`);

    if (field === 'stateId' && set.pendingMinutes) {
      said.push(fillIn(t('mailfilter.waits', 'waits {0} minutes'), [set.pendingMinutes]));
    }
  }

  if (set.contactId) said.push(`${fieldName('contactId')}: ${filter.contactName || `#${set.contactId}`}`);
  if (set.organisationId) {
    said.push(`${fieldName('organisationId')}: ${filter.organisationName || `#${set.organisationId}`}`);
  }

  if (filter.stopAfterMatch) said.push(t('mailfilter.stops', 'ends the run'));

  return said.join(' · ');
}

/**
 * Fills the mail filter form's choices: each list's entries still offered, and
 * the one the filter names whatever it is now, behind a first entry choosing
 * nothing - the message decides it as if no filter had taken it.
 */
function fillMailFilterChoices(form, set, names) {
  const lists = cache.mailFilterLists;
  const offer = (select, list, current, word = (entry) => entry.name, keep = () => true) => {
    const entries = list.filter((entry) => (entry.valid && keep(entry)) || entry.id === current)
      .map((entry) => ({ value: String(entry.id), label: word(entry) }));

    fillSelect(select, entries,
      { placeholder: t('mailfilter.asItComes', 'as it comes'), labelKey: 'label', valueKey: 'value' });
    select.value = current ? String(current) : '';
  };

  offer(form.elements.queueId, lists.queues, set.queueId);
  offer(form.elements.stateId, lists.states, set.stateId, (state) => statusName(state.name),
    (state) => state.type !== 'merged');
  offer(form.elements.priorityId, lists.priorities, set.priorityId, (priority) => priorityName(priority.name));
  offer(form.elements.typeId, lists.types, set.typeId, (type) => ticketTypeName(type.name));
  offer(form.elements.ownerId, lists.accounts, set.ownerId);
  offer(form.elements.responsibleId, lists.accounts, set.responsibleId);
  offer(form.elements.serviceLevelId, lists.levels, set.serviceLevelId);
  offerFound('mailFilterContact', keptEntry(set.contactId, names.contact));
  offerFound('mailFilterOrganisation', keptEntry(set.organisationId, names.organisation));
  showMailFilterWait(form);
}

/** Shows the wait only where the state chosen waits, as a macro's step shows it. */
function showMailFilterWait(form) {
  const state = cache.mailFilterLists.states
    .find((candidate) => String(candidate.id) === form.elements.stateId.value);
  const waits = state?.type === 'pending-reminder' || state?.type === 'pending-auto';
  const minutes = form.elements.pendingMinutes;

  minutes.closest('label').hidden = !waits;
  minutes.required = waits && !form.elements.ignore.checked;
  if (!waits) minutes.value = '';
}

/**
 * An ignored message opens no ticket, so the choices for one are put away
 * while ignore is on - and nothing put away stays required, or the form would
 * refuse to be sent for a field nobody can see.
 */
function showMailFilterChoices(form) {
  $('#mailfilter-choices').hidden = form.elements.ignore.checked;
  showMailFilterWait(form);
}

/**
 * One condition of the mail filter form: the header, what is looked for in it,
 * whether that is an address compared exactly, whether the condition holds where
 * it is not found, and the button that takes it out. The conditions all hold or
 * the filter takes nothing, so their order says nothing and is not offered.
 */
function mailConditionRow(condition = { header: 'Subject', pattern: '' }) {
  const row = el('li', { class: 'mail-condition' });
  const header = el('input', {
    type: 'text', list: 'mailfilter-headers', maxlength: '100', required: true, value: condition.header,
  });
  const pattern = el('input', { type: 'text', maxlength: '500', required: true, value: condition.pattern });
  const tick = (name, checked) => {
    const box = el('input', { type: 'checkbox', checked: Boolean(checked) });
    const words = el('span', { class: 'switch-label' });

    box.dataset.condition = name;

    return [el('label', { class: 'switch' }, box, el('span', { class: 'switch-track' }), words), words];
  };
  const [address, addressWords] = tick('address', condition.address);
  const [negate, negateWords] = tick('negate', condition.negate);
  const out = el('button', { type: 'button', class: 'link' });

  header.dataset.condition = 'header';
  pattern.dataset.condition = 'pattern';
  swapTheLabel(addressWords, 'mailfilter.exactAddress', 'An address, compared exactly');
  swapTheLabel(negateWords, 'mailfilter.negate', 'Holds where it is not found');
  swapTheLabel(out, 'macro.removeStep', 'remove');
  out.addEventListener('click', () => {
    const form = row.closest('form');

    row.remove();
    rowsChanged(form);
    showConditionBound();
    $('#mailfilter-add-condition').focus();
  });

  row.append(
    el('div', { class: 'grid' }, fieldLabelled('header', header), fieldLabelled('pattern', pattern), address, negate),
    el('div', { class: 'row' }, out),
  );

  return row;
}

/** Offers another condition only while the form holds fewer than the server takes. */
function showConditionBound() {
  const add = $('#mailfilter-add-condition');
  if (add) add.disabled = $$('#mailfilter-conditions > li').length >= MAX_MAIL_CONDITIONS;
}

/** The conditions the form holds, as the API takes them. */
function mailConditionsOf() {
  return $$('#mailfilter-conditions > li').map((row) => ({
    header: $('[data-condition="header"]', row).value.trim(),
    pattern: $('[data-condition="pattern"]', row).value.trim(),
    address: $('[data-condition="address"]', row).checked,
    negate: $('[data-condition="negate"]', row).checked,
  }));
}

/** What the mail filter form says, as the API takes it: an ignored message is given nothing else. */
function mailFilterBody(form) {
  const chosen = (name) => (form.elements[name].value ? Number(form.elements[name].value) : null);
  const set = form.elements.ignore.checked ? { ignore: true } : {
    queueId: chosen('queueId'),
    stateId: chosen('stateId'),
    pendingMinutes: Number(form.elements.pendingMinutes.value) || 0,
    priorityId: chosen('priorityId'),
    typeId: chosen('typeId'),
    ownerId: chosen('ownerId'),
    responsibleId: chosen('responsibleId'),
    contactId: chosen('contactId'),
    organisationId: chosen('organisationId'),
    serviceLevelId: chosen('serviceLevelId'),
  };

  return {
    name: form.elements.name.value.trim(),
    comment: form.elements.comment.value.trim(),
    validity: form.elements.validity.value,
    stopAfterMatch: form.elements.stopAfterMatch.checked,
    conditions: mailConditionsOf(),
    set,
  };
}

/** Saves the mail filter form: a new filter, or the one it corrects. */
function saveMailFilter(form) {
  const id = form.elements.id.value;
  const sent = sentBody(form, mailFilterBody);
  if (!sent) return;

  const body = JSON.stringify(sent);

  mutate(
    () => (id ? api(`/mail-filters/${id}`, { method: 'PUT', body }) : api('/mail-filters', { method: 'POST', body })),
    id ? t('msg.mailFilterSaved', 'Mail filter saved') : t('msg.mailFilterCreated', 'Mail filter created'),
    async () => { resetMailFilterForm(); await refreshAll(); },
  );
}

/** Puts a mail filter, or what is written of one, into the mail filter form's fields. */
function fillMailFilterFields(form, filter) {
  const set = filter.set ?? {};

  form.elements.name.value = filter.name ?? '';
  form.elements.comment.value = filter.comment ?? '';
  form.elements.validity.value = validityOf(filter);
  form.elements.stopAfterMatch.checked = filter.stopAfterMatch ?? false;
  form.elements.ignore.checked = set.ignore ?? false;
  $('#mailfilter-conditions').replaceChildren(...(filter.conditions ?? []).map((condition) => mailConditionRow(condition)));
  showConditionBound();
  fillMailFilterChoices(form, set, { contact: filter.contactName, organisation: filter.organisationName });
  form.elements.pendingMinutes.value = set.pendingMinutes ? String(set.pendingMinutes) : '';
  showMailFilterChoices(form);
}

/** Opens a mail filter in the form, to correct it. */
function editMailFilter(filter) {
  const form = $('#form-mailfilter');

  closeExpertMode(form);
  form.elements.id.value = String(filter.id);
  fillMailFilterFields(form, filter);

  const heading = $('#mailfilter-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('mailFilterFormTitle', () => {
    heading.textContent = t('mailfilter.edit', 'Change the mail filter {0}').replace('{0}', filter.name);
  });

  swapTheLabel($('#mailfilter-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetMailFilterForm, $('#mailfilter-cancel'));
  form.elements.name.focus();
}

/** Puts the mail filter form back to adding a new filter, with one empty condition. */
function resetMailFilterForm() {
  const form = $('#form-mailfilter');
  if (!form) return;

  closeExpertMode(form);
  form.reset();
  form.elements.id.value = '';
  $('#mailfilter-conditions').replaceChildren(mailConditionRow());
  showConditionBound();
  fillMailFilterChoices(form, {}, {});
  showMailFilterChoices(form);

  stopRedrawing('mailFilterFormTitle');
  swapTheLabel($('#mailfilter-form-title'), 'mailfilter.create', 'Add a mail filter');
  swapTheLabel($('#mailfilter-submit'), 'action.create', 'Create');
  $('#mailfilter-cancel').hidden = true;
  closeFormPopup(form);
}

/** Wires the mail filter form: saving, a condition more, ignore and the wait. */
function wireMailFilters() {
  const form = $('#form-mailfilter');
  if (!form) return;

  form.addEventListener('submit', (e) => { e.preventDefault(); saveMailFilter(form); });
  $('#mailfilter-cancel').addEventListener('click', resetMailFilterForm);
  expertMode(form, { bodyOf: mailFilterBody, fill: fillMailFilterFields });
  $('#mailfilter-add-condition').addEventListener('click', () => {
    if ($$('#mailfilter-conditions > li').length >= MAX_MAIL_CONDITIONS) return;

    const row = mailConditionRow();
    $('#mailfilter-conditions').append(row);
    rowsChanged(form);
    showConditionBound();
    $('[data-condition="header"]', row).focus();
  });
  form.elements.ignore.addEventListener('change', () => showMailFilterChoices(form));
  form.elements.stateId.addEventListener('change', () => showMailFilterWait(form));
  $('#mailfilter-conditions').replaceChildren(mailConditionRow());
}

// --------------------------------------------------- sign-in at mail providers

/** Where a mail provider sends the browser back to; the server names the same page. */
const MAIL_OAUTH_CALLBACK = '/mail-oauth/done';

/** The key the profile a sign-in is for waits under while the browser is at the provider. */
const MAIL_OAUTH_WAITING = 'qubitdesk.mailOAuthProfile';

/**
 * What a profile starts from for the two providers asked for most: their
 * addresses for any organisation, and the scope that reads and sends mail -
 * with offline_access for Microsoft, which brings the refresh token, where
 * Google is asked for offline access in the sign-in itself.
 */
const MAIL_OAUTH_PRESETS = {
  microsoft: {
    name: 'Microsoft 365',
    authUrl: 'https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize',
    tokenUrl: 'https://login.microsoftonline.com/organizations/oauth2/v2.0/token',
    scope: 'https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send offline_access',
  },
  google: {
    name: 'Google',
    authUrl: 'https://accounts.google.com/o/oauth2/v2/auth',
    tokenUrl: 'https://oauth2.googleapis.com/token',
    scope: 'https://mail.google.com/',
  },
};

/** The sign-in profiles, and whether and when somebody signed in at the provider through each. */
function drawMailOAuth(page) {
  cache.mailOAuthProfiles = page?.items ?? [];

  fillTable($('#table-mailoauth tbody'), cache.mailOAuthProfiles.map((profile) => el('tr', { 'data-record': String(profile.id) },
    el('td', { class: 'text', text: profile.name }),
    el('td', { class: 'text', text: hostOf(profile.authUrl) }),
    el('td', {
      text: profile.authorizedAt ? fmtMoment(profile.authorizedAt) : t('mailoauth.notYet', 'not yet'),
    }),
    el('td', { text: validityWord(profile) }),
    el('td', { class: 'actions' },
      el('button', {
        class: 'link',
        'data-action': 'authorize',
        text: t('mailoauth.signInNow', 'sign in at the provider'),
        onclick: (e) => signInThroughProfile(profile, e.currentTarget),
      }),
      el('button', {
        class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editMailOAuth(profile),
      }),
      deleteButton({
        label: `${t('entity.mailoauth', 'Sign-in profile')} "${profile.name}"`,
        path: `/mail-oauth-profiles/${profile.id}`,
        message: t('msg.mailOAuthDeleted', 'Sign-in profile deleted'),
        after: refreshAll,
        things: THINGS.mailoauth,
      })),
  )), 5, t('mailoauth.empty', 'No sign-in profiles yet.'));
}

/** The host an address names, or the address where it names none. */
function hostOf(address) {
  try {
    return new URL(address).host;
  } catch {
    return address;
  }
}

/** Fills the form from a preset, leaving the client's own fields as they are. */
function applyMailOAuthPreset(form) {
  const preset = MAIL_OAUTH_PRESETS[form.elements.preset.value];
  if (!preset) return;

  for (const field of ['name', 'authUrl', 'tokenUrl', 'scope']) form.elements[field].value = preset[field];
  form.dataset.editing = 'yes';
}

/** What the sign-in profile form says, as the API takes it; the secret only where one was typed. */
function mailOAuthBody(form) {
  const body = {
    name: form.elements.name.value.trim(),
    authUrl: form.elements.authUrl.value.trim(),
    tokenUrl: form.elements.tokenUrl.value.trim(),
    clientId: form.elements.clientId.value.trim(),
    scope: form.elements.scope.value.trim(),
    pkce: form.elements.pkce.checked,
    validity: form.elements.validity.value,
  };

  if (form.elements.clientSecret.value) body.clientSecret = form.elements.clientSecret.value;

  return body;
}

/** Saves the sign-in profile form: a new profile, or the one it corrects. */
function saveMailOAuth(form) {
  const id = form.elements.id.value;
  const body = JSON.stringify(mailOAuthBody(form));

  mutate(
    () => (id ? api(`/mail-oauth-profiles/${id}`, { method: 'PUT', body })
      : api('/mail-oauth-profiles', { method: 'POST', body })),
    id ? t('msg.mailOAuthSaved', 'Sign-in profile saved') : t('msg.mailOAuthCreated', 'Sign-in profile created'),
    async () => { resetMailOAuthForm(); await refreshAll(); },
  );
}

/** Opens a profile in the form, to correct it; its secret stays unless one is typed. */
function editMailOAuth(profile) {
  const form = $('#form-mailoauth');

  form.elements.id.value = String(profile.id);
  form.elements.preset.value = '';
  for (const field of ['name', 'authUrl', 'tokenUrl', 'clientId', 'scope']) form.elements[field].value = profile[field];
  form.elements.clientSecret.value = '';
  form.elements.clientSecret.placeholder = profile.clientSecretSet ? t('mailbox.passwordKept', 'kept unless typed again') : '';
  form.elements.pkce.checked = profile.pkce;
  form.elements.validity.value = validityOf(profile);

  const heading = $('#mailoauth-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('mailOAuthFormTitle', () => {
    heading.textContent = t('mailoauth.edit', 'Change the sign-in profile {0}').replace('{0}', profile.name);
  });

  swapTheLabel($('#mailoauth-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetMailOAuthForm, $('#mailoauth-cancel'));
  form.elements.name.focus();
}

/** Puts the sign-in profile form back to adding a new profile. */
function resetMailOAuthForm() {
  const form = $('#form-mailoauth');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  form.elements.clientSecret.placeholder = '';

  stopRedrawing('mailOAuthFormTitle');
  swapTheLabel($('#mailoauth-form-title'), 'mailoauth.create', 'Add a sign-in profile');
  swapTheLabel($('#mailoauth-submit'), 'action.create', 'Create');
  $('#mailoauth-cancel').hidden = true;
  closeFormPopup(form);
}

/**
 * Sends the browser to the provider to sign in through a profile. It comes back
 * to MAIL_OAUTH_CALLBACK, where finishTheMailSignIn finds the profile it was for.
 */
function signInThroughProfile(profile, button) {
  turnOffWhile(button, () => mutate(() => api(`/mail-oauth-profiles/${profile.id}/authorize`, { method: 'POST' }), null, (begun) => {
    sessionStorage.setItem(MAIL_OAUTH_WAITING, String(profile.id));
    window.location.assign(begun.url);
  }));
}

/**
 * Finishes a sign-in at a mail provider the browser came back from, before the
 * first load, and answers what the page should say once it has. The code and
 * the state are taken off the address at once, as an OpenID round's are.
 */
async function finishTheMailSignIn() {
  if (window.location.pathname !== MAIL_OAUTH_CALLBACK) return null;

  const back = new URLSearchParams(window.location.search);
  window.history.replaceState(null, '', '/');

  const profile = sessionStorage.getItem(MAIL_OAUTH_WAITING);
  sessionStorage.removeItem(MAIL_OAUTH_WAITING);

  const notConfirmed = t('mailoauth.notConfirmed', 'The provider did not confirm the sign-in.');
  if (!profile || !back.get('code') || !back.get('state')) return { problem: notConfirmed };

  try {
    const answer = await api(`/mail-oauth-profiles/${profile}/finish`, {
      method: 'POST', body: JSON.stringify({ state: back.get('state'), code: back.get('code') }),
    });

    return { signedIn: answer?.name ?? '' };
  } catch (err) {
    return { problem: err.message || notConfirmed };
  }
}

/** Says what a sign-in at a mail provider came to, on the screen it was begun from. */
function sayWhatTheMailSignInCameTo(returned) {
  if (!returned) return;

  switchView('communication');

  if (returned.problem) toast(returned.problem, 'error');
  else toast(fillIn(t('mailoauth.signedInNow', 'Signed in at the provider through {0}.'), [returned.signedIn]), 'ok');
}

/** Wires the sign-in profile form, and shows the address to register at the provider. */
function wireMailOAuth() {
  const form = $('#form-mailoauth');
  if (!form) return;

  $('#mailoauth-redirect').textContent = window.location.origin + MAIL_OAUTH_CALLBACK;
  form.addEventListener('submit', (e) => { e.preventDefault(); saveMailOAuth(form); });
  $('#mailoauth-cancel').addEventListener('click', resetMailOAuthForm);
  form.elements.preset.addEventListener('change', () => applyMailOAuthPreset(form));
}

/**
 * The state types a lock runs out in, one switch each. The shipped ones are on
 * and cannot be switched off, because the server refuses a list leaving them
 * out. Not redrawn over a choice somebody is part way through.
 */
function drawUnlockTypes(kept) {
  const form = $('#form-unlock-types');
  if (!form || beingEdited(form)) return;

  $('#unlock-types').replaceChildren(...Object.keys(STATE_TYPE_TITLES).map((type) => {
    const entry = kept.find((candidate) => candidate.type === type);

    return el('label', { class: `switch perm-switch${entry?.isSystem ? ' muted' : ''}` },
      el('input', {
        type: 'checkbox', name: 'types', value: type, checked: Boolean(entry), disabled: Boolean(entry?.isSystem),
      }),
      el('span', { class: 'switch-track' }),
      el('span', { class: 'perm-name', text: stateTypeName(type) }));
  }));
}

/** Wires the form that names the state types a lock runs out in. */
function wireUnlockTypes() {
  const form = $('#form-unlock-types');

  form.addEventListener('submit', (e) => {
    e.preventDefault();

    const types = [...form.querySelectorAll('input[name="types"]')]
      .filter((box) => box.checked).map((box) => box.value);

    mutate(
      () => api('/unlock-state-types', { method: 'PUT', body: JSON.stringify({ types }) }),
      t('msg.unlockTypesSaved', 'Saved where a lock runs out'),
      refreshAll,
    );
  });
}

/**
 * Whether a ticket whose wait is over may move on to a state - offered, not
 * waiting itself, not merged - as the server holds a waiting state's next state
 * to.
 */
function endsAWait(state) {
  return state.valid && !['pending-auto', 'pending-reminder', 'merged'].includes(state.type);
}

/**
 * Shows the choice of the state a waiting state moves a ticket on to only for
 * a state of that type, and makes it needed there: hidden, it must not be
 * required, or the form could not be sent and would not say why.
 */
function showNextState(form) {
  const waits = form.elements.type.value === 'pending-auto';

  $('#state-next').hidden = !waits;
  form.elements.nextStateId.required = waits;
}

/** A state's type, and for a waiting state the state it moves a ticket on to. */
function stateTypeAndNext(entry) {
  const next = cache.ticketStates.find((state) => state.id === entry.nextStateId);

  return next ? `${stateTypeName(entry.type)} → ${statusName(next.name)}` : stateTypeName(entry.type);
}

/** One value as a row of its card's table. */
function catalogRow(kind, entry) {
  const catalog = CATALOGS[kind];
  const actions = el('td', { class: 'actions' }, el('button', {
    class: 'link',
    'data-action': 'edit',
    text: entry.isSystem ? t('catalog.changeIcon', 'change the icon') : t('action.edit', 'edit'),
    onclick: () => editCatalogEntry(kind, entry),
  }));

  if (!entry.isSystem) {
    actions.append(deleteButton({
      label: `${catalog.kind()} "${catalog.title(entry.name)}"`,
      path: `${catalog.path}/${entry.id}`,
      message: catalog.deleted(),
      after: refreshAll,
      things: THINGS[catalog.things],
    }));
  }

  return el('tr', { 'data-record': String(entry.id) },
    el('td', { class: 'text' }, iconOf(entry.icon), catalog.title(entry.name)),
    ...catalog.cells(entry),
    entry.isSystem
      ? el('td', { class: 'text muted', text: t('catalog.shipped', 'ships with the application') })
      : el('td', { class: 'text', text: entry.description || '–' }),
    el('td', { text: validityWord(entry) }),
    actions,
  );
}

/**
 * Offers a value's icon alone in its form, for one that ships with the application,
 * or everything again. The other fields are turned off as well as put away: one that
 * is required would keep the form from being sent, unseen.
 */
function offerTheIconAlone(form, alone) {
  for (const field of form.elements) {
    if (!field.name || ['id', 'icon'].includes(field.name)) continue;

    field.disabled = alone;
    field.closest('label').hidden = alone;
  }

  $('[data-icon-alone]', form).hidden = !alone;
}

/** Opens a value in its card's form, to correct it. */
function editCatalogEntry(kind, entry) {
  const catalog = CATALOGS[kind];
  const form = $(`#form-${kind}`);

  form.elements.id.value = String(entry.id);
  form.elements.name.value = entry.name;
  form.elements.description.value = entry.description ?? '';
  form.elements.validity.value = validityOf(entry);
  form.elements.icon.write(entry.icon);
  catalog.fill(form, entry);
  if (entry.isSystem) offerTheIconAlone(form, true);

  // Drawn rather than declared with a key, because it carries the value's name;
  // see editRole for why the key has to come off.
  const heading = $(`#${kind}-form-title`);
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable(`${kind}FormTitle`, () => {
    heading.textContent = catalog.editing(catalog.title(entry.name));
  });

  swapTheLabel($(`#${kind}-submit`), 'action.save', 'Save');
  correctInAWindow(form, () => resetCatalogForm(kind), $(`#${kind}-cancel`));

  form.elements[entry.isSystem ? 'icon' : 'name'].focus();
}

/** Puts a card's form back to making a new value. */
function resetCatalogForm(kind) {
  const catalog = CATALOGS[kind];
  const form = $(`#form-${kind}`);

  form.reset();
  form.elements.id.value = '';
  offerTheIconAlone(form, false);
  catalog.reset(form);

  stopRedrawing(`${kind}FormTitle`);
  swapTheLabel($(`#${kind}-form-title`), ...catalog.create);
  swapTheLabel($(`#${kind}-submit`), 'action.create', 'Create');
  $(`#${kind}-cancel`).hidden = true;
  closeFormPopup(form);
}

/** Sends a card's form: a new value, or the correction of the one it holds. */
function saveCatalogEntry(kind, form) {
  const catalog = CATALOGS[kind];
  const id = form.elements.id.value;
  const body = JSON.stringify({
    ...(form.elements.name.disabled ? {} : {
      name: form.elements.name.value.trim(),
      description: form.elements.description.value.trim(),
      validity: form.elements.validity.value,
      ...catalog.sent(form),
    }),
    ...form.elements.icon.written(),
  });

  mutate(
    () => (id
      ? api(`${catalog.path}/${id}`, { method: 'PUT', body })
      : api(catalog.path, { method: 'POST', body })),
    id ? catalog.saved() : catalog.created(),
    async () => { resetCatalogForm(kind); await refreshAll(); },
  );
}

// ------------------------------------------------------------------ queues

/** The English for what an answer to a closed ticket does, which are the server's model.FollowUps. */
const FOLLOW_UP_TITLES = {
  reopen: 'opens it again',
  reject: 'is refused',
  'new-ticket': 'opens a new ticket',
};

/** The English for how far a role reaches into a queue, which are the server's model.AccessLevels. */
const ACCESS_TITLES = {
  read: 'reads its tickets',
  write: 'works in it',
};

/** What an answer to a closed ticket does, in the reader's language. */
function followUpName(followUp) {
  return t(`followup.${followUp}`, FOLLOW_UP_TITLES[followUp] ?? followUp);
}

/** The same for the queue's row, which says as well that the ticket it opens is locked for its owner. */
function followUpOf(queue) {
  return queue.followUp === 'reopen' && queue.followUpLock
    ? t('catalog.reopensLocked', 'opens it again, locked for its previous owner')
    : followUpName(queue.followUp);
}

/** How far a role reaches into a queue, in the reader's language. */
function accessName(level) {
  return t(`queueaccess.${level}`, ACCESS_TITLES[level] ?? level);
}

/**
 * accessLabel says how an account stands, a lock with its last day - and one the
 * directory switched off says so, because it comes back when the directory
 * switches it on, where one an administrator deactivated waits for them.
 */
function accessLabel(user) {
  if (user.access === 'deactivated' && user.deactivatedByDirectory) {
    return t('access.switchedOff', 'Switched off in the directory');
  }

  if (user.access === 'locked' && user.lockedUntil) {
    return fillIn(t('access.lockedUntil', 'Locked until {0}'), [fmtDate(user.lockedUntil)]);
  }

  return accessName(user.access);
}

/**
 * Asks whether an account may be used, in a window over its row: active,
 * deactivated until somebody activates it again, or locked to the end of a day,
 * after which it is active again by itself. Taking an account out of use keeps
 * its hours, which deleting it does not - the maintainer's choice on 2026-12-06.
 */
function openAccessForm(user) {
  const form = $('#form-access');
  if (!form) return;

  form.reset();
  form.dataset.user = String(user.id);
  $('#access-who').textContent = user.name;
  form.elements.access.value = user.access || 'active';
  setDateField(form.elements.until, user.lockedUntil || '');
  showAccessUntil(form);
  form.hidden = false;
  openFormPopup(form, closeAccessForm);
  form.elements.access.focus();
}

/** closeAccessForm puts the access form back where it stands, out of sight. */
function closeAccessForm() {
  const form = $('#form-access');
  if (!form) return;

  closeFormPopup(form);
  form.hidden = true;
}

/**
 * showAccessUntil shows the lock's last day only for a lock, and only then asks
 * for it: a hidden field that is still required cannot be submitted past, and
 * the form would silently do nothing.
 */
function showAccessUntil(form) {
  const locked = form.elements.access.value === 'locked';

  $('#access-until-field').hidden = !locked;
  form.elements.until.required = locked;
}

/** wireAccessForm saves the access chosen for an account, and closes the window. */
function wireAccessForm() {
  const form = $('#form-access');
  if (!form) return;

  form.elements.access.addEventListener('change', () => showAccessUntil(form));
  $('#access-cancel')?.addEventListener('click', closeAccessForm);

  form.addEventListener('submit', (e) => {
    e.preventDefault();

    const access = form.elements.access.value;
    const body = { access, until: access === 'locked' ? form.elements.until.value : null };

    mutate(
      () => api(`/users/${form.dataset.user}/access`, { method: 'PUT', body: JSON.stringify(body) }),
      t('access.saved', 'Access changed'),
      async () => { closeAccessForm(); await refreshAll(); });
  });
}

/**
 * An entry of a tree - a queue, or a category of the knowledge base - behind those above it,
 * from the top down.
 *
 * Stops at one it has passed, as the server's walk up the tree does, so a tree somebody
 * broke by hand in the database draws a name rather than hanging the page.
 */
function withThoseAbove(entry, byId) {
  const path = [];

  for (let at = entry; at && path.every(({ id }) => id !== at.id); at = byId.get(at.parentId)) path.unshift(at);

  return path;
}

/** An entry's place in its tree: the names above it before its own. */
function queuePath(entry, byId) {
  return withThoseAbove(entry, byId).map(({ name }) => name).join(' › ');
}

/** Queues as choices, by their place in the tree. */
function queueChoices(queues) {
  const byId = new Map(cache.ticketQueues.map((queue) => [queue.id, queue]));

  return queues
    .map((queue) => ({ value: String(queue.id), label: queuePath(queue, byId) }))
    .sort((a, b) => a.label.localeCompare(b.label));
}

/** Whether a queue sits under another - or is it - however many levels down. */
function sitsUnder(queue, ancestor, byId) {
  const passed = new Set();

  for (let at = queue; at && !passed.has(at.id); at = byId.get(at.parentId)) {
    if (at.id === ancestor.id) return true;
    passed.add(at.id);
  }

  return false;
}

/** The name of the role with this id, as the role list has it. */
function roleNameOf(roleId) {
  return (cache.roles ?? []).find((role) => role.id === roleId)?.name ?? `#${roleId}`;
}

/**
 * Fills the queue card from the queues the screen just read.
 *
 * Not over a queue somebody is part way through: refilling the parent list and
 * the access would put a half-chosen form back to what it was. Nor over one
 * opened for correcting, before anybody has typed: the refill is a new queue's,
 * so it put the level back to none and every role to no access, and the next
 * save wrote both.
 */
function loadQueueCard(queues) {
  cache.queues = queues;

  const byId = new Map(queues.map((queue) => [queue.id, queue]));
  const tbody = $('#table-queue tbody');

  if (tbody) {
    const rows = [...queues]
      .sort((a, b) => queuePath(a, byId).localeCompare(queuePath(b, byId)))
      .map((queue) => queueRow(queue, byId));

    fillTable(tbody, rows, 6, t('catalog.queuesEmpty', 'No teams.'));
  }

  const form = $('#form-queue');
  if (form && !beingEdited(form) && !form.elements.id.value) {
    fillFollowUps(form);
    fillParents(form, null);
    fillLevelChoices(form.elements.serviceLevelId, null, t('sla.none', 'none'));
    drawQueueAccess([]);
  }
}

/** One queue as a row of the queue card's table. */
function queueRow(queue, byId) {
  const access = (queue.access ?? [])
    .map((entry) => `${roleTitle(roleNameOf(entry.roleId))}: ${accessName(entry.level)}`)
    .join(', ');

  return el('tr', { 'data-record': String(queue.id) },
    el('td', { class: 'text' }, iconOf(queue.icon), queuePath(queue, byId)),
    el('td', { class: 'text', text: followUpOf(queue) }),
    el('td', {
      class: 'num',
      text: queue.unlockMinutes ? String(queue.unlockMinutes) : t('catalog.never', 'never'),
    }),
    el('td', { class: 'text', text: access || t('catalog.onlySetup', 'only whoever sets up teams') }),
    el('td', { text: validityWord(queue) }),
    el('td', { class: 'actions' },
      el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editQueue(queue) }),
      deleteButton({
        label: `${t('field.queue', 'Team')} "${queue.name}"`,
        path: `/queues/${queue.id}`,
        message: t('msg.queueDeleted', 'Team deleted'),
        after: refreshAll,
        things: THINGS.queues,
      })),
  );
}

/** The three things an answer to a closed ticket can do, as the form's choices. */
function fillFollowUps(form) {
  fillSelect(form.elements.followUp,
    Object.keys(FOLLOW_UP_TITLES).map((followUp) => ({ value: followUp, label: followUpName(followUp) })),
    { labelKey: 'label', valueKey: 'value' });
  showFollowUpLock(form);
}

/** Offers the lock for the previous owner only where an answer opens the ticket it would lock. */
function showFollowUpLock(form) {
  $('#queue-follow-up-lock').hidden = form.elements.followUp.value !== 'reopen';
}

/**
 * The queues a queue can sit under: every one but itself and those below it,
 * which the server refuses because the tree would loop.
 */
function fillParents(form, editing) {
  const byId = new Map(cache.queues.map((queue) => [queue.id, queue]));
  const choices = cache.queues
    .filter((queue) => !editing || !sitsUnder(queue, editing, byId))
    .map((queue) => ({ value: String(queue.id), label: queuePath(queue, byId) }))
    .sort((a, b) => a.label.localeCompare(b.label));

  fillSelect(form.elements.parentId, choices,
    { placeholder: t('catalog.topLevel', 'nothing - at the top'), labelKey: 'label', valueKey: 'value' });
}

/**
 * One choice per role of how far it reaches into the queue.
 *
 * Hidden without the roles, which only somebody who may read them has: the form
 * then sends no access at all, and the server leaves it as it is rather than
 * taking it away.
 */
function drawQueueAccess(access) {
  const fieldset = $('#queue-access');
  const list = $('#queue-access-list');
  if (!fieldset || !list) return;

  const roles = cache.roles ?? [];
  fieldset.hidden = roles.length === 0;

  list.replaceChildren(...roles.map((role) => {
    const select = el('select', { name: 'access', 'data-role': String(role.id) },
      el('option', { value: '', text: t('catalog.noAccess', 'no access') }),
      ...Object.keys(ACCESS_TITLES).map((level) => el('option', { value: level, text: accessName(level) })));

    select.value = access.find((entry) => entry.roleId === role.id)?.level ?? '';

    return el('label', {}, el('span', { text: roleTitle(role.name) }), select);
  }));
}

/** Opens a queue in the form, to correct it. */
function editQueue(queue) {
  const form = $('#form-queue');

  form.elements.id.value = String(queue.id);
  form.elements.name.value = queue.name;
  form.elements.description.value = queue.description ?? '';
  form.elements.unlockMinutes.value = String(queue.unlockMinutes);
  form.elements.validity.value = validityOf(queue);
  form.elements.icon.write(queue.icon);
  form.elements.portal.checked = queue.portal;
  fillQueueSenders(form, queue.systemAddressId);
  form.elements.signature.write(queue.signature, queue.signatureHtml);
  form.elements.autoReply.write(queue.autoReply, queue.autoReplyHtml);
  form.elements.followUpRejection.write(queue.followUpRejection, queue.followUpRejectionHtml);

  fillFollowUps(form);
  form.elements.followUp.value = queue.followUp;
  form.elements.followUpLock.checked = queue.followUpLock;
  showFollowUpLock(form);

  fillParents(form, queue);
  form.elements.parentId.value = queue.parentId ? String(queue.parentId) : '';
  fillLevelChoices(form.elements.serviceLevelId, queue.serviceLevelId, t('sla.none', 'none'));

  drawQueueAccess(queue.access ?? []);

  // Drawn rather than declared with a key, because it carries the queue's name;
  // see editRole for why the key has to come off.
  const heading = $('#queue-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('queueFormTitle', () => {
    heading.textContent = t('catalog.queueEdit', 'Edit the team {0}').replace('{0}', queue.name);
  });

  swapTheLabel($('#queue-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetQueueForm, $('#queue-cancel'));

  form.elements.name.focus();
}

/** Puts the queue form back to making a new queue. */
function resetQueueForm() {
  const form = $('#form-queue');

  form.reset();
  form.elements.id.value = '';

  fillFollowUps(form);
  fillParents(form, null);
  fillLevelChoices(form.elements.serviceLevelId, null, t('sla.none', 'none'));
  fillQueueSenders(form, null);
  drawQueueAccess([]);

  stopRedrawing('queueFormTitle');
  swapTheLabel($('#queue-form-title'), 'catalog.queueCreate', 'Add a team');
  swapTheLabel($('#queue-submit'), 'action.create', 'Create');
  $('#queue-cancel').hidden = true;
  closeFormPopup(form);
}

/** Sends the queue form: a new queue, or the correction of the one it holds. */
function saveQueue(form) {
  const id = form.elements.id.value;
  const parent = form.elements.parentId.value;
  const level = form.elements.serviceLevelId.value;
  const sender = form.elements.systemAddressId.value;

  const sent = {
    name: form.elements.name.value.trim(),
    description: form.elements.description.value.trim(),
    followUp: form.elements.followUp.value,
    followUpLock: form.elements.followUpLock.checked,
    unlockMinutes: Number(form.elements.unlockMinutes.value),
    validity: form.elements.validity.value,
    portal: form.elements.portal.checked,
    ...form.elements.icon.written(),
    ...form.elements.signature.written(),
    ...form.elements.autoReply.written(),
    ...form.elements.followUpRejection.written(),

    // Said out loud when there is none: a parent sent as nothing cannot be told
    // apart from one that was not sent, and a correction would keep the old one.
    ...(parent ? { parentId: Number(parent) } : { clearParent: true }),
    ...(level ? { serviceLevelId: Number(level) } : { clearServiceLevel: true }),
    ...(sender ? { systemAddressId: Number(sender) } : { clearSystemAddress: true }),
  };

  if (!$('#queue-access').hidden) {
    sent.access = $$('#queue-access-list select', form)
      .filter((select) => select.value)
      .map((select) => ({ roleId: Number(select.dataset.role), level: select.value }));
  }

  const body = JSON.stringify(sent);

  mutate(
    () => (id ? api(`/queues/${id}`, { method: 'PUT', body }) : api('/queues', { method: 'POST', body })),
    id ? t('msg.queueSaved', 'Team saved') : t('msg.queueCreated', 'Team created'),
    async () => { resetQueueForm(); await refreshAll(); },
  );
}

// ---------------------------------------------------------- public holidays

/** A date as its calendar day in the browser's own zone, YYYY-MM-DD. */
const ISO_DAY = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

/**
 * The calendar day it is right now, in the zone that applies to this user.
 *
 * Not `new Date().toISOString().slice(0, 10)`, which is the day in UTC: for
 * anyone east of Greenwich that is yesterday for part of every evening, and for
 * anyone west it is tomorrow for part of every morning - the kind of error nobody
 * notices until a month-end figure is short.
 *
 * Intl is used rather than date arithmetic because it is the only thing in the
 * platform that knows about daylight saving.
 */
function todayISO() {
  const timeZone = me.user?.effectiveTimezone;

  if (!timeZone) {
    // Before sign-in there is no zone to apply, so the browser's own is the
    // best guess available - and still better than UTC.
    return ISO_DAY(new Date());
  }

  try {
    // en-CA renders as YYYY-MM-DD, which is the format the API expects.
    return new Intl.DateTimeFormat('en-CA', {
      timeZone, year: 'numeric', month: '2-digit', day: '2-digit',
    }).format(new Date());
  } catch {
    // A zone the browser does not know must not break the screen entirely.
    return ISO_DAY(new Date());
  }
}

/**
 * What each country public holidays can be kept in is called, in words.
 *
 * Each written out rather than looked up as country.${code}: the translation
 * checks read literal keys, and a key built at run time is one they cannot see
 * go missing.
 */
function countryName(code) {
  const names = {
    AT: () => t('country.AT', 'Austria'),
    BE: () => t('country.BE', 'Belgium'),
    CZ: () => t('country.CZ', 'Czechia'),
    DE: () => t('country.DE', 'Germany'),
    DK: () => t('country.DK', 'Denmark'),
    FI: () => t('country.FI', 'Finland'),
    FR: () => t('country.FR', 'France'),
    GB: () => t('country.GB', 'United Kingdom'),
    IE: () => t('country.IE', 'Ireland'),
    IT: () => t('country.IT', 'Italy'),
    LU: () => t('country.LU', 'Luxembourg'),
    NL: () => t('country.NL', 'Netherlands'),
    NO: () => t('country.NO', 'Norway'),
    PL: () => t('country.PL', 'Poland'),
    PT: () => t('country.PT', 'Portugal'),
    SE: () => t('country.SE', 'Sweden'),
    US: () => t('country.US', 'United States'),
  };

  return names[code]?.() ?? code;
}

/**
 * What each region that keeps holidays of its own is called, by its place -
 * the country's code and its own, DE-BY - written out for the same reason.
 */
function regionName(place) {
  const names = {
    'DE-BW': () => t('region.DE-BW', 'Baden-Wuerttemberg'),
    'DE-BY': () => t('region.DE-BY', 'Bavaria'),
    'DE-BE': () => t('region.DE-BE', 'Berlin'),
    'DE-BB': () => t('region.DE-BB', 'Brandenburg'),
    'DE-HB': () => t('region.DE-HB', 'Bremen'),
    'DE-HH': () => t('region.DE-HH', 'Hamburg'),
    'DE-HE': () => t('region.DE-HE', 'Hesse'),
    'DE-MV': () => t('region.DE-MV', 'Mecklenburg-Western Pomerania'),
    'DE-NI': () => t('region.DE-NI', 'Lower Saxony'),
    'DE-NW': () => t('region.DE-NW', 'North Rhine-Westphalia'),
    'DE-RP': () => t('region.DE-RP', 'Rhineland-Palatinate'),
    'DE-SL': () => t('region.DE-SL', 'Saarland'),
    'DE-SN': () => t('region.DE-SN', 'Saxony'),
    'DE-ST': () => t('region.DE-ST', 'Saxony-Anhalt'),
    'DE-SH': () => t('region.DE-SH', 'Schleswig-Holstein'),
    'DE-TH': () => t('region.DE-TH', 'Thuringia'),
    'FR-6AE': () => t('region.FR-6AE', 'Alsace'),
    'FR-57': () => t('region.FR-57', 'Moselle'),
    'GB-ENG': () => t('region.GB-ENG', 'England'),
    'GB-WLS': () => t('region.GB-WLS', 'Wales'),
    'GB-SCT': () => t('region.GB-SCT', 'Scotland'),
    'GB-NIR': () => t('region.GB-NIR', 'Northern Ireland'),
    'IT-BZ': () => t('region.IT-BZ', 'South Tyrol'),
    'PT-20': () => t('region.PT-20', 'Azores'),
    'PT-30': () => t('region.PT-30', 'Madeira'),
  };

  return names[place]?.() ?? place;
}

/** The countries public holidays can be kept in and their regions, as last loaded. */
let holidayCountries = [];

/**
 * Fills the holiday card's two pickers from a choice: the countries after
 * whatever comes before them, and the regions of the one chosen.
 *
 * emptyCountry is what an empty choice shows: Germany, where nobody has chosen
 * yet, with no state - which keeps none until one is saved.
 */
function fillHolidayPickers(form, choice, emptyCountry, ...before) {
  const locale = activeLocale();
  const countries = holidayCountries.map((country) => country.code)
    .sort((a, b) => countryName(a).localeCompare(countryName(b), locale));

  form.elements.country.replaceChildren(...before,
    ...countries.map((code) => el('option', { value: code, text: countryName(code) })));

  const [country, region] = choice ? choice.split('-') : [emptyCountry];

  form.elements.country.value = country;
  fillRegions(form, region);
}

/**
 * Fills the region picker for the country chosen, under the word that country
 * uses for its parts, and puts it away for a country with none.
 *
 * Required where the regions divide the country - a German state, a British
 * nation - and starting on nothing there, so the form cannot be saved without
 * one. Where a few regions keep a day or two more than the rest, the rest of the
 * country comes first.
 */
function fillRegions(form, chosen) {
  const code = form.elements.country.value;
  const country = holidayCountries.find((one) => one.code === code);
  const regions = country?.regions ?? [];
  const select = form.elements.region;
  const field = select.closest('label');

  // Not required while it is away: a hidden control that is still required
  // cannot be submitted past, and the form silently does nothing.
  field.hidden = !regions.length;
  select.required = Boolean(regions.length && country.regionRequired);

  if (code === 'DE') swapTheLabel(field, 'holiday.region', 'State');
  else if (code === 'GB') swapTheLabel(field, 'holiday.nation', 'Nation');
  else swapTheLabel(field, 'holiday.area', 'Region');

  select.replaceChildren(
    country?.regionRequired
      ? el('option', { value: '', text: t('holiday.chooseRegion', 'Choose one') })
      : el('option', { value: '', text: t('holiday.elsewhere', 'Everywhere else') }),
    ...regions.map((region) => el('option', { value: region, text: regionName(`${code}-${region}`) })));

  select.value = regions.includes(chosen) ? chosen : '';
}

/** The choice the holiday card's pickers make: a place, or what stands in for one. */
function chosenPlace(form) {
  const country = form.elements.country.value;
  const region = form.elements.region.value;

  if (!holidayCountries.some((one) => one.code === country)) return country;

  return region ? `${country}-${region}` : country;
}

function wireHolidays() {
  const form = $('#form-holidays');
  if (!form) return;

  form.elements.country.addEventListener('change', (event) => fillRegions(event.target.form, ''));

  form.addEventListener('submit', (event) => {
    event.preventDefault();

    saveForm(form,
      () => api('/settings/holidays', { method: 'PUT', body: JSON.stringify({ place: chosenPlace(form) }) }),
      t('holiday.saved', 'Public holidays saved'),
      refreshAll);
  });
}

/** Draws what the account screen says about the account, from the account as it was last read. */
function fillSettingsForm() {
  if (!me.user) return;

  // Each of these guards itself against somebody part way through its form.
  fillMyTimezone();
  fillOutOfOffice();
  drawNotifyState();
  drawPushState();
}

// --------------------------------------------------------------- API tokens

async function loadTokens() {
  const tokens = (await api('/me/tokens'))?.items ?? [];

  // A value on the card whose token is no longer listed - revoked here or in
  // another tab - opens nothing, and the card went on saying "copy it now".
  const shown = $('#token-secret')?.dataset.token;
  if (shown && !tokens.some((token) => String(token.id) === shown)) forgetTheTokenValue();

  const rows = tokens.map((token) => el('tr', { class: token.expired ? 'empty' : '', 'data-record': String(token.id) },
    el('td', { class: 'text', text: token.name }),
    el('td', {}, el('code', { text: `${token.prefix}…` })),
    el('td', { text: fmtMoment(token.createdAt) }),
    el('td', { text: token.expiresAt ? fmtMoment(token.expiresAt) : t('token.never', 'unlimited') }),
    el('td', { text: token.lastUsedAt ? fmtMoment(token.lastUsedAt) : t('token.unused', 'never') }),
    el('td', { class: 'actions' }, deleteButton({
      // Called revoking rather than deleting, because that is what it means for
      // a token - but it is the same request, so it joins the batch too.
      text: t('token.revoke', 'revoke'),
      label: `${t('token.name', 'Label')} "${token.name}"`,
      path: `/me/tokens/${token.id}`,
      message: t('token.revoked', 'Token revoked'),
      things: THINGS.tokens,
      after: loadTokens,
    })),
  ));

  fillTable($('#table-tokens tbody'), rows, 6, t('token.empty', 'No tokens yet.'));
}

/**
 * Takes a token's value off the screen.
 *
 * It exists once, in the answer that created it, and the card says so where the
 * reader can see it: "Copy it now - this value is never shown again." What it did
 * not say is how long "now" lasted, and the answer was until the page was loaded
 * again: the value was written in one place and cleared in none, so it stayed
 * through every screen and through a sign-out.
 *
 * That is a bearer credential carrying the whole of this account's role, working
 * until somebody revokes it, left on the machine for whoever sits down next. The
 * enrolment panel two cards above is cleared on both of those, and by comparison
 * a second factor nobody finished is the smaller thing to leave behind.
 */
function forgetTheTokenValue() {
  const panel = $('#token-secret');
  if (!panel) return;

  panel.hidden = true;
  delete panel.dataset.token;
  $('#token-secret-value').textContent = '';
  $('#token-address-value').textContent = '';
  $('#token-address').hidden = true;

  // The code beside it carries the same value, in its picture rather than as
  // text, so it goes with it - from the screen and from the markup.
  const qr = $('#token-qr');
  qr.hidden = true;
  qr.removeAttribute('src');
  $('#token-qr-hint').hidden = true;
  stopRedrawing('tokenCode');
}

function wireTokens() {
  // How an assistant connects, from this page's own address: the server answers
  // the protocol under the API, and the token travels the way every API call
  // carries one. A placeholder rather than a token, because the card says it for
  // any of them, and a value is shown once, where it was made.
  const assistant = `${location.origin}${API}/mcp`;
  const header = 'Authorization: Bearer <token>';

  $('#token-assistant-address').textContent = assistant;
  $('#token-assistant-header').textContent = header;
  $('#token-assistant-command').textContent =
    `claude mcp add --transport http qubitdesk ${assistant} --header "${header}"`;

  $('#form-token').addEventListener('submit', (e) => {
    e.preventDefault();

    const raw = formData(e.target);
    const body = { name: raw.name, expiresInDays: Number(raw.expiresInDays ?? 0) };

    mutate(async () => {
      const created = await api('/me/tokens', { method: 'POST', body: JSON.stringify(body) });

      // The secret exists only in this response, so it is shown on the card
      // rather than in a toast that disappears - and taken off by
      // forgetTheTokenValue when the screen is left or the session ends, which
      // is what makes "until you navigate away" true rather than a description
      // of what was meant.
      $('#token-secret-value').textContent = created.secret;
      $('#token-secret').dataset.token = String(created.id);

      // The address the value is used at - read out of the code's own URI rather
      // than from this page, so that the text and the code cannot name two
      // different installations.
      const address = new URLSearchParams(created.connectUri?.split('?')[1]).get('url');
      $('#token-address-value').textContent = address ?? '';
      $('#token-address').hidden = !address;

      // And the same value with the installation's address, as a code an app
      // scans instead of having the two typed into it. Not every answer brings
      // one - a code that failed to render does not cost the token - and then
      // there is only the value.
      const qr = $('#token-qr');
      qr.hidden = !created.qr;
      redrawable('tokenCode', () => {
        qr.alt = created.qr ? t('token.qrAlt', 'QR code with the address of this installation and the new token') : '';
      });
      if (created.qr) qr.src = created.qr;
      $('#token-qr-hint').hidden = !created.qr;

      // Over the screen, the way out taking the focus: the value exists once, in
      // this answer, and the code beside it is held up to a telephone - a window
      // of its own rather than a block between the form and the list of tokens,
      // asked for by the maintainer on 2026-12-01. Done forgets both, as leaving
      // the screen and signing out always have.
      $('#token-secret').hidden = false;
      $('#token-secret-done').focus();
      e.target.reset();
      await loadTokens();
    }, null, null);
  });

  $('#token-secret-done').addEventListener('click', forgetTheTokenValue);
  pressBeside($('#token-secret'), forgetTheTokenValue);
  $('#token-secret').dataset.escape = '';

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !$('#token-secret').hidden) forgetTheTokenValue();
  });
}

// ------------------------------------------------------- sign-in provider

/**
 * Where a provider sends the browser back to: a page of this interface rather
 * than a route of the API, because it is the page that hands the code to the
 * server - with the session cookie and the round's own cookie that a request
 * from this page carries and an address followed from another site would not.
 */
const OPENID_CALLBACK = '/sign-in/openid';

/** What the sign-in form offers of a provider, as the server last said. */
let openIDOffer = { offered: false };

/** Asks whether a provider is offered, and labels the sign-in form's button. */
async function loadOpenIDOffer() {
  try {
    openIDOffer = (await api('/auth/openid')) ?? { offered: false };
  } catch {
    openIDOffer = { offered: false };
  }

  // The installation's, like its name on the same form: kept across a sign-out,
  // and written again in a language chosen there.
  redrawable('openid-offer', drawOpenIDOffer, { installation: true });
}

function drawOpenIDOffer() {
  const button = $('#login-openid');
  if (!button) return;

  button.hidden = !openIDOffer.offered;
  button.textContent = openIDOffer.label
    ? fillIn(t('openid.signIn', 'Sign in with {0}'), [openIDOffer.label])
    : t('openid.signInUnnamed', 'Sign in through your organisation');
}

/** Sends the browser to the provider, for a sign-in or for linking the account. */
async function goToTheProvider(path) {
  const { address } = await api(path, { method: 'POST' });

  window.location.assign(address);
}

/**
 * Finishes the round a provider sent the browser back from, before anything else
 * loads, and answers what the page should say once it has.
 *
 * The code and the state are taken off the address at once, so that a reload,
 * the history or a bookmark never holds them. A provider that sent the browser
 * back without a code - the person turned back there, or it refused them - is
 * reported in the same words as one whose code was refused here, because to the
 * person it is the same thing.
 */
async function finishTheProviderRound() {
  if (window.location.pathname !== OPENID_CALLBACK) return null;

  const back = new URLSearchParams(window.location.search);
  window.history.replaceState(null, '', '/');

  const code = back.get('code');
  const state = back.get('state');
  const notConfirmed = t('openid.notConfirmed', 'The sign-in provider did not confirm the sign-in.');

  if (!code || !state) return { problem: notConfirmed };

  try {
    const answer = await api('/auth/openid/finish', {
      method: 'POST', body: JSON.stringify({ state, code }),
    });

    return { linked: Boolean(answer?.linked) };
  } catch (err) {
    return { problem: err.message || notConfirmed };
  }
}

/**
 * Says what the round came to, once the page has loaded: a link on the screen it
 * was made from, and a problem in a notice over whatever screen is showing. A
 * problem on the sign-in form is said there instead, by init.
 */
function sayWhatTheProviderRoundCameTo(returned) {
  if (returned?.linked) {
    switchView('settings');
    openTheTabOf($('#openid-card'));
    toast(t('openid.linkedNow', 'Your account is linked. From now on you can sign in through your organisation.'), 'ok');
  } else if (returned?.problem) {
    toast(returned.problem, 'error');
  }
}

/**
 * Whether this account is linked to its identity at the provider.
 *
 * Not offered at all where no provider is configured. For the two accounts a
 * provider never signs in - the built-in administrator and an account the
 * directory holds - the card says why in place of its button, because a card that
 * is simply absent cannot be told from a feature that has been taken away.
 */
async function loadOpenIDLink() {
  const card = $('#openid-card');
  if (!card) return;

  // Asked again with everything else on a reload, for the reason the sign-in form
  // asks again: the provider can have been configured since the page opened.
  await loadOpenIDOffer();

  card.hidden = !openIDOffer.offered || !me.user;
  if (card.hidden) return;

  let barred = '';

  if (me.user.isSystem) {
    barred = t('openid.adminBarred',
      'The built-in administrator signs in with its password, so that this installation never depends on a provider to be let in.');
  } else if (me.user.isExternal) {
    barred = t('openid.directoryBarred',
      'Your account comes from the directory and signs in with its password there, so that the directory can end it.');
  }

  const link = barred ? null : await api('/me/openid');

  $('#openid-state').textContent = barred || (link?.linked
    ? fillIn(t('openid.linked', 'Linked since {0}.'), [fmtMoment(link.linkedAt)])
    : t('openid.notLinked', 'Not linked yet.'));

  const button = $('#openid-link');
  button.hidden = Boolean(barred) || Boolean(link?.linked);
  button.textContent = openIDOffer.label
    ? fillIn(t('openid.link', 'Link with {0}'), [openIDOffer.label])
    : t('openid.linkUnnamed', 'Link your organisation’s account');

  $('#openid-unlink').hidden = Boolean(barred) || !link?.linked;
}

/** Takes the provider card back to saying nothing about anybody's link. */
function forgetTheOpenIDLink() {
  const card = $('#openid-card');
  if (!card) return;

  card.hidden = true;
  $('#openid-state').textContent = '';
  $('#openid-link').hidden = true;
  $('#openid-unlink').hidden = true;
}

/** Fills the settings card from the provider as stored. */
async function loadOpenIDSettings() {
  const form = $('#form-openid');
  if (!form) return;

  const config = await api('/settings/openid');

  // What the provider has to be told, which is this installation as this browser
  // reached it - written whatever is being typed below, since nobody types it.
  $('#openid-redirect').value = config.redirectUri ?? '';

  keepSecret(form.elements.clientSecret, config.hasSecret, !beingEdited(form));

  if (beingEdited(form)) return;

  form.elements.enabled.checked = Boolean(config.enabled);
  form.elements.issuer.value = config.issuer ?? '';
  form.elements.clientId.value = config.clientId ?? '';
  form.elements.label.value = config.label ?? '';
  form.elements.version.value = config.version ?? '';
}

function openIDPayload() {
  const form = $('#form-openid');

  return {
    enabled: form.elements.enabled.checked,
    issuer: form.elements.issuer.value.trim(),
    clientId: form.elements.clientId.value.trim(),
    clientSecret: secretOf(form.elements.clientSecret),
    label: form.elements.label.value.trim(),
    version: form.elements.version.value,
  };
}

function wireOpenID() {
  $('#login-openid').addEventListener('click', () => {
    goToTheProvider('/auth/openid').catch((err) => showLogin(err.message));
  });

  $('#openid-link').addEventListener('click', () => {
    mutate(() => goToTheProvider('/me/openid'), null, null);
  });

  $('#openid-unlink').addEventListener('click', async () => {
    const unlink = await confirmDialog({
      title: t('openid.unlinkTitle', 'Unlink your account?'),
      text: t('openid.unlinkText', 'The provider will no longer sign you in. Your password keeps working.'),
      confirmLabel: t('openid.unlink', 'Unlink'),
    });
    if (!unlink) return;

    mutate(() => api('/me/openid', { method: 'DELETE' }),
      t('openid.unlinked', 'Unlinked from the sign-in provider'),
      loadOpenIDLink);
  });

  $('#form-openid').addEventListener('submit', (e) => {
    e.preventDefault();
    saveForm(e.target,
      () => putOpened($('#form-openid'), '/settings/openid', openIDPayload()),
      t('admin.saved', 'Settings saved'),
      async () => { await loadAdmin(); await loadOpenIDOffer(); });
  });

  $('#openid-test').addEventListener('click', () => {
    runConnectionTest($('#openid-test-result'), () => api('/settings/openid/test',
      { method: 'POST', body: JSON.stringify({ issuer: openIDPayload().issuer }) }));
  });
}

// ------------------------------------------------------------ administration

/**
 * Whether this account administers the installation: the built-in administrator,
 * or anybody whose role holds settings:manage.
 *
 * Mirrors Authorizer.RequireInstallationAdmin, and has to: this decides what is
 * offered and that decides what is answered. A screen offering what the server
 * refuses is worse than one that offers nothing.
 */
const administers = () => !me.authEnabled
  || (me.user?.isSystem ?? false)
  || can('settings:manage');

/**
 * Applies the instance branding.
 *
 * Fetched separately from /me because the sign-in screen must show the title
 * and logo before anyone has authenticated.
 */
async function loadBranding() {
  const branding = await api('/branding');

  lastBranding = branding;

  // The first answer of the page's life, which is the build this document was
  // written by. Every later one is about the process rather than about the tab.
  if (loadedVersion === null) loadedVersion = branding.version ?? '';

  // Drawn through the redraw registry, so switching language picks the texts
  // again. Everything on this screen that a language change reaches goes the same
  // way; a title and a banner written in two languages would otherwise stay in
  // whichever one the page happened to load in.
  redrawable('branding', () => drawBranding(branding), { installation: true });

  return branding;
}

/**
 * Writes the sign-in card's heading, which greets by the installation's name.
 *
 * A sentence with the name in it rather than a fixed word in the markup with the
 * name after it, so a language can put the name where its grammar wants it.
 */
function drawWelcome(title) {
  $('#login-welcome').textContent = fillIn(t('login.welcome', 'Welcome to {0}'), [title]);
}

/**
 * The name of every installation. What an administrator writes under Settings
 * is added to it after a bar and never takes its place; the server writes the
 * same rule in model.Named, and the two have to agree.
 */
const BRAND = 'QubitDesk';

/** What an installation is called with the addition written beside the brand. */
function named(addition) {
  const added = (addition ?? '').trim();

  // The brand written again adds nothing: it was the obvious answer while the
  // name could still be replaced, so it is stored where nobody meant to add.
  if (!added || added.toLowerCase() === BRAND.toLowerCase()) return BRAND;

  return `${BRAND} | ${added}`;
}

function drawBranding(branding) {
  const title = named(brandingIn(branding, 'title'));

  // The tab may add something of its own, because the room runs out there
  // first: a name that reads across the top of the screen is cut off after a
  // couple of dozen characters in a tab, and somebody has six of them open.
  // Where nothing separate was written, it adds what the header adds.
  const tabTitle = named(brandingIn(branding, 'tabTitle') || brandingIn(branding, 'title'));

  // Remembered on the device, so the next load has the instance's own name
  // before it is painted rather than a second later. theme.js reads this; see
  // the note there for why a reload otherwise flickers back to a name nobody
  // chose. The tab's name resolved rather than both fields, since the tab is the
  // only thing that reads it.
  try {
    localStorage.setItem('qubitdesk.branding', JSON.stringify({
      title: tabTitle,
    }));
  } catch {
    // Private browsing refuses storage outright, which costs only the flicker.
  }

  tabName = tabTitle;
  nameTheTab();
  // Into the span rather than the button: the button also holds the mark, and
  // writing text onto the button would take the mark out with it.
  $('#app-title-text').textContent = title;
  drawWelcome(title);

  // The one place an installation's logo is drawn: the left of the bar, once
  // somebody has signed in. The sign-in screen and the browser tab carry
  // QubitDesk's own mark whatever is uploaded - decided by the maintainer on
  // 2026-11-18 - and the button beside the title carries it as well.
  //
  // It is the installation's slot, so with no logo it does not fall back to our
  // mark - that would make an unbranded installation look branded by somebody
  // else - but to the chip with the G, which showBrandMark draws.
  //
  // At the size it draws, made when the logo was saved: the banner-sized copy,
  // which is the one the old sign-in card drew at the same 96 pixels. The
  // 440x80 one is the right file for a 40px slot and a blurred one here. The
  // original is the fallback for an installation whose logo predates the derived
  // sizes; it looks the same, it is only bigger.
  const logo = branding.logoBanner || branding.logo;
  const header = $('#brand-logo');

  if (header) {
    // Emptied as well as hidden: a hidden element holding a few hundred
    // kilobytes of data URI is still holding them.
    header.src = logo || '';
    header.hidden = !logo;
    header.alt = logo ? (branding.title || '') : '';
  }

  showBrandMark(Boolean(logo));

  // The announcement banner is separate from the "change your password" one.
  // Through the renderer, so a {year} in a copyright line stays right and a link
  // in a footer is a link. Drawn rather than assigned, because none of this is
  // HTML - see renderConfiguredText for why it must not be.
  renderConfiguredText($('#instance-banner'), brandingIn(branding, 'banner'));
  renderConfiguredText($('#footer-text'), brandingIn(branding, 'footerText'));
  renderConfiguredText($('#footer-legal'), brandingIn(branding, 'legalNotice'));

  const company = $('#footer-company');
  company.textContent = branding.companyName ?? '';
  company.hidden = !branding.companyName;
  if (branding.companyUrl) company.href = branding.companyUrl;
  else company.removeAttribute('href');

  // The build serving this page. Shown even when nothing else is configured,
  // which is why the footer is no longer hidden when the branding is empty:
  // "which version is actually running" is the first question of every support
  // conversation, and guessing it from a container tag is not an answer.
  const versionEl = $('#footer-version');
  if (versionEl) {
    // The version alone. The operating system stood beside it, as "v1.0
    // (windows)", until the maintainer asked on 2026-11-30 for it to go - from
    // the footer and from the branding answer it was read from.
    const version = branding.version || '';

    versionEl.textContent = version;
    versionEl.title = version
      ? t('footer.versionTitle', 'Running version of this installation')
      : '';
  }
}

/**
 * Says where the connection on a screen with nothing stored comes from.
 *
 * The connection can come from three places, and the screen only ever knew one
 * of them: the file the installer or this form writes. An installation
 * configured through the environment therefore saw an empty form under a line
 * saying "connected via postgres" - which reads as "not configured" and is not.
 * The loader fills it with the running connection now, as values; this is the
 * note that says they are the environment's.
 *
 * The reason that matters beyond looking wrong: the file wins over the
 * environment. Saving this form on such an installation, changed or not, stores
 * the connection as a setting that overrides the deployment's own at the next
 * start, and nothing said so.
 */
function showRunningConnection(form, ds) {
  const note = $('#datasource-source');
  const running = ds.running ?? {};

  if (ds.stored) {
    if (note) note.hidden = true;

    return;
  }

  // The type follows what is running even while the form counts as being
  // edited, which the other fields do not.
  //
  // It was once the one field left blank, on the reasoning that a select cannot
  // hold a placeholder; that produced a dropdown showing nothing above fields
  // describing a connection of a type the card would not name, and a reload
  // landed it on the first option, claiming SQLite on an installation running
  // PostgreSQL. So it names what is running, and the note says where that came
  // from - unless somebody has chosen one themselves.
  //
  // Asked of the control rather than of the form. "Somebody is filling this in"
  // is the right question for the text fields - they hold what was typed and
  // must not be taken away - and the wrong one for this select, because the
  // select decides which text fields exist at all. A form counted as being
  // edited for any reason, including a draft restored from an earlier visit,
  // left the type on whatever it happened to hold, and the card then described
  // a SQLite file directly under a line reading "currently connected via
  // postgres". Two answers to one question, on the one card whose job is to
  // give it.
  //
  // A person choosing a type is a different event from a script setting one:
  // isTrusted is false for anything dispatched from code, which is what restoring
  // a draft does. So this follows what is running until somebody actually picks
  // something, and then it is theirs.
  if (running.dialect && form.elements.dialect.dataset.chosen === undefined) {
    form.elements.dialect.value = running.dialect;
  }

  if (note) {
    note.textContent = t('admin.connectionFromEnvironment',
      'This connection comes from the environment, not from a saved setting. '
      + 'Saving this form, changed or not, stores it as a setting of its own, '
      + 'which takes precedence over the environment from the next start.');
    note.hidden = false;
  }
}

/**
 * What the password box holds while it stands for a password the server keeps.
 *
 * The card shows the connection in force, and a password box left empty beside
 * it read as "no password". The page never receives the password itself: it
 * would be one click on the eye away from whoever sits at the screen, and a way
 * for an administrator, who by design reads nobody's hours, to open all of them
 * in the database. So the box is filled with this instead, masked like any
 * password, and it is never sent - datasourcePayload turns it back into the
 * empty field the server reads as "keep the one in force", which it does for the
 * same server and user only. Naming another one empties the box, and naming the
 * same one again fills it back, so the box says what saving will do.
 */
const KEPT_PASSWORD = '\u2022'.repeat(8);

/**
 * keepSecret makes a box stand for a secret the server keeps, where stored says
 * there is one - the directory's bind password and the provider's client secret,
 * as the database card does for its password: the stand-in while nobody types
 * in it, empty for typing once clicked into, and the stand-in again when left
 * empty. The maintainer asked on 2026-12-03 for every field to show what was
 * saved, and an empty box beside a stored secret read as "none stored"; the
 * secret itself never reaches the page. reset puts a box somebody typed in back
 * to the stand-in, which is right once their secret has been saved and wrong
 * while they are still filling the card in.
 */
function keepSecret(box, stored, reset) {
  if (!box) return;

  if (stored) box.dataset.keptSecret = 'yes';
  else delete box.dataset.keptSecret;

  if (reset && document.activeElement !== box) box.value = '';

  showKeptSecret(box);
}

/** showKeptSecret fills an untouched box with the stand-in where a secret is kept, and shuts its eye. */
function showKeptSecret(box) {
  const typed = box.value !== '' && box.value !== KEPT_PASSWORD;
  const eye = box.closest('.password-field')?.querySelector('button');

  if (!typed && document.activeElement !== box) {
    box.value = box.dataset.keptSecret === 'yes' ? KEPT_PASSWORD : '';
  }

  // Nothing behind the dots to reveal.
  if (eye) eye.disabled = box.value === KEPT_PASSWORD;
}

/** secretOf is what a box standing for a kept secret sends: nothing for the stand-in, which keeps the one stored. */
function secretOf(box) {
  return box.value === KEPT_PASSWORD ? '' : box.value;
}

/** wireKeptSecrets empties a kept secret's box for typing when it is clicked into, and fills it again when left empty. */
function wireKeptSecrets() {
  for (const box of [$('#form-ldap')?.elements.bindPassword, $('#form-openid')?.elements.clientSecret]) {
    if (!box) continue;

    box.addEventListener('focus', () => {
      if (box.value !== KEPT_PASSWORD) return;

      box.value = '';
      showKeptSecret(box);
    });
    box.addEventListener('blur', () => showKeptSecret(box));
  }
}

/** The port a database type is reached on when none is given. */
function defaultPortOf(dialect) {
  if (dialect === 'postgres') return '5432';
  if (dialect === 'mysql') return '3306';

  return '';
}

/**
 * Who the connection on the card signs in as, read the way the server compares
 * it: an empty port is the type's default, a host is not case-sensitive, and the
 * database name is no part of it - a password belongs to a user on a server.
 */
function datasourceAccount(values) {
  const dialect = (values.dialect ?? '').toLowerCase();

  return JSON.stringify([dialect, (values.host ?? '').trim().toLowerCase(),
    (values.port ?? '').trim() || defaultPortOf(dialect), values.user ?? '']);
}

/**
 * Fills the password box for the connection the card was filled from, or
 * empties it when that connection has no password.
 */
function showKeptPassword(form, source, hasPassword) {
  const box = form.elements.password;

  if (hasPassword) box.dataset.keptFor = datasourceAccount(source);
  else delete box.dataset.keptFor;

  box.value = '';
  followKeptPassword(form);
}

/**
 * Keeps the password box in step with the account the card now names.
 *
 * While nobody has typed in it, it shows the kept password for the account it
 * belongs to and nothing for any other; the eye beside it is shut, because there
 * is nothing behind the dots to reveal. Once somebody types, the box is theirs.
 */
function followKeptPassword(form) {
  const box = form.elements.password;
  const typed = box.value !== '' && box.value !== KEPT_PASSWORD;
  const eye = box.closest('.password-field')?.querySelector('button');

  if (typed || box.dataset.keptFor === undefined) {
    delete box.dataset.kept;
    if (eye) eye.disabled = false;
  } else {
    const kept = box.dataset.keptFor === datasourceAccount(formData(form));

    if (kept) box.dataset.kept = 'yes';
    else delete box.dataset.kept;

    // Not over a box somebody has just clicked into, which is empty on purpose.
    if (document.activeElement !== box) box.value = kept ? KEPT_PASSWORD : '';
    if (eye) eye.disabled = kept;
  }

  box.placeholder = box.dataset.keptFor !== undefined && !box.dataset.kept && !typed
    ? t('admin.passwordForThisServer', 'the password for this server')
    : t('admin.keepStored', 'leave unchanged');
}

/**
 * The database card as a request: what saving and testing both send.
 *
 * One reader for both, because they had one each: the save put away the fields
 * the chosen type does not have, and the test sent them as they stood. And the
 * stand-in in the password box must never leave the page - an untouched box is
 * an empty password, which the server reads as the one in force.
 */
function datasourcePayload(form) {
  const body = formData(form);

  if (form.elements.password.dataset.kept === 'yes' || body.password === KEPT_PASSWORD) {
    delete body.password;
  }

  // A field that is not on screen for this dialect has nothing to say about the
  // connection, and sending what is left in it would store an SSL mode against
  // MySQL, or a host against a file on disk.
  if (!datasourceIsServer()) {
    for (const field of ['host', 'port', 'user', 'password']) body[field] = '';
  }

  if (body.dialect !== 'postgres') body.sslMode = '';

  return body;
}

/**
 * Whether the chosen database is one that lives on a server rather than a file.
 *
 * Nothing chosen is not a server. It read as one - anything that was not sqlite
 * counted - so a card with no type selected offered the host, the user and the
 * password of a server nobody had asked for, and filled the port in with 3306
 * because that is what a server that is not PostgreSQL uses. A real value in one
 * box, placeholders in the others and an empty dropdown above all of it, on a
 * screen whose whole job is to say what this installation is connected to.
 */
function datasourceIsServer() {
  const chosen = $('#form-datasource').elements.dialect.value;

  return chosen !== '' && chosen !== 'sqlite';
}

/**
 * Shows the database fields that apply to the chosen type, and hides the rest.
 *
 * The same four behaviours the installation assistant has had all along, which
 * this screen never got: SQLite offered a host, a port, a user, a password and an
 * SSL mode for a file on disk; MySQL offered PostgreSQL's SSL mode; the caption
 * above the name said "database" for a thing that is a file path; and the port was
 * never filled in, so it had to be looked up.
 *
 * Kept separate from the installer's copy rather than shared: that page ships as
 * one self-contained file precisely because it runs before these assets are
 * loaded, so there is nothing to share it with.
 */
function syncDatasourceFields() {
  const form = $('#form-datasource');
  const server = datasourceIsServer();

  $('#ds-server-fields').hidden = !server;
  $('#ds-ssl-label').hidden = form.elements.dialect.value !== 'postgres';

  // What the server refuses a database server's connection without, required
  // while it is on screen and only then: a field hidden while required stops
  // the form from being sent at all, and says nothing anybody can see.
  form.elements.host.required = server;
  form.elements.user.required = server;

  // The key travels with the words. This label says two different things
  // depending on the type, and only the text was being changed - so the element
  // went on declaring itself as one of them while showing the other, and a
  // language chosen afterwards put the declared one back.
  const nameLabel = $('#ds-name-label');

  if (server) {
    swapTheLabel(nameLabel, 'admin.dbName', 'Database / file name');
  } else {
    swapTheLabel(nameLabel, 'admin.dbFile',
      'Database file - created if it does not exist');
  }

  if (server && !form.elements.port.value) {
    form.elements.port.value = defaultPortOf(form.elements.dialect.value);
  }

  // The server type the fields were last shown for, whose port may be in the box.
  if (server) form.dataset.serverShown = form.elements.dialect.value;
}

async function loadAdmin() {
  // The tab itself is a data-perm, applied as soon as who is signed in is known -
  // which is not here. This only decides whether there is anything to load, and it
  // has to agree with the tab, or an account would see a screen full of failures.
  if (!can('settings:manage')) return;

  await loadMaintenance();
  await loadSwitch('#form-push', '/settings/push');

  const branding = await api('/branding');
  const form = $('#form-branding');

  // Not over an appearance somebody is part way through writing. This runs after
  // every save on this screen and after a language is chosen, and the draft
  // below is rebuilt from the server - so a reload used to take back not only
  // the boxes on screen but the translations typed into the other languages.
  //
  // Skipped as one block. Filling half of it would leave the boxes showing one
  // thing and the draft holding another, which is worse than either.
  if (!beingEdited(form)) {
    form.elements.brandingVersion.value = branding.brandingVersion ?? '';

    // The two that are the same in every language. A logo, an address and a link
    // do not translate - translating a link would be translating where it goes.
    for (const field of ['companyName', 'companyUrl']) {
      form.elements[field].value = branding[field] ?? '';
    }

  // And the ones that do, kept per language while this screen is open so
  // switching between them does not lose what has been typed.
    brandingDraft = {};

    for (const language of BRANDING_LANGUAGES) {
      const written = branding.translations?.[language] ?? {};

      brandingDraft[language] = {
        title: written.title ?? '',
        tabTitle: written.tabTitle ?? '',
        banner: written.banner ?? '',
        footerText: written.footerText ?? '',
        legalNotice: written.legalNotice ?? '',
      };
    }

  // What the installation answered before any of this existed stays the base,
  // and is what the form shows for the language it was presumably written in.
    brandingBase = {
      title: branding.title ?? '',
      tabTitle: branding.tabTitle ?? '',
      banner: branding.banner ?? '',
      footerText: branding.footerText ?? '',
      legalNotice: branding.legalNotice ?? '',
    };

    showBrandingLanguage($('#branding-language')?.value || activeLanguage());

    // What was chosen last time, so the previews show it and the chooser opens
    // on it rather than starting again.
    logoCrops = branding.crops ?? {};

    setLogoPreview(branding.logo ?? '');
  }

  await loadOperational();
  await loadUpdate();
  await loadBackups();

  const timezone = await api('/settings/timezone');
  const instanceSelect = $('#instance-timezone');

  // Not over a zone somebody has picked and not yet saved.
  if (!beingEdited($('#form-timezone'))) {
    fillTimezoneSelect(instanceSelect, timezone.timezone ?? 'UTC');
  }

  // The clock beside it either way: it follows whatever the picker shows, and
  // what time it is somewhere does not depend on anybody having saved.
  showTimeIn(instanceSelect, $('#instance-timezone-now'), 'UTC');

  const holidays = await api('/settings/holidays');
  holidayCountries = holidays?.countries ?? holidayCountries;

  if (!beingEdited($('#form-holidays'))) {
    fillHolidayPickers($('#form-holidays'), holidays.place, 'DE',
      el('option', { value: 'none', text: t('holiday.noRegion', 'No public holidays') }));
  }

  const ds = await api('/settings/datasource');
  const dsForm = $('#form-datasource');

  // This card has two halves, and only one of them belongs to whoever is at the
  // keyboard.
  //
  // The values are theirs. This is the card the loss was reported from:
  // choosing a language reloads every screen, so switching to German to read a
  // label put the stored connection back over the one being typed - and an
  // empty stored connection put back nothing at all, which looked like a form
  // nobody had filled in.
  //
  // What this installation is connected to is not theirs, and it was being
  // skipped along with them. One touch of this form and the card went on saying
  // "connected via postgres" above five empty boxes for as long as the tab
  // stayed open - no note saying where the connection came from, and no
  // placeholders saying what it was. A restored draft did it without anybody
  // touching anything, because restoring one marks the form as being filled in.
  //
  // Filled from the connection in force: the stored one, or - where nothing is
  // stored, which is every installation configured through the environment, a
  // compose deployment or a container run with DB_* set - the one this process
  // opened. Those were shown as placeholders once, on the reasoning that they
  // were not this form's to save; they read as examples rather than as what is
  // running, and the note beside them says what saving them does instead.
  const source = ds.stored ? ds : (ds.running ?? {});

  if (!beingEdited(dsForm)) {
    for (const field of ['dialect', 'name', 'host', 'port', 'user', 'sslMode']) {
      dsForm.elements[field].value = source[field] ?? '';
    }
    dsForm.elements.version.value = ds.version ?? '';
  }

  showRunningConnection(dsForm, ds);

  // After the values are in, or the port would be prefilled over a stored one.
  syncDatasourceFields();

  // And the password after the port, since the port is part of whose it is.
  if (!beingEdited(dsForm)) {
    showKeptPassword(dsForm, source, ds.stored ? ds.hasPassword : ds.runningHasPassword);
  } else {
    followKeptPassword(dsForm);
  }

  // What this process is connected to, whoever is typing what: it describes the
  // running application rather than the form.
  $('#datasource-active').textContent =
    `${t('admin.activeConnection', 'Currently connected via')}: ${ds.active}`;

  await loadTelemetry();
  await loadRestart();

  const ldap = await api('/settings/ldap');
  const ldapForm = $('#form-ldap');
  const ldapFields = [
    'host', 'baseDn', 'bindDn', 'userFilter',
    'nameAttribute', 'emailAttribute', 'idAttribute',
  ];
  // The options first, and outside the guard below.
  //
  // What goes into a picker is the installation's roles, which is server data
  // rather than anything somebody typed - so protecting a half-filled card from
  // being overwritten must not take the choices with it. It did, and a card that
  // had been touched came back offering nothing to choose. fillSelect keeps a
  // selection that is still among the options, so a role chosen and not yet
  // saved survives this.
  fillSelect(ldapForm.elements.defaultRole, directoryRoleChoices(),
    { labelKey: 'label', valueKey: 'name' });

  // Not over a directory somebody is part way through configuring. A bind DN
  // and a filter are long enough to be worth not losing to a reload nobody
  // asked for.
  if (!beingEdited(ldapForm)) {
    for (const field of ldapFields) {
      ldapForm.elements[field].value = ldap[field] ?? '';
    }

    ldapForm.elements.port.value = ldap.port || 389;

    for (const flag of ['enabled', 'startTls', 'useTls', 'skipVerify']) {
      ldapForm.elements[flag].checked = Boolean(ldap[flag]);
    }

    // Empty is a choice the picker carries: the roles a new account is given.
    ldapForm.elements.defaultRole.value = ldap.defaultRole ?? '';
    ldapForm.elements.version.value = ldap.version ?? '';
  }

  keepSecret(ldapForm.elements.bindPassword, ldap.hasPassword, !beingEdited(ldapForm));

  holdTheDirectoryToTheServersRules(ldapForm);

  // Whatever happened above, something is selected: a stored role that has gone
  // lands on the empty choice, the roles a new account is given - the safe one
  // rather than the nearest, which can as easily be a role that does more.
  const picker = ldapForm.elements.defaultRole;

  if (picker.selectedIndex < 0) picker.value = '';

  await loadOpenIDSettings();

  await loadSyncRuns();

  const schedule = $('#form-sync-schedule');
  if (schedule) {
    // Filled whether the card is on screen or not: the schedule travels with the
    // rest of the directory settings, so an empty field here would clear it the
    // next time somebody saved the connection.
    //
    // Not over one being typed, for the same reason as every other card here.
    // The configuration file's schedule where none is saved, as a value: it is
    // the one that runs, and an empty field said there was none. Saved unchanged
    // it stays the file's - see ldapPayload.
    if (!beingEdited(schedule)) {
      schedule.elements.syncSchedule.value = ldap.syncSchedule || ldap.fileSyncSchedule || '';
    }

    schedule.elements.syncSchedule.dataset.file = ldap.fileSyncSchedule ?? '';

    // What this process is actually scheduled to do, which is not the stored
    // value until the next start - and the restart card is what says so.
    if (ldap.syncSchedule) {
      $('#sync-schedule-active').textContent = `${t('sync.scheduleStored', 'Saved')}: ${ldap.syncSchedule}`;
    } else if (ldap.fileSyncSchedule) {
      $('#sync-schedule-active').textContent =
        `${t('sync.scheduleFromFile', 'From the configuration file')}: ${ldap.fileSyncSchedule}`;
    } else {
      $('#sync-schedule-active').textContent = t('sync.scheduleManual', 'Runs only when the button below is pressed.');
    }
  }

  // Last, so a log that cannot be read leaves every card above it filled.
  await loadChanges();
}

// ------------------------------------------------------- administration log

/**
 * The page of the log on screen, how many changes match altogether, and whether
 * the card's search or area narrowed them - which decides what an empty page
 * says.
 */
let adminChanges = { entries: [], total: 0, narrowed: false };

/**
 * The changes whose sentence on screen holds a search, in the reader's language,
 * as the actions the server keeps them under.
 *
 * Only the screen can work this out: the server keeps user.created and words
 * nothing, and the screen says "Konto Greta Grün angelegt". Searched by the server
 * alone, the words somebody reads in the log were the ones that found nothing -
 * a name in it was found, "Konto" and "angelegt" were not. Matched as the tables
 * search, without case or accents, and with the sentence's blanks for names left
 * out, since the names are the server's to find.
 */
function actionsSaying(search) {
  const words = folded(search);

  return Object.entries(CHANGE_SENTENCES)
    .filter(([, sentence]) => folded(sentence().replace(/\{\d+\}/g, ' ')).includes(words))
    .map(([action]) => action);
}

/**
 * Reads the page of the administration log its pager is on, narrowed by the
 * card's search and area.
 *
 * On the server rather than here: the log keeps ids and reads names when it is
 * shown, so the browser holds the names of one page of changes, and a search
 * of that page would miss every change made to somebody further back.
 *
 * Only the newest load's answer is kept, as every list a search fills keeps it:
 * see beginLoad.
 */
async function loadChanges() {
  const table = $('#table-changes');
  if (!can('settings:manage') || !table) return;

  // Read where the document reads them, so the two cannot come to disagree
  // about which changes the card is showing.
  const params = changeFilters();
  const narrowed = params.has('q') || params.has('area');
  const { offset, limit } = pageWindow(table);

  params.set('offset', String(offset));
  params.set('limit', String(limit));

  const newest = beginLoad(table);
  const page = await api(`/admin/changes?${params}`);
  if (!newest()) return;

  adminChanges = {
    entries: page?.entries ?? [],
    total: page?.totalCount ?? 0,
    narrowed,
  };

  redrawable('changes', drawChanges);
}

/**
 * Who made a change, as the log names them. Nobody's account made a change
 * numbered zero: that is the recover command, run on the server where no
 * request and so no account is involved.
 */
function changedBy(actor) {
  return actor.id === 0
    ? t('changes.byCommand', 'The command line on the server')
    : actor.name || `#${actor.id}`;
}

/**
 * The search, the area and the order the log's card is read in now, as the
 * server reads them - for the card and its document alike, so the document is
 * the reading on screen rather than the log's own order.
 */
function changeFilters() {
  const params = new URLSearchParams();
  const search = $('#filter-changes-q')?.value.trim() ?? '';
  const area = $('#filter-changes-area')?.value ?? '';

  if (search) {
    params.set('q', search);

    const actions = actionsSaying(search);
    if (actions.length) params.set('actions', actions.join(','));
  }

  if (area) params.set('area', area);

  // The log sorts by when alone, so only the direction travels.
  const sort = serverSort($('#table-changes'));
  if (sort) params.set('order', sort.order);

  return params;
}

function drawChanges() {
  const rows = adminChanges.entries.map((entry) => el('tr', {},
    el('td', { text: fmtMoment(entry.at) }),
    el('td', { text: changedBy(entry.actor) }),
    el('td', { text: describeChange(entry) }),
  ));

  fillTable($('#table-changes tbody'), rows, 3, adminChanges.narrowed
    ? t('changes.none', 'No change matches this search.')
    : t('changes.empty', 'Nothing has been changed yet.'));
  pagedOnServer($('#table-changes'), adminChanges.total);
}

/**
 * The sentence for each change the administration log records, one for every
 * code in its table - test/adminlog_test.go holds the two together, so a change
 * recorded is never shown as its code.
 */
const CHANGE_SENTENCES = {
  'user.created': () => t('change.userCreated', 'Created the account {0}'),
  'user.updated': () => t('change.userUpdated', 'Corrected the account {0}'),
  'user.deleted': () => t('change.userDeleted', 'Deleted the account {0}'),
  'user.role': () => t('change.userRole', 'Gave {0} the role {1}'),
  'user.password': () => t('change.userPassword', 'Set a new password for {0}'),
  'user.secondFactor': () => t('change.userSecondFactor', 'Removed the second factor of {0}'),
  'user.access': () => t('change.userAccess', 'Set the access of {0} to {1}'),
  'user.outOfOffice': () => t('change.userOutOfOffice', 'Said when {0} is away'),
  'user.outOfOfficeCleared': () => t('change.userOutOfOfficeCleared', 'Took back the absence of {0}'),
  'user.recovered': () => t('change.userRecovered', 'Recovered {0}: a new password, no second factor'),
  'users.imported': () => t('change.usersImported', 'Imported accounts from a spreadsheet'),
  'contact.portalGiven': () => t('change.contactPortalGiven', 'Gave {0} access to the customer portal'),
  'contact.portalTaken': () => t('change.contactPortalTaken', 'Took the customer portal away from {0}'),
  'role.created': () => t('change.roleCreated', 'Created the role {0}'),
  'role.updated': () => t('change.roleUpdated', 'Changed the role {0}'),
  'role.deleted': () => t('change.roleDeleted', 'Deleted the role {0}'),
  'role.dashboardOffered': () => t('change.roleDashboardOffered', 'Offered a dashboard to the role {0}'),
  'role.dashboardCleared': () => t('change.roleDashboardCleared', 'Took the dashboard of the role {0} away'),
  'roles.imported': () => t('change.rolesImported', 'Imported roles from a spreadsheet'),
  'catalog.created': () => t('change.catalogCreated', 'Added {0} to the general catalog'),
  'catalog.updated': () => t('change.catalogUpdated', 'Changed {0} in the general catalog'),
  'classDefinition.created': () => t('change.classDefinitionCreated', 'Wrote a new definition of the class {0}'),
  'queue.created': () => t('change.queueCreated', 'Created the team {0}'),
  'queue.updated': () => t('change.queueUpdated', 'Changed the team {0}'),
  'queue.deleted': () => t('change.queueDeleted', 'Deleted the team {0}'),
  'state.created': () => t('change.stateCreated', 'Created the ticket state {0}'),
  'state.updated': () => t('change.stateUpdated', 'Changed the ticket state {0}'),
  'state.deleted': () => t('change.stateDeleted', 'Deleted the ticket state {0}'),
  'priority.created': () => t('change.priorityCreated', 'Created the priority {0}'),
  'priority.updated': () => t('change.priorityUpdated', 'Changed the priority {0}'),
  'priority.deleted': () => t('change.priorityDeleted', 'Deleted the priority {0}'),
  'type.created': () => t('change.typeCreated', 'Created the ticket type {0}'),
  'type.updated': () => t('change.typeUpdated', 'Changed the ticket type {0}'),
  'type.deleted': () => t('change.typeDeleted', 'Deleted the ticket type {0}'),
  'settings.maintenance': () => t('change.maintenance', 'Switched maintenance mode {1}'),
  'settings.branding': () => t('change.branding', 'Changed the appearance'),
  'settings.ldap': () => t('change.ldap', 'Changed the LDAP connection'),
  'settings.openid': () => t('change.openid', 'Changed the sign-in provider'),
  'directory.synchronised': () => t('change.synchronised', 'Ran the directory synchronisation'),
  'settings.operational': () => t('change.operational', 'Changed operation and limits'),
  'settings.timezone': () => t('change.timezone', 'Changed the timezone'),
  'settings.holidays': () => t('change.holidays', 'Changed the public holidays'),
  'settings.datasource': () => t('change.datasource', 'Changed the database connection'),
  'settings.telemetry': () => t('change.telemetry', 'Changed logging, metrics and tracing'),
  'settings.push': () => t('change.push', 'Switched push notifications {1}'),
  'installation.restart': () => t('change.restart', 'Asked for a restart'),
  'installation.update': () => t('change.update', 'Started an update'),
  'installation.setup': () => t('change.setup', 'Completed the setup'),
  'installation.backup': () => t('change.backup', 'Made a backup'),
  'installation.backupDownloaded': () => t('change.backupDownloaded', 'Downloaded a backup'),
  'installation.backupDeleted': () => t('change.backupDeleted', 'Deleted a backup'),
  'settings.backup': () => t('change.backupPlan', 'Changed when backups are made'),
  'calendar.created': () => t('change.calendarCreated', 'Created the calendar {0}'),
  'calendar.updated': () => t('change.calendarUpdated', 'Changed the calendar {0}'),
  'calendar.deleted': () => t('change.calendarDeleted', 'Deleted the calendar {0}'),
  'serviceLevel.created': () => t('change.serviceLevelCreated', 'Created the SLA {0}'),
  'serviceLevel.updated': () => t('change.serviceLevelUpdated', 'Changed the SLA {0}'),
  'serviceLevel.deleted': () => t('change.serviceLevelDeleted', 'Deleted the SLA {0}'),
  'unlockStateTypes.changed': () => t('change.unlockStateTypesChanged', 'Changed where a lock runs out'),
  'macro.created': () => t('change.macroCreated', 'Created the macro {0}'),
  'macro.updated': () => t('change.macroUpdated', 'Changed the macro {0}'),
  'macro.deleted': () => t('change.macroDeleted', 'Deleted the macro {0}'),
  'execPlan.created': () => t('change.execPlanCreated', 'Created the execution plan {0}'),
  'execPlan.updated': () => t('change.execPlanUpdated', 'Changed the execution plan {0}'),
  'execPlan.deleted': () => t('change.execPlanDeleted', 'Deleted the execution plan {0}'),
  'job.created': () => t('change.jobCreated', 'Created the job {0}'),
  'job.updated': () => t('change.jobUpdated', 'Changed the job {0}'),
  'job.deleted': () => t('change.jobDeleted', 'Deleted the job {0}'),
  'job.run': () => t('change.jobRun', 'Ran the job {0}'),
  'template.created': () => t('change.templateCreated', 'Created the text module {0}'),
  'template.updated': () => t('change.templateUpdated', 'Changed the text module {0}'),
  'template.deleted': () => t('change.templateDeleted', 'Deleted the text module {0}'),
  'field.created': () => t('change.fieldCreated', 'Added the field {0}'),
  'field.updated': () => t('change.fieldUpdated', 'Changed the field {0}'),
  'field.deleted': () => t('change.fieldDeleted', 'Deleted the field {0}'),
  'systemAddress.created': () => t('change.systemAddressCreated', 'Created the system address {0}'),
  'systemAddress.updated': () => t('change.systemAddressUpdated', 'Changed the system address {0}'),
  'systemAddress.deleted': () => t('change.systemAddressDeleted', 'Deleted the system address {0}'),
  'mailbox.created': () => t('change.mailboxCreated', 'Set up the mailbox {0}'),
  'mailbox.updated': () => t('change.mailboxUpdated', 'Changed the mailbox {0}'),
  'mailbox.deleted': () => t('change.mailboxDeleted', 'Deleted the mailbox {0}'),
  'mailFilter.created': () => t('change.mailFilterCreated', 'Created the mail filter {0}'),
  'mailFilter.updated': () => t('change.mailFilterUpdated', 'Changed the mail filter {0}'),
  'mailFilter.deleted': () => t('change.mailFilterDeleted', 'Deleted the mail filter {0}'),
  'mailOAuth.created': () => t('change.mailOAuthCreated', 'Created the sign-in profile {0}'),
  'mailOAuth.updated': () => t('change.mailOAuthUpdated', 'Changed the sign-in profile {0}'),
  'mailOAuth.deleted': () => t('change.mailOAuthDeleted', 'Deleted the sign-in profile {0}'),
  'mailOAuth.authorized': () => t('change.mailOAuthAuthorized', 'Signed in at the provider through {0}'),
  'mailServer.saved': () => t('change.mailServerSaved', 'Set up the outgoing mail'),
  'notification.created': () => t('change.notificationCreated', 'Created the notification {0}'),
  'notification.usualSetUp': () => t('change.notificationsUsual', 'Set up the usual notifications'),
  'notification.updated': () => t('change.notificationUpdated', 'Changed the notification {0}'),
  'notification.deleted': () => t('change.notificationDeleted', 'Deleted the notification {0}'),
  'sysconfig.set': () => t('change.sysconfigSet', 'Changed the option {1}'),
  'sysconfig.reset': () => t('change.sysconfigReset', 'Put the option {1} back to its default'),
};

/** One change as a sentence: what was done, to whom, and the value it kept. */
function describeChange(entry) {
  // A class is named by its identifier, which the screen writes in the
  // reader's words wherever else it shows one.
  const named = entry.action.startsWith('classDefinition.') ? catalogValueTitle : (name) => name;
  const target = entry.target
    ? ((entry.target.name && named(entry.target.name)) || entry.detail || `#${entry.target.id}`)
    : '';
  const detail = {
    'user.role': () => roleTitle(entry.detail),
    'user.access': () => accessName(entry.detail),
    'settings.maintenance': () => (entry.detail === 'true'
      ? t('change.on', 'on') : t('change.off', 'off')),
    'settings.push': () => (entry.detail === 'true'
      ? t('change.on', 'on') : t('change.off', 'off')),
  }[entry.action]?.() ?? entry.detail;

  const sentence = CHANGE_SENTENCES[entry.action];

  return sentence ? fillIn(sentence(), [target, detail]) : entry.action;
}

/**
 * The latest runs that removed or added an account, and nothing about whom.
 *
 * What lasts of a run that deleted people: the log names them for as long as the
 * log lasts, and this says that it happened - when, started how, and how much
 * went with them. Only for an account that may run one, as the server asks.
 */
async function loadSyncRuns() {
  const tbody = $('#table-sync-runs tbody');
  if (!tbody) return;

  const runs = await api('/settings/ldap/sync/runs');

  const rows = (runs.items ?? []).map((run) => el('tr', {},
    el('td', { text: fmtMoment(run.ranAt) }),
    el('td', {
      text: run.confirmed
        ? t('sync.byPerson', 'Confirmed against a preview')
        : t('sync.unattended', 'Schedule or script'),
    }),
    el('td', { class: 'num', text: String(run.deleted) }),
    el('td', { class: 'num', text: String(run.ticketsReleased) }),
    el('td', { class: 'num', text: String(run.created) }),
  ));

  fillTable(tbody, rows, 5, t('sync.noRuns', 'No run has removed or added an account yet.'));
}

/** The logo travels as a data URI, so it needs no upload endpoint. */
let pendingLogo = '';

/**
 * Shows the chosen image at the size the bar will give it, before saving.
 *
 * The left of the bar is the one place the logo is drawn - the sign-in screen
 * and the browser tab carry QubitDesk's own mark - and it draws the banner-sized
 * copy, so the preview shows the part chosen for the banner.
 */
function setLogoPreview(dataURI) {
  pendingLogo = dataURI;

  // Drawn here rather than by the server, because nothing has been saved yet -
  // the logo may not even have left the machine.
  const preview = $('#logo-preview');
  if (preview) preview.src = dataURI ? cropPreview(dataURI, logoCrops.banner, preview) : '';

  const uses = $('#logo-preview-uses');
  if (uses) uses.hidden = !dataURI;

  const hint = $('#logo-crop-hint');
  if (hint) hint.hidden = !dataURI;
}

/**
 * The chosen part of a logo, for a preview.
 *
 * The whole image where nothing has been chosen, which is the usual case and
 * costs nothing. Where something has, the part is cut out with a canvas - the one
 * piece of image work that happens in the browser, because the alternative is a
 * round trip per preview for a picture that has not been saved yet.
 */
function cropPreview(dataURI, crop, into) {
  // Both sides, not just the width: a selection may keep the full width of a
  // logo and half its height, and asking only about the width would answer that
  // with the whole image.
  if (!crop || (crop.w >= 1 && crop.h >= 1)) return dataURI;

  const source = new Image();

  source.onload = () => {
    const canvas = document.createElement('canvas');

    canvas.width = Math.max(1, Math.round(source.naturalWidth * crop.w));
    canvas.height = Math.max(1, Math.round(source.naturalHeight * crop.h));

    canvas.getContext('2d').drawImage(
      source,
      source.naturalWidth * crop.x, source.naturalHeight * crop.y,
      canvas.width, canvas.height,
      0, 0, canvas.width, canvas.height,
    );

    into.src = canvas.toDataURL('image/png');
  };

  source.src = dataURI;

  // Until it has loaded, the whole image: a preview that is briefly too generous
  // is better than one that is briefly empty.
  return dataURI;
}

function wireAdmin() {
  // The log's pages, and its search and area: an area at once, the search once
  // the typing pauses, Enter without waiting - each from the first page, because
  // a page of the old answer is not a page of the new one.
  SERVER_PAGE_LOADERS['table-changes'] = () => mutate(loadChanges, null, null);

  const changeFilters = $('#form-changes-filters');
  const searchChanges = () => {
    firstPage($('#table-changes'));
    mutate(loadChanges, null, null);
  };

  let changeSearchPause = null;

  changeFilters.addEventListener('change', (event) => {
    if (event.target.id !== 'filter-changes-q') searchChanges();
  });

  $('#filter-changes-q').addEventListener('input', () => {
    clearTimeout(changeSearchPause);
    changeSearchPause = setTimeout(searchChanges, 300);
  });

  changeFilters.addEventListener('submit', (event) => {
    event.preventDefault();
    clearTimeout(changeSearchPause);
    searchChanges();
  });

  $('#logo-file').addEventListener('change', (e) => {
    const file = e.target.files?.[0];
    if (!file) return;

    // The accept list on the input is a filter in the file dialog and nothing
    // more - a file can still be dragged in, or chosen after switching the
    // dialog to "all files". So the type is checked here as well, before
    // anything is read.
    if (!['image/png', 'image/jpeg'].includes(file.type)) {
      toast(t('err.logoNotRaster', 'The logo must be a PNG or a JPEG.'), 'error');
      e.target.value = '';

      return;
    }

    // 256 KB matches the server-side limit; checking here gives a better
    // message than a rejected request would.
    if (file.size > 256 * 1024) {
      toast(t('admin.logoTooBig', 'The logo must be smaller than 256 KB.'), 'error');
      e.target.value = '';

      return;
    }

    const reader = new FileReader();

    reader.onload = () => {
      // A different logo means the parts chosen from the old one are about a
      // picture that is gone. Keeping them would crop the new logo by
      // coordinates somebody chose against another image.
      logoCrops = {};
      setLogoPreview(String(reader.result));
    };

    reader.readAsDataURL(file);
  });

  $('#logo-clear').addEventListener('click', () => {
    setLogoPreview('');
    $('#logo-file').value = '';
  });

  $('#form-branding').addEventListener('submit', (e) => {
    e.preventDefault();
    rememberBrandingDraft();

    // The base stays what is in the form for the language it was written in, so
    // an installation that never opens the switcher goes on working exactly as
    // it did - and a reader whose language has nothing written still gets
    // something rather than a blank header.
    const base = brandingDraft[BRANDING_LANGUAGES[0]] ?? brandingDraft[brandingLanguage] ?? {};

    const body = {
      ...formData(e.target),
      ...base,
      logo: pendingLogo,
      translations: brandingDraft,
      crops: logoCrops,
    };

    // No reload after it, though there was one for as long as the logo was the
    // tab's icon: every engine takes that from the document it was given, so a
    // changed logo meant a new document. The tab keeps QubitDesk's mark now, and
    // the one place the logo is drawn is redrawn by loadBranding like everything
    // else on the page.
    saveForm(e.target, async () => {
      const saved = await putOpened(e.target, '/settings/branding', body, 'brandingVersion');

      // The copy the language chooser fills its boxes from, brought up to date
      // from what was just sent rather than from the load that follows: between
      // the two there is a window somebody can click in, and clicking in it
      // filled the boxes with the name from before the save - a wrong value
      // written by a screen that looked like it was showing the right one. What
      // was sent is what the server now holds, so there is nothing to wait for.
      brandingBase = { ...brandingBase, ...base };

      return saved;
    },
      t('admin.saved', 'Settings saved'),
      async () => {
        await loadBranding();
        await loadAdmin();
      });
  });

  $('#form-datasource').elements.dialect.addEventListener('change', (e) => {
    // A person picking a type takes it over from here; see
    // showRunningConnection, which follows the running connection until then.
    //
    // isTrusted is what tells the two apart: restoring a draft sets the value
    // and dispatches a change so the fields that depend on it are redrawn, and
    // that is the script speaking rather than somebody choosing.
    if (e.isTrusted) e.target.dataset.chosen = 'yes';

    // A port left at the default of the server type chosen before is that type's:
    // it gives way to this one's, where a port somebody typed is kept. Only for a
    // person choosing; a restored draft brings back the port it had.
    const { form } = e.target;

    if (e.isTrusted && form.elements.port.value === defaultPortOf(form.dataset.serverShown)) {
      form.elements.port.value = '';
    }

    syncDatasourceFields();
  });

  // The password box follows the account the card names; see followKeptPassword.
  const dsForm = $('#form-datasource');

  for (const name of ['host', 'port', 'user', 'password']) {
    dsForm.elements[name].addEventListener('input', () => followKeptPassword(dsForm));
  }

  dsForm.elements.dialect.addEventListener('change', () => followKeptPassword(dsForm));

  // Clicked into, it is empty for typing; left untouched, it is the kept one again.
  dsForm.elements.password.addEventListener('focus', (e) => {
    if (e.target.dataset.kept === 'yes') e.target.value = '';
  });
  dsForm.elements.password.addEventListener('blur', () => followKeptPassword(dsForm));

  $('#form-datasource').addEventListener('submit', (e) => {
    e.preventDefault();
    const body = datasourcePayload(e.target);

    saveForm(e.target,
      () => saveDatasourceAskingAboutEmpty(e.target, body),
      null,
      // loadAdmin ends with loadRestart, so the card follows - and announceSave
      // reads what that just worked out, rather than promising a restart on
      // every press of a form somebody only opened to look at.
      async (saved) => {
        await loadAdmin();
        announceSave();

        if (saved?.contents === 'older') {
          toast(t('admin.dsOlderSaved',
            'The database holds an earlier version of QubitDesk; the next start brings it up to this one.'), 'info');
        }
      });
  });

  $('#form-ldap').elements.enabled.addEventListener('change',
    () => holdTheDirectoryToTheServersRules($('#form-ldap')));

  $('#form-ldap').addEventListener('submit', (e) => {
    e.preventDefault();
    saveForm(e.target,
      () => putOpened($('#form-ldap'), '/settings/ldap', ldapPayload()),
      t('admin.saved', 'Settings saved'),
      loadAdmin);
  });

  $('#form-sync-schedule').addEventListener('submit', (e) => {
    e.preventDefault();
    saveForm(e.target,
      () => putOpened($('#form-ldap'), '/settings/ldap', ldapPayload()),
      null,
      // The restart card too: the schedule is the one directory setting that
      // waits, because a scheduler is built while the application starts - and
      // only when it actually changed, which is what announceSave asks.
      async () => { await loadAdmin(); announceSave(); });
  });

  $('#datasource-test').addEventListener('click', () => {
    runConnectionTest($('#datasource-test-result'), () => api('/settings/datasource/test',
      { method: 'POST', body: JSON.stringify(datasourcePayload($('#form-datasource'))) }));
  });

  $('#ldap-test').addEventListener('click', () => {
    runConnectionTest($('#ldap-test-result'), () => api('/settings/ldap/test',
      { method: 'POST', body: JSON.stringify(ldapPayload()) }));
  });
}

/**
 * Saves the database card, and asks first where the database is empty or the
 * SQLite file is not there yet: the next start sets up a new, empty installation
 * there, and the maintainer chose on 2026-12-03 for that to be confirmed rather
 * than only said. A missing file is named, because a mistyped name looks exactly
 * like one to be made. Declined, nothing is saved and nothing more is said.
 */
async function saveDatasourceAskingAboutEmpty(form, body) {
  try {
    return await putOpened(form, '/settings/datasource', body);
  } catch (err) {
    const code = err.refusal?.code;
    if (code !== 'datasourceEmpty' && code !== 'datasourceFileMissing') throw err;

    const why = code === 'datasourceFileMissing'
      ? fillIn(t('admin.dsMissingText', 'The file {0} does not exist yet. The next start creates it and sets up a new, empty installation in it: without the accounts, tickets and customers of this one, and with the built-in administrator on its initial password.'),
        [`${String(body.name ?? '').replace(/\.db$/, '')}.db`])
      : t('admin.dsEmptyText', 'The database is empty. The next start sets up a new, empty installation in it: without the accounts, tickets and customers of this one, and with the built-in administrator on its initial password.');

    const yes = await confirmDialog({
      title: t('admin.dsEmptyTitle', 'Set up a new installation?'),
      // The reassurance is part of the question rather than its detail, which the
      // dialog draws in the colour of a failure.
      text: `${why} ${t('admin.dsEmptyKept', 'Nothing is deleted: the data of this installation stays in the database it uses now.')}`,
      confirmLabel: t('admin.dsEmptyConfirm', 'Save anyway'),
    });

    if (!yes) throw Object.assign(new Error('an empty database not saved'), { declined: true });

    // Without the version, which the first send was asked about already: sent
    // again, a save the reader chose to make over somebody else's would be
    // refused for it a second time.
    const { version: _, ...asked } = body;

    return putOpened(form, '/settings/datasource', { ...asked, confirmEmpty: true });
  }
}

/** What Test connection says it found in a database, by the server's word for it. */
const DATABASE_FOUND = {
  current: () => t('admin.dsFoundCurrent', 'It holds an installation of this version.'),
  older: () => t('admin.dsFoundOlder', 'It holds an earlier version of QubitDesk, which the next start brings up to this one.'),
  empty: () => t('admin.dsFoundEmpty', 'It is empty: saved, it becomes a new installation at the next start.'),
  missing: () => t('admin.dsFoundMissing', 'The file does not exist yet: saved, it is created as a new installation at the next start.'),
};

/**
 * Tries a connection and reports the outcome under the card that asked for it.
 *
 * The waiting line has to be taken back by whichever way the attempt ends. It used
 * to be written before the request and overwritten only where the request came
 * back, and mutate() turns a refusal into a toast - so a database or directory that
 * would not answer left "Testing the connection …" standing underneath for as long
 * as the screen stayed open, beside an error that had already been read and
 * dismissed.
 *
 * A failure now says why in the same place a success does, because that is where
 * somebody who just pressed the button is looking.
 *
 * Drawn again on a change of language, as the directory preview is: the verdict
 * stays under its card for as long as the page does, and written once it went on
 * speaking the language of the moment it was asked in.
 */
async function runConnectionTest(result, attempt) {
  const say = (draw) => redrawable(`connectionTest:${result.id}`, () => {
    draw();
    sayAtLeastSomething(result);
  });

  say(() => {
    result.textContent = t('admin.testing', 'Testing the connection …');
    result.className = 'muted';
  });

  try {
    const outcome = await attempt();

    // A failure goes through the same renderer as any other refusal. Half of
    // them are a fixed complaint - a field left empty, a port that is not a
    // number - and those are said in the reader's language and name the fields
    // the way the labels above them do. The rest is what the driver said back,
    // which nobody can anticipate and nobody can translate: that gets a generic
    // sentence in the reader's language, with the driver's own words folded away
    // underneath for whoever is going to act on them.
    say(() => {
      if (outcome.ok) {
        // A success is named here rather than by the server, which wrote it in
        // English and had it shown in preference to this sentence.
        result.replaceChildren(el('span', {
          text: t('admin.testOk', 'The connection works.'),
        }));

        // And what the database holds, where the answer says: whether saving it
        // keeps an installation, brings an earlier one up or starts a new one.
        const found = DATABASE_FOUND[outcome.contents]?.();
        if (found) result.append(' ', el('span', { text: found }));
      } else {
        showRefusal(result, outcome.error ?? { message: outcome.message });
      }

      result.className = outcome.ok ? 'muted plus' : 'muted minus';
    });
  } catch (err) {
    say(() => {
      showRefusal(result, err.refusal ?? { message: err.message });
      result.className = 'muted minus';
    });

    toastFailure(err);
  }
}

/**
 * Never nothing.
 *
 * A refusal with no words in it - a request that was aborted, an answer whose
 * message is empty - renders as an empty box, which is the one outcome that says
 * less than not having pressed the button at all. Whoever is looking at it is
 * waiting for an answer, and "no answer" is not one of the answers.
 *
 * Called on both ways out rather than only on the throw. That was the first
 * attempt at this and it covered half the paths: an answer that came back
 * perfectly well and said the attempt had failed, without saying anything about
 * why, went straight past it.
 */
function sayAtLeastSomething(result) {
  if (result.textContent.trim() !== '') return;

  result.textContent = t('err.internal', 'Something went wrong on this installation.');
}

/**
 * Runs a directory reconciliation, or previews one.
 *
 * The real run asks for confirmation naming the exact number of accounts it
 * deletes and of the unfinished tickets they leave without an owner, because it
 * cannot be undone.
 */
function wireDirectorySync() {
  const status = $('#sync-status');
  const result = $('#sync-result');

  // Drawn through redrawable, because everything it says is translated - the
  // counts, the abort reason, the empty row - and a language change is not a
  // reason to run a directory synchronisation again.
  const show = (report) => redrawable('directorySync', () => draw(report));

  const draw = (report) => {
    const rows = report.candidates.map((c) => el('tr', {},
      el('td', { class: 'text', text: c.name }),
      el('td', { text: c.email }),
      el('td', { class: `num ${c.tickets > 0 ? 'minus' : ''}`, text: String(c.tickets) }),
    ));

    fillTable($('#table-sync tbody'), rows, 3, t('sync.none', 'No accounts are missing from the directory.'));
    result.hidden = false;

    if (report.aborted) {
      const reason = describeRefusal({
        code: report.abortCode, message: report.aborted, values: report.abortValues,
      });

      status.textContent = `${t('sync.aborted', 'Aborted')}: ${reason}`;
      status.className = 'muted minus';

      return;
    }

    const parts = [
      `${t('sync.directoryUsers', 'In the directory')}: ${report.directoryUsers}`,
      `${t('sync.localExternal', 'Local, from the directory')}: ${report.localExternal}`,
    ];

    if (report.dryRun) {
      parts.push(`${t('sync.wouldDelete', 'Would be deleted')}: ${report.candidates.length}`);
      parts.push(`${t('sync.wouldCreate', 'Would be created')}: ${report.created.length}`);
    } else {
      parts.push(`${t('sync.deleted', 'Deleted')}: ${report.deleted.length}`);
      parts.push(`${t('sync.created', 'Created')}: ${report.created.length}`);
    }

    // Accounts Active Directory switched off or on again, only where there are
    // any: most runs switch nobody, and a line of noughts is read past.
    const switchedOff = report.switchedOff ?? [];
    const switchedOn = report.switchedOn ?? [];

    if (switchedOff.length) {
      parts.push(`${report.dryRun
        ? t('sync.wouldSwitchOff', 'Would be deactivated')
        : t('sync.switchedOff', 'Deactivated')}: ${switchedOff.length}`);
    }

    if (switchedOn.length) {
      parts.push(`${report.dryRun
        ? t('sync.wouldSwitchOn', 'Would be active again')
        : t('sync.switchedOn', 'Active again')}: ${switchedOn.length}`);
    }

    status.textContent = parts.join(' · ');
    status.className = 'muted';
  };

  $('#sync-preview').addEventListener('click', () => {
    status.textContent = t('sync.running', 'Checking …');
    status.className = 'muted';

    // Cleared on the way out, not only on the way through: a failure raises its
    // own notice, and "Checking …" left standing underneath it says the check is
    // still running when it has already finished badly.
    mutate(
      async () => show(await api('/settings/ldap/sync/preview', { method: 'POST' })),
      null,
      null,
    ).finally(() => {
      if (status.textContent === t('sync.running', 'Checking …')) status.textContent = '';
    });
  });

  $('#sync-run').addEventListener('click', () => {
    mutate(async () => {
      // Preview first, so the confirmation can state the real damage instead
      // of a vague warning.
      const preview = await api('/settings/ldap/sync/preview', { method: 'POST' });
      show(preview);

      if (preview.aborted) return;

      const tickets = preview.candidates.reduce((sum, c) => sum + c.tickets, 0);

      if (preview.candidates.length > 0) {
        const question = t('sync.confirm', 'WARNING: {n} account(s) will be deleted irreversibly, '
          + 'and {t} unfinished ticket(s) left without an owner. Continue?')
          .replace('{n}', String(preview.candidates.length))
          .replace('{t}', String(tickets));

        const proceed = await confirmDialog({
          title: t('sync.confirmTitle', 'Run the synchronisation?'),
          text: question,
          confirmLabel: t('sync.run', 'Run synchronisation'),
        });

        if (!proceed) return;
      }

      // Bound to what was just put in front of somebody, including nobody. The
      // run asks the directory again, and without this it deleted whatever the
      // second answer left out - accounts nobody had been shown, or, after a
      // preview that asked nothing because it proposed nobody, up to the deletion
      // limit. The server refuses a run whose candidates are not these.
      const confirmed = preview.candidates.map((c) => c.userId).join(',');

      try {
        show(await api(`/settings/ldap/sync?confirmed=${confirmed}`, { method: 'POST' }));
      } catch (err) {
        // A run that stops part-way has still deleted what it reached, and the
        // card went on showing the preview it started from - accounts that
        // "would be deleted", some of them already gone. What is left is asked
        // for again; the refusal itself says how far the run got. A preview that
        // cannot be had either leaves the card as it was rather than hiding why.
        await api('/settings/ldap/sync/preview', { method: 'POST' }).then(show, () => {});
        throw err;
      }

      await refreshAll();
    }, null, null);
  });
}

/**
 * Asks of the directory's fields what the server asks of them: a host, a base DN
 * and a filter while the directory is switched on - the filter's %s held by its
 * pattern - and none of them while it is off, which the server does not check.
 */
function holdTheDirectoryToTheServersRules(form) {
  for (const name of ['host', 'baseDn', 'userFilter']) {
    form.elements[name].required = form.elements.enabled.checked;
  }
}

/** Reads the LDAP form, including its checkboxes and numeric port. */
function ldapPayload() {
  const form = $('#form-ldap');
  const body = {
    host: form.elements.host.value.trim(),
    port: Number(form.elements.port.value || 389),
    baseDn: form.elements.baseDn.value.trim(),
    bindDn: form.elements.bindDn.value.trim(),
    bindPassword: secretOf(form.elements.bindPassword),
    userFilter: form.elements.userFilter.value.trim(),
    nameAttribute: form.elements.nameAttribute.value.trim(),
    emailAttribute: form.elements.emailAttribute.value.trim(),
    idAttribute: form.elements.idAttribute.value.trim(),
    defaultRole: form.elements.defaultRole.value,
  };

  for (const flag of ['enabled', 'startTls', 'useTls', 'skipVerify']) {
    body[flag] = form.elements[flag].checked;
  }

  // The schedule lives in its own card, next to the buttons that run the thing
  // it schedules, but it is stored with the rest of the directory settings and
  // travels on the same request - so it has to be in every payload or saving the
  // connection would clear it.
  //
  // The configuration file's schedule, which the field holds where none is
  // saved, goes as no schedule: saved, it would go on running after the file
  // changed or dropped it.
  const schedule = $('#form-sync-schedule');
  const typed = schedule ? schedule.elements.syncSchedule.value.trim() : '';
  body.syncSchedule = theFilesOwn(typed, schedule?.elements.syncSchedule.dataset.file) ? '' : typed;

  // Both cards save the whole directory, so both send the version the
  // connection's card was filled with; see putOpened.
  body.version = form.elements.version.value;

  return body;
}

// ------------------------------------------------------------- mutations

/**
 * sendOpened sends a change of something a form was opened on, and asks before
 * writing it over a newer version.
 *
 * The form keeps the version it was opened on in a hidden field, and the change
 * carries it under the name `field`. A save made elsewhere in between used to be
 * written over without a word; now the server refuses a change of a version that
 * is no longer the record's (changedMeanwhile), and the reader decides. Saving
 * theirs anyway sends the change again without a version; declining writes nothing
 * and leaves what they typed in the form.
 *
 * The question names both ways the save in between comes about, because here
 * both are ordinary: the settings, the accounts, the roles and the assets are
 * shared by everybody who keeps them, and any one of them may also have the same
 * form open on a telephone or in a second tab.
 *
 * A hidden field rather than a mark on the form, because a draft keeps every
 * named field: what somebody typed comes back after a reload with the version it
 * was typed against, and is asked about rather than saved over what the reload
 * fetched.
 */
async function sendOpened(send, body, field) {
  try {
    return await send(body);
  } catch (err) {
    if (err.refusal?.code !== 'changedMeanwhile') throw err;

    const overwrite = await confirmDialog({
      title: t('changed.title', 'Changed in the meantime'),
      text: t('changed.text', 'This was saved while you had it open - by somebody else, or by you on another device or in another tab. Save your version anyway?'),
      detail: t('changed.detail', 'Cancel saves nothing and leaves what you typed in the form.'),
      confirmLabel: t('changed.overwrite', 'Save mine'),
    });

    if (!overwrite) throw Object.assign(new Error('a newer version kept'), { declined: true });

    const { [field]: _, ...unconditional } = body;

    return send(unconditional);
  }
}

/**
 * putOpened saves a change of something a form was opened on as sendOpened does, and
 * has the form hold the version it is at from then on.
 *
 * field names the version in the form, the change and the answer alike: version,
 * but for the branding, whose answer's version is the application's.
 */
async function putOpened(form, path, body, field = 'version') {
  const answer = await sendOpened((sent) => api(path, { method: 'PUT', body: JSON.stringify(sent) }), body, field);

  if (form?.elements[field] && answer?.[field]) form.elements[field].value = answer[field];

  return answer;
}

/**
 * Wraps a mutating call so every failure surfaces as a toast, not a crash.
 *
 * Two failures, and they are not the same thing - which is the reason for the
 * two blocks below rather than the one this used to have. The call can fail, and
 * then nothing happened. Or the call can succeed and the reload behind it fail,
 * and then everything happened and the screen simply has not caught up.
 *
 * Both used to come out as the same red toast, carrying whatever the *read* said,
 * immediately after the green one saying the save had worked. refreshAll is the
 * `after` most callers pass and it awaits a dozen loads with no handling of its
 * own, so any one of them rejects it.
 *
 * What that costs is a retry. This application already reasons about that hazard
 * where it decides not to abort a write mid-flight - "somebody would do it again,
 * which for an import means writing every row twice" - and telling somebody that
 * a save which worked did not invites exactly that. The two other callers of
 * refreshAll had the distinction already, and the sentence for it.
 */
async function mutate(fn, successMessage, after) {
  let result;

  try {
    // Handed to `after`, so a caller that needs what the call answered does not
    // have to make the call again or smuggle it out through a closure. Every
    // existing caller ignores it, which is what makes this safe to add.
    result = await fn();
  } catch (err) {
    // A second press of a write still on its way: the first one is the answer,
    // and it is still coming. Or a write somebody was asked about and declined,
    // which is an answer too.
    if (err.repeated || err.declined) return;

    // Silent while the application is restarting into a new version. Every
    // request fails for those few seconds, and each one would raise its own red
    // toast on top of a banner that already says exactly what is happening. The
    // banner is the message; these would be noise piled on it.
    if (duringARestart()) return;

    toastFailure(err);

    return;
  }

  // Before the reload, because it is the answer to what was asked and the reload
  // is not: a slow refresh would otherwise hold back the one word confirming the
  // save landed.
  if (successMessage) toast(successMessage, 'ok');

  if (!after) return;

  try {
    await after(result);
  } catch (err) {
    if (duringARestart()) return;

    // Named as what it is. The save is done and is not coming undone; what
    // failed is the screen catching up, and the way out of that is to load the
    // page again rather than to save a second time.
    toastFailure(err, t('msg.loadFailed', 'Could not load everything'));
  }
}

const patch = (path, body, msg, after) => mutate(
  () => api(path, { method: 'PUT', body: JSON.stringify(body) }), msg, after);

const remove = (path, msg, after) => mutate(
  () => api(path, { method: 'DELETE' }), msg, after);

/** What stands open over the page and is no form - confirmDialog's questions, the pictures being looked at - each by the way it is withdrawn. */
const openWindows = new Set();

/**
 * Puts a window that is neither a form nor a question over the page, and answers what puts it
 * away again, as Escape and a press beside it do: the focus goes back to `opener`. `onKey`
 * hears every other key while it is the window on top.
 */
function openWindow(overlay, opener, onKey = () => {}) {
  const withdraw = () => {
    openWindows.delete(withdraw);
    document.removeEventListener('keydown', hear);
    overlay.remove();
  };

  const close = () => {
    withdraw();
    opener.focus();
  };

  const hear = (e) => {
    // Alt and an arrow are the browser's way back and forward.
    if (e.altKey || e.ctrlKey || e.metaKey || overlay !== topmostOverlay()) return;

    if (e.key === 'Escape') close();
    else onKey(e);
  };

  openWindows.add(withdraw);
  document.addEventListener('keydown', hear);
  pressBeside(overlay, close);
  document.body.append(overlay);

  return close;
}

/** The cross at the head of such a window. */
function shutButton(shut) {
  return el('button', {
    type: 'button', class: 'link', 'data-shut': '', title: t('action.close', 'Close'),
    'aria-label': t('action.close', 'Close'), onclick: () => shut(),
  }, spriteIcon('icon-close', 'sign'));
}

/**
 * Asks a yes-or-no question, and resolves to the answer.
 *
 * Replaces window.confirm, which the browser draws itself: an unstyled box
 * naming the origin, unreadable in a dark theme, and impossible to translate
 * beyond the message inside it. It also blocks the whole page, which is why the
 * old maintenance-mode call had to put the checkbox back by hand afterwards.
 *
 * The markup is built rather than written into index.html, because a question
 * differs only in its words - and reusing .overlay and .overlay-card means this
 * needs no new styling at all.
 *
 * A question still open when the screen is handed back is withdrawn, answered
 * no; see handBackTheScreen.
 */
function confirmDialog({
  title, text, detail, confirmLabel, danger = true, field = null, choices = null, empty = '',
}) {
  return new Promise((resolve) => {
    // What had focus before, so it can be given back: a dialog that leaves
    // focus on nothing strands anybody using a keyboard.
    const previous = document.activeElement;

    const card = el('div', {
      class: 'overlay-card confirm-card',
      role: 'dialog',
      'aria-modal': 'true',
    });

    card.append(el('h2', { text: title }));
    card.append(el('p', { class: 'muted', text }));

    // The server's own words, when there are any - the count of what would be
    // destroyed usually lives there rather than in the question.
    if (detail) card.append(el('p', { class: 'muted minus', text: detail }));

    // A question that needs an answer rather than a yes.
    //
    // Here rather than in a second dialog written beside this one: a question is
    // a card, a sentence and two buttons whatever it asks, and the one that came
    // after this had all three of those and a box. What it resolves to is the
    // answer - the string typed, or false for a cancel - so a caller reads
    // truthiness exactly as every existing one already does.
    const input = field
      ? el('input', {
        type: 'password',
        id: field.id,
        minlength: String(field.minLength ?? 0),
        autocomplete: 'off',
        spellcheck: 'false',
      })
      : null;

    // A choice of several rather than a yes: switches, and what it resolves to is
    // the values switched on - an empty list too, which is an answer ("nobody")
    // where a cancel is not. empty is said instead where there is nothing to choose.
    const ticks = (choices ?? []).map((choice) => el('input', {
      type: 'checkbox',
      value: String(choice.value),
      checked: Boolean(choice.checked),
    }));

    if (choices?.length) {
      card.append(el('div', { class: 'choice-list' }, ...choices.map((choice, i) => el('label',
        { class: 'switch' }, ticks[i], el('span', { class: 'switch-track' }),
        el('span', { class: 'switch-label', text: choice.label })))));
    } else if (choices && empty) {
      card.append(el('p', { class: 'muted', text: empty }));
    }

    if (field) {
      const controls = el('span', { class: 'row' }, input);

      if (field.generate) {
        controls.append(el('button', {
          type: 'button',
          class: 'secondary',
          id: field.generateID,
          text: field.generate,
          onclick: () => {
            input.value = invented();

            // And shown, through the reveal this field already has rather than a
            // second control beside it. A password that has to be read out or
            // written down and cannot be looked at is worse than none - and
            // clicking the eye afterwards is a step nobody should have to know
            // about.
            const eye = card.querySelector('.password-toggle');
            if (eye && input.type === 'password') eye.click();

            input.focus();
          },
        }));
      }

      card.append(el('label', { text: field.label }, controls));

      if (field.hint) card.append(el('p', { class: 'muted', text: field.hint }));
    }

    const overlay = el('div', { class: 'overlay confirm-overlay', 'data-escape': '' }, card);

    const close = (answer, { giveFocusBack = true } = {}) => {
      openWindows.delete(withdraw);
      document.removeEventListener('keydown', onKey);
      overlay.remove();

      if (giveFocusBack && previous instanceof HTMLElement) previous.focus();

      resolve(answer);
    };

    // When the screen is handed back: given back then, the focus would land on the
    // screen being put away behind the sign-in.
    const withdraw = () => close(false, { giveFocusBack: false });

    openWindows.add(withdraw);

    // Escape cancels, which is what a dialog with a destructive option should
    // do with an ambiguous keypress.
    const onKey = (event) => {
      if (event.key === 'Escape') close(false);
    };

    const cancel = el('button', {
      class: 'secondary',
      type: 'button',
      text: t('action.cancel', 'Cancel'),
      onclick: () => close(false),
    });

    const proceed = el('button', {
      class: `confirm-proceed${danger ? ' danger' : ''}`,
      type: 'button',
      text: confirmLabel,
      onclick: () => {
        if (field) close(input.value);
        else if (choices) close(ticks.filter((tick) => tick.checked).map((tick) => tick.value));
        else close(true);
      },
    });

    card.append(el('div', { class: 'row confirm-actions' }, cancel, proceed));

    document.addEventListener('keydown', onKey);
    document.body.append(overlay);

    // The reveal button every password field on this screen gets, given to this
    // one too - by the same function, so there is one of them rather than two
    // that drift.
    if (input) wirePasswordReveal(card);

    // Cancel takes the focus, not the destructive button: a stray Enter should
    // not delete anything. Where something has to be typed, the box takes it
    // instead - there is nothing to protect anybody from until it holds a value,
    // and a dialog that opens with the cursor somewhere else is one more click.
    if (input) input.focus();
    else if (ticks.length) ticks[0].focus();
    else cancel.focus();
  });
}

/**
 * The shortest password the server will hash.
 *
 * The same number as security.MinPasswordLength, and written here because the
 * form has to refuse what the server refuses before somebody presses the button
 * rather than after.
 */
const MIN_PASSWORD_LENGTH = 8;

/**
 * A password nobody chose.
 *
 * For handing an account back to somebody who has lost theirs. A password a
 * person invents under mild pressure is a password much like the last one they
 * invented, and this one is going to be spoken down a telephone or typed into a
 * chat window before it is replaced - so it is worth it being neither guessable
 * nor a variation on a theme.
 *
 * crypto.getRandomValues rather than Math.random, which is not required to be
 * unpredictable and on some engines is trivially so.
 *
 * Rejection rather than a remainder. Taking a byte modulo the alphabet length
 * makes the first few characters likelier than the rest, which is a small bias
 * and a pointless one when discarding the overhang costs a loop.
 *
 * The alphabet leaves out the characters that are read wrongly rather than
 * typed wrongly: no O and no zero, no I, l or one. This value is transcribed by
 * a person at least once, and "did you say ell or one" is the failure it would
 * otherwise produce.
 */
function invented() {
  const alphabet = '23456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz';
  const limit = 256 - (256 % alphabet.length);
  const out = [];

  while (out.length < 16) {
    const bytes = new Uint8Array(16);

    window.crypto.getRandomValues(bytes);

    for (const byte of bytes) {
      if (byte >= limit || out.length >= 16) continue;

      out.push(alphabet[byte % alphabet.length]);
    }
  }

  // In groups, because it is going to be read aloud or copied by eye once.
  return out.join('').replace(/(.{4})(?=.)/g, '$1-');
}

/**
 * The question asked before something is deleted for good.
 *
 * One wording for all of them, with the thing being deleted named, so the
 * question reads the same wherever it comes from - and so that five delete
 * buttons which asked nothing at all now ask the same thing.
 */
function confirmDelete(what) {
  return confirmDialog({
    title: t('confirm.deleteTitle', 'Delete for good?'),
    text: `${what} ${t('confirm.deleteText', 'will be deleted. This cannot be undone.')}`,
    confirmLabel: t('action.delete', 'delete'),
  });
}

/** remove() with the question in front of it. */
const removeAfterConfirm = async (what, path, msg, after) => {
  if (await confirmDelete(what)) await remove(path, msg, after);
};

/**
 * Deletes a user, asking first, and asking again when it would leave tickets
 * without an owner.
 *
 * Deleting erases the account for good - its tokens, its passkeys, the queues it
 * follows, and its name on everything it wrote - so the first question says what
 * keeps somebody out without that: taking the account out of use, which can be
 * undone. Every account is asked about, as every other deletion is; one owning no
 * unfinished ticket went on the first press until 2026-12-17.
 *
 * The server refuses the deletion of an account owning unfinished tickets rather
 * than performing it, and its refusal carries how many. So the second question
 * has the real number in it rather than a general warning: "42 tickets" is a
 * different decision from "some tickets may be affected", and only the server
 * knows which it is.
 */
async function deleteUser(user) {
  const done = t('msg.userDeleted', 'User deleted');

  const asked = await confirmDialog({
    title: t('confirm.deleteTitle', 'Delete for good?'),
    text: `${user.name} <${user.email}> ${t('confirm.deleteText', 'will be deleted. This cannot be undone.')} ${
      t('user.deleteInstead', 'To keep somebody out, take the account out of use under “access” instead. It keeps everything it wrote and every ticket it owns, and can be made active again.')}`,
    confirmLabel: t('action.delete', 'delete'),
  });

  if (!asked) return;

  try {
    await api(`/users/${user.id}`, { method: 'DELETE' });
    toast(done, 'ok');
    await refreshAll();

    return;
  } catch (err) {
    if (err.status !== 409) {
      toastFailure(err);

      return;
    }

    // The refusal explains what is attached, so it becomes the question - the
    // server's own sentence as the detail, because it carries the count, and
    // "42 tickets" is a different decision from "some tickets may be affected".
    const proceed = await confirmDialog({
      title: t('confirm.deleteTitle', 'Delete for good?'),
      text: t('user.deleteConfirm', 'Delete anyway? The tickets it owns stay, without an owner.'),
      detail: err.message,
      confirmLabel: t('action.delete', 'delete'),
    });

    if (!proceed) return;
  }

  mutate(
    () => api(`/users/${user.id}?confirm=true`, { method: 'DELETE' }),
    done,
    refreshAll);
}

// -------------------------------------------------------------- the backdrop

/**
 * The backdrop behind the sign-in screen and, quieter, behind every page: a
 * clock and a pulse, the two halves of the name, chosen by the maintainer on
 * 2026-11-27 from a gallery of designs. On a dark ground they are lines of
 * light. On a light one, where light has nothing to shine against, they are
 * tubes of coloured glass with a bright core. The installer carries the same
 * drawing and test/backdrop_test.go holds the two together; the Android app's
 * connect screen draws it in Kotlin.
 *
 * Drawn for the window's own shape rather than stretched: the clock and the
 * pulse stand beside the card on a wide screen and above and below it on an
 * upright one, so a telephone shows both whole. Both themes are drawn and the
 * stylesheet shows the one in force, so a change of theme needs no drawing.
 * Behind the pages it is drawn without its glow and shadows, which are blur
 * filters a screen would otherwise keep painting under everything on it.
 */
const BACKDROP = {
  dark: {
    top: '#0c2350', bottom: '#040a18', glow: '#2a66dc', glowA: 0.5, dot: '#cfe0ff',
    calmTop: '#0b1630', calmBottom: '#070e1f', calmGlowA: 0.2,
    pulse: '#9a6cff', beat: '#df5cf0', clock: '#4f8bff', hands: '#3ad8f4', core: '#c4f5ff',
    light: 0.55, calmLight: 0.28,
  },
  light: {
    top: '#eef3fd', bottom: '#dce6f8', glow: '#ffffff', glowA: 0.9, dot: '#2a3a58',
    calmTop: '#f7f9fc', calmBottom: '#edf1f8', calmGlowA: 0.55,
    pulse: '#8b46ec', beat: '#c026d3', clock: '#2c63e4', hands: '#0b98c2',
    pulseCore: '#f3e8ff', beatCore: '#fdf0ff', clockCore: '#e3edff', handsCore: '#e2f8ff',
    light: 0.57, calmLight: 0.27,
  },
};

/** backdropBeat is one beat of a pulse at v, from 0 to 1 across it, as a share of the ring: up is negative. */
function backdropBeat(v) {
  if (v < 0.14) return -0.012 * Math.sin(Math.PI * v / 0.14);
  if (v < 0.3) return 0;
  if (v < 0.35) return 0.02 * (v - 0.3) / 0.05;
  if (v < 0.41) return 0.02 - 0.2 * (v - 0.35) / 0.06;
  if (v < 0.47) return -0.18 + 0.25 * (v - 0.41) / 0.06;
  if (v < 0.53) return 0.07 - 0.07 * (v - 0.47) / 0.06;
  if (v < 0.68) return 0;
  if (v < 0.88) return -0.028 * Math.sin(Math.PI * (v - 0.68) / 0.2);

  return 0;
}

/**
 * backdropPlaces are where the pulse and the clock stand on a screen w by h, as
 * centre and radius: beside the card on a wide screen, the pulse lower left and
 * the clock upper right; on an upright one the clock above the card and the
 * pulse below it, where a telephone shows both.
 */
function backdropPlaces(w, h) {
  const s = Math.min(w, h);

  if (w < h) return { pulse: [w * 0.32, h - s * 0.34, s * 0.21], clock: [w * 0.68, s * 0.25, s * 0.19] };

  const x = Math.max(s * 0.3, w * 0.14);

  return { pulse: [x, h * 0.64, s * 0.22], clock: [w - x, h * 0.36, s * 0.22] };
}

/** backdropScene is the drawing for one theme on a screen w by h, its ids starting with p. */
function backdropScene(p, w, h, dark, calm) {
  const c = dark ? BACKDROP.dark : BACKDROP.light;
  const s = Math.min(w, h);
  const r1 = (n) => Math.round(n * 10) / 10;
  const at = (cx, cy, r, turns) => `${r1(cx + r * Math.sin(turns * 2 * Math.PI))} ${r1(cy - r * Math.cos(turns * 2 * Math.PI))}`;
  const ring = (cx, cy, r) => `M${r1(cx - r)} ${r1(cy)}a${r1(r)} ${r1(r)} 0 1 0 ${r1(2 * r)} 0a${r1(r)} ${r1(r)} 0 1 0 ${r1(-2 * r)} 0`;
  const { pulse: [ax, ay, aR], clock: [bx, by, bR] } = backdropPlaces(w, h);
  const strength = calm ? c.calmLight : c.light;
  const gap = Math.max(16, s / 36);

  let trace = '';
  for (let j = 0; j <= 160; j++) {
    trace += `${j ? 'L' : 'M'}${r1(ax - aR * 0.8 + (j / 160) * aR * 1.6)} ${r1(ay + backdropBeat(j / 160) * aR * 3.4)}`;
  }

  let ticks = '';
  for (let i = 0; i < 12; i++) ticks += `M${at(bx, by, bR * (i % 3 ? 0.76 : 0.66), i / 12)}L${at(bx, by, bR * 0.86, i / 12)}`;

  const hands = `M${at(bx, by, bR * 0.46, 10 / 12)}L${r1(bx)} ${r1(by)}L${at(bx, by, bR * 0.68, 2 / 12)}`;
  const round = 'fill="none" stroke-linecap="round" stroke-linejoin="round"';

  // A line of light on a dark ground: wide and blurred beneath, sharp on top.
  // A tube of coloured glass on a light one: a shadow, the glass and its core.
  const stroke = (d, colour, core, width) => {
    if (dark) {
      return (calm ? '' : `<path d="${d}" ${round} stroke="${colour}" stroke-width="${r1(width * 3.2)}" stroke-opacity="0.45" filter="url(#${p}f)"/>`)
        + `<path d="${d}" ${round} stroke="${c.core}" stroke-width="${r1(width)}" stroke-opacity="${calm ? 0.32 : 0.95}"/>`;
    }

    return (calm ? '' : `<path d="${d}" ${round} stroke="#1b2550" stroke-width="${r1(width * 2.6)}" stroke-opacity="0.2" transform="translate(0 ${r1(width * 1.6)})" filter="url(#${p}f)"/>`)
      + `<path d="${d}" ${round} stroke="${colour}" stroke-width="${r1(width * 2.4)}" stroke-opacity="${calm ? 0.35 : 1}"/>`
      + `<path d="${d}" ${round} stroke="${core}" stroke-width="${r1(width * 0.8)}" stroke-opacity="${calm ? 0.45 : 0.95}"/>`;
  };

  const lwA = Math.max(1.8, aR / 60);
  const lwB = Math.max(1.8, bR / 60);
  const light = (id, x, y, r, colour) => `<radialGradient id="${p}${id}" gradientUnits="userSpaceOnUse" cx="${r1(x)}" cy="${r1(y)}" r="${r1(r)}">`
    + `<stop offset="0" stop-color="${colour}" stop-opacity="${strength}"/><stop offset="1" stop-color="${colour}" stop-opacity="0"/></radialGradient>`;

  return `<defs><linearGradient id="${p}b" x1="0" y1="0" x2="0" y2="1">`
    + `<stop offset="0" stop-color="${calm ? c.calmTop : c.top}"/><stop offset="1" stop-color="${calm ? c.calmBottom : c.bottom}"/></linearGradient>`
    + `<radialGradient id="${p}g" cx="0.5" cy="0" r="0.7"><stop offset="0" stop-color="${c.glow}" stop-opacity="${calm ? c.calmGlowA : c.glowA}"/>`
    + `<stop offset="1" stop-color="${c.glow}" stop-opacity="0"/></radialGradient>`
    + light('la', ax, ay, aR * 2.4, c.pulse) + light('lb', bx, by, bR * 2.4, c.clock)
    + `<pattern id="${p}d" width="${r1(gap)}" height="${r1(gap)}" patternUnits="userSpaceOnUse">`
    + `<circle cx="${r1(gap / 2)}" cy="${r1(gap / 2)}" r="${r1(Math.max(0.7, gap * 0.05))}" fill="${c.dot}" fill-opacity="${calm ? 0.08 : 0.16}"/></pattern>`
    + `<filter id="${p}f" filterUnits="userSpaceOnUse" x="0" y="0" width="${r1(w)}" height="${r1(h)}"><feGaussianBlur stdDeviation="${r1(s / 140)}"/></filter></defs>`
    + `<rect width="${r1(w)}" height="${r1(h)}" fill="url(#${p}b)"/><rect width="${r1(w)}" height="${r1(h)}" fill="url(#${p}g)"/>`
    + `<rect width="${r1(w)}" height="${r1(h)}" fill="url(#${p}la)"/><rect width="${r1(w)}" height="${r1(h)}" fill="url(#${p}lb)"/>`
    + `<rect width="${r1(w)}" height="${r1(h)}" fill="url(#${p}d)"/>`
    + `<g class="backdrop-pulse">${stroke(ring(ax, ay, aR), c.pulse, c.pulseCore, lwA)}${stroke(trace, c.beat, c.beatCore, lwA * 1.1)}</g>`
    + `<g class="backdrop-clock">${stroke(ring(bx, by, bR), c.clock, c.clockCore, lwB)}${stroke(ticks, c.clock, c.clockCore, lwB * 0.7)}`
    + `${stroke(hands, c.hands, c.handsCore, lwB * 1.15)}`
    + `<circle cx="${r1(bx)}" cy="${r1(by)}" r="${r1(lwB * (dark ? 1.8 : 2.6))}" fill="${dark ? c.core : c.hands}" fill-opacity="${calm ? 0.4 : 1}"/></g>`;
}

/** drawBackdrop draws the backdrop into an svg for the window as it is now, in both themes. */
function drawBackdrop(svg) {
  if (!svg) return;

  const w = Math.max(1, Math.round(window.innerWidth));
  const h = Math.max(1, Math.round(window.innerHeight));
  const calm = svg.classList.contains('calm');

  svg.setAttribute('viewBox', `0 0 ${w} ${h}`);
  svg.innerHTML = `<g class="backdrop-dark">${backdropScene(`${svg.id}-d-`, w, h, true, calm)}</g>`
    + `<g class="backdrop-light">${backdropScene(`${svg.id}-l-`, w, h, false, calm)}</g>`;
}

/** wireBackdrops draws both backdrops now, and again once a frame whenever the window changes shape. */
function wireBackdrops() {
  const draw = () => {
    drawBackdrop($('#login-backdrop'));
    drawBackdrop($('#page-backdrop'));
  };

  let asked = false;

  window.addEventListener('resize', () => {
    if (asked) return;

    asked = true;
    requestAnimationFrame(() => {
      asked = false;
      draw();
    });
  });

  draw();
}

// ------------------------------------------------------------------ sign-in

/**
 * Whether the sign-in screen has been given up for a session.
 *
 * Set the moment a password is accepted and cleared only by signing out, which
 * makes it true across the gap that whether an account is loaded yet cannot
 * cover. showLogin is the only reader; the two writers are below and in
 * doLogout.
 */
let handedToASession = false;

/** Shows the sign-in overlay and hides the application behind it. */
function showLogin(message) {
  // Never over a session this page has already been given to.
  //
  // The first load starts before there is one and fails because there is none.
  // The sign-in form is wired and usable from the first paint, though, so
  // anybody quick - or any machine slow enough for the two to overlap - signs in
  // underneath it, and that failure then arrives after theirs succeeded. The
  // result is a page that is signed in, fully loaded and on a screen, with a
  // sign-in form laid across all of it. Firefox in CI reported it four times.
  //
  // Asked of handedToASession rather than of me.user, which is what this asked
  // first and was not enough. A sign-in takes this screen down the moment the
  // password is accepted and only fills in the account afterwards, so between
  // those two there is a page that has been signed into and cannot prove it -
  // and that is exactly the window the stale failure lands in.
  if (handedToASession) return;

  const screen = $('#login-screen');
  screen.hidden = false;
  placeFooter();
  // The check is over, whatever it concluded: show the form rather than the
  // spinner that stood in for it.
  screen.classList.remove('checking');

  const error = $('#login-error');
  error.textContent = message ?? '';
  error.hidden = !message;

  if ($('#public-faq').hidden) offerPublicFAQ();
}

function hideLogin() {
  // From here this page belongs to a session, whether or not the account has
  // arrived yet. See showLogin, which is the only reader.
  handedToASession = true;

  // A new session has not been greeted yet, whatever the last one was told.
  // Cleared here rather than on the way out, because signing in is the moment
  // the question becomes open again - and the marker outliving a sign-out would
  // tell anything watching that the next account's tour had already been
  // decided. See greetAfterSignIn.
  delete document.documentElement.dataset.greeted;

  $('#login-screen').classList.remove('checking');
  $('#login-screen').hidden = true;
  placeFooter();
  $('#login-error').hidden = true;
  backToThePasswordForm();
  $('#form-login').reset();

  if (!$('#public-faq').hidden) closePublicFAQ();
  $('#login-faq-offer').hidden = true;
}

/**
 * Puts the footer inside the sign-in screen while that screen is up, after the
 * form, and back at the end of the page when it is not.
 *
 * It used to be raised over the bottom of the window instead, with the screen
 * stopping where it began - which on a short window gave the footer the window.
 * With a legal notice configured that was 135 of a sideways telephone's 320
 * pixels and 204 of an upright one's 568, the form scrolling in what was left
 * with its buttons below the fold of it. Inside the screen the footer is where it
 * was on a window with room, the bottom edge, and after the last button on one
 * without, reached by scrolling the form rather than taking room from it.
 *
 * Moved rather than copied: one footer, and one place the version, the source
 * link and the installation's legal notice are written to. Until the script
 * runs, the stylesheet raises it as before - see .site-footer.
 */
function placeFooter() {
  const footer = $('#site-footer');
  const screen = $('#login-screen');
  if (!footer || !screen) return;

  if (!screen.hidden) {
    if (footer.parentElement !== screen) screen.append(footer);
  } else if (footer.parentElement === screen) {
    $('#to-top').after(footer);
  }
}

async function submitLogin(e) {
  e.preventDefault();

  const form = e.target;

  // The second step of a ticket sign-in, which asks for the code and nothing
  // else. See askForTheCodeAfterKerberos.
  if (form.dataset.via === 'ticket') {
    await signInWithKerberos({ totp: form.elements.totp.value.trim() });

    return;
  }

  const body = {
    email: form.elements.email.value.trim(),
    password: form.elements.password.value,
    totp: form.elements.totp.value.trim(),
  };

  // Only the sign-in call itself decides whether the credentials were wrong.
  //
  // Wrapping the loading that follows in the same catch made a correct password
  // look like a wrong one: with the initial password still in place the server
  // refuses the rest of the API, refreshAll threw, and the handler put the
  // sign-in screen back with "email address or password is not correct" - on
  // the one account that had just authenticated successfully. There was no way
  // through to the screen that would have fixed it.
  let result;

  try {
    result = await api('/auth/login', { method: 'POST', body: JSON.stringify(body) });
  } catch (err) {
    // A second press while the first is on its way: the first is the answer,
    // and it is still coming. Answered here, it would empty the password that
    // the step asking for a code sends again.
    if (err.repeated) return;

    // The server deliberately does not say which part was wrong, so neither
    // does the interface - but only where it said something was, which it says
    // with a 401 and nothing else. Everything else is said as itself, as the
    // ticket and the passkey say it, because "not correct" sends somebody to
    // reset a password that works: the installation out of service, the account
    // taken out of use (told only once its password has matched), the rate
    // limit's window still running, or no answer at all.
    if (err.status === 503 && err.refusal?.maintenance) {
      showLogin(t('login.maintenance', 'Your sign-in is right, but only administrators can sign in while the installation is out of service.'));
    } else if (err.status === 401) {
      showLogin(t('login.failed', 'Email address or password is not correct.'));
    } else {
      showLogin(err.message);
    }
    form.elements.password.value = '';

    return;
  }

  // The password was right but the account has a second factor: ask for the
  // code instead of reporting a failed sign-in.
  if (result.totpRequired) {
    showCodeField($('#login-totp-field'), true);
    $('#login-error').textContent = t('login.totpNeeded', 'Please enter the code from your authenticator app.');
    $('#login-error').hidden = false;
    form.elements.totp.focus();

    return;
  }

  await arriveAfterSignIn();
}

/**
 * Takes a page that has just been signed into from the sign-in screen to the
 * application: the same arrival whichever way somebody signed in.
 *
 * One function for the password, the passkey and the ticket. The passkey kept a
 * copy of these lines that described itself as "the same arrival the password
 * sign-in makes", and a third copy is how three ways in start arriving
 * differently.
 */
async function arriveAfterSignIn() {
  hideLogin();

  try {
    await refreshAll();

    // The same choice a page load makes, rather than always the first tab: signing
    // out and back in used to discard the screen somebody was working on, so the
    // only way back to it was to reload the page afterwards. Through
    // openTheStartingView rather than switchView, so the page does not call itself
    // loaded while it is still about to change screens - see the comment there.
    await openTheStartingView();

    // Here as well as on a page load, or the greeting would only ever appear to
    // somebody who reloaded after signing in - which is nobody's first sign-in.
    await greetAfterSignIn();
  } catch (err) {
    // Signed in, but something behind it would not load. Staying on the
    // application with an explanation beats being thrown back to a sign-in
    // screen that will accept the same password and do this again.
    toastFailure(err, t('msg.loadFailed', 'Could not load everything'));
  }
}

/** Whether this installation offers a sign-in with the browser's Kerberos ticket. */
let kerberosOffered = false;

/**
 * Where a tab remembers not to try a ticket by itself.
 *
 * Set by signing out, or reloading the sign-in screen would sign straight back
 * in and signing out would be something this page could not do. Set as well by
 * an attempt of its own that failed: on Windows a browser that does not trust
 * this address may answer the challenge with a password dialog of its own, and
 * one of those on every reload would be all the sign-in screen did. A ticket
 * sign-in that works clears it. sessionStorage, so it is this tab's and ends
 * with it.
 */
const KERBEROS_HELD_BACK_KEY = 'qubitdesk.kerberos.heldBack';

/** Whether the page may try the ticket before anybody asks it to. */
function mayTryKerberosUnasked() {
  try {
    return window.sessionStorage.getItem(KERBEROS_HELD_BACK_KEY) === null;
  } catch {
    // Without storage a sign-out could not be remembered past a reload, so the
    // page would sign straight back in. The button still works.
    return false;
  }
}

function holdKerberosBack() {
  try {
    window.sessionStorage.setItem(KERBEROS_HELD_BACK_KEY, '1');
  } catch {
    // Nothing to remember it in; mayTryKerberosUnasked already says no.
  }
}

function letKerberosTryAgain() {
  try {
    window.sessionStorage.removeItem(KERBEROS_HELD_BACK_KEY);
  } catch {
    // Nothing was stored, so nothing is held back by it.
  }
}

/**
 * Asks the server whether to offer a sign-in with the browser's ticket.
 *
 * Offered only where one can succeed - a keytab was read and a directory is
 * configured - so a browser is never sent the Negotiate challenge by an
 * installation that could do nothing with the answer.
 */
async function loadKerberosSupport() {
  try {
    kerberosOffered = Boolean((await api('/auth/kerberos'))?.available);
  } catch {
    kerberosOffered = false;
  }

  $('#login-kerberos').hidden = !kerberosOffered;
}

/**
 * Signs in with the browser's Kerberos ticket.
 *
 * The browser does the work. The POST is answered with the Negotiate
 * challenge, a browser that trusts this address and holds a ticket sends the
 * same request again with it, and one that does not keeps the 401 - which
 * cannot be told apart from here from a ticket the server refused, and does not
 * need to be.
 *
 * quietly is the attempt the page makes by itself when it opens: a failure says
 * nothing, because the form is the answer, and holds the ticket back for the
 * rest of the tab. Asked for with the button, a failure is said.
 */
async function signInWithKerberos({ quietly = false, totp = '' } = {}) {
  let result;

  try {
    result = await api('/auth/kerberos', {
      method: 'POST',
      body: JSON.stringify(totp ? { totp } : {}),
    });
  } catch (err) {
    if (quietly) {
      holdKerberosBack();

      return;
    }

    let message = err.message;

    if (err.status === 401) {
      message = totp
        ? t('kerberos.codeFailed', 'The sign-in was not accepted. Please check the code.')
        : t('kerberos.failed', 'Single sign-on did not work: the browser presented no ticket this installation accepts, or the directory does not know the account.');
    }

    showLogin(message);

    if (totp) {
      const field = $('#form-login').elements.totp;
      field.value = '';
      field.focus();
    }

    return;
  }

  // The ticket was good and the account has a second factor: the ticket stands in
  // for the password and for nothing else.
  if (result?.totpRequired) {
    askForTheCodeAfterKerberos();

    return;
  }

  letKerberosTryAgain();
  await arriveAfterSignIn();
}

/**
 * Turns the sign-in form into the second step of a ticket sign-in: the code, and
 * nowhere to type an address or a password.
 *
 * The same form rather than a second one, so the band, the language and the
 * button stay where they are; what changes is where it is sent, which
 * submitLogin reads off data-via. The address and the password are put away
 * and stop being required - a hidden field that is still required cannot be
 * submitted past, and the form would silently do nothing.
 */
function askForTheCodeAfterKerberos() {
  const form = $('#form-login');

  form.dataset.via = 'ticket';

  for (const name of ['email', 'password']) {
    form.elements[name].required = false;
    form.elements[name].closest('label').hidden = true;
  }

  showCodeField($('#login-totp-field'), true);
  $('#login-kerberos').hidden = true;
  $('#login-passkey').hidden = true;
  $('#login-kerberos-leave').hidden = false;

  const error = $('#login-error');
  error.textContent = t('login.totpNeeded', 'Please enter the code from your authenticator app.');
  error.hidden = false;

  form.elements.totp.focus();
}

/**
 * Puts the sign-in form back to asking for an address and a password.
 *
 * From the button, and from hideLogin, so a form left asking for a ticket's code
 * is not what the next person to sign in on this page finds.
 */
function backToThePasswordForm() {
  const form = $('#form-login');

  delete form.dataset.via;

  for (const name of ['email', 'password']) {
    form.elements[name].required = true;
    form.elements[name].closest('label').hidden = false;
  }

  form.elements.totp.value = '';
  showCodeField($('#login-totp-field'), false);
  $('#login-kerberos').hidden = !kerberosOffered;
  $('#login-passkey').hidden = !passkeysAvailable;
  $('#login-kerberos-leave').hidden = true;
  $('#login-error').hidden = true;
}

/** The two buttons a ticket sign-in adds to the form. */
function wireKerberosSignIn() {
  $('#login-kerberos').addEventListener('click', () => signInWithKerberos());
  $('#login-kerberos-leave').addEventListener('click', backToThePasswordForm);
}

/**
 * Puts the screen back to how it looks for somebody who has never been here.
 *
 * Appearance is chosen per device, which is right while somebody is using it and
 * wrong the moment they leave: the next person at that machine got the last
 * one's dark mode, on a screen that has nothing else of theirs on it. Back to
 * following the time of day, which is what a fresh browser does.
 *
 * What is not cleared, because none of it can reach anybody else: the screen
 * each account was last on, whether it has been greeted, and which release it
 * has dismissed - all three stored against that account's own id - and the
 * instance's own name and mark, which belong to the installation rather than to
 * a person.
 */
function forgetTheLastAppearance() {
  // Through the same function the picker uses, so there is one place that knows
  // what choosing an appearance means: it clears the stored choice and applies
  // the automatic one at once, rather than at the next load.
  setThemePreference('auto');

  const picker = $('#theme-picker');
  if (picker) picker.value = 'auto';

  // And the language switcher, which is a per-account setting and was left
  // showing the account that has gone. It sits behind the sign-in screen, so
  // nobody was looking at a control that disagreed with the page - but it is a
  // control that disagreed with the page, and the next thing it does is be
  // right for somebody else.
  const language = $('#language-picker');
  if (language) language.value = activeLanguage();

}

/**
 * Drops everything on screen and in hand that belonged to whoever just left.
 *
 * Three things survived a sign-out, and the last is the one that matters.
 *
 * The address bar keeps the screen somebody was on - writeTheAddress writes it there
 * so a reload comes back to the same place and a link can be sent to somebody.
 * Nothing cleared it, and the starting view prefers the address bar over the
 * screen this account was last on, so signing in as somebody else landed on the
 * previous person's screen. Signing in as the *same* account hid it, because
 * both answers agreed.
 *
 * The screen itself stood on under the sign-in form, and the next account's loaders
 * took it for the one on show: the ticket list wrote its own address over that of the
 * ticket somebody had been sent and had typed there, and they landed on the list. So
 * none is on show until openTheStartingView shows one, as on a page just loaded.
 *
 * And the tables kept their rows. Every loader begins by checking a right and
 * returning if it is absent, which is correct for loading and wrong for what was
 * already loaded: an ordinary account signing in after an administrator found
 * loadUsers returning at once and the administrator's list of accounts still in
 * the document underneath a tab that is merely hidden. The API never answered
 * them anything - the rows were already there.
 *
 * So all of it is cleared here rather than at the next sign-in. Sign-out is the
 * moment this stops being anybody's data, and leaving it to the next arrival
 * means it sits on the sign-in screen in the meantime.
 */
function forgetTheLastAccount() {
  forgetTheAddress();
  $$('.view').forEach((view) => { view.hidden = true; });

  cache.users = [];
  cache.roles = [];
  cache.permissions = [];
  cache.queues = [];
  cache.ticketQueues = [];
  cache.states = [];
  cache.ticketStates = [];
  cache.priorities = [];
  cache.types = [];
  cache.dynamicFields = [];
  cache.found = {};
  cache.sysconfig = [];
  cache.calendars = [];
  cache.levels = [];
  cache.macros = [];
  cache.macroSteps = [];
  cache.stepChoices = filterChoicesOf(null);
  cache.plans = [];
  cache.planEvents = [];
  cache.jobs = [];
  cache.notifying = notifyingNothing();
  cache.templates = [];
  cache.templateQueues = [];
  cache.ticketTemplates = [];
  cache.systemAddresses = [];
  cache.systemAddressQueues = [];
  cache.widgets = [];
  cache.widgetSearches = [];
  widgetsDrawn = '';
  $('#overview-widgets')?.replaceChildren();
  cache.queueSenders = [];
  cache.mailboxes = [];
  cache.mailboxQueues = [];
  cache.mailFilters = [];
  cache.mailOAuthProfiles = [];
  cache.mailFilterLists = { queues: [], states: [], priorities: [], types: [], accounts: [], levels: [] };
  cache.faqCategories = [];
  cache.faqCounted = [];
  forgetTheFAQ();
  forgetThePortal();
  generalCatalogClasses = [];
  resetGeneralCatalogForm();
  ciClasses = [];
  $('#form-classdef').reset();
  $('#table-classdef-versions tbody').replaceChildren();
  searchChosen = '';
  forgetTheAssets();
  forgetTheCustomers();
  forgetTheTicketList();
  forgetTheTicketSearch();
  forgetTheTicketCounters();
  // And the overview and the statistics, which count the last account's work and
  // name its queues.
  cache.overviewDays = [];
  reportShown = null;
  for (const drawn of ['#overview-tiles', '#table-overview-queues tbody', '#overview-chart',
    '#table-overview-days tbody', '#report-tiles', '#report-chart', '#table-report-days tbody',
    '#table-report-rows tbody']) {
    $(drawn).replaceChildren();
  }
  Object.keys(itsmChangeLists).forEach((list) => { itsmChangeLists[list] = []; });
  closeItsmChange();
  $('#form-itsmchange-filter').reset();
  closePublishedFAQ('portal');
  $('#form-portal-faq').reset();
  $('#portal-faq-list').replaceChildren();
  publishedCategories.portal = [];
  forgetWhatWasTold();

  // Emptied rather than left to the next render, which may never come: a table
  // whose loader returns early keeps whatever it last held.
  //
  // The ones a loader fills, which are the ones named by an id. Every table went
  // before, and one of them is not data at all: the legend under Appearance that
  // lists what may be written in a banner is part of the markup, filled by
  // nobody, and once emptied it stayed empty for the rest of the session - a
  // heading and a closing sentence with the six lines they explain gone from
  // between them.
  for (const body of $$('table[id] tbody')) body.replaceChildren();

  // And the lists, which are not tables and were left standing: a loader that
  // returns at its first line when the right is absent leaves the last person's
  // choices in every list it filled.
  //
  // Only the ones a loader filled, by the mark fillSelect leaves. The rule is the
  // same one the tables above are chosen by, and for the same reason - the legend
  // under Appearance was emptied once by a sweep that took everything, and stayed
  // empty for the rest of the session.
  for (const list of $$('select[data-filled]')) {
    list.replaceChildren();
    delete list.dataset.filled;
  }

  // The selection bars belong to those rows and would otherwise stand over an
  // empty table offering to delete three things.
  for (const bar of $$('.bulk-bar')) bar.remove();

  // And the long tables' searches, filters and pages, with the counts beside
  // them: "1-25 of 312" is how much the last account had - and what was folded
  // out in them, or is on its way to be.
  forgetPagers();
  forgetWhatIsOut();

  // And the loads of a list still on their way, which whoever signed out asked
  // for: no answer to one is drawn into the lists just emptied.
  signOuts += 1;

  // And the ticket that was open, which is neither.
  forgetTheOpenTicket();

  // And an enrolment somebody was half way through. The panel holds a shared
  // secret, the otpauth URI that carries it together with the account's address,
  // and a QR code encoding both - and the code says twice that none of them may
  // hang about: renderTOTPState clears them because "the code encodes the secret,
  // so it must not survive the enrolment it belongs to", and switchView calls it
  // on the way out of Settings because an enrolment "has no business sitting on a
  // screen somebody has walked away from".
  //
  // Signing out is the strongest form of walking away and was the one way out
  // that did not call it. The next sign-in clears it through loadMe, so what was
  // left was the window in between: the sign-in form, with somebody's second
  // factor in the document behind it.
  renderTOTPState();

  // And a token's value, for the same reason and with more at stake: this one is
  // a working credential rather than an enrolment nobody finished.
  forgetTheTokenValue();

  // And the installation's address as a code, so that no code outlives a session.
  forgetTheAndroidCode();

  // And what the provider card said about the account's link.
  forgetTheOpenIDLink();

  // And any password left showing. The forms are reset on the way out, which
  // takes the value and leaves the box a text field - so the next person types
  // theirs into one that shows it.
  hideEveryRevealedPassword();

  // And the greeting, which names whoever it greeted and is drawn again only
  // when somebody arrives on it.
  $('#welcome-title').textContent = '';
  // And the tiles that said how the installation stood for whoever ran it, and
  // where that account had put them.
  forgetTheGlance();

  // And the picture the bar showed the last account by.
  forgetTheAccountPicture();

  // And each form's own reset, which resetting the form does not reach: a hidden
  // field keeps its value through one, so a form left correcting a record kept
  // the record's id under its "edit" heading - and an administrator filling it in
  // to add somebody changed the account their predecessor had open. Every form
  // holding a hidden id, which is how the sign-out case finds them; after the
  // caches and the account are gone, because some of them draw from those.
  resetUserForm();
  resetRoleForm();
  resetQueueForm();
  for (const kind of Object.keys(CATALOGS)) resetCatalogForm(kind);
  resetSysConfigForm();
  resetCalendarForm();
  resetSlaForm();
  resetMacroForm();
  resetPlanForm();
  resetJobForm();
  resetNotificationForm();
  resetTemplateForm();
  resetSystemAddressForm();
  resetWidgetForm();
  resetMailboxForm();
  resetFAQCategoryForm();
  resetTicketForm();

  // And any window still open over the screen, by its own way out. The account's
  // and the role's forms close theirs with their resets above, and the second
  // factor closes its own on the way out as well; the access window had nothing
  // to close it. Hidden with the overlays, it stayed counted as open, and a
  // window counted as open is not opened again - the next press of Access, on any
  // row, showed nothing.
  for (const { giveUp } of [...formPopups.values()]) giveUp();

  // And the imports this account had checked. The cards are not forms, so the
  // reset of every form never reached the file, the verdict or the button that
  // writes it.
  forgetEveryImport();

  // And what the installation's cards said they found for this account: a
  // connection test's verdict and a directory preview's counts. The next
  // account's load fills the fields with the running connection, and the line
  // under them went on saying what the last account's typed one had answered - a
  // file "not there yet", under the database the installation runs on.
  for (const said of $$('#datasource-test-result, #ldap-test-result, #openid-test-result, #sync-status')) {
    said.replaceChildren();
    said.className = 'muted';
  }

  $('#sync-result').hidden = true;

  // Last, after the tables are emptied: the sign-out applies the language next,
  // and every draw still registered would put its account's rows back.
  forgetEveryRedraw();
}

/**
 * Whether a session is already being ended, so one ending is not started by the
 * failures it causes.
 */
let endingTheSession = false;

/**
 * Tells the server the session is over, and says nothing if it cannot.
 *
 * Its own function because two things end a session from this side and only one
 * of them is a person pressing a button: the other is maintenance mode turning
 * an account away, which happens inside a failed request and must not wait for
 * this one to answer before the screen changes.
 */
async function endTheSessionQuietly() {
  try {
    await api('/auth/logout', { method: 'POST' });
  } catch {
    // Even a failed call should drop the client back to the sign-in screen.
  }
}

async function doLogout() {
  // While the session still is one: the installation is told with it.
  await forgetThisBrowsersPush();
  await endTheSessionQuietly();

  // Somebody who signs out means it: a reload of the sign-in screen must not
  // sign them straight back in with the ticket. Here rather than wherever a
  // session ends, because a session the server ended is not a choice anybody
  // made.
  holdKerberosBack();

  handBackTheScreen();
}

/**
 * Puts the page back the way somebody who is not signed in should find it.
 *
 * Everything doLogout did after telling the server, which is everything that has
 * to happen when a session ends for any reason. It ends for two: somebody presses
 * the button, or the server stops accepting the cookie - a lifetime that ran out,
 * an idle timeout, an administrator ending the session, a password changed
 * elsewhere.
 *
 * One function for both, because the second used to do none of it. An expired
 * session left the whole interface standing: every screen still drawn, every
 * poller still asking, the previous account's name in the corner - and a red
 * notice, once per click, saying to sign in again on a screen with nowhere to do
 * it.
 */
function handBackTheScreen(message) {
  // Before the state is cleared: both pollers ask with the session that is
  // about to end, and a timer left running would keep asking with none and
  // paint the screen with authentication failures. The announcement stream goes
  // the same way - the server turns an unauthenticated one away, and EventSource
  // would keep reopening it.
  stopLogPolling();
  stopPermissionPolling();
  stopAnnouncements();
  stopReleaseWatch();

  // And the walk through, which is not a timer but outlives the session in the
  // same way and costs more when it does. It seals the page on purpose - a
  // blocker over the viewport and inert on every one of the body's children -
  // and sealThePage(false) is reached from endTour alone. So a session ending
  // underneath it left the sign-in screen dimmed and inert, with a bubble over
  // it describing a step of the account that had gone.
  //
  // Reachable without anybody doing anything: a poll answered with 401 after a
  // right is withdrawn, or maintenance mode turning on. The way out is the
  // tour's own bubble, which is spared from the seal - and the tour is what an
  // account meets on its first sign-in, so the person most likely to be in it is
  // the one least likely to work that out.
  //
  // Put away rather than ended: this walk was interrupted, and recording it as
  // seen would spend the one time it is offered on a session that stopped.
  putTheTourAway();

  // And anything else painted over the whole page. There are three - the crop
  // editor, the restart wait and the setup wizard - each fixed at inset 0 over
  // everything, and each taken down by its own flow rather than on the way out.
  // The wizard is the one that comes up by itself, and the worst to be stuck
  // behind: its dismiss button asks the server to complete the setup, which a
  // session that has ended cannot do, so the answer is an error inside the
  // overlay and the sign-in screen stays out of reach until the page is loaded
  // again.
  //
  // The restart overlay is deliberately left standing by settleAfterRestart,
  // and this does not reach that case: a restarting server fails requests at the
  // socket rather than answering 401, so nothing hands the screen back while it
  // is up. If anything ever did, the session would be genuinely gone and putting
  // the sign-in screen within reach is the right answer anyway.
  //
  // A question is an overlay too, and one hidden here stayed: in the document
  // with whatever had been typed into it, and with its Escape still listened for,
  // so the next account's first Escape answered the last account's question and
  // its caller went on under somebody else. Withdrawn, it is answered no, which
  // every caller takes as a cancel.
  for (const withdraw of [...openWindows]) withdraw();
  closePDFs();
  for (const overlay of $$('.overlay')) overlay.hidden = true;
  for (const history of $$('.history-overlay')) history.remove();

  // And the notices in the corner, which belong to the session they were raised
  // in. One lingers for up to twenty seconds and the stack sits above the sign-in
  // screen on purpose, so whoever signed in next at the same desk read the last
  // account's "Password changed", or a failure with that account's detail folded
  // under it. The reason a session ends is said on the sign-in form instead.
  $('#toast')?.replaceChildren();

  // And the notice those two could have put up. It is about what the account
  // that is leaving may do, and it must not be waiting for whoever signs in at
  // the same desk next.
  hideRightsChanged();

  // The screen goes back to being nobody's, which is what lets showLogin put it
  // up again at the end of this.
  handedToASession = false;

  // And the unfinished forms, which belong to whoever typed them.
  //
  // Both halves, because they are two places. forgetEveryDraft empties the
  // store a reload would be restored from; the boxes on screen are the other
  // one, and they keep what was typed into them until something says otherwise.
  // Nothing did - so signing out and letting somebody else sign in at the same
  // desk left them looking at a card still holding the previous person's
  // half-written database connection.
  //
  // Reset rather than emptied: a form goes back to what the markup says, which
  // is what somebody arriving at it should find.
  forgetEveryDraft();

  for (const form of $$('form')) form.reset();

  // And what this installation is waiting to restart into, which is the
  // administration of the installation and none of the next person's business.
  // It is a banner now rather than a card behind a permission-checked tab, so
  // nothing else would take it off the screen.
  const restart = $('#restart-banner');
  if (restart) restart.hidden = true;

  me = { user: null, permissions: [], authEnabled: true };

  forgetTheLastAccount();
  forgetTheLastAppearance();

  // And the news that belonged to whoever just left. checkForRelease takes it
  // down on its next answer, but the next answer is a request away and the
  // screen is here now - so somebody signing in behind an administrator would
  // see it for as long as that takes.
  hideReleaseBanner();

  // The screen belongs to nobody now, so it stops speaking the language of
  // whoever just left. activeLanguage() falls back to the browser once me.user
  // is gone, but nothing was re-rendering with it - so signing out of a German
  // account left an English browser looking at a German sign-in form.
  applyLanguage(activeLanguage());

  // And it stops holding their address. The fields keep their values across a
  // sign-out otherwise, which on a shared machine hands the next person the
  // last one's name.
  $('#form-login').reset();
  showCodeField($('#login-totp-field'), false);

  // Asked again rather than kept from when the page opened: a provider an
  // administrator configured since is otherwise missing from the form until
  // somebody reloads it. Not awaited - the button appears when the answer does.
  loadOpenIDOffer();

  showLogin(message);
}

// ------------------------------------------------------------- two-factor

/**
 * Shows a field for a second factor's code or puts it away, and with it whether
 * its form asks for one: a field that is hidden and still required stops its
 * form without a word, and one that is shown and not required lets an empty
 * code through to be called wrong by the server.
 */
function showCodeField(label, shown) {
  label.hidden = !shown;

  const field = label.querySelector('input');
  if (field) field.required = shown;
}

function renderTOTPState() {
  const enabled = me.user?.totpEnabled ?? false;

  $('#totp-state').textContent = enabled
    ? t('totp.on', 'Two-factor authentication is enabled.')
    : t('totp.off', 'Two-factor authentication is not enabled.');

  $('#totp-begin').hidden = enabled;
  $('#totp-disable').hidden = !enabled;
  $('#totp-confirm').hidden = true;
  $('#totp-cancel').hidden = true;
  $('#totp-setup').hidden = true;

  // The code encodes the secret, so it must not survive the enrolment it belongs
  // to - neither on screen nor in the markup.
  const qr = $('#totp-qr');
  qr.hidden = true;
  qr.removeAttribute('src');
  stopRedrawing('totpCode');
  $('#totp-secret').textContent = '';
  $('#totp-uri').textContent = '';
  // Disabling also needs a current code, so the field stays visible for it.
  showCodeField($('#totp-code-field'), enabled);

  // And the setup is over, however it ended: its window goes with it.
  closeFormPopup($('#totp-card'));
}

function wireTOTP() {
  $('#totp-begin').addEventListener('click', () => mutate(async () => {
    const setup = await api('/me/totp', { method: 'POST' });
    $('#totp-secret').textContent = setup.secret;
    $('#totp-uri').textContent = setup.uri;

    // The picture is the ordinary way in, and the typed key stands beside it for a
    // machine with no camera, and for when a code will not scan.
    const qr = $('#totp-qr');
    qr.hidden = !setup.qr;
    redrawable('totpCode', () => {
      qr.alt = setup.qr ? t('totp.qrAlt', 'QR code for your authenticator app') : '';
    });
    if (setup.qr) qr.src = setup.qr;

    // Open again for every enrolment, as every fold starts: it was folded away
    // behind the picture until the maintainer asked on 2026-12-04 for every fold
    // to start open, and a reader may have folded it during the last one.
    $('#totp-manual').open = true;

    $('#totp-setup').hidden = false;
    showCodeField($('#totp-code-field'), true);
    $('#totp-confirm').hidden = false;
    $('#totp-cancel').hidden = false;
    $('#totp-begin').hidden = true;

    // In a window of its own, as a new token's value is: a code to scan once,
    // which then has nothing left to say on the card - asked for by the
    // maintainer on 2026-12-01.
    openFormPopup($('#totp-card'), renderTOTPState);
    $('#totp-code').focus();
  }, null, null));

  $('#totp-cancel').addEventListener('click', renderTOTPState);

  // Reached only once the browser has held the code to its rule. Which of the two
  // is meant is the account's to say rather than the button's: Enter in the field
  // presses the form's first button, and that is Confirm, hidden or not.
  $('#form-totp').addEventListener('submit', (event) => {
    event.preventDefault();

    const code = $('#totp-code').value.trim();

    if (me.user?.totpEnabled) {
      mutate(() => api(`/me/totp?code=${encodeURIComponent(code)}`, { method: 'DELETE' }),
        t('totp.disabled', 'Two-factor authentication disabled'),
        async () => { $('#totp-code').value = ''; await refreshAll(); });

      return;
    }

    mutate(() => api('/me/totp', { method: 'PUT', body: JSON.stringify({ code }) }),
      t('totp.enabled', 'Two-factor authentication enabled'),
      async () => {
        $('#totp-code').value = '';
        await refreshAll();

        // Finished, so drawn from the account now - which the reload left alone.
        renderTOTPState();
      });
  });
}

async function loadLanguages() {
  const languages = (await api('/languages'))?.languages ?? [FALLBACK_LANGUAGE];
  const picker = $('#language-picker');

  // A choice waiting for its card to be saved stays, as every loader leaves a
  // form somebody is filling in.
  const waiting = beingEdited(picker.form) && languages.includes(picker.value) ? picker.value : '';

  picker.replaceChildren();
  for (const language of languages) {
    picker.append(el('option', { value: language, text: language.toUpperCase() }));
  }

  // What is actually on screen, whether that came from the account or from the
  // browser.
  //
  // ?? was the wrong test: it steps aside for null and undefined and not for the
  // empty string, and an account that has stored no language has exactly the
  // empty string. So the picker was set to a value no option carries, and a
  // select given one of those shows nothing - a blank control on the topbar of
  // every account that had never chosen, which reads as a language that could
  // not be worked out rather than one that simply was not stored.
  picker.value = waiting || me.user?.language || activeLanguage();
}

// ------------------------------------------------------------- guided tour

/**
 * The tour, in the order someone meets the application.
 *
 * Each step names a real selector rather than describing a control in prose,
 * so a step whose target has been removed can be detected and dropped instead
 * of pointing at nothing. `view` switches to the tab first, because explaining
 * a card on one screen while another is showing helps nobody.
 *
 * `permission` keeps the tour honest about what this person can actually do:
 * a user has no Roles tab, and a tour that mentions one is a tour that
 * lies.
 */
const TOUR_STEPS = [
  {
    target: '#app-title',
    view: null,
    title: () => t('tour.welcome.title', 'The way back'),
    text: () => t('tour.welcome.text',
      'The title takes you to the welcome screen from wherever you are, and the welcome '
      + 'screen can start this walk again.'),
  },
  {
    target: '#dock',
    view: null,
    media: '(max-width: 900px)',
    title: () => t('tour.dock.title', 'Everything lives down here'),
    text: () => t('tour.dock.text',
      'The places you use most are one press away, and More holds every other place. '
      + 'You only see the ones your roles allow.'),
  },
  {
    target: '#tabs',
    view: null,
    media: '(min-width: 901px)',
    title: () => t('tour.nav.title', 'The places to go'),
    text: () => t('tour.nav.text',
      'These are the places the work is done in, each as an icon that says its name when you '
      + 'point at it - or for good, with the button at the foot. You only see the ones your '
      + 'roles allow.'),
  },
  {
    target: '#bar-lists',
    view: null,
    permission: 'tickets:read',
    title: () => t('tour.counters.title', 'Your searches and your tickets'),
    text: () => t('tour.counters.text',
      'The star holds the searches you kept and those shared with you. Beside it stands how many tickets '
      + 'you work on, watch and hold locked; the small number on one says in how many of them something '
      + 'new was written. Each opens its tickets from whatever screen you are on.'),
  },
  {
    target: '#told',
    view: null,
    title: () => t('tour.bell.title', 'What is new for you'),
    text: () => t('tour.bell.text',
      'The bell says how much you were told and have not read, and holds the latest of it. It turns '
      + 'red for an email that was not sent and for whatever broke on this page.'),
  },
  {
    target: '#form-quick-search',
    view: null,
    media: '(min-width: 901px)',
    permission: 'tickets:read,assets:read,customers:read,faq:read,changes:read',
    title: () => t('tour.search.title', 'Look for anything from anywhere'),
    text: () => t('tour.search.text',
      'Type a word and press Enter. The mark at the start of the field says what it looks through, '
      + 'and changes it. A whole ticket number opens the ticket at once.'),
  },
  {
    target: '#create',
    view: null,
    permission: 'tickets:create,assets:write,customers:write,faq:write,changes:write',
    title: () => t('tour.create.title', 'Begin a record from anywhere'),
    text: () => t('tour.create.text',
      'The plus begins a record of the place you are at, and a ticket everywhere else. The arrow '
      + 'beside it holds every other record you may make; on a telephone the plus itself opens '
      + 'that choice.'),
  },
  {
    target: '#settings-areas',
    view: 'administration',
    permission: 'settings:manage,users:read,roles:read,queues:write,communication:write,textmodules:write,automation:write,catalog:write,faqcategories:write',
    title: () => t('tour.settingsAreas.title', 'Setting the installation up'),
    text: () => t('tour.settingsAreas.text',
      "Settings, in your account's menu, holds everything that sets the installation up - the "
      + 'system, the people and their roles, how tickets are sorted, the mail, the automation, what an '
      + 'asset holds and where the FAQ is filed - each an area of its own. You only see the areas your roles '
      + 'allow.'),
  },
  {
    target: '#user-new',
    view: 'users',
    permission: 'users:write',
    title: () => t('tour.users.title', 'The people who work here'),
    text: () => t('tour.users.text',
      'Add an account and tick the roles it holds, in the window "+ New user" opens; what they allow '
      + 'adds up. An agent works on tickets, a customer reaches the portal and nothing else.'),
  },
  {
    target: '#table-users',
    view: 'users',
    permission: 'users:read',
    title: () => t('tour.userTable.title', 'Who is here, and what they may do'),
    text: () => t('tour.userTable.text',
      'The menu beside a name holds what can be done with an account: change it and the roles it '
      + 'holds, reset a forgotten password, remove a second factor lost with a phone, and take it '
      + 'out of use. The built-in administrator is the exception: it cannot be deleted and keeps a '
      + 'role that administers, because it is the way back in.'),
  },
  {
    target: '#role-new',
    view: 'roles',
    permission: 'roles:write',
    title: () => t('tour.roles.title', 'Roles decide what is possible'),
    text: () => t('tour.roles.text',
      'A role is a set of rights, and each one is enforced by real code rather than by a '
      + 'hidden button. "+ New role" opens one to tick what it may do; every account holding a '
      + 'role changes with it.'),
  },
  {
    target: '#overview-tabs',
    view: 'overview',
    permission: 'reports:read',
    title: () => t('tour.overviewTabs.title', 'Home, on two tabs'),
    text: () => t('tour.overviewTabs.text',
      'At a glance shows your work and what waits in your teams today; the statistics count any span of days. '
      + 'The walk opens each as it gets there.'),
  },
  {
    target: '#overview-widgets-card',
    view: 'overview',
    permission: 'tickets:read',
    title: () => t('tour.widgets.title', 'Your own widgets'),
    text: () => t('tour.widgets.text',
      'Put what a saved search finds here - yours, or one another agent shares - as a count, a list or a chart. '
      + 'It is asked again whenever tickets change, and every so often as well where you say so.'),
  },
  {
    target: '#overview-mine-card',
    view: 'overview',
    permission: 'tickets:read',
    title: () => t('tour.overviewMine.title', 'Your work at a glance'),
    text: () => t('tour.overviewMine.text',
      'What is yours and still to do, what you answer for, what you watch and what is overdue in your teams. '
      + 'Each number opens the tickets it counts.'),
  },
  {
    target: '#overview-queues-card',
    view: 'overview',
    permission: 'tickets:read',
    title: () => t('tour.overviewQueues.title', 'What waits in each team'),
    text: () => t('tour.overviewQueues.text',
      'Every team you reach, with what is new, being worked on, waiting and overdue in it. '
      + 'A team\'s name opens its tickets.'),
  },
  {
    target: '#overview-days-card',
    view: 'overview',
    permission: 'tickets:read',
    title: () => t('tour.overviewDays.title', 'Whether the work is kept up with'),
    text: () => t('tour.overviewDays.text',
      'The tickets opened and finished on each of the last fourteen days. Point at a day for its numbers, '
      + 'or read them all as a table beneath.'),
  },
  {
    target: '#report-card',
    view: 'overview',
    permission: 'reports:read',
    title: () => t('tour.reportSpan.title', 'Statistics over a span'),
    text: () => t('tour.reportSpan.text',
      'Choose a span of days and what to count by. The figures say how many tickets were opened and finished in it, '
      + 'how many first responses and solutions came in time, and how long they took.'),
  },
  {
    target: '#report-days-card',
    view: 'overview',
    permission: 'reports:read',
    title: () => t('tour.reportDays.title', 'The span as columns'),
    text: () => t('tour.reportDays.text',
      'The tickets opened and finished in the span, by day - by week or by month over a longer one. '
      + 'Point at a column for its numbers, or read them as a table beneath.'),
  },
  {
    target: '#report-rows-card',
    view: 'overview',
    permission: 'reports:read',
    title: () => t('tour.reportRows.title', 'Broken down by what you chose'),
    text: () => t('tour.reportRows.text',
      'The same figures for each team, priority, type, owner, organisation or SLA the span\'s tickets carry.'),
  },
  {
    target: '#ticket-teams-card',
    view: 'tickets',
    permission: 'tickets:read',
    title: () => t('tour.ticketTeams.title', 'What stands in each team'),
    text: () => t('tour.ticketTeams.text',
      'Press a team to see its tickets. The numbers beside it say how many of those still to do are free '
      + 'and how many there are. The list opens with the teams you follow. The button before the search puts the '
      + 'column away.'),
  },
  {
    target: '#ticket-saved-card',
    view: 'tickets',
    permission: 'tickets:read',
    title: () => t('tour.savedSearches.title', 'Searches you come back to'),
    text: () => t('tour.savedSearches.text',
      'Every search you kept under a name, and those other agents share, one press away. Behind the ⋯ of one '
      + 'of your own you rename, share or delete it.'),
  },
  {
    target: '#ticket-search-card',
    view: 'tickets',
    permission: 'tickets:read',
    title: () => t('tour.ticketSearch.title', 'Finding any ticket'),
    text: () => t('tour.ticketSearch.text',
      'Look for a number, or for words from a title or an article, in finished tickets as well: in the team marked '
      + 'beside the list, or in every one. More criteria narrow the list as you choose them, and what it shows is '
      + 'kept there as a search under a name.'),
  },
  {
    target: '#ticket-list-card',
    view: 'tickets',
    permission: 'tickets:read',
    title: () => t('tour.tickets.title', 'The tickets of your teams'),
    text: () => t('tour.tickets.text',
      'The tickets you asked for, the newest first; a heading sorts them otherwise. Press one to read what was '
      + 'written in it, write in it, and see what happened to it.'),
  },
  {
    target: '#form-ticket',
    view: 'tickets',
    record: 'new',
    permission: 'tickets:create',
    offered: () => teamsToOpenIn().length > 0,
    title: () => t('tour.openTicket.title', 'Opening a ticket'),
    text: () => t('tour.openTicket.text',
      'The plus at the top leads here from every screen. A title, the team it goes to and what was said - '
      + 'the rest starts as the installation ships it. A ticket is corrected in the same form.'),
  },
  {
    target: '#organisation-card',
    view: 'customers',
    permission: 'customers:read',
    title: () => t('tour.organisations.title', 'Who tickets come from'),
    text: () => t('tour.organisations.text',
      'The companies your customers work for. Press a line to see one with its contacts, its assets and its '
      + 'tickets; that is where it is corrected and duplicated, and where a contact is added to it. One that '
      + 'contacts or tickets belong to is made invalid rather than deleted.'),
  },
  {
    target: '#contact-card',
    view: 'customers',
    permission: 'customers:read',
    title: () => t('tour.contacts.title', 'The people behind the tickets'),
    text: () => t('tour.contacts.text',
      'Press a line to see a contact with their organisations, their assets and their tickets, and to open a '
      + 'ticket for them. It is for the organisation they belong to as well, unless it says otherwise. A '
      + 'contact given portal access signs in with their address and follows their own tickets there.'),
  },
  {
    target: '#portal-list-card',
    view: 'portal',
    permission: 'portal:use',
    title: () => t('tour.portal.title', 'Your tickets'),
    text: () => t('tour.portal.text',
      'The tickets opened for you, the newest first: the open ones alone until you turn that switch off, and a word '
      + 'finds one again. Open one to read what the service desk answered and to answer it.'),
  },
  {
    target: '#portal-faq-card',
    view: 'portal',
    permission: 'portal:use',
    title: () => t('tour.portalFAQ.title', 'Answers already written'),
    text: () => t('tour.portalFAQ.text',
      'What the service desk has written down for customers, searched by words and by category. It may answer '
      + 'your question before you open a ticket.'),
  },
  {
    target: '#portal-new-card',
    view: 'portal',
    permission: 'portal:use',
    title: () => t('tour.portalNew.title', 'Something new'),
    text: () => t('tour.portalNew.text',
      'Open a ticket here: what it is about, what happened, and any files that show it.'),
  },
  {
    target: '#faq-explorer',
    view: 'faq',
    permission: 'faq:read',
    title: () => t('tour.faqExplorer.title', 'What is filed where'),
    text: () => t('tour.faqExplorer.text',
      'Press a category to see its articles, with those of every category below it; the number beside it says how '
      + 'many that is. The arrow at a line\'s end folds away what is below it, and the button before the search '
      + 'puts the column away.'),
  },
  {
    target: '#faq-search-card',
    view: 'faq',
    permission: 'faq:read',
    title: () => t('tour.faqSearch.title', 'Finding an article'),
    text: () => t('tour.faqSearch.text',
      'Look for a number or for words from an article\'s title, keywords or text: in the category marked beside the '
      + 'list, or in every one.'),
  },
  {
    target: '#faq-list-card',
    view: 'faq',
    permission: 'faq:read',
    title: () => t('tour.faq.title', 'What is known'),
    text: () => t('tour.faq.text',
      'The articles you asked for, the one changed last first. Press a line to read it. Each says who may read it: '
      + 'the staff alone, customers signed in as well, or anybody.'),
  },
  {
    target: '#form-faq-article',
    view: 'faq',
    record: 'new',
    permission: 'faq:write',
    offered: () => categoriesToFileUnder().length > 0,
    title: () => t('tour.faqArticle.title', 'Writing it down'),
    text: () => t('tour.faqArticle.text',
      'The plus at the top leads here from the FAQ. An article is for the staff alone unless you say otherwise, '
      + 'and is corrected in the same form; one that has stopped being true is made invalid, and then only those '
      + 'who write the FAQ see it.'),
  },
  {
    target: '#queue-card',
    view: 'ticketsetup',
    permission: 'queues:write',
    title: () => t('tour.queues.title', 'Where tickets go'),
    text: () => t('tour.queues.text',
      'A team is where tickets are sorted to, and each role reaches the teams it is given - to '
      + 'read their tickets, or to work in them. A role with no access does not see a team at all.'),
  },
  {
    target: '#state-card',
    view: 'ticketsetup',
    permission: 'queues:write',
    title: () => t('tour.states.title', 'Where a ticket can stand'),
    text: () => t('tour.states.text',
      'Every state has a type, and the type is what the application does with a ticket in it. '
      + 'Add the states your desk works with; the ones the application moves tickets into by '
      + 'itself ship with it and stay as they are but for their icon.'),
  },
  {
    target: '#unlock-card',
    view: 'ticketsetup',
    permission: 'queues:write',
    title: () => t('tour.unlockTypes.title', 'Where a lock runs out'),
    text: () => t('tour.unlockTypes.text',
      'The state types a team\'s unlock time frees a lock in. New and open ship with the application; switch on '
      + 'another, and a lock nobody uses runs out there too.'),
  },
  {
    target: '#priority-card',
    view: 'ticketsetup',
    permission: 'queues:write',
    title: () => t('tour.priorities.title', 'How urgent a ticket is'),
    text: () => t('tour.priorities.text',
      'Priorities are ordered by their level, 1 the most urgent. Normal is what a ticket starts '
      + 'with when nobody says otherwise.'),
  },
  {
    target: '#type-card',
    view: 'ticketsetup',
    permission: 'queues:write',
    title: () => t('tour.types.title', 'What kind of ticket it is'),
    text: () => t('tour.types.text',
      'Types are words to sort, filter and count by - nothing behaves differently by type. A '
      + 'value tickets carry is made invalid rather than deleted, here as in the two cards above.'),
  },
  {
    target: '#settings-tabs',
    view: 'settings',
    title: () => t('tour.settingsTabs.title', 'My account, by subject'),
    text: () => t('tour.settingsTabs.text',
      'Your profile, what you are told and your timezone, how you sign in, apps and tokens, and '
      + 'your data each have a tab of their own. You only see the tabs that have something for you.'),
  },
  {
    target: '#picture-card',
    view: 'settings',
    title: () => t('tour.picture.title', 'Your picture'),
    text: () => t('tour.picture.text',
      'The picture the bar shows in place of your initials. It is kept with the part you choose - '
      + 'without what your camera noted in it - so that pressing the preview chooses another part '
      + 'at any time. Only you see it.'),
  },
  {
    target: '#appearance-card',
    view: 'settings',
    title: () => t('tour.appearance.title', 'Light or dark, and your language'),
    text: () => t('tour.appearance.text',
      'How the screen looks and which language it speaks. Both are kept with your account, '
      + 'so every device you sign in on follows them.'),
  },
  {
    target: '#form-my-timezone',
    view: 'settings',
    title: () => t('tour.myZone.title', 'Your timezone'),
    text: () => t('tour.myZone.text',
      'Moments are written in it for you: when a ticket arrived, when a deadline falls. It is '
      + 'taken from your browser the first time you sign in, and this is where you disagree '
      + 'with that.'),
  },
  {
    target: '#notify-card',
    view: 'settings',
    title: () => t('tour.notify.title', 'Being told'),
    text: () => t('tour.notify.text',
      'What happens to your tickets is said on the screen while a page is open. Here this '
      + 'browser can say it as a notification as well, and receive it while it is closed '
      + 'where the installation allows that.'),
  },
  {
    target: '#form-out-of-office',
    view: 'settings',
    title: () => t('tour.away.title', 'Out of office'),
    text: () => t('tour.away.text',
      'The days you are away and the colleague who covers for you meanwhile - entered '
      + 'ahead of a holiday, and taken back if you are back early.'),
  },
  {
    target: '#told-card',
    view: 'settings',
    permission: 'tickets:read',
    title: () => t('tour.told.title', 'Everything you were told'),
    text: () => t('tour.told.text',
      'The bell holds the latest of it, and this card everything the notifications told you about '
      + 'the tickets around you. Opening a ticket reads what you were told about it.'),
  },
  {
    target: '#form-password',
    view: 'settings',
    title: () => t('tour.password.title', 'Your password'),
    text: () => t('tour.password.text',
      'Changing it ends every other session but this one. An account that signs in through '
      + 'the directory has no password here to change.'),
  },
  {
    target: '#totp-card',
    view: 'settings',
    title: () => t('tour.totp.title', 'A second factor'),
    text: () => t('tour.totp.text',
      'A code from an authenticator app, set up by scanning a QR code - or by typing the '
      + 'secret, where scanning is not an option. Lost with a phone, it is removed by an '
      + 'administrator, and you set it up again.'),
  },
  {
    target: '#passkey-card',
    view: 'settings',
    title: () => t('tour.passkey.title', 'Signing in without a password'),

    // Where the card says why it offers none, the tour says the same rather than
    // describing a form that is not there.
    text: () => passkeysWithheldBecause() || t('tour.passkey.text',
      'A passkey stays on this device and unlocks with whatever already unlocks it. You '
      + 'can register several, one per device.'),
  },
  {
    target: '#openid-card',
    view: 'settings',
    title: () => t('tour.openid.title', 'Signing in through your organisation'),
    text: () => t('tour.openid.text',
      'Link your account to your organisation\'s sign-in provider and sign in there, with its '
      + 'own second factor. Your password keeps working alongside it.'),
  },
  {
    target: '#install-card',
    view: 'settings',
    title: () => t('tour.install.title', 'The Android app'),
    text: () => t('tour.install.text',
      'Scan this code with an Android phone to download the newest app that fits this '
      + 'installation. It shows this interface, and at every start offers a newer version as soon '
      + 'as one fits, even before this installation is updated.'),
  },
  {
    target: '#token-card',
    view: 'settings',
    title: () => t('tour.tokens.title', 'Tokens for scripts, the app and assistants'),
    text: () => t('tour.tokens.text',
      'A personal token lets a script use the API as you, connects the Android app that scans '
      + 'its code, and an AI assistant at the address the card names under the list. It carries '
      + 'exactly the rights your roles have when it is used, and is shown once, when it is created.'),
  },
  {
    target: '#shortcuts-card',
    view: 'settings',
    title: () => t('tour.keys.title', 'Keyboard shortcuts'),
    text: () => t('tour.keys.text',
      'Keys for the places, for the search and for saving the form in hand, and ? to come back to '
      + 'this legend. Those of a single key can be switched off here.'),
  },
  {
    target: '#export-card',
    view: 'settings',
    title: () => t('tour.export.title', 'Everything about you'),
    text: () => t('tour.export.text',
      'Everything this installation keeps about your account, as a ZIP to take with you. '
      + 'Passwords, second factors, tokens and keys stay out of it.'),
  },
  {
    target: '#admin-tabs',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.adminTabs.title', 'Settings, by subject'),
    text: () => t('tour.adminTabs.text',
      'General settings, the appearance, how people sign in, the directory, how the '
      + 'installation runs, its data and its logs each have a tab of their own. The walk opens '
      + 'each one as it gets there.'),
  },
  {
    target: '#form-push',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.push.title', 'Push notifications'),
    text: () => t('tour.push.text',
      'Whether notifications reach a browser that is closed. Off until you switch it on, '
      + 'because every push leaves through the push service of the browser\'s maker.'),
  },
  {
    target: '#form-timezone',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.zone.title', 'The installation\'s timezone'),
    text: () => t('tour.zone.text',
      'The day a ticket\'s number is taken from and the zone the service hours are read in - '
      + 'and the zone moments are written in for everybody who has not chosen their own under '
      + 'My account.'),
  },
  {
    target: '#form-holidays',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.holidays.title', 'The installation\'s public holidays'),
    text: () => t('tour.holidays.text',
      'A country and, where its holidays differ, a state or a region. The service hours leave '
      + 'its public holidays out; until a choice is saved, none is left out.'),
  },
  {
    target: '#sysconfig-card',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.sysconfig.title', 'How the installation behaves'),
    text: () => t('tour.sysconfig.text',
      'The options of the system configuration with their defaults, under the names QubitDesk gives them. '
      + 'Only what was changed is kept, and putting an option back to its default forgets it again.'),
  },
  {
    target: '#dynfield-card',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.dynfield.title', 'Fields of your own'),
    text: () => t('tour.dynfield.text',
      'What tickets, contacts, organisations and articles hold beyond what QubitDesk gives them - '
      + 'a text, a date, a choice from a list. A field of tickets is filled in where a ticket is opened '
      + 'and corrected, and shown in its detail.'),
  },
  {
    target: '#form-branding',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.branding.title', 'What this installation looks like'),
    text: () => t('tour.branding.text',
      'What follows QubitDesk, banner, logo and footer. The logo stands at the left of the header once '
      + "somebody has signed in; the browser tab and the sign-in screen always show QubitDesk's own."),
  },
  {
    target: '#form-openid',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.provider.title', 'A sign-in provider'),
    text: () => t('tour.provider.text',
      'People can sign in through your organisation\'s provider instead of with a password, '
      + 'once each has linked their account to it. Nobody gets an account just because the '
      + 'provider knows them.'),
  },
  {
    target: '#form-ldap',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.ldap.title', 'Signing in against a directory'),
    text: () => t('tour.ldap.text',
      'Accounts can come from LDAP instead of being created here. Below it, the '
      + 'reconciliation runs on a schedule, and can be previewed before it is run by hand.'),
  },
  {
    target: '#restart-card',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.restart.title', 'Restarting'),
    text: () => t('tour.restart.text',
      'Some settings are read only while the application starts. Saved ones wait here until '
      + 'a restart applies them, and this is where to restart on purpose.'),
  },
  {
    target: '#update-card',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.update.title', 'Which version runs here'),
    text: () => t('tour.update.text',
      'The version this installation runs, and whether a newer one is out. Where it can '
      + 'replace itself, it downloads and installs the new one from here.'),
  },
  {
    target: '#form-maintenance',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.maintenance.title', 'Maintenance mode'),
    text: () => t('tour.maintenance.text',
      'Closes the installation with an explanation, shown on the sign-in screen as well - '
      + 'so somebody who cannot get in is told why rather than left guessing.'),
  },
  {
    target: '#form-operational',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.limits.title', 'Limits and lifetimes'),
    text: () => t('tour.limits.text',
      'How long a session lasts, how many requests a caller may make, and how much of the '
      + 'directory one synchronisation may remove.'),
  },
  {
    target: '#backup-card',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.backup.title', 'Backups'),
    text: () => t('tour.backup.text',
      'The whole installation in one sealed file: made now and downloaded, or made on a '
      + 'schedule and kept on the server, the oldest going past the number you set. It '
      + 'comes back through the installer, into an empty database.'),
  },
  {
    target: '#form-datasource',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.database.title', 'The database'),
    text: () => t('tour.database.text',
      'Which database this installation writes to. The connection is tested before it is '
      + 'saved, and the change applies at the next start.'),
  },
  {
    target: '#changes-card',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.changes.title', 'Who changed what'),
    text: () => t('tour.changes.text',
      'Every account, role and setting created, changed or deleted, every switch of '
      + 'maintenance mode and every restart, with who did it, newest first.'),
  },
  {
    target: '#form-telemetry',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.telemetry.title', 'Metrics and tracing'),
    text: () => t('tour.telemetry.text',
      'The log level, the metrics endpoint and where traces are exported to. The level applies '
      + 'at once; the other two are read when the process starts, so they wait for the next one.'),
  },
  {
    target: '#log-card',
    view: 'admin',
    permission: 'settings:manage',
    title: () => t('tour.log.title', 'The log, without a shell'),
    text: () => t('tour.log.text',
      'What this process is writing, filterable by level. It is the first place to look '
      + 'when something refused and the reason was not on screen.'),
  },
  {
    target: '#calendar-card',
    view: 'ticketsetup',
    permission: 'queues:write',
    title: () => t('tour.calendars.title', 'When the service is given'),
    text: () => t('tour.calendars.text',
      'The hours of each weekday, less public holidays and free days of its own, in which an SLA\'s '
      + 'minutes are counted. A calendar that names no timezone or public holidays follows the installation\'s.'),
  },
  {
    target: '#sla-card',
    view: 'ticketsetup',
    permission: 'queues:write',
    title: () => t('tour.sla.title', 'What a ticket is owed'),
    text: () => t('tour.sla.text',
      'Minutes until the first response and until the solution, counted in the SLA\'s calendar, in the installation\'s '
      + 'where it names none, or around the clock. A team '
      + 'names the SLA its new tickets start with, and a ticket past its moment is marked overdue.'),
  },
  {
    target: '#notification-card',
    view: 'communication',
    permission: 'communication:write',
    title: () => t('tour.notifications.title', 'Who is told what'),
    text: () => t('tour.notifications.text',
      'A notification tells the agents around a ticket - its owner, those watching it, those who work in its team - '
      + 'when something happens to it, each in their language. It is shown to them here and pushed to their browsers.'),
  },
  {
    target: '#template-card',
    view: 'communication',
    permission: 'textmodules:write',
    title: () => t('tour.templates.title', 'Texts written once'),
    text: () => t('tour.templates.text',
      'A text module is offered to whoever writes in a ticket of its team, or of every team, with the '
      + 'ticket\'s placeholders filled in their words. It starts an article; it does not send one.'),
  },
  {
    target: '#sysaddress-card',
    view: 'communication',
    permission: 'communication:write',
    title: () => t('tour.sysaddress.title', 'The addresses mail goes out from'),
    text: () => t('tour.sysaddress.text',
      'A team answers from one of these addresses, under the name beside it, and several teams can share one. '
      + 'A message written to an address opens its ticket in the team the address names.'),
  },
  {
    target: '#mailbox-card',
    view: 'communication',
    permission: 'communication:write',
    title: () => t('tour.mailboxes.title', 'Where mail comes in'),
    text: () => t('tour.mailboxes.text',
      'The mailboxes read every minute. A message opens a ticket in its mailbox\'s team, or lands in the ticket '
      + 'it answers; check a mailbox before you rely on it, or read it now.'),
  },
  {
    target: '#mailfilter-card',
    view: 'communication',
    permission: 'communication:write',
    title: () => t('tour.mailfilters.title', 'What becomes of a message'),
    text: () => t('tour.mailfilters.text',
      'The mail filters test every message before anything of it is written: one can ignore it, or choose the '
      + 'team, the state, the priority and whom its ticket is for. They run in the order of their names.'),
  },
  {
    target: '#mailoauth-card',
    view: 'communication',
    permission: 'communication:write',
    title: () => t('tour.mailoauth.title', 'Mail without a password'),
    text: () => t('tour.mailoauth.text',
      'Microsoft 365 and Google take no password for mail. A sign-in profile names the application registered '
      + 'there; sign in at the provider once, and the mailboxes and the outgoing server sign in through it.'),
  },
  {
    target: '#mailserver-card',
    view: 'communication',
    permission: 'communication:write',
    title: () => t('tour.mailserver.title', 'Where mail goes out'),
    text: () => t('tour.mailserver.text',
      'Every answer, receipt and notification by mail goes out through this one server, from the address of the '
      + 'ticket\'s team. Check it before you rely on it: checking sends nothing.'),
  },
  {
    target: '#asset-explorer',
    view: 'assets',
    permission: 'assets:read',
    title: () => t('tour.assetExplorer.title', 'What there is of each class'),
    text: () => t('tour.assetExplorer.text',
      'Press a class to see its assets; the number beside it says how many are in use. The overview, which the '
      + 'place opens with, lists what somebody has to see to: the assets with a warning or an incident. The button '
      + 'before the search puts the column away.'),
  },
  {
    target: '#asset-search-card',
    view: 'assets',
    permission: 'assets:read',
    title: () => t('tour.assetSearch.title', 'Finding any asset'),
    text: () => t('tour.assetSearch.text',
      'Look for a number or for words from a name, among the assets no longer in use as well: in the class marked '
      + 'beside the list, or in every one.'),
  },
  {
    target: '#asset-charts',
    view: 'assets',
    permission: 'assets:read',
    title: () => t('tour.assetChart.title', 'The inventory in numbers'),
    text: () => t('tour.assetChart.text',
      'The charts count everything in use, or all that your search found, rather than the page the list is on. '
      + 'Press a bar to list what it counts, and once more to take that back. Beside the search they are put away.'),
  },
  {
    target: '#asset-list-card',
    view: 'assets',
    permission: 'assets:read',
    title: () => t('tour.asset.title', 'The inventory'),
    text: () => t('tour.asset.text',
      'The assets you asked for. The arrow at a line\'s end folds out everything the asset says; press the line to '
      + 'read what it is linked with and what each of its versions said. A change is kept as the next version, so '
      + 'that nothing it said before is lost.'),
  },
  {
    target: '#itsmchange-card',
    view: 'changes',
    permission: 'changes:read',
    title: () => t('tour.itsmchange.title', 'Changes and their work orders'),
    text: () => t('tour.itsmchange.text',
      'The changes to what the organisation runs, a page of them by state and words, each opened below the list '
      + 'with the work orders it is carried out in. A change moves on only as its states allow, and whoever a '
      + 'work order is given to reports on it here.'),
  },
  {
    target: '#macro-card',
    view: 'automation',
    permission: 'automation:write',
    title: () => t('tour.macros.title', 'What the application does by itself'),
    text: () => t('tour.macros.text',
      'A macro is a run of steps taken on a ticket, in order. A job runs macros on the tickets it finds, as the '
      + 'application, so every step meets the rules a person\'s change meets and is written down with the ticket.'),
  },
  {
    target: '#plan-card',
    view: 'automation',
    permission: 'automation:write',
    title: () => t('tour.plans.title', 'When jobs run'),
    text: () => t('tour.plans.text',
      'An execution plan runs the jobs that name it at times of day on the weekdays it names, in the '
      + 'installation\'s timezone, or when something happens to a ticket - once a person\'s change is written.'),
  },
  {
    target: '#job-card',
    view: 'automation',
    permission: 'automation:write',
    title: () => t('tour.jobs.title', 'What runs the macros'),
    text: () => t('tour.jobs.text',
      'A job takes the tickets its filter asks for - any of its groups of conditions, on the team, the state, '
      + 'the owner, the title and more - and runs its macros on each in order, when one of its plans says so or '
      + 'when you run it here.'),
  },
  {
    target: '#run-card',
    view: 'automation',
    permission: 'automation:write',
    title: () => t('tour.runs.title', 'What the jobs did'),
    text: () => t('tour.runs.text',
      'Every run is kept for thirty days with the steps it could not take, each with the reason a person would '
      + 'have been given.'),
  },
  {
    target: '#catalog-card',
    view: 'assetsetup',
    permission: 'catalog:write',
    title: () => t('tour.catalog.title', 'What there is to pick from'),
    text: () => t('tour.catalog.text',
      'The general catalog: the classes an asset can be of, where in its life one is and how it is doing, '
      + 'and the lists its details pick from. A value nobody should pick any more is retired, never deleted.'),
  },
  {
    target: '#classdef-card',
    view: 'assetsetup',
    permission: 'catalog:write',
    title: () => t('tour.classdef.title', 'What an asset holds'),
    text: () => t('tour.classdef.text',
      'Each class\'s definition: the attributes an asset of it holds, written as one document. A change is kept '
      + 'as a new version, so an asset written before it is still read the way it was written.'),
  },
  {
    target: '#faq-category-card',
    view: 'faqsetup',
    permission: 'faqcategories:write',
    title: () => t('tour.faqCategories.title', 'Where an article is filed'),
    text: () => t('tour.faqCategories.text',
      'The categories of the FAQ are headings, each under one or none. One that holds articles is made '
      + 'invalid rather than deleted.'),
  },
  {
    target: '#topbar-controls',
    view: null,
    media: '(min-width: 901px)',
    title: () => t('tour.menu.title', 'Your menu'),
    text: () => t('tour.menu.text',
      'Behind your picture: My account, Settings where your roles allow them, Help, and signing out. '
      + 'That is everything; enjoy.'),
  },
  // The same on a telephone, where the picture stands in More's place and these
  // are at the foot of its sheet.
  {
    target: '#sheet-account',
    view: null,
    media: '(max-width: 900px)',
    title: () => t('tour.menu.title', 'Your menu'),
    text: () => t('tour.menu.text',
      'Behind your picture: My account, Settings where your roles allow them, Help, and signing out. '
      + 'That is everything; enjoy.'),
  },
];

/** Where we are in the tour, and the steps that apply to this person. */
let tour = { steps: [], index: 0, active: false };

/**
 * Drops steps this person cannot reach, so the tour never points at nothing - a
 * step for a width this screen is not at among them: the places to go are a dock
 * at the foot of a telephone and a row of tabs on a wide screen, and each has a
 * step that says where it is.
 */
function applicableTourSteps() {
  return TOUR_STEPS.filter((step) => {
    if (step.permission && !can(...step.permission.split(','))) return false;
    if (step.offered && !step.offered()) return false;
    if (step.media && !window.matchMedia(step.media).matches) return false;

    return tourTargetIsReachable($(step.target));
  });
}

/**
 * Whether a control is one this person could be shown.
 *
 * This asked for offsetParent, and offsetParent is null for everything inside a
 * screen that is not the current one - every `.view` but one is display:none. So
 * every step outside the screen the tour happened to start on measured as absent
 * and was dropped: a tour begun on one screen came to four steps and looked
 * complete, and every other screen was simply never mentioned. A step switches to its own screen before it runs, so where
 * somebody is standing right now says nothing about whether the control exists.
 *
 * What does say so is a hidden that is not a screen, nor a tab of one, nor the
 * strip of Settings' areas, which is shown with them - a card
 * kept back because there is nothing in it yet, or one a permission removed. A
 * card on a tab that is not chosen is reachable for the same reason one on
 * another screen is: the step opens its tab before it points at it.
 */
function tourTargetIsReachable(node) {
  for (let current = node; current && current !== document.body; current = current.parentElement) {
    const aPlaceToGo = current.classList.contains('view') || current.getAttribute('role') === 'tabpanel'
      || current.id === 'settings-areas';

    if (current.hidden && !aPlaceToGo) return false;
  }

  return Boolean(node);
}

/**
 * Positions the spotlight and the bubble around one element.
 *
 * Does nothing if the walk has ended in the meantime. This runs two animation
 * frames after the step was rendered - the delay is what lets a view that has
 * just been switched to settle before anything is measured against it - and
 * ending the tour inside that gap used to leave a bubble on screen belonging to
 * a walk that had finished, because this unhides what endTour had just hidden.
 *
 * Rare by hand and not rare at all for anything driving the application: the
 * interface says the walk has been decided as soon as it starts, so a caller
 * that reacts to that and ends it immediately lands in exactly this gap.
 */
function placeTour(node) {
  if (!tour.active) return;

  const rect = node.getBoundingClientRect();
  const pad = 6;
  const spotlight = $('#tour-spotlight');
  const bubble = $('#tour-bubble');

  // Page coordinates, not viewport ones: both elements are absolutely
  // positioned in the document, so they stay put while it scrolls. The screen
  // is the document's client area rather than the window, which also counts a
  // scrollbar nothing can be read under.
  const screenWidth = document.documentElement.clientWidth;

  // Across, the ring stops at the screen's edges. A ring wider than the screen
  // makes the page wider than the screen, and a telephone answers that by
  // zooming the whole page out to fit: a table inside its own scroller measures
  // its full width, so the step about the accounts table shrank a 320-pixel
  // screen to four tenths of its size. The part of the target on the screen is
  // the part anybody can see.
  const ringLeft = Math.max(0, rect.left - pad);
  const ringRight = Math.min(screenWidth, rect.right + pad);

  spotlight.style.top = `${rect.top + window.scrollY - pad}px`;
  spotlight.style.left = `${ringLeft + window.scrollX}px`;
  spotlight.style.width = `${Math.max(0, ringRight - ringLeft)}px`;
  spotlight.style.height = `${rect.height + pad * 2}px`;
  spotlight.hidden = false;

  bubble.hidden = false;

  // Wholly on the screen, in both dimensions. Below the target where there is
  // room, above it where there is room there, and otherwise at the foot of the
  // screen over the target, which the ring still marks - a card on a telephone
  // on its side is taller than the screen, so there is room on neither side.
  //
  // This used to bound the right edge and nothing else, so "above" was never
  // asked whether there was room above: on a short screen it put the bubble off
  // the top, with the step's words and its buttons in it.
  const margin = 12;
  const gap = 14;
  const { width, height } = bubble.getBoundingClientRect();
  const lowest = window.innerHeight - margin - height;

  let y = rect.bottom + gap;
  if (y > lowest) {
    const above = rect.top - gap - height;
    y = above >= margin ? above : lowest;
  }

  const x = Math.min(rect.left - pad, screenWidth - margin - width);

  bubble.style.top = `${Math.max(margin, Math.min(y, lowest)) + window.scrollY}px`;
  bubble.style.left = `${Math.max(margin, x) + window.scrollX}px`;
}

/**
 * Opens the bar's fold when the step points inside it, and puts it back when
 * the step does not.
 *
 * Some of what stands round a screen is folded away: the account's own places
 * and the way out behind the account's name, and on a telephone the places to go
 * behind More. An element in there has no box at all, and placeTour rings a box -
 * so the step about the navigation ringed twelve pixels in the top left corner of
 * a 390px screen while the bubble beside it explained what those twelve pixels
 * were for.
 *
 * Only when the target has no box of its own. The rest of the bar - the title,
 * the account - is on screen at every width, and unfolding the whole navigation
 * to point at the title would answer a question nobody asked.
 *
 * And folded back for a step about anything else, because the open fold is a
 * column of nine points: left standing it pushes the next fifteen steps down
 * the screen, which is the tour holding the page open rather than walking
 * through it.
 */
function showWhatTheStepPointsAt(node) {
  if (!node.closest('.topbar, #tabs')) {
    showNavigationMenu(false);
    showAccountMenu(false);

    return;
  }

  if (node.getBoundingClientRect().height > 0) return;

  if ($('#account')?.contains(node)) showAccountMenu(true);
  else showNavigationMenu(true);
}

async function renderTourStep() {
  const step = tour.steps[tour.index];

  // One step in the place of the last, so that Back after the tour does not
  // walk through it.
  if (step.record) await goTo(`${step.view}/${step.record}`, { instead: true });
  else if (step.view) switchView(step.view, { instead: true });

  const node = $(step.target);
  if (!node) {
    // The target went away between building the list and getting here.
    await advanceTour();

    return;
  }

  openTheTabOf(node);
  showWhatTheStepPointsAt(node);

  node.scrollIntoView({ block: 'center', behavior: 'smooth' });

  $('#tour-count').textContent = t('tour.count', 'Step {n} of {total}')
    .replace('{n}', String(tour.index + 1))
    .replace('{total}', String(tour.steps.length));
  $('#tour-title').textContent = step.title();
  $('#tour-text').textContent = step.text();

  $('#tour-back').disabled = tour.index === 0;
  if (tour.index === tour.steps.length - 1) {
    swapTheLabel($('#tour-next'), 'tour.finish', 'Finish');
  } else {
    swapTheLabel($('#tour-next'), 'tour.next', 'Next');
  }

  // After the layout has settled from the view switch and the scroll, or the
  // rectangle measured would be the one from before it moved.
  requestAnimationFrame(() => requestAnimationFrame(() => placeTour(node)));
}

async function advanceTour() {
  if (tour.index >= tour.steps.length - 1) {
    await endTour();

    return;
  }

  tour.index += 1;
  await renderTourStep();
}

/** Starts the tour, from the beginning. */
async function startTour() {
  tour.steps = applicableTourSteps();

  if (tour.steps.length === 0) return;

  tour.index = 0;
  tour.active = true;

  sealThePage(true);

  await renderTourStep();
}

/**
 * Puts the page out of reach while the tour is running, and back afterwards.
 *
 * Two mechanisms, because they stop different things.
 *
 * The blocker is a fixed element over the whole viewport that takes every
 * press. It has to exist because the spotlight cannot do this job: the
 * spotlight is one element with a 9999-pixel shadow, and it carries
 * pointer-events: none so that it does not swallow presses meant for the
 * control it is drawing a ring around. The result was that every press landed -
 * on the highlighted control, and on everything under the dimming too. A tour
 * explaining a card while somebody presses its buttons is a tour narrating
 * something that is no longer on the screen it describes.
 *
 * inert is the other half, and the blocker cannot do it: a blocker stops the
 * mouse and nothing else, so Tab still walked into the page behind it and Enter
 * still pressed what it found. inert takes a subtree out of the tab order, out
 * of reach of assistive technology, and out of the way of clicks in one go.
 *
 * Applied to the body's children rather than to one wrapper, because there is
 * no wrapper - the bar, the views, the banners and the overlays are siblings.
 * Everything except the tour's own two elements, which have to keep working:
 * they are how somebody gets out of this.
 */
function sealThePage(sealed) {
  const spared = new Set(['tour-bubble', 'tour-spotlight', 'tour-blocker']);

  for (const child of document.body.children) {
    if (spared.has(child.id)) continue;

    // Scripts and templates have nothing to make inert, and marking them would
    // be noise in the markup for anybody reading it.
    if (child.tagName === 'SCRIPT' || child.tagName === 'TEMPLATE') continue;

    child.inert = sealed;
  }

  const blocker = $('#tour-blocker');
  if (blocker) blocker.hidden = !sealed;
}

/**
 * Ends the tour and records it as seen.
 *
 * Skipping counts as seen: someone who dismissed it made a decision, and
 * greeting them with it again on the next sign-in would override that.
 */
async function endTour() {
  putTheTourAway();

  await recordTourSeen();
}

/**
 * Takes the walk through off the screen and gives the page back.
 *
 * Separate from endTour because a walk can stop without being finished, and the
 * two must not be written down the same way. endTour records it as seen, which
 * is right for somebody who reached the end or decided to skip it; an
 * interruption is neither, and the next sign-in should offer it again.
 */
function putTheTourAway() {
  tour.active = false;
  $('#tour-spotlight').hidden = true;
  $('#tour-bubble').hidden = true;

  // A fold the walk opened is a fold it puts back. Left open, the bar stays a
  // column of nine points over whatever screen the walk finished on.
  showNavigationMenu(false);
  showAccountMenu(false);

  sealThePage(false);
}

/** Notes that the introduction has been offered, so it is offered once. */
async function recordTourSeen() {
  if (!me.user || me.user.tourSeen) return;

  try {
    await api('/me/tour', { method: 'PUT', body: JSON.stringify({ seen: true }) });
    me.user.tourSeen = true;
  } catch {
    // Worst case it is offered again next time, which is a small annoyance
    // and not worth an error message over.
  }
}

function wireTour() {
  $('#tour-next').addEventListener('click', advanceTour);

  $('#tour-back').addEventListener('click', async () => {
    if (tour.index > 0) {
      tour.index -= 1;
      await renderTourStep();
    }
  });

  $('#tour-end').addEventListener('click', endTour);

  // Escape is what people press to get out of a modal, and a tour that traps
  // someone is worse than no tour.
  document.addEventListener('keydown', (e) => {
    if (tour.active && e.key === 'Escape') endTour();
  });

  // The highlight is drawn from a measured rectangle, so it has to be redrawn
  // when the layout changes underneath it.
  const redraw = () => {
    if (!tour.active) return;

    const node = $(tour.steps[tour.index].target);
    if (node) placeTour(node);
  };

  // Scrolling is listened for on the way down rather than on the way up,
  // because a scroll does not bubble: an open menu on a telephone is a scroller
  // of its own once it is taller than the window, the step about the navigation
  // scrolled the tabs into view inside it, and the window heard nothing - the
  // ring stood 139 pixels under the tabs it was about.
  window.addEventListener('resize', redraw, { passive: true });
  window.addEventListener('scroll', redraw, { passive: true, capture: true });

  // And when the page itself changes under it, which neither of those reports.
  // A step is drawn two frames after its screen is switched to, and the card it
  // points at may fill in later than that - the log's lines, the telemetry
  // settings - so the ring stood around the part of the card that had been
  // there: 804 pixels of a form that had grown to 1,012. The page is watched
  // rather than the target, because a card filling in above the target moves it
  // without resizing it. The ring and the bubble are positioned absolutely, so
  // moving them does not resize the page and this cannot set itself off.
  if (typeof ResizeObserver === 'function') {
    new ResizeObserver(redraw).observe(document.body);
  }

  $('#tour-restart').addEventListener('click', startTour);
}

/**
 * What happens once, on arrival, beyond putting a screen up.
 *
 * Only the walk through is left here. The greeting itself is a screen now, so it
 * needs no arranging - somebody arriving at it sees it, and somebody who wants it
 * again presses the title, or Help in the account's menu.
 */
async function greetAfterSignIn() {
  await maybeWelcome();

  // Says the question has been settled, whichever way it went.
  //
  // The same idea as dataset.loaded and for the same reader: something watching
  // from outside, which cannot otherwise tell "the tour is not up yet" from
  // "the tour is not coming". That distinction used to cost nothing, because
  // the tour let the page be used underneath it. It does not any more - the
  // page is sealed while it runs - so anything driving this application has to
  // know whether to wait.
  //
  // Set even when nothing was offered: "no tour for this account" is an answer.
  document.documentElement.dataset.greeted = 'yes';
}

/**
 * Whether this person has already been greeted during this visit, marking them as
 * greeted if not.
 *
 * Per tab and gone when the tab is: exactly the lifetime of "this visit". Shared by
 * both greetings so they cannot both land - somebody who declined the walk through
 * and then reloaded was being welcomed back to a screen they had just arrived at.
 *
 * Private browsing can refuse storage outright. Then a greeting shows again on the
 * next load, which is a small annoyance and not worth failing over.
 */
function greetedThisVisit() {
  if (!me.user) return true;

  const key = `qubitdesk_greeted_${me.user.id}`;

  try {
    if (sessionStorage.getItem(key)) return true;

    sessionStorage.setItem(key, '1');
  } catch {
    return false;
  }

  return false;
}

/**
 * Greets somebody on their first sign-in by walking them through the place.
 *
 * The walk starts by itself now. It used to be offered by a modal with a "Not
 * now" beside it, and "Not now" recorded the tour as seen - so the one button
 * that looked like "later" meant "never", and the introduction the application
 * had was the introduction almost nobody got.
 *
 * Never while the setup wizard is up: being walked through the application by
 * two things at once is worse than either alone, and the wizard is the one
 * that has to happen first.
 */
async function maybeWelcome() {
  if (!me.user || me.user.tourSeen) return;
  if (!$('#setup-wizard').hidden) return;
  if (me.user.mustChangePassword) return;
  if (greetedThisVisit()) return;

  await startTour();
}

/**
 * Fills in the greeting screen for whoever is looking at it.
 *
 * Rendered on every arrival rather than once, because what it offers follows
 * what this account may do, and a screen somebody can come back to has to be
 * right when they do.
 */
function renderWelcome() {
  if (!me.user) return;

  // Somebody who has been walked through the application is not new to it, so
  // the same screen greets them differently. tourSeen is the only durable record
  // of "has been here before" there is.
  const returning = me.user.tourSeen;

  const greeting = returning
    ? {
      named: t('welcome.backName', 'Welcome back, {0}'),
      plain: t('welcome.back', 'Welcome back'),
    }
    : {
      named: t('welcome.hello', 'Welcome, {0}'),
      plain: t('welcome.helloPlain', 'Welcome'),
    };

  $('#welcome-title').textContent = me.user.name
    ? greeting.named.replace('{0}', me.user.name)
    : greeting.plain;

  $('#welcome-text').textContent = t('welcome.text',
    'This is where requests are taken in, worked on and answered. A short walk through it takes '
    + 'about a minute. Help in the menu behind your picture brings you back here at any time.');

  // What the application is for, in the order somebody meets it. Only the points
  // this person can actually act on: a list that promises something somebody cannot
  // do is worse than a shorter list.
  const points = [
    can('portal:use')
      && t('welcome.point.portal',
        'Open a ticket and follow your tickets under My tickets.'),
    can('users:write')
      && t('welcome.point.administer',
        'Add the people who work here, and decide what each of them may do.'),
    t('welcome.point.account',
      'Choose your timezone, your language and a second factor under My account.'),
  ].filter(Boolean);

  $('#welcome-points').replaceChildren(...points.map((text) => el('li', { text })));

  // Every step of the walk points at a control, and a step whose control this person
  // cannot reach is dropped - so for an account that only administers there may be
  // nothing left to walk through. Offering it anyway would open an empty tour, which
  // is a worse first impression than not offering one.
  $('#welcome-tour').hidden = applicableTourSteps().length === 0;

  drawTheHelp();

  // Where this person put the tiles, before any of them is drawn into it - and
  // not while a tile is in somebody's hand, which this would snap back.
  if (!$('#dashboard')?.classList.contains('arranging')) arrangeDashboard(arrangedHere ?? me.user.dashboard);

  // Not awaited with the rest: the greeting is readable without its tiles, and
  // holding the screen for them would be holding it for a courtesy.
  renderOperation();
}

/**
 * A read for a tile on the greeting, or nothing where it fails. The screens the
 * tiles lead to report anything that is really wrong, and one failed read must
 * cost its own tile rather than the card.
 */
function readOrNothing(path) {
  return api(path).catch(() => null);
}

/** Takes whoever pressed a tile to the card that keeps its figure, on its own tab. */
function openTheCardOn(view, selector) {
  bringIntoView(view, $(selector)?.closest('.card'), 'start');
}

/**
 * Shows the view a target is on, the tab it stands on, and the target itself at
 * block: what every banner's link and every tile does with what it points at.
 * The banners centre what they point at, the tiles bring a card to the top.
 */
function bringIntoView(view, target, block) {
  switchView(view);
  openTheTabOf(target);
  target?.scrollIntoView({ block });
}

/** Marks a tile whose figure deserves a look ('near') or is wrong ('over'). */
function markTile(tile, mark) {
  tile.classList.toggle('near', mark === 'near');
  tile.classList.toggle('over', mark === 'over');
}

/** How many of the latest changes the changes tile names. */
const GLANCE_CHANGES = 3;

/** What the installation's tiles were last drawn from. */
let glanceOperation = null;

/**
 * How the installation stands, a tile each, for whoever may run it: the version
 * it runs and whether a newer one is out, its newest backup, and the latest
 * changes in the words of the log - each tile leading to the card that keeps
 * its figure.
 *
 * Every read stands alone, so one that fails costs its own tile's figure - the
 * tile says it could not be read - rather than the others'.
 */
async function renderOperation() {
  const tiles = $$('#glance-version, #glance-backup, #glance-changes');
  if (tiles.length === 0) return;

  if (!can('settings:manage')) {
    for (const tile of tiles) tile.hidden = true;

    return;
  }

  const [update, backups, changes] = await Promise.all([
    readOrNothing('/settings/update'),
    readOrNothing('/settings/backups'),
    readOrNothing(`/admin/changes?limit=${GLANCE_CHANGES}`),
  ]);

  if (!me.user) return;

  glanceOperation = { update, backups, changes: changes?.entries ?? [] };
  redrawable('welcomeOperation', drawOperation);
}

/** Draws the installation's tiles, in the language now in force. */
function drawOperation() {
  const { update, backups, changes } = glanceOperation;
  const unreadable = [t('welcome.operation.unreadable', 'could not be read'), ''];

  const version = $('#glance-version');
  const [versionNote, versionMark] = update ? versionAtAGlance(update) : unreadable;

  version.hidden = false;
  $('#glance-version-value').textContent = update?.running ?? '–';
  $('#glance-version-note').textContent = versionNote;
  markTile(version, versionMark);

  const backup = $('#glance-backup');
  // The newest first, as the folder lists them.
  const newest = backups?.backups?.[0];
  const [backupNote, backupMark] = backups ? backupsAtAGlance(backups) : unreadable;

  backup.hidden = false;
  $('#glance-backup-value').textContent = newest ? fmtMoment(newest.made)
    : backups ? t('welcome.operation.noBackup', 'None yet') : '–';
  $('#glance-backup-note').textContent = backupNote;
  markTile(backup, backupMark);

  $('#glance-changes').hidden = false;
  $('#glance-changes-list').replaceChildren(...changes.map((entry) => el('li', {},
    el('span', { class: 'glance-change', text: describeChange(entry) }),
    el('span', { class: 'glance-when', text: `${fmtMoment(entry.at)} · ${changedBy(entry.actor)}` }))));
  $('#glance-changes-empty').hidden = changes.length > 0;

  showTheDashboardFoot();
}

/**
 * The line under the version, and its mark: the version card's verdict in a
 * few words, in the order that card asks - a check switched off says nothing
 * about what is out, and a version already downloaded is not on offer again.
 */
function versionAtAGlance(update) {
  if (!update.enabled) return [t('welcome.operation.unchecked', 'not checked for newer versions'), ''];

  if (update.pending) {
    return [fillIn(t('welcome.operation.pending', '{0} starts with the next restart'), [update.pending]), 'near'];
  }

  if (!update.comparable || !update.latest) return ['', ''];

  return update.newer
    ? [fillIn(t('welcome.operation.newer', '{0} is available'), [update.latest]), 'near']
    : [t('welcome.operation.current', 'the newest version'), ''];
}

/**
 * The line under the newest backup, and its mark: none can be made without the
 * passphrase, and without a schedule none is made unless somebody remembers to.
 */
function backupsAtAGlance(backups) {
  if (!backups.enabled) {
    return [t('welcome.operation.backupOff', 'off until BACKUP_PASSPHRASE is set'), 'over'];
  }

  if (!backups.schedule) {
    return [t('welcome.operation.unscheduled', 'made only by hand: no schedule is set'), 'near'];
  }

  return [fillIn(t('welcome.operation.kept', '{0} kept, made on a schedule'), [backups.backups?.length ?? 0]), ''];
}

/**
 * Forgets the greeting's tiles, for an account that has signed out: what they
 * said, and where that account had put them.
 */
function forgetTheGlance() {
  glanceOperation = null;
  arrangedHere = null;
  // Still waiting, it would be sent as the next account's.
  arrangementToSend = null;

  for (const tile of dashboardTiles()) tile.hidden = true;
  for (const list of $$('.glance-list')) list.replaceChildren();
  // The spans the script writes; the sentences for an empty tile are the markup's.
  for (const said of $$('span.glance-value, span.glance-note')) said.textContent = '';

  $('#dashboard-foot').hidden = true;
  $('#dashboard-said').textContent = '';
  customizeDashboard(false);
  arrangeDashboard([]);
}

// ------------------------------------------------------------ the dashboard

/** The tiles' names in the order the screen ships with, read from the markup once. */
let shippedTiles = [];

/**
 * The order this page last put the tiles in, which wins over the account's as
 * it was read: every reading of the account draws the greeting again, and one
 * read before a save had landed put the tiles back where they had just been
 * moved from. Null until this page arranges them; forgotten at a sign-out.
 */
let arrangedHere = null;

/** The tiles under the greeting, in the order they stand. */
function dashboardTiles() {
  return $$('#dashboard > .tile');
}

/**
 * The tiles under the greeting that are on screen, in the order they stand: the
 * ones this account may see and has not put away. The two are kept apart - the
 * rights decide hidden, the owner decides put-away - because every reading of
 * the account sets hidden again, and a tile put away came back with it.
 */
function shownTiles() {
  return dashboardTiles().filter((tile) => !tile.hidden && !tile.classList.contains('put-away'));
}

/** The tiles this account may see and has put away, in the order they stand. */
function putAwayTiles() {
  return dashboardTiles().filter((tile) => !tile.hidden && tile.classList.contains('put-away'));
}

/**
 * The tiles that stand on the board while it is being customized, in their
 * order: every one this account may see, the ones put away included, because a
 * tile put away keeps its place then. A move counts these, so that a tile
 * moved by a place lands where it is seen to land.
 */
function standingTiles() {
  return dashboardTiles().filter((tile) => !tile.hidden);
}

/**
 * Puts the tiles in the order an arrangement names: the ones it names first, in
 * its order, then every other in the order the screen ships with - and puts away
 * the ones it names with a "-" before them. A name the screen does not have is
 * passed over, which is what lets an arrangement saved by an earlier release
 * outlive a tile being added or taken away.
 */
function arrangeDashboard(names) {
  const board = $('#dashboard');
  if (!board) return;

  const entries = names ?? [];
  const away = new Set(entries.filter((entry) => entry.startsWith('-')).map((entry) => entry.slice(1)));
  const named = entries.map((entry) => entry.replace(/^-/, '')).filter((name) => shippedTiles.includes(name));

  for (const name of new Set([...named, ...shippedTiles])) {
    const tile = board.querySelector(`:scope > [data-tile="${name}"]`);
    if (!tile) continue;

    tile.classList.toggle('put-away', away.has(name));
    board.append(tile);
  }

  offerTheShippedOrder();
  showTheDashboardFoot();
}

/** The arrangement as it is kept: each tile by name, a "-" before one put away. */
function arrangementOnScreen() {
  return dashboardTiles().map((tile) => (tile.classList.contains('put-away') ? '-' : '') + tile.dataset.tile);
}

/** Offers the way back to the arrangement the screen ships with, once the tiles stand in another. */
function offerTheShippedOrder() {
  $('#dashboard-reset').hidden = arrangementOnScreen().join() === shippedTiles.join();
}

/** Whether the dashboard is being customized, which is when its tiles can be moved and put away. */
let dashboardEditing = false;

/**
 * Starts customizing the dashboard, or finishes it: the handles, the eyes and
 * what is said about them come and go with it, and the link that starts it says
 * Done meanwhile. A new page starts with it finished, whatever the last one did.
 */
function customizeDashboard(on) {
  dashboardEditing = on;

  $('#dashboard-area')?.classList.toggle('editing', on);

  // Each key written out, so the test that every key is translated can read it.
  if (on) swapTheLabel($('#dashboard-edit'), 'dashboard.done', 'Done');
  else swapTheLabel($('#dashboard-edit'), 'dashboard.edit', 'Customize dashboard');

  showTheDashboardFoot();
}

/**
 * Offers the dashboard to be customized once any tile is on screen or put away,
 * and while it is says how the tiles are moved. A tile put away is brought back
 * from where it stands, by the closed eye on it.
 */
function showTheDashboardFoot() {
  const anything = shownTiles().length > 0 || putAwayTiles().length > 0;
  const edit = $('#dashboard-edit');

  if (edit) edit.hidden = !anything;
  $('#dashboard-foot').hidden = !dashboardEditing || !anything;
}

/**
 * Puts a tile away or brings it back, keeps that on the account, and says it for
 * whoever cannot see it. The focus goes where the tile went - to the way to bring
 * it back, or to its own handle - rather than to the page with the button gone.
 */
function putTheTileAway(tile, away) {
  const name = tile.querySelector('h3')?.textContent.trim() ?? '';

  tile.classList.toggle('put-away', away);
  showTheDashboardFoot();
  keepTheArrangement();

  $('#dashboard-said').textContent = away
    ? fillIn(t('dashboard.putAwaySaid', '{0}: put away'), [name])
    : fillIn(t('dashboard.backSaid', '{0}: back on the screen'), [name]);

  (away ? $(`#tile-show-${tile.dataset.tile}`) : $(`#tile-grip-${tile.dataset.tile}`))?.focus();
}

/**
 * Keeps the arrangement on the account, so the phone shows what was arranged at
 * the desk. Every tile is kept in its place, the ones this account does not see
 * included - an administrator's tile keeps its place for the day the account
 * administers - and a tile put away keeps its place too, so it comes back there.
 */
function keepTheArrangement() {
  const tiles = arrangementOnScreen();

  arrangedHere = tiles;
  if (me.user) me.user.dashboard = tiles;
  offerTheShippedOrder();

  sendTheArrangement(tiles);
}

/** The arrangement still to be sent, the newest made here; see sendTheArrangement. */
let arrangementToSend = null;

/** Whether an arrangement is on its way to the account now. */
let arrangementOnItsWay = false;

/**
 * Sends an arrangement to the account one save at a time: one made while another
 * is on its way waits for it, and only the newest of those waiting is sent.
 *
 * Sent side by side, the saves could land in either order, and the account kept
 * whichever came last; and an arrangement whose save was still on its way was not
 * sent again, as no write on its way is (see reach) - so a tile moved down, up and
 * down again inside one answer stood second on the screen and first on the
 * account, and on the telephone.
 */
async function sendTheArrangement(tiles) {
  arrangementToSend = tiles;
  if (arrangementOnItsWay) return;

  arrangementOnItsWay = true;

  try {
    while (arrangementToSend) {
      const sent = arrangementToSend;
      arrangementToSend = null;

      await mutate(() => api('/me/dashboard', { method: 'PUT', body: JSON.stringify({ tiles: sent }) }), null, null);
    }
  } finally {
    arrangementOnItsWay = false;
  }
}

/**
 * Moves a tile among the ones standing to the place where answers from its
 * place and how many there are, and says nothing when it is already there.
 */
function moveTile(tile, where) {
  const standing = standingTiles();
  const from = standing.indexOf(tile);
  const to = Math.max(0, Math.min(standing.length - 1, where(from, standing.length)));

  if (from < 0 || to === from) return false;

  if (to > from) standing[to].after(tile);
  else standing[to].before(tile);

  return true;
}

/** Says where a tile moved by the keyboard now stands, for whoever cannot see it. */
function sayWhereTheTileIs(tile) {
  const standing = standingTiles();

  $('#dashboard-said').textContent = fillIn(t('dashboard.moved', '{0}: place {1} of {2}'),
    [tile.querySelector('h3')?.textContent.trim() ?? '', standing.indexOf(tile) + 1, standing.length]);
}

/** What the arrow keys and the ends do to a tile, by key. */
const TILE_KEYS = {
  ArrowUp: (at) => at - 1,
  ArrowLeft: (at) => at - 1,
  ArrowDown: (at) => at + 1,
  ArrowRight: (at) => at + 1,
  Home: () => 0,
  End: (_, count) => count - 1,
};

/**
 * Drags a tile by its handle, or with a mouse by its face: it takes the place of
 * the tile under the pointer as the pointer reaches it, and the order is kept
 * when the button is let go - or put back, with Escape. Followed on the document
 * rather than captured by the handle, because moving the tile takes the handle
 * out of the document for a moment, and a capture ends with that.
 */
function dragTile(tile, start) {
  const board = $('#dashboard');

  // With the tiles put away marked, so that Escape puts back exactly this: put
  // back by name alone, every tile put away came back with it.
  const before = arrangementOnScreen();

  // A copy of the tile under the pointer, where it was taken hold of, while the
  // tile itself marks the place it will land. Lifted once the pointer moves, so
  // that a press on a tile's face that moves nothing shows nothing. Without
  // ids, which belong to the tile, and kept from a screen reader, which hears
  // the tile.
  const box = tile.getBoundingClientRect();
  const hold = { x: start.clientX - box.left, y: start.clientY - box.top };
  let ghost = null;

  const lift = () => {
    ghost = tile.cloneNode(true);
    ghost.removeAttribute('id');
    for (const node of ghost.querySelectorAll('[id]')) node.removeAttribute('id');
    ghost.classList.add('tile-ghost');
    ghost.setAttribute('aria-hidden', 'true');
    ghost.style.width = `${box.width}px`;
    ghost.style.height = `${box.height}px`;
    document.body.append(ghost);
    tile.classList.add('dragging');
  };

  const follow = (move) => {
    if (!ghost) {
      if (Math.hypot(move.clientX - start.clientX, move.clientY - start.clientY) < 4) return;
      lift();
    }

    ghost.style.left = `${move.clientX - hold.x}px`;
    ghost.style.top = `${move.clientY - hold.y}px`;

    const over = document.elementsFromPoint(move.clientX, move.clientY)
      .map((node) => node.closest('#dashboard > .tile'))
      .find((candidate) => candidate && candidate !== tile && !candidate.hidden);

    if (!over) return;

    const standing = standingTiles();
    if (standing.indexOf(over) > standing.indexOf(tile)) over.after(tile);
    else over.before(tile);
  };

  const finish = (putBack) => {
    ghost?.remove();
    document.removeEventListener('pointermove', follow);
    document.removeEventListener('pointerup', letGo);
    document.removeEventListener('pointercancel', letGo);
    document.removeEventListener('keydown', escape);
    board.classList.remove('arranging');
    tile.classList.remove('dragging');

    if (putBack) {
      arrangeDashboard(before);
    } else if (arrangementOnScreen().join() !== before.join()) {
      keepTheArrangement();
    }
  };

  const letGo = () => finish(false);

  const escape = (event) => {
    if (event.key === 'Escape') finish(true);
  };

  start.preventDefault();
  board.classList.add('arranging');
  document.addEventListener('pointermove', follow);
  document.addEventListener('pointerup', letGo);
  document.addEventListener('pointercancel', letGo);
  document.addEventListener('keydown', escape);
}

/**
 * Gives every tile its handle - named after the tile, through its heading, so
 * the name follows a heading the script rewrites - and the way back to the
 * order the screen ships with.
 */
function wireDashboard() {
  if (!$('#dashboard')) return;

  shippedTiles = dashboardTiles().map((tile) => tile.dataset.tile);

  for (const tile of dashboardTiles()) {
    // The English source given with it, which the translation of every label
    // otherwise takes from the label it finds - German, on a page already
    // German when the handles are made.
    const grip = el('button', {
      type: 'button',
      class: 'tile-grip',
      id: `tile-grip-${tile.dataset.tile}`,
      'aria-label': t('dashboard.move', 'Move'),
      'data-i18n-aria': 'dashboard.move',
      'data-i18n-aria-source': 'Move',
    });

    grip.setAttribute('aria-labelledby', `${grip.id} ${tile.getAttribute('aria-labelledby')}`);

    grip.addEventListener('keydown', (event) => {
      const where = TILE_KEYS[event.key];
      if (!where) return;

      event.preventDefault();

      if (moveTile(tile, where)) {
        grip.focus();
        sayWhereTheTileIs(tile);
        keepTheArrangement();
      }
    });

    grip.addEventListener('pointerdown', (event) => {
      if (event.button === 0) dragTile(tile, event);
    });

    // Beside the handle, for a tile its owner does not need: it keeps its place
    // under a pale ground while the dashboard is being customized, and leaves
    // the greeting otherwise. Named after the tile as the handle is.
    const hide = el('button', {
      type: 'button',
      class: 'tile-hide',
      id: `tile-hide-${tile.dataset.tile}`,
      'aria-label': t('dashboard.hide', 'Put away'),
      'data-i18n-aria': 'dashboard.hide',
      'data-i18n-aria-source': 'Put away',
      title: t('dashboard.hide', 'Put away'),
      'data-i18n-title': 'dashboard.hide',
      'data-i18n-title-source': 'Put away',
    });

    hide.setAttribute('aria-labelledby', `${hide.id} ${tile.getAttribute('aria-labelledby')}`);
    hide.append(spriteIcon('icon-eye', 'tile-eye'));
    hide.addEventListener('click', () => putTheTileAway(tile, true));

    tile.querySelector('.welcome-recent-head').append(grip, hide);

    // On a tile put away, over its pale ground: the way to bring it back. First
    // in the tile, which is where the keyboard reaches it before the rest, and
    // so that the link stays the last thing in the tile, at its foot.
    const show = el('button', {
      type: 'button',
      class: 'tile-show',
      id: `tile-show-${tile.dataset.tile}`,
      'aria-label': t('dashboard.show', 'Bring back'),
      'data-i18n-aria': 'dashboard.show',
      'data-i18n-aria-source': 'Bring back',
      title: t('dashboard.show', 'Bring back'),
      'data-i18n-title': 'dashboard.show',
      'data-i18n-title-source': 'Bring back',
    });

    show.setAttribute('aria-labelledby', `${show.id} ${tile.getAttribute('aria-labelledby')}`);
    show.append(spriteIcon('icon-eye-off', 'tile-eye'));
    show.addEventListener('click', () => putTheTileAway(tile, false));
    tile.prepend(show);

    // A mouse moves a tile by its face too; a finger keeps to the handle, which
    // scrolls nothing, because its drag on a face is how the page scrolls.
    tile.addEventListener('pointerdown', (event) => {
      if (!dashboardEditing || event.button !== 0 || event.pointerType !== 'mouse') return;
      if (event.target.closest('button, a, input, select, textarea')) return;

      dragTile(tile, event);
    });
  }

  $('#dashboard-edit')?.addEventListener('click', () => customizeDashboard(!dashboardEditing));

  $('#dashboard-reset').addEventListener('click', () => {
    arrangeDashboard([]);
    $('#dashboard-said').textContent = '';

    arrangedHere = [];
    if (me.user) me.user.dashboard = [];

    sendTheArrangement([]);
  });
}

/**
 * The screen to carry on to from the greeting.
 *
 * Checked with viewIsOffered rather than trusted, for the reason written there.
 * Without it, "carry on where you were" led to a screen that no longer existed
 * and left the page blank - and, for a tab the account had merely lost, did
 * nothing at all, because viewTheReaderMayHave sent it straight back here.
 *
 * The first place this reader does have is the honest answer to both: they were
 * somewhere once, that somewhere is gone, and this is where they can go now.
 */
function onwardView() {
  const last = rememberedView();

  return last !== 'welcome' && viewIsOffered(last) ? last : firstVisibleView();
}

function wireWelcome() {
  // The title, from anywhere. This is the way back to the greeting, and the
  // reason it is a screen rather than something that appears once and is gone.
  $('#app-title').addEventListener('click', () => switchView('welcome'));

  $('#welcome-continue').addEventListener('click', () => switchView(onwardView()));
  $('#welcome-tour').addEventListener('click', startTour);

  // Each tile to the card its figure comes from.
  for (const [button, view, card] of [
    ['#glance-version-open', 'admin', '#update-card'],
    ['#glance-backup-open', 'admin', '#backup-card'],
    ['#glance-changes-open', 'admin', '#changes-card'],
  ]) {
    $(button).addEventListener('click', () => openTheCardOn(view, card));
  }

  wireDashboard();
}

// ------------------------------------------------------------ setup wizard

/**
 * What each step says and does.
 *
 * The server decides which steps exist and which are done; this only supplies
 * the words and the form. Keeping the two apart means a step cannot quietly
 * complete because the interface thinks it should have.
 *
 * `fields` renders inside the wizard for the things worth settling on the spot.
 * `tab` sends the administrator to the real screen for the rest - duplicating
 * the LDAP form here would mean two forms to keep in step, and the second one
 * always drifts.
 */
const SETUP_STEPS = {
  password: {
    title: () => t('setup.password.title', 'Change the administrator password'),
    text: () => t('setup.password.text',
      'This account still has the password from the documentation, which anyone can look up. '
      + 'Nothing else can be used until it is changed.'),
    fields: () => [
      passwordField('currentPassword', t('settings.currentPassword', 'Current password'), 'changeme123'),
      passwordField('newPassword', t('settings.newPassword', 'New password'), ''),
    ],
    submit: async (values) => {
      await api('/me/password', {
        method: 'PUT',
        body: JSON.stringify({
          currentPassword: values.currentPassword,
          newPassword: values.newPassword,
        }),
      });

      // The session survives now: the server ends the other devices and keeps
      // this one, so the wizard carries straight on to its next step instead of
      // dropping the person at a sign-in screen half way through setting up.
      //
      // The account read again, though, as My account's form does: this page
      // holds back every place while it believes the password stands, and the
      // directory step's way to the Settings screen goes through one of them.
      // Not refreshAll, which would draw the wizard again from the first step
      // still to do just before nextSetupStep moves on from it - skipping one.
      await loadMe();

      return {};
    },
  },

  timezone: {
    title: () => t('setup.timezone.title', 'Choose the timezone'),
    text: () => t('setup.timezone.text',
      'This decides the day a ticket\'s number is taken from and the zone the service '
      + 'hours are read in. Left unset it is UTC, which is the wrong hour for most of '
      + 'the world.'),
    fields: () => {
      const select = el('select', { name: 'timezone' });
      fillTimezoneSelect(select, guessTimezone());

      return [el('label', { text: t('tz.timezone', 'Timezone') }, select)];
    },
    submit: async (values) => {
      await api('/settings/timezone', {
        method: 'PUT', body: JSON.stringify({ timezone: values.timezone }),
      });
    },
  },

  branding: {
    title: () => t('setup.branding.title', 'Add to the name'),
    text: () => t('setup.branding.text',
      'Every installation is called QubitDesk. What you write here follows it after a bar, '
      + 'as in QubitDesk | htp.net, in the header and the browser tab. Optional, but it is '
      + 'what tells a test instance apart from the real one at a glance.'),
    // One field per language, rather than one field.
    //
    // What follows the name is the first thing an installation says about itself
    // and the one thing this step exists for, so a company that works in two
    // languages should not have to come back to the appearance screen afterwards
    // to say it twice. Two boxes is small enough to put on the wizard; the four
    // texts on the appearance screen are not, which is why that one has a
    // switcher instead.
    fields: () => BRANDING_LANGUAGES.map((language) => el('label', {
      text: `${t('setup.instanceName', 'After “QubitDesk |”')} — ${languageName(language)}`,
    }, el('input', { type: 'text', name: `title.${language}`, maxlength: '80' }))),
    submit: async (values) => {
      const written = {};

      for (const language of BRANDING_LANGUAGES) {
        written[language] = (values[`title.${language}`] ?? '').trim();
      }

      // Nothing typed at all is a step somebody skipped, which it is allowed to
      // be.
      if (!Object.values(written).some(Boolean)) return;

      const branding = await api('/branding');

      // The base is the first language that has something, so an installation
      // that fills in one box is named in every language rather than in one.
      const base = written[BRANDING_LANGUAGES[0]]
        || Object.values(written).find(Boolean)
        || '';

      const translations = { ...branding.translations };

      for (const language of BRANDING_LANGUAGES) {
        translations[language] = {
          ...(translations[language] ?? {}),
          title: written[language],
        };
      }

      await api('/settings/branding', {
        method: 'PUT',
        body: JSON.stringify({ ...branding, title: base, translations }),
      });

      await loadBranding();
    },
  },

  directory: {
    title: () => t('setup.directory.title', 'Connect a directory (optional)'),
    text: () => t('setup.directory.text',
      'With LDAP or Active Directory connected, people sign in with the account they already have '
      + 'and no passwords are kept here. Skip this to manage accounts locally.'),
    tab: 'admin',
  },
};

/** A labelled password field for the wizard's own forms. */
function passwordField(name, label, placeholder) {
  return el('label', { text: label },
    el('input', { type: 'password', name, placeholder, autocomplete: 'off' }));
}

/** The browser's own zone, as the opening suggestion. */
function guessTimezone() {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  } catch {
    return 'UTC';
  }
}

/** Server state, where in it we are, and what this process is running on. */
let setup = { state: null, index: 0 };

/** Loads the wizard state and shows it if anything is outstanding. */
async function loadSetup() {
  if (!administers()) {
    $('#setup-wizard').hidden = true;

    return;
  }

  try {
    setup.state = await api('/setup');
  } catch {
    // Not fatal: an installation is usable without the wizard, and failing
    // here would block the interface over a hint.
    $('#setup-wizard').hidden = true;

    return;
  }

  // The server decides, because dismissing settles only the optional steps and
  // the rule is its own: anything required and undone brings the wizard back.
  if (!setup.state.show) {
    $('#setup-wizard').hidden = true;

    return;
  }

  // Open on the first thing still to do rather than always at step one, so
  // coming back does not mean clicking through what is already settled.
  setup.index = Math.max(0, setup.state.steps.findIndex((s) => !s.done));

  try {
    renderSetup();
  } catch {
    // The policy stated above the fetch, applied to the line it was missing
    // from: an installation is usable without the wizard, and this runs before
    // every other loader, so a throw here empties the whole screen over a hint.
    //
    // What throws is a step id this page has no definition for. renderSetup
    // guards that lookup in the step list - SETUP_STEPS[s.id]?.title() ?? s.id -
    // and not in the detail pane three lines below it. A server one version
    // ahead is what produces one, which normally cannot last, because
    // settleAfterRestart reloads the tab when the build changed; it lasts when
    // the new build arrived without this tab being told, which is a compose
    // pull or a container rollout.
    $('#setup-wizard').hidden = true;

    return;
  }

  $('#setup-wizard').hidden = false;
}

function renderSetup() {
  const { state, index } = setup;
  const step = state.steps[index];
  const definition = SETUP_STEPS[step.id];

  const done = state.steps.filter((s) => s.done).length;
  $('#setup-progress').textContent = t('setup.progress', 'Step {n} of {total} — {done} done')
    .replace('{n}', String(index + 1))
    .replace('{total}', String(state.steps.length))
    .replace('{done}', String(done));

  $('#setup-steps').replaceChildren(...state.steps.map((s, i) => el('li', {
    class: [s.done ? 'done' : '', s.required ? 'required' : '', i === index ? 'current' : '']
      .filter(Boolean).join(' '),
    text: SETUP_STEPS[s.id]?.title() ?? s.id,
  })));

  $('#setup-step-title').textContent = definition.title();
  $('#setup-step-text').textContent = definition.text();
  $('#setup-error').hidden = true;

  const fields = el('div', {});
  if (!step.done && definition.fields) fields.append(...definition.fields());
  $('#setup-step-fields').replaceChildren(fields);

  // The wizard builds its fields as it goes, so the one-off pass at start-up has
  // already been and gone by the time a password field of its own exists.
  wirePasswordReveal($('#setup-step-fields'));

  $('#setup-back').disabled = index === 0;

  const last = index === state.steps.length - 1;
  if (last) swapTheLabel($('#setup-next'), 'setup.finish', 'Finish');
  else swapTheLabel($('#setup-next'), 'setup.next', 'Next');

  // A required step cannot be skipped; that is what "required" means here.
  $('#setup-skip').hidden = step.required && !step.done;
  if (definition.tab) {
    swapTheLabel($('#setup-skip'), 'setup.openSettings', 'Open Settings instead');
  } else {
    swapTheLabel($('#setup-skip'), 'setup.skip', 'Skip this step');
  }
}

function setupError(message) {
  const box = $('#setup-error');
  box.textContent = message;
  box.hidden = false;
}

/** Reads the wizard's own fields. */
function setupValues() {
  const values = {};
  for (const input of $$('#setup-step-fields input, #setup-step-fields select')) {
    values[input.name] = input.value;
  }

  return values;
}

async function advanceSetup() {
  const step = setup.state.steps[setup.index];
  const definition = SETUP_STEPS[step.id];

  // A required step with no form of its own - the database question - would
  // otherwise be walked straight past by the Next button, which is exactly the
  // skipping this ordering exists to prevent.
  if (step.required && !step.done && !definition.submit) {
    setupError(t('setup.decideFirst', 'Please settle this step before continuing.'));

    return;
  }

  if (!step.done && definition.submit) {
    try {
      // No step signs the person out any more. The password step used to: the
      // server ended every session on a change, so the wizard had nowhere to go
      // but the sign-in screen, half way through setting the installation up. It
      // keeps this session now, so the password step advances like every other.
      await definition.submit(setupValues());
    } catch (err) {
      setupError(err.message);

      return;
    }
  }

  await nextSetupStep();
}

/** Re-reads the state, so a step completed elsewhere is reflected too. */
async function nextSetupStep() {
  const wasLast = setup.index >= setup.state.steps.length - 1;
  const current = setup.state.steps[setup.index];

  try {
    setup.state = await api('/setup');
  } catch (err) {
    // Said rather than swallowed. advanceSetup hangs straight off the Next
    // button, so a rejection here has nowhere to go: the wizard would sit on the
    // same step with no message, and the obvious response is to press Next
    // again. On the password step that is the worst place for it - the password
    // has already been changed by then, so the second attempt fails on the old
    // one too, and the screen still explains nothing.
    setupError(err.message);

    return;
  }

  // The server is the judge of whether the step took. A submit that returned
  // without error but left the step outstanding - a blank title, a connection
  // that was not actually saved - must not be walked past.
  const after = setup.state.steps[setup.index];

  if (current.required && !after.done) {
    // Drawn first and said after: drawing a step begins by hiding the box, so
    // said first, the wizard stayed put in silence.
    renderSetup();
    setupError(t('setup.decideFirst', 'Please settle this step before continuing.'));

    return;
  }

  if (wasLast) {
    await finishSetup();

    return;
  }

  setup.index += 1;
  renderSetup();
}

async function finishSetup() {
  try {
    await api('/setup/complete', { method: 'POST' });
  } catch (err) {
    setupError(err.message);

    return;
  }

  $('#setup-wizard').hidden = true;
  toast(t('setup.done', 'Setup complete.'), 'ok');

  try {
    await refreshAll();
  } catch (err) {
    // The same distinction mutate draws, and the same wording: setting up is
    // done and is not coming undone, so this must not read as the wizard having
    // failed. What failed is the screen catching up, and the way out is to load
    // the page again rather than to run the wizard a second time.
    toastFailure(err, t('msg.loadFailed', 'Could not load everything'));
  }
}

function wireSetup() {
  $('#setup-next').addEventListener('click', advanceSetup);

  $('#setup-back').addEventListener('click', () => {
    if (setup.index > 0) {
      setup.index -= 1;
      renderSetup();
    }
  });

  $('#setup-skip').addEventListener('click', async () => {
    const step = setup.state.steps[setup.index];
    const definition = SETUP_STEPS[step.id];

    if (definition.tab) {
      // Sends them to the real screen rather than a copy of it, and gets out
      // of the way so they can use it.
      $('#setup-wizard').hidden = true;
      switchView(definition.tab);

      return;
    }

    await nextSetupStep();
  });

  $('#setup-dismiss').addEventListener('click', async () => {
    if (setup.state.outstandingRequired > 0) {
      setupError(t('setup.stillRequired',
        'These steps have to be settled first; the wizard will keep coming back until they are.'));

      return;
    }

    await finishSetup();
  });
}

// ------------------------------------------------------- operation & limits

/** The fields of the operational form, in the order they appear. */
const OPERATIONAL_FIELDS = [
  'sessionLifetimeHours', 'sessionIdleMinutes', 'rateLimit',
  'rateLimitWindowSeconds', 'ldapSyncMaxDeleteRatio',
];

/**
 * Fills the operational form.
 *
 * Every field holds the value in force: the one set here, or the configuration
 * file's, as the database connection's fields do. An empty field with the file's
 * value as a placeholder read as "not configured" on an installation configured
 * through its file. What keeps "not set here" from becoming a choice the moment
 * somebody presses Save is the payload, which leaves out a value that is the
 * file's - see operationalPayload.
 */
function fillOperationalForm(data) {
  const form = $('#form-operational');

  // What is in force first, because it is not this form's and must not wait for
  // it. The same two halves the telemetry and datasource cards are split along:
  // the boxes belong to whoever is at the keyboard, the line saying what the
  // installation is actually running does not - and it is the set of figures
  // somebody is weighing their own against while they type them.
  const effective = data.effective ?? {};

  // A zero that switches a limit off is said to be off. Written as a figure it
  // read as the strictest limit there is, and for the deletion limit that is the
  // opposite of the truth: "delete limit 0" was a synchronisation allowed to
  // remove every account the directory no longer lists.
  const offOr = (value, shown) => (value === 0 ? t('ops.off', 'off') : shown);

  $('#operational-effective').textContent = `${t('ops.effective', 'Currently in force')}: `
    + `${t('ops.sessionShort', 'session')} ${fmtHours(effective.sessionLifetimeHours)}, `
    + `${t('ops.idleShort', 'idle')} ${offOr(effective.sessionIdleMinutes, `${effective.sessionIdleMinutes} min`)}, `
    + `${t('ops.rateShort', 'rate')} ${effective.rateLimit}/${effective.rateLimitWindowSeconds} s, `
    + `${t('ops.ratioShort', 'delete limit')} ${offOr(effective.ldapSyncMaxDeleteRatio, fmtShare(effective.ldapSyncMaxDeleteRatio))}`;

  // Not over somebody who is part way through filling it in. This runs after
  // every save on the screen and after a language is chosen, and it used to
  // replace whatever had been typed with the server's copy.
  if (beingEdited(form)) return;

  form.elements.version.value = data.version ?? '';

  for (const field of OPERATIONAL_FIELDS) {
    const input = form.elements[field];

    // A field this list names and the markup does not is a mistake, but it must
    // not be a silent one that takes the rest of the screen with it: this loop
    // runs while the administration screen is being built, and a throw here left
    // the telemetry and directory cards empty with nothing said about why.
    if (!input) {
      console.warn(`operational field ${field} is not in the form`);

      continue;
    }

    const fromFile = data.defaults?.[field];

    input.value = String(data.configured?.[field] ?? fromFile ?? '');
    input.dataset.file = String(fromFile ?? '');

    // And as the placeholder, for a field somebody empties: it then says what
    // applies once the file is followed again.
    input.placeholder = String(fromFile ?? '');
  }
}

/**
 * Reads the form, leaving out what keeps following the file: an emptied field,
 * and one holding the file's own value. Sending that value would store it as a
 * setting, and a later change to the file would then stop reaching this
 * installation, for a field nobody had touched.
 */
function operationalPayload() {
  const form = $('#form-operational');
  const body = {};

  for (const field of OPERATIONAL_FIELDS) {
    const input = form.elements[field];
    if (!input) continue;

    const raw = input.value.trim();
    if (raw !== '' && !theFilesOwn(raw, input.dataset.file)) body[field] = Number(raw);
  }

  return body;
}

/** Whether what a field holds is the configuration file's own value for it. */
function theFilesOwn(raw, file) {
  if (file === undefined || file === '') return false;

  const asNumbers = [Number(raw), Number(file)];

  return asNumbers.every(Number.isFinite) ? asNumbers[0] === asNumbers[1] : raw === file;
}

function wireOperational() {
  $('#form-operational').addEventListener('submit', (e) => {
    e.preventDefault();
    saveForm(e.target,
      () => putOpened(e.target, '/settings/operational', {
        ...operationalPayload(), version: e.target.elements.version.value,
      }),
      t('ops.saved', 'Limits saved'),
      loadOperational);
  });

  $('#operational-reset').addEventListener('click', () => {
    // Through saveForm like a save, because it is one: putting every value back
    // to the file is a decision, and what was typed before it is discarded on
    // purpose rather than kept from the reload.
    saveForm($('#form-operational'),
      () => api('/settings/operational', { method: 'PUT', body: JSON.stringify({}) }),
      t('ops.reset.done', 'All values follow the configuration file again'),
      loadOperational);
  });
}

async function loadOperational() {
  fillOperationalForm(await api('/settings/operational'));
}

// ----------------------------------------------------------------- updating

/**
 * Whether the image updater has answered that it replaced nothing.
 *
 * Asked of the version card's own state rather than of the announcement stream:
 * the stream can still be carrying a cancellation from an earlier press, while
 * an outcome on the card belongs to this one, because the request clears the
 * last.
 */
async function theImageUpdateChangedNothing() {
  try {
    return Boolean((await api('/settings/update'))?.imageOutcome);
  } catch {
    return false;
  }
}

/**
 * What version is running, whether a newer one exists, and what can be done
 * about it here.
 *
 * The card says something true on every deployment, which is the whole
 * difficulty: a single binary can fetch its successor and put it in its own
 * place, and a container cannot - a binary swapped inside one is undone by the
 * next recreate, which is the moment somebody is most certain the update took.
 * So where installing would not last, the card says what to run instead rather
 * than offering a button that reverts itself.
 */
async function loadUpdate() {
  const card = $('#update-card');
  if (!card) return;

  // Everybody who can reach this screen, and nobody narrower: a card that appears
  // for some of the people who got here and not others is a rule nobody can hold
  // in their head while using it.
  if (!can('settings:manage')) {
    card.hidden = true;

    return;
  }

  let state;

  try {
    state = await api('/settings/update');
  } catch {
    // A failed lookup is not a broken installation, and this is the one card on
    // the screen that depends on somebody else's service being up.
    card.hidden = true;

    return;
  }

  card.hidden = false;
  redrawable('update', () => renderUpdate(state));
}

function renderUpdate(state) {
  const running = t('update.running', 'This installation runs {0}')
    .replace('{0}', state.running);

  const line = $('#update-state');
  const hint = $('#update-hint');
  const button = $('#update-now');
  const notes = $('#update-notes');
  const problem = $('#update-problem');
  const byHand = $('#update-by-hand');

  button.hidden = !state.available;
  byHand.hidden = true;
  notes.hidden = !state.url;

  if (state.url) notes.href = state.url;

  problem.hidden = !state.problem;

  // The server's own words for a lookup that failed - what went wrong reaching
  // somebody else's service is not a fixed set of sentences.
  if (state.problem) {
    // The sentence in the reader's language, and whatever the feed actually said
    // folded away underneath - the same shape every other failure here takes.
    // It used to be pasted on the end, so a German screen ended with a line of
    // somebody else's English: "… konnte nicht abgefragt werden: the release feed
    // answered 403".
    showRefusal(problem, {
      message: t('update.unreachable', 'Could not ask for the newest version'),
      detail: state.problem,
    });
  }

  // What the last image update came to, where it left this container running.
  // On the card, which is where whoever pressed the button looks; the banner
  // every screen saw has already been taken down.
  const image = $('#update-image');
  image.hidden = !state.imageOutcome;

  if (state.imageOutcome === 'none') {
    image.textContent = t('update.imageNothingNewer',
      'The last image update found nothing newer than the image this runs, so '
      + 'nothing was changed. Where QUBITDESK_VERSION names a version, the image follows '
      + 'that setting rather than this card.');
  } else if (state.imageOutcome) {
    showRefusal(image, {
      message: t('update.imageFailed',
        'The last image update did not work, and nothing was changed.'),
      detail: state.imageProblem,
    });
  }

  hint.hidden = false;

  if (!state.enabled) {
    line.textContent = running;
    hint.textContent = t('update.off',
      'Checking for new versions is switched off on this installation (UPDATE_CHECK).');

    return;
  }

  // Already downloaded and waiting. Said before anything else, or somebody who
  // has taken the update is offered it again.
  if (state.pending) {
    line.textContent = t('update.pending', '{0} is downloaded and starts with the next restart.')
      .replace('{0}', state.pending);

    hint.textContent = state.restartable
      ? t('update.pendingRestart', 'Use the restart above, or restart the application yourself.')
      : t(`restart.unsupported.${state.restartCode || 'other'}`,
        'Restart the application the way it was started.');

    return;
  }

  // A build not made from a release calls itself "dev" and cannot be ranked
  // against anything. Saying "dev is the newest version" would be untrue, and
  // the sort of untrue that stops somebody looking further.
  if (!state.comparable) {
    line.textContent = running;
    hint.textContent = state.latest
      ? t('update.unversioned', 'This build was not made from a release, so there is '
        + 'nothing to compare. The newest published version is {0}.')
        .replace('{0}', state.latest)
      : t('update.unversionedAlone', 'This build was not made from a release.');

    return;
  }

  if (!state.newer) {
    line.textContent = state.latest
      ? t('update.current', '{0} is the installed version.').replace('{0}', state.running)
      : running;

    hint.hidden = true;

    return;
  }

  line.textContent = t('update.found', '{0} is available. This installation runs {1}.')
    .replace('{0}', state.latest).replace('{1}', state.running);

  const promise = state.restartable
    ? t('update.willRestart', 'The download is checked against the release’s own checksum. '
      + 'The application restarts itself afterwards.')
    : t('update.willAskRestart', 'The download is checked against the release’s own '
      + 'checksum. Afterwards the application has to be restarted by hand — this '
      + 'platform cannot restart itself.');

  // Before anything that describes the download: there is none on offer, and
  // the card said there was beside a button that had gone.
  if (state.why === 'noBinary') {
    hint.textContent = t('update.noBinary',
      'The release published no build for this platform, so it cannot be installed '
      + 'from here. The release page says what it offers.');

    return;
  }

  // A container with an updater beside it takes the whole image, and what the
  // button does then is different enough to say plainly: it is not this
  // application replacing its own binary, it is something else replacing this
  // container.
  if (state.byImage) {
    hint.textContent = t('update.byImage',
      'A new image is pulled and this container is recreated from it, then the '
      + 'image it replaced is removed. The application is away for up to a minute '
      + 'and comes back as the new version - this page waits for it.');

    return;
  }

  // A container without one is not offered a button, and is told what to run.
  //
  // Swapping the binary works there and does not last: it changes this
  // container and not the image it was made from, so the next recreate brings
  // the old version back - and a recreate is how a container deployment applies
  // anything. An update that reverts on a day nobody connects to the button
  // they pressed is worse than no button.
  if (!state.installable) {
    hint.textContent = t('update.inContainer',
      'This runs in a container, where a replaced binary is undone the next time '
      + 'the container is recreated. Update the image by hand: '
      + 'docker compose pull && docker compose up -d - or add '
      + 'deploy/compose.update.yaml to the deployment and this card will do it.');

    // That command is Compose's with its overlays listed in COMPOSE_FILE. The
    // guide recommends pinning the version and describes overlays given with -f
    // and a bare docker run, and it does not take any of those as it stands.
    byHand.hidden = false;

    return;
  }

  hint.textContent = promise;
}

/**
 * Waits out a process that is replacing itself, and says how it went.
 *
 * The restart button and the update button both end here, because both leave
 * the application starting again and both have to tell somebody whether it came
 * back. Written out twice, the two endings had already drifted: the same
 * translation key was given two different English fallbacks, one with a hyphen
 * and one with an em dash, so which sentence an untranslated screen showed
 * depended on which button had been pressed.
 *
 * The screen is refreshed before the good news rather than after it: refreshAll
 * redraws every card from the process that has just come back, and a message
 * put up first is a message competing with that.
 *
 * givenUp is asked on every look, and ends the wait when the answer is that no
 * restart is coming. An image update that found nothing newer, or failed,
 * leaves this process running - and without it the screen sat under the
 * overlay for the whole five minutes and then called the application slow. The
 * card says what the answer was, so the card is what is redrawn; the banner
 * every screen saw has already been taken down by the server.
 */
async function settleAfterRestart(previous, done, patience, givenUp = async () => false) {
  const overlay = $('#restart-overlay');
  const cameBack = await waitForRestart(previous, patience, givenUp);

  // The installer explains itself, and nothing on this page applies to it any
  // more: the overlay stays up until the page it asked for replaces this one.
  if (cameBack === 'installer') {
    window.location.reload();

    return;
  }

  if (cameBack) {
    // A different build came back, so everything in this tab is last version's.
    //
    // This was the one tab that did not reload. Every other open one did: the
    // announcement stream drops when the application goes away, reconnects to
    // the new one, and reloads because the last thing it heard was that a
    // restart was coming. The tab that pressed the button ran this instead,
    // which refreshed every card from the new server and left the script, the
    // stylesheet and the markup exactly as the old version had built them - so
    // an update that changed the interface showed nothing at all until somebody
    // reloaded by hand.
    //
    // And it was worse than doing nothing, because refreshAll below restarts
    // the announcement stream, and restarting it clears the record of what was
    // last announced. The reconnection that would have reloaded this tab a
    // moment later found nothing to act on. The one tab that knew an update had
    // happened was the one that forgot.
    //
    // Decided on the version rather than on which button was pressed. A restart
    // that comes back as the same build changed no assets, and throwing away
    // the scroll position, the open card and whatever is half-typed would be a
    // cost with nothing bought by it.
    //
    // The overlay is left standing on purpose: hiding it and then reloading is
    // a flash of a screen nobody gets to use.
    if (await theVersionChanged()) {
      sayAfterTheReload(done);
      window.location.reload();

      return;
    }

    overlay.hidden = true;
    await refreshAll();
    toast(done, 'ok');

    return;
  }

  if (await givenUp()) {
    overlay.hidden = true;
    await loadUpdate();

    return;
  }

  // Not an error as such: it may still be coming back. Saying that is more use
  // than a spinner that never stops.
  overlay.hidden = true;
  toast(t('restart.slow',
    'The application has not answered yet. It may still be starting - please '
    + 'reload the page in a moment.'), 'error');
}

/**
 * Whether the process that came back is a different build from the one that
 * built this page.
 *
 * /branding rather than the version card: it is one small public answer that
 * every deployment gives, it is the same one this page read at start-up, and it
 * needs no permission - so this holds for whoever happened to press the button.
 *
 * A failure is not a version change. The application has only just come back and
 * one refused request is not evidence of anything; saying "no" leaves the screen
 * exactly as it was, which is the outcome that loses nothing.
 *
 * Asked as the page's own question: the stream asks it whenever it comes back,
 * which on a network that drops for a moment now and then is often, and counted
 * as somebody being there it kept the session of a screen nobody was at.
 */
async function theVersionChanged() {
  if (!loadedVersion) return false;

  try {
    const branding = await api('/branding', { background: true });

    return Boolean(branding?.version) && branding.version !== loadedVersion;
  } catch {
    return false;
  }
}

/** Where a message waits out a reload. */
const AFTER_RELOAD_KEY = 'qubitdesk_after_reload';

/**
 * Keeps one sentence for the document that comes next.
 *
 * Somebody pressed a button and is owed the answer to it, and the answer arrives
 * after the page it was pressed on has been thrown away. Without this the update
 * would finish in silence: the overlay goes, a new document appears, and nothing
 * on it says that what was asked for actually happened.
 *
 * sessionStorage rather than a query parameter: it belongs to this tab, it does
 * not survive into a bookmark, and it does not put a message in the address bar
 * that a reload would show again.
 */
function sayAfterTheReload(message) {
  try {
    window.sessionStorage.setItem(AFTER_RELOAD_KEY, message);
  } catch {
    // A browser with no storage, or one refusing it. The reload is the point and
    // it still happens; only the sentence is lost.
  }
}

/**
 * Says it, once.
 *
 * Removed before it is shown rather than after, so a failure to draw it cannot
 * leave a message that reappears on every load for the rest of the session.
 */
function saySoAfterTheReload() {
  let message = null;

  try {
    message = window.sessionStorage.getItem(AFTER_RELOAD_KEY);
    window.sessionStorage.removeItem(AFTER_RELOAD_KEY);
  } catch {
    return;
  }

  if (message) toast(message, 'ok');
}

// ------------------------------------------------------------------- backups

/** The backup card's last answer, kept so a change of language redraws it. */
let backupState = null;

/**
 * Reads the backup card: the plan, the backups kept, and whether one can be made
 * at all. Only for an account that may administer the installation, as the
 * server asks: a backup is all of it.
 */
async function loadBackups() {
  const card = $('#backup-card');
  if (!card) return;

  if (!can('settings:manage')) {
    card.hidden = true;

    return;
  }

  backupState = await api('/settings/backups');
  card.hidden = false;
  redrawable('backups', drawBackups);
}

function drawBackups() {
  const state = backupState;
  if (!state) return;

  // Without the passphrase the server refuses every backup, so the button is not
  // offered and the card says what to set instead.
  const off = $('#backup-off');
  off.hidden = state.enabled;
  off.textContent = fillIn(t('backup.off',
    'No backup is made until BACKUP_PASSPHRASE is set on the server - at least {0} '
    + 'characters - and the application restarted. Every backup is sealed with it, and '
    + 'an unsealed one is not offered.'), [state.minPassphraseLength]);
  $('#backup-now').hidden = !state.enabled;

  $('#backup-folder').textContent = fillIn(t('backup.folder', 'Kept in {0} on the server.'), [state.folder]);

  const form = $('#form-backup-plan');
  if (!beingEdited(form)) {
    form.elements.schedule.value = state.schedule ?? '';
    form.elements.keep.value = String(state.keep);
    form.elements.version.value = state.version ?? '';
  }

  form.elements.keep.max = String(state.maxKeep);

  const rows = (state.backups ?? []).map((kept) => el('tr', { 'data-record': kept.name },
    el('td', { text: fmtMoment(kept.made) }),
    el('td', { class: 'num', text: fmtFileSize(kept.size) }),
    el('td', { class: 'actions' },
      el('button', {
        type: 'button',
        class: 'link',
        'data-action': 'download',
        text: t('backup.download', 'download'),
        onclick: () => mutate(() => downloadBackup(kept.name), null, null),
      }),
      deleteButton({
        label: kept.name,
        path: `/settings/backups/${encodeURIComponent(kept.name)}`,
        message: t('backup.deleted', 'Backup deleted'),
        things: THINGS.backups,
        after: loadBackups,
      })),
  ));

  fillTable($('#table-backups tbody'), rows, 3, t('backup.none', 'No backup has been kept yet.'));
}

/** Saves a kept backup under its own name, which says when it was made. */
async function downloadBackup(name) {
  saveBlob(await fetchFile(`${API}/settings/backups/${encodeURIComponent(name)}`), name);
}

/** A file's size in the unit it is read in, written the reader's way: a kilobyte at the least, because a file of a few words is not empty. */
function fmtFileSize(bytes) {
  const megabytes = bytes >= 1024 * 1024;

  return new Intl.NumberFormat(activeLocale(), {
    style: 'unit',
    unit: megabytes ? 'megabyte' : 'kilobyte',
    maximumFractionDigits: megabytes ? 1 : 0,
  }).format(megabytes ? bytes / (1024 * 1024) : Math.max(1, Math.round(bytes / 1024)));
}

/**
 * Making one downloads it as well - what somebody pressing "Back up now" wants
 * is the file - and saving the plan answers with the whole card, drawn from
 * what was kept rather than from what was typed.
 */
function wireBackups() {
  $('#backup-now')?.addEventListener('click', () => mutate(
    () => api('/settings/backups', { method: 'POST' }),
    t('backup.madeNow', 'Backup made'),
    async (made) => {
      await loadBackups();
      await downloadBackup(made.name);
    },
  ));

  $('#form-backup-plan')?.addEventListener('submit', (e) => {
    e.preventDefault();

    const form = e.target;

    saveForm(form, () => putOpened(form, '/settings/backups/plan', {
      schedule: form.elements.schedule.value.trim(),
      keep: Number(form.elements.keep.value),
      version: form.elements.version.value,
    }), t('admin.saved', 'Settings saved'), (state) => {
      backupState = state;
      redrawable('backups', drawBackups);
    });
  });
}

/**
 * The button that asks the release feed now.
 *
 * The card is drawn from an answer the server keeps for six hours, because the
 * feed allows sixty unauthenticated requests an hour per address and every open
 * card would otherwise spend them. That is right for a screen refreshing itself
 * and wrong for the minute after somebody publishes a release, when the card
 * states the version before it and is not going to change its mind until the
 * evening.
 *
 * The whole state comes back, so the card is redrawn from the answer rather than
 * loaded again - one request, and the same rendering path a fresh load takes.
 */
function wireUpdateCheck() {
  const button = $('#update-check');
  if (!button) return;

  button.addEventListener('click', async () => {
    const wasSaying = button.textContent;

    // Hold the width the button already has, for as long as it says something
    // else.
    //
    // "Wird gesucht ..." is not the width of "Aktualisierung suchen", so swapping
    // the label resized the button, which moved the row, which shifted the card -
    // and swapping it back a moment later moved everything home again. Pressing
    // it made the card twitch.
    //
    // Measured rather than set in the stylesheet, because the two labels are
    // different widths in every language and a number that fits both in German
    // is a gap in English. Through the CSSOM rather than a style attribute: the
    // policy forbids the attribute, and this is the same distinction the chart
    // export had to learn.
    button.style.minWidth = `${button.offsetWidth}px`;

    const giveBack = holdFocus(button);

    button.disabled = true;
    button.textContent = t('update.checking', 'Looking …');

    try {
      const state = await api('/settings/update/check', { method: 'POST' });

      redrawable('update', () => renderUpdate(state));

      // And the banner, which is the same answer put where whoever is not on
      // this screen would see it. It stays up until it stops being true: a
      // version that exists goes on existing after the card has scrolled away.
      showReleaseState(state);
    } catch (err) {
      // Including "asked a moment ago", which is a sentence rather than a
      // failure: the answer on the card is current, and saying so is better than
      // a button that appears to do nothing.
      toastFailure(err);
    } finally {
      button.disabled = false;
      button.textContent = wasSaying;
      button.style.minWidth = '';
      giveBack();
    }
  });
}

function wireUpdate() {
  const button = $('#update-now');
  if (!button) return;

  button.addEventListener('click', async () => {
    const proceed = await confirmDialog({
      title: t('update.title', 'Version'),
      text: t('update.confirm',
        'Download the new version and install it? The application restarts afterwards.'),
      confirmLabel: t('update.install', 'Download and install'),
    });

    if (!proceed) return;

    // The same overlay a restart uses, and for the same reason: this takes tens
    // of seconds - a thirty-megabyte download and a hash over it - and the thin
    // strip at the top of the page is not enough to say "do not press that
    // again". It also keeps the screen from being used while the binary
    // underneath it is being replaced.
    const overlay = $('#restart-overlay');
    const status = $('#restart-status');
    const previous = restartStartedAt;

    overlay.hidden = false;
    status.textContent = t('update.downloading',
      'Downloading and checking the new version …');

    let state;

    try {
      state = await api('/settings/update', { method: 'POST' });
    } catch (err) {
      overlay.hidden = true;
      toastFailure(err);

      return;
    }

    // Something else is replacing this container, so there is nothing to ask
    // for: the wait is the whole of what is left to do.
    //
    // This used to fall through to the restart below, and the result was the
    // opposite of an update. The POST stopped the application; its restart
    // policy started the same container again from the same, old image; and the
    // updater's recreate arrived into the middle of that. The version that came
    // back was whichever won, which was usually the one that was already there -
    // reported as "it did not restart, and nothing changed".
    if (state?.byImage) {
      status.textContent = t('update.replacing',
        'A new image is being pulled and this container replaced …');

      await settleAfterRestart(previous,
        t('update.done', 'The new version is running.'), IMAGE_UPDATE_TIMEOUT_MS,
        theImageUpdateChangedNothing);

      return;
    }

    // In place. What happens next is the difference this card exists to say: a
    // platform that can replace its own process does it now, and one that
    // cannot has to be restarted by somebody.
    if (!state?.restartable) {
      overlay.hidden = true;
      await loadUpdate();
      await loadRestart();

      toast(t('update.installedRestart',
        'The new version is in place. Restart the application to use it.'), 'ok');

      return;
    }

    status.textContent = t('restart.waitingHint',
      'Waiting for the application to come back …');

    try {
      await api('/settings/restart', { method: 'POST' });
    } catch (err) {
      overlay.hidden = true;
      await loadUpdate();

      toastFailure(err, t('restart.failed', 'The restart could not be started'));

      return;
    }

    // This used to read "refreshAll rather than location.reload()", on the
    // grounds that refreshing every screen from the new process leaves the
    // reader where they were and a reload would not. Half of that is true and
    // the half it missed is the one that matters: refreshAll reloads the data,
    // and the script, the stylesheet and the markup in this tab are still the
    // ones the *previous* version wrote. So an update that changed anything
    // about the interface showed none of it until somebody reloaded by hand,
    // and the version in the footer - offered as the proof it had worked - was
    // the one thing that did update, which made it look like it had.
    //
    // settleAfterRestart now decides by what came back: a different build
    // reloads, the same build refreshes.
    await settleAfterRestart(previous, t('update.done', 'The new version is running.'));
  });
}

// ----------------------------------------------------------------- restart

/**
 * What each pending setting is called on screen.
 *
 * The server names the setting and leaves the wording here, so the list is
 * translated like everything else rather than arriving as a sentence in one
 * language.
 */
function pendingLabel(setting) {
  switch (setting) {
    case 'logLevel': return t('tel.logLevel', 'Log level');
    case 'metrics': return t('tel.metrics', 'Metrics endpoint');
    case 'traceExporter': return t('tel.exporter', 'Trace exporter');
    case 'tracerUrl': return t('tel.urlShort', 'Collector');
    case 'tracerRatio': return t('tel.ratioShort', 'Share of traces recorded');
    case 'database': return t('admin.database', 'Database connection');
    case 'databasePassword': return t('restart.dbPassword', 'Database password');
    case 'directorySchedule': return t('sync.scheduleShort', 'Directory schedule');
    default: return setting;
  }
}

/**
 * What a value reads as on the card.
 *
 * "" would look like a rendering fault. A switch arrives as "on" or "off" and a
 * share the way the form takes it, which is the API's vocabulary rather than
 * the reader's.
 */
function pendingValue(setting, value) {
  if (value === '') return t('restart.none', 'none');

  if (setting === 'metrics' && value === 'on') return t('restart.on', 'on');
  if (setting === 'metrics' && value === 'off') return t('restart.off', 'off');
  if (setting === 'tracerRatio' && Number.isFinite(Number(value))) return fmtShare(Number(value));

  return value;
}

/**
 * Shows what is waiting for a restart, and offers one.
 *
 * The comparison is the server's: it knows what this process started with and
 * what is stored, and working it out again here would be a second place for the
 * answer to be wrong in.
 */
async function loadRestart() {
  const banner = $('#restart-banner');
  if (!banner) return;

  // The same permission the screen that causes this needs. The banner is on
  // every screen rather than behind the tab the card sits on, so who may see it
  // is decided here rather than inherited from where it sits.
  if (!can('settings:manage')) {
    banner.hidden = true;

    const card = $('#restart-card');
    if (card) card.hidden = true;

    return;
  }

  const state = await api('/settings/restart');
  restartStartedAt = state.startedAt ?? '';

  const pending = state.pending ?? [];
  restartWaiting = pending.length > 0;

  // Only when something is actually waiting.
  //
  // It used to stay on screen wherever restarting is impossible - on Windows,
  // which has no execve - whether anything was pending or not, on the reasoning
  // that this is a standing property of the installation and worth knowing. It
  // is worth knowing at the moment it matters, which is when you have just saved
  // something that needs a restart. A notice that is always there is furniture:
  // it is read once, and after that it is the thing you look past.
  //
  // Nothing is lost by waiting. The card says what restarting does here and why
  // it cannot, whether or not anything is pending, and it is one press away
  // whether or not this notice is up.
  banner.hidden = pending.length === 0;

  const list = $('#restart-card-pending');
  list.replaceChildren(...pending.map((change) => {
    const label = el('strong', { text: pendingLabel(change.setting) });

    // One entry deliberately arrives without a before and an after: the database
    // password changed, and the server will not put the old one beside the new
    // one on a screen. "Passwort: none → none" reads as a fault rather than as
    // the discretion it is, so the name of the setting stands on its own.
    if (!change.running && !change.stored) return el('li', {}, label);

    return el('li', {}, label,
      el('span', { class: 'from', text: `: ${pendingValue(change.setting, change.running)} → ` }),
      el('strong', { text: pendingValue(change.setting, change.stored) }));
  }));

  const waiting = pending.length > 0;

  // The hint promises a list of saved changes and the list follows it, so both
  // go when there are none. On the card, which is where they live now: the
  // banner is the notice and points at this.
  $('#restart-card-hint').hidden = !waiting;
  $('#restart-card-pending').hidden = !waiting;

  // One sentence saying how many, with the way to the card inside it.
  //
  // The banner is only up while something is waiting, so this is always the
  // count - there is no "nothing is waiting" wording, because nobody could read
  // it.
  //
  // The link is a word in the sentence rather than a control beside it: what
  // somebody wants to press is the thing being talked about, and a button
  // reading "go to the restart" next to a sentence about a restart is the same
  // word twice. Split on the placeholder, so a translator decides where in
  // their sentence it falls.
  const summary = $('#restart-summary');

  if (summary) {
    summary.textContent = '';

    // Split on the placeholder rather than on a marker put through the filler:
    // where the link falls in the sentence is the translator's business, and
    // the two halves are whatever they wrote around it - the count included,
    // which is why both are filled. The verb belongs to the restart rather than
    // to the settings in both languages, because one setting is the usual case
    // and "1 saved setting(s) are waiting" agreed with none.
    const [before, after] = t('restart.summary',
      'A {1} is pending for {0} saved setting(s).').split('{1}');

    summary.append(fillIn(before ?? '', [pending.length]));

    const link = el('button', {
      type: 'button',
      class: 'link-button',
      id: 'restart-open',
      text: t('restart.open', 'restart'),
    });

    link.addEventListener('click', openTheRestartCard);
    summary.append(link);

    summary.append(fillIn(after ?? '', [pending.length]));
  }

  // What the button does, said before it is pressed rather than found out
  // afterwards.
  const description = state.mode === 'container'
    ? t('restart.modeContainer',
      'This installation runs in a container. The button stops it, and your '
      + 'container manager starts it again - which it only does under a restart '
      + 'policy that also restarts a container that ended without an error: '
      + 'always or unless-stopped, not on-failure. The deployment shipped with '
      + 'this application sets one.')
    : t('restart.modeProcess',
      'The application replaces itself, so it is never not running.');

  // Translated here rather than shown as it arrives: the server writes this in
  // English at the point the limitation is decided, which is right for a log and
  // wrong for the person reading the screen.
  //
  // Keyed on the code rather than on one sentence for every refusal. There is more
  // than one: Windows has no execve, and on unix the running binary can fail to be
  // located. A single translated sentence would tell a Linux reader they are on
  // Windows and throw away the diagnostic that named the real fault. The server's
  // own wording is the fallback, so a reason nobody has translated still says
  // something true.
  const refusal = state.supported
    ? ''
    : t(`restart.unsupported.${state.reasonCode || 'other'}`, state.reason ?? '');

  // Offered only where pressing it would actually work. Where it would not, the
  // reason is shown instead of a button that fails on click.
  showRestartControls('#restart-card-mode', '#restart-card-now',
    '#restart-card-unsupported', description, refusal, state.supported, true);

  // The card appears for the same reason the notice does, and goes with it.
  //
  // It was always on screen for a while, so that a restart could be asked for
  // on purpose and so the screen said what one would do here. What that
  // produced was a card offering a restart beside the version card offering an
  // update - and the update button restarts by itself, so the two read as two
  // ways to do one thing, one of which is the wrong one.
  //
  // A restart on its own is not a thing anybody wants; it is what some other
  // change needs. So the card is here when something needs it and says what,
  // and the update looks after its own.
  const card = $('#restart-card');
  if (card) card.hidden = !waiting;
}

/**
 * Writes one set of restart controls: what it would do, the button, the reason
 * there is none.
 *
 * Two sets exist and they show the same answer - the banner and the card - so
 * this is called twice rather than written twice. The only thing that differs
 * is when the description is worth showing: in the banner it belongs to the
 * moment something is waiting, and in the card it is the whole point.
 */
function showRestartControls(modeSelector, buttonSelector, refusedSelector,
  description, refusal, supported, describe) {
  const mode = $(modeSelector);

  if (mode) {
    mode.textContent = description;
    mode.hidden = !supported || !describe;
  }

  const button = $(buttonSelector);
  if (button) button.hidden = !supported;

  const refused = $(refusedSelector);

  if (refused) {
    refused.textContent = refusal;
    refused.hidden = supported;
  }
}

/** The identity of the running process, to tell a restart from a hiccup. */
let restartStartedAt = '';

/** Whether anything is stored that the running process has not picked up. */
let restartWaiting = false;

/**
 * Reports a save on one of the cards the framework only reads while starting.
 *
 * Both of them used to announce "Applied on the next start" unconditionally, so
 * pressing Save on a form you had only looked at, or twice in a row, promised a
 * restart that would change nothing. The server already knows which it was: the
 * restart card is a comparison of what is running against what is stored, so an
 * empty list after the save means nothing is waiting.
 *
 * Call it after loadRestart, which is what fills that in - the save paths reload
 * the card anyway, so this costs no request of its own.
 */
function announceSave() {
  toast(restartWaiting
    ? t('admin.restartNeeded', 'Saved. Applied on the next start.')
    : t('admin.saved', 'Settings saved'), 'ok');
}

/** How long to wait for the application to come back before giving up on it. */
const RESTART_TIMEOUT_MS = 60000;

/**
 * And how long where a new image has to be fetched first.
 *
 * A restart is this process starting again, which is seconds. Replacing the
 * image is a download of some tens of megabytes over whatever connection the
 * server has, then a container recreated from it - and on a small machine at
 * the end of a domestic line that is minutes, not seconds. Giving up at one
 * would tell somebody it had failed while it was still working.
 */
const IMAGE_UPDATE_TIMEOUT_MS = 5 * 60000;

/**
 * Waits for a different process to answer.
 *
 * Polling for "does it respond" is not enough: replacing the process image takes
 * milliseconds, and a poll that misses that gap would report success without
 * anything having happened. The start time changing is what proves it.
 *
 * Answers 'installer' when that is what came back - see theInstallerAnswers.
 *
 * givenUp ends the wait early, with the same answer as running out of patience;
 * see settleAfterRestart.
 */
async function waitForRestart(previousStartedAt, patience = RESTART_TIMEOUT_MS,
  givenUp = async () => false) {
  const deadline = Date.now() + patience;

  while (Date.now() < deadline) {
    await new Promise((resolve) => { setTimeout(resolve, 1000); });

    if (await givenUp()) return false;

    try {
      const state = await api('/settings/restart');
      if (state.startedAt && state.startedAt !== previousStartedAt) return true;
    } catch {
      // Expected while it is down: the connection is refused, or the session
      // has not been read back out of the database yet.
      if (await theInstallerAnswers()) return 'installer';
    }
  }

  return false;
}

/**
 * Whether the installer, rather than the application, answers on this address.
 *
 * What a restart comes back as when no connection is left: it reads the
 * configuration afresh, so a connection file that was removed - which is how the
 * manual brings the installer back - takes the installation to its installer.
 * That answers every path with its page, so the wait read it as an application
 * not up yet and said after a minute that it might still be starting, of
 * something that had been answering all along. Told apart the way the
 * installer's own page tells them apart: it answers /install/state with JSON,
 * where the application answers with a document.
 */
async function theInstallerAnswers() {
  try {
    const res = await reach('/install/state', { cache: 'no-store' });

    return res.ok && (res.headers.get('content-type') || '').includes('json');
  } catch {
    return false;
  }
}

/**
 * Takes whoever pressed it to the card that performs the restart.
 *
 * The banner restarts nothing; it says one is waiting and leads to where it
 * happens. One button for one action, in the one place the detail is - which is
 * what stops the notice and the control drifting apart.
 */
function openTheRestartCard() {
  bringIntoView('admin', $('#restart-card'), 'center');
}

/**
 * Wires the one button that restarts the application.
 *
 * One button, and that is the design rather than the current state: the banner
 * says a restart is waiting and leads to the card, it does not perform one - see
 * openTheRestartCard. This took a button as an argument because there were two,
 * and kept taking one after the second was deliberately removed, which left a
 * function whose parameter existed to describe a choice nobody has.
 */
function wireRestart() {
  const button = $('#restart-card-now');
  if (!button) return;

  button.addEventListener('click', async () => {
    const proceed = await confirmDialog({
      title: t('restart.title', 'Restart'),
      text: t('restart.confirm',
        'Restart the application? Anyone working in it will have to reload the page.'),
      confirmLabel: t('restart.now', 'Restart now'),
    });

    if (!proceed) return;

    const overlay = $('#restart-overlay');
    const status = $('#restart-status');
    const previous = restartStartedAt;

    overlay.hidden = false;
    status.textContent = t('restart.waitingHint', 'Waiting for the application to come back …');

    try {
      await api('/settings/restart', { method: 'POST' });
    } catch (err) {
      overlay.hidden = true;
      toastFailure(err, t('restart.failed', 'The restart could not be started'));

      return;
    }

    await settleAfterRestart(previous,
      t('restart.done', 'The application has restarted and the settings are in force.'));
  });
}

// ------------------------------------------------------ revealing a password

/**
 * Draws the eye, with a slash that is shown only while the password is readable.
 *
 * Built here rather than written into the markup because the button itself is,
 * and inline rather than fetched because the Content-Security-Policy allows no
 * external origin at all. createElementNS, not createElement: an <svg> built in
 * the HTML namespace parses without complaint and renders nothing.
 */
function passwordToggleIcon() {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');

  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('width', '18');
  svg.setAttribute('height', '18');
  svg.setAttribute('fill', 'none');
  svg.setAttribute('stroke', 'currentColor');
  svg.setAttribute('stroke-width', '2');
  svg.setAttribute('stroke-linecap', 'round');
  // The button already carries the label; the drawing would only repeat it.
  svg.setAttribute('aria-hidden', 'true');

  const outline = document.createElementNS(ns, 'path');
  outline.setAttribute('d', 'M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12z');

  const pupil = document.createElementNS(ns, 'circle');
  pupil.setAttribute('cx', '12');
  pupil.setAttribute('cy', '12');
  pupil.setAttribute('r', '3');

  const slash = document.createElementNS(ns, 'path');
  slash.setAttribute('d', 'M3 3l18 18');
  slash.setAttribute('class', 'password-slash');

  svg.append(outline, pupil, slash);

  return svg;
}

/**
 * Labels the button for what pressing it will do.
 *
 * The key is kept on the element as well as applied, so switching language
 * re-labels it through applyLanguage instead of leaving the last language's
 * word on a button nobody looks at twice - for the tooltip as well as the
 * label, and with the English of this state beside each: applyLanguage
 * otherwise copies its English from whatever the button says the first time it
 * is translated, which is the other state's word once it has been pressed, and
 * German on a page that was German when the button was made.
 */
function labelPasswordToggle(button, revealed) {
  const key = revealed ? 'password.hide' : 'password.reveal';
  const english = revealed ? 'Hide the password' : 'Show the password';
  const label = revealed
    ? t('password.hide', 'Hide the password')
    : t('password.reveal', 'Show the password');

  button.dataset.i18nAria = key;
  button.dataset.i18nAriaSource = english;
  button.dataset.i18nTitle = key;
  button.dataset.i18nTitleSource = english;
  button.setAttribute('aria-label', label);
  button.title = label;
  button.setAttribute('aria-pressed', String(revealed));
  button.classList.toggle('revealed', revealed);
}

/**
 * Puts every revealed password back behind its dots.
 *
 * wirePasswordReveal says when that should happen - "when the form is submitted
 * or the page is left" - and only the submit was wired. Nothing re-renders these
 * inputs, so a field left showing stayed showing: through a screen change, and
 * through a sign-out, which resets the form's value and does nothing to its type.
 * The next person at that desk then typed their password into a box that showed
 * it.
 *
 * Found by the wrapper rather than by a list, for the same reason the button is
 * given by selector: the next password field added gets this without anybody
 * remembering to ask.
 */
function hideEveryRevealedPassword() {
  for (const field of $$('.password-field')) {
    const input = field.querySelector('input[type="text"]');
    if (!input) continue;

    input.type = 'password';

    const button = field.querySelector('button.password-toggle');
    if (button) labelPasswordToggle(button, false);
  }
}

/**
 * Gives every password field a button that reveals what was typed.
 *
 * Every field, found by selector rather than listed, so the next one added gets
 * this without anyone remembering to ask. It matters most where the value is not
 * a password being recalled but one being transcribed - a database or bind
 * password copied from somewhere else, where a silent typo is answered minutes
 * later by "connection refused" and nothing on screen says which character was
 * wrong.
 *
 * The field goes back to being hidden when the form is submitted or the page is
 * left, because the browser is where it stays visible otherwise: nothing here
 * re-renders these inputs.
 */
function wirePasswordReveal(root = document) {
  for (const input of root.querySelectorAll('input[type="password"]')) {
    // Running twice would nest a second wrapper and a second button.
    if (input.parentElement?.classList.contains('password-field')) continue;

    const field = document.createElement('span');
    field.className = 'password-field';

    input.replaceWith(field);
    field.append(input);

    const button = document.createElement('button');
    // Not a submit: inside a form, a button with no type submits it, so the
    // first attempt to look at a password would send the form instead.
    button.type = 'button';
    button.className = 'password-toggle';
    button.append(passwordToggleIcon());
    labelPasswordToggle(button, false);

    button.addEventListener('click', () => {
      const revealed = input.type === 'password';
      input.type = revealed ? 'text' : 'password';
      labelPasswordToggle(button, revealed);

      // The caret goes back where it was: the type change moves focus off the
      // field in some browsers and puts it at the end in others, and continuing
      // to type is the normal next act.
      const caret = input.value.length;

      input.focus();
      input.setSelectionRange(caret, caret);
    });

    // Submitting is the end of looking at it. Left revealed, the value would
    // still be on screen behind whatever the save put there.
    input.form?.addEventListener('submit', () => {
      input.type = 'password';
      labelPasswordToggle(button, false);
    });

    field.append(button);
  }
}

// ------------------------------------------- export and import, table by table

/** Fetches a file and hands it to the browser to save under a readable name. */
async function downloadFile(url, name, extension, request = {}) {
  saveBlob(await fetchFile(url, request), `${name}-${todayISO()}.${extension}`);
}

/** Fetches a file; see reachFile for one that is refused. */
async function fetchFile(url, request) {
  const res = await reachFile(url, request);

  return res.blob();
}

/**
 * Asks for a file and answers with the response, whose content is still to be read, and
 * throws what is refused as api() does.
 *
 * Not api() itself: that one decodes JSON and would have to be taught about blobs,
 * and about not aborting a read that is a download.
 */
async function reachFile(url, request = {}) {
  const res = await reach(url, { credentials: 'same-origin', ...request });

  // Everything api() reads off an answer that is not its body. Only the body is
  // this function's own business - it wants a blob, which is why it asks
  // directly - and the rest means what it always means.
  noticePermissionChange(res.headers.get('X-Permissions-Revision'));

  if (!res.ok) {
    let body = null;
    try {
      body = await res.json();
    } catch {
      // An error page rather than JSON; the status carries the meaning.
    }

    throw refusalFrom(res, body);
  }

  return res;
}

/** Hands a file the page holds to the browser, to be saved under this name. */
function saveBlob(blob, filename) {
  const objectURL = URL.createObjectURL(blob);

  const link = el('a', { href: objectURL, download: filename });
  document.body.append(link);
  link.click();
  link.remove();

  // Released once the browser has taken it; a blob left behind holds the whole
  // file in memory for as long as the page is open.
  URL.revokeObjectURL(objectURL);
}

/**
 * Fetches a spreadsheet export.
 *
 * The language travels with the request, so the headings in the file are the ones
 * on the screen of whoever asked for it. It is a query parameter rather than the
 * account's setting: the file is about to be opened by the person looking at this
 * screen, in the language they are reading it in.
 */
async function downloadSheet(path, name) {
  const separator = path.includes('?') ? '&' : '?';

  await downloadFile(
    `${API}${path}${separator}lang=${encodeURIComponent(activeLanguage())}`, name, 'xlsx');
}

/**
 * Why a row of an imported file cannot be written, in the reader's language.
 *
 * The preview around it is translated - the headings, and the cells, down to a
 * status column reading "archiviert" because that is the word the file used - and
 * this column was English prose. The server writes it where the rule is enforced,
 * which is right for the log and wrong for the person who typed the row, so it
 * sends a code and the values its sentence interpolated as well, exactly as it
 * does for a refused request.
 */
function rowProblem(row) {
  if (!row.problem) return '';
  if (!row.problemCode) return row.problem;

  // A row refused for the shape of its values carries the column names, which are
  // not what the labels above the form say - the same case errorMessage handles,
  // and named from the same list so both screens use one word per field.
  if (row.problemCode === 'invalidFields') {
    const named = (row.problemValues ?? []).map(fieldName);

    return `${t('err.invalidFields', 'Invalid field(s)')}: ${named.join(', ')}`;
  }

  // Two prefixes, because some rows are refused by a rule the form enforces too -
  // a day over its ceiling is the same refusal whether it arrives one entry at a
  // time or eighty at once, and it already has a sentence under err.
  const sentence = t(`row.${row.problemCode}`, '') || t(`err.${row.problemCode}`, '');

  return sentence
    ? fillIn(sentence, refusalValues(row.problemCode, row.problemValues))
    : serversSentence(row.problem, row.problemCode, row.problemValues);
}

/**
 * What writing a row of an import would do, in the reader's words.
 *
 * The server says it of every row it could write: that it would create
 * something, change something or change nothing. Each has a colour of its
 * own, which the row's edge and the line over the table carry as well.
 */
const IMPORT_STATES = {
  new: () => t('import.state.new', 'new'),
  changes: () => t('import.state.changes', 'changes'),
  unchanged: () => t('import.state.unchanged', 'unchanged'),
  refused: () => t('import.state.refused', 'cannot be imported'),
};

/** The kinds of row in the order the line over the table counts them. */
const IMPORT_KINDS = ['new', 'changes', 'unchanged', 'refused'];

/**
 * What a row of a checked file is: refused where it cannot be written, and
 * otherwise what writing it would do.
 */
function importKind(row) {
  if (row.problem) return 'refused';

  return row.state || 'new';
}

/**
 * Whether a row of a kind can be ticked.
 *
 * Not a refused one, which cannot be written, and not one that changes
 * nothing, which has nothing to import: the maintainer asked on 2026-11-30
 * for both to be shown and not imported.
 */
function importable(kind) {
  return kind !== 'refused' && kind !== 'unchanged';
}

/** What a row's last cell says: why it is refused, or what writing it would do. */
function importRowSays(row) {
  const kind = importKind(row);

  if (kind === 'refused') return rowProblem(row);

  return IMPORT_STATES[kind]();
}

/** drawImportSaid fills a row's last cell: a refusal as its sentence, anything else as a mark in its colour. */
function drawImportSaid(cell, row) {
  const kind = importKind(row);

  cell.className = kind === 'refused' ? 'minus' : 'import-said';
  cell.replaceChildren(kind === 'refused'
    ? importRowSays(row)
    : el('span', { class: `import-state state-${kind}`, text: importRowSays(row) }));
}

/** importRowClass is the class of a row of the preview: its kind, and rejected where it is refused. */
function importRowClass(kind) {
  return kind === 'refused' ? 'rejected state-refused' : `state-${kind}`;
}

/**
 * Which rows of a checked file are to be written, and the tick boxes saying so.
 *
 * A row starts ticked if writing it would do something new. One that would
 * change nothing cannot be ticked at all, so that importing a file again
 * writes nothing twice, and neither can a refused one. A row that cannot be
 * ticked shows no box at all rather than a greyed one, at the maintainer's
 * request on 2026-12-01: a box nobody can tick offers nothing, and its row
 * already says why. The import is sent the other side - the rows left out -
 * and the old rule, one refused row refusing the whole file, is what a client
 * that sends none still gets.
 *
 * What a row is does not depend on which others are ticked - the first row to
 * name an account or a role is the one written, whatever else is left out - so
 * a file is checked once, and a tick changes nothing the check said.
 *
 * changed is called whenever a tick changes.
 */
function importChoice(result, changed) {
  const chosen = new Set((result?.rows ?? [])
    .filter((row) => importable(importKind(row)))
    .map((row) => row.row));
  const drawn = new Map();
  let all = null;

  const settle = () => {
    for (const [number, { box }] of drawn) box.checked = !box.disabled && chosen.has(number);

    if (all) {
      const open = [...drawn.values()].filter(({ box }) => !box.disabled);

      all.checked = open.length > 0 && open.every(({ box }) => box.checked);
      all.disabled = open.length === 0;
      all.hidden = all.disabled;
    }
  };

  const picked = () => [...drawn].filter(([number, { box }]) => !box.disabled && chosen.has(number)).length;

  return {
    settle,
    picked,

    /** Draws a row of the preview: its tick box, its cells, and what it says. */
    row(row, cells) {
      const box = el('input', {
        type: 'checkbox',
        class: 'import-pick',
        'aria-label': fillIn(t('import.pick', 'Import row {0}'), [row.row]),
      });

      const kind = importKind(row);

      box.disabled = !importable(kind);
      box.hidden = box.disabled;

      box.addEventListener('change', () => {
        if (box.checked) chosen.add(row.row);
        else chosen.delete(row.row);

        settle();
        changed();
      });

      const said = el('td');

      drawImportSaid(said, row);

      // In a label, as a table's selection is: the room around the box is what
      // a finger hits.
      const line = el('tr', { class: importRowClass(kind) },
        el('td', { class: 'pick' }, el('label', { class: 'pick-hit' }, box)), ...cells, said);

      drawn.set(row.row, { box, kind });

      return line;
    },

    /** The heading over the tick boxes, which ticks or unticks every row that can be. */
    head() {
      all = el('input', {
        type: 'checkbox',
        class: 'import-pick-all',
        'aria-label': t('import.pickAll', 'Import every row'),
      });

      all.addEventListener('change', () => {
        for (const [number, { box }] of drawn) {
          if (box.disabled) continue;

          if (all.checked) chosen.add(number);
          else chosen.delete(number);
        }

        settle();
        changed();
      });

      return el('th', { class: 'pick' }, el('label', { class: 'pick-hit' }, all));
    },

    /** The rows an import leaves out: the ones nobody ticked, and the refused ones. */
    leftOut: () => [...drawn]
      .filter(([number, { box }]) => box.disabled || !chosen.has(number))
      .map(([number]) => number)
      .join(','),

    /**
     * What is chosen, for the line over the table - counted against the rows
     * that can be imported, and said differently where none can be or none is
     * ticked: "0 of 2" over a file whose rows all change nothing read as though
     * the ticks had gone wrong. Labels rather than verbs, so that the sentence
     * reads the same for one row and for many.
     */
    summary() {
      if (drawn.size === 0) return '';

      const open = [...drawn.values()].filter(({ box }) => !box.disabled).length;

      if (open === 0) {
        return t('import.nothingImportable', 'No row of this file can be imported; the table says why for each.');
      }

      if (picked() === 0) return t('import.noneChosen', 'Nothing chosen to import yet: tick what should be imported.');

      if (open === drawn.size) return fillIn(t('import.chosen', 'Chosen to import: {0} of {1}'), [picked(), open]);

      return fillIn(t('import.chosenOf', 'Chosen to import: {0} · can be imported: {1} of {2}'),
        [picked(), open, drawn.size]);
    },

    /** How many rows of each kind the file has, each in its colour: the key to the rows' colours. */
    legend() {
      const counts = new Map();

      for (const { kind } of drawn.values()) counts.set(kind, (counts.get(kind) ?? 0) + 1);

      return IMPORT_KINDS.filter((kind) => counts.has(kind)).map((kind) => el('span', {
        class: `import-state state-${kind}`,
        text: `${counts.get(kind)} ${IMPORT_STATES[kind]()}`,
      }));
    },
  };
}

/**
 * Opens the check of a file over the screen: what the file would do, the rows to
 * tick, and the import itself.
 *
 * Asked for by the maintainer on 2026-11-30: the check stood under the card's
 * buttons, as long as the file was, on a card that already holds the list the
 * file is going into. An overlay like every question this application asks, in
 * the card it belongs to - a card is no frame for anything fixed, because its
 * glass is drawn on a layer of its own - and under the notices, so a refusal is
 * read where it happens. The way back takes the focus, not the import: a stray
 * Enter should not write a file.
 */
function openImportDialog(dialog, fileName) {
  if (!dialog) return;

  const name = dialog.querySelector('.import-file');
  if (name) name.textContent = fileName ?? '';

  if (dialog.hidden) importDialogOpeners.set(dialog, document.activeElement);

  dialog.hidden = false;
  dialog.querySelector('.import-close')?.focus();
}

/** closeImportDialog puts the check away and gives the focus back to what opened it. */
function closeImportDialog(dialog) {
  if (!dialog || dialog.hidden) return;

  dialog.hidden = true;

  const opener = importDialogOpeners.get(dialog);
  if (opener instanceof HTMLElement && opener.isConnected && opener.offsetParent !== null) opener.focus();
}

/** What had the focus when each check was opened, to be given it back. */
const importDialogOpeners = new WeakMap();

/**
 * wireImportDialog gives a check its ways back - its own button, Escape and a
 * press beside it - and each gives the file up as well, through giveUp, so the
 * card stands as it did before a file was chosen. The file used to stay chosen
 * for a second look, until the maintainer found on 2026-12-02 a card still
 * offering to check a file he had given up.
 */
function wireImportDialog(dialog, giveUp) {
  if (!dialog) return;

  dialog.dataset.escape = '';

  dialog.querySelector('.import-close')?.addEventListener('click', giveUp);
  pressBeside(dialog, giveUp);

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !dialog.hidden) giveUp();
  });
}

/**
 * importWords is how a check names what a file holds where the file holds only
 * identifiers. A file of roles heads a column per right with the right's
 * identifier and names a shipped role by the identifier it is stored under,
 * with the English the database keeps for its purpose; the legend and the
 * Roles screen give those their titles and purposes in the reader's language,
 * and the check does the same, with the identifier as the tooltip because that
 * is what the file says. A description the file changes is shown as written,
 * being what the import would write.
 */
function importWords(spec) {
  const plain = { heading: (column) => ({ text: column }), cell: (cells, i) => ({ text: cells[i] || '–' }) };
  if (spec.key !== 'roles') return plain;

  // The role sheet's own columns come first - name, description, system - and
  // a column per right after them: see spreadsheet.RoleColumns.
  const shipped = (name) => cache.roles.find((role) => role.name === name && role.descriptionShipped);

  return {
    heading: (column) => (PERMISSION_TITLES[column] === undefined
      ? { text: column }
      : { text: permissionTitle(column), title: column }),
    cell: (cells, i) => {
      const role = shipped(cells[0]);

      if (role && i === 0) return { text: roleTitle(role.name), title: role.name };
      if (role && i === 1 && cells[1] === role.description) return { text: roleDescription(role), title: cells[1] };

      return plain.cell(cells, i);
    },
  };
}

/** The resets of the tables' imports, which addExportsAndImport adds to their cards. */
const sheetCardResets = [];

/** Puts every import card back to its resting state. */
function forgetEveryImport() {
  for (const reset of sheetCardResets) reset();
}

/**
 * Opens the file input a button names in data-file.
 *
 * The input stays out of sight because the browser draws it in its own language
 * rather than the reader's, and cannot be restyled; the button is what is seen and
 * pressed, from the pointer and the keyboard alike, and is drawn as every other
 * button on its row. A label dressed as a button did this before and was drawn as
 * a box among pills.
 *
 * Because the input is out of sight, what it holds is said beside it, by the
 * element naming it in data-files-of, and said again when its form is reset - a
 * moment later, because a form empties its inputs only after its reset listeners
 * have run.
 */
function wireFileButtons() {
  for (const button of document.querySelectorAll('button[data-file]')) {
    const input = document.getElementById(button.dataset.file);

    button.addEventListener('click', () => input?.click());

    const said = document.querySelector(`[data-files-of="${button.dataset.file}"]`);
    if (!input || !said) continue;

    const chosen = () => {
      said.textContent = [...input.files].map((file) => file.name).join(', ');
    };

    input.addEventListener('change', chosen);
    input.form?.addEventListener('reset', () => setTimeout(chosen));
  }
}

/**
 * The tables that go in and out as a spreadsheet.
 *
 * Each one exports what its own tab shows and imports into its own table, which is
 * the whole point: a single pair of buttons somewhere general would have meant
 * guessing which table somebody had in mind.
 *
 * Two tables are deliberately absent, for two different reasons. A token's
 * secret exists once, at the moment it is created, and is not in the database to
 * export. A passkey is bound to the device holding it and means nothing anywhere
 * else. Neither is a table a spreadsheet can carry honestly.
 *
 * A role's rights are not one cell holding "tickets:read,tickets:write,...",
 * which is a list that has to be exactly right and where a typo removes a right
 * silently: the sheet gives every permission a column of its own holding yes or
 * no, so a typo is a heading that does not match a right the application
 * enforces, and the import refuses the file by name. Reviewing what several
 * roles may do is a grid, and the role screen shows one role at a time.
 */
const SHEET_CARDS = [
  {
    key: 'users',
    path: '/users',
    table: '#table-users',
    title: () => t('nav.users', 'Users'),
    done: (n) => fillIn(t('sheet.users.done', 'Users changed: {0}'), [n]),
    write: 'users:write',
    reload: () => refreshAll(),
  },
  {
    key: 'roles',
    path: '/roles',
    table: '#table-roles',
    title: () => t('nav.roles', 'Roles'),
    done: (n) => fillIn(t('sheet.roles.done', 'Roles imported: {0}'), [n]),
    write: 'roles:write',
    reload: () => refreshAll(),
  },
];

/**
 * addExportsAndImport gives a table's card its export and its import: under the
 * table, in the card's last row, where every card keeps them. They were a card of
 * their own below the table's, which put a table and the way it leaves in two
 * places.
 *
 * Built here rather than written into index.html once per table. The markup is
 * identical for every table - the only differences are the words and the endpoint -
 * and a copy of it per table in the page is a place per table to fix the next
 * time one of these buttons needs to change.
 *
 * The preview is driven by the answer: the server sends its column headings, already
 * translated, so this renders a file of accounts and a file of roles with the same
 * code and needs to know nothing about either.
 */
function addExportsAndImport(spec) {
  const card = $(spec.table)?.closest('.card');
  if (!card) return;

  const summary = el('p', { class: 'muted import-summary' });
  const chosenLine = el('p', { class: 'muted import-chosen' });
  const legend = el('div', { class: 'import-legend' });
  const headRow = el('tr');
  const body = el('tbody');

  const wrap = el('div', { class: 'table-wrap' },
    el('table', { class: 'import-preview' }, el('thead', {}, headRow), body));
  wrap.hidden = true;

  const file = el('input', {
    type: 'file', class: 'file-input', tabindex: '-1', 'aria-hidden': 'true',
    accept: '.xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  });

  const check = el('button', {
    type: 'button', class: 'secondary',
    'data-i18n': 'wb.preview', text: 'Check the data',
  });

  const write = el('button', { type: 'button', 'data-i18n': 'wb.import', text: 'Import' });

  // The check, over the screen; see openImportDialog.
  const dialog = el('div', { class: 'overlay import-overlay' },
    el('div', {
      class: 'overlay-card import-card', role: 'dialog', 'aria-modal': 'true',
      'aria-label': t('import.title', 'What the file would do'),
      'data-i18n-aria': 'import.title',
      'data-i18n-aria-source': 'What the file would do',
    },
    // Each with its English, as the window's own label: it is made once the
    // browser's dictionary has been applied, so the copy applyLanguage takes of
    // an element's English would be the browser's language, and an account that
    // reads in English would keep it.
    el('h2', {
      'data-i18n': 'import.title', 'data-i18n-source': 'What the file would do',
      text: t('import.title', 'What the file would do'),
    }),
    el('p', { class: 'muted import-file' }),
    summary,
    legend,
    wrap,
    el('div', { class: 'row import-actions' }, write, el('button', {
      type: 'button', class: 'secondary import-close',
      'data-i18n': 'action.cancel', 'data-i18n-source': 'Cancel', text: t('action.cancel', 'Cancel'),
    }))));

  dialog.hidden = true;
  wireImportDialog(dialog, () => reset());

  const cancel = el('button', {
    type: 'button', class: 'link', 'data-i18n': 'wb.clear', text: 'cancel',
  });

  for (const button of [check, write, cancel]) button.hidden = true;

  const reset = () => {
    file.value = '';

    stopRedrawing(`sheetPreview:${spec.key}`);

    for (const button of [check, write, cancel]) button.hidden = true;

    wrap.hidden = true;
    summary.textContent = '';
    chosenLine.textContent = '';
    legend.replaceChildren();
    headRow.replaceChildren();
    body.replaceChildren();
    closeImportDialog(dialog);
  };

  // What is ticked in the file last checked; see importChoice.
  let choice = null;

  const send = async (dryRun, skip) => {
    const chosen = file.files?.[0];
    if (!chosen) throw new Error(t('wb.noFile', 'Choose a file first.'));

    const form = new FormData();
    form.append('file', chosen);
    form.append('dryRun', dryRun ? 'true' : 'false');
    if (skip) form.append('skip', skip);

    return api(`${spec.path}/import?lang=${encodeURIComponent(activeLanguage())}`,
      { method: 'POST', body: form });
  };

  const preview = (result) => {
    const columns = result?.columns ?? [];
    const words = importWords(spec);

    headRow.replaceChildren(
      choice.head(),
      el('th', { text: t('wb.row', 'Row') }),
      ...columns.map((column) => el('th', words.heading(column))),
      el('th', { text: t('wb.outcome', 'Outcome') }),
    );

    const rows = (result?.rows ?? []).map((row) => choice.row(row, [
      el('td', { class: 'num', text: String(row.row) }),
      // Padded to the column count, because a row the file could not be read at
      // all has no cells and would otherwise leave the table ragged.
      ...columns.map((_, i) => el('td', words.cell(row.cells ?? [], i))),
    ]));

    fillTable(body, rows, columns.length + 3, t('wb.empty', 'The file has no entries in it.'));
    choice.settle();
    wrap.hidden = false;
    showChoice();
  };

  // What is ticked, and the import only while something is: offering it for a
  // file with nothing ticked is offering a refusal.
  const showChoice = () => {
    summary.textContent = choice.summary();
    legend.replaceChildren(...choice.legend());
    write.hidden = choice.picked() === 0;
  };

  const exportButton = el('button', {
    type: 'button', class: 'secondary',
    'data-i18n': 'wb.export', text: 'Export as .xlsx',
  });

  const picker = el('button', {
    type: 'button', class: 'secondary', 'data-perm': spec.write,
    'data-i18n': 'wb.importFrom', text: 'Import from .xlsx…',
    onclick: () => file.click(),
  });

  file.addEventListener('change', () => {
    const chosen = Boolean(file.files?.length);

    // The same line reset() carries, for the same reason: the preview described
    // the file that was chosen before this one, so there is nothing left to draw
    // again. Without it the draw stayed registered and the next language change
    // put that verdict back on screen above a file nobody had checked - and a
    // clean verdict brings the Import button with it.
    stopRedrawing(`sheetPreview:${spec.key}`);

    check.hidden = !chosen;
    cancel.hidden = !chosen;
    write.hidden = true;
    wrap.hidden = true;
    summary.textContent = '';
    chosenLine.textContent = chosen ? t('wb.chosen', 'Check the data to see what the file would do.') : '';
    closeImportDialog(dialog);
  });

  // Keyed per card, so the cards this builds keep a preview each rather than
  // overwriting each other's.
  check.addEventListener('click', () => mutate(() => send(true), null,
    (result) => {
      choice = importChoice(result, () => showChoice());
      redrawable(`sheetPreview:${spec.key}`, () => preview(result));
      openImportDialog(dialog, file.files?.[0]?.name);
    }));

  write.addEventListener('click', () => mutate(() => send(false, choice?.leftOut()),
    null,
    async (result) => {
      if (result?.imported) toast(spec.done(result.imported), 'ok');

      reset();
      await spec.reload();
    }));

  cancel.addEventListener('click', reset);
  sheetCardResets.push(reset);

  card.append(
    el('p', {
      class: 'muted',
      'data-i18n': `sheet.${spec.key}.text`,
      text: SHEET_TEXTS[spec.key],
    }),
    chosenLine,
    dialog,
    el('div', { class: 'file-actions' }, exportButton, picker, file, check, cancel));

  wireExportScope(exportButton, (scope) => mutate(() => {
    const only = scope === 'page' ? `?ids=${recordsOnPage($(spec.table))}` : '';

    return downloadSheet(`${spec.path}/export${only}`, t(`sheet.${spec.key}.file`, spec.key));
  }, t('wb.exported', 'Export saved'), null));
}

/**
 * The ids of the records on the page of a table somebody has on screen, as an
 * export's ids parameter: the rows the table is showing, each carrying its
 * record in data-record.
 */
function recordsOnPage(table) {
  return [...(table?.tBodies[0]?.rows ?? [])]
    .map((row) => row.dataset.record)
    .filter(Boolean)
    .join(',');
}

/**
 * Gives an export the choice of everything or the page on screen.
 *
 * Asked for by the maintainer on 2026-11-30, for every card that imports and
 * exports: a list can run to many pages, and the page somebody has narrowed and
 * is looking at is as often what they want to hand on as the whole of it.
 * Pressing the export opens a small menu under it; choosing closes it and
 * exports, and so do a press anywhere else and Escape, without exporting.
 * Choosing gives the focus back to the export: the chosen item goes with the
 * menu, and a focused element that goes leaves the focus on the page, where the
 * export could not hold it while the file is made. run is given 'all' or 'page'.
 */
function wireExportScope(button, run) {
  // With their English, because the menus are made once the browser's dictionary
  // has been applied: see the import window in addExportsAndImport.
  const menu = el('div', { class: 'export-menu', role: 'menu' },
    el('button', {
      type: 'button', class: 'link', role: 'menuitem', 'data-scope': 'all',
      'data-i18n': 'export.all', 'data-i18n-source': 'Everything', text: t('export.all', 'Everything'),
    }),
    el('button', {
      type: 'button', class: 'link', role: 'menuitem', 'data-scope': 'page',
      'data-i18n': 'export.page', 'data-i18n-source': 'Current page', text: t('export.page', 'Current page'),
    }));
  const holder = el('span', { class: 'export-scope' });

  menu.hidden = true;
  button.replaceWith(holder);
  holder.append(button, menu);
  button.setAttribute('aria-haspopup', 'menu');
  button.setAttribute('aria-expanded', 'false');

  const show = (open) => {
    menu.hidden = !open;
    button.setAttribute('aria-expanded', String(open));
  };

  button.addEventListener('click', (e) => {
    e.stopPropagation();
    show(menu.hidden);
  });

  menu.addEventListener('click', (e) => {
    const item = e.target.closest('[data-scope]');
    if (!item) return;

    const focusedHere = menu.contains(document.activeElement);

    show(false);
    if (focusedHere) button.focus();
    run(item.dataset.scope);
  });

  document.addEventListener('click', (e) => {
    if (!menu.hidden && !holder.contains(e.target)) show(false);
  });

  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || menu.hidden) return;

    show(false);
    button.focus();
  });
}

/**
 * What each card says it does, in English, which is the source language.
 *
 * Here rather than in the markup because the card is built rather than written, and
 * the paragraph is the one part of it that differs per table - each import behaves
 * differently enough that a shared sentence would be wrong for at least one of
 * them.
 */
const SHEET_TEXTS = {
  roles: 'Exports every role with a column per permission, holding yes or no - which '
    + 'is the grid you want when the question is what several roles may do. An import '
    + 'matches rows by name, creates a role that is not there yet, and refuses a '
    + 'heading naming a right this application does not enforce. Superuser, System Admin, '
    + 'Agent User and Customer are not changed: a row giving one of them other rights or '
    + 'another comment is refused. A row that would change nothing is shown and not '
    + 'imported, and one naming a role an earlier row names is refused.',
  users: 'Exports every account: name, email, roles, and whether its password lives in '
    + 'the directory. An import changes the name and the roles, matched on the email '
    + 'address, and does not create accounts - a new one needs a password, which does '
    + 'not belong in a spreadsheet. Time zones are not here: they belong to whoever '
    + 'they are about, who sets theirs under My account. A row that would change nothing '
    + 'is shown and not imported, and one naming an account an earlier row names is refused.',
};

function wireSheetCards() {
  for (const spec of SHEET_CARDS) addExportsAndImport(spec);
}

// ------------------------------------------------------------ notifications

/**
 * Whether this browser will show a notification, and the button that asks it
 * where it has not been asked yet. A refusal can only be taken back in the
 * browser's own settings, so it is said rather than asked again. The Android
 * app's WebView has no Notification, so inside the app this says it cannot show
 * one - which is true of the app as well, while it shows none of its own.
 */
function drawNotifyState() {
  const button = $('#notify-allow');
  const state = $('#notify-state');
  if (!button || !state) return;

  const permission = 'Notification' in window ? Notification.permission : 'unsupported';

  button.hidden = permission !== 'default';
  state.textContent = {
    granted: () => t('notify.granted', 'This browser shows notifications from here.'),
    denied: () => t('notify.denied',
      'This browser blocks notifications from here; that can only be changed in its own settings.'),
    unsupported: () => t('notify.unsupported', 'This browser cannot show notifications.'),
  }[permission]?.() ?? '';
}

// ------------------------------------------------------------- installing

function wireInstall() {
  // Inside the Android app there is nothing left to offer: it is the app the card
  // is about. The app is known by the bridge it registers for saving files, which
  // its WebView puts on the window before any script of the page runs.
  if ('QubitDeskFiles' in window) {
    const card = $('#install-card');
    if (card) card.hidden = true;
  }

  // The browser's own offer to install the page is left to its menu rather than
  // made over the page: the card offers the Android app, and two offers of an app
  // at once read as two apps.
  window.addEventListener('beforeinstallprompt', (event) => event.preventDefault());
}

/**
 * Shows the code that downloads the Android app on the card, and names the
 * release it comes from - once a session, because neither changes while the page
 * is open, and not at all where the card is hidden, which is inside the app.
 *
 * The server draws the code and names the release, the one this installation
 * runs; without its answer the card keeps its link to the newest release, and
 * nothing else waits on it.
 */
async function loadAndroidCode() {
  const qr = $('#install-qr');
  if (!qr || $('#install-card')?.hidden || qr.getAttribute('src')) return;

  try {
    const answer = await api('/me/android');

    if (answer?.release) $('#install-android-link').href = answer.release;
    if (!answer?.qr) return;

    qr.src = answer.qr;
    redrawable('androidCode', () => {
      qr.alt = t('install.qrAlt', 'QR code that downloads the Android app');
    });
    qr.hidden = false;
  } catch {
    // The card leads to the newest release either way.
  }
}

/**
 * Takes the code off the card when the session ends. Not a secret, but no code
 * on the page outlives the session it was drawn in, so none has to be asked
 * about separately.
 */
function forgetTheAndroidCode() {
  const qr = $('#install-qr');
  if (!qr) return;

  qr.hidden = true;
  qr.removeAttribute('src');
}

// ------------------------------------------------------- metrics and tracing

/**
 * The value that means "administered off", as opposed to the empty value, which
 * means "nothing is administered here and the configuration file decides".
 *
 * Two distinct things that a single empty option would conflate, and the
 * difference is what the server stores: an empty exporter it has been told about
 * overrides a configured one, while an absent field leaves it alone.
 */
const TELEMETRY_OFF = 'off';

/** Fills the metrics and tracing form from the server's answer. */
function fillTelemetryForm(data) {
  const form = $('#form-telemetry');
  const configured = data.configured ?? {};

  // This card has two halves, and only one of them belongs to whoever is at the
  // keyboard - the same split the datasource card above it draws, and for the
  // same reason.
  //
  // The boxes are theirs. This runs after every save on the screen and after a
  // language is chosen, and it used to replace whatever had been typed with the
  // server's copy.
  //
  // What this process is serving is not theirs, and it was being skipped along
  // with them: one touch of the form and the line went on describing the process
  // that was running when the screen was opened - including the metrics address,
  // which the comment over it calls the one thing here somebody wants to copy.
  // An administrator who types in this form and then restarts from the card below
  // came back to a description of the process that had gone.
  if (!beingEdited(form)) {
    fillTelemetryBoxes(form, configured, data.file ?? {});
    form.elements.version.value = data.version ?? '';
  }

  const active = data.active ?? {};

  $('#telemetry-active').textContent = describeActiveTelemetry(active);

  // The log viewer's filters need this to know when they are asking for lines
  // the process never wrote. Both cards are on this screen, so the answer is
  // already here rather than worth a request of its own.
  logView.runningLevel = active.logLevel ?? null;
  warnAboutLevelsTheProcessDoesNotWrite();

  // The placeholders are the third thing, and they belong to both halves: an
  // empty field means "whatever applies", and what applies was something you had
  // to work out from the line above. Saying it in the box that is asking is where
  // somebody is looking when they wonder what leaving it empty will do - and the
  // collector keeps the address the shipped tracing overlay uses, because an
  // empty one has no current value to show.
  //
  // They describe the running process, so they follow it; they are written into
  // the boxes, so they wait for the boxes to be free.
  if (beingEdited(form)) return;

  form.elements.tracerRatio.placeholder = String(active.tracerRatio ?? '');

  if (active.tracerUrl) form.elements.tracerUrl.placeholder = active.tracerUrl;
}

/**
 * The stored settings, which are whoever is at the keyboard's to change, with
 * what the configuration file says wherever nothing is stored - as values, as
 * the database connection shows its own.
 *
 * A select keeps its option for following the file, because "the file's, until
 * the file changes" and "this, whatever the file says" are different settings;
 * the option names what the file says rather than only that it is followed. A
 * text box holds the file's value, and telemetryPayload leaves out a value that
 * is the file's, so saving it unchanged keeps following the file.
 */
function fillTelemetryBoxes(form, configured, file) {
  const fromFile = (value) => fillIn(t('tel.fromFile', '{0} - from the configuration file'), [value]);

  followOption(form.elements.logLevel).textContent = file.logLevel ? fromFile(file.logLevel) : t('tel.follow', 'Follow the configuration file');
  followOption(form.elements.metricsOff).textContent = fromFile(file.metricsServed
    ? fillIn(t('tel.servedOn', 'Served on port {0}'), [file.metricsPort])
    : t('tel.notServed', 'Not served'));
  followOption(form.elements.traceExporter).textContent = fromFile(file.traceExporter
    ? file.traceExporter.toUpperCase()
    : t('tel.notExported', 'Exported nowhere'));

  form.elements.logLevel.value = configured.logLevel ?? '';
  form.elements.metricsOff.value = configured.metricsOff ? TELEMETRY_OFF : '';

  // Three states in one control: absent, administered off, or an exporter.
  if (configured.traceExporter === undefined || configured.traceExporter === null) {
    form.elements.traceExporter.value = '';
  } else {
    form.elements.traceExporter.value = configured.traceExporter || TELEMETRY_OFF;
  }

  form.elements.tracerUrl.value = configured.tracerUrl ?? file.tracerUrl ?? '';
  form.elements.tracerUrl.dataset.file = file.tracerUrl ?? '';
  form.elements.tracerRatio.value = String(configured.tracerRatio ?? file.tracerRatio ?? '');
  form.elements.tracerRatio.dataset.file = String(file.tracerRatio ?? '');
}

/** A select's option for following the configuration file, its empty one. */
function followOption(select) {
  return select.querySelector('option[value=""]');
}

/**
 * Says what this process is actually serving and exporting.
 *
 * Worth a sentence of its own rather than leaving the form to imply it: until the
 * next restart the stored settings and the running ones disagree, and the
 * metrics URL is the one thing on this screen somebody wants to copy.
 */
function describeActiveTelemetry(active) {
  const metrics = active.metricsServed
    // The host comes from the browser rather than the server, which cannot know
    // the name this installation is reached under. The port is a different one,
    // so it has to be spelled out in full to be usable.
    ? `${window.location.protocol}//${window.location.hostname}:${active.metricsPort}${active.metricsPath}`
    : t('tel.activeMetricsOff', 'not served');

  const traces = active.traceExporter
    ? `${active.traceExporter} → ${active.tracerUrl} (${fmtShare(active.tracerRatio)})`
    : t('tel.activeTracesOff', 'not exported');

  return `${t('tel.activeLog', 'Log level')}: ${active.logLevel} · `
    + `${t('tel.activeMetrics', 'Metrics')}: ${metrics} · `
    + `${t('tel.activeTraces', 'Traces')}: ${traces}`;
}

/**
 * Reads the form, omitting anything left following the configuration file.
 *
 * An omitted field is not the same as an empty one here, which is why this is
 * assembled by hand rather than by formData: sending tracerUrl: "" would store a
 * deliberate blank where the intent was to leave the file's value in place.
 */
function telemetryPayload() {
  const form = $('#form-telemetry');
  const body = {};

  const level = form.elements.logLevel.value;
  if (level !== '') body.logLevel = level;

  if (form.elements.metricsOff.value === TELEMETRY_OFF) body.metricsOff = true;

  const exporter = form.elements.traceExporter.value;
  if (exporter === TELEMETRY_OFF) body.traceExporter = '';
  else if (exporter !== '') body.traceExporter = exporter;

  // The file's own value is left out like an empty box, so a box filled with it
  // by the loader keeps following the file when the form is saved unchanged.
  const url = form.elements.tracerUrl.value.trim();
  if (url !== '' && !theFilesOwn(url, form.elements.tracerUrl.dataset.file)) body.tracerUrl = url;

  const ratio = form.elements.tracerRatio.value.trim();
  if (ratio !== '' && !theFilesOwn(ratio, form.elements.tracerRatio.dataset.file)) body.tracerRatio = Number(ratio);

  return body;
}

function wireTelemetry() {
  $('#form-telemetry').addEventListener('submit', (e) => {
    e.preventDefault();
    saveForm(e.target,
      () => putOpened(e.target, '/settings/telemetry', {
        ...telemetryPayload(), version: e.target.elements.version.value,
      }),
      // Named afterwards rather than here: whether this needs a restart depends
      // on whether it changed anything the running process has not got.
      null,
      // The restart card too, so what was just saved appears in the list of
      // what is waiting rather than only in a toast that fades.
      async () => { await afterTelemetrySaved(); announceSave(); });
  });

  $('#telemetry-reset').addEventListener('click', () => {
    // Through saveForm for the same reason as the limits above.
    saveForm($('#form-telemetry'),
      () => api('/settings/telemetry', { method: 'PUT', body: JSON.stringify({}) }),
      t('tel.resetDone', 'Metrics and tracing follow the configuration file again'),
      afterTelemetrySaved);
  });
}

async function loadTelemetry() {
  fillTelemetryForm(await api('/settings/telemetry'));
  showTracingHint();
}

/**
 * Says where the traces are, on this installation.
 *
 * The sentence used to name http://127.0.0.1:16686, which is right on exactly
 * one machine: the server itself. Read from anywhere else - and this screen is
 * read from somewhere else, or nobody would be reading it in a browser - it
 * names the reader's own machine, where nothing is listening.
 *
 * So it names the host this page was reached on. The port is the trace
 * browser's own and does not follow the application's: they are two services,
 * and 8443 belongs to this one.
 *
 * The second line is there because the first may well not answer. The overlay
 * this repository ships binds the trace browser to the server's loopback on
 * purpose - it asks nobody to sign in, and traces carry request paths and the
 * identifiers in them - so on an unchanged deployment the way in is a tunnel,
 * and the command for it names the same host rather than leaving it as <server>.
 */
function showTracingHint() {
  const hint = $('#tel-tracing-hint');
  if (!hint) return;

  const host = window.location.hostname;

  hint.textContent = '';

  hint.append(t('tel.tracingHint',
    'Running deploy/compose.tracing.yaml beside the application? Then it is '
    + 'exporter OTLP and collector jaeger:4317, and the traces are at {0}.')
    .replace('{0}', `http://${host}:16686`));

  // Its own line: the first sentence is where to look, and this one is what to
  // do when looking there gives nothing. Run together they read as one
  // instruction that contradicts itself.
  hint.append(el('br'));

  hint.append(t('tel.tracingLoopback',
    'If that address does not answer, the shipped file publishes the trace '
    + 'browser on the server\'s loopback only - then the way in is {0}.')
    .replace('{0}', `ssh -L 16686:127.0.0.1:16686 ${host}`));
}

/** Both cards, because saving one of these changes what the other has to say. */
async function afterTelemetrySaved() {
  await loadTelemetry();
  await loadRestart();
}

// ---------------------------------------------------------------- passkeys

/**
 * WebAuthn speaks ArrayBuffers; JSON speaks strings. Everything crossing that
 * boundary is base64url, and getting one of these backwards produces a
 * signature that verifies against nothing, with no useful error - so they live
 * here, once, rather than inline at four call sites.
 */
function b64urlToBytes(value) {
  const padded = value.replace(/-/g, '+').replace(/_/g, '/')
    .padEnd(value.length + (4 - value.length % 4) % 4, '=');
  const binary = atob(padded);
  const bytes = new Uint8Array(binary.length);

  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);

  return bytes.buffer;
}

function bytesToB64url(buffer) {
  const bytes = new Uint8Array(buffer);
  let binary = '';

  for (const byte of bytes) binary += String.fromCharCode(byte);

  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/** Whether this browser and this connection can do passkeys at all. */
let passkeysAvailable = false;

/**
 * Asks the server whether to offer passkeys.
 *
 * Two conditions have to hold: the browser has to implement WebAuthn, and the
 * connection has to be a secure context. Chrome does not define
 * PublicKeyCredential at all over plain HTTP, so the first check covers the
 * second - but the server knows why, and can be asked before showing a button
 * that could only fail.
 */
async function loadPasskeySupport() {
  if (!window.PublicKeyCredential) {
    passkeysAvailable = false;

    return;
  }

  try {
    passkeysAvailable = Boolean((await api('/auth/passkey'))?.available);
  } catch {
    passkeysAvailable = false;
  }

  $('#login-passkey').hidden = !passkeysAvailable;
}

/**
 * A refused passkey, in the reader's language.
 *
 * navigator.credentials rejects with a DOMException whose message the browser writes
 * itself, in its own wording and usually in English: "The request is not allowed by the
 * user agent or the platform in the current context, possibly because the user denied
 * permission." That went straight into a notice, so a German reader got an English
 * sentence - and a long one that names neither what failed nor what to do next.
 *
 * The name is the part worth reading. It is fixed by the specification, so it can be
 * translated where the message cannot, and it distinguishes the cases that need
 * different answers: a prompt somebody dismissed, a device that already holds a passkey
 * for this account, and a connection the browser refuses to do this over.
 *
 * That last one is wider than plain HTTP, which is what this used to say. Since Firefox
 * 140 - the fix for CVE-2025-6433 - an accepted certificate warning makes the browser
 * refuse as well, reported as SecurityError like the rest, and clicking past the warning
 * is exactly what somebody does before trying. So the sentence names the certificate
 * too: deploy/ terminates TLS with a local CA, so a device that has not been given that
 * CA is the case here that actually happens rather than the theoretical one.
 *
 * The one thing read before the name is that same refusal in Chromium, which answers it
 * with NotAllowedError - the name it also uses for a prompt somebody dismissed, so the
 * name cannot tell the two apart and only the message can. That is not a retreat from
 * the paragraph above: the browser's wording is still never shown, it is read purely as
 * a signal, and this signal is a constant in Chromium's own source rather than a
 * sentence somebody phrased. Matched loosely on the one word, because a rewording should
 * cost this improvement and not turn a dismissed prompt into a certificate that is fine.
 *
 * Anything unrecognised keeps the browser's own sentence. It is in the wrong language,
 * and it is still better than "something went wrong".
 */
function passkeyProblem(err) {
  if (/certificate/i.test(err?.message ?? '')) {
    return t('passkey.err.certificate',
      'This device does not trust the certificate of this site, so no passkey can be '
      + 'made here. Its certificate authority has to be installed on the device.');
  }

  switch (err?.name) {
    case 'NotAllowedError':
      return t('passkey.err.notAllowed',
        'The prompt was dismissed, or it timed out. Nothing was changed.');
    case 'InvalidStateError':
      return t('passkey.err.already',
        'This device already holds a passkey for this account.');
    case 'NotSupportedError':
      return t('passkey.err.unsupported',
        'This device cannot make the kind of passkey this installation asks for.');
    case 'SecurityError':
      return t('passkey.err.insecure',
        'A passkey needs HTTPS, the address it was made for, and a certificate this '
        + 'device trusts. Clicking past a certificate warning is not enough.');
    case 'AbortError':
      return t('passkey.err.aborted', 'The prompt closed before anything was done.');
    default: {
      // A name this does not know: still said in the reader's language, with the
      // browser's own words - in the browser's language - kept as the detail.
      const said = t('passkey.failed', 'The passkey was not accepted.');

      return err?.message ? `${said} (${err.message})` : said;
    }
  }
}

/** Registers a new credential for the signed-in user. */
async function registerPasskey(name) {
  const started = await api('/me/passkeys/register', { method: 'POST' });
  const options = started.options.publicKey;

  // The server sends base64url because JSON cannot hold bytes; the browser
  // wants the bytes back.
  options.challenge = b64urlToBytes(options.challenge);
  options.user.id = b64urlToBytes(options.user.id);

  for (const credential of options.excludeCredentials ?? []) {
    credential.id = b64urlToBytes(credential.id);
  }

  let created;

  try {
    created = await navigator.credentials.create({ publicKey: options });
  } catch (err) {
    throw new Error(passkeyProblem(err));
  }

  if (!created) throw new Error(t('passkey.notCreated', 'The passkey was not created.'));

  try {
    return await api('/me/passkeys/register', {
      method: 'PUT',
      body: JSON.stringify({
        token: started.token,
        name,
        credential: {
          id: created.id,
          rawId: bytesToB64url(created.rawId),
          type: created.type,
          response: {
            clientDataJSON: bytesToB64url(created.response.clientDataJSON),
            attestationObject: bytesToB64url(created.response.attestationObject),
          },
          // What the device is: a phone, a security key, the laptop itself. The
          // server keeps it so the next prompt can ask for the right thing.
          transports: created.response.getTransports?.() ?? [],
        },
      }),
    });
  } catch (err) {
    dropFromTheDevice(options, created, err);

    throw err;
  }
}

/**
 * Tells the device that a passkey it has just made is one this installation
 * does not hold, so that it can drop it.
 *
 * The device makes the passkey before the server has seen it, and a server that
 * then refuses it - the attempt had run out, the check failed - left it on the
 * device, offered at every sign-in and refused at every one. Only a refusal is
 * said: a request that never arrived, or one the server failed on, may have
 * stored the passkey after all, and one the server already holds is not unknown
 * to it. Best effort, and nothing at all on a browser without the Signal API.
 */
function dropFromTheDevice(options, created, err) {
  if (!err?.status || err.status >= 500 || err.refusal?.code === 'passkeyKnown') return;

  if (typeof window.PublicKeyCredential?.signalUnknownCredential !== 'function') return;

  PublicKeyCredential.signalUnknownCredential({
    rpId: options.rp?.id || location.hostname,
    credentialId: created.id,
  }).catch(() => {});
}

/**
 * Signs in with a passkey, without a username.
 *
 * The browser offers whichever credentials it holds for this site, and the one
 * that signs names its own owner - so there is nothing to type. That is the
 * point: a password never typed cannot be phished, reused, or read out of
 * somebody else's breach.
 */
async function signInWithPasskey() {
  const started = await api('/auth/passkey/login', { method: 'POST' });
  const options = started.options.publicKey;

  options.challenge = b64urlToBytes(options.challenge);

  for (const credential of options.allowCredentials ?? []) {
    credential.id = b64urlToBytes(credential.id);
  }

  let assertion;

  try {
    assertion = await navigator.credentials.get({ publicKey: options });
  } catch (err) {
    throw new Error(passkeyProblem(err));
  }

  if (!assertion) throw new Error(t('passkey.cancelled', 'The passkey was not used.'));

  return api('/auth/passkey/login', {
    method: 'PUT',
    body: JSON.stringify({
      token: started.token,
      credential: {
        id: assertion.id,
        rawId: bytesToB64url(assertion.rawId),
        type: assertion.type,
        response: {
          clientDataJSON: bytesToB64url(assertion.response.clientDataJSON),
          authenticatorData: bytesToB64url(assertion.response.authenticatorData),
          signature: bytesToB64url(assertion.response.signature),
          userHandle: assertion.response.userHandle
            ? bytesToB64url(assertion.response.userHandle)
            : null,
        },
      },
    }),
  });
}

/**
 * Why this account is offered no passkey here, as the sentence the card says in
 * place of the offer - or nothing, where it is offered one.
 *
 * The built-in administrator keeps its password on purpose, so it is never
 * offered a passkey it might then come to rely on.
 *
 * isSystem here rather than whether the account administers, which is the one
 * place the two deliberately differ. Everything else reserved for the built-in account was
 * reserved for what it *does*, and an account holding the admin role does the
 * same things - but this is reserved for what it *is*: the guaranteed way back
 * in, which a way back in tied to one particular phone would stop being.
 * Somebody who administers because they were given the role is not that account
 * and does not carry that guarantee, so withholding a phishing-resistant
 * sign-in from them would cost security rather than protect it.
 *
 * Nor to an account the directory holds, and for the opposite reason: its
 * sign-in has to go through the directory, which is the one place that can end
 * it, and the server refuses to register a passkey that would go round it.
 *
 * Nor where nothing could make one: the Android app shows this page in a
 * WebView, which has no passkeys, and signs in with its token instead; and a
 * browser may have none, or be reaching the installation over plain HTTP, where
 * browsers refuse them.
 */
function passkeysWithheldBecause() {
  if (me.user.isSystem) {
    return t('passkey.elsewhereSystem', 'Not offered to the built-in administrator, which keeps its '
      + 'password: the way back in that works from any device.');
  }

  if (me.user.isExternal) {
    return t('passkey.elsewhereDirectory', 'Not offered to an account from the directory, which signs '
      + 'in through the directory: the one place that can end its sign-in.');
  }

  if ('QubitDeskFiles' in window) {
    return t('passkey.elsewhereApp', 'The app signs in with the token it was connected with, and '
      + 'needs no passkey. Passkeys are set up and used in a browser.');
  }

  if (!passkeysAvailable) {
    return t('passkey.elsewhereBrowser', 'This browser cannot use passkeys here: they need a browser '
      + 'that supports them, over HTTPS.');
  }

  return '';
}

async function loadPasskeys() {
  const card = $('#passkey-card');

  card.hidden = !me.user;
  if (card.hidden) return;

  const withheld = passkeysWithheldBecause();

  $('#passkey-offer').hidden = Boolean(withheld);
  $('#passkey-elsewhere').hidden = !withheld;
  $('#passkey-elsewhere').textContent = withheld;

  if (withheld) return;

  const passkeys = (await api('/me/passkeys'))?.items ?? [];

  const rows = passkeys.map((passkey) => el('tr', { 'data-record': String(passkey.id) },
    el('td', { class: 'text', text: passkey.name }),
    el('td', { text: fmtMoment(passkey.createdAt) }),
    el('td', {
      text: passkey.lastUsedAt ? fmtMoment(passkey.lastUsedAt) : t('passkey.never', 'never'),
    }),
    el('td', { class: 'actions' }, deleteButton({
      label: `${t('field.name', 'Name')} "${passkey.name}"`,
      path: `/me/passkeys/${passkey.id}`,
      message: t('passkey.removed', 'Passkey removed'),
      things: THINGS.passkeys,
      after: loadPasskeys,
    })),
  ));

  fillTable($('#table-passkeys tbody'), rows, 4,
    t('passkey.empty', 'No passkeys yet. Add one to sign in without a password.'));
}

function wirePasskeys() {
  $('#form-passkey').addEventListener('submit', (e) => {
    e.preventDefault();

    const field = e.target.elements.name;

    mutate(() => registerPasskey(field.value.trim()),
      t('passkey.added.done', 'Passkey added'),
      async () => { field.value = ''; await loadPasskeys(); });
  });

  $('#login-passkey').addEventListener('click', async () => {
    try {
      await signInWithPasskey();
    } catch (err) {
      // A cancelled prompt and a rejected credential are indistinguishable
      // from here, so the message covers both without guessing.
      showLogin(err.message || t('passkey.failed', 'The passkey was not accepted.'));

      return;
    }

    await arriveAfterSignIn();
  });
}

// --------------------------------------------------------------- live log

/**
 * State of the log viewer.
 *
 * `since` is the sequence number the server last reported, not the last line
 * rendered. The filtering happens on the server, so a filter that matches
 * nothing still advances the cursor - asking from the last *rendered* line
 * would re-scan the whole buffer on every poll.
 */
const logView = {
  since: 0,

  // Which process counted `since`, as its last answer named it, and sent back
  // with it. The numbers start again with the process, so without this a viewer
  // left open across a restart asked the new process for "everything after" a
  // number only the old one had reached - and was shown none of what the new one
  // wrote while it started.
  epoch: '',
  timer: null,
  polling: false,
  paused: false,

  // Set when a poll was turned away, and read by the reschedule. See
  // stopLogPolling for why clearing the timer is not enough on its own.
  refused: false,
  levels: null,
  // A default that is useful rather than complete: DEBUG carries every SQL
  // statement the process runs, which buries everything else.
  quiet: new Set(['DEBUG']),

  // What the process is actually writing, read off the telemetry card. Here so
  // the filters can say when one of them is asking for lines that were never
  // captured - see warnAboutLevelsTheProcessDoesNotWrite.
  runningLevel: null,
};

const LOG_DEFAULT_DELAY = 3;
const LOG_MAX_LINES = 2000;

function wireLogViewer() {
  const search = $('#log-search');
  const delay = $('#log-delay');
  const pause = $('#log-pause');

  if (!search || !delay || !pause) return;

  // A filter change means the server has to re-scan from the start of its
  // buffer, so the cursor and the view both reset.
  const restart = () => {
    logView.since = 0;
    $('#log-output').replaceChildren();
    schedulePoll({ immediate: true });
  };

  search.addEventListener('input', debounce(restart, 300));
  $('#log-levels').addEventListener('change', () => {
    // Before the poll, so somebody who has just ticked DEBUG on a process
    // running at INFO is told why nothing arrives rather than watching for it.
    warnAboutLevelsTheProcessDoesNotWrite();
    restart();
  });

  delay.addEventListener('change', () => schedulePoll({ immediate: true }));

  pause.addEventListener('click', () => {
    logView.paused = !logView.paused;
    renderPauseButton();
    schedulePoll({ immediate: !logView.paused });
  });

  // Hidden is nobody looking - see logViewerActive.
  document.addEventListener('visibilitychange', () => {
    if (logViewerActive()) schedulePoll({ immediate: true });
    else stopLogPolling();
  });

  $('#log-clear').addEventListener('click', () => {
    // The view only. The server's buffer is not the viewer's to discard, and an
    // administrator clearing their screen must not destroy evidence for the
    // next person to look.
    $('#log-output').replaceChildren();
    $('#log-warning').hidden = true;
  });

  renderPauseButton();
}

/** Waits until the user stops typing, so each keystroke is not a request. */
function debounce(fn, ms) {
  let handle = null;

  return (...args) => {
    clearTimeout(handle);
    handle = setTimeout(() => fn(...args), ms);
  };
}

function renderPauseButton() {
  if (logView.paused) swapTheLabel($('#log-pause'), 'log.resume', 'Resume');
  else swapTheLabel($('#log-pause'), 'log.pause', 'Pause');
}

/** The levels currently ticked. */
function selectedLogLevels() {
  return $$('#log-levels input:checked').map((input) => input.value);
}

/** The refresh interval in seconds; 0 means do not poll. */
function logDelaySeconds() {
  const value = Number.parseInt($('#log-delay').value, 10);
  if (!Number.isFinite(value) || value < 0) return LOG_DEFAULT_DELAY;

  return Math.min(value, 300);
}

/**
 * Restarts the polling timer for the current settings.
 *
 * Called on every change rather than adjusting a running timer, because
 * "refresh every n seconds" has to mean the new n immediately - not after the
 * old interval has elapsed one more time.
 */
function schedulePoll({ immediate = false } = {}) {
  clearTimeout(logView.timer);
  logView.timer = null;

  // Asked for deliberately - the screen was opened, the delay changed, the pause
  // lifted - so whatever turned it away last is over and it may try again. A
  // refusal that is still true simply happens again, once, instead of every few
  // seconds.
  logView.refused = false;

  if (immediate) void pollLog();

  if (logView.paused) {
    setLogStatus(t('log.paused', 'Paused.'));
    return;
  }

  const seconds = logDelaySeconds();
  if (seconds === 0) {
    setLogStatus(t('log.manual', 'Refreshing is off. Set a number of seconds to follow along.'));
    return;
  }

  logView.timer = setTimeout(() => {
    // The page's own: following along is not somebody being there.
    void pollLog({ background: true }).finally(() => {
      // Not if that poll turned the viewer off itself. stopLogPolling clears
      // logView.timer, and this callback *is* that timer - there is nothing left
      // for it to clear, so without asking here the stop is undone by the line
      // below it, one interval later, for as long as the tab stays open.
      //
      // A 401 hid this: the sign-in screen goes up and me is emptied, so
      // logViewerActive answers false by itself. A 403 has no such side effect -
      // the session is fine and only the permission is gone, and me.permissions
      // is not refreshed while a session lasts.
      if (logView.refused || !logViewerActive()) return;

      // Chained rather than an interval: a slow or hanging request must not
      // pile up behind itself.
      schedulePoll();
    });
  }, seconds * 1000);
}

/**
 * Stops polling. Called when the screen is left or the session ends.
 *
 * `refused` says the poll stopped itself because the server turned it away, and
 * is the difference between stopping and appearing to. Clearing the timer is
 * enough when something outside the loop stops it - leaving the screen, the
 * session ending - because then no timer is running. It is not enough when the
 * poll that is running is the timer: there is nothing to clear, and the
 * reschedule after it would start the whole thing again.
 */
function stopLogPolling({ refused = false } = {}) {
  clearTimeout(logView.timer);
  logView.timer = null;

  if (refused) logView.refused = true;
}

/**
 * Whether the log should be polled at all.
 *
 * Only while its own screen is on top: an administrator who moved on to book
 * time has no use for a request every three seconds, and the endpoint is not
 * free - it reads a mutex-guarded buffer.
 *
 * And only while its tab is the one being looked at, as for the other two things
 * that ask in the background. At INFO every poll is a line in the buffer it
 * shows, so a log screen left in a hidden tab overnight wrote one every few
 * seconds into five thousand, and by morning had pushed out the lines somebody
 * would have come to read. Looking again asks for what was missed in one go.
 */
function logViewerActive() {
  const card = $('#log-card');
  if (!card) return false;

  // The sign-in screen being up means there is no session to poll with. Without
  // this the poller keeps asking through a password change - which ends every
  // session - and paints the screen with authentication failures. And only on
  // its own tab: on one that is not chosen it is as unseen as on a screen that
  // is not.
  return can('settings:manage') && !$('#view-admin').hidden && !onAHiddenTab(card)
    && $('#login-screen').hidden && !document.hidden;
}

function setLogStatus(text) {
  const status = $('#log-status');
  if (status) status.textContent = text;
}

/**
 * What a page of the log has to admit about itself: where the output stops
 * being one unbroken run of lines. Empty when it is one.
 *
 * The three are not alternatives, which is why this is not a chain of else. A
 * viewer that was paused, or sat in a tab the browser put to sleep, comes back
 * to a process started while it was away and follows on into a log that has
 * been written for hours: it has begun again *and* its first lines have left
 * the buffer *and* more are left than a page holds. Said one at a time, a
 * restart was announced over a page that began three hundred lines in.
 */
function logGaps(page) {
  const said = [];

  if (page.restarted) {
    // The lines above were another process's. The output is one column of
    // lines and would otherwise run the old log into the new one as though
    // nothing had happened between them.
    said.push(t('log.restarted',
      'The application has started again. What follows is the log of the new process.'));
  }

  if (page.dropped > 0) {
    said.push(t('log.dropped',
      'Older lines have been discarded from the buffer and cannot be recovered.'));
  }

  if (page.skipped > 0) {
    // More arrived than one page holds - after a pause, or on a busy
    // installation - and the newest were shown.
    said.push(t('log.skipped',
      'More lines arrived than one page holds, so {0} were passed over to show the newest.')
      .replace('{0}', String(page.skipped)));
  }

  return said.join(' ');
}

async function pollLog({ background = false } = {}) {
  if (!logViewerActive() || logView.polling) return;

  logView.polling = true;

  try {
    const query = new URLSearchParams({ since: String(logView.since), limit: '500' });
    if (logView.epoch) query.set('epoch', logView.epoch);

    const levels = selectedLogLevels();
    // Every level ticked is the same request as none, and sending none keeps
    // the server from filtering at all.
    if (levels.length > 0 && levels.length < (logView.levels?.length ?? 0)) {
      query.set('levels', levels.join(','));
    }

    const search = $('#log-search').value.trim();
    if (search) query.set('search', search);

    const page = await api(`/admin/logs?${query}`, { background });

    if (logView.levels === null) buildLogLevelFilters(page.levels ?? []);

    if (!page.available) {
      setLogStatus(t('log.unavailable',
        'Log capture is not installed in this process, so there is nothing to show.'));
      return;
    }

    logView.since = page.lastSeq ?? logView.since;
    logView.epoch = page.epoch ?? logView.epoch;

    appendLogLines(page.records ?? []);

    const gaps = logGaps(page);
    if (gaps) {
      const warning = $('#log-warning');

      warning.textContent = gaps;
      warning.hidden = false;
    }

    setLogStatus(logView.paused
      ? t('log.paused', 'Paused.')
      : `${t('log.upTo', 'Up to line')} ${logView.since}`);
  } catch (err) {
    if (err.status === 401 || err.status === 403) {
      // The session ended - a password change does that, and so does an
      // expiry. Retrying would produce one failure per interval for as long as
      // the tab stays open. Signing in again restarts it, because switchView
      // does.
      stopLogPolling({ refused: true });
      setLogStatus(t('log.signedOut', 'Not signed in any more; the log stopped updating.'));

      return;
    }

    // Any other failure leaves it running: a viewer that gives up on one bad
    // request is useless during exactly the incident it exists for.
    setLogStatus(`${t('log.failed', 'Could not read the log')}: ${err.message}`);
  } finally {
    logView.polling = false;
  }
}

/** Builds the level chips from what the server says it can emit. */
function buildLogLevelFilters(levels) {
  logView.levels = levels;

  const holder = $('#log-levels');
  holder.replaceChildren();

  for (const level of levels) {
    const label = document.createElement('label');
    const input = document.createElement('input');

    input.type = 'checkbox';
    input.value = level;
    input.checked = !logView.quiet.has(level);

    label.append(input, document.createTextNode(level));
    holder.append(label);
  }

  warnAboutLevelsTheProcessDoesNotWrite();
}

/** The levels, quietest first, so two of them can be compared. */
const LOG_LEVELS_BY_DETAIL = ['DEBUG', 'INFO', 'NOTICE', 'WARN', 'ERROR', 'FATAL'];

/**
 * Says so when a ticked level is one the running process never writes.
 *
 * These boxes filter what was captured; they do not ask for more. The sink reads
 * the process's own output, so a level the logger is not writing was never
 * captured and can never appear - which makes ticking DEBUG on a process running
 * at INFO look like a filter that is broken rather than one that is working
 * exactly as intended and has nothing to show.
 *
 * The level itself is set on the logging card, and that card is the one place
 * that says when a saved level applies - this one went on saying "at the next
 * start" after that had stopped being true, beside a card saying "at once".
 * So this is a sentence rather than a button, and it stops at naming the card:
 * being told where the level is beats waiting for lines that are not coming.
 */
function warnAboutLevelsTheProcessDoesNotWrite() {
  const warning = $('#log-level-warning');
  if (!warning) return;

  const running = LOG_LEVELS_BY_DETAIL.indexOf(logView.runningLevel ?? '');
  if (running < 0) {
    warning.hidden = true;

    return;
  }

  const quieter = selectedLogLevels()
    .filter((level) => LOG_LEVELS_BY_DETAIL.indexOf(level) >= 0
      && LOG_LEVELS_BY_DETAIL.indexOf(level) < running);

  warning.textContent = quieter.length
    ? t('log.levelTooQuiet',
      'This installation is writing {0} and above, so {1} will stay empty. '
      + 'The log level is set under "Logging, metrics and tracing" just above.')
      .replace('{0}', logView.runningLevel)
      .replace('{1}', quieter.join(', '))
    : '';

  warning.hidden = !warning.textContent;
}

function appendLogLines(records) {
  if (records.length === 0) return;

  const output = $('#log-output');

  // Whether to scroll afterwards has to be decided before anything is added,
  // because appending changes scrollHeight.
  const follow = $('#log-follow').checked && atLogBottom(output);

  const batch = document.createDocumentFragment();

  for (const record of records) {
    const line = document.createElement('div');
    line.className = 'log-line';
    line.dataset.level = record.level;

    const time = document.createElement('span');
    time.className = 'log-time';
    time.textContent = formatLogTime(record.time);

    const level = document.createElement('span');
    level.className = 'log-level';
    level.textContent = record.level;

    const message = document.createElement('span');
    message.className = 'log-message';
    // textContent, not innerHTML: these are log lines, and a log line is
    // attacker-influenced text - a failed sign-in carries whatever address was
    // typed into it.
    message.textContent = record.message;

    if (record.traceId) line.title = fillIn(t('log.trace', 'Trace ID {0}'), [record.traceId]);

    line.append(time, level, message);
    batch.append(line);
  }

  output.append(batch);

  // The view is not the buffer: keeping every line since the screen opened
  // would grow without limit in a long incident.
  while (output.childElementCount > LOG_MAX_LINES) output.firstElementChild.remove();

  if (follow) output.scrollTop = output.scrollHeight;
}

/**
 * Whether the view is scrolled to the end.
 *
 * Scrolling up is a deliberate act - reading something. Following would yank
 * the reader back down on the next poll, so it only applies while they are
 * already at the bottom.
 */
function atLogBottom(output) {
  return output.scrollHeight - output.scrollTop - output.clientHeight < 40;
}

/**
 * When a log line was written: the time to the second, and the day as well
 * whenever it was not today.
 *
 * In the account's own zone, like every other moment on this screen - see
 * fmtMoment. It was the browser's, so on a device set to another zone the log
 * and the token list beside it gave the same minute two different times.
 *
 * The day because the buffer outlives it. It holds the last five thousand
 * lines, and on a quiet installation - or one logging at WARN, as the manual
 * asks of one with a schedule - those reach back days, so "03:00:01 ERROR"
 * could not be told from this morning's.
 */
function formatLogTime(iso) {
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return '';

  const timeZone = me.user?.effectiveTimezone || undefined;
  const dayOf = (moment) => new Intl.DateTimeFormat('en-CA', { timeZone }).format(moment);

  return new Intl.DateTimeFormat(activeLocale(), {
    ...(dayOf(at) === dayOf(new Date()) ? {} : { day: '2-digit', month: '2-digit', year: 'numeric' }),
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
    timeZone,
  }).format(at);
}

// -------------------------------------------------------- maintenance mode

/**
 * Renders the notice, and reports whether the installation is out of service.
 *
 * Read on its own rather than as part of the branding, because it has to work on
 * the sign-in screen - where there is no session and most of the API is refused.
 * background is for a read nobody on this screen asked for, which the stream's
 * announcement is.
 */
async function loadMaintenance({ background = false } = {}) {
  const banner = $('#maintenance-banner');
  if (!banner) return false;

  let state = { enabled: false, message: '' };

  try {
    state = await api('/maintenance', { background });
  } catch {
    // Not fatal. An installation whose settings cannot be read has a bigger
    // problem than a missing banner, and the request that needs them will say so.
    banner.hidden = true;

    return false;
  }

  const notice = state.enabled
    ? (state.message || t('err.maintenance',
      'This installation is temporarily unavailable for maintenance.'))
    : '';

  banner.textContent = notice;
  banner.hidden = !state.enabled;

  // And again inside the sign-in screen, which covers the banner above: it is
  // fixed over the whole viewport with an opaque background, so somebody who is
  // not signed in would never see the one at the top of the page.
  const onLogin = $('#login-maintenance');
  if (onLogin) {
    onLogin.textContent = notice;
    onLogin.hidden = !state.enabled;
  }

  // And who may still come in. The notice above is whatever the administrator
  // typed - "back at 14:00" - which tells somebody nothing about why their own
  // password was refused, so they try it again. This line is the application's
  // own and says the refusal is not about them.
  const who = $('#login-maintenance-who');
  if (who) who.hidden = !state.enabled;

  // The form, for the administrator who is looking at it - unless they are part
  // way through typing the notice, which this runs often enough to interrupt:
  // every load of the administration screen passes through here.
  //
  // The banners above are filled either way. They say what the installation is
  // doing, which is true whatever anybody is typing.
  const form = $('#form-maintenance');
  if (form && !beingEdited(form)) {
    form.elements.enabled.checked = Boolean(state.enabled);
    form.elements.message.value = state.message ?? '';

    // And as the defaults, which is how the form remembers what the server said
    // rather than what the markup shipped. Two things read it: the question below
    // asks only when this is being switched on, and a reset puts the card back to
    // the installation's own state instead of to "in service", which is a lie on
    // an installation that is out of it.
    form.elements.enabled.defaultChecked = Boolean(state.enabled);
    form.elements.message.defaultValue = state.message ?? '';
    form.elements.version.value = state.version ?? '';
  }

  return Boolean(state.enabled);
}

function wireMaintenance() {
  const form = $('#form-maintenance');
  if (!form) return;

  // async, because the question is now a dialog that resolves rather than a
  // browser box that blocks the page.
  form.addEventListener('submit', async (event) => {
    event.preventDefault();

    const enabled = form.elements.enabled.checked;

    // What the server last said, kept by the form itself. Asked of that rather
    // than of the box, because "is out of service" and "is being put out of
    // service" are different questions and only the second is worth a dialog.
    const wasEnabled = form.elements.enabled.defaultChecked;

    // Asked about only when switching it on. Turning it off needs no
    // confirmation: that is the direction that ends an outage, and a dialog in
    // front of it is a dialog between somebody and fixing their installation.
    //
    // Nor when it is already on. An administrator changing the notice they are
    // showing - "back at 14:00" - was asked whether to do the thing that had
    // already been done, and cancelling then put the box somewhere it had never
    // been: the card read "in service" over an installation that was out of it.
    if (enabled && !wasEnabled) {
      const proceed = await confirmDialog({
        title: t('maint.title', 'Maintenance mode'),
        text: t('maint.confirm',
          'Turn this installation out of service? Everyone who may not administer it will be turned away.'),
        confirmLabel: t('maint.enabled', 'Out of service'),
      });

      if (!proceed) {
        // Put back to what the server said, because the checkbox has already
        // been ticked by the click that opened this question.
        form.elements.enabled.checked = wasEnabled;

        return;
      }
    }

    saveForm(form,
      () => putOpened(form, '/settings/maintenance', {
        enabled, message: form.elements.message.value, version: form.elements.version.value,
      }),
      enabled
        ? t('maint.onSaved', 'The installation is now out of service.')
        : t('maint.offSaved', 'The installation is back in service.'),
      () => {
        // What was just saved is what the server says now. Remembered here
        // rather than left to the reload, which leaves the form alone once
        // somebody types in it: an administrator starting the notice as it ran
        // left the form remembering "in service", and the next save asked
        // again whether to put the installation out of it.
        form.elements.enabled.defaultChecked = enabled;

        return loadMaintenance();
      });
  });
}

// ---------------------------------------------------------------- timezone

/**
 * A short list to fall back on where the browser cannot enumerate zones.
 *
 * Deliberately not a curated "important zones" list, which would be a
 * permanent maintenance burden and would still be wrong for someone: it exists
 * only so the picker is never empty, and the server accepts any valid name.
 */
const FALLBACK_TIMEZONES = [
  'UTC', 'Europe/London', 'Europe/Berlin', 'Europe/Zurich', 'Europe/Vienna',
  'Europe/Moscow', 'America/New_York', 'America/Chicago', 'America/Denver',
  'America/Los_Angeles', 'America/Sao_Paulo', 'Asia/Dubai', 'Asia/Kolkata',
  'Asia/Shanghai', 'Asia/Tokyo', 'Australia/Sydney', 'Pacific/Auckland',
];

/** Every zone this browser knows, so the picker matches the tz database. */
function availableTimezones() {
  try {
    const supported = Intl.supportedValuesOf?.('timeZone');
    if (supported?.length) return supported;
  } catch {
    // Older browsers have no supportedValuesOf; the fallback covers them.
  }

  return FALLBACK_TIMEZONES;
}

/** The current time in a zone, so a choice can be checked at a glance. */
function timeIn(timeZone) {
  try {
    return new Intl.DateTimeFormat(activeLocale(), {
      timeZone, dateStyle: 'medium', timeStyle: 'short',
    }).format(new Date());
  } catch {
    return '';
  }
}

/**
 * Fills a zone picker.
 *
 * inheritLabel, when given, adds an empty option meaning "follow the instance
 * setting". That option is the point of the personal picker: without it every
 * account would be pinned to a zone the moment someone opened the screen, and
 * changing the instance zone would then move nobody.
 */
function fillTimezoneSelect(select, selected, inheritLabel) {
  const zones = availableTimezones();

  select.replaceChildren();

  if (inheritLabel !== undefined) {
    select.append(el('option', { value: '', text: inheritLabel }));
  }

  for (const zone of zones) {
    select.append(el('option', { value: zone, text: zone }));
  }

  // A stored zone this browser does not list would otherwise be silently
  // dropped, and saving the form would change it without anyone asking.
  if (selected && !zones.includes(selected)) {
    select.append(el('option', { value: selected, text: selected }));
  }

  select.value = selected ?? '';
}

/** Shows what time it currently is in the picked zone. */
function showTimeIn(select, output, fallbackZone) {
  const zone = select.value || fallbackZone;
  const now = timeIn(zone);

  output.textContent = now ? `${zone} — ${now}` : '';
}

/** Loads the personal zone into "My account". */
function fillMyTimezone() {
  // Not over somebody who is part way through filling it in. This runs after
  // every save on the screen and after a language is chosen, and it used to
  // replace whatever had been typed with the server's copy.
  if (beingEdited($('#form-my-timezone'))) return;

  const select = $('#my-timezone');
  const inherit = `${t('tz.inherit', 'Follow the instance setting')}`;

  // Naming the effective zone in this option made it read "follow the instance
  // setting (Africa/Abidjan)" right after Africa/Abidjan had been chosen by
  // hand - an offer to change nothing, and no way to find out what stopping
  // would actually give you. See instanceZone.
  const instance = instanceZone();

  fillTimezoneSelect(select, me.user?.timezone ?? '', `${inherit} (${instance})`);

  // The clock beside the picker follows the picker: with nothing chosen it
  // shows the instance's zone, which is what would apply.
  showTimeIn(select, $('#my-timezone-now'), instance);
}

/**
 * The zone "follow the instance setting" would actually give you.
 *
 * Not the zone in effect for this account: they are the same until somebody
 * picks one of their own, and then they are not. Written here rather than at
 * each of the two places that need it, because it is one rule about what an
 * option means and a rule in two places is a rule that can be changed in one.
 */
function instanceZone() {
  return me.user?.instanceTimezone ?? me.user?.effectiveTimezone ?? 'UTC';
}

/**
 * Wires one zone picker: the clock beside it follows it, and the form saves it.
 *
 * Both pickers on this screen do exactly this and differ in three things - the
 * controls, where the choice is saved, and which zone the clock falls back to
 * when nothing is chosen. Those are the arguments.
 *
 * `fallback` is a function rather than a value because the personal picker's
 * answer depends on the account, which arrives after this runs.
 */
function wireTimezonePicker(select, clock, form, endpoint, fallback) {
  // Picking the "follow the instance setting" line has to show the time it
  // would actually be, not the time in the zone being left.
  select.addEventListener('change', () => showTimeIn(select, clock, fallback()));

  form.addEventListener('submit', (e) => {
    e.preventDefault();
    saveForm(e.target,
      () => api(endpoint, {
        method: 'PUT', body: JSON.stringify({ timezone: select.value }),
      }),
      t('tz.saved', 'Timezone saved'),
      refreshAll);
  });
}

function wireTimezones() {
  wireTimezonePicker($('#my-timezone'), $('#my-timezone-now'), $('#form-my-timezone'),
    '/me/timezone', instanceZone);

  // UTC, because there is nothing above the instance to inherit from.
  wireTimezonePicker($('#instance-timezone'), $('#instance-timezone-now'), $('#form-timezone'),
    '/settings/timezone', () => 'UTC');
}

// ------------------------------------------------------------ out of office

/**
 * Draws the account's absence on My account: its days, who covers, and the
 * colleagues there are to choose from.
 *
 * The colleagues are asked for each time, because who is in use changes while
 * the screen stays open. An absence whose last day is over arrives as none, so
 * the card starts empty again without anybody clearing it. A colleague named
 * before and out of use since is kept in the list, because the server keeps
 * them where they were named - left out, saving the days would quietly take the
 * substitute away.
 */
async function fillOutOfOffice() {
  const form = $('#form-out-of-office');
  if (!form || !can('tickets:read') || beingEdited(form)) return;

  const people = (await api('/me/substitutes'))?.items ?? [];

  // Not over somebody who started on it while the list was on its way.
  if (beingEdited(form)) return;

  const away = me.user?.outOfOffice ?? null;

  fillAbsence(form, people, away);
  $('#away-clear').hidden = !away;
  $('#away-state').textContent = awaySentence(away);
}

/**
 * fillAbsence puts an absence into a form asking one - its days, and who covers
 * among the people offered. A colleague named before and out of use since is
 * kept in the list, because the server keeps them where they were named - left
 * out, saving the days would quietly take the substitute away.
 */
function fillAbsence(form, people, away) {
  const options = people.map((person) => new Option(person.name, String(person.id)));

  if (away?.substituteId && !people.some((person) => person.id === away.substituteId)) {
    options.push(new Option(away.substituteName, String(away.substituteId)));
  }

  const select = form.elements.substituteId;

  select.replaceChildren(new Option(t('away.nobody', 'Nobody'), ''), ...options);
  select.value = away?.substituteId ? String(away.substituteId) : '';

  setDateField(form.elements.start, away?.start ?? '');
  setDateField(form.elements.end, away?.end ?? '');
}

/** awayBody is what a form asking an absence sends. */
function awayBody(form) {
  const substitute = form.elements.substituteId.value;

  return JSON.stringify({
    start: form.elements.start.value,
    end: form.elements.end.value,
    ...(substitute ? { substituteId: Number(substitute) } : {}),
  });
}

/** awayWhen is when an absence is, as it stands: under way until a day, or planned from one to another. */
function awayWhen(away) {
  return away.away
    ? fillIn(t('away.under', 'Away until {0}'), [fmtDate(away.end)])
    : fillIn(t('away.planned', 'Away from {0} to {1}'), [fmtDate(away.start), fmtDate(away.end)]);
}

/** What My account says about an absence, as the server last answered it. */
function awaySentence(away) {
  if (!away) return '';

  const who = away.substituteName
    ? fillIn(t('away.covered', '{0} covers for you.'), [away.substituteName])
    : t('away.uncovered', 'Nobody covers for you.');

  return `${awayWhen(away)}. ${who}`;
}

/** Opens the window that says when an account is away and who covers for it. */
async function openUserAwayForm(user) {
  const form = $('#form-user-away');
  if (!form) return;

  const people = (await api(`/users/${user.id}/substitutes`))?.items ?? [];

  form.reset();
  form.dataset.user = String(user.id);
  $('#user-away-who').textContent = user.name;
  fillAbsence(form, people, user.outOfOffice ?? null);
  $('#user-away-clear').hidden = !user.outOfOffice;
  form.hidden = false;
  openFormPopup(form, closeUserAwayForm);
  (form.querySelector('.date-shown') ?? form.elements.start).focus();
}

/** closeUserAwayForm puts the absence window back where it stands, out of sight. */
function closeUserAwayForm() {
  const form = $('#form-user-away');
  if (!form) return;

  closeFormPopup(form);
  form.hidden = true;
}

/** wireUserAwayForm saves or takes back an account's absence, and closes the window. */
function wireUserAwayForm() {
  const form = $('#form-user-away');
  if (!form) return;

  $('#user-away-cancel')?.addEventListener('click', closeUserAwayForm);

  form.addEventListener('submit', (e) => {
    e.preventDefault();

    mutate(
      () => api(`/users/${form.dataset.user}/out-of-office`, { method: 'PUT', body: awayBody(form) }),
      t('away.saved', 'Absence saved'),
      async () => { closeUserAwayForm(); await refreshAll(); });
  });

  $('#user-away-clear')?.addEventListener('click', () => {
    mutate(
      () => api(`/users/${form.dataset.user}/out-of-office`, { method: 'DELETE' }),
      t('away.takenBack', 'Absence taken back'),
      async () => { closeUserAwayForm(); await refreshAll(); });
  });
}

function wireOutOfOffice() {
  const form = $('#form-out-of-office');
  if (!form) return;

  form.addEventListener('submit', (event) => {
    event.preventDefault();

    saveForm(form,
      () => api('/me/out-of-office', { method: 'PUT', body: awayBody(form) }),
      t('away.saved', 'Absence saved'),
      refreshAll);
  });

  // Through saveForm as well, so that what was typed into the card goes with
  // the absence rather than being kept as a draft of one nobody wants.
  $('#away-clear').addEventListener('click', () => {
    saveForm(form,
      () => api('/me/out-of-office', { method: 'DELETE' }),
      t('away.cleared', 'You are not away any more'),
      refreshAll);
  });
}

// ------------------------------------------------------------------- theme

/**
 * How often "automatic" re-checks the clock.
 *
 * A dashboard left open across the evening should follow the day rather than
 * stay bright until someone reloads it. A minute is far more often than it can
 * matter and costs nothing.
 */
const THEME_RECHECK_MS = 60_000;

/**
 * Applies an appearance and remembers it for the next first paint.
 *
 * The remembering is a cache, not the setting. The setting lives on the account
 * - see wireAppearanceCard - and the copy in this browser exists for one reason:
 * theme.js runs before anything has been asked of the server, and without it the
 * page paints in the wrong colours and corrects itself a moment later. It is
 * cleared on the way out, so the next person starts from the clock.
 */
function setThemePreference(preference) {
  const theme = window.qubitDeskTheme;

  document.documentElement.dataset.themePreference = preference;
  document.documentElement.dataset.theme = theme.resolve(preference);

  try {
    if (preference === 'auto') localStorage.removeItem(theme.STORAGE_KEY);
    else localStorage.setItem(theme.STORAGE_KEY, preference);
  } catch {
    // Storage can be refused; the choice still holds for this page.
  }
}

/**
 * Saves the card the appearance and the language are chosen on, and puts both on
 * the screen once they are kept.
 *
 * The appearance goes to the account - which is the whole point of moving it off
 * the device, where a shared machine handed the next person the last one's dark
 * mode - and holds for the page alone where nobody is signed in to keep it.
 * "auto" is sent as an empty value, because on the account the absence of a
 * choice is what following the clock means.
 *
 * The language is sent only where another one was chosen, because a new one is
 * followed by a reload of every screen, which draws everything in it. It is put
 * on the screen before that reload, and the answer to the save is worked out
 * after it, so that the answer is said in the language just chosen: worked out
 * when the card was sent, it came in the language being left.
 */
function wireAppearanceCard() {
  const form = $('#appearance-card');
  if (!form) return;

  form.addEventListener('submit', (event) => {
    event.preventDefault();

    const theme = form.elements.theme.value;
    const stored = theme === 'auto' ? '' : theme;
    const language = form.elements.language.value;
    const another = Boolean(language) && language !== activeLanguage();

    saveForm(form, async () => {
      if (me.user) {
        await api('/me/theme', { method: 'PUT', body: JSON.stringify({ theme: stored }) });
        me.user.theme = stored;
      }

      if (another) {
        await api('/me/language', { method: 'PUT', body: JSON.stringify({ language }) });
        if (me.user) me.user.language = language;
      }
    }, null, async () => {
      setThemePreference(theme);

      // Before the reload, which would otherwise hold the answer back for as long
      // as a dozen loads take: the language needs only its dictionary.
      if (another) await applyLanguage(language);
      toast(t('appearance.saved', 'Appearance and language saved'), 'ok');

      if (another) await refreshAll();
    });
  });
}

/** Puts the signed-in account's appearance on the screen, and in its picker unless a choice there waits to be saved. */
function applyAccountTheme() {
  setThemePreference(me.user?.theme || 'auto');

  const picker = $('#theme-picker');
  if (picker && !beingEdited(picker.form)) picker.value = me.user?.theme || 'auto';
}

/** Puts the appearance this device keeps in its picker, and keeps "automatic" honest as the day passes. */
function wireTheme() {
  const picker = $('#theme-picker');
  const theme = window.qubitDeskTheme;

  picker.value = theme.stored();

  setInterval(() => {
    if (document.documentElement.dataset.themePreference !== 'auto') return;

    const now = theme.resolve('auto');
    if (now !== document.documentElement.dataset.theme) {
      document.documentElement.dataset.theme = now;
    }
  }, THEME_RECHECK_MS);
}

// ------------------------------------------------------------- screen tabs

/**
 * Sorts every screen with a row of tabs into its tabs.
 *
 * Each had grown into one long column of cards - Settings to well over six
 * thousand pixels - which is a page somebody scrolls through rather than reads.
 * A card says which tab it is on with data-tab and keeps its place in the
 * markup; this moves it into its tab's panel once, in the order the markup has
 * them, so the order of the markup is still the order on screen within a tab.
 *
 * A tab is offered while something on it is shown. Whether a card is shown, and
 * to whom, is decided by the code that loads it and by the account's rights,
 * and neither has any business knowing which tab the card is on - so the cards'
 * own hidden is watched instead of every place that sets it being taught.
 */
function arrangeScreenTabs() {
  for (const strip of $$('.screen-tabs')) {
    const view = strip.closest('.view');
    if (!view) continue;

    const cards = $$('[data-tab]', view);

    for (const card of cards) {
      $(`[role="tabpanel"][data-card-panel="${card.dataset.tab}"]`, view)?.append(card);
    }

    for (const tab of $$('[role="tab"]', strip)) {
      tab.addEventListener('click', () => chooseScreenTab(view, tab.dataset.cardTab));
    }

    strip.addEventListener('keydown', (event) => walkTheScreenTabs(strip, event));

    const watcher = new MutationObserver(() => offerTheTabsThatHoldSomething(view));
    for (const card of cards) watcher.observe(card, { attributes: true, attributeFilter: ['hidden'] });

    showScreenTab(view, rememberedScreenTab(view) ?? $('[role="tab"]', strip)?.dataset.cardTab);
    offerTheTabsThatHoldSomething(view);
  }
}

/**
 * Shows one tab of a screen, and hides the panels of the others.
 *
 * Kept for the session, per screen, so a reload comes back to the same tab
 * rather than to the first one, which is seldom where somebody was working -
 * unless remember is false, for a tab only standing in for an empty one.
 */
function showScreenTab(view, key, { focus = false, remember = true } = {}) {
  if (!key) return;

  for (const tab of $$('[role="tab"]', view)) {
    const chosen = tab.dataset.cardTab === key;

    tab.setAttribute('aria-selected', String(chosen));
    tab.tabIndex = chosen ? 0 : -1;

    if (chosen && focus) tab.focus();
  }

  for (const panel of $$('[role="tabpanel"]', view)) {
    const shown = panel.dataset.cardPanel === key;
    if (panel.hidden === shown) panel.hidden = !shown;
  }

  if (!remember) return;

  try {
    sessionStorage.setItem(tabKey(view), key);
  } catch {
    // Private browsing refuses storage; the screen then opens on its first tab.
  }
}

/**
 * Changes to another tab of a screen.
 *
 * What the tabs left behind showed is let go as it is when the screen itself is
 * left: on a tab that is not chosen it is just as unseen. A password read in the
 * clear goes back behind its dots; a token's value and a second factor's key -
 * each a credential shown once - come off their cards; and the log stops being
 * read.
 */
function chooseScreenTab(view, key, options) {
  showScreenTab(view, key, options);

  hideEveryRevealedPassword();

  if (onAHiddenTab($('#token-card'))) forgetTheTokenValue();
  if (onAHiddenTab($('#totp-card')) && $('#totp-setup') && !$('#totp-setup').hidden) renderTOTPState();

  if (logViewerActive()) schedulePoll({ immediate: true });
  else stopLogPolling();
}

/** Where the session keeps the tab chosen on a screen: on a screen that shows one record, for that record alone. */
function tabKey(view) {
  return ['qubitdesk.tab', view.id, view.dataset.record].filter(Boolean).join('.');
}

/** The tab a screen last showed in this session, if it still has it. */
function rememberedScreenTab(view) {
  let key = null;

  try {
    key = sessionStorage.getItem(tabKey(view));
  } catch {
    return null;
  }

  if (!key || !/^[a-z]+$/.test(key)) return null;

  return $(`[role="tab"][data-card-tab="${key}"]`, view) ? key : null;
}

/**
 * Offers the tabs that have something on them, and only those.
 *
 * The chosen one moves to the first left when it empties, and the strip goes
 * when one tab is all there is: a choice of one says nothing the cards do not.
 *
 * The tab moved to only stands in, so it is not remembered as anybody's choice,
 * and the one it stood in for comes back as soon as it holds something again.
 * Before anybody signs in, the rights hide every card on the overview's first
 * tab, as they do from a role that reads the statistics without the tickets:
 * remembering the stand-in would open the overview on its statistics for the
 * rest of the session, for a role that has the first tab as well.
 */
function offerTheTabsThatHoldSomething(view) {
  const tabs = $$('[role="tab"]', view);
  let first = null;

  for (const tab of tabs) {
    const panel = document.getElementById(tab.getAttribute('aria-controls'));
    const holds = [...(panel?.children ?? [])].some((card) => !card.hidden);

    if (tab.hidden === holds) tab.hidden = !holds;
    if (holds && !first) first = tab;
  }

  const strip = $('.screen-tabs', view);
  const several = tabs.filter((tab) => !tab.hidden).length > 1;

  if (strip && strip.hidden === several) strip.hidden = !several;

  const chosen = tabs.find((tab) => tab.getAttribute('aria-selected') === 'true');
  const wantedKey = rememberedScreenTab(view) ?? tabs[0]?.dataset.cardTab;
  const wanted = tabs.find((tab) => tab.dataset.cardTab === wantedKey);

  if (wanted && !wanted.hidden) {
    if (chosen !== wanted) chooseScreenTab(view, wantedKey, { remember: false });

    return;
  }

  if (first && (!chosen || chosen.hidden)) chooseScreenTab(view, first.dataset.cardTab, { remember: false });
}

/** Moves along a strip with the arrow keys, Home and End, as any tab strip does. */
function walkTheScreenTabs(strip, event) {
  const tabs = $$('[role="tab"]', strip).filter((tab) => !tab.hidden);
  const at = tabs.indexOf(document.activeElement);
  if (at < 0) return;

  const to = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: tabs.length - 1 }[event.key];
  if (to === undefined) return;

  event.preventDefault();
  chooseScreenTab(strip.closest('.view'), tabs[(to + tabs.length) % tabs.length].dataset.cardTab, { focus: true });
}

/**
 * Opens the tab a card is on, for whatever is about to point at it - a banner's
 * way to a card, or a step of the guided tour. A scroll to an element on a tab
 * that is not chosen lands nowhere, and a ring drawn round it rings nothing.
 */
function openTheTabOf(node) {
  const panel = node?.closest('[role="tabpanel"]');
  const view = panel?.closest('.view');

  if (panel?.hidden && view) chooseScreenTab(view, panel.dataset.cardPanel);
}

/** Says on the tab a card is on how many things the card holds, or nothing once it holds nobody's. */
function countOnTheTab(card, count) {
  const panel = card.closest('[role="tabpanel"]');
  const said = panel && $(`[aria-controls="${panel.id}"] .tab-count`);

  if (said) said.textContent = count === null ? '' : `(${fmtCount(count)})`;
}

/** Whether an element is on a tab of its screen that is not the chosen one. */
function onAHiddenTab(node) {
  return Boolean(node?.closest('[role="tabpanel"]')?.hidden);
}

/**
 * The keyboard's shortcuts, asked for by the maintainer on 2026-12-07 with a
 * legend on My account's Privacy & help. One table for the keys and the legend,
 * so the legend cannot name a key that does nothing, nor a key act without the
 * legend naming it.
 *
 * A key of its own acts only where nothing else wants it: not in a field
 * somebody is typing into, not through a window, a menu or the tour, and not on
 * the sign-in screen. Each action answers whether it did something, and a key
 * that did nothing keeps what the browser does with it - Firefox's quick find on
 * /, an arrow scrolling the page.
 *
 * Those keys can be switched off on the legend's card, as WCAG 2.1.4 asks of a
 * shortcut that is a single character: speech input and a screen reader's own
 * keys press letters nobody meant as a shortcut. Ctrl+S and Escape are no single
 * character, and stay.
 *
 * `press` is what KeyboardEvent.key says, a letter in lower case; `keys` is what
 * the legend draws; `marks` names the controls that carry a key as
 * aria-keyshortcuts, so that a screen reader says it beside them; `caps` names
 * what the key would act on now, each with the key its cap shows - see the key
 * caps below.
 */
const SHORTCUTS = [
  {
    press: ['?'], keys: ['?'],
    what: () => t('keys.legend', 'This legend'),
    act: showTheShortcuts,
  },
  {
    press: ['0'], keys: ['0'], marks: [['#app-title', '0']],
    caps: () => [[$('#app-title'), '0']],
    what: () => t('welcome.goTo', 'Welcome page'),
    act: () => {
      switchView('welcome');
      return true;
    },
  },
  {
    press: ['1', '2', '3', '4', '5', '6', '7', '8', '9'], places: true,
    caps: () => offeredPlaces().slice(0, 9).map((tab, i) => [tab, String(i + 1)]),
    act: (key) => goToPlace(Number(key)),
  },
  {
    press: ['n'], keys: ['N'], marks: [['#create-here', 'N']],
    caps: () => [[$('#create-here'), 'N']],
    what: () => t('keys.new', 'Create what the + on the bar names'),
    act: beginWhatTheBarNames,
  },
  {
    press: ['/'], keys: ['/'], marks: [['input[type="search"]', '/']],
    caps: () => {
      const field = searchForTheSlash();

      return [[field?.closest('.search-box') ?? field, '/']];
    },
    what: () => t('keys.search', 'Search on this screen, or else from the bar'),
    act: searchThisScreen,
  },
  {
    chord: true, keys: () => [controlKey(), 'S'],
    // Blue, as the one key that works with Ctrl held.
    caps: () => [[defaultSubmit(formInHand(document.activeElement)),
      APPLE_KEYBOARD ? '⌘S' : `${controlKey()}+S`, true]],
    what: () => t('keys.save', 'Save the form you are in'),
  },
  {
    chord: true, keys: ['Esc'],
    caps: () => [[closedByEscape(), 'Esc']],
    what: () => t('keys.close', 'Close a window, a menu or the tour'),
  },
  {
    chord: true, keys: () => [controlKey()],
    what: () => t('keys.held', 'Held a moment: shows the keys on the controls'),
  },
];

/** What the legend and the caps call the key that saves: Ctrl, or ⌘ on an Apple keyboard. */
function controlKey() {
  return APPLE_KEYBOARD ? '⌘' : t('keys.control', 'Ctrl');
}

/** Whether the keyboard is an Apple one, whose Command key saves where Ctrl does on any other. */
const APPLE_KEYBOARD = /mac|iphone|ipad/i.test(navigator.userAgentData?.platform ?? navigator.platform ?? '');

/**
 * Listens for the shortcuts. Ctrl+S is asked first and wherever the focus is,
 * because it is for the field somebody is typing into - but not with Shift,
 * which is Firefox's screenshot. A key of its own acts only where
 * shortcutsMayAct allows it, and never with Ctrl, Alt or Command held, which
 * are the browser's: Ctrl+2 is its second tab. A key held down acts once -
 * none of them is one whose repeating is the point - and Ctrl+S least of all,
 * which held over a form would save it once for every repeat. Its repeats are
 * taken all the same, or the browser saves the page on the second.
 */
function wireShortcuts() {
  document.addEventListener('keydown', (e) => {
    // Answered already - by a row of tabs walking on with an arrow, say.
    if (e.defaultPrevented) return;

    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && e.key.toLowerCase() === 's') {
      e.preventDefault();
      if (!e.repeat) saveTheFormInHand(e.target);
      return;
    }

    if (e.ctrlKey || e.metaKey || e.altKey || !singleKeysOn() || !shortcutsMayAct(e.target)) return;

    const key = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    const shortcut = SHORTCUTS.find((entry) => entry.press?.includes(key));

    if (!shortcut || e.repeat) return;
    if (shortcut.act(key, e.target)) e.preventDefault();
  });
}

/**
 * Whether a key of its own may act: after a sign-in, with nothing open over the
 * screen, and not in a field, where the key is what somebody is typing. The tour
 * shows the screens itself, and a key moving the screen under it would leave
 * its ring round nothing.
 */
function shortcutsMayAct(target) {
  if (!$('#login-screen').hidden) return false;
  if (topmostOverlay() || tour.active || navigationMenuIsOpen() || accountMenuIsOpen() || rowMenuOpen) return false;

  return !target?.closest?.('input, textarea, select') && !target?.isContentEditable;
}

/**
 * Submits the form somebody is in, as its Save button does - validation,
 * refusals and all - and as Enter in one of its fields already does. A second
 * press while the first is on its way is the api's to refuse, as a second press
 * of the button is. Where there is no such form it says so, and saves nothing.
 *
 * Ctrl+S is never the browser's here, whose answer is to save the page: a page
 * a script draws is saved as an empty frame, with nothing of what was typed in
 * it. The maintainer met that in Firefox on 2026-12-07, in the window that adds
 * an account, and it was no Firefox matter: a press on the window's heading had
 * taken the focus out of the fields, and with the focus outside a form the key
 * was left to whichever browser it was.
 */
function saveTheFormInHand(target) {
  const form = formInHand(target);

  if (form) {
    form.requestSubmit();
  } else {
    toast(fillIn(t('keys.nothingToSave', 'Nothing to save here: {0}+S saves the form you are in.'), [controlKey()]), 'info');
  }
}

/**
 * The form Ctrl+S saves, from the first of three places that has one: the form
 * the focus is in; with a window open, the form in that window, wherever in it
 * the focus is - and never one under it, which the window is there to keep out
 * of reach; with the focus on nothing, as a press beside the fields leaves it,
 * the one form on the screen somebody has begun to fill in. Only a form with a
 * submit button counts, so a filter is not sent off by a key, and two forms
 * that could each be meant are neither.
 */
function formInHand(target) {
  const over = topmostOverlay();
  const focused = target?.closest?.('form');

  if (focused && (!over || over.contains(focused))) return defaultSubmit(focused) ? focused : null;

  const onNothing = !target || target === document.body || target === document.documentElement;
  const candidates = over ? $$('form', over) : (onNothing ? $$('form').filter(beingEdited) : []);
  const shown = candidates.filter((form) => defaultSubmit(form) && form.checkVisibility());

  return shown.length === 1 ? shown[0] : null;
}

/** A form's default button, its first submit button - the one Enter in a field presses - or null, as for a search, which saves nothing. */
function defaultSubmit(form) {
  if (!form || form.getAttribute('role') === 'search') return null;

  return [...form.elements].find((control) => control.type === 'submit') ?? null;
}

/** The places the navigation offers this reader, in its order, which a digit counts in. */
function offeredPlaces() {
  return $$('#tabs .tab[data-view]').filter((tab) => !tab.hidden);
}

function goToPlace(position) {
  const tab = offeredPlaces()[position - 1];
  if (!tab) return false;

  switchView(tab.dataset.view);

  return true;
}

/** Takes whoever pressed ? to the legend. */
function showTheShortcuts() {
  const card = $('#shortcuts-card');
  if (!card || card.hidden) return false;

  switchView('settings');
  openTheTabOf(card);
  card.scrollIntoView({ block: 'center' });

  return true;
}

/**
 * Puts the focus in the search the screen shows, a table's own among them, or else in
 * the bar's, which stands in More's sheet where the window is too narrow for it.
 */
function searchThisScreen() {
  const field = searchForTheSlash();
  if (!field) return false;

  if (field.closest('#tabs')) showNavigationMenu(true);
  field.focus({ preventScroll: true });
  field.select();
  if (field.closest('.view')) field.scrollIntoView({ block: 'center' });

  return true;
}

/** The search searchThisScreen puts the focus in, or null. */
function searchForTheSlash() {
  return $$('.view:not([hidden]) input[type="search"]').find((field) => !field.disabled && field.checkVisibility())
    ?? $('#form-quick-search:not([hidden]) input');
}

/** Whether the keys of their own act, which they do until the account switches them off here. */
function singleKeysOn() {
  return rememberedHere('shortcuts') !== 'off';
}

/**
 * Draws the legend from SHORTCUTS, with the places this reader has under their
 * digits, and marks each control with its key while the keys of their own act -
 * a key switched off is no shortcut to announce.
 */
function drawShortcuts() {
  const on = singleKeysOn();
  const places = offeredPlaces().slice(0, 9);

  for (const node of $$('[aria-keyshortcuts]')) node.removeAttribute('aria-keyshortcuts');

  if (on) {
    markShortcutKeys(document);
    places.forEach((tab, i) => tab.setAttribute('aria-keyshortcuts', String(i + 1)));
  }

  const rows = SHORTCUTS.flatMap((shortcut) => (shortcut.places
    ? places.map((tab, i) => ({ keys: [String(i + 1)], what: tab.textContent.trim() }))
    : [{
      keys: typeof shortcut.keys === 'function' ? shortcut.keys() : shortcut.keys,
      joint: shortcut.chord ? ' + ' : ' ',
      what: shortcut.what(),
    }]));

  $('#shortcut-legend')?.replaceChildren(...rows.map(({ keys, joint, what }) => el('div', {},
    el('dt', {}, ...keys.flatMap((key, i) => [i ? joint : null, el('kbd', { text: key })])),
    el('dd', { text: what }))));

  const form = $('#shortcuts-card');

  if (form && !beingEdited(form)) {
    form.elements.singleKeys.checked = on;
    form.elements.keyCapsAlways.checked = keyCapsAlways();
  }

  applyKeyCaps();
}

/**
 * Marks every control under root that a key of its own acts on, while those keys
 * act. The legend marks the whole document; a control made after it - a table's
 * search, grown at its eleventh row - is marked where it is made.
 */
function markShortcutKeys(root) {
  if (!singleKeysOn()) return;

  for (const [selector, key] of SHORTCUTS.flatMap((shortcut) => shortcut.marks ?? [])) {
    for (const node of $$(selector, root)) node.setAttribute('aria-keyshortcuts', key);
  }
}

/** Keeps the legend card's switches when the card is saved, as every setting is kept. */
function wireShortcutsCard() {
  const form = $('#shortcuts-card');
  if (!form) return;

  form.addEventListener('submit', (event) => {
    event.preventDefault();

    const on = form.elements.singleKeys.checked;
    const always = form.elements.keyCapsAlways.checked;

    // Not by rememberHere: a browser that keeps nothing has not saved them, and the card
    // has to say so.
    saveForm(form, async () => {
      if (on) localStorage.removeItem(keyHere('shortcuts'));
      else localStorage.setItem(keyHere('shortcuts'), 'off');

      if (always) localStorage.setItem(keyHere('key_caps'), 'always');
      else localStorage.removeItem(keyHere('key_caps'));
    }, t('keys.saved', 'Keyboard shortcuts saved'), drawShortcuts);
  });
}

// ---------------------------------------------------------------- key caps

/**
 * The keys on the controls - asked for by the maintainer on 2026-12-07 with the
 * legend, and chosen from pictures of them over the real screens: each key in a
 * cap at the corner of what it acts on, over everything, while Ctrl is held, and
 * always for whoever switches that on at the legend.
 *
 * Held is Ctrl alone for 0.3 seconds, because a cap that came up on the way to
 * Ctrl+C would flash at every copy - ⌘ on an Apple keyboard, which saves there.
 * Let go, the caps stay until the next key or press, because the keys they show
 * are pressed without it: Ctrl and a digit is the browser's tab, which no
 * browser leaves to a page.
 *
 * A cap stands on what its key would act on now, as the row of SHORTCUTS that
 * knows says - the search a slash goes to, the form Ctrl+S saves, the window
 * Escape closes - and only where that can be seen and pressed: nothing under a
 * window, scrolled away or behind a tab. Where the keys of a single character
 * are switched off, or would not act, Ctrl+S and Escape are all there is.
 * "Always" shows none on a screen worked with a finger, which has no keys.
 *
 * Drawn for the eye alone: assistive technology hears each key beside its
 * control from aria-keyshortcuts.
 */
const keyCaps = { always: false, shown: false, timer: 0, frame: 0, watching: null };

/**
 * FINGER_ONLY is a screen worked with a finger, where "always" shows no keys.
 * Only applyKeyCaps reads it, because it acts on what it reads: in Chromium a
 * read of an object's matches between a change and its event takes the event
 * away (measured), so anything else that wants to know asks matchMedia for an
 * object of its own.
 */
const FINGER_ONLY = matchMedia('(hover: none) and (pointer: coarse)');

/** Whether the account asked at the legend for the keys to stand on the controls always. */
function keyCapsAlways() {
  return rememberedHere('key_caps') === 'always';
}

/** Puts the keys on the controls for good, or takes them away until Ctrl is held. */
function applyKeyCaps() {
  keyCaps.always = keyCapsAlways() && !FINGER_ONLY.matches;

  if (keyCaps.always) showKeyCaps();
  else hideKeyCaps();
}

function showKeyCaps() {
  keyCaps.shown = true;

  // Whatever changes on the screen may move what a cap stands on, or put a new
  // one up; the caps' own drawing is no such change.
  keyCaps.watching ??= new MutationObserver((records) => {
    if (!records.every((record) => $('#key-caps')?.contains(record.target))) placeKeyCapsSoon();
  });
  keyCaps.watching.observe(document.body, {
    subtree: true, childList: true, attributes: true, attributeFilter: ['class', 'hidden', 'disabled'],
  });

  drawKeyCaps();
}

function hideKeyCaps() {
  keyCaps.shown = false;
  keyCaps.watching?.disconnect();
  cancelAnimationFrame(keyCaps.frame);
  keyCaps.frame = 0;
  $('#key-caps')?.replaceChildren();
}

/** Takes away the caps a held Ctrl brought up, and one on its way; the ones shown always stay. */
function letGoOfKeyCaps() {
  clearTimeout(keyCaps.timer);
  keyCaps.timer = 0;

  if (!keyCaps.always) hideKeyCaps();
}

/** Draws the caps again at the next frame, once, however much moved before it. */
function placeKeyCapsSoon() {
  if (keyCaps.shown && !keyCaps.frame) keyCaps.frame = requestAnimationFrame(drawKeyCaps);
}

function drawKeyCaps() {
  keyCaps.frame = 0;

  const layer = $('#key-caps');
  if (!layer) return;

  const caps = keyCaps.shown ? keyCapsInSight() : [];
  const drawn = caps.map(([, key, withControl]) => el('span', {
    class: withControl ? 'key-cap with-control' : 'key-cap', text: key,
  }));

  layer.replaceChildren(...drawn);
  caps.forEach(([node], i) => placeKeyCap(drawn[i], node));
}

/** What each row of SHORTCUTS would act on now, with its key, where it can be seen. */
function keyCapsInSight() {
  if (!me.user || !$('#login-screen').hidden) return [];

  const singles = singleKeysOn() && shortcutsMayAct(document.activeElement);

  return SHORTCUTS.filter((shortcut) => shortcut.caps && (shortcut.chord || singles))
    .flatMap((shortcut) => shortcut.caps())
    .filter(([node]) => node && inSight(node));
}

/** Whether a control can be seen and pressed where it stands, rather than merely exists. */
function inSight(node) {
  if (!node.checkVisibility() || node.disabled) return false;

  const r = node.getBoundingClientRect();
  if (!r.width || !r.height) return false;

  const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);

  return Boolean(hit) && (hit === node || node.contains(hit));
}

/**
 * What Escape closes first, for its cap: the window on top, where Escape closes
 * it, or the tour. Each window whose Escape closes it says so with data-escape,
 * set where that Escape is listened for; a restart being waited out, or the
 * first run's setup, closes with nothing.
 */
function closedByEscape() {
  const over = topmostOverlay();
  if (over) return 'escape' in over.dataset ? over.firstElementChild : null;

  return tour.active ? $('#tour-bubble') : null;
}

/**
 * Puts a cap on its control's top right corner - a field's inside its far end,
 * where the corner would stand on the label above it - and never past the
 * window's edge.
 */
function placeKeyCap(cap, node) {
  const { offsetWidth: width, offsetHeight: height } = cap;
  const r = node.getBoundingClientRect();
  const field = node.matches('input, select, textarea, text-editor');
  const left = field ? r.right - width - 8 : r.right - width / 2 - 6;
  const top = field ? r.top + (r.height - height) / 2 : r.top - height / 2 + 2;

  cap.style.left = `${Math.round(Math.min(Math.max(left, 2), innerWidth - width - 2))}px`;
  cap.style.top = `${Math.round(Math.min(Math.max(top, 2), innerHeight - height - 2))}px`;
}

/**
 * Listens for Ctrl held alone, and for whatever moves what the caps stand on.
 * In the capture phase, so that a key or a press some control keeps to itself
 * takes the caps away as well.
 */
function wireKeyCaps() {
  const hold = APPLE_KEYBOARD ? 'Meta' : 'Control';

  document.addEventListener('keydown', (e) => {
    if (e.key !== hold || e.shiftKey || e.altKey) {
      letGoOfKeyCaps();
    } else if (!e.repeat && !keyCaps.shown && !keyCaps.timer) {
      keyCaps.timer = setTimeout(() => {
        keyCaps.timer = 0;
        showKeyCaps();
      }, 300);
    }
  }, true);

  // Let go before the caps came up, it was no hold.
  document.addEventListener('keyup', (e) => {
    if (e.key !== hold) return;

    clearTimeout(keyCaps.timer);
    keyCaps.timer = 0;
  }, true);

  document.addEventListener('pointerdown', letGoOfKeyCaps, true);
  window.addEventListener('blur', letGoOfKeyCaps);

  // Ctrl and the wheel is the browser's zoom, and no hold.
  document.addEventListener('wheel', () => {
    clearTimeout(keyCaps.timer);
    keyCaps.timer = 0;
  }, { capture: true, passive: true });

  for (const type of ['scroll', 'resize']) window.addEventListener(type, placeKeyCapsSoon, { capture: true, passive: true });
  for (const type of ['focusin', 'focusout', 'transitionend', 'animationend']) document.addEventListener(type, placeKeyCapsSoon, true);

  FINGER_ONLY.addEventListener('change', applyKeyCaps);
}

// --------------------------------------------------------------- bootstrap

// viewTheReaderMayHave answers with the screen asked for, or the welcome screen
// when that one takes a permission the reader has not got.
//
// Most ways in were already covered, and it is worth saying which rather than
// implying they were not. The address bar goes through goTo and the remembered
// screen through startingView, which only accept a view whose tab is visible; the tour
// drops steps whose permission the reader lacks; the rest are reached from
// inside a screen somebody already has.
//
// The release banner's button was the one that was not. It calls switchView
// directly, and it was still on screen for an account that had just signed in
// behind an administrator - so an ordinary user clicked it and got the
// administration screen. Both halves are fixed; this is the half that stops the
// next direct caller needing to remember.
//
// The data was never at risk: every request behind that screen is refused by the
// server on its own. What was at risk is the sentence this application is meant
// to be describable in - somebody who may not administer this installation
// should not be looking at the screen that administers it.
//
// The permission comes off the tab, so there is one declaration of who may have
// a screen rather than two that can disagree.
function viewTheReaderMayHave(name) {
  // While the initial password stands My account is the one screen there is:
  // every other is filled from what the server refuses until it is replaced.
  if (initialPasswordPending()) return 'settings';

  if (name === 'administration') return firstSettingsArea();

  const tab = $(`.tab[data-view="${name}"]`);
  const needs = tab?.dataset.perm;

  if (!needs || can(...needs.split(','))) return name;

  return 'welcome';
}

/**
 * The area of Settings the account's menu opens: the first, in the order the
 * areas stand, that the reader's role may open, and the greeting where it may
 * open none - which the menu does not offer then, its line asking for any of
 * the areas' rights.
 */
function firstSettingsArea() {
  const area = $$('#settings-areas .tab[data-view]').find((tab) => can(...tab.dataset.perm.split(',')));

  return area?.dataset.view ?? 'welcome';
}

/** Whether a screen is one of the areas of Settings. */
function isSettingsArea(name) {
  return $$('#settings-areas .tab[data-view]').some((tab) => tab.dataset.view === name);
}

/**
 * Shows a screen: a place, or a record on a screen of its own, which is then the
 * one named, `name` being the kind an address calls it and `record` what stands
 * behind that. One that is `filled` is read for this arrival by whoever shows it,
 * and `instead` is writeTheAddress's.
 */
function switchView(name, { filled = false, instead = false, screen = name, record = '' } = {}) {
  const home = placeAt(name);
  const place = viewTheReaderMayHave(home);
  const own = Boolean(record) && place === home;
  const view = own ? screen : place;
  const address = own ? `${name}/${record}` : addressOf(place);
  const from = addressShown;

  // Settings in the account's menu stands for every area of it, so it is the
  // place marked while any of them is shown, and their strip is over them.
  const inSettings = isSettingsArea(place);
  const strip = $('#settings-areas');
  if (strip) strip.hidden = !inSettings;

  const arriving = address !== from || Boolean($(`#view-${view}`)?.hidden);

  // Over the page, where the screen they were opened from going away would leave them.
  closeRowMenu();
  if (arriving) [...openWindows].forEach((withdraw) => withdraw());

  // The screens are one page shown in turn, so how far the page is scrolled and
  // what has the focus on it is how the one being left was.
  if (arriving && from) leftAt.set(from, { scrolled: window.scrollY, focused: document.activeElement });

  $$('.tab').forEach((tab) => tab.setAttribute('aria-current',
    String(tab.dataset.view === place || (inSettings && tab.dataset.view === 'administration'))));
  $$('.view').forEach((each) => { each.hidden = each.id !== `view-${view}`; });

  // Only on arrival: the screen already showing, asked for again, stays where
  // it is.
  if (arriving) bringTheReader(view, address, from);

  // The dock says the same, and More stands for every place in the navigation
  // the dock does not show, so a telephone always marks where it is - the
  // account's own places among them, since the account's round stands in More's
  // place there. On a wide screen they are behind the round on the bar, which
  // is marked instead.
  const docked = $$('#dock [data-view]');
  docked.forEach((item) => item.setAttribute('aria-current', String(item.dataset.view === place)));

  const ownPlace = inSettings || $$('#account-places .tab').some((tab) => tab.dataset.view === place);

  $('#nav-toggle')?.classList.toggle('current',
    !docked.some((item) => item.dataset.view === place && !item.hidden));
  $('#who')?.classList.toggle('current', ownPlace);

  writeTheAddress(address, { instead });
  followThePlace();
  rememberView(place);
  Object.keys(RECORD_SCREENS).filter((each) => RECORD_SCREENS[each].screen !== view).forEach(giveUpTheRecord);
  Object.keys(ASKED_PLACES).forEach((asked) => dropLoads($(`#view-${asked}`)));
  nameTheTab();

  // Filled on arrival rather than once, because who it greets and what it
  // offers them may have changed since it was last drawn.
  if (view === 'welcome') renderWelcome();

  // And the tickets, which other people change while nothing on this page moves.
  if (view === 'tickets' && arriving && !filled) readTicketList().catch((err) => toastFailure(err));

  // The assets as well, the customers and the articles of the knowledge base, which are written
  // and changed on screens of their own.
  if (view === 'assets' && arriving && !filled && can('assets:read')) readAssetList().catch((err) => toastFailure(err));
  if (view === 'customers' && arriving && !filled && can('customers:read')) readCustomers().catch((err) => toastFailure(err));
  if (view === 'faq' && arriving && !filled && can('faq:read')) readFAQList().catch((err) => toastFailure(err));

  // As everything the reader was told, which the bell holds the latest of alone.
  if (view === 'settings' && !filled) loadEverythingTold().catch((err) => toastFailure(err));

  // The service desk answers and closes a customer's tickets the same way.
  if (view === 'portal' && arriving && !filled) loadPortalTickets().catch((err) => toastFailure(err));

  // The log viewer polls, so it follows the screen it lives on rather than
  // running for as long as the tab is open.
  if (logViewerActive()) schedulePoll({ immediate: true });
  else stopLogPolling();

  // A password somebody was reading goes back behind its dots. Not only on the
  // account screen: these boxes are on the sign-in form, the account card and
  // three of the administration cards, and leaving any of them is the end of
  // looking at one.
  hideEveryRevealedPassword();

  // Two things on the account screen do not survive leaving it, and both are
  // credentials. The enrolment panel holds a shared secret and the QR code that
  // encodes it; the token panel holds a value that carries the whole of this
  // account's role. Neither has any business sitting on a screen somebody has
  // walked away from, and starting again is what each card's own button does.
  if (view !== 'settings') {
    if ($('#totp-setup') && !$('#totp-setup').hidden) renderTOTPState();

    forgetTheTokenValue();
  }
}

/** Where this person's last visit left off, or nothing where it was not recorded. */
function rememberedView() {
  return rememberedHere('view') ?? '';
}

/** Records the screen somebody is on, for the next time they sign in. */
function rememberView(name) {
  // Not while the initial password stands: the wizard forces My account open, and
  // recording that would make the forced screen look like a choice somebody made.
  if (!me.user || me.user.mustChangePassword) return;

  // The greeting is not somewhere somebody was working, it is the way back to the
  // start - recording it would make "carry on where you were" lead here.
  if (name === 'welcome') return;

  rememberHere('view', name);
}

/**
 * Opens the screen this session starts on, and only then calls the page loaded.
 *
 * refreshAll marks the page loaded once every screen has been filled from the
 * server, and for a refresh that is the truth. On the way in it is one step
 * early: the first view has still to be chosen, and choosing it switches the
 * view.
 *
 * That mark is what anything outside this page has to go on - a browser case, or
 * a person wondering whether a blank card is empty or unanswered - and it was
 * saying "ready" while the interface was still about to change screens. A tab
 * opened in that window was switched away from a moment later, with nothing to
 * show that anything had happened.
 *
 * So the mark is taken back and given again around the choice, which for an
 * address naming a ticket ends once that ticket has been read and is shown.
 */
async function openTheStartingView() {
  document.documentElement.dataset.loaded = 'no';

  await goTo(currentAddress(), { filled: true, instead: true });

  document.documentElement.dataset.loaded = 'yes';
}

/**
 * Whether this reader can actually be sent to that screen.
 *
 * A view name is never more than a string that was true once: the hash is
 * whatever was typed or bookmarked, and a remembered screen may belong to a tab
 * this account has since lost, or to one that stopped existing between releases -
 * this application has removed a view before now.
 *
 * Its own function because two callers ask it and only one used to. startingView
 * had this inline; onwardView, behind the greeting's Continue button, took the
 * remembered name unchecked. A screen that no longer exists then went through to
 * switchView, which hid every view and showed one that was not there: a blank
 * page, no tab marked current, and no way out but the title or a reload.
 *
 * The greeting is permitted by name because it has no tab of its own. It asks for
 * no right - it only ever says what this person already has.
 */
function viewIsOffered(name) {
  return name === 'welcome'
    || $$('.tab').some((tab) => !tab.hidden && tab.dataset.view === name);
}

/**
 * The view to open where no address names one: the one this person was last on, and
 * otherwise the greeting.
 *
 * Checked against the tabs rather than trusted, because a remembered name is nothing
 * more than a string that was true once: it may belong to a tab this account has since
 * lost, or to one that stopped existing between releases.
 *
 * The greeting has no tab of its own, so it is permitted by name: it asks for no
 * right, because it only ever says what this person already has. It is where a
 * first sign-in lands, and where anybody lands who has not been anywhere yet -
 * somebody who was working somewhere goes back to it instead, which is the point
 * of remembering.
 */
function startingView() {
  const last = rememberedView();

  return viewIsOffered(last) ? last : 'welcome';
}

/** The first place to go that the reader is offered, and My account where there is none. */
function firstVisibleView() {
  return $('#tabs .tab:not([hidden])')?.dataset.view ?? 'settings';
}

async function refreshAll() {
  // Says whether every screen has been filled from the server yet.
  //
  // Written for anything watching from outside - a browser case, a person
  // wondering why a card is blank - because there is no other way to tell a
  // screen that is empty from one that has not been answered yet. Every form
  // and every card in this application is in index.html, so all of them are on
  // screen from the first paint and hold nothing until their request lands.
  //
  // Cleared here rather than only set at the end, so a second pass says
  // "loading" again while it runs - and set by the newest pass alone. Every save
  // reloads the screens, so a second save made while the first one's reload is on
  // its way has two of them running, and the older one ending first said the page
  // was loaded with the rows the second save changed still to be drawn.
  const newest = beginLoad(document.documentElement);
  document.documentElement.dataset.loaded = 'no';

  await loadMe();

  // From here on, whether this account may still do what it could a moment ago
  // is checked on a timer as well as on every response. Started after /me
  // because that is what establishes the revision to compare against.
  startPermissionPolling();

  // And the connection the server writes down when the application itself is
  // about to change underneath this page. Only for somebody signed in: it is the
  // sign-in screen's business what happens after they get there.
  startAnnouncements();

  // Whether a newer version exists, for whoever may do something about it.
  startReleaseWatch();

  // On a first sign-in the zone and the language are the browser's, adopted
  // here; what the account says afterwards is read again.
  if (await adoptBrowserDefaults()) await loadMe();

  // Before every other loader, because the server blocks the rest of the API
  // while the initial password stands - and that is exactly when the wizard is
  // most needed. /setup deliberately stays reachable through that block.
  await loadSetup();

  await loadLanguages();

  // With the initial password still in place the server refuses everything
  // below, so asking would only produce a screenful of errors. What is left -
  // the banner, My account, the wizard - is exactly what is needed to get past
  // it, and My account is where that happens.
  if (me.user?.mustChangePassword) {
    fillSettingsForm();
    switchView('settings');

    // And on the tab the password is on, which is not the first: a screen of
    // working hours the server will refuse to save, with the one form that
    // gets past the block a tab away, is the wizard pointing at nothing.
    openTheTabOf($('#form-password'));

    // Loaded, as far as this account is going to get: the server refuses the
    // rest until the password is replaced, so there is nothing else coming.
    // Saying "still loading" here would be waiting for requests that are never
    // going to be made.
    if (newest()) document.documentElement.dataset.loaded = 'yes';

    return;
  }

  // On the bar over every screen, so not behind the screens' own loads.
  const counting = Promise.all([loadTicketCounters(), loadTold()]).catch((err) => toastFailure(err));

  // Roles first: the user table renders a role picker from them.
  await loadRoles();
  await loadSysConfig();
  await loadDynamicFields();
  await loadTicketSetup();
  await loadCommunication();
  await loadCustomers();
  await loadGeneralCatalog();
  await loadClassDefinitions();
  await loadAssets();
  await loadItsmChanges();
  await loadPortal();
  await loadFAQ();
  await loadTickets();
  await loadOverview();
  await loadReport();
  await loadUsers();
  await loadAutomation();
  await loadAdmin();
  await loadTokens();
  await loadAndroidCode();
  await loadPasskeys();
  await loadOpenIDLink();
  fillSettingsForm();

  // The teams, the classes and the categories of the knowledge base are read by now, without
  // one of which there is no ticket, no asset and no article to begin.
  offerWhatToBegin();
  await counting;

  if (newest()) document.documentElement.dataset.loaded = 'yes';
}

function wireForms() {
  $('#form-user').addEventListener('submit', (e) => {
    e.preventDefault();

    const form = e.target;
    const id = form.elements.id.value;

    // Correcting an existing account: its name, address and roles. A password is
    // not set for somebody else here, so it is neither read from a form that is
    // not showing it nor sent.
    if (id) {
      const correction = {
        name: form.elements.name.value.trim(),
        email: form.elements.email.value.trim(),
        ...rolesChosen(form),
        version: form.elements.version.value,
      };

      mutate(() => putOpened(form, `/users/${id}`, correction),
      fillIn(t('msg.userSavedFor', 'User {0} saved'), [correction.name]),
      async () => { resetUserForm(); await refreshAll(); });

      return;
    }

    const body = formData(form);
    delete body.roles;

    // The roles a new account is given by default are left to the server, which
    // knows which of them is the main one; any other choice is sent as chosen.
    const chosen = rolesChosen(form);
    const defaults = rolesGivenByDefault();
    const byDefault = chosen.roles?.length === defaults.length && defaults.every((name) => chosen.roles.includes(name));
    if (!byDefault) Object.assign(body, chosen);

    mutate(() => api('/users', { method: 'POST', body: JSON.stringify(body) }),
      t('msg.userCreated', 'User created'),
      async () => { resetUserForm(); await refreshAll(); });
  });

  $('#user-cancel').addEventListener('click', resetUserForm);

  $('#form-role').addEventListener('submit', (e) => {
    e.preventDefault();
    const form = e.target;
    const id = form.elements.id.value;
    const permissions = $$('input[name=permissions]:checked', form).map((i) => i.value);
    const body = {
      name: form.elements.name.value.trim(),
      description: form.elements.description.value.trim(),
      usageContext: form.elements.usageContext.value,
      allTeams: form.elements.allTeams.value,
      allClasses: form.elements.allClasses.value,
      classes: classesChosen(form),
      permissions,
    };

    const request = id
      ? () => putOpened(form, `/roles/${id}`, { ...body, version: form.elements.version.value })
      : () => api('/roles', { method: 'POST', body: JSON.stringify(body) });

    mutate(request, id ? t('msg.roleSaved', 'Role saved') : t('msg.roleCreated', 'Role created'),
      async () => { resetRoleForm(); await refreshAll(); });
  });

  $('#role-reset').addEventListener('click', resetRoleForm);
  $('#role-done').addEventListener('click', resetRoleForm);

  wireRecordActions();
  wireLanes();
  wireTickets();
  wireCustomers();
  wirePortal();
  wirePublishedFAQ();
  wireGeneralCatalog();
  wireClassDefinitions();
  wireAssets();
  wireItsmChanges();
  wireSysConfig();
  wireDynamicFields();
  wireCalendars();
  wireSla();
  wireUnlockTypes();
  wireAutomation();
  wireNotifications();
  wireTold();
  wireTemplates();
  wireWidgets();
  wireFAQCategories();
  faqList.wire();
  wireOpenFAQArticle();
  wireFAQForm();

  // Each list's card opens the form that adds to it.
  $('#user-new')?.addEventListener('click', () => startCreating($('#form-user'), resetUserForm, $('#user-cancel')));
  $('#role-new')?.addEventListener('click', () => startCreating($('#form-role'), resetRoleForm, $('#role-reset')));

  // The same thing, offered where a shipped role is being read: the window
  // stays, and holds a new role instead.
  $('#role-start-new')?.addEventListener('click', () => startCreating($('#form-role'), resetRoleForm, $('#role-reset')));

  // And every list the ticket system keeps, from the button on its card.
  for (const [kind, reset] of [
    ['faq-category', resetFAQCategoryForm],
    ['queue', resetQueueForm], ['state', () => resetCatalogForm('state')],
    ['priority', () => resetCatalogForm('priority')], ['type', () => resetCatalogForm('type')],
    ['calendar', resetCalendarForm], ['sla', resetSlaForm],
    ['notification', resetNotificationForm], ['template', resetTemplateForm], ['mailbox', resetMailboxForm],
    ['sysaddress', resetSystemAddressForm], ['dynfield', resetDynamicFieldForm],
    ['mailfilter', resetMailFilterForm], ['mailoauth', resetMailOAuthForm],
    ['catalog', resetGeneralCatalogForm],
    ['macro', resetMacroForm], ['plan', resetPlanForm], ['job', resetJobForm],
    ['widget', resetWidgetForm],
  ]) {
    $(`#${kind}-new`)?.addEventListener('click', () => startCreating($(`#form-${kind}`), reset, $(`#${kind}-cancel`)));
  }

  $('#form-queue').addEventListener('submit', (e) => {
    e.preventDefault();
    saveQueue(e.target);
  });

  $('#queue-cancel').addEventListener('click', resetQueueForm);
  $('#form-queue').elements.followUp.addEventListener('change', (e) => showFollowUpLock(e.target.form));

  for (const kind of Object.keys(CATALOGS)) {
    $(`#form-${kind}`).addEventListener('submit', (e) => {
      e.preventDefault();
      saveCatalogEntry(kind, e.target);
    });

    $(`#${kind}-cancel`).addEventListener('click', () => resetCatalogForm(kind));
  }

  $('#form-state').elements.type.addEventListener('change', (e) => showNextState(e.target.form));

  $('#notify-allow').addEventListener('click', async () => {
    if ('Notification' in window) await Notification.requestPermission();

    drawNotifyState();
  });

  $('#export-me').addEventListener('click', () => mutate(
    () => downloadFile(`${API}/me/export`, t('export.filename', 'everything-about-me'), 'zip'),
    t('wb.exported', 'Export saved'), null));

  $('#form-password').addEventListener('submit', (e) => {
    e.preventDefault();
    const body = formData(e.target);
    mutate(() => api('/me/password', { method: 'PUT', body: JSON.stringify(body) }),
      t('msg.passwordChanged',
        'Password changed. Your other devices have been signed out.'),
      async () => {
        e.target.reset();

        // Deliberately not signed out. The server ends this account's other
        // sessions and keeps this one, because this is the device that just
        // proved it knew the old password - so there is nothing to sign back
        // into, and dropping somebody at a sign-in screen achieves only a second
        // sign-in.
        //
        // Refreshed, though. Until the change the server refuses most of the API
        // and the interface knows it; the flag that says so lives on the account,
        // and this screen is still holding the copy it was given at sign-in. The
        // re-login used to do this refresh as a side effect.
        await refreshAll();
      });
  });

  $('#tabs').addEventListener('click', (e) => {
    const tab = e.target.closest('.tab');
    if (tab) switchView(tab.dataset.view);
  });

  $('#settings-areas')?.addEventListener('click', (e) => {
    const tab = e.target.closest('.tab');
    if (tab) switchView(tab.dataset.view);
  });

  // The account's own places, behind its round mark: going there is what the
  // menu was opened for, so it closes.
  $('#account-places')?.addEventListener('click', (e) => {
    const tab = e.target.closest('.tab');
    if (!tab) return;

    switchView(tab.dataset.view);
    showAccountMenu(false);
  });

  wireTheAddress();
}

async function init() {
  // The sign-in form is wired first and on its own: if anything below fails,
  // the user must still be able to sign in rather than face a form whose
  // submit handler was never attached, which would silently reload the page.
  $('#form-login').addEventListener('submit', submitLogin);
  wireKerberosSignIn();

  // The screen's ground, before anything is asked of the server, so the backdrop
  // is there while the session is being checked rather than arriving after it.
  wireBackdrops();

  // Before anything can fail for want of a connection, so a page that cannot
  // reach the installation says so rather than only failing.
  keepTheShell();
  wireOffline();

  // Before anything is asked, because every request says whether somebody is there.
  wireWhoeverIsThere();

  // With them, because a failed start says so in a notice.
  followPointerOverNotices();

  // Here rather than with the rest of the wiring below, so the sign-in form has
  // its reveal before anything that could fail has been tried. It also registers
  // a submit handler per field, which runs beside a form's own rather than
  // instead of it - two listeners on one event, in the order they were added.
  wirePasswordReveal();

  // Beside the password fields, and for the same reason: a field added later is
  // covered without anybody remembering to come back here.
  enhanceDateFields();
  wireTextEditors();
  wireIconFields();

  // Before anything is shown or loaded: the cards of the two long screens into
  // their tabs, so every loader below fills a card where it will stay.
  arrangeScreenTabs();

  // The same again for what the browser says when it refuses a field: bound to
  // the document, so a form drawn later is covered too.
  wireValidityMessages();

  // Every form, and before anything is loaded, so a reader who starts typing
  // into a card the moment it appears is already protected from the loaders
  // filling the cards after it. Forms nothing refills are unaffected by it.
  $$('form').forEach(watchForEditing);

  // The appearance this device keeps, which holds until an account's is put on
  // the screen.
  wireTheme();
  wireAppearanceCard();
  wireShortcuts();
  wireShortcutsCard();
  wireRowMenus();
  keepTabInTheWindowOnTop();
  wireKeyCaps();

  // Coming back to a tab is the moment somebody would find out anyway, so it is
  // the moment to ask - and it covers however long the tab was hidden in one go,
  // which is why the interval is allowed to skip while it is.
  //
  // The same pair of questions the beat asks, through the same function, so this
  // one cannot go back to asking half of them.
  document.addEventListener('visibilitychange', askWhetherTheScreenIsStillTrue);

  // The browser's language's dictionary, on its way while the branding is.
  loadDictionary(activeLanguage());
  offerBrandingLanguages();

  // Branding is public, so the sign-in screen already carries the instance's
  // own title and logo. A failure here must not block signing in.
  try {
    await loadBranding();
  } catch {
    // Falls back to the brand alone, which the header carries in its markup and
    // the sign-in heading has to be told.
    drawWelcome(BRAND);
  }

  // Applied before the first render so the sign-in screen already speaks the
  // browser language; a signed-in user overrides it in loadMe.
  await applyLanguage(activeLanguage());

  // Before the sign-in screen is shown, so its passkey button appears with it
  // rather than popping in afterwards. The ticket's button likewise, and the
  // answer decides whether a ticket is tried at all below.
  await loadPasskeySupport();
  await loadKerberosSupport();
  await loadOpenIDOffer();
  await loadMaintenance();

  try {
    wireForms();
    wireTOTP();
    wireHolidays();
    wireAdmin();
    wireTokens();
    wireDirectorySync();
    wireTimezones();
    wireOutOfOffice();
    wireOperational();
    wireTelemetry();
    wireRestart();
    wireUpdate();
    wireUpdateCheck();
    wireBackups();
    wireCropChooser();
    wirePictureCard();

    // The one control on the rights notice, and the whole of what there is to do
    // about it.
    $('#rights-reload')?.addEventListener('click', () => window.location.reload());

    $('#branding-language')?.addEventListener('change', (e) => {
      showBrandingLanguage(e.target.value);
    });
    wireNavigationMenu();
    wirePlaceNames();
    wireDock();
    wireDockFading();
    wireTheWayUp();
    wireAccountMenu();
    wireAccountPlacing();
    wireBannerSentences();
    wireBarFitting();
    wireQuickBar();
    trackHeight($('.topbar'), '--topbar-height');
    trackHeight($('#site-footer'), '--footer-height');
    for (const head of $$('.record-head')) trackHeight(head, '--record-head-height');
    trackHeight($('#ticket-aside'), '--record-aside-height');
    placeFooter();
    wireInstall();
    wireFileButtons();
    wireSheetCards();
    wireSetup();
    wireTour();
    wireWelcome();
    wirePasskeys();
    wireOpenID();
    wireKeptSecrets();
    wireLogViewer();
    wireMaintenance();
    wireAccessForm();
    wireUserAwayForm();
    wirePush();
    $('#logout').addEventListener('click', doLogout);
  } catch (err) {
    toastFailure(err, t('msg.initFailed', 'Initialisation failed'));
  }

  // Before the first load, which then finds the session the round opened.
  const returned = await finishTheProviderRound();
  const mailSignIn = await finishTheMailSignIn();

  try {
    await refreshAll();

    // After the loaders and before anything can look: from here until
    // openTheStartingView takes the mark back nothing is awaited, so nothing
    // observes a page calling itself loaded while what somebody typed into it is
    // still missing.
    restoreDrafts();

    hideLogin();
    await openTheStartingView();

    // After the first view is up, so the tour highlights something that is
    // actually on screen.
    await greetAfterSignIn();

    // And whatever the document before this one was told to say. An update
    // finishes by throwing the page away, so the answer to the button somebody
    // pressed arrives here rather than there.
    saySoAfterTheReload();

    // And what a round through the provider came to, if this page is its way back.
    sayWhatTheProviderRoundCameTo(returned);
    sayWhatTheMailSignInCameTo(mailSignIn);
  } catch (err) {
    await afterAFailedFirstLoad(err);

    // A round that signed nobody in says why on the form it leaves the person at,
    // rather than having a ticket tried over it.
    if (returned?.problem && !$('#login-screen').hidden) {
      showLogin(returned.problem);

      return;
    }

    // Then the ticket, where the installation offers one and this tab has not
    // been told otherwise - after the form is up, so a browser without a ticket
    // is simply left looking at it. Only where the failure put the form up: a
    // load that failed behind a session that was accepted keeps its screen.
    if (!$('#login-screen').hidden && kerberosOffered && !handedToASession
      && mayTryKerberosUnasked()) {
      await signInWithKerberos({ quietly: true });
    }
  }
}

/**
 * What a first load that failed leaves on screen.
 *
 * A session /me accepted is not undone by a loader that failed after it - a
 * query the database refused, a connection that dropped part-way. Showing the
 * sign-in form here put it over a session that was fine, said nothing about
 * what had failed, and made signing in again open a second one. The reader
 * keeps the screen they are signed into and is told what did not load, as a
 * reload that fails after a save is.
 *
 * Not on a 401, which is the session itself refused: a first load that failed
 * for want of one can land after somebody signed in underneath it, and that
 * belongs to showLogin, which already answers exactly that.
 */
async function afterAFailedFirstLoad(err) {
  showSignInOffline(Boolean(err?.unreachable) || !navigator.onLine);

  if (me.user && err?.status !== 401) {
    restoreDrafts();
    hideLogin();
    await openTheStartingView();
    toastFailure(err, t('msg.loadFailed', 'Could not load everything'));

    return;
  }

  // No usable session: the sign-in screen is the whole interface until there is
  // one. Unless somebody signed in while this was running, which showLogin
  // decides - it is the same question wherever it is asked from.
  showLogin();

  // And said, where what failed was not the session refused. The server answers
  // a session it could not check - a database that did not answer - as a
  // failure, keeping its cookie for when the database is back, and the form on
  // its own reads as the session having ended.
  if (err?.status !== 401 && !$('#login-screen').hidden) {
    toastFailure(err, t('msg.loadFailed', 'Could not load everything'));
  }
}

document.addEventListener('DOMContentLoaded', init);
