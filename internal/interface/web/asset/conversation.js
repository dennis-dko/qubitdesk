'use strict';

/*
 * What was written in a ticket, as it is read: every article a card that folds to its
 * heading, and over the cards a bar that narrows them and turns their order. A
 * conversation is a section holding a .conversation-bar, a .conversation and the words
 * that stand there where nothing does; what its bar can ask is the markup's to say.
 */

/** What an article's card is found by, for as long as there is the card. */
const saidInCard = new WeakMap();

/** The drawing for the way an article came. */
const CHANNEL_SIGNS = { note: 'document', phone: 'phone', web: 'globe', email: 'letter' };

/** Where this browser keeps which way round an account reads, as it keeps a table's page size. */
function readingOrderKey() {
  return `qubitdesk_conversation_${me.user?.id ?? 0}`;
}

/** Whether what was written is read the newest first, which this browser remembers of the account. */
function readsNewestFirst() {
  try {
    return localStorage.getItem(readingOrderKey()) === 'newest';
  } catch {
    return false;
  }
}

/** The files that came with an article, by their names. */
function filesOf(article) {
  return [...(article.attachments ?? [])]
    .sort((a, b) => a.filename.localeCompare(b.filename, activeLocale(), { numeric: true, sensitivity: 'base' }));
}

/**
 * One article as a card. Its heading says what it is about, how and when it came and
 * whom it is by, and folds away what it says and the files that came with it, each of
 * which `download` fetches. The sign beside it is the customer's or the service desk's,
 * and says nothing the heading does not.
 */
function articleCard(article, { by, own, download }) {
  const customer = article.sender === 'customer';
  const files = filesOf(article);

  const card = el('li', { 'data-article': String(article.id), 'data-side': customer ? 'customer' : 'desk' },
    el('details', { open: true },
      el('summary', {},
        el('span', { class: 'article-side' }, spriteIcon(customer ? 'sign-person' : 'sign-headset', 'sign')),
        el('strong', { text: article.subject || channelName(article.channel) }),
        el('span', { class: 'article-came', title: channelName(article.channel) },
          spriteIcon(`sign-${CHANNEL_SIGNS[article.channel]}`, 'sign'),
          el('span', { class: 'visually-hidden', text: channelName(article.channel) }),
          el('time', { datetime: article.createdAt, text: fmtMoment(article.createdAt) })),
        el('span', { class: 'article-by', text: by })),
      showText(el('div', { class: 'ticket-article-body' }), article.body, article.bodyHtml),
      files.length ? el('ul', { class: 'file-marks' }, ...files.map((file) => el('li', {}, el('button', {
        type: 'button', class: 'link', onclick: () => download(file).catch((err) => toastFailure(err)),
      }, file.filename, ' ', el('small', { text: fmtFileSize(file.size) }))))) : null));

  saidInCard.set(card, {
    words: folded([article.subject, by, article.body, ...files.map((file) => file.filename)].join('\n')),
    day: dayAndTimeIn(article.createdAt, readerZone()).day,
    own,
  });

  return card;
}

/**
 * Draws the articles of a ticket, which come the oldest first, in the order the reader
 * keeps to and as far as the bar asks for them. `said` answers of each what articleCard
 * is told beside it. A card folded away stays so when its ticket is read again.
 */
function drawConversation(section, articles, said) {
  const list = $('.conversation', section);
  const away = $$('li:has(> details:not([open]))', list).map((card) => card.dataset.article);
  const cards = articles.map((article) => articleCard(article, said(article)));

  for (const card of cards) if (away.includes(card.dataset.article)) $('details', card).open = false;

  list.replaceChildren(...readsNewestFirst() ? cards.reverse() : cards);
  sayTheOrder(section, readsNewestFirst());
  narrowConversation(section);
}

/** Empties a conversation and what was asked of it: for another ticket, and for whoever signs in next. */
function forgetConversation(section) {
  $('.conversation', section).replaceChildren();
  $('.conversation-bar', section).reset();
  narrowConversation(section);
}

/** Whether every word is found in a text, wherever it stands, an asterisk standing for anything between two parts of one, as the ticket search reads them. */
function holdsTheWords(text, words) {
  return words.every((word) => {
    let from = 0;

    return word.split('*').every((part) => {
      const at = text.indexOf(part, from);
      from = at + part.length;

      return at >= 0;
    });
  });
}

/** Leaves of a conversation what its bar asks for, and says beside the heading how much of it that is. */
function narrowConversation(section) {
  const cards = [...$('.conversation', section).children];
  const { text, from, to, own } = $('.conversation-bar', section).elements;
  const words = folded(text.value).split(/\s+/);
  let left = 0;

  for (const card of cards) {
    const said = saidInCard.get(card);

    card.hidden = !(holdsTheWords(said.words, words) && (!own.checked || said.own)
      && (!from.value || said.day >= from.value) && (!to.value || said.day <= to.value));
    if (!card.hidden) left += 1;
  }

  $('.conversation-count', section).textContent = left === cards.length ? `(${fmtCount(left)})`
    : `(${fillIn(t('conversation.leftOf', '{0} of {1}'), [fmtCount(left), fmtCount(cards.length)])})`;

  const nothing = $('.conversation-nothing', section);
  nothing.hidden = left > 0;
  nothing.textContent = cards.length ? t('portal.noneFound', 'Nothing was found.')
    : t('ticket.noArticle', 'This ticket has no articles.');
}

/** Says on the button that turns a conversation which way round it stands. */
function sayTheOrder(section, newestFirst) {
  const order = $('[data-order]', section);
  const words = newestFirst ? t('conversation.newestFirst', 'Created, the newest first')
    : t('conversation.oldestFirst', 'Created, the oldest first');

  order.dataset.order = newestFirst ? 'newest' : 'oldest';
  order.title = words;
  order.setAttribute('aria-label', words);
}

/** Turns a conversation the other way round, and keeps that for the account. */
function turnConversation(section) {
  const list = $('.conversation', section);
  const newestFirst = $('[data-order]', section).dataset.order === 'oldest';

  list.append(...[...list.children].reverse());
  sayTheOrder(section, newestFirst);

  try {
    localStorage.setItem(readingOrderKey(), newestFirst ? 'newest' : 'oldest');
  } catch {
    // Storage that refuses costs the next ticket the order.
  }
}

/** Wires the bar over a conversation. It narrows as it is filled in and sends nothing. */
function wireConversation(section) {
  const bar = $('.conversation-bar', section);

  bar.addEventListener('input', () => narrowConversation(section));
  $('[data-order]', bar).addEventListener('click', () => turnConversation(section));
}
