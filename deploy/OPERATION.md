# Running this

For whoever deploys and operates the application. It assumes nothing about the
source tree — everything here needs the files in this folder and a downloaded
artifact. If you are changing the code, the pages the
[`../README.md`](../README.md#documentation) lists are the longer documentation
and explain why things are the way they are.

## What you are deploying

One file. The web interface, the timezone database and the schema migrations are
compiled in, and the SQLite driver is pure Go, so there is no asset directory, no
Node build and no runtime to install beside it. It provisions its own database
schema on first start: there is no separate migration step to run, before or
after an upgrade.

Two listeners:

| Port | Serves | Exposure |
| --- | --- | --- |
| `8000` | the API and the web interface | behind TLS, always |
| `2121` | Prometheus metrics, **Go's `/debug/pprof/` and a `/health` that names the database** | your monitoring only, never the internet |

The second one is outside the middleware chain. It asks for no sign-in and is not
covered by TLS, so anywhere it is reachable, so is a heap dump, and so are the
address and the name of the database - for SQLite, the file's path. Bind it to a
private interface, firewall it, or switch it off under *Settings*.

**One process per database.** A second one on the same database answers
requests correctly - the migrations take a lock, and every setting is read from
the database - but it is a second application rather than a second worker. It
runs the schedule as well: up to two backups each time one falls due, so the
number kept covers fewer days, and two directory runs at once, the second
stopping part-way with a failure about an account the first had removed. And it
keeps its own rate limit, its own announcements and its own half-finished
passkey and provider sign-ins, so one begun on one process and ended on the
other has to be begun again.

## Choose a deployment

| | Command | Database | Listens on |
| --- | --- | --- | --- |
| **A** Compose | `docker compose up -d` | PostgreSQL, in the stack | `127.0.0.1:8000` |
| **B** Compose + TLS | `docker compose -f compose.yaml -f compose.tls.yaml up -d` | PostgreSQL, in the stack | `:80` and `:443` |
| **C** Single binary | `./timepulse-web` | your choice, asked on first start | `:8000` |
| **D** Bare container | `docker run …` | asked on first start | `:8000` |

A is the normal answer. B if nothing else terminates TLS. C for a small
installation without Docker, or inside systemd. D mostly for a look.

Two overlays add a service to A or B rather than being a choice of their own,
and combine with each other in any order:

| Overlay | Adds | Include it when |
| --- | --- | --- |
| [`compose.tracing.yaml`](compose.tracing.yaml) | a Jaeger to receive traces | you are about to look at where the time goes |
| [`compose.ldap.yaml`](compose.ldap.yaml) | an OpenLDAP to sign in against | you have no directory and want one — read its header first, most installations should not |

Neither sets anything on the application. Both are switched on under *Settings*
in the running instance, because that is where the setting that wins is stored.

---

## A · Compose

Copy this folder to the server. The source tree is not needed.

```bash
cp .env.example .env
$EDITOR .env            # DB_PASSWORD is required and has no default
chmod 600 .env
docker compose up -d
```

Then open `http://127.0.0.1:8000` through whatever proxy you put in front, and
sign in as `admin@local` / `changeme123`. Read *First start* below before you do.

Two things in [`compose.yaml`](compose.yaml) are deliberate and worth not
"fixing":

- **The application publishes on `127.0.0.1:8000`, not `0.0.0.0`.** Without TLS
  in front, a port on the network serves session cookies in the clear. A reverse
  proxy on the same host reaches it here; nothing else does.
- **PostgreSQL publishes nothing at all.** It is reachable from the application
  container by name. A published `5432` is how databases end up on the internet.

Because Compose sets `DB_DIALECT`, the installer is skipped — the stack comes up
straight into the application.

Pin the version rather than following `latest`, so a restart cannot become an
unplanned upgrade:

```bash
TIMEPULSE_VERSION=v1.2.3
```

## B · Compose with TLS

```bash
docker compose -f compose.yaml -f compose.tls.yaml up -d
```

Set both of these in `.env` first. Compose interpolates them with the error form,
so it **refuses to start anything** while either is missing, and `.env.example`
ships them commented out:

```bash
TLS_DOMAINS=time.example.com     # comma separated for several
TLS_EMAIL=ops@example.com
```

`TLS_EMAIL` is where Let's Encrypt sends expiry warnings. It is worth a real
mailbox: that notice is the only warning that renewal has stopped working.

The overlay then obtains certificates automatically. Two more things must be true
and neither is in any file:

- `TLS_DOMAINS` must resolve to this server **publicly**. Let's Encrypt verifies
  by connecting to it.
- Port 80 must be reachable from the internet. The challenge arrives there, and
  it also redirects visitors to HTTPS.

Certificates live on their own volume. Losing it makes every restart ask again,
against a limit of five per domain per week — after which the site has no
certificate at all.

If a proxy, load balancer or ingress already terminates TLS, leave this overlay
out. Two certificates for one name means one renewal that quietly stops working.

## C · Single binary

Download `timepulse-web` for your platform from the release, check it
against `SHA256SUMS`, and run it.

```bash
mkdir -p /opt/timepulse/configs
cd /opt/timepulse
cp /path/to/.env.binary.example configs/.env
$EDITOR configs/.env
chmod 600 configs/.env
./timepulse-web
```

**The working directory matters.** It is what `configs/` is resolved against, so
it decides where `configs/datasource.json` is written, where a relative SQLite
file lands, where the default TLS cache `configs/certs` goes, and where the
default backup folder `backups` is made. Start it from the same directory every
time.

**On Windows, the first run is refused by SmartScreen** — *unknown publisher*,
with *Run anyway* behind *More info*. Every unsigned executable gets that, and no
build setting removes it; only a code signing certificate does. Check the
download against `SHA256SUMS`, then either press through the dialog or clear the
download mark first:

```powershell
Get-FileHash .\timepulse-web_v1.2.3_windows_amd64.exe -Algorithm SHA256
Unblock-File .\timepulse-web_v1.2.3_windows_amd64.exe
```

Rolling this out to more than a handful of machines is the point at which a
certificate is worth its yearly cost — the kinds are weighed under
[*Windows says "unknown publisher"*](../doc/getting-started.md#windows-says-unknown-publisher).
A Windows service installed with `sc create` or NSSM does not show the dialog at
all, because nobody double-clicks it.

A systemd unit that gets that right:

```ini
[Unit]
Description=TimePulse
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=timepulse
Group=timepulse
WorkingDirectory=/opt/timepulse
ExecStart=/opt/timepulse/timepulse-web
Restart=on-failure
RestartSec=5s

# The application answers the request before replacing itself, and waits for
# requests in flight on shutdown - SHUTDOWN_GRACE_PERIOD, 30s by default - and
# then up to ten seconds for its HTTPS front end.
TimeoutStopSec=45s

NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/timepulse

# Only needed when this process terminates TLS itself. Without it an
# unprivileged user cannot bind 443 or 80 - see below, because the way that
# fails is the problem.
# AmbientCapabilities=CAP_NET_BIND_SERVICE
# CapabilityBoundingSet=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
```

`ProtectSystem=strict` with `ReadWritePaths` is the part that matters: the
process writes `configs/datasource.json`, the SQLite file if you chose one, the
certificate cache and the backups, all under its working directory, and when it
updates itself it writes the new binary and the files it stages beside the one
it runs, which this unit keeps in the same folder. Narrow `ReadWritePaths` to
less and the next backup or update is refused as a write to a read-only file
system.

### If this process terminates TLS

Two things to know before you switch `TLS_ENABLED=true` on a host.

**Uncomment the two capability lines.** A container gets low ports for free; a
host does not. As written, the unit runs as `timepulse` with `NoNewPrivileges=true`, so
binding 443 and 80 fails with "permission denied".

In the unit, and not with `setcap` on the binary. An update from the interface
puts a new file in the binary's place, and a capability set on the old file does
not come with it: the next start then fails to bind exactly as described below,
on an installation that had been serving HTTPS until the update.

**And that failure does not stop the process.** The service comes up,
`systemctl status` says `active (running)`, and the installation serves
**unencrypted** HTTP on `HTTP_PORT`. It is now loud about it — the bind happens
before startup returns, so the log carries
`could not start HTTPS: cannot bind :443 …; continuing without HTTPS` rather
than a line from inside a goroutine — but the unit still starts. After enabling
TLS, check the log for `serving HTTPS on :443` and actually connect to the name
over HTTPS. Do not take "the unit started" as evidence.

**The plain listener stays bound on all interfaces, and answers only this
machine.** GoFr binds every interface and offers no way to say otherwise, so the
socket is there either way. While HTTPS is being served from this process, that
port serves the loopback address the TLS front end dials from and answers
everything else with a 308 to the encrypted address — so the headers that come
with an open port, `X-Forwarded-For` and `X-Forwarded-Proto`, can no longer be
written by whoever found it. When HTTPS did **not** come up, it serves the
network as before: redirecting to a port with nothing behind it would turn a bad
configuration into an outage.

Firewalling `HTTP_PORT`, or exposing only 80 and 443 on the public interface, is
still the tidier arrangement and nothing here argues against it.

## D · Bare container

```bash
docker run -d -p 8000:8000 -v timepulse-data:/data --stop-timeout 45 \
  ghcr.io/dennis-dko/timepulse:v1.2.3
```

With no `DB_DIALECT` this serves its **installer** and waits — that is on
purpose. Setting `DB_DIALECT` skips it, which is what Compose does.

`--stop-timeout` is how long `docker stop` waits before it kills the process,
and it has to be longer than the application takes to stop: it waits for the
requests under way, `SHUTDOWN_GRACE_PERIOD`, 30 seconds by default, and then up
to ten seconds for its HTTPS front end. Without it the daemon decides:
ten seconds unless it is configured otherwise, and three on a Docker Desktop it
was measured on — either cuts off an import that is still being written. Raise
the two together.

The image bakes in exactly one variable:

```ini
DB_NAME=/data/timepulse
```

That is the path already filled in if you pick SQLite in the installer, which is
what puts the database on the volume instead of inside the container. It
configures nothing by itself, because `DB_DIALECT` is deliberately absent.

Everything else the image runs on comes from `configs/.env` inside it, at layer
1 — the ports included. It used to set `HTTP_PORT` and `METRICS_PORT` here as
well, which was the same value written twice and had one consequence worth
knowing if you are on an older image: being real environment variables they beat
a `configs/` directory mounted over the image's own, so an operator who set a
port in their own file was overridden by the image with nothing on screen to say
so. Mounting your own `configs/` now actually decides the ports.

`docker run -e HTTP_PORT=…` still wins over both, because a real environment
variable still beats a file.

Only `/data` is persistent. Anything the process writes elsewhere — including
`configs/datasource.json`, so the answer you gave the installer — disappears
with the container unless you mount it. The image keeps the backups on the
volume itself, `BACKUP_DIR=/data/backups`, as it does a SQLite database;
`-e BACKUP_DIR=…` names another folder, and as a real environment variable the
image's own also beats a `BACKUP_DIR` in a mounted `configs/.env` - the backup
card says which folder it writes to.

---

## Where configuration comes from

Four layers. The highest one that has a value wins.

| | Source | Set by |
| --- | --- | --- |
| 1 | `configs/.env` | shipped — every default |
| 2 | `configs/.$APP_ENV.env` | shipped — differences per environment |
| 3 | real environment variables | you: Compose, systemd, the shell |
| 4 | `configs/datasource.json` | the installer, and *Settings → Database* |

Layer 3 is why a deployment needs no file edits: Compose sets everything it needs
as environment variables. Layer 4 is above it on purpose — changing the database
in the interface is an explicit act, and it would be surprising for a stale
variable to override it silently. It only ever supplies `DB_*`, and only the
fields it actually holds. *Settings → Database* tries a changed connection
before writing it and keeps it only when the database answers, so a start
nobody pressed for — the host back after a power cut — does not end on a typo.
It reads what the database holds as well: a newer version of TimePulse, tables
of another application, or an empty database while the one its connection
reached up to v0.4.63 holds an installation, are refused, because that start
could not use them; any other empty database, or a SQLite file that does not
exist yet, is kept only once confirmed, because that start sets up a new, empty
installation there. The restart button and the update ask the same again just
before they replace the process, for a server that has gone away since, and
refuse a database holding another application's tables, or an empty one while
the one its connection reached up to v0.4.63 holds an installation — the restart
also one holding a newer version, which the same binary would only use blind.

A value written so it cannot be used - a word where a number belongs, a
duration without its unit, `yes` for a switch that takes `true` - falls back to
its default, and the start says so in a warning beginning `configuration:`,
naming the setting, what it held and what applies instead. That is the line to
look for when a setting seems to have no effect.

`APP_ENV` selects layer 2, and it has to come from the **real environment**: GoFr
reads it before it opens any file, so setting `APP_ENV` inside `configs/.env`
cannot select an overlay. With it unset, layer 2 falls back to
`configs/.local.env`.

**The rule that explains the rest:** anything the running application can change
lives in the **database**. For those settings an environment variable only
decides what a fresh installation starts with — it does not override an
administrator who has already changed it.

So the shipped `configs/.env` sets only what no screen can administer:

| Still in the file | Why it cannot be a screen |
| --- | --- |
| `HTTP_PORT`, `METRICS_PORT` | the listeners are bound while starting; Settings can switch the metrics endpoint off but never move its port |
| `TLS_*`, `HSTS_MAX_AGE` | same, and a wrong value makes the instance unreachable rather than merely wrong |
| `DB_DIALECT`, `DB_NAME` | this is what decides whether there is a database to store a setting in |
| `UI_ENABLED`, `AUTH_ENABLED` | either one switched off removes the screen that would switch it back |
| `SHUTDOWN_GRACE_PERIOD` | read at start by the framework, which waits that long for the requests under way when it stops |
| `APP_NAME` | read by the framework, see below; it names nothing on screen |

Six values used to sit there **as well as** in Settings — the log level, the
session lifetime, the daily cap, the two rate-limit figures and the directory
deletion ratio. They are gone from the file. Nothing changed behaviourally,
because every built-in fallback was already identical to the line that was
removed; what changed is that there is now one place per value instead of two,
and the file's copy was always the losing one.

**`APP_NAME` names nothing on screen.** Every installation is called TimePulse.
What is written under *Settings → Appearance* is added to that name after a bar,
as in *TimePulse | htp.net*. That full name appears in the header, the browser tab,
an authenticator app, a passkey prompt, the foot of an exported document and a
subscribed calendar. The browser tab can be given a shorter addition of its own.
`APP_NAME` belongs to the framework: traces are recorded under it, and
`/.well-known/health` answers with it. An authenticator app keeps the name an
account was enrolled under, so an older entry goes on showing the name it was
enrolled with.

### The two example files here

They are not interchangeable.

| File | Read by | For |
| --- | --- | --- |
| [`.env.example`](.env.example) | **docker compose** | deployments A and B |
| [`.env.binary.example`](.env.binary.example) | **the process** | deployment C |

`.env.example` carries only what the compose files interpolate — database
credentials, the image tag, the TLS domain, and the two directory passwords if
that overlay is included. Several of its values mean nothing beside a binary.
`.env.binary.example` lists what the process itself reads, with the value that
applies when the variable is absent.

Neither has to exist. The binary runs with no configuration file at all: with no
database configured it serves its installer, and everything else has a default.

### Values worth setting deliberately

```bash
# Stops the framework calling home. It defaults to ON - .env.binary.example
# writes that default out so it is visible rather than implied - so an air-gapped
# or egress-filtered deployment wants this line instead. Three destinations, one
# variable:
#   https://gofr.dev/api/ping/up   and  .../ping/down   at start and shutdown
#   https://gofr.dev/telemetry/v1/metrics                a startup document -
#     app name and version, framework and Go version, OS, architecture
GOFR_TELEMETRY=false

# Exactly "0" switches the metrics endpoint off. Any other unparseable value -
# "off", "false", "-1", empty - falls back to 2121 and switches it ON. Given what
# that port serves, the distinction is worth getting right.
METRICS_PORT=0
```

For `postgres` and `mysql` you may leave `DB_PORT` out: the application fills in
5432 or 3306 for the dialect and hands that to the database layer, so the port it
proved is the port it uses.

**Write PostgreSQL's values as they are, without quotes of your own.** The
database layer quotes each value on its way into the connection string, so a
space, a backslash or a quote in the user, the password or the database's name
arrives as typed, and an empty `DB_PASSWORD` is an empty password. A value already
in single quotes, or with a backslash before a space, a quote or a backslash, it
passes on unchanged, so that a file quoted by hand for the versions that quoted
nothing keeps working - and PostgreSQL then reads that value without the quotes
and the backslashes. MySQL's values are not quoted, and a colon in the user or an
IPv6 address without its square brackets does not survive that. The installer and
*Settings* refuse a connection the driver would read otherwise than it was typed;
an installation already running on one is not moved, and every start says so in
the log instead.

**Before updating past v0.4.63 on an empty PostgreSQL password, or one ending in
a backslash, look at which database holds the data.** Up to v0.4.63 the values
were written as they were, and such a password took the database's name for
itself, so the server opened the database named after the account - or the one
in `PGDATABASE`, where that is set: measured against a server with trust
authentication, the tables went into `postgres` while the log named the one in
`DB_NAME`. Every start since v0.3.64 has said so in the log. The versions after
it open the database in `DB_NAME`. v0.4.64 starts in an empty one as a new
installation, with the data still where it was; from v0.4.65 the start refuses
an empty `DB_NAME` while the other database holds an installation, names that
database and exits, and the installer, *Settings*, the restart and the update
refuse the same connection. Set `DB_NAME` to that database before updating, and
nothing moves.

**On MySQL, keep the zone the application runs in for the life of the
database.** The database layer opens MySQL in this process's time zone, and the
MySQL column for a moment keeps no zone, so a day - which the application holds
as midnight UTC - is stored as the clock in this process's zone read at that
moment, and read back through the same zone. A process in another zone reads it
as something else: measured, a day written by the image, which runs in UTC, was
read by a process in Europe/Berlin as the day before, and that day's totals did
not find it; a day written west of UTC is read as the day before in UTC. Setting
`TZ` on the container, or moving from the image to the binary on a host in
another zone, does exactly that. PostgreSQL and SQLite keep the moment and are
not affected.

So on MySQL the first start records its zone, by its offsets in January and July,
and a start in another one stops with a line saying both, for example:

```text
the application did not start: this MySQL database's times were written in UTC
(+00:00/+00:00) and this process runs in Europe/Berlin (+01:00/+02:00); ...
```

Start it in the zone named first - remove the `TZ` you added, or set
`TZ=UTC` for the binary. A zone with the same offsets under another name
starts. If the database holds nothing worth keeping yet, or its times have
been moved to the new zone by hand, remove the record and the next start takes
its own zone:

```sql
DELETE FROM settings WHERE key_name = 'instance.storageZone';
```

## Serving HTTPS everywhere

Two routes, and which one applies is decided by whether the name this
installation answers to is one a public authority can be asked about.

**A public name.** `TLS_ENABLED=true` with `TLS_DOMAINS`, and Let's Encrypt
issues and renews the certificate by itself. Port 80 has to stay reachable from
outside, because that is where the challenge is answered.

**Anything else** — an office network, a hostname that resolves nowhere outside
it, an address with no public name at all. Let's Encrypt cannot go there, and
that is most installations of this application. Point it at a certificate you
already have:

```bash
TLS_ENABLED=true
TLS_CERT_FILE=/etc/timepulse/fullchain.pem
TLS_KEY_FILE=/etc/timepulse/privkey.pem
```

Nothing is requested from anybody: no domain, no challenge, no authority, so
port 80 is only the redirect. The certificate can come from a company authority —
which the machines already trust, so browsers say nothing — or be made for the
purpose, which they will warn about once per machine until it is trusted. A
browser that trusts it also keeps the HSTS header for a year, and on a host it
keeps that for it offers no way past a certificate warning; if nothing renews
the certificate for you, `HSTS_MAX_AGE=0` keeps one that lapses from locking
those browsers out, and tells the ones that stored it to forget it:

```bash
openssl req -x509 -newkey rsa:2048 -nodes -days 825   -keyout privkey.pem -out fullchain.pem   -subj "/CN=timepulse.intern"   -addext "subjectAltName=DNS:timepulse.intern"
```

A certificate that cannot be read is found at the start rather than by the first
visitor, and it stops HTTPS, not the process: the log says
`could not start HTTPS: cannot read the certificate and key …; continuing without HTTPS`,
and the installation carries on over plain HTTP, as it does for a port it cannot
bind. One renewed in place is served within a minute, without a
restart: the files are looked at again from the next connection, and a pair that
does not load yet - a certificate written before its key - leaves the one in hand
in service until it does, saying so if it stays that way. `TLS_ENABLED` with
neither route configured refuses to
pretend: it says so and carries on over plain HTTP rather than claiming HTTPS it
cannot serve.

## How long a connection may be held

GoFr's own server, which answers on the plain port, bounds the time a request's
headers may take - five seconds - and nothing after it: a connection left quiet
between two requests, and a request whose body never arrives, are held for as
long as the client likes. Measured: both were still held when the client gave up
after seventy seconds. On a network you trust that costs nothing worth counting.
On one you do not, keep the plain port off it. The built-in HTTPS front end
closes a connection left quiet for two minutes, though like the plain port it
waits out a slow body, which is what lets a large import through; a reverse
proxy can bound both. With the front end, the plain port still accepts
connections wherever it can be reached, because it turns a request away only
once the request has arrived - so publish only the front end's ports.

## Behind a reverse proxy that is already there

Apache, nginx, or whatever already answers for the name. Then this process does
not serve HTTPS at all - `TLS_ENABLED=false`, which is the default - and the
proxy passes to its plain port.

### It needs a name of its own, not a path

`https://firma.example.com/timepulse/` does not work, and cannot be made to
work from the proxy side. The interface asks for `/app.js`, `/app.css`,
`/theme.js` and `/favicon.ico`, and the script's API base is `/api/v1` - all
absolute, and there is no setting that moves them. Under a sub-path the browser
would look for those at the root of the site and find whatever else is there.

So: its own hostname, or its own virtual host. Everything below assumes that.

### Which deployment

**Compose is the one built for this.** `deploy/compose.yaml` publishes the
application to the loopback interface and nowhere else:

```yaml
ports:
  - "127.0.0.1:8000:8000"
```

A proxy on the same host reaches it; the network does not. Nothing further to
close. Do *not* add `compose.tls.yaml` - that overlay is for letting this
process terminate TLS itself, which is the other arrangement.

**The single binary works too, and leaves the port open.** GoFr binds every
interface and offers no way to say otherwise, and the guard that refuses network
traffic on the plain port only runs while this process is serving HTTPS itself -
which behind a proxy it is not. So that has to be closed by hand:

```bash
sudo ufw deny 8000/tcp
```

Anything that reaches the port can also claim to be a proxy: set its own
`X-Forwarded-For`, and have no rate limit on guessing a password.

### The whole configuration

`/etc/apache2/sites-available/timepulse.conf`:

```apache
# Port 80 exists for the redirect and for certbot's challenge.
<VirtualHost *:80>
    ServerName timepulse.firma.example.com

    RewriteEngine On
    RewriteCond %{REQUEST_URI} !^/\.well-known/acme-challenge/
    RewriteRule ^ https://%{SERVER_NAME}%{REQUEST_URI} [R=308,L]
</VirtualHost>

<VirtualHost *:443>
    ServerName timepulse.firma.example.com

    SSLEngine on
    SSLCertificateFile    /etc/letsencrypt/live/timepulse.firma.example.com/fullchain.pem
    SSLCertificateKeyFile /etc/letsencrypt/live/timepulse.firma.example.com/privkey.pem

    # Whatever a caller sent for itself goes, before Apache sets its own. The
    # sign-in rate limit counts per address and reads these; left alone, the
    # caller chooses which address it is counted as.
    RequestHeader unset X-Forwarded-For   early
    RequestHeader unset X-Forwarded-Host  early
    RequestHeader unset X-Forwarded-Proto early

    # The one Apache does not add by itself. Without it this process cannot tell
    # the browser is on HTTPS: the session cookie is written without Secure and
    # no HSTS is sent.
    RequestHeader set X-Forwarded-Proto "https"

    ProxyPreserveHost On
    ProxyRequests Off

    ProxyPass        / http://127.0.0.1:8000/
    ProxyPassReverse / http://127.0.0.1:8000/

    # The announcement stream - a restart coming, an update installed - is a
    # response that deliberately never ends. Compressed, it is buffered rather
    # than delivered.
    SetEnvIfNoCase Request_URI "^/api/v1/events" no-gzip dont-vary

    ErrorLog  ${APACHE_LOG_DIR}/timepulse-error.log
    CustomLog ${APACHE_LOG_DIR}/timepulse-access.log combined
</VirtualHost>
```

```bash
sudo a2enmod proxy proxy_http headers ssl rewrite
sudo a2ensite timepulse
sudo apache2ctl configtest
sudo systemctl reload apache2
```

### Do not add security headers here

This process sends its own: a Content-Security-Policy, HSTS, `X-Frame-Options`,
`Referrer-Policy` and `Permissions-Policy`. A second CSP from the proxy does not
replace the first - a browser enforces every policy it is given, so the effect is
the strictest of both, and the interface stops working for reasons that appear in
the browser's console and nowhere else.

HSTS arrives on its own once `X-Forwarded-Proto: https` does.

### What this arrangement does not need

`ProxyTimeout` does not have to be raised for the announcement stream. It writes
a comment down an idle connection every twenty seconds, which is under every
proxy default worth naming - the browser reconnects if one is closed anyway, so
the cost of getting this wrong is reconnections rather than a broken screen.

Nothing has to be configured for WebSockets: there are none. The stream is
server-sent events over an ordinary HTTP response.

## The database has to exist first

For PostgreSQL and MySQL, **yes — create the database and the account before
pointing the application at them.** It creates its own *tables* on first start
and every migration after that; it does not create the database itself, and it
does not ask for credentials that could.

That is deliberate rather than an omission. A connection allowed to create
databases is a connection allowed to drop them, and this application would be
holding it for the rest of its life to use it once.

```sql
-- PostgreSQL
CREATE DATABASE "timepulse";
CREATE USER timepulse WITH PASSWORD 'choose-something';
GRANT ALL PRIVILEGES ON DATABASE "timepulse" TO timepulse;
-- PostgreSQL 15 and later also need the schema itself:
\connect "timepulse"
GRANT ALL ON SCHEMA public TO timepulse;
```

```sql
-- MySQL / MariaDB
CREATE DATABASE `timepulse` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'timepulse'@'%' IDENTIFIED BY 'choose-something';
GRANT ALL PRIVILEGES ON `timepulse`.* TO 'timepulse'@'%';
```

`utf8mb4` matters on MySQL: names, project titles and the notice on the sign-in
screen are whatever people type, and the older `utf8` is three bytes and cannot
store all of it.

The account needs `CREATE TABLE`, `ALTER`, `INDEX` and the ordinary read and
write rights *inside* that database — the grants above give it those. It never
needs to create a database.

**On MySQL, a migration that stops part-way has to be tidied by hand before the
next start.** MySQL commits every schema statement on its own, so a migration
that fails after its first statement - a missing right, a lost connection -
keeps what it did and loses the record that it ran, and the next start stops on
"already exists" or "Duplicate column". On a first start the database holds
nothing yet: drop and recreate it and start again. On an upgrade it holds
everybody's hours, so undo only what the failed migration added - the error
names the table or column - and start again. PostgreSQL and SQLite roll a
failed migration back and need nothing.

**SQLite creates its own file**, so there is nothing to prepare. That is what
`task dev` and the single binary use unless told otherwise.

The installer tests the connection before writing it down, so a database that
does not exist yet is reported on that screen rather than discovered at the next
start. It reads what the database holds as well, and refuses another
application's tables and a newer version of TimePulse there, while there is a
screen to say so: once the connection is written down every start opens it, and
a start that ends on it never shows the installer again. A database that already
holds an installation is started on as it is. The compose files here create the
database themselves, through the official image's `POSTGRES_DB` and
`MYSQL_DATABASE` — which is the same act, done by the container instead of by
you.

**How long it waits for the database.** The start's own check gives up after
eight seconds, whatever the server does. The connections GoFr opens afterwards
carry no such bound unless `DB_CONNECT_TIMEOUT` sets one, in whole seconds, and
it ships unset: a database that takes connections and then stops answering
holds every request that needs a new one - on PostgreSQL for as long as the
server stays silent, because lib/pq takes no deadline from the request. Set it
where the database is reached over a network that can drop it.

## First start

```text
no database configured
        │
        ▼
INSTALLER on :8000              a token, the dialect, the connection - which is
        │                       tested before it is written to
        ▼                       configs/datasource.json, then the application
                                carries on in the same process
        ▼
sign in                         admin@local / changeme123
        ▼
SETUP WIZARD                    1 change that password   (required)
        │                       2 pick the timezone      (required)
        │                       3 name the installation  (optional)
        ▼                       4 connect a directory    (optional)
create the first user           Name, email, role, password
        ▼
that person's first sign-in     lands on the welcome screen; the guided tour
                                starts by itself
```

**The setup token.** There is no account to authenticate against yet, so the
installer requires a token. It is generated and printed in the process log at
start, with the URL to open. For an unattended install set `SETUP_TOKEN`
yourself; then nothing is printed and a provisioning script can drive the page.

**Demo data**, if you choose it on the installer, where a new database starts
empty, with the demo data or from a backup - one of the three. It is filled
with four projects, eight weeks of bookings on working days up to yesterday, a
week of leave, a day off sick and two templates — written in the language the
installer was read in, and all of it in the built-in administrator's account,
which is given the *user-admin* role so that it records time as well as
administering. That is the account the browser that answered the installer is
signed into, so the demo is on screen at once. It goes only into a database
that holds no projects yet: pointed at a database in use, the start says so in
the log and adds nothing. It is meant for trying TimePulse out; for an
installation people will work in, leave the box empty, or move the built-in
administrator back to the *admin* role and delete the demo projects afterwards.

Two things about an exposed installer. `GET /install/state` needs no token and
says the instance name and the build version; whatever database prefill the
environment supplied — dialect, name, host, port, user, SSL mode — it adds only for a
request that carries the token, and the password for nobody. And it stands there
until somebody completes it, so do not leave the port open to the world while it
is sitting there.

**Change the initial password before anything else.** Until it is changed, that
account cannot issue API tokens — but it *can* reach the whole *Settings*
surface: the database connection, the directory bind, telemetry, the process log,
the restart. `changeme123` is effectively full control of the installation, not a
limited foothold. Every start says so in the log while it is still the password,
as it says so for authentication switched off and for plain HTTP.

The built-in administrator **records no time**. It sets up the installation and
manages accounts and roles; it has no projects, no entries, no overtime balance
and no reports, and the server refuses those to it by the same code that refuses
them to anybody else. Somebody who both works here and administers gets the
combined role instead of a second account.

## When nobody can sign in

**Somebody lost the phone their second factor is on.** An administrator opens
*Accounts* and presses *remove second factor* in that person's row. The code from
the authenticator app goes, every passkey of the account goes with it - most
likely on the same phone - and every session it has open ends, because that
phone may still be signed in. The person signs in with their password and sets a
second factor up again. The administration log records who did it. The button is
only on an account that has a second factor, and never on your own, which is
turned off under *My account* with a code from it.

**Nobody can sign in as `admin@local`** - its password is lost, or its second
factor with a phone, and no other account administers accounts. Run the recover
command on the server, where the application runs:

```bash
# A · B
docker compose exec app /app/timepulse-web recover

# C - from the directory the service starts in, as the user it runs as
cd /opt/timepulse && sudo -u timepulse ./timepulse-web recover

# D
docker exec <container> /app/timepulse-web recover
```

It prints a new password for `admin@local`, once. Signing in with it asks for a
password of your own before anything else. The command also removes the
account's second factor and ends every session it had, and the administration
log shows the recovery as made by *the command line on the server*.

It opens the database the server uses - `configs/datasource.json`, otherwise the
`DB_*` variables from the environment and `configs/.env` - beside the running
application, so nothing has to be stopped; run from anywhere else it finds no
configuration and says so. It needs `SECRET_KEY` where the server has it, or the
second factors sealed with it cannot be read. Whoever can run a command on the
server can read the database anyway, so this opens nothing that was closed -
which is also why there is no way to do it from outside the server.

## Settings that need a restart

Most changes apply within seconds. These do not, and appear in *Settings* as a
list of pending changes with the running value beside the stored one:

| Setting | Why | Shown as pending? |
| --- | --- | --- |
| the database connection | never swapped under live requests | yes — dialect, host, port, name, user and SSL mode |
| the database password | same | yes, as the name of the setting alone |
| metrics off | the port is bound at start | yes |
| trace exporter, collector URL, sample ratio | the exporter is built at start | yes |
| the directory sync schedule | a cron job is registered at start | yes |

Applying immediately: the log level, the operational limits, the whole directory
connection, the instance timezone, branding and the logo, maintenance mode, users
and roles.

The log level is on the same card as the metrics and tracing settings and is the
one of them that does not wait: it is applied to every line on its way out of the
process, so it holds from the next line written. The exception is a process whose
output could not be captured when it started - it says so once on its console,
`could not capture the log for the viewer` - where the level is the logger's own
again, is read at start, and is listed as pending like the others.

The connection is compared whole. It used to be compared by dialect alone, on
the grounds that a changed host is a change to the same connection — which
describes what the card *says* and answers the wrong question, because the
connection is opened once while the application starts. Moving the database to
another host is exactly as pending as moving it to another dialect, and it now
reads as one line: `postgres app@db:5432/timepulse` → `postgres app@db2:5432/timepulse`. A default port and an omitted one are the same connection here as they
are in fact, so spelling out `5432` is not reported as a change.

A changed password appears as *Database password* with nothing beside it. The
old one is not printed next to the new one on an administration screen, and the
card renders an entry with no before and after as the name of the setting alone
rather than as "none → none".

Saving the database form says which of the two it was. It reports *Settings
saved* when the comparison finds nothing and *Applied on the next start* when it
does — it used to promise a restart on every press, including on a form somebody
had only opened to look at.

**The in-application restart button reads the configuration the way a stop and a
start would.** Outside a container it replaces the process image, and what it
hands the new process is the environment this one was *started* with — not the
one it has by then, into which the configuration file's keys and the stored
settings have been written. So an edited `configs/.env` is read, a setting you
cleared back to *follow the configuration file* is restored, and deleting
`configs/datasource.json` brings the installer back. It used to hand on the
environment as it stood, and none of the three happened without a real stop and
start.

What the card lists, and the connection the button asks before it goes, are
worked out from the stored settings and from the configuration file as *this*
start read it. A connection, a key or a setting edited by hand in
`configs/.env` since is first met by the next start itself: one that does not
work ends that start, with the reason on the console, and the card said nothing
about it beforehand. A container is not affected, because its environment is
fixed when it is made.

On Windows the button is not offered at all: there is no `execve`, so the nearest
equivalent would leave a window with no application running. The card says so.

**The button does not cut off a directory synchronisation.** Pressed while a run
is removing accounts, it says so and restarts nothing; once it has been accepted,
no run starts until the process has been replaced. A run cut off part-way would
leave the accounts it had already removed, with their recorded hours, named in
no log line and in no record of a run, because both are written once a run
returns. Press it again when the run has finished.

## If the tab icon does not appear

The tab shows TimePulse's mark whatever logo is configured: the page declares
`/favicon.svg`, with `/favicon.ico` beside it for whatever asks for that by name.
A configured logo is drawn at the left of the bar after signing in, and nowhere
else.

So if a tab is empty, or still shows a logo, it is one of these two:

**The build is older than this.** Up to v0.4.16 the tab showed the configured
logo, from `/favicon`. Check the footer: it names the version.

**The browser is showing what it remembered.** Firefox keeps an icon against a
page in `favicons.sqlite` and reuses it, including the memory of a page that had
none or another. `Ctrl`+`Shift`+`R` reloads past it; *Forget About This Site*
clears it outright.

To take the browser out of it entirely, open `/favicon.svg` directly. What comes
back is what any tab is given.

## Monitoring

| Endpoint | Port | Meaning |
| --- | --- | --- |
| `/.well-known/alive` | application | the process is up |
| `/.well-known/health` | application | see below |
| `/metrics` | 2121 | Prometheus |
| `/health` | 2121 | what `/.well-known/health` leaves out: each datasource's state, the database's address and name, and its connection pool |

Two caveats that decide whether your alerting is worth anything:

- **`/.well-known/health` answers `200` even when the database is down**, and so
  does `/health` on 2121. The state is in the body, as `"status": "UP"` or
  `"DEGRADED"`. Alert on the body, not the status code.
- **`/.well-known/alive` answers `200` while the installer is running**, because
  the installer serves its page for every path. So the container healthcheck
  reports healthy for a container that is sitting on the installer with no
  application behind it. If you watch one thing, watch `/api/v1/branding` for a
  `version` field — that is the application and nothing else.

A metric is published only once it has a value. An installation that has had no
refused sign-in publishes no `timepulse_signin_failures_total` at all, rather than
publishing zero. Treat an absent series as absent — `absent()` — not as a healthy
zero.

### Tracing

[`compose.tracing.yaml`](compose.tracing.yaml) is a third overlay that runs a
Jaeger beside the application. It combines with the other two in any order,
because it only adds a service:

```bash
docker compose -f compose.yaml -f compose.tracing.yaml up -d
docker compose -f compose.yaml -f compose.tls.yaml -f compose.tracing.yaml up -d
```

**The overlay supplies the collector and nothing else.** It sets no tracing
variables on the application on purpose, because they would not be the setting
that wins: tracing is administered in the running application, and what is stored
there is applied over the environment at the next start. So switch it on under
*Settings → Logging, metrics and tracing*:

| Field | Value |
| --- | --- |
| Trace exporter | `OTLP` |
| Collector as host:port, encrypted with https:// in front | `jaeger:4317` |
| Share of traces recorded | `1` while investigating, lower if left on |

`http://jaeger:4317` means the same as the bare form. `https://` in front
encrypts the export, for a collector that serves TLS - the one in this overlay
does not, so it stays without. Any other scheme, or a path such as `/v1/traces`,
is refused: the exporter speaks OTLP over gRPC, which takes neither.

**Then restart the application.** The exporter is built while it starts, so a
saved setting does nothing until it does. All three go into it, so all three
appear in the pending list and the Settings screen offers the button.

The share used to be missing from that list — it needed the restart and nothing
said so — and this manual described the gap as though it were the design. It is
compared now.

**Reading the traces.** The browser is on `127.0.0.1:16686` and asks nobody to
sign in, so it is not published to the network — traces carry request paths and
the identifiers in them. Reach it through a tunnel:

```bash
ssh -L 16686:127.0.0.1:16686 <server>   # then http://127.0.0.1:16686
```

**Traces are held in memory and bounded** (`MEMORY_MAX_TRACES=20000`). A Jaeger
restart, a host reboot or an image upgrade takes every trace with it, including
the ones you were in the middle of reading. That is the right trade for a
debugging aid that is switched on for an afternoon; an installation that needs
traces to survive wants a badger store on a volume with a span TTL, and has to
plan that disk the way it plans the database's.

Two deliberate omissions: the OTLP port is not published, so nothing outside the
compose network can write spans; and Jaeger is **not** a startup dependency of
the application, so a broken collector can never keep TimePulse from
starting. The price of the second is that spans exported before Jaeger is ready
are dropped.

To turn it off again, drop the overlay from the command **and** set the exporter
back under *Settings*. The stored setting outlives the container, so leaving it
behind means an application starting up and failing to export, every time.

### A directory, if this installation has none

[`compose.ldap.yaml`](compose.ldap.yaml) is a fourth overlay, and the one to
think about before including. It runs an OpenLDAP beside the application:

```bash
docker compose -f compose.yaml -f compose.ldap.yaml up -d
```

**Most installations should leave it out.** The application is a directory
client, so an installation that already runs an Active Directory, an OpenLDAP or
a FreeIPA points at that one under *Settings* and needs no service here. An
installation whose people sign in with a password, a passkey or an authenticator
code needs no directory at all — adding one is a second stateful service to back
up and a second password store to keep, for the same people, and a directory
account cannot hold a passkey because its password lives in the directory. Two
cases are worth it: seeing what the feature does before pointing it at the real
directory, and genuinely having none and wanting one.

Like the collector, it sets nothing on the application: the connection is
administered under *Settings* and what is stored there is what wins. The header
of the file lists every field, and one of them is worth repeating here — the id
attribute must be `entryUUID`, not `uid` and not the mail address. slapd assigns
it and nobody can change it, so somebody who marries and changes their address
stays the same account. Keyed on the address, that person is a departure and an
arrival, and the next synchronisation deletes what the first one recorded.

Three things differ from the other overlays:

- **It needs `deploy/ldap/` beside it.** The image is built rather than pulled,
  because the OpenLDAP images most compose files reach for are withdrawn from
  Docker Hub or archived upstream. Copying `compose.yaml` and `.env` alone is
  enough for every other arrangement and is not enough for this one. It is also
  the image the test suite runs against, so every bind and search this
  repository exercises is exercised against exactly what a deployment starts.
- **Two passwords in `.env`**, both required and neither defaulted:
  `LDAP_ADMIN_PASSWORD` writes the directory and the application never sees it;
  `LDAP_BIND_PASSWORD` is the read-only account typed into the Settings card.
  They are hashed before they reach any file inside the container.
- **It comes up empty.** A suffix, an `ou=people`, and the bind account —
  no people. Invented ones would arrive in TimePulse on the first
  synchronisation, named after nobody and awkward to remove once entries hang
  off them. The header has the `ldapadd` for a real one; a `mail` attribute is
  required, because that is what an account is keyed on.

Back it up separately. It is a stateful service on the `ldap-data` volume and is
not in the database dump below:

```bash
docker compose exec -T openldap slapcat -f /etc/ldap/slapd.conf | gzip > ldap-$(date +%F).ldif.gz
```

## Signing in with Kerberos

Where the people using this sign in to a Windows domain — or hold a Kerberos
ticket some other way — their browser can present that ticket instead of a
password. It is off until a keytab is given, and it needs the directory
configured under *Settings*: a ticket says who somebody is, and the directory is
where that name becomes an account. With a keytab and no directory nothing is
offered.

The sign-in screen asks whether a ticket sign-in is on offer and, where it is,
tries one by itself. A browser that trusts this address answers with its ticket
and is signed in without seeing the form; one that does not, or holds no ticket,
is shown the form as always, with a button beside it to try again. After signing
out the screen does not try by itself in that tab — otherwise signing out would
sign straight back in.

What a ticket reaches:

- **The account a directory password sign-in reaches.** Its owner is looked up
  with the directory's user filter, first by the name in the ticket — `jdoe`,
  which the default filter finds as `uid` or `sAMAccountName` — and then as
  `jdoe@EXAMPLE.COM`, which finds an Active Directory account by its
  `userPrincipalName` once the filter asks for that attribute. An account here
  with the same address becomes the directory's, as it does when its owner
  signs in with the directory's password.
- **Only tickets of the keytab's realm.** A trusted domain's KDC can issue a
  ticket for this service too, sealed with the same key; its owner is somebody
  else whose name the directory here may happen to hold, so it is refused.
- **Not an account the directory has switched off.** A ticket stays valid for
  hours after its owner's account is disabled, and the browser presents the one
  it holds; so an Active Directory account whose `userAccountControl` says
  disabled, or whose `accountExpires` has passed, is refused at once, as its
  password would be. A directory without those attributes is not affected.
- **A second factor is still asked for.** The ticket stands in for the password
  and for nothing else: an account with an authenticator code types it in, as
  it would after a password.
- **Never the built-in administrator, and never anybody who administers** — the
  rule a directory sign-in keeps, for the same reason: the directory must not be
  a way into the installation's own administration.

### The service principal and the keytab

A browser asks its KDC for a ticket to `HTTP/` and the name in the address bar,
so the principal is named after the name people use — `HTTP/time.example.com`,
never an IP address. Give that name an A record rather than a CNAME, or
register the principal for the name the CNAME points at as well: Chrome and
Edge resolve a CNAME before asking, unless the `DisableAuthNegotiateCnameLookup`
policy says otherwise.

In Active Directory the principal belongs to an account of its own — a user with
a long random password that does not expire, and *This account supports
Kerberos AES 256 bit encryption* ticked, or tickets arrive sealed with a key the
keytab does not hold:

```powershell
setspn -S HTTP/time.example.com EXAMPLE\svc-timerecording
ktpass /princ HTTP/time.example.com@EXAMPLE.COM /mapuser EXAMPLE\svc-timerecording `
  /crypto AES256-SHA1 /ptype KRB5_NT_PRINCIPAL /pass * /out http.keytab
```

With MIT Kerberos or FreeIPA:

```bash
kadmin -q "addprinc -randkey HTTP/time.example.com"
kadmin -q "ktadd -k http.keytab HTTP/time.example.com"
```

**The keytab is the service's key.** Whoever has it can pose as this service to
every browser in the realm, so it is kept like a certificate's private key:
readable by the account the application runs as and by nobody else, never in
`.env`, never in an image. Resetting the service account's password changes the
key, and the keytab has to be made again.

### Handing it to the application

It is read once, at start. A keytab that cannot be read — a wrong path, a
permission, a file that is not a keytab — turns the sign-in off and says why,
rather than stopping an installation whose passwords still work:

```text
could not read the Kerberos keytab: ...; signing in with a ticket is off
```

and one that can be read says so as well - when a directory is already
configured to look a ticket's owner up in:

```text
signing in with a Kerberos ticket of realm EXAMPLE.COM is on
```

Without one it says that the keytab was read and that the sign-in is offered to
nobody until a directory is configured under Settings, which brings it on without
a restart.

- **A · B, compose:** add [`compose.kerberos.yaml`](compose.kerberos.yaml) and
  set `KERBEROS_KEYTAB_FILE` in `.env` to the keytab's path on the server. It is
  mounted read-only, the container runs as uid 10001, and that user has to be
  able to read it (`chown 10001 http.keytab && chmod 0400 http.keytab`). A path
  that does not exist stops the start rather than mounting an empty directory
  in its place.

  ```bash
  docker compose -f compose.yaml -f compose.kerberos.yaml up -d
  ```

- **C · single binary:** `KERBEROS_KEYTAB` in the environment file — the
  keytab's path, readable by the service's user.
- **D · bare container:** mount it and name it:
  `-v /etc/timepulse/http.keytab:/run/secrets/http.keytab:ro -e KERBEROS_KEYTAB=/run/secrets/http.keytab`.

`KERBEROS_SERVICE_PRINCIPAL` is only needed when the keytab holds keys for more
than one service: it names the one to use, `HTTP/time.example.com`, with or
without `@EXAMPLE.COM`.

### The browsers

A browser sends a ticket only to an address it has been told to trust, and that
part is set up on the clients rather than here:

- **Edge and Chrome on Windows** trust the *Local intranet* zone, or the
  addresses the `AuthServerAllowlist` policy names (`*.example.com`). A
  browser there that does not trust the address asks for a user name and
  password in a dialog of its own instead - measured with Chrome, as soon as
  the sign-in screen tries the ticket. Cancelling it leaves the sign-in form,
  and the screen does not try again by itself in that tab.
- **Chrome and Edge on macOS and Linux** need the `AuthServerAllowlist` policy.
- **Firefox** needs `network.negotiate-auth.trusted-uris`, in `about:config` or
  as `Authentication.SPNEGO` in its enterprise policies.

Over HTTPS, like everything else here: the session a ticket opens is a cookie,
and a cookie sent in the clear can be taken by whoever reads the traffic.

### When a browser falls back to the form

A refused ticket is invisible from the browser — the form simply appears — so
the reason is written to the log as a warning, prefixed `Kerberos:`. The usual
ones:

- **The clocks.** A ticket is refused when this server's clock and the KDC's are
  more than five minutes apart. Keep NTP running here.
- **The key.** "integrity verification failed" or a key version the keytab does
  not hold: the keytab is older than the service account's password, or the
  ticket was issued for another principal — a CNAME, see above.
- **NTLM rather than Kerberos.** "SPNEGO OID of MechToken is not of type KRB5":
  a browser that could not get a ticket offered NTLM inside the same header,
  which is refused - usually a machine outside the domain, or an address the
  browser does not trust.
- **Nobody by that name.** "the directory holds nobody named …": the ticket was
  good and the user filter found neither form of the name.

One case the log cannot help with: behind a proxy, a ticket that lists client
addresses is compared with the address the request arrives from, which is the
proxy's. Active Directory issues tickets without addresses, so this only
concerns a KDC configured to add them.

## Signing in through an OpenID Connect provider

Nothing here is configured in the environment: the provider is set under
**Settings** by whoever administers the installation, and read at every sign-in.
What the operator decides is whether the two can reach each other.

- **Register a confidential client** at the provider, for the authorization code
  flow, with the address the Settings card shows as the one to send people back
  to - `https://<this installation>/sign-in/openid`, as the browser reaches it.
  Behind a reverse proxy that is the proxy's address, taken from the
  `X-Forwarded-Host` and `X-Forwarded-Proto` it sends - so it has to send both
  (see *Behind a reverse proxy*). A request that claims another host gets an
  address the provider was never given, and the provider refuses it.
- **The server has to reach the provider**, not only the browser: the code is
  traded and the provider's keys are fetched from here, each request given ten
  seconds. A provider reachable from people's machines but not from this one
  sends them to its sign-in and back to an error.
- **The issuer is written exactly as the provider's tokens name it**, trailing
  slash included where it has one - Keycloak's realm address, an Entra ID tenant's
  `https://login.microsoftonline.com/<tenant>/v2.0`, Authentik's
  `https://<host>/application/o/<slug>/`, `https://accounts.google.com`. Entra
  ID's multi-tenant `common` address names no single issuer and cannot be used.
  *Test the provider* reads the discovery document from that address and says
  what failed.

A refused round is written to the log as a warning, prefixed `signing in through
the provider:`, with the provider's own reason - the sign-in screen says only
that the provider did not confirm it.

## Pushing reminders to browsers

Off until somebody who administers the installation switches it on under
**Settings → Push notifications**; nothing is configured in the environment.
Then each person chooses, browser by browser, under **My account → Reminders**.

- **The server posts to the push services of the browsers' makers**, over https
  and to nothing else: `fcm.googleapis.com` for Chrome and the browsers built on
  it, `*.push.services.mozilla.com` for Firefox, `*.push.apple.com` for Safari and
  `*.notify.windows.com` for Edge. A subscription naming any other address is
  refused, so nobody can make the installation post into its own network. A
  firewall that lets it reach only some of these reaches only those people's
  browsers.
- **A push is encrypted for the one browser it is for** (RFC 8291) and signed
  with the installation's own key (RFC 8292). The push service carries it without
  reading it, and learns that this installation sent something to that browser,
  and when.
- **The signing key** is made the first time push is switched on and kept in the
  database, sealed with `SECRET_KEY` as the second factors are. Switching push
  off keeps it, so the same browsers are reached when it is on again. Like the
  second factors it cannot be read once `SECRET_KEY` is lost or changed; nothing
  is pushed then, and the check says why in the log.
- **Each reminder is pushed in the minute it falls due** by a check that runs
  every minute while push is on. An instance that is down in that minute does not
  push that reminder later - the banner on the page still says it.

## Updating from the interface

*Settings* carries a **Version** card. It says what is running, what the newest
release is, and what can be done about it here - which differs by deployment, and
that difference is the whole of it.

| | What the card offers |
| --- | --- |
| **C** Single binary | A button. It downloads the release's binary for this platform, checks it against the `SHA256SUMS` published beside it, and puts it where the running file is. |
| **A/B/D** Container | No button. The card says a newer version exists, which command updates the image - `docker compose pull && docker compose up -d` - and that adding `compose.update.yaml` lets it do that from here. Under it, it names what that command does not take as it stands: overlays given with `-f`, as in B, which both commands need again unless `COMPOSE_FILE` in `.env` lists them; a version pinned in `TIMEPULSE_VERSION`, which has to be raised first; and a container started with `docker run`, as in D, which is pulled, removed and started again with the same options. |
| **A/B/D** Container **with `compose.update.yaml`** | A button that pulls a new image, recreates the container from it, and removes the image it replaced. Nothing is left behind. |

**Why a container without the overlay gets no button.** A binary swapped inside
a container works and does not last: it changes that container and not the image
it was made from, so the next `docker compose up -d` that recreates it brings the
old version back - which can be the moment somebody is most certain the update
took. An update that reverts on a day nobody connects to the button they pressed
is worse than no button, so the card names the command instead, and the server
refuses the request as well: a client written against the API is told the same
thing as the screen. The way to update such a deployment from its own interface
is the overlay below, which replaces the image rather than the binary.

### Updating the image from the interface

`compose.update.yaml` adds a second container that does what the application
cannot: pull an image and recreate a container from it.

```bash
docker compose -f compose.yaml -f compose.update.yaml up -d
```

or add it to `COMPOSE_FILE` in `.env` beside the other overlays. It has to see
the same set of files you deploy with, or the container it recreates is built
from a different description than the one running.

**Read this before adding it.** That container mounts the Docker socket, and
access to the Docker socket is **root on the host** - not root in a container.
Anything holding it can start a container that mounts the host filesystem. This
is why the application does not hold it and never will: it is reachable over the
network, it has a sign-in form, and it is what an attacker reaches first.

What the overlay does instead is put the privilege in a container whose entire
vocabulary is one sentence. The application writes an empty file into a shared
volume; the updater sees it and pulls, recreates and cleans up. There is no
argument to the request: the application cannot name an image, cannot name a
container, cannot pass a flag. The worst that can be asked of it by somebody who
owns the application is the update the operator already configured.

That is a real reduction and it is not zero. An installation that would rather
type two commands should leave this out, and loses nothing but the button.

**The button is there only while the updater is.** The shared volume outlives
the container that watches it, so the updater says it is there: on every round it
rewrites a file named `alive` in the volume, holding the seconds between rounds,
and the application offers the button only while that file is younger than three
rounds and ten seconds - or while an update is under way. An updater that has
been stopped, has crashed or refuses to start leaves the volume behind, and the
card then names the command instead of a button whose request nobody would read.
The updater reads its script from `update/updater.sh` beside the compose files,
so an installation whose copy predates this has no `alive`: copy the new script
there and restart the updater - `docker compose restart updater` - before or
after updating the application, and the button is back within a round.

| | |
| --- | --- |
| Image | `docker:28-cli`, pinned to a major |
| Mounts | the socket, the project directory read-only, the shared request volume, the script read-only |
| Network | none at all - the daemon does the pulling |
| Ports | none |
| Scope | `docker compose up -d --no-deps app`, which touches neither the database nor itself |

**What happens when you press it.** The application first asks the database the
new container will open - the stored connection, or the environment's - the
question its start asks first, and refuses the update if nothing answers: the
updater does not look at whether the new container comes up, and one that cannot
reach its database would go round its restart policy with the old image already
removed. The restart button and the update of a binary ask the same, before anything is announced. Then it announces a restart to every
open browser, writes the request and stops answering shortly afterwards - the
updater has recreated it. The page waits for the version to come back, the way it
waits out any restart. Two answers leave the running container exactly as it was,
and the application reads both: the registry had nothing newer, or the pull or the
recreate failed. Either way the restart announcement is taken back on every screen,
and the card says which it was - for a failure, in the updater's own words.

**Nothing newer is what a pinned version finds.** The updater pulls the tag the
compose file names. Where `TIMEPULSE_VERSION` names a version that tag does not move,
so every press finds the image already running: change `TIMEPULSE_VERSION` and recreate by
hand instead, or leave it unset to follow `latest`.

**Nothing is written into place unverified.** The download is hashed while it is
written and compared against the release's own `SHA256SUMS`, read from the same
release. This is code that will be executed as the application on the next start.

**A download that stops arriving is given up after thirty seconds of nothing.**
A slow one is not: the bound is the silence between two reads, not the length of
the whole. A mirror or proxy that sends its headers and then goes quiet ends the
install with "the download stopped arriving" instead of holding it - and the
banner announcing it - for as long as somebody keeps the tab open.

**It does not restart by itself.** Replacing the file and replacing the process
are separate acts with separate failure modes, and on Windows the second one does
not exist - so the card says which case it is. On Linux the restart button below
it applies the new version; on Windows the application has to be started again by
hand, and the card says so. Until then the card reports the downloaded version as
waiting rather than offering the same update twice.

### What everybody else sees

Everyone signed in is told, at the moment the update starts rather than after it
finished. Each browser holds one connection open to `/api/v1/events`, and the
update writes down it - so the notice arrives in the same second, on an idle
screen, without anybody polling for it.

There are three things it can say, and they mean different things to somebody in
the middle of typing:

| | What is said | Can they keep working? |
| --- | --- | --- |
| **Installing** | A new version is being downloaded and checked. | **Yes, entirely.** This takes tens of seconds and changes nothing about the running application. |
| **Restarting** | The new version is in place and this process is about to be replaced. | **For a few seconds, no.** Requests in flight fail; the page reloads itself when the application answers again. |
| **Pending** | Installed, and waiting for somebody to restart the application by hand. Windows. | **Yes.** Nothing changes until that restart happens. |

An update that fails its checks says so too, and the banner goes: a promise of a
restart that is not coming is worse than no notice at all.

**Nothing is lost that had been saved.** The restart is a process being replaced,
not a database being touched - every entry already submitted is on disk. What is
lost is a form somebody had filled in and not yet submitted, which is why the
warning comes before the download rather than with the restart: the download is
the notice period.

Requests that fail during those seconds do not raise errors on screen. The banner
already says what is happening, and a dozen red toasts on top of it would only
obscure it.

**Nothing is installed that has not been run once.** The checksum proves the
bytes are the ones the release published; it says nothing about whether they run
*here* - a build for the wrong libc, an architecture that looked right, a release
that is simply broken. So the downloaded file is executed with `--version` before
the swap, and discarded if it will not answer. This is the cheapest possible
question and it catches the failure that would otherwise be discovered by the
application not coming back.

### The file keeps its name

A release is published as `timepulse-web_v1.2.3_windows_amd64.exe`, so
a manual download says which version it is in its own name. An update installed
from the interface does not rename anything: the new version is written to the
path the running one already occupies, whatever that path is called.

A version up to v0.4.11 cannot update itself from the interface to this one:
it asks the release for its binary under a name from before the project was
called TimePulse, and releases no longer carry that name. Replace it by hand
once - stop it, put the new file where the old one was, under the name the old
one had, start it - and from then on it updates itself again.

That is deliberate and not negotiable. The path is the installation - a systemd
unit, a Windows service, a shortcut, a scheduled task and whatever scripts exist
all name it. An update that renamed the file would be an update that takes the
application offline and leaves no obvious reason why.

Which version a file is stays answerable three ways:

```bash
./timepulse-web --version
```

On Windows, right-click → *Properties* → *Details*: the published binaries carry
a version resource, so Explorer shows the new version after an update without
being asked. And the footer of the interface names it.

### Going back

The version being replaced is kept, on both platforms, beside the binary as
`timepulse-web.old`. It stays there until the *next* update, which removes it
as its first act - so there is always exactly one version to go back to, and
never two.

That matters because starting is not serving. A new version can run, pass the
check above, replace the old one, and still fail on a migration, a port already
taken, or a certificate it cannot read. At that point there is no interface to
press anything in, which is why the way back is a flag rather than a button:

```bash
./timepulse-web --rollback
# the previous version is back in place; start it again
```

It moves two files: the version that would not serve becomes
`timepulse-web.failed`, kept so it can be looked at, and `.old` takes its
name back. No database, no configuration, nothing else touched. Start it as you
normally would.

Under systemd, `systemctl stop`, roll back, `systemctl start` - the unit file
still points at the same path.

On Windows the running binary is renamed aside rather than deleted, because
Windows will not delete a file it is executing, so the same arrangement falls out
of the platform rather than being arranged.

### Switching it off

```bash
# An installation that must not reach the internet at all. On by default: an
# installation that never learns a fix exists is not safer for it.
UPDATE_CHECK=false

# Or point it somewhere reachable - a mirror, a proxy, a fork's own releases -
# rather than switching the whole thing off.
UPDATE_FEED=https://api.github.com/repos/you/your-fork/releases/latest

# Only if the check starts answering 403. See below for why it would.
UPDATE_TOKEN=
```

### When the check says 403

The feed allows a number of checks per hour **per address**, not per
installation. A dozen instances behind one office connection draw from the same
allowance, and so does everything else on that connection that talks to the same
service. Running out answers `403`, which reads as a permission problem and is
not one — nothing about this installation's rights has changed.

The card says so in those words, with what the feed itself replied open
underneath. Three ways out, in order of how much trouble they are:

1. **Wait.** The allowance refills each hour, and the message says when.
2. **Set `UPDATE_TOKEN`.** Any token the feed accepts; the count is then per
   token and far larger. It needs no permissions — this only reads a public
   release list.
3. **Point `UPDATE_FEED` at a mirror** you control, which is the answer for an
   installation that should not be asking a public service on a schedule anyway.

Nothing is broken while this lasts. The application runs on the version it has;
only the question "is there a newer one" goes unanswered.

Only an account that administers the installation and has no working day of its
own sees the card at all - the built-in administrator, or somebody holding the
admin role. Not the combined role: this replaces the bytes that will be executed,
which is a different kind of decision from changing a setting.

## Backup

The application makes its own backups, on the **Backups** card under *Settings*,
on the data tab: one now, downloaded as soon as it is made, or on a schedule
saved on the card and kept on the server, the oldest going once there are more
than the number set there.

**Every backup is sealed with `BACKUP_PASSPHRASE`.** Without one of at least
twelve characters none is made - the card says so instead - because a backup is
downloaded, and a download ends up on a laptop: an unsealed one is not offered.
The file is compressed and encrypted with AES-256-GCM under a key scrypt derives
from the passphrase; without the passphrase it is unreadable, and with any byte
changed it is refused whole.

```bash
openssl rand -base64 24    # a passphrase, for .env
```

**What a backup holds.** Every table: accounts, roles and permissions, projects,
time entries and their history, running timers, absences, plans and templates,
tokens and passkeys, the administration log, and the whole settings table -
branding and the logo, the timezone, the directory configuration including its
bind password. Not the sessions: after a restore everybody signs in again.
Second factors, the directory password, a sign-in provider's client secret and
the push key are sealed with `SECRET_KEY` where one is set, and stay sealed
inside the backup, so a restore needs that `SECRET_KEY` too - or leaves those
four behind, as *Restoring a backup* below says. Keep the passphrase and the key
together, and somewhere other than the server whose backups they open.

**Where they are kept.** `BACKUP_DIR`: `backups` beside `configs/` for a binary,
`/data/backups` in the image - its volume, `app-data` under Compose. Each file is named for
the moment it was made, in UTC - `timepulse-20261119-030000.tpbak`. That folder
is on the server the backups are of, so copy it off the server, or download the
files: a backup that burns with the disk it describes is not one.

**The schedule** is a five-field cron expression - `0 3 * * *` is three every
morning - read in the installation's timezone set under *Settings*, not the
server's clock. Empty makes no backup on its own. After every backup, made on
schedule or by hand, the oldest go until the number on the card is left.

Making, downloading and deleting a backup, and changing the plan, are in the
administration log; a download is a copy of the whole installation leaving the
server.

### Restoring a backup

A backup is restored through the **installer**, into an **empty** database of
any dialect - one made on SQLite restores into PostgreSQL, and the other way
round:

1. Start TimePulse so that it serves its installer, with the `SECRET_KEY` this
   installation is to keep - the one the backup's installation had, another, or
   none. A binary or a bare container serves the installer when no database is
   configured (see *First start*). Compose configures one itself, so run the
   application once without it, against a database volume that is new and empty:

   ```bash
   docker compose run --rm --service-ports -e DB_DIALECT= app
   ```

   The installer fills in the rest of the connection from `.env`, and prints its
   setup token in that terminal.
2. Choose the database, choose *Restore a backup into it*, choose the file and type
   its `BACKUP_PASSPHRASE`. The installer reads it whole there and then, so a
   wrong passphrase, a file that is not a backup, one cut short on its way and
   one made by a newer version of TimePulse are said on that page - the restore
   itself runs after the installer has handed over, where a refusal can only end
   the process.

   Where the backup's installation had a `SECRET_KEY` other than step 1's, its
   second factors, directory password, sign-in provider's client secret and
   push key are sealed with that key, and the installer asks for it, the way it
   asks for the passphrase. Given, it is used once: the restore seals those
   secrets again under this installation's own key, or keeps them in the clear
   if this one has none, and the old key is kept nowhere. Where that key is
   lost, choose *Without its secrets* instead: everything else comes back, the
   second factors are switched off and set up again, the directory password and
   the client secret are entered again, and browsers subscribe to
   notifications anew.
3. *Save and start*. The application migrates the database and puts the backup
   into it before anything else, and everybody signs in with the passwords they
   had. Under Compose, stop that run once it has started - Ctrl+C - and bring the
   stack up as usual with `docker compose up -d`.

A restore refuses a database that already holds an account. It is one
transaction, so a backup that fails part of the way leaves the database as the
migrations made it - and the connection the installer saved is removed again, so
the next start serves the installer and it can be tried once more.

That needs the process to see the failure. A restore killed without a word -
SIGKILL, the kernel out of memory, the power going - leaves the connection
where it was, and the next start comes up as a new installation on that
database, with the built-in administrator in it and nothing of the backup. To
try again, drop and recreate the database, which now holds an account a restore
refuses; remove `configs/datasource.json` where the installer wrote one that
outlived the process - under Compose the connection comes from `.env`, so there
is none - and start so that the installer is served, as in step 1. A Ctrl+C, or
a stop that leaves the process time to end, is a failure like any other: it
stops the restore, which is rolled back and said. Docker leaves ten seconds
before it kills.

### Backing up from outside

A server-side dump of the database is a backup too, and the one to use where
something outside the application already takes them.

**PostgreSQL or MySQL** — everything is in that server: accounts, roles and their
permissions, projects, time entries, running timers, sessions, API tokens,
passkeys, and the whole settings table, which includes branding and the logo, the
instance timezone, the directory configuration *including its bind password*,
telemetry and the operational limits. A server-side dump is the backup.

```bash
docker compose exec -T postgres pg_dump -U "$DB_USER" "$DB_NAME" | gzip > timepulse-$(date +%F).sql.gz
```

**SQLite** — the file is `<DB_NAME>.db`, with a trailing `.db` in `DB_NAME`
trimmed first. In the image that is `/data/timepulse.db` on the `/data`
volume; for a binary it is relative to the working directory. The application
runs SQLite in write-ahead logging mode, so a copy taken while the process runs
must include the `-wal` and `-shm` sidecars, or use SQLite's own backup:

```bash
sqlite3 /data/timepulse.db ".backup '/backup/timepulse-$(date +%F).db'"
```

The file is the whole installation - every account, every password hash, every
hour - so the application makes a new one readable only by the user it runs as,
and SQLite gives the sidecars the same mode. One made before it did that was
readable by every user of the machine and stays so: `ls -l` shows anything but
`-rw-------`, and `chmod 600 timepulse.db*` in its folder narrows it. A backup
copy deserves the same. On Windows the folder's permissions decide, not these.

**Two paths matter whatever the dialect:**

- `configs/datasource.json` — the connection, database password included. It is
  what decides where everything else lives.
- `TLS_CACHE_DIR` — `configs/certs` by default, `/certs` under the TLS overlay.
  Losing it means asking Let's Encrypt again, against their weekly limit.

Add `configs/.env` and any `APP_ENV` overlay if the deployment uses one.

**Back up before an upgrade** - on the card, or with a dump. Migrations run at
start-up, and they run forward only.

## Upgrading

```bash
# A · B
TIMEPULSE_VERSION=v1.3.0 docker compose up -d      # after a backup

# C
systemctl stop timepulse && cp timepulse-web_v1.3.0_linux_amd64 /opt/timepulse/timepulse-web && systemctl start timepulse
```

The schema migrates itself on the way up. There is no separate command, and
nothing to run afterwards.

Phones with the Android app are offered the newest app that fits the
installation at their next start, and that need not wait for this update. The
installation passes on the newest release's app as soon as that app speaks a
contract the installation serves, and its own release's app otherwise. It looks
this up with the release feed its update card uses, so with `UPDATE_CHECK=false`
it offers its own release's app only. A press downloads the app from GitHub and
hands it to Android, which asks to confirm it below Android 12 and installs it
without a question from Android 12 on. The phone has to reach GitHub for the
download; one that cannot is told the download failed and keeps the app it has.
An app and an installation that do not serve each other's contract refuse to
connect, and say which of the two to update.

Releases up to v0.4.2 carried a terminal client beside this binary. None does since: booking is the web interface's and the
Android app's. An update neither replaces nor removes a client already handed
out, and it knows only its own release's API, so take it out of use once the
installation runs a later version. Asked for its old `track` command, this
binary says where to book instead and exits with 2 rather than starting.

## Directory (LDAP) synchronisation

The connection is configured **in the application**, under *Settings*, not in the
environment — a second place to write it would only disagree with the first. Only
two variables exist here: `LDAP_SYNC_SCHEDULE` (empty, so no scheduled run) and
`LDAP_SYNC_MAX_DELETE_RATIO` (`0.5`).

A schedule runs on the server's clock, not in the instance timezone the
*Settings* screen administers. The shipped container sets no `TZ`, so there it is
UTC: `0 4 * * *` typed in Los Angeles for four in the morning runs at eight the
evening before. Set `TZ` on the container to move the clock, or write the
schedule in UTC. The nightly removal of expired sessions, at three, runs on the
same clock.

There is no directory service in `compose.yaml`, because this application is a
directory client: you point it at the one you already run.
`compose.ldap.yaml` runs an OpenLDAP beside it for the two installations where
that is not true — trying the feature out, and having no directory at all.
Read its header before including it; most deployments should not.

### Who may run one

Editing the directory card, testing the connection and saving it need
`settings:manage`, like every other setting. Running a synchronisation does
not: **the preview, the button and the schedule field belong to an account that
administers and has no working day of its own** - the built-in administrator, or
somebody holding the `admin` role. An account that would be refused is not shown
the card. It is shown a sentence in its place saying whose the run is, because a
card that is simply missing reads as a feature that has been removed.

The distinction is what a run does rather than what it reads. Configuring a
directory is configuration; deleting every account the directory no longer holds
along with everything those people recorded is not. The schedule sits on the
same side of that line — it is the same deletion performed later and unattended
— and it used to sit on the other one, so the caution the buttons were given
could be walked around by typing five numbers into the field between them.

An installation whose administration has been handed to a `user-admin` account
therefore keeps one thing out of that account's reach. That is deliberate: the
irreversible operation stays with an account whose only job is the installation -
the built-in one, which exists before anybody has chosen anything, or one that
was given the `admin` role on purpose.

A run reads the directory and never writes to it. It creates accounts the
directory holds and this installation lacks, and it **deletes** directory-backed
accounts the directory no longer holds — a purge, in one transaction: running
timers, time entries, that person's projects, API tokens, passkeys, sessions,
then the account. It is irreversible and it takes the recorded hours with it.
Local accounts and the built-in administrator are never touched, and nor is an
account an administrator has taken out of use: deactivating somebody who leaves
keeps their hours after their entry is gone. An account
created here stops being local the first time its owner signs in through the
directory: it is taken over, keeps no local password, and from then on a run
treats it like any other directory account.

A run also **takes out of use** a directory-backed account that Active Directory
has switched off — `userAccountControl` saying disabled, or `accountExpires`
passed — and ends its sessions. Its personal tokens and calendar addresses stop
working while it is out of use. It is put back once the directory switches it on
again, at the next run or when its owner signs in through the directory. The
account is marked as the directory's doing, and only that mark lets the
directory put it back: an account an administrator deactivated stays
deactivated until somebody activates it. Gone from the directory altogether, an
account the directory switched off is deleted like any other, and an entry that
is switched off is not created here. A directory without those two attributes
switches nobody off. `timepulse_directory_accounts_total` counts both, as
`switchedOff` and `switchedOn`.

Three guards stand between a misconfigured filter and a mass deletion:

1. A failed directory read is an error, never "the directory is empty".
2. A directory that returns zero users aborts the run rather than deleting
   everyone.
3. `LDAP_SYNC_MAX_DELETE_RATIO` refuses any run that would remove more than that
   share of the directory-backed accounts, and names the counts. `0` disables the
   check.

**Preview before you run.** The dry run reports the same candidates and, for each
one, how many time entries would be destroyed.

**A run started from the screen deletes what it asked about, or nothing.** The
button previews, names the damage, and sends the accounts it named with the run.
The run asks the directory again, and if that answer would delete anybody else -
or anybody at all, after a preview that proposed nobody - it changes nothing and
says so, with the accounts it would now take listed for another look. A scheduled
run has nobody to ask and is held by the three guards above alone, and so is an
API call that names no accounts (`POST /api/v1/settings/ldap/sync` without
`?confirmed=`).

**Whom a run removed is in the log, and nowhere else; that it removed them is
recorded for good.** Each account is one line at WARN, whoever started the run
and whichever way it ended:

```text
directory sync removed "dave@example.com" with 12 time entries
```

The account and every row that named it are gone by then, so nothing in the
database says there was ever such a person - on purpose, since erasing them is
what the run is for. What the database does keep is that the run happened: every
run that removed or added an account leaves a row in `directory_runs`, listed
under *Recent runs* on the synchronisation card and at
`GET /api/v1/settings/ldap/sync/runs` - when it ran, whether somebody confirmed
it against a preview, and how many accounts it removed, how many time entries
went with them and how many accounts it added. No log level switches that off,
and it names nobody.

So is each account a run took out of use because Active Directory switched it
off, and each it put back because the directory switched it on again, one line
at WARN beside the removals. The account stays and its row says *switched off in
the directory*, but only the log says which run did it and when - a run that
changed nobody's access but this leaves no row in `directory_runs`:

```text
directory sync took "erin@example.com" out of use: switched off in the directory
directory sync put "frank@example.com" back in use: switched on in the directory again
```

A scheduled run leaves three more
kinds of line, since it has no screen to show them on: one at WARN when a guard
refused it, saying why; one at ERROR when it failed; and at INFO when it started
and finished, and how many accounts it added. So on an installation that runs a
schedule, keep the log level at WARN or below - above it a run removes accounts,
or takes them out of use, and says nothing - and collect the log, because the
viewer under *Settings* holds only the most recent lines in memory.

A stop ends a scheduled run where it stands, at its next call to the database,
rather than letting it run on until the shutdown's deadline and closing the
database under it - so the lines for whom it had removed are written before the
process goes. What it had not reached yet, the next run does.

Expired sessions are pruned at 03:00 daily, on the server's clock like the
directory's schedule. That schedule is not configurable.

## Special modes

```bash
UI_ENABLED=false     # REST API only, no web interface
AUTH_ENABLED=false   # EVERY caller has every right
```

Both are read once at start and are deliberately not administrable: either one
switched off removes the interface that would switch it back. `AUTH_ENABLED=false`
suits a throwaway local trial and nothing else — it logs a warning on every
start, and the interface writes "Authentication disabled" in its header so nobody
mistakes it for a configured installation.

## Things that will surprise you

- **`AUTH_ENABLED=false` is not reversible for the projects created under it.**
  With enforcement off there is no "whose" to record, so a project made then has
  no owner. That is consistent while it lasts - every caller sees everything. Turn
  authentication on afterwards and those projects belong to nobody, which means
  they are visible to nobody: not in the list, not to their creator, and not to an
  administrator, because ownership *is* visibility here and there is no screen
  that reaches a project it cannot see. The time entries booked against them
  remain and still count. This is the concrete reason the mode is documented above
  as suiting "a throwaway local trial and nothing else" - the trial's projects do
  not survive the promotion.
- Parsing is forgiving, not strict: a value that cannot be used becomes its
  default and the process starts anyway. Whether anything says so depends on who
  reads the value. This application's own are named in a warning at start, with
  what applies instead - `configuration: TLS_ENABLED is "yes", which cannot be
  used here; false applies instead`. The framework reads the rest, and an
  unreadable `HTTP_PORT`, `METRICS_PORT`, `DB_MAX_IDLE_CONNECTION` or
  `DB_MAX_OPEN_CONNECTION` becomes 8000, 2121, 2 or no limit **with no
  warning**, as `LOG_LEVEL` resolves any unrecognised name to `INFO`. An
  unreadable `REQUEST_TIMEOUT` or `SHUTDOWN_GRACE_PERIOD` gets an error line, and
  a `TRACER_RATIO` it cannot read records every trace, with an error line naming
  the value.
- `TLS_ENABLED=true` with an empty `TLS_DOMAINS` logs an error and carries on
  over plain HTTP. It does not refuse to start. Neither does a TLS listener that
  cannot bind its port — see *If this process terminates TLS*.
- Changing your own password ends every other session you have, and only those.
- API tokens carry no rights of their own. Every request is evaluated against the
  owner's current role, so changing or revoking that role bites on the next call.
- Whoever holds `roles:write` can grant themselves `settings:manage`, and so can
  whoever holds `users:write`, by giving their own account a role that holds it;
  `settings:manage` is the installation. That is the cost of Settings following
  granted rights rather than the built-in account, and it is intentional — but it
  means `roles:write` and `users:write` are installation-level rights, not
  personnel ones. The directory never hands out a role holding any of the three.

## Troubleshooting

| Symptom | Cause | What to do |
| --- | --- | --- |
| `cannot reach the configured database` and the process exits | the connection was proven and refused | the message names the dialect, the name and the host. Remove `DB_DIALECT` and `configs/datasource.json` to choose interactively instead |
| The installer appears on an installation that was working | nothing is configured any more — a lost volume, or a working directory that changed | check where `configs/datasource.json` is expected to be, and do not answer the installer until you know |
| The container is healthy but nobody can sign in | the healthcheck is satisfied by the installer | ask `/api/v1/branding` for a `version` field |
| A setting was changed and nothing happened | it needs a restart | *Settings* lists what is pending. Two things used to be missing from that list — a same-dialect database change and the trace sample ratio — and both are compared now |
| TLS was enabled and the site is still plain HTTP | the listener could not bind, and that does not stop the process | check the log for `serving HTTPS on :443`; on a host, grant `CAP_NET_BIND_SERVICE` in the unit - a capability set on the binary with `setcap` is gone after the next update |
| `docker compose … -f compose.tls.yaml` refuses to start | `TLS_DOMAINS` or `TLS_EMAIL` is unset | both use the error form and are required |
| Saving the database connection appears to do nothing | it applies at the next start, on purpose | restart |
| Every page load feels slow after an upgrade | assets are revalidated, not re-sent — check that your proxy is not stripping `ETag` or `If-None-Match` | |
| A directory run refuses with a ratio message | more accounts would be deleted than the guard allows | check the base DN and the filter first. That message is almost always right |
| The `app_version` of the `app_info` metric disagrees with the footer | you are on a build from before this was fixed | the footer was always right; `/.well-known/health` names no version at all |
