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
 * Gives the article form to the ticket that is open, and keeps what was written
 * with the ticket it was written for: another ticket opens on an empty form, or
 * on its own draft where one was begun. One form serves every ticket, and what
 * it held went into whichever ticket was opened next - with an answer by mail,
 * to the address typed for the last customer.
 */
function giveTheArticleFormTo(ticketId) {
  const form = $('#form-article');
  const ticket = String(ticketId);
  if (!form || form.dataset.writtenFor === ticket) return;

  // Put back under no ticket's name, so the reset throws away no ticket's draft.
  delete form.dataset.writtenFor;
  form.reset();
  form.dataset.writtenFor = ticket;
  restoreDraft(form);
}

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

  const files = (forwarded.attachments ?? []).map((file) => file.filename);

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

  quote.append(textFrom(article.body, article.bodyHtml));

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

/**
 * Whom an answer by mail went to and how far its sending has come: waiting to
 * go out, sent, or not sent with what the server said.
 */
function mailSentLine(article) {
  const sending = article.sending;
  const state = {
    waiting: () => t('article.sendingWaiting', 'waiting to go out'),
    sent: () => t('article.sendingSent', 'sent'),
    failed: () => fillIn(t('article.sendingFailed', 'not sent: {0}'), [sending.lastError]),
  }[sending.state]?.() ?? sending.state;

  return [
    fillIn(t('article.mailTo', 'to {0}'), [article.to]),
    article.cc ? fillIn(t('article.mailCc', 'cc {0}'), [article.cc]) : null,
    sending.bcc ? fillIn(t('article.mailBcc', 'bcc {0}'), [sending.bcc]) : null,
    state,
  ].filter(Boolean).join(' · ');
}

/** Writes the article form's text in the ticket that is open. */
function saveArticle(form) {
  if (!openTicketShown) return;

  const id = openTicketShown.id;
  const files = [...(form.elements.files.files ?? [])];
  const mail = form.elements.channel.value === 'email';
  const fields = {
    channel: form.elements.channel.value,
    customerVisible: form.elements.customerVisible.checked,
    subject: form.elements.subject.value.trim(),
    ...form.elements.body.written(),
    minutes: Number(form.elements.minutes.value) || 0,
    ...(mail ? {
      to: form.elements.to.value, cc: form.elements.cc.value, bcc: form.elements.bcc.value,
      forwards: Number(form.elements.forwards.value) || undefined,
    } : {}),
  };

  // The files go with the article, in the request that writes it: a file
  // refused refuses the article, which leaves nothing written and the text in
  // the form - and an answer by mail takes no file afterwards.
  mutate(async () => api(`/tickets/${id}/articles`, {
    method: 'POST',
    body: JSON.stringify({ ...fields, attachments: await Promise.all(files.map(fileInBase64)) }),
  }), t('msg.articleWritten', 'Written'),
  async () => {
    if (form.dataset.writtenFor === String(id)) {
      form.reset();
      showMailFields(form);
    } else {
      forgetDraft(form, String(id));
    }
    await readTheTicketAgain(id);
    await loadTicketPage();
  });
}

/** A file as the API takes it with an article: its name, its type and its content in base64. */
function fileInBase64(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();

    reader.onload = () => resolve({
      filename: file.name, contentType: file.type, content: String(reader.result).replace(/^data:[^,]*,/, ''),
    });
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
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

/** Fetches a file of a ticket and saves it under the name it came with. */
function downloadAttachment(ticketID, file, area = 'tickets') {
  return saveDownload(`${API}/${area}/${ticketID}/attachments/${file.id}`, file.filename);
}

/**
 * A file's size the way the reader writes a number: in kilobytes, and in
 * megabytes from one upwards.
 */
function fileSize(bytes) {
  const mega = bytes >= 1024 * 1024;

  return new Intl.NumberFormat(activeLocale(), {
    style: 'unit', unit: mega ? 'megabyte' : 'kilobyte', maximumFractionDigits: 1,
  }).format(bytes / (mega ? 1024 * 1024 : 1024));
}
