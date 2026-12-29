<h1 align="center"><img src="internal/interface/web/asset/favicon.svg" alt="" width="72" align="absmiddle"> QubitDesk</h1>

<p align="center">
  <b>A help desk in a single self-contained binary.</b><br>
  Tickets by mail and in a portal, customers, a knowledge base, configuration
  items and changes — with a web interface, a REST API and an Android app,
  self-hosted on SQLite, PostgreSQL or MySQL.
</p>

<p align="center">
  <a href="https://github.com/dennis-dko/qubitdesk/actions/workflows/ci.yml"><img src="https://github.com/dennis-dko/qubitdesk/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/dennis-dko/qubitdesk/releases/latest"><img src="https://img.shields.io/github/v/release/dennis-dko/qubitdesk?label=release" alt="Latest release"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/dennis-dko/qubitdesk" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/dennis-dko/qubitdesk" alt="MIT licence"></a>
</p>

<p align="center">
  <a href="#get-started">Get started</a> ·
  <a href="#a-tour">A tour</a> ·
  <a href="#on-a-phone">On a phone</a> ·
  <a href="#how-it-fits-together">How it fits together</a> ·
  <a href="#what-it-does">What it does</a> ·
  <a href="#documentation">Documentation</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="doc/image/overview-dark.png">
  <img src="doc/image/overview.png" alt="Home: the agent's own widgets, their tickets as four counts - theirs, their responsibility, the ones they watch and the ones overdue - and what is still to do in each team; over it the bar with the search, the counters and the button for a new ticket">
</picture>

## Why QubitDesk

- 📦 **One file to run.** The interface, the API, the schema migrations and the
  timezone database are compiled into one binary — for Linux, Windows and macOS,
  and as an image for amd64 and arm64. Nothing to unpack beside it.
- 📨 **Tickets from wherever they come.** Mailboxes are read every minute over
  IMAP — Microsoft 365 and Google signed in to through OAuth 2 — and answered by
  mail; customers open and follow their tickets in a portal; agents take calls
  down. Mail filters sort what arrives before anything of it is written.
- 🗂️ **The whole service desk, not only the tickets.** Teams with the roles that
  work in them, service levels counted in calendars of working hours and public
  holidays, customers and their organisations, a knowledge base, an inventory of
  assets, change management with work orders, macros and jobs, and
  notifications in the app, by push and by mail.
- 🔒 **What a role may not see is not there.** A team decides who reads its
  tickets, and a ticket outside them is *not found* rather than refused. A
  customer sees their own tickets, and of those only what is written for them.
- 🗄️ **The database you already run.** SQLite in a single file, or PostgreSQL or
  MySQL. Started without one, the binary serves an installer on its own port and
  waits — and can fill the new database with a demo to try it out.
- 🔑 **Signing in the way your organisation does.** Passwords with an
  authenticator app, passkeys, LDAP and Active Directory with Kerberos single
  sign-on, and OpenID Connect providers such as Keycloak, Authentik, Entra ID or
  Google.
- 📈 **Built to be operated.** Health endpoints, Prometheus metrics,
  OpenTelemetry traces, a live log, a maintenance mode, sealed backups on a
  schedule, updates from the settings screen and HTTPS with Let's Encrypt.
- 🌍 **For the people using it.** English and German, light and dark, from a
  telephone to a wide screen — and installable as an app.

## A tour

