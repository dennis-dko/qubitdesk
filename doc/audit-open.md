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

Two, raised by the audit of 2026-12-14 and the GoFr v1.65.0 sweep the same day.

| | Question |
| --- | --- |
| D24 | **Stopwatch entries booked east of UTC before v0.1.65 read back as the day before.** From v0.1.0 (2026-08-09) to v0.1.64 the stopwatch stored the day it was started as midnight in the user's own zone - 15 July in Berlin is 14 July, 22:00 UTC - until `5e5c9e4d` made it write midnight UTC like every other date. Every reader takes the calendar day of the stored moment in UTC, so such an entry stands on 14 July. Measured on 2026-12-14 on all three databases: SQLite, PostgreSQL and MySQL (in a process on Berlin time, opened with GoFr's `loc=Local`) each read the value back as 14 July, while one written west of UTC - Los Angeles, 07:00 UTC - comes back as its own day. `5e5c9e4d` grouped the two shapes by calendar day, which merges them only while the value still carries its zone, and none read from a database does. So the entry is a day early in the list, the calendar, the exports and the balance; under the rule that counts only the days booked on, a day whose only entry moved drops out and the day before is measured with both days' hours, a day's target off. Whether any installation holds such rows is unmeasured: only one that ran v0.1.64 or earlier with the stopwatch east of UTC can, and the Pi's database is not read without the maintainer's word. The remedy would be a data migration moving each stored date that is not a midnight UTC to midnight UTC of the day it was meant - a change to the dates of recorded hours, which makes it a critical decision. May the Pi's database be read to count such rows, and should the migration be written? |
| D25 | **An installation that ran on an empty PostgreSQL password opens another database after the update to GoFr v1.65.0.** Up to v0.4.63 the connection string carried the values as they were, and an empty password took `dbname=...` for itself, so the server opened the database named after the account, and that is where such an installation's tables are. GoFr v1.65.0 writes the empty password as `''` and opens `DB_NAME`: where that database does not exist the start stops and says so, and where it exists and is empty the update starts a new installation in it, with the data untouched in the other. Measured against a server with trust authentication: v1.64.0 opened `postgres`, v1.65.0 the configured database. The installer and *Settings* have refused an empty password since v0.3.64, `compose.yaml` refuses one, and every start since has said so in the log, so only a single binary configured by hand before then can be one, and none is known; `OPERATION.md` now says what to look at before updating. The start could refuse the case instead - the database named after the account holding this application's tables while `DB_NAME` holds none - which is a guard for a population nobody has measured, so it is a fix that buys little rather than a finding. Should the start refuse that case? |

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
