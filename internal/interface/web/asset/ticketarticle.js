'use strict';

/*
 * What is written in a ticket: the ways an article arrives and goes out, the form
 * one is written with, and the files that come with it - a customer's in the
 * portal among them, who writes in the same tickets.
 */

/** The English for how a ticket or an article arrived, which are the server's model.AgentChannels. */
const CHANNEL_TITLES = {
  note: 'note',
  phone: 'phone call',
  web: 'customer portal',
  email: 'email',
};

/**
 * The channels an agent writes through by hand, which are the ones the forms
 * offer: the portal is the customer's, and the server refuses it from anybody
 * else.
 */
const AGENT_CHANNELS = ['note', 'phone'];

/** How an article or a ticket arrived, in the reader's language. */
function channelName(channel) {
  return t(`channel.${channel}`, CHANNEL_TITLES[channel] ?? channel);
}

/**
 * Whom an answer by mail in the ticket that is open is offered to: whom the
 * customer last wrote from by mail, or else the address of the contact the
 * ticket is for.
 */
let replyAddress = '';

/** The articles of the ticket that is open, which the article form may forward one of. */
let articlesShown = [];

/** What an answer by mail from the queue of the ticket that is open is signed with, filled for it, as the server answers it. */
let signatureShown = {};

/**
 * Offers the article form its channels: a note and a call always, and an
 * answer by mail where an outgoing server is set up - the server refuses one
 * while none is.
 */
function offerArticleChannels() {
  const form = $('#form-article');
  if (!form) return;

  fillSelect(form.elements.channel,
    [...AGENT_CHANNELS, ...(me?.sendsMail ? ['email'] : [])].map((channel) => ({ value: channel, label: channelName(channel) })),
    { labelKey: 'label', valueKey: 'value' });
  showMailFields(form);
}

/**
 * Shows the article form whom an answer by mail goes to while its channel is
 * email, with the address it is offered to put in where nothing is typed yet,
 * and leaves out the switch for the customer's eyes, because an answer sent to
 * the customer is theirs whatever the switch says. A forward is mostly to
 * somebody else: it is offered nobody, and keeps the switch. Another channel
 * forwards nothing - which is also what empties the field after a reset, a
 * hidden field keeping its value through one while the channel goes back to a
 * note.
 */
function showMailFields(form) {
  const mail = form.elements.channel.value === 'email';
  if (!mail) form.elements.forwards.value = '';

  const forwarding = Boolean(form.elements.forwards.value);

  for (const field of $$('.mail-only', form)) field.hidden = !mail;
  for (const field of $$('.not-by-mail', form)) field.hidden = mail && !forwarding;
  form.elements.to.required = mail;
  if (mail && !forwarding && !form.elements.to.value) form.elements.to.value = replyAddress;
  showForwarding(form);
}

/**
 * Says on the article form which article it forwards and the files going with
 * it - nothing where it forwards none, or names an article this ticket does not
 * have, which a draft from another ticket's form could.
 */
function showForwarding(form) {
  const note = $('#article-forwarding');
  const forwarded = articlesShown.find((article) => String(article.id) === form.elements.forwards.value);
  if (!forwarded) form.elements.forwards.value = '';

  note.hidden = !forwarded;
  if (!forwarded) return;

  const files = filesOf(forwarded).map((file) => file.filename);

  $('span', note).textContent = files.length
    ? fillIn(t('article.forwardingFiles', 'Forwards the article of {0}, with {1}.'), [fmtMoment(forwarded.createdAt), files.join(', ')])
    : fillIn(t('article.forwarding', 'Forwards the article of {0}.'), [fmtMoment(forwarded.createdAt)]);
}

/**
 * Starts forwarding an article by mail: the form goes over to mail, to nobody
 * yet, under "Fwd:" and the article's subject where none is written, with the
 * article quoted after whatever is written already - so that forwarding never
 * takes away what somebody wrote - and its files going along.
 */
function forwardArticle(article) {
  const form = $('#form-article');
  if (!form) return;

  const subject = article.subject || openTicketShown?.title || '';

  form.elements.forwards.value = String(article.id);
  form.elements.channel.value = 'email';
  form.elements.to.value = '';
  if (!form.elements.subject.value.trim()) {
    form.elements.subject.value = /^fwd:/i.test(subject) ? subject : `Fwd: ${subject}`;
  }

  // Which signs it as an answer by mail, so that the quote goes below the signature.
  form.elements.channel.dispatchEvent(new Event('change', { bubbles: true }));
  form.elements.body.putBelow(forwardedQuote(article));
  form.elements.to.focus();
}

/** An article as a forward quotes it, as it was formatted, under a header in the reader's words. */
function forwardedQuote(article) {
  const quote = plainText([
    t('article.forwardedMessage', '---------- Forwarded message ----------'),
    `${fieldName('from')}: ${article.from || article.authorName || '–'}`,
    `${t('field.date', 'Date')}: ${fmtMoment(article.createdAt)}`,
    article.subject && `${fieldName('subject')}: ${article.subject}`,
    article.to && `${fieldName('recipient')}: ${article.to}`,
  ].filter(Boolean).join('\n'));

  quote.append(textFrom(article.body, article.bodyHtml, picturesIn(article, shelfOf(openTicketShown))));

  return quote;
}

