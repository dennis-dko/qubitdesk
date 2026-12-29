'use strict';

/*
 * What was written in a ticket, as it is read: every article a card that folds to its
 * heading, and over the cards a bar that narrows them, folds them and turns their order.
 * A conversation is a section holding a .conversation-bar, a .conversation and the words
 * that stand there where nothing does; what its bar can ask is the markup's to say, and
 * so is whether its cards begin folded.
 */

/** What an article's card is found by, for as long as there is the card. */
const saidInCard = new WeakMap();

/** The drawing for the way an article came. */
const CHANNEL_SIGNS = { note: 'document', phone: 'phone', web: 'globe', email: 'letter' };

/** The sides an article can come from, as a bar asks for them: both of them ticked are every article, not one from both. */
const SIDES = ['outside', 'inside'];

/** Whether what was written is read the newest first, which this browser remembers of the account. */
function readsNewestFirst() {
  return rememberedHere('conversation') === 'newest';
}

/** A sign in an article's heading: a drawing, with a figure beside it where one is told, and what the two stand for over them and in the ears. */
function articleSign(icon, words, figure = '') {
  return el('span', { title: words },
    iconOf(icon),
    figure ? el('span', { 'aria-hidden': 'true', text: figure }) : null,
    el('span', { class: 'visually-hidden', text: words }));
}

/** The sign for the way an article came. */
function channelSign(article) {
  return articleSign({ name: CHANNEL_SIGNS[article.channel] }, channelName(article.channel));
}

/**
 * Shows what an article says, with its pictures where they stand in it. A press on one
 * opens it over the page, among the others of the text; on one that is a link it leads
 * where the link does.
 */
function showArticleText(node, article, shelf) {
  const pictures = picturesIn(article, shelf);
  const shown = $$('img', showText(node, article.body, article.bodyHtml, pictures));
  const files = [...new Set(shown.map((picture) => pictures.get(picture.dataset.cid).file))];

  for (const picture of shown.filter((one) => !one.closest('a'))) {
    const enlarge = () => showPictures(shelf, files, pictures.get(picture.dataset.cid).file, picture);

    picture.tabIndex = 0;
    picture.setAttribute('role', 'button');
    picture.title = t('file.enlarge', 'Enlarge');
    picture.addEventListener('click', enlarge);
    picture.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter' && e.key !== ' ') return;

      e.preventDefault();
      enlarge();
    });
  }

  return node;
}

/**
 * One article as a card. Its heading says what it is about, how and when it came and
 * whom it is by, and folds away what it says and the files that came with it, which lie
 * on `shelf` and are saved all at once as well where there are several. The sign beside
 * it is the customer's or the service desk's, and says nothing the heading does not.
 *
 * What a screen tells of it besides: its `number` in the ticket, the `signs` of its
 * heading, what was `noted` with it, the `facts` over its text, what lays its files out
 * the other way (`layout`), the buttons for what else it `does`, and the ticks of the bar
 * it answers to (`is`). An `is` of "unread" marks it.
 */
