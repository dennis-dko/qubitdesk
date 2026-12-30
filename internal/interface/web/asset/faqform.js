'use strict';

/*
 * The form an article of the knowledge base is written with and corrected in, on a screen of
 * its own.
 */

/** The article the form was filled with to correct it, or nobody while it writes one. */
let faqArticleCorrected = null;

/** The categories the reader may file an article under: those still offered, for whoever writes the articles. */
function categoriesToFileUnder() {
  return can('faq:write') ? cache.faqCategories.filter(({ valid }) => valid) : [];
}

/**
 * Shows the form an article is written with, as it was left where one was begun, and for one like
 * the one `copied` where it names one by its id. Whoever may file one under no category is led to
 * the list, and told.
 */
async function beginAnFAQArticle({ copied = '', ...how } = {}) {
  if (!categoriesToFileUnder().length) {
    switchView('faq', how);
    toast(t('faq.noCategory', 'There is no category you may file an article under.'), 'error');

    return;
  }

  const form = $('#form-faq-article');
  const record = copied ? `${copied}/copy` : 'new';
  const begun = (form.dataset.writtenFor === record && beingEdited(form)) || draftKept(form, record);

  const said = await readRecord('faq', null, async () => (copied && !begun ? whatAnotherArticleSays(copied) : {}));
  if (!said) return;

  const given = giveTheFormTo(form, record);

  if (!beingEdited(form)) holdFAQArticle(form, null, said);
  if (given) restoreDraft(form);

  redrawable('faqArticleForm', drawTheFAQForm);
  switchView('faq', { screen: 'faq-article-form', record, ...how });
  form.elements.title.focus({ preventScroll: true });
}

/**
 * What an article like another starts with: what that one says, under a title of its own, and
 * offered. A category that takes no article any more is none of the form's choices, so that the
 * form asks for another.
 */
async function whatAnotherArticleSays(id) {
  const { validity: _, valid: __, ...said } = await api(`/faq/articles/${id}`);

  return { ...said, title: fillIn(t('record.copyOf', 'Copy of {0}'), [said.title]) };
}

/**
 * Shows the form holding an article to correct, as the server has it now - or as it was left,
 * where a correction of it was begun. Whoever may only read the articles is led to this one,
 * and told.
 */
async function correctFAQArticle(id, { instead = false } = {}) {
  const article = await readRecord('faq', null, () => api(`/faq/articles/${id}`));
  if (!article) return;

  if (!can('faq:write')) {
    toast(t('faq.readOnly', 'You may read this article, but not change it.'), 'error');
    await openFAQArticle(article.id, { instead: true });

    return;
  }

  const form = $('#form-faq-article');
  const given = giveTheFormTo(form, article.id);

  if (!beingEdited(form)) {
    holdFAQArticle(form, article);
    noteTheRecord(form);
    // Once the record is noted, so that a draft always says which version it was begun on.
    form.elements.version.value = article.version;
  }
  if (given) restoreDraft(form);

  redrawable('faqArticleForm', drawTheFAQForm);
  switchView('faq', { screen: 'faq-article-form', record: `${article.id}/edit`, instead });
}

/**
 * Has the form hold an article to correct, or another one, with what is `said` of it - and else
 * with what a new one starts as: in the reader's language, for the staff alone.
 */
function holdFAQArticle(form, corrected, said = corrected ?? {}) {
  const { id, version, title, categoryId, visibility, language, keywords, body, validity } = form.elements;

  faqArticleCorrected = corrected;
  offerFAQChoices(form);

  id.value = corrected ? String(corrected.id) : '';
  version.value = '';
  title.value = said.title ?? '';
  categoryId.value = said.categoryId ?? '';
  visibility.value = said.visibility ?? 'internal';
  language.value = said.language ?? activeLanguage();
  keywords.value = said.keywords ?? '';
  body.write(said.body ?? '', said.bodyHtml ?? '');
  validity.value = validityOf(said);
}

/**
 * What is chosen of an article, by the field it is chosen in: the category it is filed under, with
 * one kept that is offered no more, who may read it, and the language it is written in.
 */
const FAQ_CHOICES = {
  categoryId: (kept) => stillOffered(cache.faqCategories, kept)
    .map(({ id }) => ({ value: String(id), label: faqCategoryPath(id) }))
    .sort((a, b) => a.label.localeCompare(b.label)),
  visibility: () => Object.keys(FAQ_VISIBILITY_TITLES).map((value) => ({ value, label: faqVisibilityName(value) })),
  language: () => Object.entries(LANGUAGES).map(([value, label]) => ({ value, label })),
};

/** Offers what is chosen of an article, the category of the one being corrected among it. */
function offerFAQChoices(form) {
  const { categoryId, visibility, language } = form.elements;
  const labelled = { labelKey: 'label', valueKey: 'value' };

  fillSelect(categoryId, FAQ_CHOICES.categoryId(faqArticleCorrected?.categoryId), { placeholder: '–', ...labelled });
  fillSelect(visibility, FAQ_CHOICES.visibility(), labelled);
  fillSelect(language, FAQ_CHOICES.language(), { placeholder: t('faq.everyLanguage', 'every language'), ...labelled });
}

/** Writes what the form is about, and what it offers, in the reader's words. */
function drawTheFAQForm() {
  offerFAQChoices($('#form-faq-article'));

  $('#faq-article-form-title').textContent = faqArticleCorrected
    ? fillIn(t('faq.formTitle', 'FAQ ({0})'), [faqArticleCalled(faqArticleCorrected)])
    : t('faq.create', 'Write an article');
}

/** Puts the form back to holding no article, throwing away what was begun in it. */
function resetFAQArticleForm() {
  const form = $('#form-faq-article');

  form.reset();
  delete form.dataset.writtenFor;
  stopRedrawing('faqArticleForm');
  holdFAQArticle(form, null);
}

/**
 * Sends the form: an article, or what was changed of the one it holds, which says the version it
 * was read with and is asked about where that is no longer the one there is. Either ends on the
 * article itself, unless the reader has gone on before the answer came; see letGoOfTheForm.
 */
function saveFAQArticle(form) {
  const { id: { value: id }, body: text } = form.elements;
  const { writtenFor } = form.dataset;
  const { id: _, categoryId, body, ...said } = changedIn(form);

  if (categoryId) said.categoryId = Number(categoryId);
  if (body) Object.assign(said, text.written());

  const send = (what) => api(id ? `/faq/articles/${id}` : '/faq/articles',
    { method: id ? 'PUT' : 'POST', body: JSON.stringify(what) });

  mutate(
    () => sendOpened(send, said, 'version'),
    id ? t('msg.faqArticleSaved', 'Article saved') : t('msg.faqArticleCreated', 'Article written'),
    async (article) => {
      if (letGoOfTheForm(form, writtenFor, id ? null : resetFAQArticleForm)) await openFAQArticle(article.id, { instead: true });
      else await readFAQList();
    },
  );
}

/** Wires the form. */
function wireFAQForm() {
  wireRecordForm($('#form-faq-article'), saveFAQArticle, resetFAQArticleForm);
}
