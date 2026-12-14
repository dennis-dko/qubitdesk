'use strict';

/**
 * Renders /openapi.json as a readable reference.
 *
 * Written by hand rather than vendoring Swagger UI: the Content-Security-Policy
 * forbids external scripts, and shipping a megabyte of third-party assets would
 * work against the single-binary goal. The specification itself is standard
 * OpenAPI, so anyone preferring Swagger UI can load /openapi.json into it.
 *
 * Each operation stands beside a request that can be pasted as it is - curl
 * against this installation, with the body the specification gives as its
 * example - so what a body may hold and what one looks like are read side by
 * side rather than put together from a table. The examples are the
 * specification's own, held to the fields it describes by a test, so the page
 * makes none up.
 *
 * English only, and deliberately - this is the one page in the application that
 * does not go through t(). Everything on it that carries meaning comes out of
 * /openapi.json: the route paths, the parameter and JSON field names, and the
 * descriptions, all of which are English and none of which can be translated
 * from here. Translating the labels around them - "Parameters",
 * "Responses", "Copy" - would produce a German frame around an English page,
 * which reads as an unfinished translation rather than a finished one.
 *
 * So api-docs.html declares lang="en" and means it, while the application's own
 * documentElement.lang is kept in step with the reader's choice by app.js. Note
 * that the i18n tests read only / and /app.js, so nothing here would report a
 * half-translated version of this page: the decision is the guard.
 */

const $ = (sel, root = document) => root.querySelector(sel);

/** Builds an element; text always goes through textContent. */
function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key === 'class') node.className = value;
    else if (key === 'text') node.textContent = value;
    else if (value !== null && value !== undefined) node.setAttribute(key, value);
  }
  for (const child of children) {
    if (child !== null && child !== undefined) node.append(child);
  }
  return node;
}

/**
 * A description from the specification, drawn the way it is written.
 *
 * The descriptions are CommonMark, as OpenAPI allows, so Swagger UI and Postman
 * draw them - and fifty-odd use the two forms that matter on this page: `code`
 * for a field, a header or a path, and **bold** for the word a sentence turns
 * on. Through textContent they arrived as backticks and asterisks. Those two
 * forms become elements; everything else stays text, and nothing is ever parsed
 * as HTML.
 */
