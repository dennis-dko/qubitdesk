'use strict';

/*
 * A picture in a formatted text: a file the text came with, standing among the words
 * by the id it goes by, and what stands there for one the text has no file for.
 *
 * In markup it is an img whose address is that id, cid:... On the page the id is in
 * its data-cid, and its address is where the page shows it from, which is not the
 * text's to say: one at an address of its own would tell whoever owns that address
 * who has read the text, when and from where.
 *
 * What a text has files for is handed around as a map by those ids, with where each
 * is shown from (address) and what its file is called (name). One that somebody puts
 * into a text is held in its address itself, as a data: one, until the text is sent.
 */

/** The sign a picture is among those of its line; see runsOf. */
const PICTURE_SIGN = '\uFFFC';

/**
 * What the pictures a text can show begin with, by their types. The server keeps one in a
 * text by the same signs (imaging.TypeOf), whatever its file is called, and no other: a
 * drawing is a page, which can carry a script.
 */
const PICTURE_STARTS = {
  'image/png': /^\x89PNG\r\n\x1A\n/,
  'image/jpeg': /^\xFF\xD8\xFF/,
  'image/gif': /^GIF8[79]a/,
  'image/webp': /^RIFF[^]{4}WEBPVP/,
  'image/bmp': /^BM/,
};

/** The pictures somebody has put into the texts of this page, by their ids: a draft names its own by these alone. */
const picturesPutIn = new Map();

/** How much is kept of them, in signs of their addresses. */
const PICTURES_KEPT = 64 * 1024 * 1024;

/** The pictures that were copied last on this page, by their ids; see takePictures. */
const picturesCopied = new Map();

