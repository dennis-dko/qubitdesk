'use strict';

/*
 * The knowledge base's articles as a list, and the search over them.
 */

/**
 * Fills what is shown of the knowledge base: the categories, for whoever reads the
 * articles or keeps the categories, and for whoever reads the articles the search's
 * choices, what it finds, and the article that is open, read again.
 */
async function loadFAQ() {
  if (!can('faq:read') && !can('faqcategories:write')) return;

  const categories = await api('/faq/categories');
  cache.faqCategories = categories?.items ?? [];
  drawFAQCategories();

  if (!can('faq:read')) return;

  const choices = cache.faqCategories
    .map((category) => ({ value: String(category.id), label: faqCategoryPath(category.id) }))
    .sort((a, b) => a.label.localeCompare(b.label));

  const search = $('#form-faq-search');
  if (search && !beingEdited(search)) {
    fillSelect(search.elements.category, choices,
      { placeholder: t('faq.everyCategory', 'every category'), labelKey: 'label', valueKey: 'value' });
  }

  await loadFAQArticles();

  if (!$('#view-faq-article').hidden && openFAQArticleShown) await openFAQArticle(openFAQArticleShown.id, { keepPlace: true });
}

/** Reads what the search finds, and draws it. */
async function loadFAQArticles() {
  const search = $('#form-faq-search');
  const query = new URLSearchParams();

  if (search?.elements.q.value.trim()) query.set('q', search.elements.q.value.trim());
  if (search?.elements.category.value) query.set('category', search.elements.category.value);

  const newest = beginLoad($('#table-faq'));
  const page = await api(`/faq/articles?${query}`);
  if (!newest()) return;

  fillTable($('#table-faq tbody'), (page?.items ?? []).map((article) => el('tr', { 'data-record': String(article.id) },
    el('td', { class: 'text' },
      el('a', { class: 'link', href: `#faq/${article.id}`, text: article.title })),
    el('td', { class: 'text' }, ...faqCategoryShown(article.categoryId)),
    el('td', { class: 'text', text: faqVisibilityName(article.visibility) }),
    el('td', { text: fmtMoment(article.updatedAt) }),
    el('td', { class: 'actions' }, ...(can('faq:write')
      ? [
        el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => correctFAQArticle(article.id) }),
        deleteButton({
          label: faqArticleCalled(article),
          path: `/faq/articles/${article.id}`,
          message: t('msg.faqArticleDeleted', 'Article deleted'),
          after: loadFAQArticles,
          things: THINGS.faqArticles,
        }),
      ]
      : [])),
  )), 5, t('faq.empty', 'Nothing found.'));
}

/** Empties the screens of the knowledge base, for whoever signs in next. */
function forgetTheFAQ() {
  forgetTheOpenFAQArticle();
  resetFAQArticleForm();
  $('#faq-article-form-title').textContent = '';
}

/** Wires the search over the articles. */
function wireFAQList() {
  $('#form-faq-search').addEventListener('submit', (e) => {
    e.preventDefault();
    loadFAQArticles().catch((err) => toastFailure(err));
  });
}
