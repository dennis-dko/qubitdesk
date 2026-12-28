# API

Responses are wrapped by the framework: `{"data": ...}` or `{"error": ...}`.
The full reference is at `/api-docs`; the highlights:

## Connecting an app

An app that works through this API needs two values: the installation's
address and a personal token. A token is made under *My account*, API tokens,
and the card shows both once: as text, the token's value and the address, and
together, as a QR code. The code holds a connection address:

```text
qubitdesk://connect?token=qubitdesk_...&url=https%3A%2F%2Ftickets.example.com
```

`url` is the address the browser reached the installation at when the token
was made, scheme and host without a path, and `token` is the token itself.
Both are query-encoded, and the order of the two is not to be relied on. An
app registers the scheme `qubitdesk`, so that scanning the code with the
phone's camera opens it, and from then on asks the API with
`Authorization: Bearer <token>`.

The Android app in this repository, released as
`qubitdesk-mobile_<version>.apk`, is such an app. It scans the code with
a camera screen of its own as well, and fills its connect form from the code
however it was read, and connects only once whoever holds the phone has seen the
address and agreed, because a code is a link any page could open - and an app
that connected on its own would hand somebody's token to wherever such a link
pointed.

The answer that creates a token carries the same thing for a program that makes
one itself: `connectUri`, the address above, and `qr`, the code as an SVG data
URI. Like the token's value, neither is ever shown again.

The code is the credential. Whoever photographs it acts as the account until
the token expires or is revoked, so it is shown where nobody else is looking,
and a token whose code somebody else may have seen is revoked rather than kept.

An app depends on the installation's version: what it asks for and how it reads
the answers are one release's API.
`GET /api/v1/branding` answers anybody, signed in or not, and its `version`
says which release that is.

## Formatted texts

A text somebody may format - what a ticket's article says, a text module, an
article of the knowledge base - travels in two fields: `body` in plain words,
and `bodyHtml` the same as it was formatted, empty where it was not. A team's
signature is `signature` and `signatureHtml`, and so for every such text.

A program that knows nothing of markup reads and writes the first and leaves
out the second. One that formats writes the second and leaves out the first,
because the words are read out of the markup; sent together, the two have to
say the same, or the request is refused with the second as its `param`. Words
sent alone take away the formatting the text had, which was another text's.

What is kept is what QubitDesk shows: headings, captions, paragraphs and their
alignment, lists, quotes, tables, listings, dividing lines, links to a page, a
mailbox or a telephone, and the usual marks of words, colours among them.
Whatever else the markup holds is left out, its words kept - for a picture its
`alt`, in brackets - so an answer may read differently from what was sent.

A ticket's article shows the pictures that come with it. Each is one of its
`attachments` with a `contentId`, and stands where the markup names it:

```json
{
  "bodyHtml": "<p>It stops here: <img src=\"cid:jam@example.com\" alt=\"the jam\"></p>",
  "attachments": [
    {"filename": "jam.png", "contentId": "jam@example.com", "content": "iVBORw0KGgo..."}
  ]
}
```

It may say how wide it is shown, as `width="400"`, and that the words go on
beside it, as `class="align-left"` or `align-right`. A PNG, a JPEG, a GIF, a
WebP or a BMP can stand in a text; any other file, and a picture the markup
does not name, stands beside it. The article answers with the same `contentId`
on the file, whose bytes are where every file's are.

An article that forwards another takes its files along without their being sent
again - but a picture of its text only where the forward's own `bodyHtml` shows
it as well, by the same `contentId`.

## Connecting an AI assistant