function prose(text) {
  const out = document.createDocumentFragment();

  for (const part of String(text).split(/(`[^`]+`|\*\*[^*]+\*\*)/)) {
    if (part.length > 2 && part.startsWith('`') && part.endsWith('`')) {
      out.append(el('code', { text: part.slice(1, -1) }));
    } else if (part.length > 4 && part.startsWith('**') && part.endsWith('**')) {
      out.append(el('strong', { text: part.slice(2, -2) }));
    } else if (part) {
      out.append(part);
    }
  }

  return out;
}

/**
 * A description of several paragraphs, separated as the specification writes
 * them, by a blank line.
 */
function paragraphs(text) {
  const out = document.createDocumentFragment();

  for (const part of String(text).split(/\n\s*\n/)) {
    if (part.trim()) out.append(el('p', {}, prose(part.trim())));
  }

  return out;
}

const METHODS = ['get', 'post', 'put', 'patch', 'delete'];

/**
 * The token every example sends, as a shell variable: set once, it makes every
 * request on the page one that can be pasted as it stands.
 */
const TOKEN = '$TIMEPULSE_TOKEN';

/** Where the clipboard is out of reach, the keys that copy what is selected. */
const COPY_KEYS = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘C' : 'Ctrl+C';

async function render() {
  const spec = await (await fetch('/openapi.json')).json();
  const schemas = spec.components?.schemas ?? {};

  document.title = spec.info.title;
  $('#doc-title').textContent = spec.info.title;
  $('#doc-description').replaceChildren(paragraphs(spec.info.description ?? ''));

  if (spec.info.version) {
    $('#doc-version').textContent = `v${spec.info.version}`;
    $('#doc-version').hidden = false;
  }

  const body = $('#doc-body');
  const index = $('#doc-index');
  const base = spec.servers?.[0]?.url ?? '';

  body.append(startCard(base), securityCard(spec));
  index.append(indexGroup('Overview', null,
    indexLink('#start', null, 'Getting started'), indexLink('#authentication', null, 'Authentication')));

  // Group the operations by tag so related endpoints stay together.
  const byTag = new Map();

  for (const [path, item] of Object.entries(spec.paths)) {
    for (const method of METHODS) {
      const operation = item[method];
      if (!operation) continue;

      const tag = operation.tags?.[0] ?? 'other';
      if (!byTag.has(tag)) byTag.set(tag, []);

      // Path-level parameters apply to every operation underneath.
      const parameters = [...(item.parameters ?? []), ...(operation.parameters ?? [])];
      byTag.get(tag).push({ path, method, operation, parameters, tag });
    }
  }

  // Follow the declared tag order, then anything left over.
  const order = [...(spec.tags ?? []).map((t) => t.name), ...byTag.keys()];
  const seen = new Set();

  for (const tag of order) {
    if (seen.has(tag) || !byTag.has(tag)) continue;
    seen.add(tag);

    const meta = (spec.tags ?? []).find((t) => t.name === tag);
    const section = el('section', { class: 'docs-tag', id: `tag-${slug(tag)}` }, el('h2', { text: tag }));

    if (meta?.description) section.append(el('p', { class: 'muted' }, prose(meta.description)));

    const links = [];

    for (const entry of byTag.get(tag)) {
      const block = operationBlock(base, entry, schemas);

      section.append(block);
      links.push(indexLink(`#${block.id}`, entry.method, entry.path));
    }

    body.append(section);
    index.append(indexGroup(tag, tag, ...links));
  }

  wireFilter();
  wireIndexToggle();
  followTheReader();

  // An address naming an operation was opened before there was one to land on.
  if (location.hash) document.getElementById(decodeURIComponent(location.hash.slice(1)))?.scrollIntoView();
}

const slug = (text) => text.replace(/[^A-Za-z0-9]+/g, '-').replace(/^-|-$/g, '').toLowerCase();

/**
 * How the first request is made, and the shape every answer comes in: said once
 * here rather than on each operation.
 */
function startCard(base) {
  const card = el('section', { class: 'card docs-start', id: 'start' }, el('h2', { text: 'Getting started' }));

  card.append(el('p', {}, prose('Make a personal token in the application, under **My account** on the '
    + '**API** tab, and keep it in a shell variable: every request on this page sends it from there.')));
  card.append(codeBlock('Shell', `export TIMEPULSE_TOKEN='your token'\n\ncurl '${location.origin}${base}/me' \\\n`
    + `  -H "Authorization: Bearer ${TOKEN}"`));
  card.append(el('p', {}, prose('Every answer is JSON. What was asked for comes under `data`, and a refusal '
    + 'under `error`: a `code` to tell refusals apart by, which the interface translates, the English `message` '
    + 'beside it, and for some the `values` the message names - a day, a limit.')));
  card.append(el('div', { class: 'docs-pair' },
    codeBlock('Answer', JSON.stringify({ data: { id: 42, name: 'Website relaunch', status: 'active' } }, null, 2), true),
    codeBlock('Refusal', JSON.stringify({
      error: { code: 'changedMeanwhile', message: 'this was saved somewhere else after it was read' },
    }, null, 2), true)));

  return card;
}

