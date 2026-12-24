'use strict';

/*
 * What stands beside a ticket while it is worked on, a card for each: whom it is for and
 * how they are reached, what assets are theirs, what else is open for them, and what the
 * knowledge base says about it.
 */

/**
 * A window with no room for the cards beside a ticket; see placeTheAside, which alone reads
 * it: in Chromium a read between a change and its event takes the event away.
 */
const ASIDE_STACKED = window.matchMedia('(max-width: 1200px)');

/** How many lines a card shows until the rest is asked for. */
const LINES_BESIDE = 10;

/** How many of the contact's other tickets a card lists, and how many assets. */
const MOST_BESIDE = { tickets: 50, assets: 100 };

/** What each card reads, answering what it draws: its lines or other elements, and how many it found. */
const CARDS_BESIDE = {
  '#ticket-contact': readWhomItIsFor,
  '#ticket-assets': readTheirAssets,
  '#ticket-others': readTheirTickets,
  '#ticket-suggestions': readSuggestedArticles,
};

/** Per account, so two people sharing a browser keep their own. */
function asideKey() {
  return `qubitdesk_ticket_aside_${me.user?.id ?? 0}`;
}

/** Whether the account has put the column away in this browser. */
function asideIsAway() {
  try {
    return localStorage.getItem(asideKey()) === 'away';
  } catch {
    return false;
  }
}

/**
 * Offers the cards beside a ticket that it has something for and its reader the right to.
 * Which they are is known before anything is read, so the ticket is laid out once: with no
 * card left the column is gone, and with it the way to put it away. Put away it is only
 * where it is a column.
 */
function offerTheAside(ticket) {
  const aside = $('#ticket-aside');
  const turn = $('#ticket-aside-turn');
  const forSomebody = Boolean(ticket.contactId || ticket.organisationId);
  const stacked = Boolean(aside.closest('.record-main'));
  const away = !stacked && asideIsAway();

  $('#ticket-contact').hidden = !forSomebody || !can('customers:read');
  $('#ticket-assets').hidden = !forSomebody || !can('assets:read');
  $('#ticket-others').hidden = !ticket.contactId;
  $('#ticket-suggestions').hidden = !can('faq:read');

  const nothing = Object.keys(CARDS_BESIDE).every((card) => $(card).hidden);

  aside.hidden = nothing || away;
  turn.hidden = nothing || stacked;
  turn.textContent = away ? t('ticket.showAside', 'Show column') : t('ticket.hideAside', 'Hide column');
  turn.setAttribute('aria-expanded', String(!away));
}

/** Draws what stands beside a ticket, each card once what it says is in. */
async function drawTicketAside(ticket, articles) {
  offerTheAside(ticket);
  if ($('#ticket-aside').hidden) return;

  const newest = beginLoad($('#ticket-aside'));
  // Read once for the two cards that say something of them.
  const theirTickets = ticket.contactId ? ticketsOpenFor('contact', ticket.contactId, MOST_BESIDE.tickets + 1) : null;

  await Promise.all(Object.entries(CARDS_BESIDE).filter(([card]) => !$(card).hidden).map(async ([selector, read]) => {
    const card = $(selector);
    const { found, held, lines } = await read(ticket, theirTickets, articles);
    if (!newest()) return;

    const backInTheCard = keepFocusIn(card);

    if (found !== undefined) $('.beside-count', card).textContent = found ? `(${fmtCount(found)})` : '';
    $('.beside-held', card).replaceChildren(...(held ?? linesBeside(card, lines, found)));
    backInTheCard();
  }));
}

/** The unfinished tickets for a contact or an organisation, the one changed last first. */
function ticketsOpenFor(whom, id, limit) {
  return api(`/tickets?${whom}=${id}&${TO_DO}&limit=${limit}`);
}

/**
 * The lines of a card, the first ten of them until the rest is asked for, which then stays
 * for as long as the card is about the same ticket. Whoever asked goes on at the first line
 * that brought. How many there are is said once more where not even the rest is all.
 */
function linesBeside(card, lines, found) {
  if (!lines.length) return [el('p', { class: 'muted', text: t('faq.empty', 'Nothing found.') })];

  const list = el('ul', { class: 'beside-list' }, ...lines.slice(0, LINES_BESIDE));
  const rest = lines.slice(LINES_BESIDE);
  const listed = [1, lines.length, found].map(fmtCount);
  const all = found > lines.length ? el('p', { class: 'muted', text: fillIn(t('pager.range', '{0}–{1} of {2}'), listed) }) : '';

  const more = el('button', {
    type: 'button',
    class: 'link',
    'data-rest': '',
    text: fillIn(t('ticket.showMore', 'Show {0} more'), [fmtCount(rest.length)]),
    onclick: () => {
      card.dataset.whole = '';
      list.append(...rest);
      more.replaceWith(all);
      $('a, button', rest[0]).focus();
    },
  });

  if (rest.length && !('whole' in card.dataset)) return [list, more];

  list.append(...rest);

  return [list, all];
}