Every picture below is taken from the running application by
[a test](test/browser/readmepicture_test.go) that installs it with the demo
first — `task readme:pictures` takes them again.

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="doc/image/ticketlist.png" alt="The Tickets screen: the teams with how many of their tickets are free and how many are still to do, the saved searches, the search, and the list - each ticket's priority, unread articles, number, title, state, lock, team, responsible agent, owner, organisation, last change and age, with two marked overdue and two holding a message nobody has read">
      <p><b>The tickets still to do, first.</b> Picked by team or by a saved search, found by the words written in them, ordered by every column; what is unread, watched, locked or overdue shows in the line.</p>
    </td>
    <td width="50%" valign="top">
      <img src="doc/image/ticket.png" alt="A ticket about a VPN connection that drops: what can be done with it on one line, its summary and who is responsible, how the three promises of its service level stand, and the conversation - a call taken down, an answer the customer reads, a call back and the customer's own message by mail, still unread. Beside it the contact, the asset it is about and two articles of the knowledge base that may answer it">
      <p><b>A ticket and its conversation.</b> Calls, notes and answers by mail in one place, with the files that came with them; how the service level's promises stand above it, the customer, their assets and the articles that may help beside it, and every change in its history.</p>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="doc/image/answer.png" alt="An answer being written in a ticket: started from a text module with the customer's name filled in, a list of questions in it, and over it the tools for bold, colours, lists, links and tables">
      <p><b>Written as it will look.</b> An answer starts from a text module with the ticket's values filled in, and goes out by mail with its lists, tables, links and colours. The same editor writes signatures, notifications, macros and the knowledge base.</p>
    </td>
    <td valign="top">
      <img src="doc/image/portal.png" alt="The customer portal: the customer's own ticket, the knowledge base articles meant for customers, and a form to open a ticket">
      <p><b>A portal for customers.</b> Their tickets and their organisation's where allowed, answered with files of their own; never an internal note, a team or an owner. A ticket opened there lands in the team the portal offers.</p>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="doc/image/faq.png" alt="The knowledge base: its categories with how many articles each holds, and beside them the four articles, each with its number, language and category, who may read it - the staff alone, customers signed in as well, or anybody - and who changed it last">
      <p><b>A knowledge base that knows its readers.</b> Each article for the staff, for customers signed in, or for anybody — and found by customers in the portal and by anybody from the sign-in screen.</p>
    </td>
    <td valign="top">
      <img src="doc/image/article.png" alt="An article of the knowledge base about connecting to the VPN from home: its category, who may read it, three numbered steps and a heading over what to do when the connection drops">
      <p><b>Steps that read as steps.</b> Headings, numbered lists, tables and links; what is copied from another program keeps its formatting when it is pasted.</p>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="doc/image/inventory.png" alt="The assets: the classes with how many assets each holds, three charts counting them by class, deployment state and incident state, and the two somebody has to see to - a web server with an incident and a printer with a warning">
      <p><b>The inventory, versioned.</b> It opens on what somebody has to see to. Assets are of classes whose attributes you define, and every change is kept as the asset's next version, so what it said before stays readable.</p>
    </td>
    <td valign="top">
      <img src="doc/image/change.png" alt="A change to renew a web server's certificate, in progress: where its states may lead it next, and its three work orders with their agents and plans">
      <p><b>Changes carried out in work orders.</b> A change moves on only as its states allow, is ranked by its category and impact, and is planned from the work orders it is carried out in.</p>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="doc/image/report.png" alt="The statistics of the last thirty days: tickets opened and finished, first answers and solutions in time, and the average time to a first answer and to finishing">
      <p><b>How the service desk is doing.</b> Opened and finished, what the service levels promised and kept, and the average times — by team, priority, type, owner, organisation or service level, of what the reader may see.</p>
    </td>
    <td valign="top">
      <img src="doc/image/signin.png" alt="The sign-in form in front of a clock and a pulse drawn as tubes of glowing glass, offering a password, a passkey and the organisation's provider">
      <p><b>Sign in your way.</b> A password and an authenticator app, a passkey, your organisation's provider — or, inside a domain, the Kerberos ticket the browser already holds.</p>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="doc/image/log.png" alt="The live log under Settings, filtered by level">
      <p><b>Operated from the browser.</b> The process log, live; the database, the directory, telemetry, maintenance, backups, updates and a restart, all under <i>Settings</i>.</p>
    </td>
    <td valign="top">
      <img src="doc/image/installer.png" alt="The installer asking for the setup token and a database">
      <p><b>Set up in the browser.</b> Without a database the binary serves this screen, guarded by a token from its log, and then takes its port over in the same process — starting empty, with the demo, or from a backup.</p>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <img src="doc/image/overview-de.png" alt="Home in German">
      <p><b>English and German</b>, every screen and every refusal — dates and figures written the way the reader's language writes them, and the notifications in each agent's own.</p>
    </td>
    <td valign="top" align="center">
      <img src="doc/image/phone.png" alt="A ticket in the customer portal on a telephone: its conversation with the service desk" width="240">
      <p><b>From a telephone to a wide screen</b>, and installable as an app with the installation's own name.</p>
    </td>
  </tr>