function articleCard(article, { by, is, tinted, number, signs, noted, facts, shelf, layout, does = [] }) {
  const customer = article.sender === 'customer';
  const files = filesOf(article);
  const named = [number ? `[#${number}]` : '', article.subject || channelName(article.channel)].filter(Boolean).join(' ');
  const buttons = files.length > 1 ? [el('button', {
    type: 'button', class: 'link', text: t('ticket.allFiles', 'Download all attachments'),
    onclick: (e) => turnOffWhile(e.currentTarget, () => saveFiles(shelf, files)),
  }), ...does] : does;

  const card = el('li', {
    'data-article': String(article.id), 'data-tinted': tinted ? '' : null, 'data-unread': is.includes('unread') ? '' : null,
  },
  el('details', {},
    el('summary', {},
      el('span', { class: 'article-side' }, spriteIcon(customer ? 'sign-person' : 'sign-headset', 'sign')),
      el('strong', { text: named }),
      el('span', { class: 'article-came' }, ...signs, el('time', { datetime: article.createdAt, text: fmtMoment(article.createdAt) })),
      el('span', { class: 'article-by' }, el('span', { text: by }), noted ? el('span', { text: noted }) : null)),
    facts,
    showArticleText(el('div', { class: 'ticket-article-body' }), article, shelf),
    files.length ? el('div', { class: 'files' },
      el('ul', { class: 'file-marks' }, ...files.map((file) => el('li', {}, fileMark(shelf, file, files)))), layout) : null,
    buttons.length ? el('div', { class: 'row' }, ...buttons) : null));

  saidInCard.set(card, {
    words: folded([named, by, facts?.textContent, article.body, ...files.map((file) => file.filename)].join('\n')),
    day: dayAndTimeIn(article.createdAt, readerZone()).day,
    is: new Set(is),
  });

  return card;
}

/**
 * Draws the articles of a ticket, which come the oldest first, in the order the reader
 * keeps to and as far as the bar asks for them. `said` answers of each, and of its place
 * among them, what articleCard is told beside it.
 *
 * A card stands as it stood when its ticket is read again. One that was not there before
 * is out - or, where the cards begin folded, only the one on top at first, and later one
 * the reader has just written.
 */
function drawConversation(section, articles, said) {
  const list = $('.conversation', section);
  const stood = new Map([...list.children].map((card) => [card.dataset.article, $('details', card).open]));
  const loaded = new Map([...list.children].map((card) => [card.dataset.article, $$('img', card)]));
  const cards = articles.map((article, place) => articleCard(article, said(article, place)));

  // The browser keeps nothing of what the server hands out, so a picture drawn anew is asked
  // for anew, and what stands below it jumps once more: one that is there stays.
  for (const card of cards) {
    for (const [place, picture] of $$('img', card).entries()) {
      const before = loaded.get(card.dataset.article)?.[place];
      if (before?.isEqualNode(picture)) picture.replaceWith(before);
    }
  }

  if (readsNewestFirst()) cards.reverse();
  list.dataset.files = rememberedHere('files') ?? 'beside';

  for (const [place, card] of cards.entries()) {
    $('details', card).open = stood.get(card.dataset.article)
      ?? (section.dataset.begins !== 'folded' || (stood.size ? saidInCard.get(card).is.has('own') : place === 0));
  }

  list.replaceChildren(...cards);
  sayTheOrder(section, readsNewestFirst());
  narrowConversation(section);
}

/**
 * The button that lays the files of every article out the other way: side by side, or
 * one under the other, which this browser remembers of the account. It holds the drawing
 * of either, and shows the one a press leads to.
 */
function fileLayoutButton() {
  const words = t('conversation.fileLayout', 'Change the layout of the attachments');

  return el('button', {
    type: 'button', class: 'link', 'data-layout': '', title: words, 'aria-label': words,
    onclick: (e) => {
      const list = e.currentTarget.closest('.conversation');

      list.dataset.files = list.dataset.files === 'under' ? 'beside' : 'under';
      rememberHere('files', list.dataset.files);
    },
  }, spriteIcon('icon-files-under', 'sign'), spriteIcon('icon-files-beside', 'sign'));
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
  const bar = $('.conversation-bar', section);
  const { text, from, to } = bar.elements;
  const words = folded(text.value).split(/\s+/);
  const ticked = $$('input[type="checkbox"]:checked', bar).map((tick) => tick.name);
  const asked = SIDES.every((side) => ticked.includes(side)) ? ticked.filter((name) => !SIDES.includes(name)) : ticked;
  let left = 0;

  for (const card of cards) {
    const said = saidInCard.get(card);

    card.hidden = !(holdsTheWords(said.words, words) && asked.every((name) => said.is.has(name))
      && (!from.value || said.day >= from.value) && (!to.value || said.day <= to.value));
    if (!card.hidden) left += 1;
  }

  $('.conversation-count', section).textContent = left === cards.length ? `(${fmtCount(left)})`
    : `(${fillIn(t('conversation.leftOf', '{0} of {1}'), [fmtCount(left), fmtCount(cards.length)])})`;

  const nothing = $('.conversation-nothing', section);
  nothing.hidden = left > 0;
  nothing.textContent = cards.length ? t('portal.noneFound', 'Nothing was found.')
    : t('ticket.noArticle', 'This ticket has no articles.');

  sayWhatFoldsEveryCard(section);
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
  rememberHere('conversation', newestFirst ? 'newest' : 'oldest');
}

