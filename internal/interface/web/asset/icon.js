'use strict';

/*
 * The icon an entry is told apart by - a state, a team, a class of assets - and how
 * it is drawn before the entry's name.
 *
 * An icon is one of QubitDesk's drawings, in one of its colours or in that of the
 * words beside it, or a picture of the installation's own. The drawings are the
 * symbols of icon.svg.
 */

/**
 * Puts the drawings into the document, once, where every icon drawn already finds
 * its own as well.
 */
async function loadDrawings() {
  if ($('#drawings')) return;

  const answer = await fetch('/icon.svg', { credentials: 'same-origin' });
  if (!answer.ok) throw new Error(`/icon.svg ${answer.status}`);

  const file = new DOMParser().parseFromString(await answer.text(), 'image/svg+xml').documentElement;

  file.id = 'drawings';
  file.setAttribute('class', 'sprite');
  file.setAttribute('aria-hidden', 'true');
  file.setAttribute('focusable', 'false');
  if (!$('#drawings')) $('.sprite').after(file);
}

/** An icon as it stands before a name, or nothing where there is none. A screen reader is told nothing of it, because it reads the name. */
function iconOf(icon) {
  if (icon?.picture) return el('img', { class: 'sign', src: icon.picture, alt: '' });
  if (!icon?.name) return null;

  const drawing = spriteIcon(`sign-${icon.name}`, 'sign');

  if (icon.tone) drawing.dataset.tone = icon.tone;

  return drawing;
}