function operationBlock(base, { path, method, operation, parameters, tag }, schemas) {
  const block = el('article', { class: 'op', id: `op-${method}-${slug(path)}` });
  const isPublic = Array.isArray(operation.security) && operation.security.length === 0;

  // What the filter looks through.
  block.dataset.find = `${method} ${base}${path} ${operation.summary ?? ''} ${tag}`.toLowerCase();

  // An operation with `security: []` overrides the global requirement, which
  // is how the public endpoints are marked.
  block.append(el('div', { class: 'op-head' },
    el('span', { class: `method method-${method}`, text: method.toUpperCase() }),
    el('code', { class: 'op-path', text: base + path }),
    isPublic ? el('span', { class: 'op-public', text: 'No authentication required' }) : null,
  ));

  if (operation.summary) block.append(el('p', { class: 'op-summary', text: operation.summary }));

  const doc = el('div', { class: 'op-doc' });

  if (operation.description) {
    doc.append(el('div', { class: 'op-description' }, paragraphs(operation.description)));
  }

  if (parameters.length) {
    doc.append(el('h3', { text: 'Parameters' }));
    doc.append(table(['Name', 'In', 'Type', 'Description'], parameters.map((p) => [
      p.name,
      p.in,
      typeCell(p.schema ?? {}, schemas, p.required),
      described({ ...resolved(p.schema ?? {}, schemas), description: p.description }),
    ])));
  }

  // A form is said as one, because its values travel as text and a file among them.
  const [media, content] = Object.entries(operation.requestBody?.content ?? {})[0] ?? [];

  if (content?.schema) {
    doc.append(el('h3', { text: media === 'application/json' ? 'Request body' : `Request body (${media})` }));
    doc.append(table(['Field', 'Type', 'Description'], fieldRows(content.schema, schemas)));

    if (!operation.requestBody.required) {
      doc.append(el('p', { class: 'muted', text: 'The body may be left out.' }));
    }
  }

  doc.append(el('h3', { text: 'Responses' }));
  doc.append(table(
    ['Status', 'Description'],
    Object.entries(operation.responses ?? {}).map(([code, r]) => [
      el('span', { class: `docs-status docs-status-${code[0]}xx`, text: code }),
      r.description ?? '',
    ]),
  ));

  const examples = el('div', { class: 'op-examples' },
    codeBlock('Request', curlFor(base, path, method, isPublic, parameters, media, content, schemas)));

  if (media === 'application/json' && content?.example !== undefined) {
    examples.append(codeBlock('Body', JSON.stringify(content.example, null, 2), true));
  }

  block.append(el('div', { class: 'op-grid' }, doc, examples));

  return block;
}

/**
 * The operation as curl sends it to this installation: its address, the token
 * where one is needed, and the example body - as JSON, or as the form an upload
 * travels as. A value the reader has to fill in stays in braces, as the path
 * writes it.
 */
function curlFor(base, path, method, isPublic, parameters, media, content, schemas) {
  const query = parameters.filter((p) => p.in === 'query' && p.required).map((p) => `${p.name}={${p.name}}`);
  const address = `${location.origin}${base}${path}${query.length ? `?${query.join('&')}` : ''}`;
  const lines = [method === 'get' ? `curl '${address}'` : `curl -X ${method.toUpperCase()} '${address}'`];

  if (!isPublic) lines.push(`-H "Authorization: Bearer ${TOKEN}"`);

  for (const p of parameters.filter((each) => each.in === 'header' && each.required)) {
    lines.push(`-H '${p.name}: {${p.name}}'`);
  }

  const example = content?.example;

  if (example !== undefined && media === 'multipart/form-data') {
    const fields = resolved(content.schema, schemas)?.properties ?? {};

    for (const [name, value] of Object.entries(example)) {
      const file = resolved(fields[name] ?? {}, schemas)?.format === 'binary';

      lines.push(`-F '${name}=${file ? '@' : ''}${quoted(String(value))}'`);
    }
  } else if (example !== undefined) {
    lines.push(`-H 'Content-Type: application/json'`);
    lines.push(`-d '${quoted(JSON.stringify(example, null, 2)).replaceAll('\n', '\n  ')}'`);
  }

  return lines.join(' \\\n  ');
}

/** Text that is to stand inside single quotes in a shell. */
const quoted = (text) => text.replaceAll("'", "'\\''");

