'use strict';

/*
 * A file that hangs on a record: what kind of file it is, how it stands among the others,
 * and what a press on it does - a picture opens over the page, a PDF in a window of its
 * own, and anything else is saved.
 *
 * Files lie on a shelf, the one of the record they hang on: the `path` they are fetched
 * under, and the `name` several of them are saved together by.
 */

/**
 * The kinds of file that are told apart, each by the endings its names have and the types
 * it is sent under, with the colour of its drawing, icon-file-<kind>.
 */
const FILE_KINDS = [
  { kind: 'picture', tone: 'violet', ends: 'avif bmp gif heic heif ico jfif jpeg jpg png svg tif tiff webp', sentAs: /^image\// },
  { kind: 'pdf', tone: 'red', ends: 'pdf', sentAs: /^application\/pdf$/ },
  { kind: 'table', tone: 'green', ends: 'csv numbers ods tsv xls xlsb xlsm xlsx', sentAs: /spreadsheet|excel|^text\/csv$/ },
  { kind: 'slides', tone: 'orange', ends: 'key odp pps ppsx ppt pptx', sentAs: /presentation|powerpoint/ },
  { kind: 'words', tone: 'blue', ends: 'doc docm docx odt pages rtf', sentAs: /wordprocessing|msword|opendocument\.text|\/rtf$/ },
  { kind: 'archive', tone: 'yellow', ends: '7z bz2 gz rar tar tgz xz zip', sentAs: /zip|compressed|x-tar/ },
  { kind: 'letter', tone: 'teal', ends: 'eml msg', sentAs: /^message\// },
  { kind: 'sound', tone: 'teal', ends: 'aac flac m4a mp3 ogg opus wav wma', sentAs: /^audio\// },
  { kind: 'film', tone: 'violet', ends: 'avi m4v mkv mov mp4 mpeg mpg webm wmv', sentAs: /^video\// },
  { kind: 'words', tone: 'grey', ends: 'log md txt', sentAs: /^text\// },
];

/** The windows PDFs are open in, each showing what an account was let read. */
const openPDFs = new Set();

/** The files that came with an article beside its text, by their names, each with the moment it came. */
function filesOf(article) {
  return (article.attachments ?? []).filter((file) => !file.contentId).map((file) => ({ ...file, came: article.createdAt }))
    .sort((a, b) => a.filename.localeCompare(b.filename, activeLocale(), { numeric: true, sensitivity: 'base' }));
}

/** The files that stand in an article's text as pictures, by what its markup calls them, each with its name and the address it is shown at. */
function picturesIn(article, shelf) {
  return new Map((article.attachments ?? []).filter((file) => file.contentId)
    .map((file) => [file.contentId, { file, name: file.filename, address: shownAt(shelf, file) }]));
}

/** The shelf of a ticket's files: the staff's, or the one a customer has them from. */
function shelfOf(ticket, area = 'tickets') {
  return { path: `/${area}/${ticket.id}/attachments`, name: ticket.number };
}

/** What kind a file is: by the ending of its name first, which is what the reader's computer goes by, and then by the type it was sent under. */
function kindOfFile({ filename, contentType }) {
  const ending = /\.([^.]+)$/.exec(filename)?.[1].toLowerCase();

  return FILE_KINDS.find(({ ends }) => ends.split(' ').includes(ending))
    ?? FILE_KINDS.find(({ sentAs }) => sentAs.test(contentType)) ?? { kind: 'other', tone: 'grey' };
}

/** The address a file is shown at, which ends on its name because that is what a browser calls what it shows. */
function shownAt(shelf, file) {
  return `${API}${shelf.path}/${file.id}/${encodeURIComponent(file.filename)}`;
}

/**
 * A file as it stands among others: its kind, its name and its size, which open it, and
 * the arrow that saves it. `beside` are the files it is opened among, and a list that
 * tells the size in a column of its own asks for it not to be `sized` here.
 */
function fileMark(shelf, file, beside, { sized = true } = {}) {
  const { kind, tone } = kindOfFile(file);
  const drawing = spriteIcon(`icon-file-${kind}`, 'sign');
  drawing.dataset.tone = tone;

  return el('div', { class: 'file-mark' },
    el('button', { type: 'button', class: 'link', onclick: (e) => openFile(shelf, file, beside, e.currentTarget) },
      drawing, el('span', {}, file.filename, ...sized ? [' ', el('small', { text: fmtFileSize(file.size) })] : [])),
    saveButton(file, (e) => turnOffWhile(e.currentTarget, () => saveFiles(shelf, [file]))));
}

/** The arrow that saves a file, whatever a press on its name does. */
function saveButton(file, save) {
  const button = el('button', { type: 'button', class: 'link', 'data-save': '', onclick: save }, spriteIcon('icon-action-download', 'sign'));

  sayWhatIsSaved(button, file);

  return button;
}

/** Says on an arrow which file it saves. */
function sayWhatIsSaved(button, file) {
  button.title = t('file.save', 'Download');
  button.setAttribute('aria-label', fillIn(t('file.saveNamed', 'Download “{0}”'), [file.filename]));
}

/**
 * Opens a file the way its kind is opened, and saves it where it is not: a PDF as well
 * where the browser shows none itself, which a telephone's does not.
 */
function openFile(shelf, file, beside, button) {
  const { kind } = kindOfFile(file);

  if (kind === 'picture') showPictures(shelf, beside.filter((other) => kindOfFile(other).kind === 'picture'), file, button);
  else turnOffWhile(button, () => (kind === 'pdf' && navigator.pdfViewerEnabled ? showPDF(shelf, file) : saveFiles(shelf, [file])));
}

/**
 * Shows a PDF in a window of its own, without a menu or an address, and saves it where the
 * browser keeps that window shut or the file is no PDF whatever its name says.
 *
 * The window is opened before anything is asked, while the browser still takes it for the
 * press's, and filled once the server has said it hands the file out: a refusal belongs on
 * the page, in the reader's words, and not in a window of its own.
 */
async function showPDF(shelf, file) {
  const shown = window.open('', '_blank', `popup,width=${Math.min(1100, screen.availWidth)},height=${screen.availHeight}`);

  if (shown) {
    openPDFs.add(shown);

    try {
      const answer = await reachFile(shownAt(shelf, file));
      await answer.body?.cancel();

      if (answer.headers.get('Content-Type') === 'application/pdf') {
        shown.location.replace(shownAt(shelf, file));

        return;
      }

      shown.close();
    } catch (err) {
      shown.close();
      toastFailure(err, file.filename);

      return;
    }
  }

  await saveFiles(shelf, [file]);
}

/** Closes the windows PDFs are open in, because what they show is the account's that is leaving. */
function closePDFs() {
  for (const shown of openPDFs) shown.close();
  openPDFs.clear();
}

/**
 * Shows pictures over the page, `first` to begin with and from there round and round, by
 * the arrows beside them and those of the keyboard. A press on the picture saves it.
 * `opener` is given the focus back.
 */
function showPictures(shelf, pictures, first, opener) {
  let at = pictures.indexOf(first);

  const name = el('h2', { id: 'picture-name' });
  const place = el('span', { class: 'muted' });
  const stage = el('div', { class: 'picture-stage' });
  const arrow = saveButton(first, () => saveFiles(shelf, [pictures[at]]));
  const step = (by, words, drawing) => (pictures.length > 1 ? el('button', {
    type: 'button', class: 'link', 'data-step': String(by), title: words, 'aria-label': words, onclick: () => turn(by),
  }, spriteIcon(drawing, 'sign')) : null);

  const shut = el('button', {
    type: 'button', class: 'link', 'data-shut': '', title: t('action.close', 'Close'),
    'aria-label': t('action.close', 'Close'), onclick: () => close(),
  }, spriteIcon('icon-close', 'sign'));

  const overlay = el('div', { class: 'overlay picture-overlay', 'data-escape': '' },
    el('div', { class: 'overlay-card picture-card', role: 'dialog', 'aria-modal': 'true', 'aria-labelledby': 'picture-name' },
      el('header', {}, el('div', { 'aria-live': 'polite' }, name, place), arrow, shut),
      step(-1, t('file.previousPicture', 'Previous picture'), 'icon-previous'), stage,
      step(1, t('file.nextPicture', 'Next picture'), 'icon-next')));

  const show = async (next) => {
    at = (next + pictures.length) % pictures.length;
    const file = pictures[at];

    name.textContent = file.filename;
    name.title = file.filename;
    if (pictures.length > 1) place.textContent = fillIn(t('conversation.leftOf', '{0} of {1}'), [fmtCount(at + 1), fmtCount(pictures.length)]);
    sayWhatIsSaved(arrow, file);
    stage.replaceChildren(el('div', { class: 'spinner', 'aria-hidden': 'true' }));

    const picture = await pictureOf(shelf, file);
    if (pictures[at] !== file || !overlay.isConnected) return;

    if (picture) {
      picture.title = t('file.save', 'Download');
      picture.addEventListener('click', () => saveFiles(shelf, [file]));
    }

    stage.replaceChildren(picture ?? el('p', { class: 'muted', text: t('file.notShown', 'This picture cannot be shown here.') }));
  };

  const turn = (by) => {
    if (pictures.length > 1) show(at + by);
  };

  const withdraw = () => {
    openWindows.delete(withdraw);
    document.removeEventListener('keydown', onKey);
    overlay.remove();
  };

  const close = () => {
    withdraw();
    opener.focus();
  };

  const onKey = (e) => {
    // Alt and an arrow are the browser's way back and forward.
    if (e.altKey || e.ctrlKey || e.metaKey || overlay !== topmostOverlay()) return;

    if (e.key === 'Escape') close();
    else if (e.key === 'ArrowLeft') turn(-1);
    else if (e.key === 'ArrowRight') turn(1);
  };

  openWindows.add(withdraw);
  document.addEventListener('keydown', onKey);
  pressBeside(overlay, close);
  document.body.append(overlay);
  shut.focus();
  show(at);
}

/**
 * A file as a picture, or null where the browser draws nothing from it.
 *
 * One made of points is drawn from its own address. What is not is fetched as what it
 * says, which tells a refusal, and which one made of drawing commands is drawn from: the
 * server hands those out as bytes alone, because an SVG can carry a script, and a picture
 * read out of the page's own memory runs none. Each try has an element of its own: Firefox
 * goes on refusing one that has failed once.
 */
async function pictureOf(shelf, file) {
  const drawn = async (src) => {
    const picture = el('img', { alt: file.filename, src });
    await picture.decode();

    return picture;
  };

  try {
    return await drawn(shownAt(shelf, file));
  } catch {
    try {
      const content = await fetchFile(`${API}${shelf.path}/${file.id}`);

      return await drawn(await dataURLOf(new Blob([content], { type: 'image/svg+xml' })));
    } catch (err) {
      // decode rejects with the browser's own word for a picture it cannot draw.
      if (!(err instanceof DOMException)) toastFailure(err, file.filename);

      return null;
    }
  }
}

/** What is said of a file that cannot be read. */
function cannotBeRead(name) {
  return fillIn(t('file.unreadable', '{0} cannot be read. It may be a folder, or a file that has been moved since.'), [name]);
}

/** What a file holds, as an address that is the content itself. One that cannot be read is refused by its name, which has to be handed in for a part of one. */
function dataURLOf(file, name = file.name) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();

    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(new Error(cannotBeRead(name)));
    reader.readAsDataURL(file);
  });
}

/**
 * Saves files: one under the name it came with, which is what tells the reader's computer
 * what it is, and several as an archive named after the record they hang on. One that is
 * refused is named, and nothing is saved that would lack it.
 */
async function saveFiles(shelf, files) {
  const fetched = [];

  for (const file of files) {
    try {
      fetched.push({ name: file.filename, came: file.came, content: await fetchFile(`${API}${shelf.path}/${file.id}`) });
    } catch (err) {
      toastFailure(err, file.filename);

      return;
    }
  }

  if (files.length === 1) saveBlob(fetched[0].content, fetched[0].name);
  else saveBlob(await archiveOf(fetched), `${shelf.name}-${t('ticket.files', 'Attachments')}-${todayISO()}.zip`);
}
