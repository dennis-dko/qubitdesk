# What the audits have left open

The audits' leftovers that have to outlive them: decisions put to the
maintainer - the code is right and the taste is arguable, a fix that buys
little, or one of the critical decisions `CLAUDE.md` names - and measurements
that reading cannot make. They used to live in `AUDIT_REPORT.md`, a git-ignored
scratchpad that is now started fresh for every audit, so they live here.

An item is added in the commit of the read that raises it, and removed in the
commit that settles it, with the decision in that commit's message.

Carried over on 2026-10-09 from the report of the audits since late September.
Left out as settled by then: D-new-9 (a restart and a cold start give one answer
since the restart hands on the environment the process started with), D-new-26
(the installer's prefill behind the token, #284), D6 (MySQL refuses to start in
another zone, #317), D1 and D2 (no such comments and no such splits remain).
What is below was raised and is not recorded as decided anywhere.

## Decisions waiting on the maintainer

- The ticket list scrolls sideways on every screen narrower than 1,929 pixels:
  its eight columns need 1,285 pixels, and the content column is 1,080 there,
  as decided on 2026-11-30 so that the backdrop's pulse and clock stay beside
  the cards. Owner and Changed lie off to the right until the list is
  scrolled. Three ways out, each a matter of taste rather than of correctness:
  let the ticket list alone use more of a wide screen, covering part of the
  backdrop; shorten what is wide - the number's pill and the date in Changed;
  or show fewer columns until a heading asks for more. Raised on 2026-12-19
  while taking the README's pictures, whose picture of the list is taken on a
  screen wide enough to show them all.
- On a telephone the ticket list stands several screens below the top of the
  Tickets screen: every fold starts open, as decided on 2026-12-04, and the
  search's More criteria hold a dozen fields, so whoever opens Tickets in the
  app sees a form and scrolls past it to reach a ticket. Ways out: keep it; let
  that one fold start closed on a screen too narrow for the form beside the
  list; or stand the list above the search on a telephone. Raised on
  2026-12-20 while photographing the Android app, whose picture of the list is
  taken after scrolling past the form.

## Measurements reading cannot make

Each needs real infrastructure, and none is a change to make on a guess.

- Whether an account can come to depend on a directory entry behind a referral.
  A run collects referrals and does not follow them; `task test:ldap` runs
  OpenLDAP, and this needs a real Active Directory.
- Whether a desktop browser's history keeps the `/?token=` address the
  installer's page was opened with. The page takes it out of the address bar at
  once; headless Chrome records no history, so this needs a real browser.
- The wall time of a first directory run over thousands of accounts on SQLite,
  and on the Pi: one commit per arrival.
