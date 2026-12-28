'use strict';

/*
 * The help under the greeting: where the app, the community and the keys are found, and
 * in the greeting itself which version is running. Help in the account's menu leads to it
 * from every screen, as the title on the bar does.
 */

/** A version that is a release. A build made between two of them has no page saying what changed in it. */
const RELEASED = /^v?\d+\.\d+\.\d+$/;

/** Where QubitDesk is at home, which the footer leads to on every screen. */
const homeOfQubitDesk = () => $('#footer-source').href;

/**
 * What the help offers the reader, group by group: each line with its icon and its words,
 * and either where it leads outside or what it does here. A group with nothing in it for
 * the reader is left out, as the app's is inside the app.
 */
function helpForTheReader() {
  const app = $('#install-card');

  return [
    {
      title: t('help.app', 'App'),
      lines: [!app.hidden && {
        icon: { name: 'mobile', tone: 'green' },
        words: t('help.android', 'QubitDesk for Android'),
        does: () => bringIntoView('settings', app, 'start'),
      }],
    },
    {
      title: t('help.community', 'Community'),
      lines: [isOfTheStaff() && {
        icon: { name: 'chat', tone: 'blue' },
        words: t('help.github', 'Questions and ideas on GitHub ↗'),
        leads: `${homeOfQubitDesk()}/issues`,
      }],
    },
    {
      title: t('help.tips', 'Tips'),
      lines: [{
        icon: { name: 'keyboard', tone: 'violet' },
        words: t('keys.title', 'Keyboard shortcuts'),
        does: showTheShortcuts,
      }],
    },
  ].map(({ title, lines }) => ({ title, lines: lines.filter(Boolean) })).filter(({ lines }) => lines.length);
}

/** Draws the help, and the version in the greeting above it, for whoever is looking. */
function drawTheHelp() {
  $('#help-groups').replaceChildren(...helpForTheReader().map(({ title, lines }) =>
    el('section', { class: 'help-group' }, el('h3', { text: title }), ...lines.map(({ icon, words, leads, does }) => (leads
      ? el('a', { class: 'link', href: leads, target: '_blank', rel: 'noopener noreferrer' }, iconOf(icon), words)
      : el('button', { type: 'button', class: 'link', onclick: does }, iconOf(icon), words))))));

  drawTheVersion();
}

/**
 * Says which version is running, with what changed in it and where all of them are listed.
 * To the staff alone: the footer says the version to everybody, and what changed in it is
 * written for those who work with it.
 */
function drawTheVersion() {
  const { version } = lastBranding;
  const releases = `${homeOfQubitDesk()}/releases`;
  const wayTo = (words, href) => el('a', { class: 'link', href, target: '_blank', rel: 'noopener noreferrer', text: words });

  $('#welcome-version').hidden = !version || !isOfTheStaff();
  $('#welcome-version').replaceChildren(
    el('span', { text: fillIn(t('help.version', 'Version {0}'), [version]) }),
    ...(RELEASED.test(version) ? [wayTo(t('update.notes', 'What changed ↗'), `${releases}/tag/${version}`)] : []),
    wayTo(t('help.versions', 'All versions ↗'), releases));
}
