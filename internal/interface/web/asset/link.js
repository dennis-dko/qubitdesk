'use strict';

/*
 * What a record is linked with: the list of it on the screen of a ticket, a configuration
 * item or a change, and the form that links another.
 */

/**
 * What the ends of a link are to each other, by its type: the target, as the source lists
 * it, and the source, as the target does. The form asks for the first, because the record
 * it stands on is the source of the link it makes.
 */
const LINKED_AS = {
  Normal: { target: () => t('link.normal', 'Normal'), source: () => t('link.normal', 'Normal') },
  ParentChild: { target: () => t('link.child', 'Child'), source: () => t('link.parent', 'Parent') },
  DependsOn: { target: () => t('link.requiredFor', 'Required for'), source: () => t('link.dependsOn', 'Depends on') },
};

/**
 * The kinds of record a link reaches: what one is called and drawn with, how it is searched
 * for and with which right, how what was found is written, and how it is opened - by its
 * address where it has one.
 */
const LINK_KINDS = {
  ticket: {
    word: () => t('entity.ticket', 'Ticket'),
    icon: 'icon-tickets',
    path: '/tickets',
    right: 'tickets:read',
    describe: (ticket) => `${ticket.number} ${ticket.title}`,
    address: (id) => `tickets/${id}`,
  },
  configitem: {
    word: () => t('entity.configitem', 'Configuration item'),
    icon: 'icon-assets',
    path: '/cmdb/items',
    right: 'assets:read',
    describe: (item) => `${item.number} ${item.name}`,
    open: (id) => { switchView('assets'); return openConfigItem(id); },
  },
  change: {
    word: () => t('entity.change', 'Change'),
    icon: 'icon-changes',
    path: '/changes',
    right: 'changes:read',
    describe: (change) => `${change.number} ${change.title}`,
    open: (id) => { switchView('changes'); return openItsmChange(id); },
  },
};

/**
 * Offers a link form only the kinds of record its reader may search for - the
 * right a link to one is made with - and chooses the first of them where the
 * one chosen is not offered, taking what was found of that one with it.
 */
function offerLinkKinds(form) {
  const select = form.elements.object;

  for (const option of select.options) option.hidden = !can(LINK_KINDS[option.value].right);

  if (select.selectedOptions[0]?.hidden) {
    select.value = [...select.options].find((option) => !option.hidden)?.value ?? '';
    forgetLinkChoice(form);
  }
}

/**
 * Draws a record's links into its section: each as the record at its other end, which it
 * opens, and what that one is to this. Where the reader may change this record stand the
 * way to undo a link, and the form that makes one.
 */
async function drawLinks(section, object, id, canChange) {
  const form = section.querySelector('form');
  form.hidden = !canChange;
  offerLinkKinds(form);

  const newest = beginLoad(section);
  const links = (await api(`/links?object=${object}&record=${id}`))?.items ?? [];
  if (!newest()) return;

  section.dataset.object = object;
  section.dataset.record = String(id);

  const table = section.querySelector('table');
  const headings = cellsOf(table.tHead.rows[0]);
  headings.find((heading) => heading.dataset.column === 'undo').hidden = !canChange;

  const rows = links.map((link) => {
    const kind = LINK_KINDS[link.object];

    return el('tr', {}, ...cellsUnder(headings, {
      kind: () => el('td', {}, el('span', { class: 'sign-alone', role: 'img', 'aria-label': kind.word(), title: kind.word() },
        spriteIcon(kind.icon, 'sign'))),
      number: () => el('td', { text: link.number }),
      title: () => el('td', { class: 'text' }, linkToRecord(link)),
      as: () => el('td', { text: LINKED_AS[link.type][link.outward ? 'target' : 'source']() }),
      undo: () => el('td', { class: 'actions' }, el('button', {
        type: 'button',
        class: 'link',
        'data-action': 'undo',
        text: t('link.undo', 'undo'),
        onclick: () => mutate(() => api(`/links/${link.id}?object=${object}&record=${id}`, { method: 'DELETE' }),
          t('msg.unlinked', 'Link undone'), async () => {
            if (listsLinksOf(section, object, id)) await drawLinks(section, object, id, canChange);
          }),
      })),
    }));
  });

  fillTable(table.tBodies[0], rows, headings.length, t('link.none', 'Nothing linked yet.'));
  countOnTheTab(section, links.length);
}