/**
 * Whom a ticket is for: who that is, how they are reached, and the way to what is open for
 * them and for their organisation.
 */
async function readWhomItIsFor({ contactId, organisationId, organisationName }, theirTickets) {
  const [contact, ofTheContact, ofTheOrganisation] = await Promise.all([
    contactId ? api(`/contacts/${contactId}`) : null,
    theirTickets,
    organisationId ? ticketsOpenFor('organisation', organisationId, 1) : null,
  ]);

  const name = contact?.name ?? organisationName;
  const { street, postalCode, city, country } = contact ?? {};
  const address = [street, [postalCode, city].filter(Boolean).join(' '), country].filter(Boolean).join(', ');
  const ways = [
    ['phone', t('field.phone', 'Phone'), dialLink(contact?.phone)],
    ['mobile', t('field.mobile', 'Mobile'), dialLink(contact?.mobile)],
    ['letter', t('field.email', 'Email'), contact?.email],
    ['pin', t('contact.address', 'Address'), address && el('a', {
      class: 'link', href: `https://www.openstreetmap.org/search?query=${encodeURIComponent(address)}`,
      title: t('contact.onAMap', 'Show on a map'), text: address, target: '_blank', rel: 'noopener noreferrer',
    })],
  ].filter(([, , way]) => way)
    .map(([drawing, word, way]) => el('li', {}, signInWords({ name: drawing }, word), el('span', {}, way)));

  const openTickets = (whom, id, page, words) => (page ? el('li', {}, el('a', {
    class: 'link', href: `#tickets?${whom}=${id}&${TO_DO}`, text: fillIn(words, [fmtCount(page.totalCount)]),
  })) : null);

  return {
    held: [
      el('div', { class: 'contact-who' },
        el('span', { class: 'contact-round', 'aria-hidden': 'true', text: initialsOf(name) }),
        el('div', {}, el('strong', { text: name }),
          contact && organisationName ? el('span', { class: 'under', text: organisationName }) : null)),
      ways.length ? el('ul', { class: 'beside-list' }, ...ways) : '',
      el('ul', { class: 'beside-list' },
        openTickets('contact', contactId, ofTheContact, t('contact.openTickets', 'Open tickets of the contact ({0})')),
        openTickets('organisation', organisationId, ofTheOrganisation,
          t('organisation.openTickets', 'Open tickets of the organisation ({0})'))),
    ],
  };
}

/**
 * A telephone number as the way to dial it, or as it is where there is nothing to dial. A
 * zero in brackets behind a country's code is dialled only without the code, and what
 * follows a word - an extension, whose number it is - is not part of the number.
 */