/** Follows a reference to the document's schemas, as far as it leads. */
function resolved(schema, schemas) {
  let out = schema;

  for (let hops = 0; out?.$ref && hops < 5; hops++) out = schemas[refName(out.$ref)];

  return out;
}

const refName = (ref) => ref.split('/').pop();

/**
 * The rows of a body's fields: every one at the top, and the fields of an
 * object inside it under its name - `crop.x`, `sections[].heading` - two levels
 * down, which is as deep as any body here goes.
 */
function fieldRows(schema, schemas, prefix = '', depth = 0) {
  const object = resolved(schema, schemas);
  const required = new Set(object?.required ?? []);
  const rows = [];

  for (const [name, raw] of Object.entries(object?.properties ?? {})) {
    const field = resolved(raw, schemas) ?? {};

    rows.push([
      prefix ? el('span', {}, el('span', { class: 'field-parent', text: prefix }), name) : name,
      typeCell(raw, schemas, required.has(name)),
      described(field),
    ]);

    const inner = field.type === 'array' ? resolved(field.items, schemas) : field;
    const map = inner?.properties ? null : resolved(inner?.additionalProperties, schemas);
    const nested = inner?.properties ? inner : map;

    if (nested?.properties && depth < 2) {
      const joint = field.type === 'array' ? '[].' : map ? '.*.' : '.';

      rows.push(...fieldRows(nested, schemas, `${prefix}${name}${joint}`, depth + 1));
    }
  }

  return rows;
}

/** What kind of value a field takes, and whether it has to be sent. */
function typeCell(raw, schemas, required) {
  return el('span', { class: 'docs-type' }, typeOf(raw, schemas),
    required ? el('span', { class: 'docs-required', text: 'required' }) : null);
}

function typeOf(raw, schemas) {
  const schema = resolved(raw, schemas) ?? {};
  let type = schema.type ?? 'any';

  if (type === 'array') type = `array of ${typeOf(schema.items ?? {}, schemas)}`;
  if (schema.format) type += ` (${schema.format})`;
  if (schema.nullable) type += ' or null';

  return type;
}

/** A field's description, with the values it takes said after it. */
function described(schema) {
  const out = document.createDocumentFragment();

  if (schema.description) out.append(prose(schema.description));

  const limits = limitsOf(schema);
  if (limits) out.append(el('span', { class: 'field-note', text: limits }));

  if (schema.enum) {
    const values = el('span', { class: 'field-note' }, 'One of ');

    schema.enum.forEach((value, at) => {
      if (at) values.append(', ');
      values.append(el('code', { text: value === '' ? '""' : String(value) }));
    });

    out.append(values);
  }

  return out;
}

/** The bounds the specification sets on a value, in words. */
function limitsOf(schema) {
  const { minimum: low, maximum: high, minLength, maxLength, minItems, maxItems } = schema;
  const above = schema.exclusiveMinimum ? 'More than' : 'At least';

  if (low !== undefined && high !== undefined) {
    return schema.exclusiveMinimum ? `More than ${low}, at most ${high}.` : `From ${low} to ${high}.`;
  }

  if (low !== undefined) return `${above} ${low}.`;
  if (high !== undefined) return `At most ${high}.`;

  if (minLength !== undefined && minLength === maxLength) return `Exactly ${minLength} characters.`;
  if (minLength !== undefined && maxLength !== undefined) return `${minLength} to ${maxLength} characters.`;
  if (maxLength !== undefined) return `At most ${maxLength} characters.`;

  if (minItems !== undefined && minItems === maxItems) return `Exactly ${minItems} items.`;
  if (maxItems !== undefined) return `At most ${maxItems} items.`;

  return '';
}