</table>

## How it fits together

One process answers everybody: the agents, the customers, the mail servers, the
scripts and the assistants.

```mermaid
flowchart TB
    agents(["Agents<br/>browser · Android app"])
    customers(["Customers<br/>portal · mail"])
    tools(["Scripts and AI assistants<br/>personal API token · MCP"])

    subgraph binary["qubitdesk-web — one binary"]
        installer["Installer<br/>until a database exists"]
        ui["Web interface<br/>embedded"]
        api["REST API<br/>/api/v1 · /api-docs"]
        mailing["Mail intake and outbox<br/>every minute"]
    end

    db[("SQLite · PostgreSQL · MySQL")]
    mail["Mail servers<br/>IMAP · SMTP · OAuth 2"]
    directory["LDAP · Active Directory<br/>Kerberos"]
    provider["OpenID Connect provider"]
    telemetry["Prometheus · OpenTelemetry"]

    agents --> ui --> api
    customers --> ui
    customers -. mail .-> mail
    tools --> api
    mailing <--> mail
    mailing --> db
    installer -. chooses .-> db
    api --> db
    api -. sign-in .-> directory
    api -. sign-in .-> provider
    api -. metrics · traces .-> telemetry
```

Wherever a ticket starts, it lands in one team, and everything else follows
from there:

```mermaid
flowchart LR
    message["A message by mail"] --> filters["Mail filters"] --> ticket
    portal["The portal"] --> ticket
    call["A call taken down"] --> ticket
    ticket[("Ticket<br/>team · state · priority · service level")]
    ticket --> told["The agents around it<br/>in the app · by push · by mail"]
    ticket --> jobs["Jobs and their macros"]
    ticket --> answers["Answers<br/>by mail · in the portal"]
    ticket --> linked["Linked assets and changes"]
    ticket --> figures["Statistics"]
```

The first start, when nothing is configured yet:

```mermaid
sequenceDiagram
    actor You
    participant App as QubitDesk
    participant DB as Database
    You->>App: start it, with no database configured
    App-->>You: installer on :8000, setup token in the log
    You->>App: the token, SQLite, PostgreSQL or MySQL, and empty, the demo or a backup
    App->>DB: test the connection, create the schema
    App-->>You: same port, same process — signed in, choose a password
```

## Get started

**With Docker Compose** — the application and a PostgreSQL beside it, from the
[`deploy/`](deploy/) folder:

```bash
cp .env.example .env    # DB_PASSWORD is required
docker compose up -d
```

