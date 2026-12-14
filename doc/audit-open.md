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
| D26 | **Should the restart's check and its card read `configs/.env` as the next start will?** A fix that buys little, raised by the logic read of `restart_handler.go` on 2026-12-14. Both work from the configuration file as *this* start read it: `nextConnection` answers the running connection where nothing is stored, and `fromFile` and `fileSchedule` are the file read at start. A binary keeping its connection in `configs/.env`, edited there by hand and restarted from the button, is asked at the old connection and restarted into the edited one, which ends the start if it does not work; a `SECRET_KEY` or a setting edited there is the same. A container is not affected: its environment is fixed when it is made. **A** - read what the next start will: `godotenv.Read` over `configs/.env` and the `APP_ENV` overlay, the environment the process started with over them, held to GoFr's own reader by a differential test, and ask that connection and list those settings. It is a second reading of GoFr's precedence, which `DatasourceFromEnvironment` avoids on purpose, and about a hundred lines with its test. **B** - leave it said, as the comments and `deploy/OPERATION.md` now say it: whoever edits `configs/.env` holds the shell the start's reason is printed on, so the gain is a refusal on a screen for somebody who already sees the console. Recommended: B. |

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
