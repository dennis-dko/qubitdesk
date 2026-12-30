'use strict';

/*
 * The boxes a value is written in or chosen in, by what kind of value it is, whatever form
 * asks for it: a text, a day, a moment, one of those offered, or a record that is looked for.
 *
 * Each answers its `boxes`, which stand in the label that says what is asked for; `said`, the
 * value as the API takes it, or nothing; and `call`, which names, once they stand there, what
 * the label does not name.
 */

/** One box, which holds its value as it is and is named by its label. */
function oneBox(box) {
  return { boxes: [box], said: () => box.value, call: () => {} };
}

/** The box a text of one line is written in. */
function textBox(value, { required, maxLength }) {
  return oneBox(el('input', { type: 'text', maxlength: String(maxLength), required, value }));
}

/** The box a text of several lines is written in. */
function linesBox(value, { required, maxLength }) {
  return oneBox(el('textarea', { rows: '3', maxlength: String(maxLength), required, text: value }));
}

/** The box a day is written in; see enhanceDateFields. */
function dayBox(value, required) {
  const day = el('input', { type: 'date', required, value });

  return { ...oneBox(day), call: () => setDateField(day, day.value) };
}

/** The boxes a moment is written in, its day and its time in the reader's zone. One left as it was is the moment it was, to the second. */
function momentBox(value, required) {
  const was = value ? dayAndTimeIn(value, readerZone()) : { day: '', time: '' };
  const day = el('input', { type: 'date', required, value: was.day });
  const time = el('input', { type: 'time', value: was.time });

  return {
    boxes: [el('span', { class: 'box-pair' }, day, time)],
    said: () => {
      if (day.value === was.day && time.value === was.time) return value;

      return day.value ? momentIn(day.value, time.value, readerZone()) : '';
    },
    call: () => setDateField(day, day.value),
  };
}

/** Puts a moment into the two boxes it is written in, or empties them: the day last, because whether it has to be filled in goes by its time. */
function holdMomentIn(day, time, moment) {
  const held = moment ? dayAndTimeIn(moment, readerZone()) : { day: '', time: '' };

  time.value = held.time;
  setDateField(day, held.day);
}

/** Puts one into the two a form's markup has for it, by what their names begin with, or empties them. */
function holdMoment({ elements }, name, moment) {
  holdMomentIn(elements[`${name}Day`], elements[`${name}Time`], moment);
}

/** The moment that two such boxes name, or nothing where they name no day. */
function momentSaid(form, name) {
  const day = form.elements[`${name}Day`].value;

  return day ? momentIn(day, form.elements[`${name}Time`].value, readerZone()) : '';
}

/** The list one of those offered is chosen from, each as its value and what it is called. A value nobody offers is none. */
function choiceBox(value, offered, required) {
  const list = el('select', { required }, el('option', { value: '', text: '–' }),
    ...offered.map(({ value: each, label }) => el('option', { value: each, text: label })));
  list.value = offered.some(({ value: each }) => each === value) ? value : '';

  return oneBox(list);
}

/** The list any number of those offered are chosen from. */
function choicesBox(values, offered, required) {
  const list = el('select', { multiple: true, required, size: String(Math.min(Math.max(offered.length, 2), 5)) },
    ...offered.map(({ value, label }) => el('option', { value, text: label })));
  for (const option of list.options) option.selected = values.includes(option.value);

  return { ...oneBox(list), said: () => [...list.selectedOptions].map(({ value }) => value) };
}

/** The list it is chosen from whether something holds, `true` or `false`. */
function yesOrNoBox(value, required) {
  return choiceBox(value, [
    { value: 'true', label: t('filter.yes', 'yes') },
    { value: 'false', label: t('filter.no', 'no') },
  ], required);
}

/** A box like a field of a form, held to what that takes and offering what that offers, which has to be filled in here whether it has to be there or not. */
function boxLike(field, value) {
  const box = field.cloneNode(true);

  for (const its of ['id', 'name', ...field.dataset.i18nPlaceholder ? ['placeholder', 'data-i18n-placeholder'] : []]) box.removeAttribute(its);
  if (box.options) box.prepend(el('option', { value: '', text: '–' }));
  box.required = true;
  box.value = value;

  return oneBox(box);
}

/**
 * The boxes a record of a kind is chosen in: a search, and the choice of what it finds, which
 * always keeps the one already chosen, called what `names` knows it by. Whoever may not read
 * the kind finds none of it: a sentence stands in the search's place, and the choice holds what
 * is named already, to keep or to take away.
 */
function recordBox(value, kind, { required, names }) {
  const search = el('input', {
    type: 'search', maxlength: '255', 'data-not-an-edit': '', placeholder: t('asset.findHint', 'name or number'),
  });
  const choice = el('select', { required });

  const offer = (found) => {
    const chosen = choice.value;
    const options = found.map((record) => [String(record.id), kind.describe(record)]);

    if (chosen && !options.some(([id]) => id === chosen)) options.unshift([chosen, calledIn(names, kind, chosen).said]);
    choice.replaceChildren(el('option', { value: '', text: '–' }), ...options.map(([id, said]) => el('option', { value: id, text: said })));
    choice.value = chosen;
  };

  choice.append(el('option', { value, text: '' }));
  offer([]);

  choice.addEventListener('change', () => {
    if (choice.value) names.set(`${kind.path}/${choice.value}`, { said: choice.selectedOptions[0].textContent });
  });

  let pending;

  search.addEventListener('input', () => {
    clearTimeout(pending);
    pending = setTimeout(() => findRecords(kind, search.value, choice, offer).catch((err) => toastFailure(err)), 250);
  });

  const unseen = el('span', { class: 'muted', text: t('asset.customersUnseen', 'You may not see customers, so you cannot choose one here.') });

  return {
    boxes: [el('span', { class: 'box-pair' }, can(kind.right) ? search : unseen, choice)],
    said: () => choice.value,
    call: (called) => {
      search.setAttribute('aria-label', fillIn(t('asset.searchFor', 'search for {0}'), [called]));
      choice.setAttribute('aria-label', called);
    },
  };
}

/** Looks for records of a kind, and offers what the newest search for their choice found. */
async function findRecords(kind, words, choice, offer) {
  const query = new URLSearchParams({ q: words.trim(), limit: String(SEARCH_OFFERS), ...kind.asks });
  const newest = beginLoad(choice);
  const found = (await api(`${kind.path}?${query}`))?.items ?? [];

  if (newest()) offer(found);
}