/** Whether a section still lists this record's links: by the time a request is answered another one may be open in it. */
function listsLinksOf(section, object, id) {
  return section.dataset.object === object && section.dataset.record === String(id);
}

/** What a link names, pressed to open it. */
function linkToRecord(link) {
  const kind = LINK_KINDS[link.object];

  return kind.address
    ? el('a', { class: 'link', href: `#${kind.address(link.objectId)}`, text: link.name })
    : el('button', {
      type: 'button',
      class: 'link',
      text: link.name,
      onclick: () => kind.open(link.objectId).catch((err) => toastFailure(err)),
    });
}

/**
 * Empties a record's links with what was asked of them and begun beside them: for a record
 * closed, another one opened or a reader gone.
 */
function forgetLinks(section) {
  const table = section.querySelector('table');
  const form = section.querySelector('form');

  table.tBodies[0].replaceChildren();
  forgetPager(table);
  delete section.dataset.object;
  delete section.dataset.record;
  dropLoads(section);
  countOnTheTab(section, null);

  form.reset();
  forgetLinkChoice(form);
}

/**
 * Puts a link form's choice of record back to nothing, with whatever a search
 * is still bringing for it. What was found is of the kind the form named when
 * it was asked for, and once the form names another, a record chosen from it
 * would link the record of that kind that happens to have its id.
 */
function forgetLinkChoice(form) {
  form.elements.record.replaceChildren(el('option', { value: '', text: '–' }));
  dropLoads(form.elements.record);
}

/**
 * Wires a section's form: a search for the record to link, which fills the choice, what
 * that one is to the record the section shows, and the link made from here.
 */
function wireLinkForm(section) {
  const form = section.querySelector('form');
  const kind = () => form.elements.object.value;
  let pending;

  const offer = async () => {
    const asked = kind();
    const query = new URLSearchParams({ q: form.elements.find.value.trim(), limit: String(SEARCH_OFFERS) });
    const newest = beginLoad(form.elements.record);
    const found = (await api(`${LINK_KINDS[asked].path}?${query}`))?.items ?? [];
    if (!newest()) return;

    form.elements.record.replaceChildren(el('option', { value: '', text: '–' }),
      ...found
        .filter((record) => !listsLinksOf(section, asked, record.id))
        .map((record) => el('option', { value: String(record.id), text: LINK_KINDS[asked].describe(record) })));
  };

  const types = () => fillSelect(form.elements.type, Object.entries(LINKED_AS)
    .map(([type, words]) => ({ value: type, label: words.target() })), { labelKey: 'label', valueKey: 'value' });

  types();
  redrawable(`linkTypes:${section.getAttribute('id')}`, types);

  forgetLinkChoice(form);
  form.elements.find.addEventListener('input', () => {
    clearTimeout(pending);
    pending = setTimeout(() => offer().catch((err) => toastFailure(err)), 250);
  });
  form.elements.object.addEventListener('change', () => {
    forgetLinkChoice(form);
    offer().catch((err) => toastFailure(err));
  });

  form.addEventListener('submit', (e) => {
    e.preventDefault();

    const object = section.dataset.object;
    const id = Number(section.dataset.record);
    const body = {
      sourceObject: object, sourceId: id, targetObject: kind(),
      targetId: Number(form.elements.record.value) || 0, type: form.elements.type.value,
    };

    mutate(() => api('/links', { method: 'POST', body: JSON.stringify(body) }), t('msg.linked', 'Linked'),
      async () => {
        if (!listsLinksOf(section, object, id)) return;

        form.reset();
        types();
        forgetLinkChoice(form);
        await drawLinks(section, object, id, true);
      });
  });
}
