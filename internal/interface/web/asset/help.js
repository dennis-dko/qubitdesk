'use strict';

/*
 * The help under the greeting: where the app, the community, the manuals and the keys are
 * found, and in the greeting itself which version is running. Help in the account's menu
 * leads to it from every screen, as the title on the bar does.
 */

/** A version that is a release. A build made between two of them has no page saying what changed in it. */
const RELEASED = /^v?\d+\.\d+\.\d+$/;

/** Where QubitDesk is at home, which the footer leads to on every screen. */
const homeOfQubitDesk = () => $('#footer-source').href;

/** The manuals, each by the option of the system configuration that says where it is; a customer has the portal's alone. */
const MANUALS = [
  { kept: 'Help::UserManual', tone: 'orange', name: () => t('help.userManual', 'Application') },
  { kept: 'Help::AdminManual', tone: 'grey', name: () => t('help.adminManual', 'Administration') },
  { kept: 'Help::PortalManual', tone: 'teal', name: () => t('help.portalManual', 'Customer portal'), customers: true },
];

/**
 * The manuals the reader is led to: each in their language where it is written in it, else
 * in English, else in whichever there is, and then saying which.
 */
function manualsForTheReader() {
  return MANUALS.filter(({ customers }) => customers || isOfTheStaff()).map(({ kept, tone, name }) => {
    const addresses = configValue(kept) ?? {};
    const language = [activeLanguage(), 'en', ...Object.keys(addresses)].find((candidate) => addresses[candidate]);

    return language && {
      icon: { name: 'book', tone },
      words: `${name()}${language === activeLanguage() ? '' : ` (${languageName(language)})`} ↗`,
      leads: addresses[language],
      language,
    };
  });
}

/**
 * What the help offers the reader, group by group: each line with its icon and its words,
 * and either where it leads outside, in which language where that is known, or what it does
 * here. A group with nothing in it for the reader is left out, as the app's is inside the app.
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
    { title: t('help.manuals', 'Manuals'), lines: manualsForTheReader() },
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
    el('section', { class: 'help-group' }, el('h3', { text: title }), ...lines.map(({ icon, words, leads, language, does }) => (leads
      ? el('a', { class: 'link', href: leads, hreflang: language, target: '_blank', rel: 'noopener noreferrer' }, iconOf(icon), words)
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