**As a single binary** — download `qubitdesk-web` for your platform
from the [latest release](https://github.com/dennis-dko/qubitdesk/releases/latest)
and start it. It is the whole installation.

```bash
chmod +x qubitdesk-web_*_linux_amd64
./qubitdesk-web_*_linux_amd64
```

Then open <http://localhost:8000>. Without a database the binary serves the
installer, which asks for the setup token printed in its log — choose the demo
there to look around a help desk already at work; with a database, sign in as
`admin@local` with the initial password `changeme123`, and the first thing asked
for is a new one. Windows warns about an unknown publisher the first time —
[here is why](doc/getting-started.md#windows-says-unknown-publisher).

**From the source**, with [Task](https://taskfile.dev):

```bash
task dev DB=sqlite      # or: go run ./cmd
```

Running it for real — behind a proxy, with HTTPS, as a service — is
[`deploy/OPERATION.md`](deploy/OPERATION.md).

## On a phone

The Android app is the installation's own web interface, in an app: every view,
card and form the browser has, in the same design, saved through the same API
into the same database - and anything the web interface learns in a release,
the app has with it. It is connected by the code a new token is shown with under
**My account → API tokens**: the app scans it with its own camera screen, or the
phone's camera opens it, and either way the app shows the installation it is
asked to connect to and waits for a tap, because a code is a link any page could
open. The address and the token can be typed in instead.

<table>
  <tr>
    <td width="25%" valign="top">
      <img src="doc/image/app-connect.png" alt="The app's first screen, drawn as the web interface's sign-in card: a button to scan a token's code, and the address and the token to type in instead">
      <p><b>Connected once.</b> By the code a token is shown with, or by its address and value typed in.</p>
    </td>
    <td width="25%" valign="top">
      <img src="doc/image/app-scan.png" alt="The app's camera screen: the camera's picture under a veil, and a framed window to hold over a token's code">
      <p><b>Scanned in the app.</b> Its own camera screen fills the form; it connects only once Connect is pressed.</p>
    </td>
    <td width="25%" valign="top">
      <img src="doc/image/app-ticketlist.png" alt="The web interface in the app: the tickets still to do, each in a block of its own, and the dock at the foot of the screen">
      <p><b>The web interface.</b> Every screen the browser has, in the same design.</p>
    </td>
    <td width="25%" valign="top">
      <img src="doc/image/app-menu.png" alt="The app with the dock at the foot of the screen, the account's initials in More's place, and More opened above it: who is signed in, the search, the favourites, the agent's tickets counted, the notifications and the places the dock does not hold">
      <p><b>Its menu.</b> The places used most in a dock at the foot of the screen; the rest behind the account's picture or initials, with the search, the counters, My account, Settings where the role allows them, Help and the way out.</p>
    </td>
  </tr>
</table>

These are taken from the app on an emulator by [a script](test/camera/android.sh)
— `task readme:pictures:app` takes them again.

The token signs the app in, so no password and no second factor are typed on
the phone, and it keeps the web interface signed in for as long as the token is
good. Signing out in it disconnects the app as well, so a phone handed on does
not sign its next holder back in; and a phone that is lost is signed out by
revoking its token under **My account → API tokens**, at once - from wherever it
is revoked, the app then asks for a new token's code. A file the web interface
saves - an export, a ticket's attachment - is saved where the phone's file
picker says, and a file it asks for is chosen there too. Two things stay in a
browser: passkeys and signing in through your organisation, which are set up
there.

**The installation chooses the app.** **My account → Install the Android app**
shows the newest `qubitdesk-mobile_<version>.apk` that fits the installation as
a code the phone's camera downloads it from; open it on the phone, and Android
asks once whether the browser or file manager it was opened from may install
apps. Every release is signed with the same key, so the next one installs over
it - and the app offers it itself. At every start it asks the installation which
app fits it: the newest release's, as soon as that app speaks a contract the
installation serves, even before the installation itself is updated, and the
installation's own release's otherwise. Only the installation asks GitHub, not
every phone. Once that app is newer, a press downloads it and hands it to
Android, which asks once whether QubitDesk may install apps. From Android 12 on,
every update after that installs without a question: the app closes for it, and
a notification opens the new one where notifications are allowed. Below Android
12, Android asks to confirm each update.

**An app and an installation that cannot work together do not connect.** The
app says which contract it speaks when it signs in, and an installation that
does not serve it refuses, saying which of the two needs updating; the app
refuses an installation from before contracts that is too old for it in the same
words. Every app and installation speaks the first contract today, so nothing is
refused until a request between them changes. An installation whose certificate
comes from an authority of its own needs that authority installed on the phone,
as the phone's browser does.

## What it does

| Area | What you get | Read more |
| --- | --- | --- |
| **Tickets** | Teams as a tree with the roles that read and work in them; states, priorities and types an installation sorts by; owner, responsible agent, watchers and locks; articles written as they will look, with lists, tables, links and colours, and started from text modules; merge, links, files and a history of every change; searches kept under a name | [Features](doc/feature.md) |
| **Mail** | Mailboxes read every minute over IMAP, Microsoft 365 and Google through OAuth 2; answers and forwards by mail with the team's address and signature; receipts, rejections and loop protection; mail filters; contacts made for unknown senders | [Features](doc/feature.md) |
| **Service levels** | The first answer, the next one and the solution owed, counted in calendars of working hours, free days and the public holidays of seventeen countries | [Features](doc/feature.md) |
| **Customers and the portal** | Organisations with the mail domains they are known by, contacts, and a portal where a customer opens and follows their tickets | [Features](doc/feature.md) |
| **Knowledge base** | Articles in categories, each for the staff, customers signed in or anybody, searched in the portal and from the sign-in screen | [Features](doc/feature.md) |
| **Assets and changes** | A general catalog, classes whose definitions are versioned, assets kept version by version, and change management with work orders, its state machines and its priority matrix | [Features](doc/feature.md) |
| **Automation and notifications** | Macros of ticket steps, execution plans by time or by event, jobs over the tickets their criteria take; notifications per language in the app, by push and by mail | [Features](doc/feature.md) |
| **Statistics** | Opened and finished, service levels kept, average times, by team, priority, type, owner, organisation or service level, over a span of your choosing | [Features](doc/feature.md) |
| **Accounts and roles** | Roles and their rights administered at run time, an account holding as many as its work is made of; accounts taken out of use rather than deleted | [Access](doc/access.md) |
| **Sign-in** | Passwords with TOTP, passkeys, LDAP and Active Directory with synchronisation, Kerberos, OpenID Connect | [Sign-in](doc/access.md#ldap) |
| **API** | REST under `/api/v1`, described at `/api-docs`, reached with personal tokens that never outrank their owner - one of which signs the Android app in, and another an AI assistant through the Model Context Protocol | [API](doc/api.md) |
| **Operations** | Health, metrics, traces, live log, maintenance mode, backups sealed with a passphrase and restored into any of the three databases, updates, restart, a command on the server that lets the built-in administrator back in, HTTPS with Let's Encrypt, the installation's own name and logo | [Configuration](doc/configuration.md) |

## Documentation

| Page | What it covers |
| --- | --- |
| [Getting started](doc/getting-started.md) | The installer, the first sign-in, the setup wizard and the tour |
| [Features](doc/feature.md) | Everything the application does, and the rules it keeps while doing it |
| [Accounts, roles and sign-in](doc/access.md) | Rights, the administrator, API tokens, LDAP, Kerberos and OpenID Connect |
| [Security](doc/security.md) | Sessions, CSRF, passkeys, two factors, HTTPS, and what a copy of the database gives away |
| [Configuration](doc/configuration.md) | Where each setting comes from, and what the interface can change |
| [API](doc/api.md) | Connecting an app, what a refusal looks like, and what the metrics carry |
| [Architecture](doc/architecture.md) | The four layers, and the decisions that would otherwise surprise |
| [Development](doc/development.md) | The environments, and the checks a change has to pass |
| [Releases and deployment](doc/deployment.md) | How a release is made and what it carries |
| [Operations manual](deploy/OPERATION.md) | For whoever runs it: the four ways to deploy, backups, restarts, health |

Built on [GoFr](https://gofr.dev).

## License

[MIT](LICENSE).
