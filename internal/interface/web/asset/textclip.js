'use strict';

/*
 * What goes from a formatted text to the clipboard, and what comes into one from it.
 *
 * A browser copies what it draws: the page's own letters and colours, light ones in
 * the dark look, on the elements around what is selected. So what is copied is put
 * together here - a text of its own, which says its colours in the way any program
 * reads - and what is pasted is read as every other markup is, by formattedText.
 */

/**
 * The part of a text between two places, as a text of its own. Of one line that is
 * its words, unless the line was selected whole, its end with it.
 */
function partBetween(text, from, to) {
  const reached = linesBetween(text, from, to).at(-1);
  const end = reached === to.line ? to : endOf(reached);

  if (from.line === end.line) {
    const kept = from.line.localName === 'pre' || (!from.at && end !== to);
    const line = kept ? from.line.cloneNode(false) : el('p');

    writeRuns(line, cutRuns(runsOf(from.line.cloneNode(true)), from.at, end.at));

    return el('div', {}, line);
  }

  const lines = linesIn(text);
  const copy = el('div', {}, ...text.cloneNode(true).childNodes);
  const [first, last] = [from, end].map(({ line }) => linesIn(copy)[lines.indexOf(line)]);

  writeRuns(last, cutRuns(runsOf(last), 0, end.at));
  writeRuns(first, cutRuns(runsOf(first), from.at));

  // A cell stays where its row does, or the ones beside it would move over.
  for (const node of copy.querySelectorAll('*')) {
    const above = first.compareDocumentPosition(node) & Node.DOCUMENT_POSITION_PRECEDING && !node.contains(first);
    const below = last.compareDocumentPosition(node) & Node.DOCUMENT_POSITION_FOLLOWING && !last.contains(node);
    if (!above && !below) continue;

    if (node.matches('td, th')) node.replaceChildren(blankLine());
    else node.remove();
  }

  let holder = first.parentElement;
  while (!holder.contains(last)) holder = holder.parentElement;

  const block = holder.closest('ul, ol, table');
  const whole = block && !holder.matches('li, td, th, blockquote');

  return el('div', {}, ...(whole ? [block] : holder.childNodes));
}

/**
 * A text as markup for any program: what the page says with a class is said as what it
 * stands for, and a picture by where it is shown from, whole - with the id a text of this
 * page knows it by, see takePictures.
 */
function markupForOthers(part) {
  const named = (node) => node.className.replace(/^(tone|align)-/, '');

  for (const node of part.querySelectorAll('span[class]')) node.style.color = TEXT_TONES[named(node)];
  for (const node of part.querySelectorAll('mark[class]')) node.style.backgroundColor = TEXT_GROUNDS[named(node)];
  for (const node of part.querySelectorAll('[class^="align-"]')) node.style[node.localName === 'img' ? 'float' : 'textAlign'] = named(node);
  for (const node of part.querySelectorAll('td, th')) node.style.border = '1px solid';

  return markupOf(part, (picture) => {
    picture.setAttribute('src', new URL(picture.getAttribute('src'), window.location.href).href);
    picture.removeAttribute('data-chosen');

    return picture;
  });
}

/** A text's words for a program that takes nothing else: a line of a list or a table on the next line, and any other one below an empty one. */
function wordsForOthers(part) {
  const listed = (line) => [...part.children].find((block) => block.matches('ul, ol, table') && block.contains(line));

  return linesIn(part).map((line, i, lines) => {
    const said = wordsOfRuns(runsOf(line)).replaceAll('\u00A0', ' ');
    const goesOn = i && listed(line) && listed(line) === listed(lines[i - 1]);

    return `${i ? (goesOn ? '\n' : '\n\n') : ''}${said}`;
  }).join('');
}

/** The name of a folder among the files in a clipboard, where there is one: some browsers hand it over as a file that holds nothing. */
function folderAmong({ items }) {
  return [...items].map((item) => item.webkitGetAsEntry?.()).find((entry) => entry?.isDirectory)?.name;
}

/**
 * The files in a clipboard, where they are what somebody means by it, with the words for
 * a picture that comes with some. A picture copied on a page comes with markup that only
 * names where it was, and files may come with their names; cells copied from a table come
 * with a picture of them, and there it is the cells that are meant.
 */
function filesMeant({ files }, markup, words) {
  if (!files.length) return { files: [] };

  const { body, images: [picture] } = new DOMParser().parseFromString(markup, 'text/html');
  const said = (markup ? body.textContent : words).trim();
  const names = [...files].map(({ name }) => name).join('\n');

  return { files: said && said !== names ? [] : [...files], said: picture && pictureSaid(picture) };
}

/**
 * What somebody pastes or drops, as a text: as it was formatted, with those of its
 * pictures there are files for, or its words where they come alone. The space at either
 * end of a few copied words is one of them, which markup does not say.
 */
function pastedText(markup, words, pictures) {
  const text = textFrom(words, markup, pictures);
  const lines = linesIn(text);

  if (lines.length && /^[ \u00A0]\S/.test(words)) writeRuns(lines[0], [{ said: ' ', marks: {} }, ...runsOf(lines[0])]);
  if (lines.length && /\S[ \u00A0]$/.test(words)) writeRuns(lines.at(-1), [...runsOf(lines.at(-1)), { said: ' ', marks: {} }]);

  return text;
}
