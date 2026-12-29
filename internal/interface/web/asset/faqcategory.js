'use strict';

/*
 * The categories the knowledge base is filed in: how one is named and shown, and the card
 * they are kept on under Settings.
 */

/** The categories of the knowledge base by their ids. */
function faqCategoriesById() {
  return new Map(cache.faqCategories.map((category) => [category.id, category]));
}

/** A category of the knowledge base by the path of the categories above it. */
function faqCategoryPath(id) {
  const byId = faqCategoriesById();
  const category = byId.get(id);

  return category ? queuePath(category, byId) : `#${id}`;
}

/** A category as it is shown: its icon before its path. */
function faqCategoryShown(id) {
  return [iconOf(cache.faqCategories.find((category) => category.id === id)?.icon), faqCategoryPath(id)];
}

/** Draws the categories' card, and its form where nobody is filling it in. */
function drawFAQCategories() {
  fillTable($('#table-faq-category tbody'), cache.faqCategories
    .map((category) => ({ category, path: faqCategoryPath(category.id) }))
    .sort((a, b) => a.path.localeCompare(b.path))
    .map(({ category, path }) => el('tr', { 'data-record': String(category.id) },
      el('td', { class: 'text' }, iconOf(category.icon), path),
      el('td', { class: 'text', text: category.description }),
      el('td', { text: validityWord(category) }),
      el('td', { class: 'actions' },
        el('button', { class: 'link', 'data-action': 'edit', text: t('action.edit', 'edit'), onclick: () => editFAQCategory(category) }),
        deleteButton({
          label: `${t('entity.faqcategory', 'Category')} "${category.name}"`,
          path: `/faq/categories/${category.id}`,
          message: t('msg.faqCategoryDeleted', 'Category deleted'),
          after: loadFAQ,
          things: THINGS.faqCategories,
        })),
    )), 4, t('faq.categoriesEmpty', 'No categories yet.'));

  const form = $('#form-faq-category');
  if (form && !beingEdited(form) && !form.elements.id.value) fillFAQParents(form, null);
}

/** Fills the category form's choice of parent: the top, or any other category. */
function fillFAQParents(form, category) {
  fillSelect(form.elements.parentId,
    cache.faqCategories.filter((other) => other.id !== category?.id)
      .map((other) => ({ value: String(other.id), label: faqCategoryPath(other.id) }))
      .sort((a, b) => a.label.localeCompare(b.label)),
    { placeholder: t('faq.top', 'nothing - at the top'), labelKey: 'label', valueKey: 'value' });
  form.elements.parentId.value = category?.parentId ? String(category.parentId) : '';
}

/** Sends the category form, making a category or correcting one. */
function saveFAQCategory(form) {
  const id = form.elements.id.value;
  const parent = form.elements.parentId.value;
  const body = JSON.stringify({
    name: form.elements.name.value.trim(),
    description: form.elements.description.value.trim(),
    validity: form.elements.validity.value,
    ...form.elements.icon.written(),
    ...(parent ? { parentId: Number(parent) } : { clearParent: true }),
  });

  mutate(
    () => (id ? api(`/faq/categories/${id}`, { method: 'PUT', body }) : api('/faq/categories', { method: 'POST', body })),
    id ? t('msg.faqCategorySaved', 'Category saved') : t('msg.faqCategoryCreated', 'Category created'),
    async () => { resetFAQCategoryForm(); await loadFAQ(); },
  );
}

/** Opens a category in the form, to correct it. */
function editFAQCategory(category) {
  const form = $('#form-faq-category');

  form.elements.id.value = String(category.id);
  form.elements.name.value = category.name;
  form.elements.description.value = category.description;
  form.elements.validity.value = validityOf(category);
  form.elements.icon.write(category.icon);
  fillFAQParents(form, category);

  const heading = $('#faq-category-form-title');
  delete heading.dataset.i18n;
  delete heading.dataset.i18nSource;

  redrawable('faqCategoryFormTitle', () => {
    heading.textContent = t('faq.categoryEdit', 'Edit the category {0}').replace('{0}', category.name);
  });

  swapTheLabel($('#faq-category-submit'), 'action.save', 'Save');
  correctInAWindow(form, resetFAQCategoryForm, $('#faq-category-cancel'));
  form.elements.name.focus();
}

/** Puts the category form back to making a new one. */
function resetFAQCategoryForm() {
  const form = $('#form-faq-category');
  if (!form) return;

  form.reset();
  form.elements.id.value = '';
  fillFAQParents(form, null);

  stopRedrawing('faqCategoryFormTitle');
  swapTheLabel($('#faq-category-form-title'), 'faq.categoryCreate', 'Add a category');
  swapTheLabel($('#faq-category-submit'), 'action.create', 'Create');
  $('#faq-category-cancel').hidden = true;
  closeFormPopup(form);
}

/** Wires the form a category is made with and corrected in. */
function wireFAQCategories() {
  const form = $('#form-faq-category');

  form.addEventListener('submit', (e) => { e.preventDefault(); saveFAQCategory(form); });
  $('#faq-category-cancel').addEventListener('click', resetFAQCategoryForm);
}
