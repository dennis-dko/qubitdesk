'use strict';

/*
 * The form an article of the knowledge base is written with and corrected in.
 */

/**
 * Fills the article form's choices: the categories still offered and the one
 * the article is filed under, retired or not; who may read it, the staff alone
 * for a new one; and its language, any for a new one.
 */
function fillFAQArticleForm(form, article) {
  const offered = cache.faqCategories.filter((category) => category.valid || category.id === article?.categoryId);

  fillSelect(form.elements.categoryId,
    offered.map((category) => ({ value: String(category.id), label: faqCategoryPath(category.id) }))
      .sort((a, b) => a.label.localeCompare(b.label)),
    { labelKey: 'label', valueKey: 'value' });
  fillSelect(form.elements.visibility,
    (cache.faqVisibilities.length ? cache.faqVisibilities : Object.keys(FAQ_VISIBILITY_TITLES))
      .map((visibility) => ({ value: visibility, label: faqVisibilityName(visibility) })),
    { labelKey: 'label', valueKey: 'value' });
  fillSelect(form.elements.language,
    Object.entries(LANGUAGES).map(([code, name]) => ({ value: code, label: name })),
    { placeholder: t('faq.everyLanguage', 'every language'), labelKey: 'label', valueKey: 'value' });

  form.elements.categoryId.value = article ? String(article.categoryId) : (offered[0] ? String(offered[0].id) : '');
  form.elements.visibility.value = article?.visibility ?? 'internal';
  form.elements.language.value = article?.language ?? '';
}

/** Sends the article form, writing an article or correcting one. */
function saveFAQArticle(form) {
  const id = form.elements.id.value;
  const body = JSON.stringify({
    title: form.elements.title.value.trim(),
    categoryId: Number(form.elements.categoryId.value),
    visibility: form.elements.visibility.value,
    language: form.elements.language.value,
    keywords: form.elements.keywords.value.trim(),
    ...form.elements.body.written(),
    validity: form.elements.validity.value,
  });

  mutate(
    () => (id ? api(`/faq/articles/${id}`, { method: 'PUT', body }) : api('/faq/articles', { method: 'POST', body })),
    id ? t('msg.faqArticleSaved', 'Article saved') : t('msg.faqArticleCreated', 'Article written'),
    async (written) => {
      resetFAQArticleForm();
      await loadFAQ();
      if (written?.id) await openFAQArticle(written.id);
    },
  );
}

/** Opens the article that is shown in the form, to correct it. */
function editFAQArticle(article) {
  const form = $('#form-faq-article');

  form.elements.id.value = String(article.id);
  form.elements.title.value = article.title;
  form.elements.keywords.value = article.keywords;
  form.elements.body.write(article.body, article.bodyHtml);
  form.elements.validity.value = validityOf(article);
  fillFAQArticleForm(form, article);

  // Drawn rather than declared with a key, because it carries the article's
  // title; see editRole for why the key has to come off.
  const heading = $('#faq-article-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('faqArticleFormTitle', () => {
    heading.textContent = t('faq.edit', 'Edit the article {0}').replace('{0}', article.title);
  });

  swapTheLabel($('#faq-article-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetFAQArticleForm, $('#faq-article-cancel'));
  form.elements.title.focus();
}

/** Puts the article form back to writing a new one. */
function resetFAQArticleForm() {
  const form = $('#form-faq-article');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  fillFAQArticleForm(form, null);

  stopRedrawing('faqArticleFormTitle');
  swapTheLabel($('#faq-article-form-title'), 'faq.create', 'Write an article');
  swapTheLabel($('#faq-article-submit'), 'action.create', 'Create');
  $('#faq-article-cancel').hidden = true;
  closeFormPopup(form);
}

/** Wires the form's answer, and the way out of it. */
function wireFAQForm() {
  const form = $('#form-faq-article');

  form.addEventListener('submit', (e) => { e.preventDefault(); saveFAQArticle(form); });
  $('#faq-article-cancel').addEventListener('click', resetFAQArticleForm);
}
