'use strict';

/*
 * The article of the knowledge base that is open: what it is filed under, who may read it and
 * what it says.
 */

/** Who may read an article, in words, as the server names them. */
const FAQ_VISIBILITY_TITLES = {
  internal: 'the staff alone',
  external: 'customers signed in, and the staff',
  public: 'anybody',
};

/** Who may read an article, in the reader's language. */
function faqVisibilityName(visibility) {
  return t(`faqvisibility.${visibility}`, FAQ_VISIBILITY_TITLES[visibility] ?? visibility);
}

/** The article that is open, as the server last answered it, or none. */
let faqArticleShown = null;

/**
 * Opens an article to read it: what it says, and what it is filed under - the
 * article opened last, as a ticket is; see openTicket.
 */
async function openFAQArticle(id) {
  const newest = beginLoad($('#faq-article'));
  const article = await api(`/faq/articles/${id}`);
  if (!newest() || !article) return;

  faqArticleShown = article;

  const fact = (term, ...value) => [el('dt', { text: term }), el('dd', {}, ...value)];

  $('#faq-article-title').textContent = article.title;
  $('#faq-article-facts').replaceChildren(
    ...fact(t('field.categoryId', 'Category'), ...faqCategoryShown(article.categoryId)),
    ...fact(t('field.visibility', 'Who may read it'), faqVisibilityName(article.visibility)),
    ...(article.language ? fact(t('field.language', 'Language'), LANGUAGES[article.language] ?? article.language) : []),
    ...(article.keywords ? fact(t('field.keywords', 'Keywords'), article.keywords) : []),
    ...fact(t('faq.updated', 'Written'),
      `${fmtMoment(article.updatedAt)}${article.updatedByName ? ` – ${article.updatedByName}` : ''}`),
  );
  showText($('#faq-article-body'), article.body, article.bodyHtml);
  $('#faq-article').hidden = false;
  $('#faq-article').scrollIntoView({ block: 'start', behavior: 'smooth' });
}

/** Puts the open article away, with the window it is read in over a ticket and with an open of one still on its way. */
function closeFAQArticle() {
  dropLoads($('#faq-article'));
  closeFormPopup($('#faq-article'));
  faqArticleShown = null;
  $('#faq-article').hidden = true;
  $('#faq-article-insert').hidden = true;
  $('#faq-article-title').textContent = '';
  $('#faq-article-facts').replaceChildren();
  $('#faq-article-body').textContent = '';
}

/** Wires what can be done with the open article. */
function wireOpenFAQArticle() {
  $('#faq-article-close').addEventListener('click', closeFAQArticle);
  $('#faq-article-edit').addEventListener('click', () => { if (faqArticleShown) editFAQArticle(faqArticleShown); });
}