function table(headers, rows) {
  const wrap = el('div', { class: 'table-wrap' });
  const head = el('tr', {}, ...headers.map((h) => el('th', { text: h })));
  const bodyRows = rows.length
    ? rows.map((cells) => el('tr', {}, ...cells.map((c) => el('td', {}, typeof c === 'string' ? prose(c) : c))))
    : [el('tr', {}, el('td', { class: 'empty', colspan: headers.length, text: 'none' }))];

  wrap.append(el('table', {}, el('thead', {}, head), el('tbody', {}, ...bodyRows)));

  return wrap;
}

/**
 * A block of code under a bar naming it, with a button that copies it.
 *
 * JSON is coloured by what each part of it is - a name, a text, a number, a yes
 * or no - which is how a body is read at a glance; a command stays as it is.
 */
function codeBlock(label, text, json = false) {
  const pre = el('pre', {}, el('code', {}, json ? coloured(text) : text));
  const copy = el('button', { type: 'button', class: 'link-button docs-copy', text: 'Copy' });

  copy.addEventListener('click', () => copyOut(copy, pre, text));

  return el('div', { class: 'docs-code' }, el('div', { class: 'docs-code-head' }, el('span', { text: label }), copy), pre);
}

/** JSON as text, with each name, string, number and literal in a span of its kind. */
function coloured(text) {
  const out = document.createDocumentFragment();
  const token = /("(?:\\.|[^"\\])*")(\s*:)?|\b(?:true|false|null)\b|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g;
  let last = 0;

  for (const match of text.matchAll(token)) {
    out.append(text.slice(last, match.index));

    if (match[1]) {
      out.append(el('span', { class: match[2] ? 'tok-key' : 'tok-string', text: match[1] }));
      if (match[2]) out.append(match[2]);
    } else {
      out.append(el('span', { class: /\d/.test(match[0]) ? 'tok-number' : 'tok-literal', text: match[0] }));
    }

    last = match.index + match[0].length;
  }

  out.append(text.slice(last));

  return out;
}

/**
 * Copies a block, or where the browser keeps the clipboard from this page -
 * it does over plain HTTP anywhere but this machine - selects it, and says
 * which keys copy it then.
 */
async function copyOut(button, pre, text) {
  try {
    await navigator.clipboard.writeText(text);
    button.textContent = 'Copied';
  } catch {
    const range = document.createRange();

    range.selectNodeContents(pre);
    getSelection().removeAllRanges();
    getSelection().addRange(range);
    button.textContent = `Selected - press ${COPY_KEYS}`;
  }

  setTimeout(() => { button.textContent = 'Copy'; }, 2500);
}

/** A group of the index: a heading, and its links. A tag's group names the tag. */
function indexGroup(title, tag, ...links) {
  const group = el('div', { class: 'index-group' }, el('p', { class: 'index-title', text: title }), ...links);

  if (tag) group.dataset.tag = tag;

  return group;
}

function indexLink(href, method, label) {
  return el('a', { class: 'index-link', href },
    method ? el('span', { class: `method method-${method}`, text: method.toUpperCase() }) : null,
    el('span', { class: 'index-label', text: label }));
}

/**
 * Narrows the page to the operations whose method, path, summary or tag holds
 * what is typed - the operations themselves as well as the index, so a reader
 * on a telephone finds one without opening the index at all.
 */
function wireFilter() {
  const field = $('#doc-filter');

  field.addEventListener('input', () => {
    const wanted = field.value.trim().toLowerCase();
    let shown = 0;

    for (const block of document.querySelectorAll('.op')) {
      const hit = !wanted || block.dataset.find.includes(wanted);

      block.hidden = !hit;
      $(`.index-link[href="#${block.id}"]`).hidden = !hit;
      if (hit) shown++;
    }

    for (const section of document.querySelectorAll('.docs-tag')) {
      section.hidden = !section.querySelector('.op:not([hidden])');
    }

    for (const group of document.querySelectorAll('.index-group[data-tag]')) {
      group.hidden = !group.querySelector('.index-link:not([hidden])');
    }

    $('#doc-none').hidden = shown > 0;
  });
}

