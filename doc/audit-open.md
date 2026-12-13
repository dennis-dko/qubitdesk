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

One, raised by the second audit of 2026-12-13.

| | Question |
| --- | --- |
| D23 | **The running balance reads an account's whole history after every booking.** `OvertimeService.running` works the balance out from the first day that counts to today through `Balance`, which reads every entry in that range; `/me/notices` asks for it after every save the page makes (`reloadTimeViews` calls `loadNotices`), on the dashboard, and from the Android app, which asks for the notices itself. Measured on SQLite on this machine: 3,132 entries over three years cost 10.4 ms a read. The remedy would be the hours of each day totalled in SQL rather than every entry read, written for three dialects on the path that totals somebody's hours, or a balance kept and recomputed on every write. Held back as a fix that buys little: ten milliseconds after a save somebody has just waited for, against a second way of totalling hours beside the one the overtime screen uses. Leave it as it is, or take the per-day total? |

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