/** The id a message calls one of its files by, without the brackets a header has around it, or nothing where no header could carry it. */
function contentID(written) {
  const id = written.trim().replace(/^</, '').replace(/>$/, '').trim();

  return /^[!-~]{1,255}$/.test(id) && !/["<>]/.test(id) ? id : '';
}

/** The id an element shows its picture by, or nothing for one at any other address. */
function pictureID(node) {
  const [, id = ''] = /^cid:(.*)$/is.exec(node.getAttribute('src')?.trim()) ?? [];

  try {
    return contentID(decodeURIComponent(id));
  } catch {
    return contentID(id);
  }
}

/** What a picture shows, said in words, where its author wrote any. */
function pictureSaid(node) {
  return (node.getAttribute('alt') ?? '').replace(NOT_TEXT, '').trim().replace(/\s+/g, ' ');
}

/** The words that stand for a picture where there is none, in brackets: they are about something that is not there. */
function pictureWords(node) {
  const said = pictureSaid(node);

  return said && `[${said}]`;
}

/** A width in pixels, as an attribute or a style writes one, or nothing where it is something else, or wider than a text is anywhere. */
function pixelsOf(written) {
  const [, pixels = 0] = /^(\d{1,4})(?:\.\d+)?(?:px)?$/i.exec(written?.trim()) ?? [];

  return pixels <= 2000 ? Number(pixels) : 0;
}

/** The picture an element shows as a text holds it, or nothing where the text has no file for it. One nobody described is described by the name of its file. */
function pictureFrom(node, pictures) {
  const id = pictureID(node);
  const file = id && pictures.get(id);
  if (!file) return null;

  const style = styleOf(node);
  const classes = [...node.classList].filter((name) => name.startsWith('align-')).map((name) => name.slice('align-'.length));
  const side = [node.getAttribute('align')?.toLowerCase(), ...classes, style.float].findLast((name) => name === 'left' || name === 'right');
  const picture = pictureShown(id, file, pictureSaid(node));

  widenPicture(picture, pixelsOf(style.width) || pixelsOf(node.getAttribute('width')));
  wrapPicture(picture, side);

  return picture;
}

/**
 * A picture as a text shows it, with the words for it or, where nobody wrote any, its
 * file's name. It is loaded once it comes into sight: a ticket's articles are drawn
 * folded, and few of them are opened.
 */
function pictureShown(id, { address, name }, said) {
  return el('img', { 'data-cid': id, loading: 'lazy', src: address, alt: said || (name ?? '') });
}

/** Draws a picture so many pixels wide, or with none as wide as it is. */
function widenPicture(picture, pixels) {
  if (pixels) picture.setAttribute('width', pixels);
  else picture.removeAttribute('width');
}

/** Has the words go on beside a picture, which stands at the left or the right of them then, or with no side has it stand among them. */
function wrapPicture(picture, side) {
  if (side) picture.className = `align-${side}`;
  else picture.removeAttribute('class');
}

/** Whether words go on beside a picture of a text. */
function isWrapped(text) {
  return Boolean(text.querySelector('img[class]'));
}

/**
 * Has every picture of a text stand among its words, and answers what has them stand as they
 * did. It is for what a browser does in between, to which one that floats is a block of its
 * own: it neither goes past it nor deletes it, and as it writes beside one it takes the spaces
 * there away. The box is asked for because a browser may go by the look it has worked out last.
 */
function standAmong(text) {
  text.toggleAttribute('data-among', true);
  text.getBoundingClientRect();

  return () => text.removeAttribute('data-among');
}

/** The pictures among some elements, as pictureFrom is handed them. */
function picturesAmong(elements) {
  return elements.map((picture) => [picture.dataset.cid, { address: picture.getAttribute('src'), name: picture.alt }]);
}

/** The pictures a text shows, as pictureFrom is handed them. */
function picturesShownIn(text) {
  return picturesAmong([...text.querySelectorAll('img')]);
}

/** The type of a picture by what its content, in base64, begins with, or nothing where a text cannot show it. */
function pictureType(content = '') {
  try {
    const signs = atob(content.slice(0, 24));

    return Object.keys(PICTURE_STARTS).find((type) => PICTURE_STARTS[type].test(signs)) ?? '';
  } catch {
    return '';
  }
}

/**
 * Takes a picture in under an id no message has for one of its own, and answers both. The
 * page keeps it for a draft that is put back, until those that came later are too much to
 * keep it beside.
 */
function pictureTaken(name, address) {
  const id = `picture-${Array.from(crypto.getRandomValues(new Uint32Array(4)), (part) => part.toString(36)).join('')}@qubitdesk`;
  const picture = { name, address };
  let kept = 0;

  picturesPutIn.set(id, picture);

  for (const [each, { address: held }] of [...picturesPutIn].reverse()) {
    kept += held.length;
    if (kept > PICTURES_KEPT && each !== id) picturesPutIn.delete(each);
  }

  return [id, picture];
}

/** A file as a picture taken in, or null where a text cannot show what is in it, whatever it is called. */
async function pictureRead(file) {
  const [, start] = (await dataURLOf(file.slice(0, 18), file.name)).split(',');
  const type = pictureType(start);
  if (!type) return null;

  const shown = new Image();
  shown.src = await dataURLOf(new Blob([file], { type }), file.name);

  try {
    await shown.decode();
  } catch {
    return null;
  }

  return pictureTaken(file.name, shown.src);
}

/** The address of a picture that some markup holds within itself, by the type its first signs say, or nothing where it holds none a text can show. */
function pictureWithin(written) {
  if (!/^data:[^,]*;base64,/i.test(written.slice(0, 100))) return '';

  const content = written.slice(written.indexOf(',') + 1).replace(/\s+/g, '');
  const type = pictureType(content);

  return type && `data:${type};base64,${content}`;
}

/**
 * Pasted markup, whose pictures are named as a text names its own where the page can show
 * them: those the text has, those that were copied on this page last, and those the markup
 * holds within itself. An address alone is none of these. Whoever it belongs to would be
 * told who reads the text, and one of this server's would put a file of any ticket into
 * what is sent to somebody who had that markup copied.
 */
function takePictures(markup, pictures) {
  if (!/<img\b/i.test(markup)) return markup;

  const page = new DOMParser().parseFromString(markup, 'text/html');

  for (const node of page.images) {
    const { cid } = node.dataset;
    const isThis = (picture) => picture && new URL(picture.address, window.location.href).href === node.src;
    let id = cid;

    if (!isThis(pictures.get(cid))) {
      const copied = isThis(picturesCopied.get(cid)) ? picturesCopied.get(cid) : null;
      const address = copied?.address ?? pictureWithin(node.getAttribute('src') ?? '');
      if (!address) continue;

      const name = copied?.name ?? `${t('editor.picture', 'Picture')}.${/^data:image\/([a-z]+)/.exec(address)[1]}`;
      const taken = [...pictures].find(([, { address: held }]) => held === address) ?? pictureTaken(name, address);

      pictures.set(...taken);
      [id] = taken;
    }

    node.setAttribute('src', pictureAddress(id));
  }

  return page.body.innerHTML;
}

/** Notes which pictures are being copied, wherever on the page they stand. */
function notePicturesCopied() {
  const selection = document.getSelection();

  picturesCopied.clear();
  for (const [id, picture] of picturesAmong($$('img[data-cid]').filter((node) => selection.containsNode(node)))) picturesCopied.set(id, picture);
}

/** Forgets the pictures whoever signs out has put in and copied. */
function forgetPictures() {
  picturesPutIn.clear();
  picturesCopied.clear();
}

/** The picture that is selected between two places, alone, or nothing. */
function pictureBetween(from, to) {
  const [run, ...more] = from.line === to.line ? cutRuns(runsOf(from.line), from.at, to.at) : [];

  return more.length ? undefined : run?.picture;
}

/**
 * Has the picture that is selected stand on a line of its own, and what is written before
 * and behind it on lines above and below, without the spaces that set it apart from it.
 */
function standAlone(text, from, to) {
  const { line } = from;
  const runs = runsOf(line);
  const [before, behind] = [cutRuns(runs, 0, from.at), cutRuns(runs, to.at)];
  const said = [before, behind].map((part) => part.map((run) => run.said).join(''));
  const above = cutRuns(before, 0, said[0].trimEnd().length);
  const below = cutRuns(behind, said[1].length - said[1].trimStart().length);
  const as = (name) => el(name, line.className ? { class: line.className } : {});
  const alone = as('p');

  wrapPicture(pictureBetween(from, to), '');
  writeRuns(alone, cutRuns(runs, from.at, to.at));
  line.after(alone);

  if (below.length) {
    const rest = as(line.localName);

    writeRuns(rest, below);
    alone.after(rest);
  }

  if (above.length) writeRuns(line, above);
  else line.remove();

  return { from: { line: alone, at: 0 }, to: { line: alone, at: 1 } };
}

/** Goes to the words under the picture that is selected, which stands on a line of its own then, as they do under it. */
function captionPicture(text, from, to) {
  const { line } = standAlone(text, from, to).from;
  let caption = line.nextElementSibling;

  if (caption?.localName !== 'figcaption') {
    caption = el('figcaption', line.className ? { class: line.className } : {}, el('br'));
    line.after(caption);
  }

  const end = endOf(caption);

  return { from: end, to: end };
}

/** The address a picture has in markup, by the id of its file: the percent sign is what an address escapes others with. */
function pictureAddress(id) {
  return `cid:${id.replaceAll('%', '%25')}`;
}

/** A picture as markup writes it. */
function pictureWritten(picture) {
  const written = picture.ownerDocument.createElement('img');

  written.setAttribute('src', pictureAddress(picture.dataset.cid));
  for (const name of ['alt', 'width', 'class']) if (picture.hasAttribute(name)) written.setAttribute(name, picture.getAttribute(name));

  return written;
}