/** On a narrow screen the index folds away above the page, and closes once a link in it is followed. */
function wireIndexToggle() {
  const toggle = $('#doc-index-toggle');
  const index = $('#doc-index');
  const open = (opened) => {
    index.classList.toggle('open', opened);
    toggle.setAttribute('aria-expanded', String(opened));
  };

  toggle.addEventListener('click', () => open(!index.classList.contains('open')));
  index.addEventListener('click', (event) => {
    if (event.target.closest('a')) open(false);
  });
}

/** Marks in the index the part of the page being read, so a long page says where its reader is. */
function followTheReader() {
  const side = $('.docs-side');
  const links = new Map([...document.querySelectorAll('.index-link')]
    .map((link) => [link.getAttribute('href').slice(1), link]));

  const observer = new IntersectionObserver((entries) => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;

      for (const link of links.values()) link.removeAttribute('aria-current');

      const link = links.get(entry.target.id);
      if (!link) continue;

      link.setAttribute('aria-current', 'true');
      keepInSight(side, link);
    }
  }, { rootMargin: '0px 0px -75% 0px' });

  for (const part of document.querySelectorAll('.op, #start, #authentication')) observer.observe(part);
}

/**
 * Scrolls the index so the part being read stays in it: a mark below the
 * index's edge says nothing. Only the index's own box moves, never the page,
 * and only while the index stands beside the page - folded above it on a
 * narrow screen, keeping a link in sight would carry the reader back up to it.
 */
function keepInSight(side, link) {
  if (getComputedStyle(side).position !== 'sticky') return;

  const box = side.getBoundingClientRect();
  const at = link.getBoundingClientRect();
  const room = 48;

  if (at.top < box.top + room) {
    side.scrollTop -= box.top + room - at.top;
  } else if (at.bottom > box.bottom - room) {
    side.scrollTop += at.bottom - box.bottom + room;
  }
}

function securityCard(spec) {
  const card = el('section', { class: 'card', id: 'authentication' }, el('h2', { text: 'Authentication' }));

  const schemes = spec.components?.securitySchemes ?? {};

  card.append(table(
    ['Scheme', 'Type', 'Sent as', 'Description'],
    Object.entries(schemes).map(([name, s]) => [
      name,
      s.type,
      s.scheme === 'bearer' ? 'Authorization: Bearer <token>' : `${s.in}: ${s.name ?? ''}`,
      s.description ?? '',
    ]),
  ));

  return card;
}

/**
 * Back to the application, in the tab this reference was opened from.
 *
 * The reference opens in a tab of its own from the token card, and "Back to the
 * application" loaded the application again in that tab - two of it open, the one
 * somebody came from still waiting where they had left it. Opened from there, this
 * tab has the application as its opener, which the link keeps on purpose, so going
 * back closes this tab and the browser returns to that one as it was.
 *
 * Anything else is the link it always was: a reference opened from a bookmark or
 * a typed address, an opener since closed or on another site, a browser that will
 * not close the tab, and a press that asks for a new tab or window.
 */
function wireBackLink() {
  const back = $('#doc-back');
  if (!back) return;

  back.addEventListener('click', (event) => {
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;

    let opener = null;

    try {
      if (window.opener && !window.opener.closed
        && window.opener.location.origin === window.location.origin) {
        opener = window.opener;
      }
    } catch {
      // A page of another origin now, which is not the application.
    }

    if (!opener) return;

    event.preventDefault();
    opener.focus();
    window.close();

    if (!window.closed) window.location.assign(back.href);
  });
}

// At once rather than on DOMContentLoaded: the link is above this script in the
// page, and a press before the reference has rendered still means the same thing.
wireBackLink();

document.addEventListener('DOMContentLoaded', () => {
  render().catch((err) => {
    $('#doc-body').append(el('div', { class: 'card' },
      el('p', { class: 'minus', text: `Could not load the specification: ${err.message}` })));
  });
});