/**
 * Signs an answer by mail with its queue's signature where it is not signed
 * yet: below whatever is written, the place to write left above it.
 */
function signTheAnswer(form) {
  const { body, channel } = form.elements;
  const signature = textFrom(signatureShown.signature, signatureShown.signatureHtml);
  const said = wordsOfText(signature);

  if (channel.value === 'email' && said && !body.value.includes(said)) body.putBelow(signature);
}

/** The sign of an answer by mail that was not sent. */
const NOT_SENT = { name: 'warning', tone: 'red' };

/** How far the sending of an answer by mail has come: waiting to go out, sent, or not sent - and what the server said that kept it. */
function sendingWords({ state, lastError }) {
  return {
    waiting: () => (lastError ? fillIn(t('article.sendingDelayed', 'waiting to go out, the last try failed: {0}'), [lastError])
      : t('article.sendingWaiting', 'waiting to go out')),
    sent: () => t('article.sendingSent', 'sent'),
    failed: () => fillIn(t('article.sendingFailed', 'not sent: {0}'), [lastError]),
  }[state]?.() ?? state;
}

/** Whom an article went to by mail and how far its sending has come, or null for one that went to nobody. */
function mailFacts(article) {
  const facts = [
    [fieldName('recipient'), article.to],
    [fieldName('cc'), article.cc],
    [fieldName('bcc'), article.sending?.bcc],
    [t('article.sending', 'Sending'), article.sending && sendingWords(article.sending)],
  ].filter(([, value]) => value);

  return facts.length ? el('dl', { class: 'ticket-facts' },
    ...facts.flatMap(([term, value]) => [el('dt', { text: term }), el('dd', { text: value })])) : null;
}

/** Whom an article is by, as the staff is told: the application, whom a message came from, or an account by its name - or by its number once it is erased. */
function writerOf(article) {
  if (article.sender === 'system') return t('history.bySystem', 'the system');

  return article.from || article.authorName || (article.authorId ? `#${article.authorId}` : '–');
}

/** Draws what was written in a ticket as the staff reads it, a note on a ground of its own among what went out and came in. */
function drawArticles(ticket, articles) {
  const section = $('#ticket-conversation');
  const shelf = shelfOf(ticket);
  const forwards = canWorkOn(ticket) && me?.sendsMail;

  drawConversation(section, articles, (article, place) => {
    const files = filesOf(article).length;

    return {
      by: writerOf(article),
      is: [
        article.sender === 'customer' ? 'outside' : 'inside',
        ...article.customerVisible ? ['customer'] : [],
        ...article.unread ? ['unread'] : [],
        ...article.authorId === me.user?.id ? ['own'] : [],
      ],
      tinted: article.channel === 'note',
      number: place + 1,
      signs: [
        article.unread ? el('span', { class: 'unread-mark', text: t('conversation.unread', 'Unread') }) : null,
        article.customerVisible ? articleSign({ name: 'people' }, t('ticket.customerVisible', 'Visible in the customer portal')) : null,
        channelSign(article),
        article.sending?.state === 'failed' ? articleSign(NOT_SENT, sendingWords(article.sending)) : null,
        files ? clipOf(article, shelf) : null,
      ],
      noted: article.minutes ? `${t('ticket.accounted', 'Time noted')}: ${fmtTimeNoted(article.minutes)}` : '',
      facts: mailFacts(article),
      shelf,
      layout: files > 1 ? fileLayoutButton() : null,
      does: [
        ...forwards ? [el('button', {
          type: 'button', class: 'link', text: t('article.forward', 'Forward'), onclick: () => forwardArticle(article),
        })] : [],
        el('button', {
          type: 'button', class: 'link', text: t('ticket.print', 'Print'), onclick: (e) => printTicket(e.currentTarget, ticket, article),
        }),
      ],
    };
  });

  $('.conversation-bar', section).hidden = articles.length === 0;
  offerToReadAll();
}

/**
 * How many files came with an article, in its heading, where a press saves them all. That
 * is the mouse's shortcut: a finger folds the card there, as on the rest of its heading,
 * and the card has a button for everybody else.
 */
function clipOf(article, shelf) {
  const files = filesOf(article);
  const sign = articleSign({ name: 'clip' }, fillIn(t('conversation.files', 'Attached files: {0}'), [fmtCount(files.length)]), fmtCount(files.length));

  sign.dataset.saves = '';
  sign.title = t('ticket.allFiles', 'Download all attachments');
  sign.addEventListener('click', (e) => {
    if (e.pointerType === 'touch') return;

    e.preventDefault();
    saveFiles(shelf, files);
  });

  return sign;
}

/** Offers to mark a ticket's articles read while one of them is not. */
function offerToReadAll() {
  $('#ticket-conversation [data-read-all]').hidden = !$('#ticket-articles > [data-unread]');
}

/**
 * Marks read what stands open in the ticket's conversation, so that neither the ticket's
 * line in the list nor a counter on the bar goes on calling it new. Open is what can be
 * seen: nothing while the whole conversation is folded away, nor on a screen that an
 * initial password still to be replaced keeps the reader from.
 */
