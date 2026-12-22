# Reporting a security problem

Please report anything you believe is a security problem **privately**, through
GitHub's [Report a vulnerability][advisory] button on the Security tab of this
repository. That opens a draft advisory only you and the maintainers can read.

[advisory]: https://github.com/dennis-dko/qubitdesk/security/advisories/new

Please do not open a public issue for one. An issue is readable by everybody the
moment it is filed, including by anyone who would rather use the problem than
have it fixed — and every installation of this application holds what customers
told a service desk in confidence.

## What to expect

- An acknowledgement within **three working days**.
- An assessment within **ten working days**: whether it is a problem, how bad,
  and what the fix looks like.
- A fix released as a normal version, with the advisory published once
  installations have had a chance to take it.

You will be credited in the advisory unless you would rather not be.

## What is worth reporting

Anything that lets somebody do what this application says they cannot. The rules
worth knowing before you look, because they are the ones the code is built
around:

- **What an account's roles do not reach is *not found*, never *refused*.** A
  ticket in a team none of them reaches, an asset of a class none of them reads,
  a search another agent keeps for themselves: the answer is the one a number
  nobody ever gave out would get, because the difference is itself the leak.
- **A customer sees their own tickets, and only what was written for them.**
  Theirs are the ones of the contact they sign in as, and the organisation's only
  where that contact is set to see them. An internal note, a file attached to
  one, a field kept from customers, and a search result that gives away what any
  of them says are all worth a report.
- **Nobody is handed the administration without somebody choosing it.** The
  rights that run an installation are refused to the role a directory gives every
  account it brings in, and to every account a contact signs in to the portal
  with.
- **An account on a password it was given reaches nothing people work on** — no
  ticket, no customer, no other account — until it has replaced it.
- **A secret goes in and does not come out.** No screen, export or answer of the
  API hands back the password of a mailbox, of the mail server or of the
  directory, a provider's client secret, or a token after it was made. With
  `SECRET_KEY` set they are sealed in the database as well.
- **A file is only ever handed out as a download.** Whatever its name or its
  sender says it is, nothing attached to a ticket is served as a page or a script
  of this application.
- **Maintenance mode turns everyone away** except accounts that may administer
  the installation.
- **A session ends everywhere when a password changes**, except on the device
  that made the change.

Anything that crosses one of those is worth a report even if you are not sure
how somebody would reach it.

## What is not a vulnerability here

- **Reaching the API with valid credentials.** The API enforces the same rights
  as the interface, per endpoint. That the interface hides what it cannot do is
  a convenience, not the boundary.
- **The initial administrator password.** It is documented and the same on every
  installation. The tickets and the accounts are closed to it until it is
  replaced, but the installation is not: the wizard that sets it up needs the
  settings before there is another password. Treat it as full control of the
  installation until it is changed.
- **Anything requiring the operating-system account** the application runs as.
  Somebody with that has the database file.
- **A missing HTTP header on a deployment behind a proxy that strips it.** Say
  so anyway if the application should be setting it and does not.

## Which versions

The latest release. This is a single self-contained binary with an automatic
update; there are no maintained branches behind it.
