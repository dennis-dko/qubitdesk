'use strict';

/*
 * The article of the knowledge base that is open: opening one and putting it away, and what its
 * screen says of it.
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

/** The language an article is written in, by its own name for itself. */
function faqLanguageName(language) {
  return language ? LANGUAGES[language] ?? language : t('faq.everyLanguage', 'every language');
}

/** An article's number, behind the installation's own word for one. */
function faqArticleName(number) {
  return `${configValue('FAQ::Hook') ?? ''}${number}`;
}

/** What an article is called wherever it stands alone: its number, and its title. */
function faqArticleCalled({ number, title }) {
  return `${faqArticleName(number)} – ${title}`;
}

/** The article that is open, as the server last answered it, or nobody. */
let openFAQArticleShown = null;

/**
 * Shows what an address names under the knowledge base: an article by its id, with "/edit" behind
 * that the form that corrects it and with "/copy" the form for one like it; and the form for
 * another as "new".
 */
async function showFAQArticleAt(record, how) {
  const [, id, part] = record.match(/^(\d+)(?:\/(edit|copy))?$/) ?? [];

  if (part === 'edit') await correctFAQArticle(id, how);
  else if (part === 'copy' || record === 'new') await beginAnFAQArticle({ ...how, copied: id });
  else if (id) await openFAQArticle(id, how);
  else showNothingAt('faq', how);
}

/** Opens an article on its own screen: what it is, and what it says; see readRecord and showRecord for how. */
async function openFAQArticle(id, how) {
  const article = await readRecord('faq', Number(id), () => api(`/faq/articles/${id}`), how);
  if (!article) return;

  openFAQArticleShown = article;

  $('#faq-article-heading').textContent = faqArticleCalled(article);
  $('#faq-article-facts').replaceChildren(
    whatAnArticleIs(article),
    factGroup(t('record.createdAndChanged', 'Created and changed'), [
      recordFact(t('record.created', 'Created'), fmtMoment(article.createdAt)),
      recordFact(t('record.changed', 'Changed'), fmtMoment(article.updatedAt)),
      recordFact(t('record.changedBy', 'Changed by'), whoWrote(article.updatedByName, article.updatedBy)),
    ]),
  );
  showText($('#faq-article-body'), article.body, article.bodyHtml);
  $('#faq-article-copy').hidden = !categoriesToFileUnder().length;
  nameTheTab();

  $('#faq-article-detail').hidden = false;
  showRecord('faq', article.id, how);
}

/** What an article is, whether it is read on its own screen or over a ticket. */
function whatAnArticleIs(article) {
  return factGroup(t('record.summary', 'Summary'), [
    recordFact(t('field.categoryId', 'Category'), ...faqCategoryShown(article.categoryId)),
    recordFact(t('field.visibility', 'Who may read it'), faqVisibilityName(article.visibility)),
    recordFact(t('field.language', 'Language'), faqLanguageName(article.language)),
    recordFact(t('field.keywords', 'Keywords'), article.keywords),
    recordFact(t('field.validity', 'Validity'), validityWord(article)),
  ]);
}

/** Deletes the open article, once that was asked, and goes to the list it is gone from. */
function deleteOpenFAQArticle() {
  const { id } = openFAQArticleShown;

  return removeAfterConfirm(faqArticleCalled(openFAQArticleShown), `/faq/articles/${id}`,
    t('msg.faqArticleDeleted', 'Article deleted'), async () => {
      if (!leaveTheDeleted('faq', id)) await readFAQList();
    });
}

/** Forgets which article is open and empties its screen, with an open still on its way; see forgetTheOpenTicket. */
function forgetTheOpenFAQArticle() {
  openFAQArticleShown = null;
  giveUpTheRecord('faq');

  $('#faq-article-detail').hidden = true;
  for (const part of ['heading', 'facts', 'body']) $(`#faq-article-${part}`).replaceChildren();
}

/** Wires what can be done with the open article. */
function wireOpenFAQArticle() {
  $('#faq-article-edit').addEventListener('click', () => correctFAQArticle(openFAQArticleShown.id));
  $('#faq-article-copy').addEventListener('click', () => beginAnFAQArticle({ copied: openFAQArticleShown.id }));
  $('#faq-article-delete').addEventListener('click', deleteOpenFAQArticle);
}