`/api/v1/mcp` speaks the [Model Context Protocol](https://modelcontextprotocol.io),
so that an assistant such as Claude can read and work its user's tickets. It is
reached with a personal token like any other client, and each of its tools is
a call of the API route it stands for, made as the token's owner: an assistant
does exactly what its user could do through the API with that token, and is
refused for the same reasons in the same words, code included. The tools are
the tickets and the knowledge base the owner reaches, and nothing else.
Deleting a ticket is not among them: an assistant that misread a request can
be corrected after any of these, and after that one it cannot.

| Tool | What it does | Route it calls |
| --- | --- | --- |
| `list_queues` | the queues your roles reach, and whether you work in each or only read it | `GET /queues` |
| `list_tickets` | the tickets in the queues you reach, a page at a time, narrowed by words, queue, state or owner | `GET /tickets` |
| `get_overview` | the tickets open, new, yours, without an owner, overdue and recently finished, in all and per queue | `GET /tickets/overview` |
| `get_ticket` | one ticket by its id | `GET /tickets/{id}` |
| `read_ticket_articles` | what was written in one ticket, oldest first | `GET /tickets/{id}/articles` |
| `search_knowledge_base` | the knowledge base's articles holding the words given, as you may read them | `GET /faq/articles` |
| `list_ticket_states` | the states a ticket can be in, each with its type and whether it is still offered | `GET /ticket-states` |
| `list_ticket_priorities` | the priorities a ticket can have | `GET /ticket-priorities` |
| `list_ticket_types` | the types a ticket can be of | `GET /ticket-types` |
| `list_assignees` | the agents a ticket in one queue may be given to | `GET /tickets/assignees` |
| `find_contacts` | the customers' contacts whose name or address holds the words given | `GET /contacts` |
| `open_ticket` | opens a ticket in a queue you work in, its first article the text given | `POST /tickets` |
| `write_in_ticket` | writes a note for the agents, or an answer the customer sees | `POST /tickets/{id}/articles` |
| `change_ticket` | changes a ticket's title, queue, state, priority, type or owner | `PUT /tickets/{id}` |

It is the protocol's streamable HTTP without a stream: a message is POSTed and
answered with JSON, nothing is sent unasked, and nothing is kept between
messages. Everything the API's middleware does it does here - the rate limit
counts a message once, maintenance turns it away, and a message carrying no
token at all is answered 401. In Claude Code:

```text
claude mcp add --transport http qubitdesk https://tickets.example.com/api/v1/mcp \
  --header "Authorization: Bearer qubitdesk_..."
```

The tokens card under *My account* says the same with the installation's own
address in it, to whoever may read tickets for an assistant to reach.

A client that can only start a local command reaches it through a bridge such
as `mcp-remote`. A token made for an assistant alone can be revoked without
disconnecting anything else, and it carries its owner's role like every token:
an assistant holding an administrator's token still reaches only the tickets
and the knowledge base, and nothing of how the installation is set up, because
no tool reaches further.

## What a refusal looks like

Every refusal names itself. The name is what something other than an English
reader can act on — the interface looks up a sentence in the reader's own
language, and a support conversation has a stable word for a thing rather than a
paraphrase of a message that has since been reworded.

```json
{
  "error": {
    "code": "probeFailed",
    "message": "the connection could not be established",
    "detail": "cannot reach the database: dial tcp 10.0.0.4:5432: connect: connection refused",
    "ref": "A7F3C2"
  }
}
```

| Field | Always? | What it is |
| --- | --- | --- |
| `code` | yes | Why, as a stable name. Never changes meaning. |
| `message` | yes | The same thing in English, for a client with no dictionary. |
| `values` | sometimes | What the sentence interpolated, kept apart so a translation can put them in its own word order. |
| `param` | field rejections | Which fields, by name, so a form can label them the way it labels everything else. |
| `detail` | failures from underneath | The original wording of whatever actually failed — a driver, a directory, a file system. Untranslatable by nature, so it is carried rather than shown. |
| `ref` | internal failures | The same string as in the log line. This is how a screenshot and a log entry are matched up. |

Two kinds of `code`. Specific ones are declared where the rule is enforced
(`deletionNeedsConfirming`, `systemRoleUndeletable`). The generic ones — the refusals that
belong to no single rule — are declared once in
[`apperror/code.go`](../internal/support/apperror/code.go): `internal`, `probeFailed`,
`unauthenticated`, `notFound`, `invalidFields`, `rateLimited`, `csrfRejected`,
`maintenance`.

Words rather than numbers, deliberately. A numbered scheme is right where the
code is all you get — a return value in a register with a table somewhere else.
These travel in a JSON body with room beside them, so the property worth having
is that the code says what it means where it is read. What is borrowed from the
numbered systems is the part that makes them work: the set is closed and nothing
may emit a reason outside it, which
`TestEveryErrorTheAPICanGiveIsNamed` checks by provoking each one against a
running instance.

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/v1/auth/login`, `/auth/logout` | Sign in and out |
| `POST` | `/api/v1/auth/token` | Exchange a personal token for a session |
| `GET` | `/api/v1/me` | Own identity and permissions |
| `PUT` | `/api/v1/me/password`, `/me/language`, `/me/timezone`, `/me/theme` | Own password, language, zone and appearance |
| `POST/PUT/DELETE` | `/api/v1/me/totp` | Two-factor enrolment |
| `GET/POST` | `/api/v1/me/tokens` | Personal API tokens |
| `GET` | `/api/v1/me/export` | Everything held about the own account |
| `GET/POST/PUT/DELETE` | `/api/v1/users`, `/users/{id}` | User administration; deleting an account that owns unfinished tickets needs `?confirm=true` |
| `PUT` | `/api/v1/users/{id}/role` | Role |
| `GET/POST/PUT/DELETE` | `/api/v1/roles`, `/roles/{id}` | Roles |
| `GET` | `/api/v1/permissions` | Every enforced permission |
| `GET/POST/PUT/DELETE` | `/api/v1/tickets`, `/tickets/{id}` | The tickets, reached through their queues: reading takes `tickets:read` and a queue the caller's roles reach, opening and changing take `tickets:create` or `tickets:write` and a queue it works in, deleting `tickets:delete`; a ticket out of reach is not found. Listing is paged - `limit` at most 200, refused above - and filters by `queue`, `state`, `unfinished`, `owner` (an id or `me`) and `q`. A ticket names its `serviceLevelId` and when it is owed its first answer and its solution, and `escalated` says a promise has run out unkept |
| `GET/POST` | `/api/v1/tickets/{id}/articles` | What is written in a ticket - a note or a call, with the minutes worked, each article listing its files |
| `POST` | `/api/v1/tickets/{id}/articles/{article}/attachments` | A file for an article that is there already, as multipart/form-data in `file`, at most 20 MB; an article written takes its files along in `attachments`, whoever writes it |
| `GET` | `/api/v1/tickets/{id}/attachments/{attachment}` | A file's bytes, always as application/octet-stream, and only through its own ticket |
| `GET` | `/api/v1/tickets/{id}/attachments/{attachment}/{name}` | The same file to be shown by a browser: a picture or a PDF under its own type and the name given, anything else as application/octet-stream |
| `GET` | `/api/v1/tickets/{id}/print?lang=`, `/tickets/{id}/articles/{article}/print?lang=` | A ticket with everything written in it, or one of its articles, as a PDF file: pictures stand in their text, moments are the caller's, and `lang` is the language of the words around it |
| `GET` | `/api/v1/tickets/{id}/history` | What happened to a ticket, by the names things had then |
| `PUT/DELETE` | `/api/v1/tickets/{id}/watch` | Watching a ticket |
| `GET` | `/api/v1/tickets/assignees?queue=` | Who a ticket in a queue can be given to |
| `GET/POST/PUT/DELETE` | `/api/v1/organisations`, `/organisations/{id}` | The companies tickets come from, by `customers:read` and `customers:write`; one that contacts or tickets belong to is made invalid rather than deleted |
| `GET/POST/PUT/DELETE` | `/api/v1/contacts`, `/contacts/{id}` | The people tickets come from; deleting one that tickets are for needs `?confirm=true`, and the tickets stay without it |
| `GET/POST/PUT/DELETE` | `/api/v1/queues`, `/queues/{id}` | Where tickets are sorted to, which role reaches each and the service level a new ticket in it starts with; anybody without `queues:write` is shown only the queues their roles reach, and one they do not reach is not found |
| `GET/POST/PUT/DELETE` | `/api/v1/ticket-states`, `/ticket-priorities`, `/ticket-types` and each `/{id}` | What tickets are sorted by; reading takes `tickets:read` or `queues:write`, changing takes `queues:write`, and what the code relies on stays as it shipped |
| `GET/POST/PUT/DELETE` | `/api/v1/calendars`, `/calendars/{id}` | When a service is given - the hours of each weekday, less public holidays and free days of its own - which a service level's minutes are counted in; takes `queues:write`, and an empty zone or place follows the installation's |
| `GET/POST/PUT/DELETE` | `/api/v1/service-levels`, `/service-levels/{id}` | What a ticket is owed - minutes of service time until the first answer, between answers and until it is solved, counted in a calendar or around the clock; read with `tickets:read` or `queues:write`, changed with `queues:write`; one in use is retired rather than deleted, and so is a calendar a level counts in |
| `GET/PUT` | `/api/v1/settings/...` | Branding, database, LDAP, sign-in provider, public holidays, metrics and tracing |
| `GET/PUT/DELETE` | `/api/v1/settings/sysconfig`, `/settings/sysconfig/{name}` | The system configuration: options with their defaults, under QubitDesk's names; every account signed in reads the external ones, `settings:manage` reads and changes all of them, and `DELETE` puts one back to its default |

## What the metrics endpoint carries

GoFr measures the machinery on its own — a histogram per HTTP request
(`app_http_response`), one per SQL query (`app_sql_stats`), a goroutine gauge —
and it does so without a line of instrumentation in this repository. Spans are
the same: every request is traced by the framework's middleware, which is why
tracing works here with no span code anywhere.

What it cannot know is whether the application is doing its job. A deployment can
serve every request in milliseconds while nobody has been able to sign in since
the directory changed. So these are recorded here as well, each because
somebody would act on it:

| Metric | Says |
| --- | --- |
| `qubitdesk_signin_failures_total` | refused sign-ins with a password or a Kerberos ticket, by reason - a passkey, a token's exchange and a provider's sign-in are not counted — `credentials` is somebody guessing, `totp` a second factor that did not take, `directory` a directory that stopped answering, `database` this installation's own database that did |
| `qubitdesk_directory_accounts_total` | accounts the synchronisation created or deleted — the one operation that removes people — and those it took out of use or put back because Active Directory switched them off or on again |
| `qubitdesk_directory_scheduled_runs_total` | what each scheduled synchronisation came to — `completed`, `refused` by a guard, or `failed`; GoFr's own `app_cron_job_success` counts all three as a success |
| `qubitdesk_tickets_opened_total` | tickets opened, by how they arrived — `note` or `phone` while agents open them by hand; the desk's load, and once mail arrives by itself the first sign that it has stopped |

None of them carries a user, an address or a ticket as a label. A label is
a time series: one per person is both a memory leak in the collector and a list
of who works here, published on a port that asks for no password.

**Before writing an alert:** a metric is published only once it has a value, so
an installation that has had no refused sign-in publishes no
`qubitdesk_signin_failures_total` at all rather than publishing it as zero. Treat an
absent series as absent — `absent()` — rather than as a healthy zero.

Operations: `/.well-known/health` and `/.well-known/alive` on the application's
own port, which is what the image's healthcheck asks — and `/metrics` on port
2121, a port of its own, outside the middleware chain, which therefore asks for
no sign-in, is not covered by TLS, and serves Go's profiling endpoints under
`/debug/pprof/` beside the metrics - and a `/health` of its own, which says what
`/.well-known/health` leaves out: each datasource's state, the database's address
and name, for SQLite the file's path, and its connection pool. Reach that one from
your monitoring, not from the internet, or switch it off under *Settings*.

This sentence used to put all three on 2121. They are not: the two health paths
answer on the application port and 404 on the metrics port, which is why
`wget http://127.0.0.1:8000/.well-known/alive` is what
[`Dockerfile`](../Dockerfile) and [`deploy/compose.yaml`](../deploy/compose.yaml) both
run.

Neither of them means as much as it looks like. `/.well-known/health` answers
`200` even when the SQL datasource is down — the state is in the body, as
`"status": "UP"` or `"DEGRADED"` — so alerting on the status code alerts on
nothing. And `/.well-known/alive` answers `200` while the **installer** is
running, because the installer serves its page for every path, so a container
sitting on the installer with no application behind it reports healthy. The
honest liveness check for "is the application actually up" is
`/api/v1/branding` carrying a `version`, which is what the release workflow's
smoke test asks.

`METRICS_PORT` switches the endpoint off only on exactly `0`. Any other value it
cannot parse — `off`, `false`, `-1`, empty — falls back to 2121 and switches it
**on**, which given what that port serves is worth getting right.