function readWhatIsOpen() {
  return countAsRead($$('#ticket-articles > [data-unread]').filter((card) => $('details', card).open && card.checkVisibility()));
}

/**
 * Takes the mark off the cards and tells the server that their articles are read - by
 * name, because one written since they were drawn has been seen by nobody. A card the bar
 * shows because it was unread stays until the bar is asked again, or it would be gone from
 * under whoever just opened it. One that was not sent leaves the bell with that.
 */
async function countAsRead(cards) {
  if (!cards.length) return;

  for (const card of cards) {
    delete card.dataset.unread;
    $('.unread-mark', card).remove();
    saidInCard.get(card).is.delete('unread');
  }

  offerToReadAll();

  await api(`/tickets/${openTicketShown.id}/read`, {
    method: 'PUT', body: JSON.stringify({ articles: cards.map((card) => Number(card.dataset.article)) }),
  });
  await Promise.all([loadTicketCounters(), cache.told.notSent.length ? loadTold() : null]);
}

/** Wires the conversation of the ticket that is open. An article is read as its card is opened, or the conversation it stands open in. */
function wireArticles() {
  const section = $('#ticket-conversation');
  const bar = $('.conversation-bar', section);

  wireConversation(section);
  section.addEventListener('toggle', () => readWhatIsOpen().catch((err) => toastFailure(err)), true);

  $('[data-read-all]', bar).addEventListener('click', () => {
    countAsRead($$('#ticket-articles > [data-unread]')).catch((err) => toastFailure(err));

    // Nothing is left to ask for, and the button that is gone had the focus.
    bar.elements.unread.checked = false;
    narrowConversation(section);
    $('[data-fold]', bar).focus();
  });
}

/** Writes the article form's text in the ticket that is open. */
function saveArticle(form) {
  if (!openTicketShown) return;

  const id = openTicketShown.id;
  const files = [...form.elements.files.files];
  const mail = form.elements.channel.value === 'email';
  const forwarded = mail && articlesShown.find((article) => String(article.id) === form.elements.forwards.value);
  const fields = {
    channel: form.elements.channel.value,
    customerVisible: form.elements.customerVisible.checked,
    subject: form.elements.subject.value.trim(),
    minutes: Number(form.elements.minutes.value) || 0,
    ...(mail ? {
      to: form.elements.to.value, cc: form.elements.cc.value, bcc: form.elements.bcc.value,
      forwards: Number(form.elements.forwards.value) || undefined,
    } : {}),
  };

  // The files go with the article, in the request that writes it: a file
  // refused refuses the article, which leaves nothing written and the text in
  // the form - and an answer by mail takes no file afterwards. The pictures a
  // forward quotes the server takes from the article it forwards.
  mutate(async () => api(`/tickets/${id}/articles`, {
    method: 'POST',
    body: JSON.stringify({
      ...fields, ...await textAndFiles(form.elements.body, files, forwarded ? picturesIn(forwarded, shelfOf(openTicketShown)) : undefined),
    }),
  }), t('msg.articleWritten', 'Written'),
  async () => {
    if (emptyTheFormOf(form, id)) showMailFields(form);

    // Or a bar that asks for something else hides what was just written.
    if (openTicketShown?.id === id) $('#form-ticket-conversation').reset();
    await readTheTicketAgain(id);
  });
}

/**
 * What a request says of a text and of the files that go with it: those chosen beside it,
 * and the pictures standing in it but for those `there`, which the server has already. A
 * picture that was put in a moment ago is waited for, and where the field has been given
 * another text by then, that of another ticket, nothing is sent.
 */
async function textAndFiles(text, files, there) {
  const { past } = text;

  await text.reading;
  if (text.past !== past) throw new Error(t('editor.leftUnread', 'The picture was still being read when the text was left. Nothing has been sent.'));

  const said = text.written();
  const sent = await Promise.all([...files.map(fileInBase64), text.pictureFiles(there)]);

  return { ...said, attachments: sent.flat() };
}

/** A file as the API takes it with an article: its name, its type and its content in base64. */
async function fileInBase64(file) {
  return { filename: file.name, contentType: file.type, content: (await dataURLOf(file)).replace(/^data:[^,]*,/, '') };
}

/**
 * Attaches the files chosen with an article that has been written, one after
 * another: each is a request bounded on its own, and a file refused is named,
 * while the rest still go.
 */
async function attachFiles(ticketID, articleID, files, area = 'tickets') {
  if (!articleID) return;

  for (const file of files) {
    try {
      await uploadAttachment(ticketID, articleID, file, area);
    } catch (err) {
      toastFailure(err, fillIn(t('ticket.fileRefused', '{0} was not attached.'), [file.name]));
    }
  }
}

/** Sends one file for an article, as the multipart body api() leaves the browser to write. */
async function uploadAttachment(ticketID, articleID, file, area = 'tickets') {
  const form = new FormData();
  form.append('file', file);

  await api(`/${area}/${ticketID}/articles/${articleID}/attachments`, { method: 'POST', body: form });
}
