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

| | Question |
| --- | --- |
| D21 | A SQLite installation made since September at the latest has no record of migration `20260819010000`: GoFr writes a step down only where it touched the database, and `widenTOTPSecret` has nothing to do on SQLite. Since GoFr v1.63 every start of such an installation logs at ERROR that the migration will never run. `everyStepRecorded` stops new installations from losing the record, but GoFr never runs a version below the highest one applied, so the ones that already lack it keep the line. It is harmless - the step had nothing to do - and misleading. Should the next release repair them with a migration at the end of the chain that writes the missing row into `gofr_migrations` on SQLite, which is GoFr's own table; should `deploy/OPERATION.md` carry the one `INSERT` that does it by hand, as the removed migration's `DELETE` was handled; or should it stay as it is? The Pi is PostgreSQL and recorded every step. |
| D22 | `announce.Hub.Subscribers` says it is there "for tests and for the operations log", and nothing has ever logged it: since it arrived in `6ce9cabe` on 2026-08-15 its only callers are tests. The method is right - it answers the number of open streams under the hub's lock - and only the second half of its sentence is untrue, so it is a stale comment rather than a finding: nobody can be wrong in a way that matters because of it, except whoever goes looking for the operations log line it describes. Should the comment (A) lose "and for the operations log", (B) be made true by an operations log line saying how many streams are open, or (C) stay as it is? |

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