/** The cards on show, whether they are out or folded. */
function cardsOnShow(section) {
  return $$('.conversation > li:not([hidden]) > details', section);
}

/** Folds every card on show with one press, and out again once none of them is out. */
function foldEveryCard(section) {
  const cards = cardsOnShow(section);
  const out = cards.some((card) => card.open);

  for (const card of cards) card.open = !out;
}

/** Says of a ticket that was merged that its conversation has gone on in another. */
function wentOnElsewhere() {
  return t('ticket.wentOn', 'This ticket was merged into another one, where the conversation goes on.');
}

/**
 * Leads to an article of a conversation: its card is opened and gone to, with what would hide
 * it taken back - the conversation folded away, or a bar that leaves the article out. One the
 * conversation does not hold is an address's mistake, and leads nowhere.
 */
function showArticle(section, id) {
  const card = $(`[data-article="${id}"]`, section);
  if (!card) return;

  section.open = true;

  if (card.hidden) {
    $('.conversation-bar', section).reset();
    narrowConversation(section);
  }

  $('details', card).open = true;
  $('summary', card).focus({ preventScroll: true });
  holdInPlace(card);
}

/**
 * Brings a card to the top of the window and holds it there while the page still grows: a
 * picture above it has no height until it has come, and pushed an article away that somebody
 * had just been led to. Whatever its reader does themselves lets go of it.
 */
function holdInPlace(card) {
  const since = performance.now();

  const growth = new ResizeObserver(() => {
    if (lastTouched > since || !card.isConnected) growth.disconnect();
    else card.scrollIntoView();
  });

  card.scrollIntoView();
  growth.observe(document.body);
}

/** The way to an article from wherever else its ticket tells of it: its number, to be pressed. */
function wayToArticle(section, article, number) {
  return el('button', {
    type: 'button',
    class: 'link',
    'aria-label': fillIn(t('conversation.goTo', 'Go to article #{0}'), [number]),
    text: `#${number}`,
    onclick: () => showArticle(section, article.id),
  });
}

/** Says on the button that folds every card, where there is one, what a press does. */
function sayWhatFoldsEveryCard(section) {
  const every = $('[data-fold]', section);
  if (!every) return;

  if (cardsOnShow(section).some((card) => card.open)) swapTheLabel(every, 'conversation.foldEvery', 'Fold all');
  else swapTheLabel(every, 'conversation.unfoldEvery', 'Unfold all');
}

/** Wires the bar over a conversation. It narrows as it is filled in and sends nothing. */
function wireConversation(section) {
  const bar = $('.conversation-bar', section);

  bar.addEventListener('input', () => narrowConversation(section));
  $('[data-order]', bar).addEventListener('click', () => turnConversation(section));
  $('[data-fold]', bar)?.addEventListener('click', () => foldEveryCard(section));

  const more = $('[data-more]', bar);
  more?.addEventListener('click', () => more.setAttribute('aria-expanded', String(more.getAttribute('aria-expanded') !== 'true')));

  // On its way down, because a card that opens says so to nobody above it.
  section.addEventListener('toggle', () => sayWhatFoldsEveryCard(section), true);
}
