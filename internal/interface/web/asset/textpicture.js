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
 * is shown from (address) and what its file is called (name).
 */

/** The sign a picture is among those of its line; see runsOf. */
const PICTURE_SIGN = '\uFFFC';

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
  // To be loaded once it comes into sight: a ticket's articles are drawn folded, and few
  // of them are opened.
  const picture = el('img', {
    'data-cid': id, loading: 'lazy', src: file.address, alt: pictureSaid(node) || (file.name ?? ''),
    width: pixelsOf(style.width) || pixelsOf(node.getAttribute('width')) || null,
  });

  if (side) picture.className = `align-${side}`;

  return picture;
}

/** The pictures a text shows, as pictureFrom is handed them. */
function picturesShownIn(text) {
  return [...text.querySelectorAll('img')].map((picture) =>
    [picture.dataset.cid, { address: picture.getAttribute('src'), name: picture.alt }]);
}

/** A picture as markup writes it, by the id of its file: the percent sign is what an address escapes others with. */
function pictureWritten(picture) {
  const written = picture.ownerDocument.createElement('img');

  written.setAttribute('src', `cid:${picture.dataset.cid.replaceAll('%', '%25')}`);
  for (const name of ['alt', 'width', 'class']) if (picture.hasAttribute(name)) written.setAttribute(name, picture.getAttribute(name));

  return written;
}
