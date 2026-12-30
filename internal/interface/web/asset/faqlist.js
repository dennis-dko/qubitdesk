'use strict';

/*
 * The articles of the knowledge base as a list, with the categories they are filed under
 * beside it.
 */

/** What the list opens with and the numbers beside it count: the articles that are still offered. */
const OFFERED_ARTICLES = 'valid=true';

/** The articles as a list; see AskedList. */
const faqList = new AskedList({
  place: 'faq',
  path: '/faq/articles',
  opensWith: OFFERED_ARTICLES,
  order: 'changed',
  falls: true,
  takes: ['id', 'category', 'valid', 'q', 'sort', 'order'],
  lines: () => faqCategoryLines(),
  by: 'category',
  narrows: {},
  row: (article, headings) => faqArticleRow(article, headings),
  counted: (total) => articlesCounted(total),
  nothing: () => t('faq.none', 'No articles.'),
  read: () => readFAQList(),
});

/** The categories as a tree to pick from; see LaneTree. */
const faqCategoryTree = new LaneTree({
  list: '#faq-picks',
  kept: 'foldedcategories',
  pick: (query) => faqList.pick(query),
  below: () => t('faq.categoriesBelow', 'The categories below {0}'),
  belowEvery: () => t('faq.categoriesBelowEvery', 'The categories below every category'),
  foldEvery: () => t('faq.foldEvery', 'Fold every category away'),
  unfoldEvery: () => t('faq.unfoldEvery', 'Fold every category out'),
});

/**
 * Fills the knowledge base's screens: the list and the article that is open, read again, for
 * whoever reads the articles, and the categories alone for whoever only keeps those.
 */
async function loadFAQ() {
  if (!can('faq:read')) {
    if (can('faqcategories:write')) await readFAQCategories();

    return;
  }

  await readFAQList();

  if (!$('#view-faq-article').hidden && openFAQArticleShown) await openFAQArticle(openFAQArticleShown.id, { keepPlace: true });
}

/** Reads the list as it stands: the page it is on, with the categories beside it. */
function readFAQList() {
  $('#table-faq th.actions').hidden = !can('faq:write');

  return faqList.readPage(readFAQCategories());
}

/**
 * Reads the categories, which a colleague may have added to since, with how many articles are
 * filed under each, and draws them wherever they are shown.
 */
async function readFAQCategories() {
  const newest = beginLoad($('#faq-picks'));
  const [categories, counted] = await Promise.all([
    api('/faq/categories'),
    can('faq:read') ? api(`/faq/articles/breakdown?${OFFERED_ARTICLES}`) : null,
  ]);
  if (!newest()) return;

  cache.faqCategories = categories?.items ?? [];
  cache.faqCounted = counted?.items ?? [];

  drawFAQCategories();
  drawFAQPicks();
}

/** What the list can show by a line beside it: every article, or those of a category and of every one below it. */
function faqCategoryLines() {
  const byId = faqCategoriesById();

  return [
    { asks: OFFERED_ARTICLES, name: t('faq.allCategories', 'All categories') },
    ...cache.faqCategories.map((category) => ({ asks: articlesUnder(category.id), name: queuePath(category, byId) })),
  ];
}

/** What the list is asked for a category's articles by. */
function articlesUnder(id) {
  return `category=${id}&${OFFERED_ARTICLES}`;
}

/**
 * Draws the categories beside the list, each with how many articles stand in it and in those
 * below it. One no longer offered stays while an article is in it, or a category that stays is
 * below it, which would lose its place in the tree otherwise.
 */
function drawFAQPicks() {
  const byId = faqCategoriesById();
  const filed = new Map(cache.faqCounted.map(({ categoryId, count }) => [categoryId, count]));
  const held = new Map();

  for (const category of cache.faqCategories) {
    const count = filed.get(category.id) ?? 0;

    if (category.valid || count) {
      for (const { id } of withThoseAbove(category, byId)) held.set(id, (held.get(id) ?? 0) + count);
    }
  }

  const [every] = faqCategoryLines();
  const beside = (count) => laneCount(count, articlesCounted);

  faqCategoryTree.draw([{ ...every, beside: beside(countedIn(cache.faqCounted)) }], cache.faqCategories
    .filter(({ id }) => held.has(id))
    .sort((a, b) => a.name.localeCompare(b.name))
    .map(({ id, parentId, name, icon }) => ({ id, parentId, name, icon, asks: articlesUnder(id), beside: beside(held.get(id)) })));
  faqList.mark();
}

/** How many articles there are, in words. */
function articlesCounted(total) {
  return total === 1 ? t('faq.countOne', '1 article') : fillIn(t('faq.count', '{0} articles'), [fmtCount(total)]);
}

/** What the list says about an article, by the name of the column; see cellsUnder. */
const FAQ_ARTICLE_CELLS = {
  number: ({ number }) => el('td', { class: 'text', 'data-in-file': faqArticleName(number), text: number }),
  title: ({ id, title }) => el('td', { class: 'text' }, el('a', { class: 'link', href: `#faq/${id}`, text: title })),
  language: ({ language }) => el('td', { class: 'text', text: faqLanguageName(language) }),
  visibility: ({ visibility }) => el('td', { class: 'text', text: faqVisibilityName(visibility) }),
  category: ({ categoryId }) => {
    const { icon, name } = faqCategoriesById().get(categoryId) ?? { name: `#${categoryId}` };
    const path = faqCategoryPath(categoryId);

    return el('td', { class: 'text', title: path, 'data-in-file': path }, iconOf(icon), name);
  },
  changed: ({ updatedAt }) => momentCell(updatedAt),
  changedBy: ({ updatedByName, updatedBy }) => namedOrNobody(whoWrote(updatedByName, updatedBy)),
  actions: (article) => el('td', { class: 'actions' }, ...(can('faq:write') ? whatToDoWithAnArticle(article) : [])),
};

/** The address of the form for an article like one, for whoever may file it under some category. */
const faqArticleCopied = ({ id }) => categoriesToFileUnder().length > 0 && `faq/${id}/copy`;

/** What whoever writes the articles can do with one from its line. */
function whatToDoWithAnArticle(article) {
  const copy = faqArticleCopied(article);

  return [
    el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => correctFAQArticle(article.id) }),
    ...copy ? [copyButton(copy)] : [],
    deleteButton({
      label: faqArticleCalled(article),
      path: `/faq/articles/${article.id}`,
      message: t('msg.faqArticleDeleted', 'Article deleted'),
      after: readFAQList,
      things: THINGS.faqArticles,
    }),
  ];
}

/** One article as a row of the list, opened by a press anywhere on it. One no longer offered stands paler. */
function faqArticleRow(article, headings) {
  const row = el('tr', {
    class: article.valid ? 'opens' : 'opens finished',
    'data-record': String(article.id),
    onclick: (e) => openFromTheRow(e, () => openFAQArticle(article.id)),
  }, ...cellsUnder(headings, FAQ_ARTICLE_CELLS, article));

  row.picks = {
    id: article.id, label: faqArticleCalled(article), changes: can('faq:write') && 'faq', copy: faqArticleCopied(article),
  };

  return row;
}

/** Empties the screens of the knowledge base, for whoever signs in next. */
function forgetTheFAQ() {
  faqList.forget();
  $('#faq-picks').replaceChildren();
  forgetTheOpenFAQArticle();
  resetFAQArticleForm();
  $('#faq-article-form-title').textContent = '';
}