function dialLink(written) {
  if (!written) return null;

  const [number] = written.split(/\p{L}/u);
  const dialled = (/^\s*(\+|00)/.test(number) ? number.replace('(0)', '') : number).replace(/[^\d+*#]/g, '');

  return dialled ? el('a', { class: 'link', href: `tel:${dialled}`, text: written }) : written;
}

/** The assets of a ticket's contact and of its organisation, each with its number and what kind of thing it is. */
async function readTheirAssets({ contactId, organisationId }) {
  const query = new URLSearchParams({ limit: String(MOST_BESIDE.assets) });

  if (contactId) query.set('contact', contactId);
  if (organisationId) query.set('organisation', organisationId);

  const page = await api(`/cmdb/items?${query}`);

  return {
    found: page?.totalCount ?? 0,
    lines: (page?.items ?? []).map((item) => {
      const link = linkToRecord({ object: 'configitem', objectId: item.id, name: item.name });
      link.dataset.item = String(item.id);

      return el('li', {}, el('span', {}, link, el('span', { class: 'muted under', text: item.number })),
        el('span', { class: 'muted', text: catalogEntryTitle(assetLists.classes, item.classId) }));
    }),
  };
}

/** What else is open for a ticket's contact: every ticket of theirs somebody still has something to do about, but this one. */
async function readTheirTickets(ticket, theirTickets) {
  const stateOf = ({ stateId }) => cache.states.find((state) => state.id === stateId);
  const page = await theirTickets;
  const itself = FINISHED_STATES.includes(stateOf(ticket)?.type) ? 0 : 1;

  return {
    found: (page?.totalCount ?? itself) - itself,
    lines: (page?.items ?? []).filter(({ id }) => id !== ticket.id).slice(0, MOST_BESIDE.tickets).map((other) => {
      const type = cache.types.find(({ id }) => id === other.typeId);
      const state = stateOf(other);

      return el('li', {}, type?.icon ? signInWords(type.icon, ticketTypeName(type.name)) : null,
        ticketLink(other.id, other.title), state ? statusBadge(state) : null);
    }),
  };
}

/**
 * The articles of the knowledge base about what a ticket's title and its first article's
 * subject say. Pressed, one is read over the ticket, and beside it stands the way to put
 * what it says into the article being written, for whoever may write one.
 */
async function readSuggestedArticles(ticket, _, [first]) {
  const about = [ticket.title, first?.subject].filter(Boolean).join(' ');
  const page = await api(`/faq/suggestions?${new URLSearchParams({ about })}`);
  const works = canWorkOn(ticket);

  return {
    found: page?.totalCount ?? 0,
    lines: (page?.items ?? []).map(({ id, title }) => el('li', {},
      el('button', {
        type: 'button', class: 'link', 'data-article': String(id), text: title,
        onclick: () => readOverTheTicket(id).catch((err) => toastFailure(err)),
      }),
      works ? el('button', {
        type: 'button', class: 'link', 'data-insert': String(id), title: t('faq.insert', 'Insert into the article'),
        'aria-label': fillIn(t('faq.insertNamed', 'Insert “{0}” into the article'), [title]),
        onclick: (e) => turnOffWhile(e.currentTarget, async () => {
          const article = await api(`/faq/articles/${id}`);

          // Not into the next ticket's, once the reader has gone on to that.
          if (openTicketShown?.id === ticket.id) insertIntoTheAnswer(article);
        }).catch((err) => toastFailure(err)),
      }, spriteIcon('icon-insert')) : null)),
  };
}

/**
 * Reads an article of the knowledge base in a window over the ticket, unless its reader has
 * gone on from there by the time it is in.
 */
async function readOverTheTicket(id) {
  const ticket = openTicketShown;

  await openFAQArticle(id);
  if (faqArticleShown?.id !== id) return;

  if (openTicketShown?.id !== ticket.id || $('#view-ticket').hidden) {
    closeFAQArticle();

    return;
  }

  $('#faq-article-insert').hidden = !canWorkOn(ticket);
  openFormPopup($('#faq-article'), closeFAQArticle);
  $('#faq-article-title').focus();
}

/** Puts what an article of the knowledge base says into the one being written, where the cursor is or was left. */
function insertIntoTheAnswer({ body, bodyHtml }) {
  const form = $('#form-article');

  form.scrollIntoView();
  form.elements.body.putIn(textFrom(body, bodyHtml));
}

/**
 * Empties the cards beside a ticket, with whatever is still being read for them: for another
 * ticket, and for whoever signs in next.
 */
function forgetTicketAside() {
  dropLoads($('#ticket-aside'));

  for (const card of $$('#ticket-aside > details')) {
    delete card.dataset.whole;
    $('.beside-held', card).replaceChildren();
    for (const count of $$('.beside-count', card)) count.textContent = '';
  }

  if (formPopups.has($('#faq-article'))) closeFAQArticle();
}

/**
 * Puts the cards beside the ticket, open and beginning at its head, or where the window has
 * no room for that folded between what the ticket is and what was written in it, where they
 * are found and push nothing out of sight.
 */
function placeTheAside() {
  const aside = $('#ticket-aside');
  const stacked = ASIDE_STACKED.matches;

  if (stacked) $('#ticket-conversation').before(aside);
  else $('#view-ticket .record-lanes').append(aside);

  for (const card of $$(':scope > details', aside)) card.open = !stacked;

  if (openTicketShown) drawTicketAside(openTicketShown, articlesShown).catch((err) => toastFailure(err));
}

/** Wires the column's place, the way to put it away and bring it back, and the way to insert an article read over the ticket. */
function wireTicketAside() {
  $('#ticket-aside-turn').addEventListener('click', () => {
    try {
      if (asideIsAway()) localStorage.removeItem(asideKey());
      else localStorage.setItem(asideKey(), 'away');
    } catch {
      // A browser that keeps nothing keeps the column in sight.
    }

    drawTicketAside(openTicketShown, articlesShown).catch((err) => toastFailure(err));
  });

  $('#faq-article-insert').addEventListener('click', () => {
    const article = faqArticleShown;

    closeFAQArticle();
    insertIntoTheAnswer(article);
  });

  placeTheAside();
  ASIDE_STACKED.addEventListener('change', placeTheAside);
}
