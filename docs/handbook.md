# The Shipwick handbook

Everything Shipwick does, in one document: installation and configuration,
`deploy.yaml`, how deployments, rollbacks, health checks and routing work, and
what the security model is. The [README](../README.md) is the short version;
[shipwick.com/docs](https://shipwick.com/docs/) has the same material with a
page per topic.

## 1. What is Shipwick?

A single agent that runs on your VPS and turns a `deploy.yaml` into running,
supervised containers. It is for developers and small teams running 1–20
applications on Hetzner, DigitalOcean, OVH, EC2 or similar, who want Docker in
production without hand-rolling deploy scripts, restart logic, health checks,
rollbacks and reverse-proxy config.

- **One binary, one SQLite file.** No cluster, no control plane, no external database.
- **Docker is the runtime.** Anything that runs with `docker run` runs on Shipwick.
- **Safe by default.** A failed deployment never takes down the version that works.

## 2. Why one server?

A single server is a lot of computer. A few cores, a few gigabytes of memory
and a good network run a company's whole product for the price of a lunch a
month, and most products never need more than that. What such a server lacks
is not power but the platform around it: deploying without downtime,
restarting what crashes, knowing what is healthy, rolling back a bad release,
serving HTTPS, keeping secrets out of files, running the nightly job, taking
the backup. Teams build that platform themselves, in deploy scripts and cron
entries, and every one is different.

Shipwick is that platform, built for one server on purpose. One process, one
SQLite file, one YAML file per application. The focus is where its guarantees
come from: one lock per application, one way replicas come to exist, a proxy
that is never reloaded during a rollout, a failed deployment that never takes
down the version that works.

| | |
|---|---|
| Unit of thought | An application: one `deploy.yaml` |
| To run it | One process, one SQLite file |
| To operate it | `shipwick` in a terminal or a pipeline, a dashboard, an HTTP API |
| Scope | One server, by design |

Shipwick schedules nothing across machines. When one server is no longer
enough, you have outgrown Shipwick, and the `deploy.yaml` you wrote says
everything about the application that the next platform will ask.

## 3. Architecture

```text
              shipwick CLI / dashboard
                          │  HTTP + token
                          ▼
                    Shipwick Agent
                          │
          ┌───────────────┼───────────────┐
          ▼               ▼               ▼
    socket proxy        Caddy           SQLite
          │
          ▼
        Docker
          │
          ▼
      Containers
```

Here the agent does not hold the Docker socket: the socket proxy does, and
answers the agent the calls it makes and no other ([§12](#the-docker-socket)).

The agent owns the deployment lifecycle. Every deployment is an immutable record
moving through a state machine:

```text
PENDING → BUILDING → STARTING → HEALTH_CHECKING → HEALTHY → ACTIVE → SUPERSEDED
                 any step before ACTIVE can → FAILED → ROLLBACK → RESTORING → ROLLED_BACK
```

Replicas are replaced one at a time, each new one only after it proved healthy;
if a deployment fails half-way, the previous version is restored. A rollback
or a restore that fails itself ends in FAILED as well.
Details: [docs/architecture.md](architecture.md) · API: [docs/api.md](api.md).

## 4. Installation

On the server (Linux, with Docker already installed, ports 80 and 443 free —
no other web server or reverse proxy), as root:

```bash
curl -fsSL https://get.shipwick.com | sh
```

It asks for two optional hostnames — one for the API, one for the dashboard —
and then sets up four containers in `/opt/shipwick`: the **agent**, the
**socket proxy** it reaches Docker through, **Caddy**, and the **dashboard**.
When it is done it prints the API token, once.

```text
✓ Docker 29.8.0 with Compose 5.5.1
  The release's signature was not checked: cosign is not installed. Every file is checked against the release's checksums.
✓ Installed /opt/shipwick/compose.yml
✓ Wrote /opt/shipwick/.env
✓ Started the Shipwick services
✓ The agent is healthy
✓ Installed the shipwick CLI to /usr/local/bin/shipwick
✓ shipwick on this server is signed in

Shipwick is running.

  From your laptop or CI:   shipwick login --url https://agent.example.com
  On this server:           shipwick ps
  Dashboard:                https://dashboard.example.com
                            It asks for a token; make it one of its own:  shipwick token create dashboard --role admin
                            (not the root token from /opt/shipwick/.env, which is root on this server and never leaves it)
```

Point DNS for those hostnames, and for your applications' domains, at the
server; open ports 80 and 443 and nothing else. Certificates take care of
themselves. At Cloudflare the records must be *DNS only*, unless the agent has
a Cloudflare API token — `SHIPWICK_CLOUDFLARE_API_TOKEN`, given to the
installer like the hostnames, or added to `.env` later: see
[Behind Cloudflare](#11-caddy). Running the installer again upgrades; it never
touches an existing `.env`, and so never changes your token. What it does, step
by step, and how to test it: [scripts/README.md](../scripts/README.md). What it
does not do, and the server needs before it carries real data — SSH keys,
security updates, swap, a firewall, backups elsewhere — is in
[Preparing a server](#preparing-a-server).

**What the server needs.** Docker Engine and the Compose plugin, the plugin
in version 2.23.1 or later: an older Compose cannot read Shipwick's compose
file, and the installer says so before it changes anything. The Engine may be
as old as 20.10, the one Debian 12 packages — its package brings no Compose
plugin, which then comes from Docker's repository. Before every release the
agent's integration tests are run against Docker 20.10, 26.1, 28 and 29, and
the installer on Debian 12 and 13, Ubuntu 22.04, 24.04 and 26.04, Rocky
Linux 8, 9 and 10, Fedora and Alpine, on amd64 and arm64. The distributions
are run as containers there: what is tested is the installer with their
shell and tools, not their kernels or their own packages of Docker
([CONTRIBUTING.md](../CONTRIBUTING.md) has the table).

**On the server**, `shipwick` is installed too, and with a hostname for the
API it is signed in: the installer saves `https://<that hostname>` and the
token as a context of the user it runs as, root, in the CLI's own
configuration file. An upgrade puts the token from `.env` back into a context
that points at this server and leaves any other context, and which one is
current, alone; when only other servers are saved there, it adds nothing and
prints the `shipwick login` line instead. The context is saved without a
request to the agent, so it is there before the hostname's DNS record and
certificate are; until they are, commands on the server fail the way they
would on a laptop.

**From your laptop.** The same installation, without logging in to the server
yourself:

```bash
shipwick server install root@203.0.113.10 --agent-domain agent.example.com --dashboard-domain dashboard.example.com
```

It connects with your `ssh` (a key that logs in without a password), installs
Docker when it is missing, runs the installer with those hostnames, saves the
token it prints as a context named after the host (`--name prod` names it
otherwise) and makes it current, and ends with the DNS records to create:

```text
✓ Connected to root@203.0.113.10 (x86_64)
✓ Docker 29.8.0
Running the Shipwick installer...
  ✓ Installed /opt/shipwick/compose.yml
  ✓ Wrote /opt/shipwick/.env
  ✓ Started the Shipwick services
  ✓ The agent is healthy
  ...
✓ Shipwick is running on root@203.0.113.10
✓ Saved the API token as context 203.0.113.10 (https://agent.example.com), now current
✓ Port 80 open on 203.0.113.10
✓ Port 443 open on 203.0.113.10

Create these DNS records, DNS only (not proxied):
  A     agent.example.com  →  203.0.113.10
  A     dashboard.example.com  →  203.0.113.10

Dashboard: https://dashboard.example.com
  It asks for a token; make it one of its own: shipwick token create dashboard --role admin
  (not the root token from /opt/shipwick/.env, which is root on the server and never leaves it)

Next: in your project, run: shipwick init
      once the records exist, check the setup with: shipwick doctor
```

Running it again upgrades the server; the token is unchanged then, is not
printed again, and the context keeps the one it has. The hostnames the server
was installed with are read from its `.env`, so they need not be given again,
and the context keeps its address. `--version v0.4.0` installs that release.
Without `--agent-domain`, on a server that has no API hostname, the API is
not exposed and the context points at `http://127.0.0.1:9000`, for the tunnel
described below.

The two port lines are a probe from your machine, made once the installer
is done: a connection to 80 and to 443 at the server's address, with nothing
sent. A port that answers is open; one that refuses the connection has
nothing listening, which right after a healthy agent means the proxy is not
up yet; one that stays silent for three seconds is behind a firewall that
drops the packets — on a server that was just created, the provider's
firewall beside the machine (Hetzner Cloud Firewall, an AWS security group,
a DigitalOcean cloud firewall), which has to admit 80 and 443 over TCP and
443 over UDP. Certificates cannot be obtained until it does, and the command
says so rather than leaving it to Caddy's log. A hostname that resolves to
Cloudflare's proxy is not probed: the server's ports are then usually open to
Cloudflare alone (*Behind Cloudflare only*, §11), and the line says so.

When ssh itself fails, before any command runs, the command says what the
failure means and what to do. *Permission denied* is a server that does not
know the key ssh offered: the command runs ssh once more with `-v`, names
the key files it offered — the public half, with its fingerprint — and gives
the three ways to put a key on a server nothing of yours gets into yet:
select it when the server is created at the provider, paste it through the
provider's console or rescue system, or use the provider's own key
installation. Where the server would also take a password, `ssh-copy-id`
is named as the way to put the key there once; `shipwick` never types one. A
host key that changed is a server that was rebuilt, with the `ssh-keygen -R`
line to forget the old key — or something in the middle, which only you can
tell. A connection refused is a server still starting or SSH on another
port, named in `~/.ssh/config`; a connection that times out is a wrong
address, another port, or a firewall that admits SSH from certain addresses
only.

**Changing a setting later.** The agent's settings are the `SHIPWICK_*`
variables of the table below; on a server the installer set up, the ones
`compose.yml` reads from `/opt/shipwick/.env`. Changing one by hand is
SSH, an editor and a compose command; from your machine it is one command:

```bash
shipwick server configure root@203.0.113.10 SHIPWICK_WEBHOOK_URL=https://hooks.example.com/shipwick SHIPWICK_WEBHOOK_SECRET=…
shipwick server configure root@203.0.113.10 --unset SHIPWICK_WEBHOOK_SECRET      # or SHIPWICK_WEBHOOK_SECRET=
```

```text
✓ /opt/shipwick/.env on root@203.0.113.10: SHIPWICK_WEBHOOK_URL changed, SHIPWICK_WEBHOOK_SECRET added
✓ The agent is healthy
```

Each `KEY=value` sets or replaces that line of `.env`, `KEY=` or `--unset
KEY` removes it; then `docker compose up -d` runs there, which recreates the
agent with the new environment, and the command waits for it to be healthy
the way the installer does. It ends with what changed, by name; values are
never printed, and never become part of a command — they go to the server as
data, on the standard input of a fixed script, so a value may hold anything
but a line break. The file keeps its mode, `0600`; the token in it is not
touched. A name has to be one of the settings `compose.yml` reads from
`.env` — the ones `install.sh --help` lists, and the two hostnames; a
misspelt one, or one the compose file does not pass on, would sit in the
file and change nothing — and a value is checked as the installer
checks it, in the installer's words: a Cloudflare token with a quote in it,
a hostname with `https://` in front, the same hostname for the API and the
dashboard. `SHIPWICK_AGENT_TOKEN` and `SHIPWICK_ENCRYPTION_KEY` are not
settings (`shipwick token create`, `shipwick server rotate-key`). When
nothing in the file would change, the agent is not restarted, and the
command says so. A setting with a next step gets its line: a Cloudflare
token is checked with `shipwick doctor`, a new hostname wants its DNS
record.

On your laptop or in CI, only the CLI:

```bash
curl -fsSL https://get.shipwick.com | sh -s -- --cli
```

Or with Homebrew, on macOS and Linux: `brew install shipwick/tap/shipwick`.

On Windows, in PowerShell (Windows PowerShell 5.1 or PowerShell 7):

```powershell
irm https://get.shipwick.com/windows | iex
```

It downloads `shipwick_windows_amd64.exe` — or the Arm64 build, on a machine
with an Arm processor — and `checksums.txt` from the latest release, verifies
the binary's SHA-256 against the one the release lists, puts it at
`%LOCALAPPDATA%\Programs\shipwick\shipwick.exe` and adds that directory to
your `PATH`, once; terminals that are already open keep the `PATH` they
started with until they are opened anew. A mismatch installs nothing. A
shipwick already on your `PATH` ahead of that directory — one put somewhere
by hand — is named, because it would go on being the one that runs. A
release of your choice: `$env:SHIPWICK_VERSION = 'v0.8.1'` before the
command; or save the script ([scripts/install.ps1](../scripts/install.ps1),
a file of every release) and run it with `-Version` and `-Destination`.
Running it again upgrades, as does `shipwick upgrade`. On every push to
`main`, CI builds the CLI and the agent on Windows on Arm, starts them, runs
the unit tests there and runs this installer, which has to pick the Arm64
build of the latest release.

**Upgrading.** The server is upgraded by running the installer again, on the
server: it needs Docker there, which the CLI does not have. The CLI upgrades
itself with `shipwick upgrade`: it fetches the latest release, verifies it
against the release's checksums — and the checksums against the release's
signature, where cosign is installed — and swaps the binary in place; a binary that
came from Homebrew is left to it, and the command prints the `brew upgrade`
line instead. Either way it then compares the server's version and tells you
when the server is behind; `--check` only reports. Upgrading the server
restarts the agent; applications keep running, and a deployment that is under
way at that moment [continues afterwards](#7-deployment).

`shipwick upgrade --version v0.9.0-rc.1` installs exactly that release, a
pre-release included, in place of whatever runs now — the way to try a
release candidate, and the way back from one; the server is then compared
with that release, and the installer line it prints names it. A pre-release
ahead of the latest release counts as current afterwards: `upgrade` and
`doctor` do not offer the release it precedes until that release is out. A
development build — `shipwick --version` reads `dev`, or `v0.8.1-3-gabcdef`
for a build made past a tag — is not a release and is neither upgraded nor
told that one is available; both commands say that it is a development build.
What an upgrade does to a server, from which release, and the way back:
[Upgrading](#upgrading).

Everything the installer fetches comes from one
[release](https://github.com/shipwick/shipwick/releases) and is verified against
its checksums — `latest` is resolved to a release's tag before the first
download, so two files cannot come from two releases — and the images are
pinned to that release: the compose file names its tags, and what the pull
brought is compared with the digests the release published (its
`image-digests.txt`, signed with the rest); an image the registry serves
under the tag that is not the release's is removed again and the installer
stops with the installation as it was. So a server runs the version it
installed until you run the installer again. A specific version:
`curl -fsSL https://get.shipwick.com | SHIPWICK_VERSION=v0.3.0 sh`.

**The signature.** From 0.8.0 on, a release's `checksums.txt` is signed by
the workflow that published it. Where [cosign](https://docs.sigstore.dev/cosign/system_config/installation/)
(2.5 or later) is installed, the installers and `shipwick upgrade` verify
that signature before they use the checksums, and stop if it is not the
workflow's. Where it is not, which is every new server, they say so in one
line — the second of the output above — and go by the checksums alone, as
before. Nothing installs cosign for you, and nothing needs it. To make the check a
condition, set `SHIPWICK_REQUIRE_SIGNATURE=1` for the installer: it then
installs nothing without cosign, from a release without a signature, or from
one whose signature does not verify. Without that setting a release that
has no signature is installed with a warning — releases before 0.8.0 have
none, and the installer cannot tell one of those from a release whose
signature somebody removed. `shipwick upgrade` and `shipwick server bundle`
can, because they know which release they asked for: with cosign installed
they refuse a release from 0.8.0 on that has no signature. What the signature proves, and the commands to
check it yourself, images included: [§12](#12-security).

> **From source**, without a release: build the images on the server —
> `docker build -t ghcr.io/shipwick/agent .`,
> `docker build -t ghcr.io/shipwick/dashboard dashboard/` and
> `docker build -t ghcr.io/shipwick/caddy -f Dockerfile.caddy .` — then run
> `sh scripts/install.sh` from the checkout; build the CLI with `make build`.

**Without the installer**, the same setup is one file:
[configs/compose.production.yml](../configs/compose.production.yml), plus a `.env`
with `SHIPWICK_AGENT_TOKEN` and the hostnames.

**Reach the API without a hostname.** Leave `SHIPWICK_AGENT_DOMAIN` empty,
publish the API on the server's loopback only (the override below), and reach
it through `ssh -L 9000:127.0.0.1:9000 user@server`. Until that port is
published the agent has none: the installer saves no context, and `shipwick`
run on the server itself finds nothing at `http://127.0.0.1:9000` and says
so. With the port published it works there without a tunnel, after `shipwick
login`. To give the API a hostname later, set `SHIPWICK_AGENT_DOMAIN` in
`/opt/shipwick/.env` and run the installer again. A published port wants
Docker 28 or later: before that, Docker forwards it over the network the
applications are on, and the agent has to listen there — which is why the
installer publishes none ([Security](#12-security), "Who can reach the API").

**Your own changes** — that loopback port, a mount for registry credentials —
go into `/opt/shipwick/compose.override.yml`. Compose merges it with
`compose.yml`; the installer replaces `compose.yml` on every upgrade and never
touches the override:

```yaml
services:
  agent:
    ports: ["127.0.0.1:9000:9000"]
```

**A newer release.** The agent asks GitHub once a day which release is the
latest, and `GET /server` carries the answer: the dashboard and `shipwick
server status` say when the server is behind without a connection of their
own.

```text
Agent           v0.7.0  v0.7.1 is available  (on the server, run the installer again: curl -fsSL https://get.shipwick.com | sh)
```

The question is one request to `github.com/shipwick/shipwick/releases/latest`
and says nothing about the server (§12). It goes through the proxy and the
certificate authorities the agent was given. A server that cannot reach
GitHub notices nothing: the request gives up after 15 seconds, nothing is
logged above debug level, and the next attempt is a day later like any other.
The last answer is kept in `update-check.json` in the data directory, so a
restart asks nothing. `SHIPWICK_UPDATE_CHECK=off` stops the question; the
agent says at startup, once, that it asks and how to stop it.

### Upgrading

From every release since 0.1.0 the upgrade to this version is one step, the
installer, and needs nothing before or after it:

```bash
curl -fsSL https://get.shipwick.com | sh
```

Each of those releases was installed the way it was released, given
applications with its own CLI, and upgraded
([scripts/test-upgrade.sh](../scripts/test-upgrade.sh) does it; CI repeats it
for the last two releases). What happened on every one of them:

- **Shipwick's own containers are replaced; the applications' are not.**
  The replicas after the upgrade are the containers the old release started,
  and they are served without a deployment.
- **Requests go unanswered while the proxy's container is replaced.**
  Connections are refused for two to three seconds: with about ten requests
  a second to an application of two replicas, each on a connection of its
  own, between 9 and 21 requests failed per upgrade and none before or after
  (23 upgrades, at least one from each release, in a Docker daemon inside a
  container on a developer's machine). The agent is away a few seconds
  longer; nothing is supervised or deployed in that time, and nothing stops.
- **The agent brings its database up to date when it starts.** The history,
  the tokens, the secrets, the scheduled jobs and the backups of the old
  release are there afterwards, and a rollback goes back to a deployment the
  old release made. Volumes are Docker's and are not touched.
- **`.env` and `compose.override.yml` stay as they are**; `compose.yml` is
  replaced. Images named in `.env` (`SHIPWICK_AGENT_IMAGE` and the others)
  stay too: an upgrade does not replace an image of your own.
- **The old release's CLI keeps working** against the new agent for what it
  knew: `ps`, `deploy`, `redeploy`, `rollback`, its token. The commands and
  `deploy.yaml` keys that came later need `shipwick upgrade`.

What differs by where the upgrade starts:

| From | What the upgrade does besides | What you do |
|---|---|---|
| 1.0 | The agent gives up the Docker socket. A fourth container, the socket proxy, holds it and answers the agent the calls on its list; the agent reaches Docker through a socket the two share ([The Docker socket](#the-docker-socket)). No migration | Nothing. A server that had `compose.socket-proxy.yml` as its `compose.override.yml` keeps running, and the installer says to take the service out of the override: its list would hold a newer agent to an older one |
| 0.9, 0.10 | The same. 1.0 added no migration and renamed nothing; it is the release from which [Versions and compatibility](#versions-and-compatibility) holds | Nothing |
| 0.8 | The agent adds a column to its table of secrets (migration 22): a secret can belong to one application. The secrets stored before are the server's, as they were | Nothing |
| 0.7 | And the proxy's image gains Shipwick's own way of finding replicas, and the agent loads a configuration that uses it | Nothing |
| 0.5, 0.6 | The same | Nothing |
| 0.3, 0.4 | And the proxy changes from `caddy:2-alpine` to Shipwick's build of Caddy | Nothing |
| 0.2 | And the agent creates `encryption.key` next to `shipwick.db` and encrypts the env values of earlier deployments, once | From then on, back `encryption.key` up with `shipwick.db`: without it the database cannot be read |
| 0.1 | And the proxy joins a second network, `shipwick-services`; the replicas that run are given their application's name on it, without a restart | The same. `agent`, `caddy`, `dashboard` and `localhost` are no longer names an application can be deployed under |

Not walked this way: the packages, `--bundle`, and an installation with a
compose file of its own.

**Going back to the release before** is the installer with that version:

```bash
curl -fsSL https://get.shipwick.com | SHIPWICK_VERSION=v0.7.0 sh
```

Two things can stand in the way, and the installer deals with both.

The proxy starts from the configuration it saved last, and one saved by a
newer release may name a part the older proxy does not have; the older proxy
then does not start. The installer removes that file, and the agent loads the
routes again within seconds ([§11](#11-caddy) has the command for an
installation without the installer). Going back costs the same seconds
without the proxy as going up.

An agent refuses a database that a newer release has added to: it does not
guess at what it does not know. Whether a release adds to the database is in
its changelog, under *Changed*. When it has, the installer finds the older
agent refusing, starts the newer release again, and says so:

```text
✗ The agent of this release cannot read the database: the release that ran here has added to it.
  That release was started again; the proxy was replaced twice, and requests went unanswered for some seconds.
  Going back takes the agent's data as it was before the upgrade: docs/handbook.md, "Upgrading".
```

Measured the same way twice, 43 and 50 requests failed, within five and
seven seconds. To be able to
go back across such a release, copy the agent's data before you upgrade —
the agent is stopped for the copy, the applications are not:

```bash
cd /opt/shipwick
docker compose stop agent
docker run --rm -v shipwick_agent-data:/data -v /root:/to busybox \
  tar -czf /to/shipwick-before-upgrade.tar.gz -C /data shipwick.db encryption.key
docker compose start agent
```

and put it back before the installer of the older release runs:

```bash
cd /opt/shipwick
docker compose stop agent
docker run --rm -v shipwick_agent-data:/data -v /root:/from:ro busybox sh -c '
  rm -f /data/shipwick.db-wal /data/shipwick.db-shm &&
  tar -xzf /from/shipwick-before-upgrade.tar.gz -C /data'
curl -fsSL https://get.shipwick.com | SHIPWICK_VERSION=v0.7.0 sh
```

The older agent then knows what the copy knows. An application deployed
since is brought back to the deployment the copy has as its last: the
containers of the later one are removed and those of the earlier one
started. What was stored since — secrets, tokens, history — is not in the
copy, and the volumes are as the newer release left them.

### Versions and compatibility

Shipwick's version is `major.minor.patch`. From 1.0 on:

**A patch fixes.** `1.2.3` to `1.2.4` changes nothing anyone has to relearn:
no new key, flag or endpoint, and nothing that behaves differently on purpose
except what the changelog lists as fixed.

**A minor adds.** `1.2` to `1.3` may bring new keys of `deploy.yaml`, new
commands and flags, new endpoints and fields, and a migration of the
database. It removes or renames nothing in `deploy.yaml`, the API or the CLI.
A key, field, flag or command that is to go is marked deprecated in the
changelog of a minor and keeps working, with the same meaning, through that
minor and every later 1.x.

**Only a major may break.** 2.0 is the first release that may remove what a
1.x deprecated or change what something means, and it comes with a written
upgrade.

What that covers, surface by surface:

**`deploy.yaml` and `shipwick.yaml`.** Every key 1.0 accepts, every 1.x
accepts with the same meaning, the same units and the same defaults; the
table in [§6](#6-deployyaml) is the list. New keys are optional, so a
document that deployed under 1.0 deploys under every 1.x without a change.
An unknown key stays an error: a key a newer release added is refused by an
older agent with its name and line, never dropped.

**The API.** `/api/v1` stays, and so does everything [docs/api.md](api.md)
describes: the paths, the fields and their types, the status codes, the error
codes and the envelope. Fields and endpoints are added, never removed or
renamed within 1.x. A list is `[]` when there is nothing in it, never absent.
An agent answers an endpoint it does not have with `404 ENDPOINT_NOT_FOUND`,
and a client reads a field it does not know as absent — this agent does not
say — never as a fact.

**The on-disk format.** `shipwick.db` changes only by a migration the agent
applies when it starts, and the changelog names it under *Changed*, as the
table under [Upgrading](#upgrading) does for the releases so far.
`encryption.key`, `agent-token.sha256`, the export file and the backup file
keep their formats: an export or a backup written by one 1.x is read by every
later one. Going back across a migration is not possible: an agent refuses a
database newer than it supports, in words, and the installer puts the release
that ran back. *Going back to the release before*, above, says what happens
and how to keep a copy that lets you go back anyway.

**The CLI and the agent.** A 1.x CLI works against any 1.x agent. A command
the agent does not know is refused with a sentence that says the agent is
older than the CLI and names the command that shows both versions; an older
CLI keeps every command it had against a newer agent, which answers its
requests as it always did. `shipwick server status` says when the two are of
different minors and which one to upgrade. The installer brings the server's
own CLI to the agent's version.

**Support.** Only the latest release is supported. A fix, a security fix
included, is released as the next patch of the latest minor; nothing is
backported to an older minor. The upgrade to the latest release is one step
from any 1.x — the installer, as it has been from 0.1.0 — and that is what
makes one supported release enough.

**What is not promised.** The numbers in this handbook — what one server
carries, how long a rollout or an upgrade takes — are measurements of the
machine they name, not limits, and move with the machine. The wording of the
CLI's output and of the agent's log lines, and the dashboard's pages, may
change in a minor; a pipeline reads the CLI's exit code, or the API. The Go
packages under `agent/internal` and `cli/internal` are not an API.

What is frozen, surface by surface, and the reasons:
[docs/architecture.md](architecture.md#what-10-freezes). What a change to one
of these surfaces has to carry: [CONTRIBUTING.md](../CONTRIBUTING.md).

### Installation from a package

The agent is also published as a Debian and an RPM package, for a server where
it should be a service of the host — started by systemd, upgraded by the
package manager, its output in the journal — instead of a container. Each
release has `shipwick-agent_amd64.deb`, `shipwick-agent_arm64.deb`,
`shipwick-agent_amd64.rpm` and `shipwick-agent_arm64.rpm`, listed in its
`checksums.txt` (which is signed: [§12](#12-security) has the command that
verifies it):

```bash
curl -fsSLO https://github.com/shipwick/shipwick/releases/latest/download/shipwick-agent_amd64.deb
curl -fsSL https://github.com/shipwick/shipwick/releases/latest/download/checksums.txt | grep shipwick-agent_amd64.deb | sha256sum -c
sudo apt install ./shipwick-agent_amd64.deb        # or: sudo dnf install ./shipwick-agent_amd64.rpm
```

**What the package installs:** the agent as `/usr/bin/shipwick-agent`; a
systemd unit, `shipwick-agent.service`; its settings in
`/etc/shipwick/agent.env`, written on the first installation with a generated
API token, readable by root only, and never touched again; its data in
`/var/lib/shipwick`; and a compose file for the proxy and the dashboard,
`/usr/share/shipwick/compose.yml`. It starts nothing and enables nothing: the
agent needs Docker, and when it runs is your decision.

**What it does not:** Docker, which you install from your distribution or
from Docker (the package recommends it and does not depend on one packaging
of it); the CLI (`curl -fsSL https://get.shipwick.com | sh -s -- --cli`); and
the proxy and the dashboard as programs of the host. Those two stay
containers. Caddy finds the replicas of an application by name on a Docker
network, which a Caddy installed on the host cannot do; static applications
are copied into its container and requests are counted from its output. The
dashboard needs Node, which the package does not bring. The compose file
starts both, pinned to the package's version.

```bash
systemctl enable --now shipwick-agent
docker compose --env-file /etc/shipwick/agent.env -f /usr/share/shipwick/compose.yml up -d
```

In that order: the agent creates the three Docker networks the compose file
joins. The agent finds the proxy by the compose project `shipwick` and the
service `caddy`, and talks to it through a socket in `/run/shipwick`.

**Where the API listens.** As installed, on `127.0.0.1:9000`: the CLI on the
server reaches it (`shipwick login --url http://127.0.0.1:9000`), and a
laptop through an SSH tunnel. The proxy and the dashboard are containers, and
a container does not reach the host's loopback. With `SHIPWICK_AGENT_DOMAIN`
set, the agent also listens on the address the server has on the
`shipwick-control` network, which is where the proxy is sent; there it
answers the addresses of that network only. For the dashboard, the agent
listens on the address of Docker's bridge instead of loopback — `ip -4 addr
show docker0` shows it, `172.17.0.1` unless Docker was configured otherwise:

```bash
# /etc/shipwick/agent.env
SHIPWICK_LISTEN_ADDR=172.17.0.1:9000
SHIPWICK_AGENT_DOMAIN=agent.example.com
SHIPWICK_DASHBOARD_DOMAIN=dashboard.example.com
```

then `systemctl restart shipwick-agent`. Those addresses are reachable from
the containers of this server and from nowhere else, and the agent refuses
the containers of applications there ([Security](#12-security), "Who can
reach the API"); a firewall on the server that filters traffic from Docker's
networks (`ufw`, `firewalld`) must let port 9000 through from the
`shipwick-control` network. The API is plain HTTP: never give it a public
address.

**The agent runs as root, and holds the Docker socket itself.** It drives
Docker through Docker's socket, and whoever may do that can start a container
that owns the host: a user of its own in the `docker` group would be root in
everything but name, and the proxy's admin socket and root's `docker login`
credentials would need opening up for it. The unit takes away what the agent
does not need instead: it cannot gain privileges, `/usr`, `/boot` and `/etc`
are read-only to it, home directories are read-only, and it has a `/tmp` of
its own. A `SHIPWICK_BACKUP_DIR` must therefore lie outside those, under
`/var` or `/srv`. The socket proxy that stands between the agent and Docker
on a server the installer set up ([The Docker socket](#the-docker-socket))
is a container of that installation's compose file; the package has no
container for the agent to depend on and keeps the arrangement a process of
the host has always had. The agent says so: `socket: "direct"` in
`GET /server`, "holding the Docker socket" in `shipwick server status`, and
a hint in `shipwick doctor` that names the package as one of the two places
this is expected.

**Upgrading** is installing the newer package: the agent is restarted when
it was running, `agent.env` stays as it is, and the compose command above,
run again, brings the proxy and the dashboard to the same version. Coming
from 0.7 the command is not optional: it moves both onto the
`shipwick-control` network, and until it has run the agent refuses them as
it refuses any container that calls from an application network. The
update notice names the installer; on such a server the package is what to
install. **Removing** the package stops the agent and leaves the
applications running, unsupervised; `agent.env` goes with `apt purge`, and
`/var/lib/shipwick` — the database and the key that decrypts it — is never
removed by the package.

An installation made by the installer and one made from a package are two
installations: the first keeps its data in a Docker volume, the second in
`/var/lib/shipwick`. To move from one to the other, [export and
import](#moving-to-a-new-server).

**SELinux** — reasoned, not run: the packages were installed and run on
Debian and Rocky Linux in containers (`scripts/test-package.sh`), where
nothing enforces. On Rocky Linux and RHEL with SELinux enforcing, a service
systemd starts from a binary no policy module describes runs as
`unconfined_service_t`, which SELinux leaves alone, and the package ships no
module: the agent's connection to Docker's socket, its files under
`/var/lib/shipwick` and its connection to the proxy's socket in
`/run/shipwick` are all permitted on its side. What is expected to be denied
is on the containers' side, and only once Docker labels them
(`"selinux-enabled": true` in `/etc/docker/daemon.json`, which Docker's own
packages leave off): the proxy, as `container_t`, creating its admin socket
in `/run/shipwick`, a directory of the host labelled `var_run_t` — in
`ausearch -m AVC -ts recent` a `denied { create }` with `tclass=sock_file`
— and the dashboard connecting to the agent's port, should that port's type
be one containers may not connect to. For the first, `:z` on the mount
(`/run/shipwick:/run/shipwick:z`) labels the directory `container_file_t`;
the package replaces `compose.yml` at each upgrade, so keep the change in a
copy of the file and start the proxy from that. For the second, `setsebool
-P container_connect_any 1` lets containers connect to any port of the host.
For anything else, `ausearch -m AVC -ts recent | audit2allow -M
shipwick-local && semodule -i shipwick-local.pp` writes and installs a local
module that allows exactly what was denied; read it before installing it.
Confining the agent itself would be a policy module of your own.

Every row is read by the agent from its environment. On a server the
installer set up, `compose.yml` hands the agent the rows `install.sh --help`
lists, from `.env`; the rest it decides itself — the listen address, the data
directory, `SHIPWICK_CADDY_ADMIN`, `SHIPWICK_LOG_FORMAT` (`json`) — and a
change to one of those is a `compose.override.yml`. The package reads every
row from `/etc/shipwick/agent.env`.

| Variable | Default | |
|---|---|---|
| `SHIPWICK_AGENT_TOKEN` | generated | API bearer token, min. 16 characters |
| `SHIPWICK_LISTEN_ADDR` | `127.0.0.1:9000` | Loopback by default, on purpose. The container image sets `0.0.0.0:9000`, which the agent narrows to its address on the `shipwick-control` network and loopback: the proxy and the dashboard reach it there, applications do not (§12), and the compose file publishes no port. An address set here is used as it is |
| `SHIPWICK_DATA_DIR` | `/var/lib/shipwick` | SQLite database (`shipwick.db`), token hash, encryption key, the log archive (`logs/`), backups and exports unless `SHIPWICK_BACKUP_DIR` says otherwise (`backups/`), the exports a standby fetched (`standby/`), the last answer about newer releases (`update-check.json`), and the uploaded folders of static applications (`uploads/`) until they are deployed. Off Linux, the default is `shipwick` in the user's configuration directory |
| `SHIPWICK_ENCRYPTION_KEY` | generated | Key that encrypts `env` values, stored secrets, registry passwords, certificate keys and the secret values a deployment referred to in the database, 64 hex characters. Unset: `encryption.key` in the data directory, created on first start and replaced by `shipwick server rotate-key` (§12) |
| `SHIPWICK_DOCKER_NETWORK` | `shipwick` | Network application containers join. The other two are named after it: `<network>-services`, where applications are found by name, and `<network>-control`, where the API is reached |
| `SHIPWICK_CADDY_ADMIN` | — | Caddy's admin endpoint: `unix//run/caddy/admin.sock` (recommended) or `http://127.0.0.1:2019`. Unset: domains are recorded but not served |
| `SHIPWICK_AGENT_DOMAIN` | — | Serve the agent's API over HTTPS at this hostname, through Caddy |
| `SHIPWICK_DASHBOARD_DOMAIN` | — | Serve the dashboard over HTTPS at this hostname, through Caddy |
| `SHIPWICK_DASHBOARD_UPSTREAM` | `dashboard:3000` | Where Caddy reaches the dashboard |
| `SHIPWICK_AGENTS` | — | Read by the dashboard, not the agent: the servers one dashboard shows, as `name=URL` pairs separated by commas or spaces, at most 20 servers, names of at most 40 characters (`production=http://agent:9000,staging=https://agent.staging.example.com`). Unset, the dashboard shows the server it runs on (`SHIPWICK_AGENT_URL`, which the compose file sets). See [Dashboard](#dashboard) |
| `SHIPWICK_PROXY_TLS_ADDR` | `caddy:443` | Where the agent reaches Caddy's TLS port, to report each hostname's certificate (§11) |
| `SHIPWICK_WEBHOOK_URL` | — | Where to post notifications: a Slack or Discord webhook, or any HTTPS endpoint (`http` only for `localhost` and private addresses). See [Being told](#7-deployment) |
| `SHIPWICK_WEBHOOK_SECRET` | — | Signs each notification (`X-Shipwick-Signature: sha256=<HMAC of the body>`), so your endpoint can tell it came from the agent |
| `SHIPWICK_ALERT_MEMORY_PERCENT` | `90` | A replica at or above this share of its `resources.memory` raises an alert, see [Alerts](#7-deployment). A whole number from 50 to 100 |
| `SHIPWICK_ALERT_DISK_PERCENT` | `85` | The disk that holds the data directory raises an alert when it is this full. A whole number from 50 to 94; at 95 the alert turns critical, whatever is set here |
| `SHIPWICK_LOG_RETENTION_DAYS` | `14` | How long the last output of an ended container stays in the log archive, in days after it ended, from 1 to 365. See [Output that outlives its container](#output-that-outlives-its-container) |
| `SHIPWICK_LOG_RETENTION_SIZE` | `1gb` | What the log archive may take on the disk, as `500mb` or `2gb`, at least `6mb`; over it, the application that holds the most loses its oldest entries. `0` keeps nothing |
| `SHIPWICK_CLOUDFLARE_API_TOKEN` | — | A Cloudflare API token with *Zone → Zone → Read* and *Zone → DNS → Edit* on your zones, those two exactly. Certificates are then obtained through a DNS record: hostnames can stay behind Cloudflare's proxy, and can be wildcards. The agent checks what the token can do when it starts, and `shipwick doctor` on request. Needs `SHIPWICK_CADDY_ADMIN` — see [Behind Cloudflare](#11-caddy) |
| `SHIPWICK_BACKUP_DIR` | `<data dir>/backups` | Where the backups the agent takes are kept on the server, a path inside the agent's container: the directory on the host it should land on is mounted in `compose.override.yml`. Carried into `.env` by the installer when it is set, and changed with `shipwick server configure`. See [Backups the server takes](#backups-the-server-takes) |
| `SHIPWICK_BACKUP_PASSPHRASE` | — | Encrypts every backup, and is what allows the agent's own database and encryption key to be backed up at all. At least 12 characters. Keep a copy somewhere that is not this server: without it the backups cannot be read |
| `SHIPWICK_BACKUP_S3_ENDPOINT` | — | An S3-compatible service the backups are also sent to: `https://s3.eu-central-1.amazonaws.com`, `https://<account>.r2.cloudflarestorage.com`, … Needs the next three as well |
| `SHIPWICK_BACKUP_S3_BUCKET` | — | The bucket; it must exist |
| `SHIPWICK_BACKUP_S3_ACCESS_KEY_ID`, `SHIPWICK_BACKUP_S3_SECRET_ACCESS_KEY` | — | Credentials that may put, get, list and delete objects in the bucket. Never logged |
| `SHIPWICK_BACKUP_S3_REGION` | `auto` | The region requests are signed for; AWS wants the bucket's own |
| `SHIPWICK_BACKUP_S3_PREFIX` | — | Put in front of every object's key: one bucket for several servers, each under its own prefix |
| `SHIPWICK_EXPORT_SCHEDULE` | — | A five-field cron expression, UTC: when an [export of the whole server](#moving-to-a-new-server) is written to where backups go. Needs `SHIPWICK_BACKUP_PASSPHRASE` |
| `SHIPWICK_EXPORT_KEEP` | `3` | How many of those exports are kept, 1 to 100 |
| `SHIPWICK_STANDBY_SCHEDULE` | — | Makes the server a [standby](#a-second-server-kept-ready): when it imports the newest export from the bucket, with every application stopped. Needs the `SHIPWICK_BACKUP_S3_*` variables and the passphrase of the server it stands by for; its own backups then stay on its disk. Not together with `SHIPWICK_EXPORT_SCHEDULE` |
| `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY` | — | The proxy the agent's own requests go through — the webhook, the bucket, the sign-in provider — and Caddy's. Not the Docker daemon's, which pulls the images. See [Behind a corporate proxy](#behind-a-corporate-proxy) |
| `SHIPWICK_CA_FILE` | — | A PEM file of certificate authorities trusted in addition to the system's, as the agent sees the path, absolute; in a container, mounted in `compose.override.yml`. The agent does not start with a file it cannot use |
| `SHIPWICK_DNS_RESOLVERS` | public resolvers | Who is asked whether a hostname points at the server: `system`, the server's own resolver, or name servers by address, `10.0.0.2,10.0.0.3`. Unset, the public ones, and the server's own when they cannot be reached |
| `SHIPWICK_ACME_DIRECTORY` | Let's Encrypt | The directory URL of an ACME server of your own, `https://…`: Caddy obtains every certificate there. Needs `SHIPWICK_CADDY_ADMIN` |
| `SHIPWICK_OIDC_ISSUER` | — | The issuer URL of an OpenID Connect provider: people then [sign in to the dashboard](#signing-in-with-the-companys-accounts) with its accounts. `https`; plain `http` only for `localhost` and private addresses. Needs the next two and `SHIPWICK_DASHBOARD_DOMAIN` |
| `SHIPWICK_OIDC_CLIENT_ID`, `SHIPWICK_OIDC_CLIENT_SECRET` | — | The client the provider registered for Shipwick. The secret is sent to the provider's token endpoint only; never logged, never returned |
| `SHIPWICK_OIDC_SCOPES` | `openid email profile` | What is asked of the provider, separated by spaces; must contain `openid`. Okta wants `groups` added for group rules |
| `SHIPWICK_OIDC_GROUPS_CLAIM` | `groups` | The claim of the ID token that lists a person's groups |
| `SHIPWICK_OIDC_NAME_CLAIM` | `email` | The claim of the ID token people are named by, for [accounts without an address](#accounts-without-an-address): `preferred_username`, `upn`, `sub`. Rules, the audit trail and `by` use that name |
| `SHIPWICK_OIDC_TENANTS` | — | With Microsoft Entra's issuer for [several tenants](#accounts-of-several-microsoft-entra-tenants) (`…/organizations/v2.0`, `…/common/v2.0`), which is not used without it: the tenant ids whose accounts may sign in, separated by commas. `*` for every tenant, only with `SHIPWICK_OIDC_NAME_CLAIM=sub` |
| `SHIPWICK_OIDC_REDIRECT_URL` | `https://<SHIPWICK_DASHBOARD_DOMAIN>/auth/callback` | Development only: where the provider sends the browser back to when the dashboard runs on the developer's machine, `http://localhost:3000/auth/callback`. Anything but a localhost URL is refused |
| `SHIPWICK_UPDATE_CHECK` | `on` | `off` stops the agent's daily question to GitHub about a newer release; `GET /server` then says so and the dashboard shows no notice. See [A newer release](#4-installation) |
| `SHIPWICK_LOG_LEVEL` | `info` | `debug` `info` `warn` `error` |
| `SHIPWICK_LOG_FORMAT` | `text` | `text` `json`. The installer's compose file sets `json` |
| `SHIPWICK_HTTP_PORT`, `SHIPWICK_HTTPS_PORT` | `80`, `443` | Read by Compose, not the agent: the server ports Caddy is published on (443 over UDP as well). Only when something else owns 80 and 443; certificates need the real ones reachable from the internet |
| `SHIPWICK_AGENT_IMAGE`, `SHIPWICK_DASHBOARD_IMAGE`, `SHIPWICK_CADDY_IMAGE` | the release's | Read by Compose: images of your own in place of the release's. The installer keeps them across upgrades; with a bundle, `docker load` them first |
| `SHIPWICK_SOCKET_PROXY_IMAGE` | the release's | Read by Compose: another image of the [socket proxy](#the-docker-socket) than the one `compose.yml` pins. The installer keeps it across upgrades |
| `SHIPWICK_DOCKER_SOCKET` | `/var/run/docker.sock` | Read by Compose: the daemon's socket on the server, which the socket proxy mounts. A rootless daemon's is `/run/user/<uid>/docker.sock`, which `compose.rootless.yml` sets |
| `SHIPWICK_SOCKET_PROXY_LOG_LEVEL` | `INFO` | Read by Compose: `DEBUG` makes the socket proxy log every request it lets through, next to the ones it refuses |
| `DOCKER_HOST`, `DOCKER_CONFIG` | Docker defaults | Standard Docker variables are honored. The compose files set `DOCKER_HOST` to the socket proxy's socket, `unix:///run/docker-proxy/docker.sock`; the agent reads how it reaches Docker off that address |

### Behind a corporate proxy

A server whose way to the internet is a proxy has several programs that go
out, and each has its own setting. Nothing below is needed on a server with a
plain connection.

| What goes out | Who sends it | What it follows |
|---|---|---|
| Image pulls | the Docker daemon | Docker's own configuration, below. Nothing set for Shipwick reaches a pull |
| Notifications to the webhook, backups to the bucket | the agent | `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY`; `SHIPWICK_CA_FILE` |
| Certificates: the certificate authority, Cloudflare's API | Caddy | the same three variables; `SHIPWICK_ACME_DIRECTORY` |
| Whether a hostname points at the server | the agent, by DNS | `SHIPWICK_DNS_RESOLVERS` |
| The installer's downloads | `curl` or `wget` | `HTTPS_PROXY` |
| `shipwick` to the agent and to GitHub (`upgrade`, `doctor`) | the CLI | `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY`; `SHIPWICK_CA_FILE` |

Health checks, requests from Caddy to replicas, the Docker socket and Caddy's
admin socket never go through a proxy, whatever the variables say. Neither
does a request to a name without a dot — a container or an application on the
server's own networks — so those need no entry in `NO_PROXY`. The dashboard
talks to the agent only, inside the server, and to nothing else.

**The installer.** Give it the proxy and it uses it for its downloads and
writes it to `/opt/shipwick/.env`, from where the compose file hands it to the
agent and to Caddy:

```bash
export HTTPS_PROXY=http://proxy.example.com:3128
curl -fsSL https://get.shipwick.com | sudo -E sh
```

A user name and a password go into the URL, `http://user:password@proxy.example.com:3128`,
with characters that are special in a URL percent-encoded. They are a secret:
the agent logs the proxy's host and port and nothing else of it, and no error
repeats the URL. To add or change the proxy later, edit `HTTPS_PROXY`,
`HTTP_PROXY` and `NO_PROXY` in `.env` and run `cd /opt/shipwick && docker
compose up -d`.

**Docker.** Images are pulled by the Docker daemon, which reads neither that
file nor the shell's variables. It needs the proxy in `/etc/docker/daemon.json`,
and a restart:

```json
{
  "proxies": {
    "http-proxy": "http://proxy.example.com:3128",
    "https-proxy": "http://proxy.example.com:3128",
    "no-proxy": "localhost,127.0.0.0/8"
  }
}
```

```bash
systemctl restart docker
```

A registry whose certificate comes from an authority of your own — or a proxy
that opens TLS and signs with one — is trusted by the daemon through
`/etc/docker/certs.d/<registry>/ca.crt`. When a pull fails on the way to the
registry, the deployment's error says which of the two it was and names the
file to change. `shipwick doctor` compares the two sides:

```text
! The agent goes through the proxy proxy.example.com:3128, and the Docker daemon on the server has none configured: images are pulled by the daemon, not by the agent. If pulls fail, add "proxies" to /etc/docker/daemon.json on the server and restart Docker
```

**When the proxy refuses.** The agent's log names the proxy, the destination
and the proxy's answer, so that a refusal is not mistaken for the
destination's:

```text
level=WARN msg="notification not delivered" event=deployment.succeeded app=my-api host=hooks.example.com attempts=4 error="the proxy proxy.example.com:3128 refused to connect to hooks.example.com:443 (403 Forbidden): check that the proxy allows this destination"
```

**A certificate authority of your own.** A webhook endpoint or a bucket
inside the company, or a proxy that opens TLS, presents a certificate that no
public authority issued. Put the authority's certificate — PEM, one or
several — on the server, name it in `.env` by the path the agent's container
sees, and mount it in `/opt/shipwick/compose.override.yml`:

```bash
SHIPWICK_CA_FILE=/etc/shipwick/ca.pem          # in /opt/shipwick/.env
```

```yaml
services:
  agent:
    volumes:
      - /etc/shipwick/ca.pem:/etc/shipwick/ca.pem:ro
  caddy:
    volumes:
      - /etc/shipwick/ca.pem:/etc/ssl/certs/shipwick-ca.pem:ro
```

The authorities in the file are trusted in addition to the system's, by the
agent for the webhook, the bucket and the sign-in provider. The agent checks the file when it
starts and does not start with one it cannot use; the message says what is
wrong — the file is missing, is a directory (what Docker creates when the
path left of the colon does not exist), holds a key, holds a server's
certificate instead of its authority's, or holds only certificates that have
expired. The second mount is for Caddy, which needs the authority only to
reach an ACME server of your own (below): Caddy reads every certificate in
`/etc/ssl/certs`. On a laptop, `SHIPWICK_CA_FILE` in the environment does the
same for `shipwick`, for an agent whose certificate that authority issued.
The Docker daemon has its own trust, above.

**Certificates.** Let's Encrypt has to reach the server on ports 80 and 443
from the internet, and Caddy has to reach Let's Encrypt; a proxy provides the
second, not the first. With `SHIPWICK_CLOUDFLARE_API_TOKEN` only outgoing
requests are needed, and they go through the proxy. Where neither works there
are two ways:

- an ACME server of your own. `SHIPWICK_ACME_DIRECTORY` is its directory URL,
  `https://ca.example.internal/acme/acme/directory`; Caddy then obtains and
  renews every certificate there and asks no public authority. Its own
  certificate has to be trusted by Caddy: the second mount above;
- certificates you supply, `shipwick cert set <hostname> --cert <file> --key
  <file>` (§11), which need no authority to be reachable at all.

**DNS.** Before a hostname is routed, the agent asks public name servers
whether it points at the server (§11). Behind a firewall that lets no DNS out
they do not answer; the agent then asks the server's own resolver and leaves
the public ones alone for five minutes. Hostnames that exist only inside the
company are found that way too. `SHIPWICK_DNS_RESOLVERS=system` skips the
public ones from the start; a list of addresses, `10.0.0.2,10.0.0.3`, names
the servers to ask instead.

`shipwick server status` shows what is set, on a server where something is:

```text
Network         proxy proxy.example.com:3128 · certificate authorities of its own · DNS system
```

### A server with no way out

A server that reaches neither GitHub nor a registry is installed from files.
On a machine that has a connection and Docker:

```bash
shipwick server bundle --arch amd64
```

```text
✓ Release v0.7.0: compose.production.yml, install.sh and shipwick_linux_amd64 match its checksums
Release v0.7.0 has no signature: releases before 0.8.0 were not signed.
✓ The 3 images are the ones release v0.7.0 published for linux/amd64
✓ Wrote shipwick-v0.7.0-linux-amd64.tar.gz (113 MB)

Copy it to the server, and there, as root:
  tar -xzf shipwick-v0.7.0-linux-amd64.tar.gz
  sh shipwick-v0.7.0-linux-amd64/install.sh
The server needs Docker Engine and the Compose plugin; nothing is downloaded there.
checksums.txt of the release: sha256 646205a7…
```

The bundle holds the release's compose file, installer and checksums, the
`shipwick` binary for the server, and the images the compose file names in
one archive — Shipwick's three and, from 1.1, the socket proxy's — pulled
for the server's architecture (`--arch amd64` or `arm64`). `--version v0.6.0`
picks a release other than the latest; a bundle can be made of 0.6.0 and
later. The release's files are verified against its checksums when the bundle
is made and again by the installer on the server; the image archive carries a
checksum of its own, so a copy that arrived damaged is refused before
anything is changed.

**The images are proven too**, from 0.7.0 on. A release publishes
`image-digests.txt`, listed in its `checksums.txt` like every other file: for
each image the digest of its manifest list and, for each platform, the digest
of the manifest and of the image's configuration, read back from the registry
after the release pushed them. `shipwick server bundle` reads the archive
`docker save` wrote before it goes into the bundle: it must hold the
configuration the release published for the server's platform and the layers
that configuration lists, and name that image, and no other, by the release's
tag. An archive that does not is refused and no bundle is written. The
installer checks once more what Docker made of the archive — the ID of each
loaded image against the same file — before it replaces the compose file; an
image that is not the release's is removed again and the installation is left
as it was.

Two bundles are not proven, and both the command and the installer say so: one
made with `--no-pull`, whose images are whatever the machine had under the
release's names, and one of a release before 0.7.0, which published no
digests.

Everything in a bundle follows from its `checksums.txt`, and the bundle brings
that file itself: on the server, the checks tell a damaged or mixed-up bundle,
not one that somebody rebuilt on purpose. Against that, both ends print the
SHA-256 of `checksums.txt` — compare the line `shipwick server bundle`
printed with the one the installer prints.

Where the bundle is made is also where its signature is checked: with cosign
installed there, `shipwick server bundle` verifies the release's signature of
`checksums.txt` (0.8.0 and later) before it downloads anything else, and
says which it was — verified, not checked for want of cosign, or a release
from before releases were signed. The signature travels in the bundle as
`checksums.txt.sigstore.json`. The installer on the server does not verify
it by itself: cosign asks Sigstore for the keys it trusts, and that server
reaches nothing. With `SHIPWICK_REQUIRE_SIGNATURE=1` it does, for a server
whose cosign was given those keys beforehand.

Copy the file by whatever means the network allows, unpack it and run the
installer inside it. It is the same installer and asks the same questions; it
downloads nothing and pulls nothing:

```text
✓ The bundle is complete (/root/shipwick-v0.7.0-linux-amd64)
  checksums.txt of the release: sha256 646205a7…
✓ Docker 29.8.2 with Compose 5.5.1
✓ Loaded the images from the bundle
✓ The images are the ones the release published
✓ Installed /opt/shipwick/compose.yml
✓ Wrote /opt/shipwick/.env
✓ Started the Shipwick services
✓ The agent is healthy
✓ Installed the shipwick CLI to /usr/local/bin/shipwick
```

`sh install.sh --bundle <directory or .tar.gz>` does the same from anywhere.
**Upgrading** is the same procedure with the bundle of a newer release; `.env`
and the token stay as they are, and the images of the release before are
removed.

What such a server needs besides:

- **Docker.** The bundle does not bring it. Install Docker Engine and the
  Compose plugin from your distribution's packages, copied to the server, or
  from Docker's static binaries
  ([docs.docker.com/engine/install/binaries](https://docs.docker.com/engine/install/binaries/));
  the installer checks for both before it changes anything.
- **Your applications' images.** With `build:` in `deploy.yaml`, `shipwick
  deploy` builds on your machine and sends the image through the agent: no
  registry is involved (§7). An `image:` has to come from a registry the
  server reaches, inside the company; its certificate and credentials are
  Docker's, as above, and `shipwick registry login`.
- **Certificates.** Let's Encrypt is out of reach: an ACME server of your
  own, or certificates you supply — see above.
- **Nothing else.** DNS falls back to the server's resolver by itself. The
  webhook, the bucket and the sign-in provider, if you use them, are inside the company, with
  `SHIPWICK_CA_FILE` when their certificates are. `shipwick doctor` on such a
  network reports that it could not check for a newer release, and goes on.
  The agent's own daily question about one goes unanswered and unnoticed;
  `SHIPWICK_UPDATE_CHECK=off` spares it the attempt.

### Preparing a server

**Before the first command.** Two things decide whether `shipwick server
install` gets in and whether certificates arrive, and both are set at the
provider, before anything of Shipwick runs. First, the key: create the
server with your SSH public key selected, so that it is in
`/root/.ssh/authorized_keys` from the first boot. On Ubuntu images root has
no password and logs in with a key only; a server created without one can
be reached through the provider's console or rescue system, where the key
is pasted into that file, or through the provider's own way of installing a
key on a running server. `server install` says which key it offered when
the server does not know it. Second, the firewall in front of the server —
the one the provider offers beside the machine, not the one on it — has to
admit 80 and 443 over TCP and 443 over UDP from everywhere, and SSH from
where you are. One that is closed is silence, not a refusal: the installer
finishes, the agent is healthy, and no certificate is ever issued. `server
install` probes the two ports from your machine when it is done and names
the firewall when they are silent, and so does `shipwick doctor`. A server
that is to sit behind Cloudflare alone admits 80 and 443 from Cloudflare's
address ranges instead of from everywhere; what that arrangement needs is
under [Behind Cloudflare only](#behind-cloudflare-only).

Shipwick deploys applications; it does not administer the server under them.
Seven things are the operator's, and worth doing before the server carries
data that matters. `shipwick doctor` asks the agent, so it sees the memory,
the swap, the two ports, the backups and the number of containers; it does
not look at SSH, at updates or at the clock.

| | `shipwick doctor` |
|---|---|
| 1. SSH takes keys, not passwords | does not look |
| 2. Security updates install themselves | does not look |
| 3. The server has swap | `! The server has no swap: …` |
| 4. A firewall lets in SSH, 80 and 443 | `✗ Port 443 on … timed out` when it is too strict; not when it is too open |
| 5. The clock is synchronised | does not look |
| 6. Backups leave the server | `! The encryption key exists only on this server. …` |
| 7. The kernel's table of neighbours fits the containers | `! The server runs 301 containers; the kernel's table of neighbours holds 1024 entries …` from a quarter of the table on |

The commands are for Debian and Ubuntu and for the RHEL family (RHEL, Rocky
Linux, AlmaLinux), as root. They were run in containers of Debian 12, Ubuntu
24.04 and Rocky Linux 9. A container has no systemd and may not turn swap
on, so the lines marked *not run* are the standard ones and were not.

**1. SSH without passwords.** Log in with a key first, and keep that session
open until a second one has worked.

```bash
printf 'PasswordAuthentication no\nKbdInteractiveAuthentication no\nPermitRootLogin prohibit-password\n' \
  > /etc/ssh/sshd_config.d/00-keys-only.conf
sshd -t && sshd -T | grep -E '^(passwordauthentication|kbdinteractiveauthentication|permitrootlogin) '
systemctl restart ssh     # Debian, Ubuntu; not run
systemctl restart sshd    # RHEL family; not run
```

`sshd -T` prints what is in effect, and must say `passwordauthentication no`,
`kbdinteractiveauthentication no` and `permitrootlogin without-password`
(the older name of `prohibit-password`). The file's name begins with `00`
because the first file to set an option wins: a `50-cloud-init.conf` beside
it that says `PasswordAuthentication yes`, as some providers' images have,
then changes nothing.

**2. Automatic security updates.** On Debian and Ubuntu the package is
enough: it brings `/etc/apt/apt.conf.d/20auto-upgrades`, which turns the
daily run on, and `50unattended-upgrades`, which says what it may upgrade.

```bash
apt-get install -y unattended-upgrades
apt-config dump | grep -E 'APT::Periodic::(Update-Package-Lists|Unattended-Upgrade) '   # both "1"
unattended-upgrade --dry-run --debug    # what it would upgrade now
```

On the RHEL family the package installs nothing until it is told to:

```bash
dnf install -y dnf-automatic
sed -i 's/^upgrade_type = .*/upgrade_type = security/; s/^apply_updates = .*/apply_updates = yes/' /etc/dnf/automatic.conf
systemctl enable --now dnf-automatic.timer    # not run
```

Both upgrade the distribution's packages. Docker, when it was installed from
Docker's own repository, is not among the origins `50unattended-upgrades`
lists, and stays at its version until you upgrade it. Neither reboots the
server (`Unattended-Upgrade::Automatic-Reboot` is off, `reboot = never` in
`automatic.conf`): a new kernel waits for a reboot at a time you choose.

**3. A swap file.** Without swap a full memory is a killed process at once;
[Resource limits](#10-resource-limits) has the other half, a memory limit for
every application. The size is yours to choose; this file is 2 GB.

```bash
dd if=/dev/zero of=/swapfile bs=1M count=2048
chmod 600 /swapfile
mkswap /swapfile
swapon /swapfile                                   # not run
echo '/swapfile none swap sw 0 0' >> /etc/fstab    # not run; keeps it after a reboot
```

`shipwick doctor` says when there is none, and which applications have no
limit:

```text
! 3 applications run without a memory limit: postgres, redis, web. One that leaks takes the server's memory from all the others; set resources.memory in deploy.yaml
! The server has no swap: once its 4 GB of memory is used, the kernel kills a process at once. Add a swap file on the server
```

**4. A firewall, and what Docker does to it.** SSH, 80 and 443 come in —
443 over UDP as well, for HTTP/3 — and nothing else.

```bash
apt-get install -y ufw              # Debian, Ubuntu
ufw default deny incoming
ufw allow OpenSSH
ufw allow 80/tcp
ufw allow 443                       # TCP and UDP
ufw enable
```

```bash
firewall-cmd --permanent --add-service=ssh --add-service=http --add-service=https --add-service=http3    # RHEL family; not run
firewall-cmd --reload                                                                                    # not run
```

`firewall-cmd` needs the running firewalld that a container does not have;
`firewall-offline-cmd` took the same four services there.

A firewall on the server does not close a port Docker has published: see
*Docker's published ports bypass the host firewall* under
[publish](#7-deployment). Where that holds, 80 and 443 answer whether or not
the rules above name them, and a `publish` in `deploy.yaml` is the place to
be careful, not the firewall. A firewall in front of the server — the one
most providers offer beside the machine — is not bypassed, and is the one to
rely on. With the agent [installed from a
package](#installation-from-a-package), the firewall on the server must let
Docker's networks reach the agent's port.

`shipwick doctor` tries 80 and 443 from where it runs, and says so when one
is closed, telling a port that refuses — nothing listens, the proxy is not
up — from one that is silent, which is a firewall dropping the packets, at
the provider; a port that is open and should not be is not something it
sees.

```text
✗ Port 443 on 203.0.113.10 timed out after 3s: a firewall in front of the server drops the packets — the provider's firewall (Hetzner Cloud Firewall, an AWS security group, a DigitalOcean cloud firewall). Open 80 and 443 TCP and 443 UDP there; certificates cannot be obtained until then
```

**5. The clock.** A certificate is valid from one instant to another, and
requests to a bucket are signed with the time: a clock that is far off fails
both, in ways that do not mention the clock.

```bash
timedatectl show -p NTPSynchronized                         # NTPSynchronized=yes; not run
apt-get install -y systemd-timesyncd                        # Debian, Ubuntu, when it says no
dnf install -y chrony && systemctl enable --now chronyd     # RHEL family; the second half not run
```

**6. Backups that leave the server.** A backup on the server's own disk is
gone with the server. [Backups the server takes](#backups-the-server-takes)
has the bucket and the passphrase that put a copy elsewhere — of the volumes
and of the agent's own state, the encryption key included — and `shipwick
doctor` says which of the two is missing:

```text
! The encryption key exists only on this server. Set SHIPWICK_BACKUP_PASSPHRASE (and an S3 bucket) in /opt/shipwick/.env to back it up; losing it loses every secret
✓ Agent state backed up 3h ago to the server's own disk (set SHIPWICK_BACKUP_S3_* in /opt/shipwick/.env to keep a copy elsewhere)
```

**7. The kernel's table of neighbours.** Every address on the server's
networks — each container's on each of its two networks, the proxy's, the
agent's, and the entries every container keeps of the peers it talks to —
is a neighbour to the kernel, and it keeps at most
`net.ipv4.neigh.default.gc_thresh3` of them: 1024 in a stock kernel. When
the table is full, containers stop reaching each other (`neighbour:
arp_cache: neighbor table overflow!` in the kernel log), which [What one
server carries](#what-one-server-carries) met between 300 and 400
containers. A server meant for hundreds of containers raises the three
thresholds before that; the file is read at boot.

```bash
printf 'net.ipv4.neigh.default.gc_thresh1 = 2048\nnet.ipv4.neigh.default.gc_thresh2 = 4096\nnet.ipv4.neigh.default.gc_thresh3 = 8192\n' \
  > /etc/sysctl.d/90-neighbours.conf
sysctl -p /etc/sysctl.d/90-neighbours.conf
sysctl net.ipv4.neigh.default.gc_thresh3    # 8192
```

`shipwick doctor` warns from a quarter of the table on, counting the
managed containers and the proxy. An agent installed from a package reads
the table's size from the kernel and `GET /server` carries it
(`kernel_limits.neighbour_table`); the agent in its container cannot — the
kernel shows the setting in the host's own network namespace only — and
`doctor` then names the stock size and says to check the server's:

```text
! The server runs 301 containers; the kernel's table of neighbours holds 1024 entries and each container takes several: raise net.ipv4.neigh.default.gc_thresh3 (and gc_thresh1/2) in /etc/sysctl.d before it fills
```

## 5. Quick start

With the CLI installed (above; on Windows,
`irm https://get.shipwick.com/windows | iex` in PowerShell), in your
application's repository:

```bash
shipwick login     # once: agent URL + token
shipwick init      # writes Dockerfile, .dockerignore and deploy.yaml
shipwick deploy
```

`shipwick init` looks at the directory first. A Nuxt or Next application, a
SvelteKit application with `adapter-node`, a Remix application, an Astro
application with the Node adapter, a Node server (Express, Fastify, Koa, Hono,
or a `start` script), a .NET project (`*.csproj`), a Go program (`go.mod` with
a `main` package at the root or under `cmd/`) or a Python application
(`pyproject.toml` or `requirements.txt`; uvicorn or gunicorn when they are
listed; `uv sync --frozen` when there is a `uv.lock`) gets a multi-stage
`Dockerfile` on a small runtime image with a non-root user and the port
exposed, a `.dockerignore`, and a `deploy.yaml` with `build: .`, so that
`shipwick deploy` builds the image on your machine and sends it to the server.
An `index.html` at the root or in `dist/`, `build/`, `out/` or `public/`, and
a project whose build writes one — Vite, Astro without an adapter, SvelteKit
with `adapter-static`, Next with `output: "export"` — gets `static: <dir>`
instead: the proxy serves the files, there is no container. Nothing
recognised: it asks for a name, an image, a port and a domain. An existing
`Dockerfile` or `.dockerignore` is kept as it is; `--image` skips detection
and `--static <dir>` forces the static kind. The Dockerfile installs from the
lock file it finds (npm, pnpm, yarn); without one it runs `npm install`, and
init says that the build is not reproducible until a lock file is committed.
Review what it wrote — a health check other than `/` is left commented until
your application answers it — then deploy.

```text
Deploying my-api...

✓ Validated deploy.yaml
✓ Pulled image ghcr.io/company/my-api:1.4.2
✓ Started 1 container
✓ Replica 1 passed health checks
✓ Replica 1/2 is serving 1.4.2; its 1.4.1 predecessor is retired
✓ Replica 2 passed health checks
✓ Replica 2/2 is serving 1.4.2; its 1.4.1 predecessor is retired
✓ Routed https://api.example.com to 2 replicas
✓ Deployment successful

my-api 1.4.2  deployed in 6.1s
2/2 replicas healthy
https://api.example.com
✓ https://api.example.com/ answers HTTP 200 through the proxy
```

The last line is the agent asking the application its own hostname once,
the way a visitor would, after the deployment is done; an answer that sends
visitors round in a circle is a warning there instead (see *A redirect loop,
caught* under [Caddy](#11-caddy)).

Then `shipwick status`, `shipwick logs -f`, `shipwick ps`. The full command
reference, and how the CLI finds the agent (SSH tunnel, CI variables), is in
[cli/README.md](../cli/README.md). Following an application that has printed
nothing yet, `logs -f` says so after two seconds — `Following my-api; nothing
printed yet. Ctrl-C stops.` — in a terminal, on standard error, once.

A followed log is kept alive while the application is quiet: the agent sends
a line of nothing every 20 seconds, which the CLI does not print, so that a
proxy between the two does not close the stream as idle — Cloudflare's does,
after 100 seconds without a byte. When the connection is lost all the same —
the network changes, the agent restarts for an upgrade — `logs -f`
reconnects after a second (then two, four, eight, sixteen) and takes the
stream up at the last line it printed: it says `Reconnected; nothing was
missed.` on standard error and prints nothing twice. Against an agent older
than 0.9, which cannot begin at a time, it says which minutes may be missing
instead. Five losses in a row with nothing in between end the command with
the error; Ctrl-C ends it at once. A stream the agent ends because the
containers were replaced by a deployment is not taken up: the old
containers' last lines are in the kept output (`logs --previous`), and the
new ones are followed by running the command again.

A first deployment ends with the two commands to run next, `shipwick logs -f
my-api` and `shipwick status my-api`, and with the dashboard's address when
the server has one. `shipwick open` opens the application's address in the
browser; `shipwick open --dashboard` opens the dashboard, and so does
`shipwick open` in a directory without a `deploy.yaml`. `shipwick server
status` shows the dashboard's address as well. Run in a directory without a
`deploy.yaml`, `shipwick deploy` writes one first, the way `init` does, when
a terminal is attached.

When something is not right — no certificate arrives, a domain shows someone
else's page — `shipwick doctor` checks the whole path in one screen, each line
with what to do about it, and exits non-zero when something is broken:

```text
! shipwick v0.10.0; v1.0.0 is available. Upgrade with: shipwick upgrade
✓ Agent https://agent.example.com runs v1.0.0, the latest release
✓ Token laptop (admin)
✓ Docker 29.8.0 on the server
✓ Proxy serving 2 routes
✓ agent.example.com → 203.0.113.10
✓ Port 80 open on 203.0.113.10
✗ Port 443 on 203.0.113.10 timed out after 3s: a firewall in front of the server drops the packets — the provider's firewall (Hetzner Cloud Firewall, an AWS security group, a DigitalOcean cloud firewall). Open 80 and 443 TCP and 443 UDP there; certificates cannot be obtained until then
✗ api.example.com resolves to Cloudflare's proxy (104.16.0.1), not to the server: turn the proxy off for this record (DNS only), or set SHIPWICK_CLOUDFLARE_API_TOKEN on the agent to keep it on
✓ https://api.example.com/ answers HTTP 200

2 problems found.
```

When the agent itself does not answer, the agent's line tells the causes
apart, because each has a different remedy: a connection that times out
(ten seconds) is the firewall sentence above — on a server that was just
installed, the provider's firewall; a connection refused is nothing
listening on the port, the proxy down; a TLS handshake that fails is a
proxy that has no certificate for the hostname yet, with Caddy's log as the
place to look; anything else is the error as it came.

The hostnames are resolved through public resolvers, as the agent does (§11);
the server's address is the one the agent's own hostname resolves to, so
through an SSH tunnel the ports and the records' targets are not checked.
A record that points at Cloudflare's proxy is named as such, in the agent's
words. When the agent has a Cloudflare API token (§11) it is in order —
`✓ api.example.com → Cloudflare's proxy (104.16.0.1)` — and if the agent's own
hostname is proxied too, the server's address cannot be learned from the
outside: `! Behind Cloudflare only: ports and record targets are not checked
from outside` takes the place of the port lines (see [Behind Cloudflare
only](#behind-cloudflare-only)). The screen ends with what the agent found
out about its Cloudflare token, and with why a certificate did not come, in
the proxy's words — both in §11.

**Several servers.** Each `shipwick login` saves a server under a name, a
context; `shipwick login --context staging --url https://staging.example.com`
adds a second one and makes it current. Commands talk to the current context,
`--context staging` (or `SHIPWICK_CONTEXT`) picks another for one command, and
`shipwick context ls | use | rm | current` manage them. Nothing changes for a
single server: it is the context `default`.

In CI, keep `deploy.yaml` in the repository and pass the image you just built:

```bash
shipwick deploy --image ghcr.io/company/my-api:$GIT_SHA
```

It exits non-zero if the deployment fails, so it works as a pipeline gate. The
same three lines for GitHub Actions, GitLab CI and Azure Pipelines, with the
image built in the pipeline and the approval before production, are on
[shipwick.com](https://shipwick.com/docs/tasks/deploy-from-ci).

**Several applications.** A project with more than one service — a database,
an API, a front end — describes them all in one `shipwick.yaml`: an `apps` list
in which every entry is a complete `deploy.yaml` plus `after`, the names of the
entries it must wait for (annotated example:
[configs/shipwick.example.yaml](../configs/shipwick.example.yaml)).

```yaml
apps:
  - name: postgres
    image: postgres:17
    port: 5432
    volumes: [{ name: data, path: /var/lib/postgresql/data }]
    health: { tcp: 5432 }
    deploy: { strategy: recreate }
  - name: api
    image: ghcr.io/company/api:2.3.0
    port: 8080
    domain: api.example.com
    after: [postgres]
  - name: web
    image: ghcr.io/company/web:2.3.0
    port: 3000
    domain: example.com
```

`shipwick deploy` uses it when there is no `deploy.yaml` in the directory
(`-f shipwick.yaml` names it explicitly; it cannot be combined with other `-f`
files). Applications whose dependencies are done start at once, up to four at
a time (`--parallel N`): `postgres` and `web` above start together, `api` when
`postgres` has deployed. Every line of output carries the name of the
application it belongs to. An application whose dependency did not deploy is
skipped, the others finish, and the command exits non-zero if any failed or
was skipped. `${NAME}` placeholders work in every entry, and `shipwick
validate` checks the file and prints the order. Several `deploy.yaml` files —
`shipwick deploy -f api/deploy.yaml -f web/deploy.yaml` — still deploy one
after the other, in the order given, stopping at the first failure.

`shipwick deploy api` deploys the named application of the file and nothing
else, and `shipwick deploy api web` those two: what a pipeline wants after it
built one image, and what keeps a change to `web` from redeploying the
database beside it. `after` still orders the named ones among themselves. An
`after` that names an application left out is not waited for: it is assumed
to be running, and the output says so in one line. `--image` applies when
exactly one application is named. The whole file is read and checked either
way; a name it does not have is an error that lists the ones it has, and with
a `deploy.yaml`, which describes one application, a name is an error too.
`shipwick validate api` checks the file and shows what that deployment would
do.

```text
$ shipwick deploy api --image ghcr.io/company/api:2.3.1
Deploying api...

✓ Validated shipwick.yaml
Not deployed now and assumed to be running: postgres
```

The commands that take the application's name from `deploy.yaml` — `status`,
`logs`, `stop`, `start`, `rollback`, `redeploy`, `run`, `jobs`, `open`,
`backup`, `backups`, `restore` — take it from `shipwick.yaml` when that is the
file in the directory (or the one `-f` names; `--file` for `logs`, whose `-f`
follows) and it describes one application. When it describes several they ask
which, with the names and the command to type:

```text
shipwick.yaml describes 3 applications: postgres, api, web

Say which one, e.g.: shipwick status postgres
```

`shipwick init` in such a directory adds an entry to the file instead of
writing a `deploy.yaml` next to it: `shipwick init web` recognises the project
in `web/`, writes `web/Dockerfile` and `web/.dockerignore`, and appends

```yaml
  - name: web
    build: ./web
    init: true
    port: 3000
    health:
      path: /
```

to the end of the `apps` list, indented like the entry before it (`static:
web/dist/` for a built site, `image:` with `--image`). Without a directory it
is the project next to `shipwick.yaml` itself. The rest of the file — comments,
order, spacing — stays as it is. A name the file already has is refused. When
`apps` is not the last key of the file, or its list is not written one entry
per dash, the file is left alone and init prints the entry to add by hand.

**Secrets.** A value that must not be in the file — a password, an API key —
is written as `${DATABASE_PASSWORD}` and filled in when you deploy. Two places
can fill it in. Your own machine: the CLI takes the value from its environment
or from `--env-file`. Or the server: store the value there once, and every
deploy from every laptop and pipeline gets it, with no env file anywhere:

```bash
shipwick secret set DATABASE_PASSWORD --app my-api   # asks for the value without echo; or pipe it in
shipwick secret ls                                   # NAME  SCOPE  CREATED  UPDATED — never values
shipwick secret rm DATABASE_PASSWORD --app my-api
```

A secret belongs to one application or to the whole server. `--app my-api`
stores it for `my-api` alone: only `my-api`'s `${DATABASE_PASSWORD}` resolves
to it, and a second application can have a `DATABASE_PASSWORD` of its own.
Without `--app` the secret is the server's, which every application without
one of its own falls back to — and so can read, through its own container:
a `deploy` token limited to one application reaches every server-wide secret
that application's `deploy.yaml` names. Store what an application owns — its database
password, its session key, the API key of a service only it talks to — with
`--app`; store what several applications share — a registry login, the key of
a mail provider they all send through — once, for the server. The application
need not exist yet: its secrets are stored first and its first deployment
finds them. `secret ls` shows the scope of each (`server` or the
application's name); `secret rm NAME` without `--app` removes the server's and
leaves the applications' where they are, and says which of them keep one;
`secret rm NAME --app my-api` removes `my-api`'s own, and a server-wide one
answers its `${NAME}` from the next deployment on. An agent before 0.9 keeps
one list for the whole server; `secret set --app` against one stores nothing
and says so.

The CLI fills in what it can and leaves the rest of the `env` values to the
agent; `shipwick validate` lists what it left. A name that neither side has
stops the deployment before anything is recorded, naming the variable and the
command to run. Only `env` values work this way: a `${TAG}` in `image` must be
set where `shipwick` runs. A changed secret applies from the next deployment
on; running containers keep the value they were started with, and a rollback
restores the value that deployment used, whichever scope it came from.
Secrets are encrypted at rest like env values are ([Security](#12-security)).

*A password that goes into a URL.* A secret written into a connection string
— `postgres://app:${DATABASE_PASSWORD}@postgres:5432/app` — is read by the
application as part of a URL, where `@`, `:`, `/`, `?`, `#`, `%` and
whitespace mean something and are not the password any more; the connection
fails, and nothing says why until then. Letters, digits, `-`, `_`, `.` and
`~` are safe anywhere in a URL. `shipwick secret set` stores a value with
other characters, and warns which ones it saw (never the value). For a
password you choose yourself, make one that is safe:

```bash
openssl rand -hex 24 | shipwick secret set DATABASE_PASSWORD --app my-api
```

**The file, back from the server.** `shipwick config my-api` prints the
`deploy.yaml` that describes what `my-api` runs, in the layout `shipwick init`
writes; `-o deploy.yaml` writes it to a file. It is how a file that was lost,
or was never on this machine, is had again:

```text
$ shipwick config my-api -o deploy.yaml
✓ Wrote deploy.yaml: my-api as deployment #7 (1.4.2) runs it
! 1 value is not handed out and stands as "********" in the file: env.API_KEY
  Write it again, or store it with shipwick secret set NAME and refer to it as ${NAME}.
  Until then shipwick deploy refuses the file.
```

The server does not hand out secret values, and every `env` value and
basic-auth password is one to it unless it was told otherwise. What it does
with each depends on how the value arrived:

- A value that the deployed file left to the server —
  `DATABASE_URL: postgres://app:${DB_PASSWORD}@db:5432/app` with `DB_PASSWORD`
  stored by `shipwick secret set` — comes back as exactly that text. The agent
  remembers it with the deployment, and fills it in again when the file is
  deployed.
- An `env` value that stood in the deployed file as it was sent —
  `LOG_LEVEL: debug` — comes back as it is. The agent cannot tell it from a
  password; `shipwick deploy` can, because it knows which values it filled in
  and which it found written, and says so with the deployment. A redeploy and
  a rollback carry that on. **What is written in `deploy.yaml` in plain sight
  is therefore readable by everyone who may deploy the application**: a
  password belongs in `${NAME}`, not in the file.
- A value that the CLI filled in from the environment or `--env-file`, even
  in part, comes back as `"********"` with a comment on its line, and so does
  a basic-auth password that was written out. Write the value again, or store
  it as a secret and write `${NAME}`.

Nobody but the sender of a file can say that a value in it is plain, so a
value nobody spoke for is masked: every value of an application that was last
deployed by a `shipwick` or an agent older than 0.8, and a value typed into
the dashboard's editor. The dashboard keeps the plain values it was shown and
that were left as they were.

A file without masks deploys as it is and gives the configuration that runs,
with its secrets as they are on the server now. A file that still has one is
refused, by `deploy` and `validate`, with the fields that need a value —
whoever sends it: `"********"` is never accepted as an env value or a
password, so what the server masks cannot be deployed back as if it were the
value. `shipwick config` takes a token that may deploy the application: the
text around a reference is more than a reader is shown elsewhere. An
application deployed before 0.7 has all its secret values masked until it is
deployed again from its file: the references were not kept then.

### Dashboard

The same things in a browser, at the dashboard hostname you gave the installer
(or http://localhost:3000 in development): every application with its status,
live CPU and memory with a week of history, replicas and their health,
deployment history with the origin of each entry and who made it, the
supervisor's event feed, followed logs, scheduled jobs and their runs, volume
backups — and the everyday actions: deploy another image, roll back, stop,
start, delete, run a command, restore a backup, manage tokens.

The overview answers whether everything is fine in one sentence, lists the
applications that need attention and the alerts that hold right now, and
shows the server in four facts. The navigation has three groups: what runs
(applications, deployments, logs), the server (its status, volumes,
certificates) and settings (secrets, registries, access).

An application's page has a tab for each thing you come for, each with an
address of its own (`/applications/my-api/backups`):

| Tab | What is there |
|---|---|
| Overview | What is wrong and where to look, the deployment in progress, live CPU and memory, the replicas, the latest deployments, events |
| Metrics | What the proxy saw — requests, errors and response times over an hour, a day or a week, and the most recent requests — and CPU and memory over the same windows |
| Logs | The replicas' output, followed |
| Deployments | Every attempt, with its origin and who made it |
| Jobs | Scheduled jobs, their runs, *Run now* and *Run command* |
| Backups | For an application with volumes: the backups the agent took — take one, verify one, download a volume of one, restore one into the stopped application |
| Configuration | The deploy.yaml of the version that runs, its `proxy` block included, read-only |

The applications list and the overview mark an application that runs but has
an alert, or a hostname whose certificate is not in order, with a few words
next to its status. A certificate the proxy could not obtain or renew says
why under its hostname, with the proxy's own words a click away; a hostname
that is served while its renewal fails is marked *Renewal failing*. A
container on its way out after a deployment is listed below the replicas as
*Stopping*. After a deployment that routed a hostname, what the agent found
when it asked for the application through the proxy (§11) is on the
deployment's page and, while that deployment is the one running, on the
application's overview: a redirect loop as a warning, an answer as a line in
the timeline.

**A new application from the dashboard.** *New application*, in the header of
the applications list, takes a pasted `deploy.yaml`. The agent checks it
first and the page lists every field it refuses with what it expects; a
secret the document refers to and the server does not have links to the
Secrets page with its name filled in. When the document is in order it is
deployed and the application's page follows the deployment. This is for an
image that is in a registry: a document with `build:` or `static:` is told
that it is deployed with `shipwick deploy` from the project's directory,
because the dashboard has neither a project to build from nor a folder to
upload. The same page deploys a changed configuration of an existing
application (*Change the configuration* on its Configuration tab). It
starts empty: the agent never returns the values of an application's
environment, so the document has to come from the project.

Deploy, roll back, stop, start and delete are in the page's header on every
tab. A static application has no Logs or Jobs tab. The server's page works
the same way: *Status* (alerts, disk, the proxy, notifications), *Backups*
(where they go and the agent's own state), *Export and standby* (the exports,
the last import, and on a standby what waits there and the button that
promotes it) and *Encryption key*. A promotion is started and then shown as
it runs — a row per application, and the DNS records to change from the
first moment — and it goes on when the page is closed; opening the page while
one runs shows it. *Status* names the proxy the agent leaves the server
through when one is set, and warns when the Docker daemon has none. It says,
in red, when the proxy's container is not on every network it needs, with
the command that puts it back (§12); shows the kernel's table of neighbours
next to the count of containers, and warns when the table is near its size
(§4); and on an agent with a Cloudflare token shows what the token's check
found — the address Cloudflare saw the check come from, the zones and whether
the token may edit each one's records, the problems as sentences — with
*Check again* for admins, which the agent answers at most once a minute
(§11). *Backups* has *Adopt backups* for admins, which is `shipwick backups
adopt`.

*Secrets* lists the secrets with their scope — the server, or one
application (`shipwick secret set --app`, §5) — and stores one for either:
the server's applications are offered, and another name can be typed. The
page says, next to the value field and without repeating the value, when a
value holds a character a URL cannot carry as it is. Removing an
application's own secret says that the server-wide one of the same name
answers from then on, when there is one. A deployment refused for a secret
that is not stored links here with the name and the application filled in.

*Access* has three tabs. *API tokens* lists the tokens with the applications
each is limited to and when it expires, and creates one: applications can be
chosen for the `deploy` role, and an expiry of 30, 90 or 365 days or a date.
*Sign-in* holds the rules that say who gets which role when they sign in
through the provider, and who is signed in now. *Audit trail* is
`shipwick audit`: who did what, from which address and how it was answered,
filtered by application, name, time, kind of action, result and tokens or
people, with the deployment an entry made linked, and exported as CSV or as
one JSON object a line. A token is edited in its row: the applications a
`deploy` token is limited to, and its end. Addresses from
before the tabs — `/tokens`, `/secrets`, `/registries` — lead to the pages
they became.

An application's *Logs* tab has four views. *Live* is the output of the
running replicas; a stream that is cut, or ended by an agent restarting for
an upgrade, is taken up where it stopped — after a second, then two, four,
eight and sixteen — without a line lost or repeated, and after that the
viewer says so and offers *Reconnect*. Forty-five seconds without a line or
a sign of life from the agent are marked *stale* in the status line. *Previous* is the last output of the container that ended
most recently — the tab opens on it when the application is not healthy and a
replica crashed, was killed for memory or was restarted for its health check.
*Archive* lists what the agent kept of ended containers and runs, and *Search*
looks through all of it and the running replicas for a piece of text.

*Change the configuration*, on an application's Configuration tab, opens its
deploy.yaml as `shipwick config` prints it: references to stored secrets
are references, the values that stood in the deployed file in plain sight are
there, and every other secret value stands as `"********"` and is
listed above the document, each with a link that stores it as a secret. The
document is checked and deployed from there; one that still holds a mask is
refused. A plain value that is left as it was stays plain; one that is
changed or typed there is masked from then on, until the file it belongs in
is deployed with `shipwick deploy`; the editor names those values next to
the document before the deployment is sent.

The server's *Export and standby* tab downloads an export as a file, under a
passphrase typed twice, and imports one. Both pass through the dashboard's
server as they arrive: it holds neither the file nor the passphrase, and a
download that breaks off is a file the import refuses, since the page cannot
see why a download ended. An import is one upload that lasts as long as the
import; the page has to stay open. What still needs the CLI is what needs the
project's directory: an application that is built from source or is a folder
of files.

When a newer release exists, the server's page says so, with the command
that upgrades (§4, *A newer release*).

Sign in with an API token; what it may do follows the token's role, and for
a `deploy` token limited to some applications the page of every other
application says in words that it can be looked at and not changed. A token
that expires says so in the sidebar from fourteen days before, and one that
has expired returns you to the sign-in page with the agent's sentence. On an
agent with a sign-in provider (§12) the page offers *Sign in with* the
provider above the token field; the dashboard's server starts the sign-in and
hands the provider's code to the agent, which holds the client secret.

**Several servers in one dashboard.** Set `SHIPWICK_AGENTS` on the dashboard
to `name=URL` pairs and it shows each of those servers:

```bash
# /opt/shipwick/.env on the server whose dashboard you use
SHIPWICK_AGENTS=production=http://agent:9000,staging=https://agent.staging.example.com
```

Each server has its own sign-in, kept in a cookie of its own, and signing out
of one leaves the others. The box under the logo names the server a page is
about and switches between them; `/servers` lists them. Every address
carries its server (`/applications/web?server=staging`), so a link someone
shares opens on the server it was copied from, asks for a sign-in there if
there is none, and says so when the dashboard has no server by that name. A
URL in the list is the agent as the dashboard's server reaches it, the same
address `shipwick login --url` takes: the other server's agent needs a
hostname (`SHIPWICK_AGENT_DOMAIN`) or a private network between the two.
With one server nothing changes.

**Without a mouse.** Every page and dialog works with the keyboard alone: Tab
reaches every control in the order of the page, the first stop is a link that
skips the navigation, and the control that has the focus is outlined in both
themes. A dialog takes the focus, keeps it, closes on Escape and gives it back
to the button that opened it. The theme and a chart's range are chosen with
the arrow keys. A screen reader is told the page's title when the page
changes, every step of a deployment that is followed, how a run, a backup or
a promotion ended, and when the data on screen stops being live; each chart
has its numbers as a table under *Show as table*. What a tooltip says — the
date and time behind "3m ago", why a button cannot be used — shows on
keyboard focus and on a tap as well as under the pointer, goes away with
Escape, and is the element's description for a screen reader; a button that
is off for a reason stays a Tab stop so that the reason can be read. A
tooltip that only repeats what is on screen, such as a cut-off line in full,
is for the pointer and a tap. On a touch screen every
control is at least 44 by 44 px, and a table becomes a list of cards wherever
the page's column is narrow: on a phone, and beside the sidebar on a tablet.
Animations stop when the system asks for reduced motion. This was checked
with the keyboard, the browser's accessibility tree and an automated checker,
in both themes; every page and dialog was last read that way — the tree a
screen reader is given, node by node, a keyboard walk and axe — on
2026-10-30 in Chrome 156. It has not yet been used with a screen reader by
someone who works with one every day.

The browser never holds a token: the dashboard's own server keeps it in an `httpOnly`
cookie and relays requests to the agent, so the agent needs no CORS and can
stay off the public internet. It has no database and no state of its own —
anything it does, `shipwick` and `curl` can do too.
Details: [dashboard/README.md](../dashboard/README.md).

## 6. deploy.yaml

Only `name` and `image` — or `build` in its place — are required; a folder the
proxy serves itself needs `name`, `static` and `domain`. Annotated example:
[configs/deploy.example.yaml](../configs/deploy.example.yaml).

| Field | Default | |
|---|---|---|
| `name` | — | Lowercase letters, digits, dashes; starts and ends with a letter or digit; max 63. Other applications reach this one at `http://<name>:<port>`. `agent`, `caddy`, `dashboard` and `localhost` are taken |
| `image` | — | Any Docker image reference. Its tag becomes the deployment's version. A private registry needs a credential on the server: `shipwick registry login`, see [Private images](#6-deployyaml) below |
| `build` | — | Build the image on your machine instead of naming one: `build: .`, or `{context, dockerfile}`: the context is relative to deploy.yaml (default `.`, its directory), the Dockerfile relative to the context (default `Dockerfile`); neither may be absolute or climb out of the directory it is relative to. `shipwick deploy` runs `docker build` and sends the image to the server; no `image` and no registry — see [Deployment](#7-deployment) |
| `static` | — | A folder, relative to deploy.yaml, served by Caddy as it is: a built frontend. `static: dist/`, or `{dir, fallback}`. No container: `image`, `build`, `port`, `replicas`, `env`, `health`, `resources`, `volumes`, `publish`, `entrypoint`, `command`, `user`, `init`, `logging`, `pre_deploy`, `jobs`, `backups`, `security` and `deploy.stop_timeout` do not apply. Needs `domain` — see [Deployment](#7-deployment) |
| `static.fallback` | — | A file in the folder answered, with status 200, for every path that names no file: `index.html` for a single-page application. Without it such a path is a `404` |
| `entrypoint` / `command` | the image's | Replace the image's `ENTRYPOINT` / `CMD`. A list of arguments; a string is one argument and is never split — see below |
| `user` | the image's | User the process runs as: `app`, `1000`, `1000:1000` |
| `port` | — | Port the app listens on. Required with `domain` or `health.path` |
| `domain` | — | Public hostname, served over HTTPS by Caddy. May be a wildcard, `"*.example.com"`: every name one label below the domain — see [Wildcards](#11-caddy) |
| `aliases` | — | Up to 20 more hostnames served exactly like `domain`, wildcards included. Needs `domain` |
| `redirects` | — | Up to 20 hostnames redirected (308) to `https://<domain>` — to `https://<domain><path>` for an application with a `path` — path and query kept: `www.example.com`, an old domain. Needs `domain` |
| `path` | — | Serve only this path of the domain and everything under it: `/api` takes `example.com/api` and `example.com/api/users`, not `/apix`. Several applications share a domain under different paths; the longest path wins and an application without one takes the rest. Starts with `/`, no trailing slash, letters, digits and `. _ ~ -` between the slashes, at most 200 characters. Needs `domain` — see [Caddy](#11-caddy) |
| `proxy.strip_prefix` | `false` | Remove `path` from a request before the application sees it: `/api/users` arrives as `/users`. Needs `path`. A static application's files are always looked up without it |
| `proxy.headers` | — | Up to 50 response headers, set on every response the application or its folder gives, over what the application sent under the same name. Not the ones that belong to the connection (`Content-Length`, `Transfer-Encoding`, `Connection`, `Upgrade`, …) |
| `proxy.basic_auth[].path` / `username` / `password` | everything / — / — | Up to 20 accounts asked for by the proxy before a request reaches the application. The password is a secret like an `env` value — at least 8 characters, `${NAME}` filled in the same way — and is never returned by the API. Where paths overlap, the accounts of the longest decide. A username holds no braces: the proxy would read `{…}` as a placeholder |
| `proxy.redirects[].from` / `to` / `status` | — / — / `308` | Up to 100 paths answered with a redirect: `from` is one exact path, `to` a path on the same host or an `https://` URL, `status` one of 301, 302, 307, 308. The query is kept unless `to` has its own |
| `replicas` | `1` | 1–50; must be 1 with `volumes` or `publish` |
| `env` | — | Environment variables; values are never logged or returned by the API. `${NAME}` is filled in when you deploy — by the CLI from its environment or `--env-file`, else by the agent from the secrets stored with `shipwick secret set` — so secrets stay out of the file. `$${NAME}` is a literal `${NAME}` |
| `health.path` | — | Must answer 2xx. One of `path`, `tcp`, `command` |
| `health.tcp` | — | A container port that must accept a TCP connection; `port` is not needed |
| `health.command` | — | A command run inside the replica, as a list; exit 0 is healthy |
| `health.interval` / `timeout` / `retries` | `10s` / `3s` / `3` | |
| `health.start_period` | `0s` | Extra time a replica gets to come up before failed checks count, on top of `interval × retries`; up to `30m` — see [Health checks](#9-health-checks) |
| `resources.cpu` | unlimited | Cores; `0.5`, `2`, … |
| `resources.memory` | unlimited | `128mb`, `512mb`, `1gb`, … |
| `volumes[].name` / `path` | — | A named Docker volume and where it is mounted. Data outlives deployments, rollbacks and `delete`. Needs `deploy.strategy: recreate` |
| `publish[].port` / `host` / `address` / `protocol` | — / same as `port` / every address / `tcp` | A container port published on a port of the server itself, for services that are not HTTP. Needs `deploy.strategy: recreate` and one replica; 80 and 443 are the proxy's — see [Deployment](#7-deployment) |
| `logging.driver` | `json-file` | `json-file` `local` `syslog` `journald` `gelf` `fluentd` `awslogs` `splunk` — see below |
| `logging.options` | — | The driver's options, handed to Docker as given. Collector addresses must be `scheme://host:port`; no option may name a file or socket on the server |
| `pre_deploy.command` / `timeout` | — / `10m` | Run from the new image, with the app's env, before any replica of it starts; a non-zero exit fails the deployment. Timeout 1s–1h — see [Deployment](#7-deployment) |
| `jobs[].name` / `schedule` / `command` / `timeout` | — / — / — / `1h` | A command run on a cron schedule (five fields, **UTC**) in a one-off container from the image. Name: lowercase, digits, dashes, max 40. Timeout 1s–24h |
| `backups.schedule` | — | When the agent backs up the application's volumes: a cron schedule (five fields, **UTC**). Needs `volumes` — see [Backups the server takes](#backups-the-server-takes) |
| `backups.keep` | `7` | How many successful backups are kept, 1–365; the oldest go once a new one has succeeded |
| `backups.before` | — | A command run inside the running replica before the archive is taken, as a list: a dump, a checkpoint. A non-zero exit fails the backup and nothing is archived |
| `backups.before_timeout` | `1h` | How long `backups.before` may run, 1s–24h. A command still running at the limit fails the backup, and nothing is archived. Needs `backups.before` |
| `backups.before_in` | `replica` | Where `backups.before` runs. `replica`: inside the running replica, where a command that passes its limit stays until it ends by itself. `container`: in a container of its own beside the replica — its image, environment and volumes, the replica as `localhost` — which is stopped at the limit. Needs `backups.before` — see [Backups the server takes](#backups-the-server-takes) |
| `backups.stop` | `false` | Stop the application while the archive is taken, and start it again whatever happens |
| `restart.policy` | `always` | `always` `on-failure` `never` |
| `deploy.strategy` | `rolling` | `rolling` `recreate` — see [Deployment](#7-deployment) |
| `deploy.stop_timeout` | `10s` | How long a replica that is being stopped gets between `SIGTERM` and `SIGKILL`, 1s–10m: raise it for WebSockets or long uploads — see [Deployment](#7-deployment). Not for a static application |
| `init` | `false` | `true` runs Docker's init process as the first process of every container of the application — replicas, the pre-deploy hook, jobs, one-off commands — with the image's own as its child: it passes `SIGTERM` on and reaps children. For a process that does not handle the signal as the first process, such as `node server.js`; not for an image that brings its own init (`tini`, s6-overlay) — see [Deployment](#7-deployment). Not for a static application |
| `security.read_only` | `false` | `true` mounts the root filesystem read-only in every container of the application. Volumes and `security.tmpfs` stay writable — see [Security](#12-security) |
| `security.tmpfs[]` | — | Up to 10 directories kept in memory, for what has to be written under a read-only root: a path (`/tmp`), or `{path, size}` with `size` from `1mb` to `1gb`, `64mb` unless set. Empty at every start; mounted `nosuid`, `nodev` and `noexec`, writable by every user; what is written there counts against `resources.memory` |
| `security.capabilities` | Docker's default set | `none`, or a list of the Linux capabilities to keep out of Docker's default set; every other one is dropped. Nothing outside that set is accepted: the key takes away, it cannot add |
| `security.non_root` | `false` | `true` refuses to start a container that would run as root: `user`, or without it the image's `USER`, has to be a numeric id other than 0 |
| `after` | — | `shipwick.yaml` only: names of the applications in the same file that must have deployed before this one starts — see [Quick start](#5-quick-start) |

Mistakes are reported all at once, by field:

```text
invalid deploy.yaml

port:
  invalid value 99999
  expected: a number between 1 and 65535

resources.memory:
  invalid value "abc"
  expected: 128mb, 512mb, 1gb, ...
```

**Private images.** An image in a private registry needs a credential on the
server. Give the agent one, from wherever you run `shipwick`:

```bash
shipwick registry login ghcr.io --username octocat   # asks for the token without echo; or pipe it in
shipwick registry ls                                 # REGISTRY  USERNAME  UPDATED — never passwords
shipwick registry logout ghcr.io
```

The registry is named as image references name it — `ghcr.io`,
`registry.example.com:5000`, `docker.io` for Docker Hub — and there is nothing
to add to `deploy.yaml`. The password or token is never an argument: it is
asked for without echo or read from standard input (`--password-stdin` is
accepted for those used to Docker's flag). The agent checks the credential
against the registry before it stores it, so a mistyped token is refused then
and not by the next deployment; it keeps the password encrypted like a secret
([Security](#12-security)) and sends it with every pull from that registry:
deployments, rollbacks, jobs, a replica whose image was pruned. Use a token
that may only read. Up to 50 registries; logging in and out needs `admin`.

A pull that the registry refuses for want of a credential fails the deployment
with the command to run:

```
pull access denied for ghcr.io/company/api: run shipwick registry login ghcr.io (or check the image name)
```

The alternative is Docker's own login. For a registry without a stored
credential the agent reads `~/.docker/config.json` of the user it runs as
(`DOCKER_CONFIG` is honored), so `docker login <registry>` on the server works
too; where the agent runs in a container, as the installer sets it up, that
file has to be mounted into it, in `/opt/shipwick/compose.override.yml`:

```yaml
services:
  agent:
    volumes:
      - /root/.docker/config.json:/root/.docker/config.json:ro
```

A stored credential takes precedence over that file. Either way, only a
username with a password or token works: credential helpers (`credsStore` in
the Docker configuration, `docker-credential-*` programs) are not supported.
A helper is a program on the server, which the agent's container does not
have, and the agent executes nothing. Nor would the Docker daemon step in:
it pulls with the credential a request hands it and with none otherwise,
whatever the configuration of the user who installed it says. A
`config.json` that names a `credsStore` holds no passwords at all, only the
registries' names, so mounting it gives the agent nothing.

**Registries with tokens that expire.** Amazon ECR and Google Artifact
Registry are the registries people use a helper for, and what the helper
does there is fetch a short-lived token. The same token can be handed to
the agent from wherever the cloud's own CLI is signed in — the pipeline
that deploys, or a scheduled job:

```bash
# Amazon ECR: the token is valid for 12 hours
aws ecr get-login-password --region eu-central-1 \
  | shipwick registry login 123456789012.dkr.ecr.eu-central-1.amazonaws.com --username AWS

# Google Artifact Registry: an access token, valid for an hour
gcloud auth print-access-token \
  | shipwick registry login europe-west1-docker.pkg.dev --username oauth2accesstoken

# Google Artifact Registry: a service account's key, which does not expire
cat key.json | shipwick registry login europe-west1-docker.pkg.dev --username _json_key
```

These are the commands Amazon and Google document for `docker login`, with
`shipwick registry login` in its place: the same user names, the password
on standard input, the registry without `https://`. The account, the region
and the location are yours.

Logging in as the step before `shipwick deploy` covers the deployment: the
agent pulls the image while the token is fresh. The server needs the
registry again later only for an image it no longer has — a rollback to a
version whose image was pruned, a replica recreated after its image was
removed — and then a token from the last deployment has expired. Where
that matters, renew it on a schedule shorter than the token's life (every
few hours for ECR), or use a credential that does not expire: a service
account key for Artifact Registry, with a role that only reads. Storing a
registry credential needs an `admin` token; give the job one of its own,
with an end. A pull that fails for an expired token says which command to
run.

**Running something other than the image's default.** `entrypoint`, `command`
and `user` replace the image's `ENTRYPOINT`, `CMD` and `USER`, the way
`docker run --entrypoint`, its trailing arguments and `--user` do — a worker
from the same image as the API, say:

```yaml
image: ghcr.io/company/my-api:1.4.2
command: ["node", "worker.js"]
user: "1000:1000"
```

Each is a list of arguments, passed to the container exactly as written. A
string is one argument, spaces included: there is no shell in between, so
`command: node worker.js` starts a program called `node worker.js`. Use a list
for several. Whatever runs, runs inside the container, as the image's own
command would; nothing in `deploy.yaml` runs on the server.

**Shipping logs elsewhere.** Replica logs go to the server's disk, capped at
3 × 10 MB per container, and `shipwick logs` reads them there. `logging`
hands them to a Docker logging driver instead:

```yaml
logging:
  driver: gelf
  options:
    gelf-address: udp://logs.example.com:12201
    tag: "{{.Name}}"
```

The options are the driver's own and reach Docker as written; Shipwick checks
only that a collector address is `scheme://host:port` (a socket is a path on
the server, and Shipwick never touches those) and that no option names a file
on the server. One option is a credential: `splunk-token`, the HEC token of
the `splunk` driver. It is treated like an `env` value — encrypted on the
server, shown as `********` in every answer of the API and never handed out
again — and it may be written as `${SPLUNK_TOKEN}`, filled in from a secret
stored with `shipwick secret set` ([Secrets](#5-quick-start)) like an `env`
value is. With `json-file` or `local` the caps stay unless you set
`max-size` and `max-file` yourself. With a remote driver, `shipwick logs`
keeps working through the local copy Docker keeps for `docker logs` — its
dual logging, on by default since Docker 20.10; if it was turned off
daemon-wide, `shipwick logs` shows nothing for that application. The log
archive reads the same copy: what `shipwick logs` can show of a container,
the archive can keep of it when it ends, and no more.

The options are the daemon's to act on, not the container's: the connection
to the address an option names is made by the daemon, from the server, and a
driver's `env`, `env-regex` and `labels` options copy the container's
environment values into every log line. Give them the care `env` gets, and
treat the collector as a place the application's secrets can arrive.

## 7. Deployment

Deployments are **rolling**: replicas are replaced one at a time.

```text
v1.4.1  ├── replica 1 ──▶ v1.4.2 replica 1 starts ─▶ healthy ─▶ takes traffic ─▶ old replica 1 retired
        ├── replica 2 ──▶ v1.4.2 replica 2 …
        └── replica 3 ──▶ v1.4.2 replica 3 …
```

1. The image is pulled. If the registry is unreachable but the image exists
   locally, the local copy is used and a warning is recorded.
2. For each replica in turn: the new one is started and must pass its
   [health check](#9-health-checks) (or, without one, stay up through a short
   stabilization window). Only then does it [join the rotation](#11-caddy) in
   place of its predecessor, which is taken out of rotation first and stopped
   gracefully second. The next replica starts once the old one is gone.
3. When every replica has been replaced, the deployment becomes `ACTIVE` in a
   single database transaction.

**Never more than one extra container.** Starting the whole new version next to
the old one would be simpler — and would need twice the memory for the duration,
which is exactly what a small server does not have. Rolling peaks at N+1
containers, and serving capacity never drops below N. Replicas with nothing to
replace (a first deployment, scaling up) start together; when scaling down, the
surplus replicas are retired last. During a rollout, both versions serve side
by side for a moment — as with any rolling update, the two must be able to
coexist (database migrations, above all, must be backward compatible).

**Time to finish.** A replica that has been replaced is sent `SIGTERM` and
then has `deploy.stop_timeout` — 10 seconds unless you set it, up to 10
minutes — to finish what it has in hand before it is killed. The deployment
does not wait for the last of them: once every new replica serves, it is
`ACTIVE` and done, and the old containers leave in the background. (A
deployment started while one is still leaving waits for it before it starts a
replica, and says how long it waited.) The same grace period applies whenever
Shipwick stops a replica of the application: `shipwick stop`, `delete`, a
restart of an unhealthy replica — and those do wait for it.

```yaml
deploy:
  stop_timeout: 2m   # WebSockets, long uploads: let them finish
```

What the time is used for is the application's business. A process that
handles `SIGTERM` — stops accepting, finishes its requests, exits — leaves
cleanly and usually at once. One that does not handle it keeps running, and
keeps receiving a share of the requests, until the time is up and it is
killed with whatever it was serving; a program started as the container's
first process (`CMD ["node", "server.js"]`) ignores `SIGTERM` unless it
installs a handler. Shipwick tells you when that happened:

```text
The replaced container shipwick_my-api_6_1 did not exit within 10s of SIGTERM and was killed. If its process has no handler for SIGTERM, set init: true and the signal ends it at once; to let it finish its requests, handle SIGTERM in the application; to give it longer, set deploy.stop_timeout
```

The line appears among the application's events (`shipwick status`, the
dashboard) once the old container is gone, which is after the deployment has
completed; `shipwick stop` writes the same line about a replica it had to
kill. Until it is gone, `shipwick status` lists the old container as
`stopping`, apart from the replicas.

**An init process.** The kernel hands the first process of a container no
signal it has not installed a handler for, which is why `node server.js`
sits out its grace period. `init: true` puts Docker's own init process in
front of it:

```yaml
init: true
```

The init process passes `SIGTERM` on to the application, which is then an
ordinary process and ends on it at once, and it reaps the children the
application leaves behind. The same ten-line Node server, stopped with
`shipwick stop`, took 0.3 seconds with `init: true` and 10.4 seconds — its
whole grace period, then the kill — without. It applies to every container
of the application: replicas, the pre-deploy hook, jobs and one-off
commands. It is not the default, because an image that brings its own init
does not want a second one: s6-overlay refuses to start unless it is the
first process, and an image whose entrypoint is `tini` would run two.
`shipwick init` writes `init: true` into the `deploy.yaml` of a Node project
whose Dockerfile it writes. An application that handles `SIGTERM` to finish
its requests still does under an init process; ending at once is what
happens to one that does not.

**`recreate`, for what cannot run twice.** A database, or anything that holds a
lock, cannot have two versions running at once. With `deploy.strategy:
recreate` the running version is taken out of the proxy and stopped *first*,
then the new one is started and verified; the application is down for as long
as the new version takes to start. If the new version fails, the old
containers — kept, stopped — are started again. Applications with `volumes`
must use it.

**Old images are removed.** After a successful deployment, the images that only
retired deployments of the application refer to are removed from the server, so
a server that deploys daily does not fill its disk with versions nobody can
return to. Two are always kept per application: the one running, and the one
of the most recent earlier version — the rollback target, so a rollback never
waits for a pull. Images another application uses, or a container started
outside Shipwick, are never touched. An image `shipwick deploy` built and
sent for a deployment the agent then refused is removed by the next sweep
once it is ten minutes old, and by `delete` at any age. A deployment that
fails, or is rolled back, removes the image it named as soon as it has
ended — unless that image is the one running or the rollback target.

**Images built where you are.** With `build: .` in place of `image`, there is
no registry in the picture. `shipwick deploy` runs `docker build` on your
machine — the project and Docker are already there — for the server's
architecture (`--platform`, asked of the agent, so a laptop of one kind builds
for a server of another), tags the result `shipwick.local/<name>:<UTC
stamp>-<4 hex>`, saves it and streams the archive to the agent, which loads it
and deploys it like any other image. Before it builds, it has the agent
validate the file — `POST /applications/{name}/validate`, the checks of a
deployment without the deployment — so that what only the server can know (a
domain another application serves, a port already published, a secret that is
not stored) is said before the build and the upload rather than after them; an
agent older than that operation is asked whether the domain is free, as
before. In a terminal the build is one line that moves — `Building the image
(12s) — #9 [build 4/6] RUN npm ci` — and its whole output appears only when it
fails; `shipwick deploy --verbose` shows every line as it is printed, and so
does any run whose output is not a terminal, since a pipeline's log is where a
build is read. Several applications of a `shipwick.yaml` building at once in a
terminal are silent until each build ends.
`shipwick.local` is a host that does not exist, on purpose: nothing can pull
from it, so such an image is either on the server or it is not, and a
deployment whose image is gone (pruned, or a rollback to a version that was
never sent to this server) says so and asks for another `shipwick deploy` from
the project. An image under `shipwick.local` is the application's own: another
application's tag in `deploy.yaml`, or given to `redeploy`, is refused with the owner's
name. Old local images are pruned like any other; the two that matter
stay. The first deployment sends the whole image; after that only the layers
the server does not have travel. The CLI asks the agent which of the
image's layers its Docker lacks and leaves the others out of the archive, so a
change to your code costs the size of the layer that holds it, not of the base
image beneath it:

```
✓ Sent image to the server (22 KB; the server had the rest of 57.9 MB)
```

(a Node application on `node:22-alpine`, measured.) This works with both of
Docker's image stores, on your machine and on the server. It is an economy,
never a condition: with an agent older than 0.5, an archive in a layout the
CLI does not know (Docker before 25), or a server that lost a layer in the
meantime, the whole image is sent as before. The server never builds: a Dockerfile runs whatever
it likes, with the network and CPU of the machine it runs on, and that machine
should be yours. `docker` must be installed where `shipwick deploy` runs.
`shipwick validate` describes the build and does not run it; `--image` does
not apply to an application with `build:`.

**Volumes.** `volumes` mounts named Docker volumes into the replica:

```yaml
name: postgres
image: postgres:17
port: 5432
replicas: 1
env:
  POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
volumes:
  - name: data
    path: /var/lib/postgresql/data
deploy:
  strategy: recreate
```

The volume is `shipwick_postgres_data` on the server. It belongs to the
application, not to a deployment: a redeploy, a rollback and even
`shipwick delete` leave it where it is. `shipwick volumes` lists every volume
on the server with the application it belongs to, how much it holds, and
whether that application still exists; `shipwick volumes rm
shipwick_postgres_data` removes one whose application was deleted, after
asking, and refuses one whose application still exists — that data is the
application's, and `shipwick restore` is the way to replace it. Other
applications reach the database at `postgres:5432` — see [Caddy](#11-caddy).
Volumes are named volumes only; a path on the host cannot be mounted.

**Several applications at once.** A `shipwick.yaml` (see [Quick
start](#5-quick-start)) is deployed as several ordinary deployments, one per
application, each with its own record, lock, health checks and rollback; the
agent never sees the file. The CLI holds the order: an application starts when
every name in its `after` has completed an `ACTIVE` deployment in this run, at
most four run at a time (`--parallel`), and one that waits for an application
that failed, or was itself skipped, is skipped — a failure is reported, never
propagated by timing. `after` is about readiness, not reachability: names on
the services network resolve whatever the order, so `after: [postgres]`
belongs on an application that would exit without its database, not on every
consumer of another service.

**Ports that are not HTTP.** The proxy speaks HTTP. A service that does not —
a database a laptop connects to, a game server — is published on the server's
own ports with `publish`:

```yaml
name: postgres
image: postgres:17
replicas: 1
env:
  POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
volumes:
  - name: data
    path: /var/lib/postgresql/data
publish:
  - port: 5432        # inside the container
    host: 15432       # on the server; default: the same as port
    address: 10.0.0.5 # optional; default: every address of the server
    protocol: tcp     # or udp
deploy:
  strategy: recreate
```

Nothing else changes: the container is on the same networks, other
applications still reach it at `postgres:5432`, and the port comes and goes
with the replica. A published port needs `deploy.strategy: recreate` and one
replica — a server port has one holder, so the old version must be gone before
the new one binds it — and 80 and 443 are the proxy's. The ports the proxy and
the agent listen on (80, 443, 8080, 8443 and the agent's own), and a port
another application already publishes, are refused
before anything is started. `shipwick validate` lists the published ports in its
summary.

**Docker's published ports bypass the host firewall.** On most distributions
Docker inserts its own iptables rules ahead of ufw's or firewalld's, so a port
published on every address is reachable from the internet whatever the
firewall says. Publish only what must be reachable from outside the server,
bind it to a private address where one exists (`address: 10.0.0.5` — a VPN or
private-network interface), and keep what only other applications need
unpublished: they reach it by name on the `shipwick` network.

**Backups.** There are two kinds, and they are for different things.

*The server takes them*: on the schedule under `backups` in deploy.yaml, or
when you say `shipwick backups run`. They stay on the server and, if the agent
has a bucket, in the bucket; the agent counts them, removes the oldest, and can
prove that one restores. This is the backup that happens without anyone
remembering, and it has a section of its own:
[Backups the server takes](#backups-the-server-takes).

*You take one*: `shipwick backup` downloads every volume of an application to
your machine as a tar archive, as it is right now, and `shipwick restore` puts
one back. The server keeps nothing. This is for moving data between servers,
for a copy before a risky change, for restoring an archive that came from
somewhere else:

```bash
shipwick backup postgres                       # postgres-data-20260927-153000.tar
shipwick backup postgres --volume data -o /srv/backups
shipwick stop postgres
shipwick restore postgres postgres-data-20260927-153000.tar
shipwick start postgres
```

Such a backup is taken while the application runs, unless it is stopped. A
database that is being written to may not be consistent in the copy — the CLI
says so when the application is running; stop it first. A restore replaces
*everything* in the volume with the archive's contents, so it requires the
application to be stopped and leaves it stopped.
The archives are plain tar files holding the volume's contents, relative to
the mount point; anything that can write such a tar can be restored. It is
written as it is, device nodes and setuid bits included; the daemon keeps it
inside the volume, and the container's defaults — `no-new-privileges` and the
daemon's device cgroup — are what hold what it may contain.

**A folder instead of a container.** A built frontend — the `dist/` of a Vite
or Nuxt site, the `out/` of a Next export, any folder of HTML, CSS and
JavaScript — needs no container of its own; Caddy serves files. `static` names
the folder, relative to `deploy.yaml`:

```yaml
name: web
static: dist/
domain: example.com
redirects: [www.example.com]
```

`shipwick deploy` sends the folder as it is — run the build first — and the
agent puts it in front of Caddy and routes the domain to it. The agent is
asked to validate the file before the folder is uploaded, as before a build.
Everything sent
is served to anyone who asks for its path, so what describes the site stays
out: `deploy.yaml` and `shipwick.yaml`, `.git` and `.env` files, wherever
they are in the folder. Everything else in the folder is sent and served,
dotfiles included — `.well-known` is content, and so is any other file that
begins with a dot: run the build into a folder of its own, not into the
project's root.

```text
✓ Validated deploy.yaml
✓ Uploaded dist/: 42 files, 3.1 MB
✓ Received 42 files (3.1 MB)
✓ Copied 42 files into the proxy
✓ Found index.html
✓ Routed https://example.com to the uploaded files
✓ Deployment successful
```

The folder must hold an `index.html`; a request for a directory gets it, a
request for a path that names no file gets a `404`. A single-page application,
whose router reads the path in the browser, names the page that answers
those instead:

```yaml
static:
  dir: dist/
  fallback: index.html
```

Every path that names no file is then answered with that page and status 200,
a missing image or script included. The file must be in the folder: the CLI
looks before it uploads, the agent before it routes. `shipwick init` writes
the line for a project built by Vite alone.

A folder may be up to 512 MB. Nothing
that describes a container applies — there is none: no `image`, `port`,
`replicas`, `env`, `health`, `resources`, `volumes`, `jobs`; `domain`,
`aliases` and `redirects` work as for any application, and so do `stop`
(the domain answers `503`), `start`, `rollback` and `delete`. `shipwick logs`,
`metrics` and `run` have nothing to show and say so. The version of a static
deployment is the first twelve characters of the folder's digest: the same
files make the same version, on any machine. The agent keeps the folder that
serves and the one before it — the rollback target — and removes older ones;
`shipwick rollback` needs no upload. An application that stops being a folder
— the next deployment names an image — keeps the last folder for as long as a
plain `shipwick rollback` would return to it, which is until its second
container version; after that nothing of it is left in the proxy.

**A deployment that fails is undone.** If a new replica crashes or never
becomes healthy, its last log lines are saved with the deployment, the new
containers are removed, and:

- if it was the *first* replica — the usual case; a bad image rarely survives
  its first health check — nothing of the old version was touched: `FAILED`;
- if some old replicas had already been replaced, they are **recreated from the
  previous deployment's stored configuration**, verified, and traffic returns
  to them: `ROLLED_BACK`. The new replicas that were already serving keep
  serving until the restored ones are ready, so capacity does not dip twice.

Measured on a real server stack, under constant load: a rolling redeploy of 3
replicas — 100 of 100 requests `200`, 3–4 containers throughout; a rollout
sabotaged at its second replica — rolled back, 76 of 76 requests `200`.

When a deployment fails, you are told why, and whether users were affected:

```text
✗ Deployment failed

  replica 1 exited with code 1 shortly after start

  Last output of replica 1:
  panic: DATABASE_URL is not set

my-api is still running 1.4.1; the failed deployment did not affect it.
```

One deployment per application at a time; a second is refused rather than
queued. Every attempt is kept as history, visible in `shipwick status`.

**Deployments survive an agent restart.** Upgrading Shipwick restarts the
agent, and so may a reboot or a crash. A deployment that was running at that
moment is not failed: the agent picks it up where it was when it starts —
containers it had created are kept, replicas that were already serving keep
serving, only what was not done is done — and the deployment's events say
`Resumed after the agent restarted`. `shipwick deploy` waits through it: it
reports that the agent is not responding, and goes on when it is back. The
exception is a `pre_deploy` command that was running when the agent stopped.
It is not run a second time; the deployment fails and says so, nothing of the
running version has been touched, and you deploy again once you have looked
at what the command left behind. Running applications are not affected by
agent restarts or upgrades. What each kind of deployment does when the agent
is killed under it, and what a full disk, a silent Docker daemon or a reboot
do, is in [When things break](#when-things-break).

### Before the replicas start: migrations

`pre_deploy` runs a command from the **new** image, with the application's
environment and limits, once the image is pulled and before any replica of the
new version exists:

```yaml
pre_deploy:
  command: ["dotnet", "Migrate.dll"]
  timeout: 10m # default 10m
```

The deployment shows `Running pre-deploy command` and `Pre-deploy command
finished (12s)`. If the command exits non-zero or outlives its timeout, the
deployment is `FAILED` before anything was started, and the last lines of its
output are in the deployment's events — `shipwick deploy` prints them under the
error. The version that is serving is not touched.

The command runs **next to the running version**, under `recreate` too, whose
replicas stop only afterwards. What it does must therefore be safe next to the
old code: add a column, do not drop one — the same backward compatibility a
rolling update asks of migrations anyway. The container gets no `volumes`: a
replica may be writing them.

### Scheduled jobs and one-off commands

`jobs` runs commands on a schedule, each in a fresh container from the
application's image, with its environment, limits and network — it reaches the
database at `postgres:5432` like a replica does — and without its volumes:

```yaml
jobs:
  - name: nightly-report
    schedule: "0 3 * * *" # minute hour day-of-month month day-of-week, UTC
    command: ["node", "report.js"]
    timeout: 1h # default 1h
```

Schedules are the five cron fields — `*`, values, ranges, lists, steps such as
`*/15`, month and weekday names — and are read in **UTC**, whatever the server's
time zone. A job runs once per firing, at most one run of it at a time: a run
that is still going when the schedule fires again is left alone and the firing
is skipped. A run that outlives its timeout is stopped. A stopped application
runs no jobs. A job of the previous version that is still running when a
deployment finishes runs to its end.

```text
$ shipwick jobs my-api
NAME            SCHEDULE     LAST RUN  STATUS           NEXT (UTC)
nightly-report  0 3 * * *    21h ago   succeeded        2026-03-02 03:00
cleanup         */15 * * * * 4m ago    failed (exit 1)  2026-03-01 12:15
```

`shipwick jobs run my-api nightly-report` starts a job now and waits for it;
`shipwick jobs logs my-api cleanup` shows the last run's output. Failed and
timed-out runs appear in `shipwick status` as events; successful ones only in
the history, since jobs run often. The last 50 runs of each job are kept.

`shipwick run` does the same for a command you type — a migration by hand, a
console script, a look around:

```text
$ shipwick run my-api -- rails db:migrate
== 20260301 AddIndexToOrders: migrating ===
== 20260301 AddIndexToOrders: migrated (0.0412s) ===
```

The command follows `--` and runs on the server, for at most an hour; its
output is printed when it finishes, and `shipwick` exits with its exit code.
Several commands may run at once. Every run keeps the last 200 lines (64 KB) of
what the command wrote; the container itself is removed. The command line
itself is kept with the run as well, and the dashboard and the API
(`GET /applications/<name>/runs`) show it to every token that can read the
application — so a credential does not belong in it: `psql postgres://app:hunter2@postgres/app` typed after `--`
is readable by everyone on the server afterwards. Put the password in `env`
as `${NAME}` and let the command read it from the environment, as the image's
own command does. A job's output goes
through Docker's default log driver, whatever `logging` says: that copy is
where the run's output is read from. The log archive keeps more of it, the
last 10,000 lines: `shipwick logs my-api --run <id>`, see
[Output that outlives its container](#output-that-outlives-its-container).

If the agent restarts while a job runs, the run is marked `interrupted` and
its container removed on the next start; the job runs again at its next
scheduled time. A firing that fell while the agent was down is not caught up.

**Being told.** Set `SHIPWICK_WEBHOOK_URL` in the agent's `.env` and every
deployment's outcome is posted there, as is an application whose replicas have
all stopped serving, and its recovery: `deployment.succeeded`,
`deployment.failed`, `deployment.rolled_back` (automatic, or `shipwick
rollback`), `application.down`, `application.recovered`, `job.failed`,
`backup.failed` (a scheduled backup, or the daily one of the agent's own
state), and `certificate.expiring` when a hostname's certificate has 14 days
left and again at 3 ([Caddy](#11-caddy)). Beyond those only the alerts below — a
single replica restarting is in `shipwick status`, not in your chat. A
Slack (`hooks.slack.com`) or Discord (`discord.com/api/webhooks/…`) URL gets a
plain message:

```text
my-api deployment of 1.4.3 failed: replica 1 exited with code 1 shortly after start. my-api is still running 1.4.2; the failed deployment did not affect it
```

Any other URL gets the same sentence with the facts beside it:

```json
{
  "event": "deployment.succeeded",
  "application": "my-api",
  "deployment_id": 42,
  "version": "1.4.2",
  "message": "my-api is running 1.4.2, replacing 1.4.1",
  "at": "2026-03-01T10:00:00Z",
  "server": "vps-1"
}
```

With `SHIPWICK_WEBHOOK_SECRET` set, each request carries
`X-Shipwick-Signature: sha256=<hex HMAC-SHA256 of the body>`. The URL must be
HTTPS unless it points at the server itself or a private address. A delivery
that fails is retried after 1, 5 and 25 seconds; a webhook that is down never
holds up a deployment, and the agent's log names only the webhook's host — a
Slack URL is a credential.

**Alerts.** A notification says that something happened. An alert says that
something is the case and, left alone, ends badly. There are five:

| Alert | Raised when | Cleared when |
|---|---|---|
| `memory` | A replica is at or above 90% of its `resources.memory` for three samples in a row (a minute and a half). Applications without a memory limit have no such alert | It is below 80% |
| `disk` | The disk that holds the agent's data directory — in the standard installation the disk Docker keeps images and volumes on — is 85% full: a warning. At 95%: critical | It is below 80% |
| `restarts` | The supervisor has restarted the same replica three times within ten minutes. Held back while the application is down or the replica crash-looping | Fewer than three restarts in the last ten minutes |
| `unhealthy` | An application has had fewer healthy replicas than it should for five minutes: a warning. After an hour: critical | Every replica is healthy and has stayed up for a minute |
| `docker` | The Docker daemon has not answered for 30 seconds: critical. Nothing is supervised, deployed or routed meanwhile — see [When things break](#when-things-break) | It answers |

Each is raised once and cleared once, however long it lasts; a warning that
turns critical is told a second time. The two thresholds are
`SHIPWICK_ALERT_MEMORY_PERCENT` and `SHIPWICK_ALERT_DISK_PERCENT` (§4); an
alert is cleared ten points below the memory threshold and five below the
disk's, so a value that hovers at the threshold is one alert. `application.down`
and `application.recovered` are sent at once, as before; `unhealthy` is what
follows when the outage lasts, and it also covers an application that is only
degraded, which nothing else reports.

Alerts go to the webhook as `alert.raised` and `alert.cleared`, with the same
kind of sentence —

```text
my-api replica 1 is at 93% of its memory limit (240 MB of 256 MB). At the limit it is killed and restarted; raise resources.memory in deploy.yaml, or watch it with: shipwick status my-api
```

— and, in the JSON form, `"alert": {"kind": "memory", "severity": "warning",
"replica": 1}` beside it. One about an application is in its events too. What
is active right now is shown by `shipwick server status`, under the disk's
usage, and by `shipwick doctor`, where a critical alert counts as a problem:

```text
$ shipwick server status
…
Token          laptop (admin)
Disk           35 GB of 40 GB used (87%)

! The server's disk is 87% full (5 GB of 40 GB free). See what takes the space with: docker system df
```

Active alerts are kept in the agent's memory: after the agent restarts, one
whose condition still holds is raised again. Stopping or deleting an
application drops its alerts without a message.

### Output that outlives its container

What a container printed is Docker's to keep, and Docker keeps it as long as
the container. A rollout removes the replicas it replaces, a failed
deployment is cleaned up, a job's container goes when the job is done — each
takes its output along; and a replica that crashes and is started again keeps
its log only until the logging driver rotates it away. So the agent copies
the last output of every container whose run ends into a *log archive* on the
server, with what it is the output of and how it ended:

| What ended | What is kept of it |
|---|---|
| A replica that exits by itself: a crash, a kill for memory, a clean exit. Copied when the supervisor notices, in the background | The run's last 2,000 lines, at most 1 MB |
| A replica the supervisor restarts for failing its health check | The same, of the run that was ended |
| The replicas of an application that is stopped | The same |
| A container that is removed: a replica a deployment replaced, the replicas of a deployment that failed, a leftover | What it printed since its last copy, within the same bound, taken before it is removed |
| A run of a job, of a `pre_deploy` command, of `shipwick run` | Its last 10,000 lines, at most 4 MB |

A line longer than 16 KB is cut there. Every line keeps the time Docker
recorded for it and whether it was written to standard output or standard
error. A copy begins where the last copy of the same container ended, so no
line is kept twice: a replica in a crash loop leaves one entry for each
attempt, with that attempt's output. A container that printed nothing leaves
no entry — unless it died, with an exit code other than 0 or for memory: that
it died is then the entry.

**Why did it die?** One command, the morning after:

```text
$ shipwick logs my-api --previous
#12 replica 1 (1.4.2), shipwick_my-api_12_1: crashed (exit 1) 6h ago; 153 lines
…
panic: runtime error: invalid memory address or nil pointer dereference
```

`--previous` (`-p`) shows the last run of a replica that ended, whatever
ended it; `--deployment` and `--replica` narrow it. `shipwick status` names
the exact entry when it shows a replica that died or a deployment that
failed:

```text
Replica 2's last output before it ran out of memory, 5m ago:   shipwick logs my-api --id 41
What deployment #13 printed before it failed:                  shipwick logs my-api --deployment 13
```

`shipwick logs my-api --list` lists what is kept — the entry's id, when and
why its container ended, how many lines — and `--id` shows one entry;
`--run <id>` shows the output of a run of a job or a command, by the run's
id, which `--list` and `shipwick jobs logs` show. `-n` limits an entry to its last
lines, `-t` adds the times.

**Searching.** `--search` looks through what is kept and what the replicas
that exist still hold, together:

```text
$ shipwick logs my-api --search "connection refused" --since 2h
== #12 replica 1, shipwick_my-api_12_1, kept as 41 ==
2026-10-04 03:12:44.108 dial tcp 10.0.0.5:5432: connect: connection refused
== #13 replica 1, shipwick_my-api_13_1 ==
2026-10-04 03:40:02.551 dial tcp 10.0.0.5:5432: connect: connection refused
```

The text is looked for inside lines, whatever its case; it is not a pattern.
`--since` and `--until` take how long ago (`30m`, `2h`, `7d`), a date or a
time in RFC 3339; `--deployment <#>`, `--replica <n>` and `--run <id>` narrow
where the lines come from. Each of them works without `--search` too:
`shipwick logs my-api --since 2h` is everything the application printed in
the last two hours, kept or current, and `--deployment 13` everything
deployment #13 printed. The newest `-n` lines that match are shown (100; up
to 5000), oldest first, under a line for each container they come from. Of a
container that exists its last 50,000 lines are looked at; the output of a
job that is still running is found once the run has ended.

A search reads; there is no index. The agent rules out what the question
rules out — other deployments, other replicas, entries from before `--since`
— and reads the rest, about 128 MB for one request, and the CLI asks again
from where the last answer stopped. On the development stack, an application
with 2.5 million archived lines in 257 entries (301 MB of output, 64 MB on
the disk) was searched to the end in 1.3 seconds, over three requests.

**How much, and for how long.** An entry is kept for 14 days after its
container ended (`SHIPWICK_LOG_RETENTION_DAYS`), and the archive takes at
most 1 GB of the disk (`SHIPWICK_LOG_RETENTION_SIZE`); the lines are stored
compressed, about a fifth of their size. Over that size, the application
that holds the most loses its oldest entries first: one that fills the
archive makes room out of its own output, and what a quiet application
printed when it crashed last week stays. While the disk is as full as its
alert's threshold (85%, `SHIPWICK_ALERT_DISK_PERCENT`) the archive does not
grow at all: a new entry makes room for itself by removing at least as much.
The output of a job's runs follows the job's history, its last 50 runs.
`SHIPWICK_LOG_RETENTION_SIZE=0` keeps nothing. `shipwick server status` shows
what the archive holds.

**Where it is, and where it is not.** The lines are gzip files under
`<data dir>/logs`, one per entry, readable on the server with `zcat`; the
agent's database holds one row for each, not the output. They are as
sensitive as the logs themselves — whatever the application printed — and
are treated as such: reading the archive takes the role that reads the logs;
the archive puts nothing into events, notifications or the audit trail (a
failed deployment's events quote the last 20 lines of the replica that
failed, as they always did); and the files are not encrypted, like the logs
Docker keeps next to them. Three
things leave it behind on purpose:

- `shipwick delete` removes the application's archived output with it. The
  volumes and the backups stay, because the application may want its data
  back; nothing needs its old output back.
- The backup of the agent's state does not hold it: seven daily copies of
  every line would be most of the backup. A database restored from one
  starts with an empty archive.
- An export does not hold it, like the history: it describes the old server.

**What cannot be kept.** The copy reads what `shipwick logs` reads. A
container removed by something other than Shipwick — `docker rm`, a prune —
takes its output with it, and so do lines the logging driver had already
rotated away (30 MB per container, unless `logging` says otherwise) and the
output of an application whose remote logging driver keeps no local copy
(§6). An agent that was down when a replica died makes the copy when it
starts, as long as the container is still there.

### Backups the server takes

An application with volumes gets a `backups` block, and the agent archives its
volumes on that schedule:

```yaml
name: postgres
image: postgres:17
volumes:
  - name: data
    path: /var/lib/postgresql/data
deploy:
  strategy: recreate
backups:
  schedule: "0 3 * * *"     # five cron fields, UTC, like jobs
  keep: 7                   # successful backups kept; default 7
  before: ["pg_dump", "-U", "postgres", "-f", "/var/lib/postgresql/data/backup.sql", "app"]
  before_timeout: 1h        # how long `before` may run; default 1h, up to 24h
  before_in: replica        # where `before` runs: replica (default) or container
  stop: false               # stop the application for the archive; default false
```

A backup is one tar archive per volume, the same archive `shipwick backup`
downloads. Two things decide whether what is in it can be trusted:

- `before` runs inside the running replica first, as a list of arguments, never
  through a shell: a dump written into the volume, a checkpoint. If it exits
  non-zero the backup fails and nothing is archived — an archive without the
  dump it was meant to hold is not the backup you asked for. It has an hour,
  or what `before_timeout` says, up to 24h; the application is held for as
  long as it runs. A command still running at the limit fails the backup the
  same way, with an error that names the key. Docker has no way to end a
  command once it was started in a container, so one that hangs stays there
  until it ends by itself or the application is deployed or restarted; the
  backup no longer waits for it. `before_in: container` runs it where it can
  be ended: see below.
- `stop: true` stops the application for as long as the archive takes and
  starts it again whatever happens, a failed backup included. This is the one
  way to a consistent copy of files a process keeps open and has no dump tool
  for. The application is down meanwhile, and its event feed says so.

Both may be given: the command runs, then the application stops. Without
either, the archive is taken from under the running process, which is fine for
uploads and not for a database.

**A `before` that is ended at its limit.** With `before_in: container` the
command does not run inside the replica but in a container of its own next to
it, for as long as the command takes. At `before_timeout` that container is
stopped — `SIGTERM`, and `SIGKILL` if it is still there ten seconds later —
and removed, the backup
fails with `backups.before did not finish within 1h and was stopped; nothing
was archived. …`, and nothing of the command is left; the same happens when the agent is stopped
while it runs. The replica is not touched.

```yaml
backups:
  schedule: "0 3 * * *"
  before: ["pg_dump", "-U", "postgres", "-h", "localhost", "-f", "/var/lib/postgresql/data/backup.sql", "app"]
  before_timeout: 30m
  before_in: container
```

What the container shares with the replica, and what it does not:

| | |
|---|---|
| The image, the `env` values, `user` and the `resources` limits | The same. The limits are its own: a dump's memory is not taken from the replica's |
| The volumes | Mounted at the same paths, so a dump written into a volume is in the archive |
| The network | The replica's own: `localhost` and `127.0.0.1` are the replica, on every port it listens on |
| The rest of the replica's filesystem | Not there: the container starts from the image. A socket the application keeps under `/var/run` or `/tmp` cannot be reached |
| The replica's processes | Not visible: a command that signals the application's process does not find it |
| The image's entrypoint | Not run: the command is started as it is written, as it would be inside the replica |

So a command that talks to the application over the network works unchanged
(`redis-cli SAVE`, `psql -h localhost -c CHECKPOINT`), and one that looks for
a socket by default must be told a host: `pg_dump` and `psql` need
`-h localhost`, `mysqldump` and `mysql` `-h 127.0.0.1`, with a password where
the database asks for one over TCP (PostgreSQL's image trusts `localhost`;
MySQL's wants `-p` or `MYSQL_PWD`). That difference is why `replica` remains
the default: nothing changes for a configuration that does not ask. A scheduled
job and the pre-deploy command were containers all along, and are stopped and
removed at their `timeout` the same way.

```text
$ shipwick backups postgres
ID   WHEN      TRIGGER    SIZE      WHERE                   STATUS      VERIFIED
5    25s ago   schedule   39 MB     local, s3 (encrypted)   succeeded   -
4    42s ago   manual     39 MB     local, s3 (encrypted)   succeeded   -
3    1m ago    schedule   39.1 MB   local, s3 (encrypted)   succeeded   1m ago
```

| | |
|---|---|
| `shipwick backups <app>` | The backups the server keeps |
| `shipwick backups run <app>` | Take one now, as the schedule would; works without a `backups` block too |
| `shipwick backups verify <app> [id]` | Prove that a backup restores; the latest unless an id is given |
| `shipwick backups restore <app> <id>` | Replace the volumes with a backup's contents. The application must be stopped and stays stopped; asks for its name |
| `shipwick backups download <app> <id> [-o dir]` | Fetch a backup's archives, decrypted, as `<app>-<volume>-backup-<id>.tar` |
| `shipwick backups rm <app> <id>` | Remove one, from the server and the bucket; asks first, `--yes` to skip |
| `shipwick backups decrypt <file>` | Decrypt a file taken from the server or the bucket, on your machine |
| `shipwick backups adopt [app]` | Record the backups that the directory and the bucket hold and the agent's database does not know, as after [restoring the agent's state](#backups-the-server-takes); everything, or one application's |

`shipwick status` has a line for it — `Backups   daily at 03:00 UTC, last 5h
ago (2.1 GB), 7 kept`, or the failure — and a scheduled backup that fails is
posted to the webhook as `backup.failed`.

**Where they go.** Always to a directory on the server:
`<data dir>/backups/<application>/<id>/<volume>.tar`, which with the
installer's setup is inside the agent's data volume (`SHIPWICK_BACKUP_DIR`
moves it — to a mount of another disk, say, added in
`compose.override.yml`). **A backup on the same disk protects against a bad
deployment, a dropped table, a mistake; it does not protect against losing the
server.** For that, give the agent a bucket on any S3-compatible service —
AWS S3, Cloudflare R2, Backblaze B2, MinIO — in `/opt/shipwick/.env`:

```bash
SHIPWICK_BACKUP_PASSPHRASE=<a long passphrase; keep a copy off the server>
SHIPWICK_BACKUP_S3_ENDPOINT=https://<account>.r2.cloudflarestorage.com
SHIPWICK_BACKUP_S3_BUCKET=shipwick-backups
SHIPWICK_BACKUP_S3_ACCESS_KEY_ID=…
SHIPWICK_BACKUP_S3_SECRET_ACCESS_KEY=…
```

then `cd /opt/shipwick && docker compose up -d`. Every backup then goes to the
directory *and* to the bucket, under `<prefix>/<application>/<id>/`, and one
that did not reach both has failed: nothing is kept of it. `keep` applies in
both places, and only successful backups count towards it: a week of failures
never pushes out the one backup that worked.

**Large archives.** An archive of more than 64 MiB goes to the bucket as a
multipart upload: in parts of that size, read from the file on the server one
after the other, so that its size costs no memory, and a part that fails is
sent again, up to three times in all. The limit is the service's own for one
object, 5 TiB on S3; the server's disk has to hold the archive first. An
upload that fails or is interrupted is aborted, so that no parts are left in
the bucket to be paid for. For the upload an agent did not live to abort —
the server lost power in the middle of an archive — the agent leaves a note
next to the file for as long as it is being sent, and the next agent aborts
what the notes name before its own first upload. If the disk went with the
agent, it asks the bucket for the unfinished uploads under its prefix and
aborts those named like a backup's files. Not every service answers that
question: MinIO lists unfinished uploads only under an exact key, and removes
stale ones by itself. A lifecycle rule on the bucket that aborts incomplete
multipart uploads after a few days costs nothing and is the last line.

With `SHIPWICK_BACKUP_PASSPHRASE` set, everything is encrypted before it is
written anywhere — AES-256-GCM with a key derived from the passphrase; the
format is in [architecture.md](architecture.md#backups) — and the files are
named `<volume>.tar.enc`. The agent decrypts when it restores, verifies or
serves a download; `shipwick backups decrypt` does it on your machine for a
file you fetched from the bucket yourself. Backups written before the
passphrase was set stay readable; if the passphrase changes, the ones written
with the old one are not.

**A bucket belongs to one server.** The agent marks the bucket, under its
prefix, the first time it writes there, and refuses a bucket marked by another
installation: a server set up afresh counts its backups from 1 again and
would write over the ones it is about to be restored from. Two servers share
a bucket by giving each a `SHIPWICK_BACKUP_S3_PREFIX`.

**While a backup runs** the application is held, as during a deployment: a
`deploy`, `stop` or `restore` asked for meanwhile waits up to 30 seconds for a
scheduled backup to finish, and is refused at once with "another operation is
in progress" during one taken by hand; the supervisor does not restart
replicas of that application until the archive is written. A schedule that fires while the
application is being deployed is not lost: the backup is taken when the
deployment is over. A stopped application is not backed up on schedule;
`backups run` still works on it. Deleting an application keeps its backups,
like its volumes: they are listed again when an application of that name is
deployed.

**Knowing that it restores.** A backup nobody has restored is a hope.
`shipwick backups verify` restores one into scratch volumes, starts a single
container of the application's current image on them, and holds it to the
application's health check exactly as a deployment would — `start_period`
included; without a health check, to staying up for the stabilization window.

```text
$ shipwick backups verify postgres
✓ Backup #5 of postgres restores: a container of the current version came up on its data
```

That container is not a replica: it has no route, no name another application
could find it under, no published ports, and the supervisor ignores it. It and
the scratch volumes are removed whatever happened, and the application keeps
running untouched. On failure you get the reason and the container's last
output. It does run with the application's environment, so an application
that writes somewhere other than its volumes when it starts — migrations
against another database, a queue — does that here too.

**The agent's own state.** `shipwick.db` and `encryption.key` are what the
agent knows: every application's configuration and history, the tokens, and
the secrets, which are unreadable without the key. The agent backs both up
once a day — a consistent copy of the database, not a copy of a file in use —
and keeps seven, under `_agent/` where application backups go. It only ever
writes them encrypted: **without `SHIPWICK_BACKUP_PASSPHRASE` the key is
written nowhere**, and `shipwick doctor` says so:

```text
! The encryption key exists only on this server. Set SHIPWICK_BACKUP_PASSPHRASE (and an S3 bucket) in /opt/shipwick/.env to back it up; losing it loses every secret
✓ Agent state backed up 3h ago to s3
```

`shipwick server backup` takes one now.

**Restoring the agent's state**, on a new server or over a damaged one. You
need the passphrase and the two files of the newest backup: the highest number
under `<prefix>/_agent/` in the bucket, or under
`/var/lib/shipwick/backups/_agent/` if the old disk is what you have.

```bash
# On your machine: decrypt the two files.
export SHIPWICK_BACKUP_PASSPHRASE='…'
shipwick backups decrypt shipwick.db.enc
shipwick backups decrypt encryption.key.enc
scp shipwick.db encryption.key user@server:/tmp/state/

# On the server, installed as usual and with the same lines in .env:
cd /opt/shipwick
docker compose stop agent
docker run --rm -v shipwick_agent-data:/data -v /tmp/state:/restore:ro busybox sh -c '
  rm -f /data/shipwick.db-wal /data/shipwick.db-shm &&
  cp /restore/shipwick.db /restore/encryption.key /data/ &&
  chmod 600 /data/shipwick.db /data/encryption.key'
docker compose start agent
rm -r /tmp/state
```

If `SHIPWICK_ENCRYPTION_KEY` is set in `.env`, put the key file's content
there instead of copying the file. The agent starts as the installation it
was: it knows the applications, pulls their images and starts their
containers again — on empty volumes. Bring the data back per application:

```bash
shipwick stop postgres
shipwick backups postgres               # the backups the restored database knows
shipwick backups restore postgres 12    # read from the bucket
shipwick start postgres
```

What the restored state does not know is what happened after it was taken.
The backups taken since are still in the bucket, at
`<prefix>/<application>/<id>/<volume>.tar.enc`, and the database has no
record of them. Have the agent record them, before or after the restore
above:

```text
$ shipwick backups adopt
BACKUP OF           ID   WHEN     SIZE     WHERE
postgres            13   5h ago   39 MB    s3 (encrypted)
the agent's state   14   4h ago   212 KB   s3 (encrypted)

✓ Adopted 2 backups
```

An adopted backup is listed with the trigger `adopted` and with what its
files say: the volumes, their sizes, when they were written, encrypted or
not. From then on it is a backup like any other — `verify`, `restore`,
`download`, `rm`, and `keep` counts it. What the files cannot say is whether
the backup was finished. For the agent's state and for exports, whose files
are known, an unfinished one is left alone and reported; an application's is
adopted with the volumes that are there, so run `shipwick backups verify` on
one before you rely on it. The command changes nothing in the bucket or the
directory, adopts nothing twice, and refuses a bucket that another
installation writes to; `shipwick backups adopt <app>` looks at one
application only. A backup of an application the restored state does not know
is recorded too, and listed once an application of that name is deployed.

Static applications are
deployed again from their folders, and API tokens other than the one in `.env`
come back with the database. Until the state is restored, the new server
refuses to write into the old one's bucket and `shipwick doctor` says why;
that refusal is what keeps the backups you are about to need.

### Moving to a new server

Restoring the agent's state makes a new server *be* the old one: same
database, same key, same history. Moving is the other thing — a new
installation that takes over what the old one runs — and it is two commands.

```bash
# Against the old server:
shipwick export -o move.swexport

# Against the new one, installed as usual (shipwick login --context new …):
shipwick --context new import move.swexport
```

**What an export holds.** Every application's active configuration with its
`env` values and basic-auth passwords; the stored secrets, registry
credentials and certificates with their keys; the images that exist nowhere
but on the server, which are the ones `shipwick deploy` built; the folders of
static applications; and a tar archive of every volume. Deployment history,
metrics, events, archived logs, API tokens, the audit trail, access rules,
sessions and backups stay behind: they describe the old server. `--app <name>` (repeatable) limits it to some applications; the
secrets, credentials and certificates come along either way.

**It is encrypted, always.** The file holds every secret the server has, in
clear, inside the encryption backups use. The passphrase is asked for twice
without echo, or read from `SHIPWICK_EXPORT_PASSPHRASE`, and must be at least
12 characters; the agent encrypts as it writes, so nothing leaves it
unencrypted and nothing is kept on the server. The secrets in the database
are sealed with the old server's key; they are opened for the export and
sealed again on import with the new server's own key. The old key does not
travel. Exporting and importing take a token with the `admin` role.

**What happens to a running application.** Each one is held while its volumes
are read, the way a backup taken by hand holds it: a `deploy` asked for
meanwhile is refused with "another operation is in progress", and an
application that is being deployed fails the export, which names it. If its
deploy.yaml has `backups.before` or `backups.stop`, the export does the same
first. Without either, a database is copied while it writes, and
what arrives is what a power cut would have left. The CLI reads the file back
before it calls it an export; one that was cut off is removed.

**What `import` does**, in the order of the file:

1. Stores the secrets, registry credentials and certificates. A certificate
   that has expired since is refused and named.
2. For each application, one after the other: loads its image if the file
   carries one; fills its volumes from the archives, through a container that
   is created for the purpose and never started; then deploys it like any
   deployment — pulled, health-checked, routed — and waits for it. The
   application's first process finds its data. Its deployment has the kind
   `import`.
3. Applications that were stopped on the old server are deployed stopped.

The order is the export's: applications without a `domain` first — what the
others reach by name, a database or a queue — then those with one, each group
oldest first. An export knows no `after`; that belongs to a `shipwick.yaml`.
If the order is wrong for an application, it fails its health check, the
import says so and goes on, and `shipwick redeploy` brings it up once what it
needs is there.

**Nothing is overwritten unless you say so.** An application that exists on
the new server is skipped and named; so is a secret, a credential or a
certificate of the same name; and a volume left behind by a deleted
application of the same name fails that application's import with the
command that removes it. `--overwrite` replaces all of these — an
application together with its volumes — after asking (`--yes` to skip). An
application that fails does not stop the rest; `shipwick import --status`
shows the import that is running or ran last, and the command exits non-zero
when anything failed.

An application's configuration is checked on the new server by every rule
a `deploy.yaml` is checked by, before anything of the application is
touched. One that does not pass — an export from a newer Shipwick, a
damaged file — fails with the fields named, as `shipwick validate` would
name them.

An export written by 0.9 or later names the keys of `deploy.yaml` its
applications use, and an agent that does not know one of them refuses the
import before anything is taken in, naming the key and the version that
wrote the export: it would otherwise read the application without that key
and deploy it without what the key asked for. Agents older than 0.9 have no
such check and cannot be given one: an agent older than 0.8 that imports a
newer export drops the `security` block of every application without a
word, and an agent of 0.8 drops whatever a later version adds. Importing
into an older agent, compare `shipwick status` with the `deploy.yaml` you
expect.

An import ends with its upload. If the agent is restarted under one, the
import has failed and says so in `shipwick import --status`, which the
restarted agent still answers; what it had finished is in place, the
deployment it was at is resumed like any deployment — an application that
was being deployed stopped stays stopped — and running the import again
with `--overwrite` does the rest.

Images from a registry are pulled on the new server with the credentials the
export brought. `pre_deploy` runs as in any deployment, except for an
application that is deployed stopped. Hostnames wait for DNS as always: the
applications run, and each hostname is served once its record points at the
new server (`shipwick status <app>` names a hostname that is waiting, and
the record it waits for).

If the old server's Docker cannot write an image out, the export says so in
the application's entry instead of failing, and the import skips that
application with what to do: deploy it from its project, stop it, and bring
its volumes over with `shipwick backup` and `shipwick restore`.

An export of the whole server can also be written on the server, to where
its backups go, encrypted with `SHIPWICK_BACKUP_PASSPHRASE`:
`shipwick export --to-backups` now, `SHIPWICK_EXPORT_SCHEDULE` regularly, and
`shipwick export --list` shows them. In the bucket it is
`<prefix>/_export/<id>/export.tar.enc`; fetched and passed to
`shipwick import` with that passphrase, it is the same file. Like every
backup, a large one goes to the bucket in parts.

### A second server kept ready

Shipwick does not fail over, and does not pretend to. What it can do is keep
a second server honest: installed, holding a recent copy of everything the
first one runs, deployed and stopped, with one command that starts it. A
person decides when. Expect minutes of downtime — the time to notice, to
decide, and for DNS to follow — and data as old as the last export.

**On the first server**, an export on a schedule, next to its backups:

```bash
# /opt/shipwick/.env
SHIPWICK_BACKUP_PASSPHRASE=…          # and the SHIPWICK_BACKUP_S3_* variables
SHIPWICK_EXPORT_SCHEDULE=0 * * * *    # five fields, UTC
SHIPWICK_EXPORT_KEEP=3
```

**On the second server**, the same bucket variables and passphrase, and a
schedule of its own:

```bash
SHIPWICK_STANDBY_SCHEDULE=15 * * * *
```

At those minutes the standby fetches the newest export from the bucket and
imports it with every application deployed and not started: images pulled or
loaded, volumes filled, containers created, nothing running, nothing routed,
no `pre_deploy`. The next import replaces them the same way. `shipwick standby`
shows what is waiting and when it arrived; `shipwick standby pull` imports
now; `shipwick import <file> --stopped --overwrite` does the same from a file,
for a standby without a bucket. A standby only reads the bucket: its own
backups stay on its disk, so the two servers never write to the same place.
An export the schedule has already imported is not imported again, across
restarts of the agent as well; one whose import failed or was cut off is
taken again at the next scheduled minute.

Nobody has seen these applications run on the standby until the day they
must. Promote it once on purpose, on a quiet day, before you rely on it.

**When the first server is gone:**

```text
$ shipwick --context standby standby promote
This starts 2 applications on https://deploy2.example.com: postgres, my-api.
The server they were exported from must no longer be serving.
Type promote to confirm: promote
✓ postgres is running
✓ my-api is running

Change these DNS records. Until they have changed, visitors still go to the old server:
HOSTNAME          TYPE   VALUE
api.example.com   A      203.0.113.77
```

The applications are started in the order they were imported, each waited
for until it is ready or its startup budget is spent; one that does not come
up is reported and left to the supervisor, and the rest are started
regardless.

The promotion runs on the server, not in the command. `shipwick standby
promote` asks for it and then follows it, printing each application as it
comes up. If the connection drops, the command waits and carries on; if the
agent is restarted in the middle, the agent that starts goes on with the
promotion where it was, and so does the command. If you lose the terminal,
run the command again: while a promotion is under way it follows that one,
without asking, and afterwards `shipwick standby` says when the server was
promoted and names what did not start. An import is refused while a
promotion runs, and a promotion while an import runs.

A `shipwick` older than 0.6 still promotes a 0.6 server, in one request
that is held until the end: it prints the outcome if its connection lasts
that long, and nothing if it does not, though the promotion goes on. A
0.6 `shipwick` promotes an older server the same way and says so when the
connection is lost.

The records are every hostname of the promoted applications with
the server's own addresses, which the agent knows when
`SHIPWICK_AGENT_DOMAIN` or `SHIPWICK_DASHBOARD_DOMAIN` is set. Certificates
are obtained when the records point at the server, unless you supplied them:
those came with the export.

Nothing checks that the first server is really gone. If it is not, two
servers run the same applications against the same outside services, and
whichever the DNS names gets the visitors: stop the applications there first
if you can reach it.

After a promotion this server is the service. An import that leaves
applications stopped never touches one that runs, and keeps the secrets the
server has, so a late export from the old server does no harm; remove
`SHIPWICK_STANDBY_SCHEDULE` all the same, and give the server's backups a
bucket prefix of their own before you point `SHIPWICK_BACKUP_S3_*` at a bucket
again. Going back is the same procedure in the other direction.

### When things break

Shipwick stands on a disk, a Docker daemon, a proxy and a server, and each of
them fails sooner or later. This is what you see when one does, what Shipwick
does by itself, and what is left for you. Every entry was produced — with the
agent's tests, and on a server with a Docker daemon that was frozen, cut off
from its registry, filled up or switched off — and the messages are the ones
that came out. One rule holds throughout: **applications that are running
keep running.** None of these failures stops a container that Shipwick did
not already mean to stop.

#### The disk is full

The disk that holds `/var/lib/shipwick` is, in the standard installation, the
one Docker keeps images, volumes and container logs on; whichever fills it,
both are out of room. The `disk` alert comes first, at 85% and again at 95%
([Alerts](#7-deployment)):

```text
The server's disk is 100% full (0 B of 12 MB free). Deployments, databases and logs fail when it runs out. See what takes the space with: docker system df
```

| What is tried | What you see | What Shipwick does |
|---|---|---|
| `shipwick deploy`, `redeploy`, `rollback` | Refused at once, nothing changed: `Error: The server's disk is full (create deployment: database or disk is full (13)). Nothing was changed. Free space on the server — docker system df shows what takes it, docker image prune -a removes images nothing uses — and try again.` | Nothing: the running version is untouched. The same command works once there is room; the agent does not have to be restarted |
| A deployment that is under way when the disk fills | It fails at its next step — `record replica: database or disk is full (13)` — but `shipwick deploy` goes on waiting: the failure cannot be written down either. It reports the failure within a second of there being room | Removes what the deployment had started, lets the application go, and keeps the deployment's end in memory until the database takes it. If old replicas had already been replaced, the application is short of them until there is room: `web is running 2, but it is DEGRADED right now (2/3 replicas healthy)` |
| A replica crashes | It is restarted as always. `shipwick status` does not show the restart in its events or its count: neither could be recorded | Restarts it. Only the record is lost |
| A replica's container is gone | The application stays short of it; the agent's log says `supervisor: mark replica removed: database or disk is full (13)` every second | Tries again with its usual backoff — at the latest five minutes after there is room — and says `Recreated replica 1` |
| A static folder is uploaded | `507 DISK_FULL`, `write upload: … no space left on device`. The part that was written is removed; the folder deployed before is still there | — |
| A backup is written to `SHIPWICK_BACKUP_DIR` | The backup is `failed`, with `no space left on device` in its error; a scheduled one is posted to the webhook as `backup.failed` | Removes the partial file. Earlier backups are untouched, and the application is started again if `backups.stop` had stopped it |
| An image is pulled, or sent with `build:` | The deployment fails with the daemon's words, which end in `no space left on device`; an image that is sent is refused with `507 DISK_FULL` | — |
| The agent restarts | It starts: reading the database needs no room | Supervises as before |

What is yours: make room. `docker system df` shows what takes it; `docker
image prune -a` removes the images no container uses, which on a server that
is deployed to often is most of it. Then run the command again. Nothing has
to be repaired: a database that could not be written was not half written.
A deployment that ended while the disk was full shows its real outcome in
`shipwick status` as soon as there is room.

Measured on a filesystem of 12 MB filled by another file: every write to the
database failed, changes of a status as much as new records, and all of them
worked again the moment the file was removed. `make test-full-disk` does the
same on 8 MB in a container.

#### Docker does not answer

The daemon is not running, or — the case that says nothing by itself — it is
running and stuck: out of memory, waiting for a disk, stopped by a signal.

```text
$ shipwick status web
Error: Docker does not answer on the server. Applications that are running keep running; look at the daemon there with: systemctl status docker. The cause: no answer within 15s
```

| When | What you see | What Shipwick does |
|---|---|---|
| While it lasts | Every command that needs Docker is answered like the one above (`503 RUNTIME_UNAVAILABLE`), after 15 seconds at most. `shipwick server status` too; the agent itself reports healthy, because it is. The agent's log says `Docker does not answer; applications are not supervised until it does`, once. After 30 seconds the `docker` alert goes to the webhook and to `shipwick_alerts{kind="docker"}`: `Docker does not answer. Applications that are running keep running, but nothing is restarted, deployed or routed until it does. On the server: systemctl status docker` | Asks the daemon one question a second, 15 seconds each when it is stuck, and does nothing else: no restarts, no changes of routes, no application held. It never concludes that a container is gone from a daemon that did not answer |
| A deployment that is under way | It fails with the daemon's words, for instance `replica 2: Cannot connect to the Docker daemon at unix:///run/docker-proxy/docker.sock. Is the docker daemon running?`, and where old replicas had been replaced: `…; the rollback to 1.0 then failed too: …` | Leaves every replica that serves where it is. When Docker answers, the supervisor removes what is left of the failed version and completes the old one: `Removed leftover container shipwick_web_2_1`, `Recreated replica 1` |
| When it answers again | `Docker answers again after 38s; applications are supervised again`, in the log and as `alert.cleared` | The next pass sees what happened meanwhile — replicas that exited are restarted, missing ones recreated |
| The agent starts and Docker is not there | The agent's container exits and is started again by Docker's restart policy, until the daemon answers: `docker daemon unreachable: … Is Docker running, and may this user access its socket?` | A deployment that was interrupted is left as it is, and resumed by the start that finds Docker answering |

What is yours: the daemon. `systemctl status docker` and `journalctl -u docker`
on the server say why it stopped or what it waits for; Shipwick goes on by
itself when it answers. Restarting Docker stops every container unless
`live-restore` is set in `/etc/docker/daemon.json`; the supervisor starts the
replicas again as it does after a reboot (below).

Measured with the daemon's process stopped by `SIGSTOP` on a server with one
application: commands were answered after 15 seconds, the alert was raised
30 seconds after the daemon stopped answering, and supervision resumed with
its first answer. A daemon that restarts within 30 seconds raises no alert.

#### An image pull stalls or is cut

The Docker daemon pulls images, not the agent; what the registry or the
network does to a pull is reported in the daemon's words.

| What happens | What you see | What Shipwick does |
|---|---|---|
| The connection is refused or reset | The deployment fails within seconds: `pull python:3.12: failed to do request: Get "https://registry-1.docker.io/v2/…": dial tcp 54.156.94.132:443: connect: connection refused. The Docker daemon could not reach docker.io. …` | Nothing was started; the running version is untouched |
| The connection goes silent: packets are dropped | `shipwick deploy` waits. The daemon gave up by itself after 3 minutes 46 seconds and after 4 minutes 47 seconds in two runs (Docker 29.8), with `…: i/o timeout`. A pull the daemon never gives up on ends with the deployment's own limit: `deployment timed out after 15m` | The same |
| The registry cannot be reached and the image is already on the server | A warning, and the deployment goes on: `Could not pull my-api:1.4.2, using the local copy (…)` | Uses the image it has |
| The agent restarts during the pull | `Resumed after the agent restarted` | Pulls again |

What is yours: deploy again when the registry is reachable. If the server has
no route to it at all, the error says what to set up; see [A server with no
way out](#a-server-with-no-way-out).

#### The agent is killed

By the kernel when memory runs out, by an upgrade of Shipwick, by a reboot.
Docker starts the agent's container again, and the agent goes on with what it
finds: see *Deployments survive an agent restart* above. `shipwick deploy`
waits through it.

| Killed in the middle of | What you see | What Shipwick does |
|---|---|---|
| A rolling deployment | `Resumed after the agent restarted`, then the remaining steps | Replicas that were serving keep serving; containers it had created are adopted; the rest is done |
| A `recreate` deployment | The same. If the old version had been stopped and the new one not yet started, the application is down until the agent is back | Goes on with the new version; the old one is not started a second time next to it |
| A `pre_deploy` command | `the pre-deploy command was interrupted when the agent restarted, and is not run a second time: check what it left behind, then deploy again`, and `my-api is still running 1.4.1; the failed deployment did not affect it.` | Stops and removes the command's container. Nothing of the running version was touched |
| A rollback after a failed deployment | `Rolled back: web is running 1.0 again` | Finishes the rollback: missing replicas of the old version are created, all of them checked, the failed version removed |
| A rollback you asked for (`shipwick rollback`) | `Resumed after the agent restarted` | It is a deployment like any other, and resumes like one |
| A deployment the agent cannot make sense of | `agent restarted during deployment, and it could not be resumed: …` | Marks it failed, removes its containers, and completes the version that is active |

What is yours: after an interrupted `pre_deploy`, look at what the command
left behind — a migration that ran half-way — before you deploy again.
Everything else needs nothing from you.

Produced by killing the agent's container with `SIGKILL` during each of the
first three, and starting it again a few seconds later.

#### The proxy cannot be reached

Caddy is stopped, or its admin socket does not answer.

```text
$ shipwick server status
…
Proxy           unreachable  cannot reach Caddy's admin endpoint: dial unix /run/caddy/admin.sock: connect: connection refused
```

| What is tried | What you see | What Shipwick does |
|---|---|---|
| A deployment | It fails when routes must change: `could not route site.example.com to the new version: cannot reach Caddy's admin endpoint: dial unix /run/caddy/admin.sock: connect: connection refused`. An application without a domain is not deployed either: one configuration holds every application's routes | Removes the new replicas; the old version keeps serving as far as the proxy does |
| Running applications | A proxy that runs and cannot be configured goes on serving what it was last told, and finds restarted replicas by itself: it looks them up by name. A proxy that is stopped serves nothing | Supervises as before, and tries the proxy again every second. Its log says `reverse proxy is out of sync; retrying every tick` once, and `reverse proxy is in sync again` |

What is yours: Caddy. `docker compose ps` and `docker compose logs caddy` in
`/opt/shipwick`; Docker restarts its container when it exits. No alert is
raised for this: a proxy that is down is noticed from outside sooner than
from the agent. Deploy again when `shipwick server status` says `Proxy  ok`.

#### The server reboots

Docker starts the agent and the proxy again; the agent starts the
applications. Docker itself restarts none of them: their restarts are the
supervisor's, so that one mechanism knows about backoff and crash loops.

```text
WHEN       EVENT
just now   Replica 1 restarted (attempt 1)
just now   Replica 1 exited with code 255; restarting in 1s
```

| What happened | What you see | What Shipwick does |
|---|---|---|
| The server lost power, or Docker was killed | Every replica `exited with code 255` and is restarted. On a server with three applications and five replicas, all of them ran again four seconds after the agent had started | Starts the same containers again — not new ones — one second after it first sees them, application by application |
| The server was shut down properly | Docker stopped every container with `SIGTERM`, and each ended with the code its process chose. `restart.policy: always` (the default) starts them all | The same |
| …with `restart.policy: on-failure` and a process that exits with 0 on `SIGTERM` | The application is `DOWN`: `Replica 1 exited with code 0; restart policy "on-failure" leaves it stopped`. `application.down` goes to the webhook | Leaves it stopped: an exit with 0 is what the policy calls finished, and the agent cannot tell who sent the signal |
| …with `restart.policy: never` | The same, whatever the exit code | The same |
| A deployment was under way | `Resumed after the agent restarted` | Starts the containers the deployment had and goes on with it |

What is yours: `shipwick start <app>` for an application whose policy left it
stopped, or `restart.policy: always` for one that should come back by itself.
`shipwick ps` after a reboot shows which are not `HEALTHY`. The webhook gets
`application.down` for every application the agent finds stopped when it
starts, also for those it starts again a second later.

## 8. Rollback

**Automatic:** a deployment that fails after it has already replaced some
replicas is rolled back on its own — see [Deployment](#7-deployment).

**On request:**

```bash
shipwick rollback            # to the version that ran before this one
shipwick rollback --to 3     # to deployment #3, as numbered by `shipwick status`
```

```text
Rolling back my-api to 1.4.1  (deployment #3)...

✓ Replica 1/2 is serving 1.4.1; its 1.4.2 predecessor is retired
✓ Replica 2/2 is serving 1.4.1; its 1.4.2 predecessor is retired
✓ Deployment successful
```

A rollback is not a special mechanism — it is a deployment whose configuration
comes from the history instead of from a file, going through **the same
engine**: rolled out replica by replica, health-checked, zero-downtime, and, if
the old version no longer comes up today, undone like any other failed
deployment. What that buys you:

- **The whole configuration returns**, not just the image: env values,
  replicas, limits, domain, health check — as they were stored with that
  deployment. (Secrets included; they never leave the server to do so.)
- **History is appended to, never rewritten.** A rollback is a new entry,
  marked `rollback`, pointing at the deployment it re-used.
- Only deployments that once served successfully are targets. A `FAILED`
  attempt is not a version to return to.
- **What it does not undo is the application's own data.** A rollback brings the
  previous version's containers back; what the version that ran wrote — a
  database schema it migrated, files in a volume — stays as it is. Write
  migrations the previous version tolerates (add a column before you read
  it, drop one only a version later), or restore the backup taken before the
  deployment ([Backups the server takes](#backups-the-server-takes),
  `backups.before` for a consistent dump).

`shipwick redeploy [--image …]` is the same idea applied to the *running*
configuration: deploy it again, optionally with another image, without needing
the `deploy.yaml` at hand.

## 9. Health checks

```yaml
port: 8080
health:
  path: /health    # must answer 2xx; redirects do not count
  interval: 10s
  timeout: 3s
  retries: 3
```

**During a deployment**, every new replica must answer `GET path` with a 2xx
before the deployment may go live. It has `start_period + interval × retries`
to do so (30s by default) and is probed every second meanwhile, so a fast
application is confirmed in about a second, while a slow starter gets its
time — set `start_period: 1m` for a JVM or an app that migrates its database
on boot, rather than raising `retries`, which would also make a running
replica's failures take longer to notice. A replica the supervisor restarts
gets the same time to come up again. A replica that never answers fails the
deployment, and tells you why:

```text
✗ Deployment failed

  replica 1 did not become healthy within 30s: GET /health on port 8080: connection refused
```

Without a `health` block, a deployment only verifies that replicas start and
stay up for a few seconds.

### Checks that are not HTTP

A database does not answer `GET /health`. A check is one of three kinds;
`interval`, `timeout` and `retries` mean the same for each:

```yaml
health:
  path: /health          # HTTP GET, 2xx is healthy
health:
  tcp: 5432              # a TCP connection to this container port is accepted
health:
  command: ["pg_isready", "-U", "postgres"]   # exit 0 inside the replica
```

`path` is for anything that speaks HTTP. `tcp` needs no `port` and nothing from
the image: it says the process is listening, which for a queue or a cache is
usually all there is to know. `command` asks the application itself — a
database can be listening and still refuse connections while it recovers —
and needs the tool to exist in the image; `pg_isready`, `mysqladmin ping`,
`redis-cli ping` ship with theirs. The command is a list, run as given, without
a shell; on failure Shipwick reports the exit code and the last line it
printed:

```text
  replica 1 did not become healthy within 30s: command exited 2: pg_isready: no response
```

**Afterwards**, the supervisor keeps watching every replica:

| What happens | What Shipwick does |
|---|---|
| A replica exits | Restarts it, as `restart.policy` allows: `always` (default), `on-failure` (non-zero exit or out of memory only), `never` |
| A replica runs but fails `retries` checks in a row | Marks it `unhealthy` and restarts it — the classic cure for a deadlocked process — under every policy except `never`. A single failed check changes nothing |
| A replica keeps dying | Backs off: **1s, 2s, 5s, 10s, 30s**. After five restarts that did not hold, the application is `CRASH_LOOP` and is retried **every 5 minutes** — never in a hot loop, but if the cause goes away (the database comes back), it recovers on its own |
| A replica runs for a minute since its last restart, and is not failing its health check | Its restart history is forgiven; the next crash starts again at 1s |
| A replica's container is gone — `docker rm`, `docker system prune`, anything that is not Shipwick | Recreates it from the deployment's stored configuration, within about a second: desired 3, present 2 → create 1 |

`shipwick status` shows each replica's health and restart count, a line for
every hostname whose certificate is not in order ([Caddy](#11-caddy)), and a
feed of
what the supervisor did and why:

```text
my-api  ● CRASH_LOOP

REPLICA   CONTAINER            STATE     HEALTH      RESTARTS         STARTED
1         shipwick_my-api_3_1   running   healthy     0                2h ago
2         shipwick_my-api_3_2   running   unhealthy   5 (crash loop)   34s ago

WHEN      EVENT
28s ago   Replica 2 did not become healthy within 30s of starting: HTTP 503
34s ago   Replica 2 is crash-looping: 5 restarts without staying up. Retrying every 5m
```

Deploying is always the way out of a crash loop: a deployment replaces the
containers, and new containers start with a clean slate.

Applications keep running while the agent is down or being upgraded — but
nothing restarts them during that time. After a server reboot, the agent brings
every application back up according to its restart policy, and goes on with a
deployment that the reboot interrupted. "According to its policy" has a
consequence worth knowing before the first reboot: an application with
`on-failure` whose process exits with 0 when it is asked to stop, and every
application with `never`, stays stopped — see
[When things break](#when-things-break).

> **The agent must be able to reach container addresses** to probe them. In a
> container (the recommended setup) it joins the application network by itself,
> and does not listen there.
> As a host process this works on Linux, but not with Docker Desktop on
> macOS/Windows, where the agent warns at startup.

An application that stays short of healthy replicas for five minutes raises
the `unhealthy` alert, and raises it again, as critical, after an hour: see
[Alerts](#7-deployment).

## 10. Resource limits

```yaml
resources:
  cpu: 2
  memory: 1gb
```

Applied per replica as Docker limits. Memory is a hard cap: swap does not
extend it, and a container exceeding it is OOM-killed (reported as such, and
restarted per `restart.policy`). Without a `resources` block a replica may use
whatever the server has.

That is how one application takes a small server down: it leaks, the server's
memory fills, and the kernel kills a process — not necessarily the one that
leaked. `shipwick doctor` names the running applications that have no memory
limit, and says when the server has no swap, which is what turns a full
memory into a killed process at once; `shipwick server status` and the
dashboard show the swap next to the memory. Shipwick reports both and changes
neither: a limit is a line in `deploy.yaml`, swap is the server's.

```text
! 3 applications run without a memory limit: postgres, redis, web. One that leaks takes the server's memory from all the others; set resources.memory in deploy.yaml
! The server has no swap: once its 4 GB of memory is used, the kernel kills a process at once. Add a swap file on the server
```

Limits are Docker's to enforce, and a daemon without the cgroup controllers
— rootless Docker that was delegated none — accepts them and applies
nothing. Shipwick says so on the deployment, in `shipwick status`, `shipwick
server status` and `shipwick doctor`: see [Rootless Docker](#rootless-docker).

Usage is one command away, and live in the dashboard:

```text
$ shipwick status
my-api  ● HEALTHY

Replicas   2/2 healthy
CPU        42% / 400%
Memory     412 MB / 2 GB
```

CPU is in percent of one core, as in `docker stats`: two replicas limited to
`cpu: 2` each may use up to 400%. Memory is the working set — what the limit is
enforced against — not including page cache the kernel would give back. The
numbers come straight from Docker's stats API and agree with `docker stats`.

**History.** Every 30 seconds the agent records the CPU and memory of every
running replica and keeps a week of it, in its own database. The dashboard
charts the last hour, day or week per replica, next to the limits;
`GET /applications/:name/metrics/history?since=1h|24h|7d` serves the same
series ([docs/api.md](api.md#metrics-history)).

**Before the limit is hit.** A replica that stays at or above 90% of its memory
limit for three samples raises the `memory` alert, on the webhook and in
`shipwick server status`, and clears it below 80%
([Alerts](#7-deployment)). The same samples watch the server's disk.

**Prometheus.** The agent serves what it knows at `GET /metrics`, in the
Prometheus text format: each application's status and replica counts, each
replica's CPU, memory, memory limit and restarts, deployments by outcome and
the duration of the last one, the disk, and the active alerts. It is
authenticated like the rest of the API; a token of the `read` role is enough:

```bash
shipwick token create prometheus --role read
```

```yaml
scrape_configs:
  - job_name: shipwick
    scheme: https
    static_configs:
      - targets: ["agent.example.com"]   # SHIPWICK_AGENT_DOMAIN
    authorization:
      credentials: swk_…                 # or credentials_file
```

```text
shipwick_application_status{application="my-api",status="healthy"} 1
shipwick_application_replicas{application="my-api",state="desired"} 2
shipwick_application_replicas{application="my-api",state="healthy"} 2
shipwick_application_replicas{application="my-api",state="running"} 2
shipwick_replica_cpu_ratio{application="my-api",replica="1"} 0.21
shipwick_replica_memory_bytes{application="my-api",replica="1"} 2.16006656e+08
shipwick_replica_memory_limit_bytes{application="my-api",replica="1"} 1.073741824e+09
shipwick_replica_restarts_total{application="my-api",replica="1"} 0
shipwick_deployments_total{application="my-api",status="succeeded"} 12
shipwick_deployment_last_duration_seconds{application="my-api"} 14.2
shipwick_disk_bytes{state="used"} 3.758096384e+10
shipwick_alerts{kind="disk",severity="warning"} 1
```

A scrape costs the server next to nothing: it reads the agent's database and
what the supervisor and the sampler last saw, and never asks Docker. CPU and
memory are therefore those of the last 30-second sample, and
`shipwick_replica_cpu_ratio` is in cores — 1 is one core kept busy. The full
list is in [docs/api.md](api.md#prometheus-metrics).

### What one server carries

Measured, with [`scripts/measure-limits.sh`](../scripts/README.md#measure-limitssh),
which anyone can run again. Read the numbers as those of the machine they
come from: the "server" is a container with a Docker daemon of its own
(Docker 29.8.2), given two logical processors of an Intel Core i5-14600KF and
4 GB of memory without swap — or four and 8 GB — on a Windows 11 machine with
Docker Desktop (WSL2, kernel 6.18, 20 logical processors, 15.5 GiB). It is not
a rented machine. A VPS has slower processors, shares them, and has a slower
disk; nothing here crossed a network. The application is `traefik/whoami`, a
few megabytes that answer at once: these are the costs of Shipwick and Docker,
not of your application.

**Applications and replicas.** Applications of two replicas each, each with a
hostname and a health check, on 2 CPUs and 4 GB. Memory is the whole
server's, as `docker stats` counts it; idle CPU is what the server used over
30 seconds with no request and no deployment, in percent of one processor
(200% is everything it has); the times are medians of five runs, of three for
the killed replica, and one run for the deployment.

| Applications (containers) | Answering | Memory | Idle CPU | `shipwick ps` | Docker lists its containers | Rolling deployment of one | A killed replica is back in |
|---|---|---|---|---|---|---|---|
| 10 (23) | all | 352 MB | 17% | 33 ms | 24 ms | 5.5 s | 2.9 s |
| 25 (53) | all | 568 MB | 40% | 62 ms | 60 ms | 5.6 s | 3.9 s |
| 50 (103) | all | 914 MB | 76% | 104 ms | 140 ms | 6.5 s | 3.7 s |
| 100 (203) | all | 1,613 MB | 148% | 248 ms | 251 ms | 7.5 s | 4.1 s |
| 150 (303) | all | 2,321 MB | 149% | 410 ms | 379 ms | 9.2 s | 4.5 s |
| 200 (403) | 135 of 200 | 3,038 MB | 149% | 554 ms | 470 ms | 10.5 s | 9.3 s |

A second run, on a server that had done the other measurements first, had
the same deployments within 0.3 s and its killed replicas back in 2.6 to
5.8 s, and went on to 250 applications: 3,743 MB, a deployment in 12.5 s, a
killed replica back in 7.5 s, and 11 of 1,250 requests answered. What the
table says:

- **Memory is Docker's, and it is linear**: 14 MB for an application of two
  replicas that use 2 MB each, on top of 200 to 300 MB for an empty server. The
  agent took 12 to 31 MB, the proxy 16 to 31 MB, the dashboard 19 to 25 MB.
- **Supervision costs CPU all the time, in proportion to the applications**:
  in 0.8 about 1.5% of one processor per application, spent by Docker
  answering the agent, which asked every second what runs — three times, and
  once more for every application. At 50 applications that was a good third
  of a two-processor server; near 100 one pass took the whole second and the
  cost stopped growing, because the passes became rarer instead — which is
  why a killed replica stayed away longer and a deployment took longer from
  there on. Since 0.9 the agent asks once per pass. Measured again on the
  same machine (Docker 29.9.0 in the server), before and after that change,
  the server's idle CPU, one rolling deployment and a killed replica's
  return, with everything else as in the table above:

  | Applications | Idle CPU, 0.8 | Idle CPU, 0.9 | Deployment, 0.8 | Deployment, 0.9 | Replica back, 0.8 | Replica back, 0.9 |
  |---|---|---|---|---|---|---|
  | 10 | 11% | 4% | 5.0 s | 5.1 s | 0.3 s | 4.0 s |
  | 25 | 24% | 8% | 5.5 s | 5.5 s | 2.7 s | 3.9 s |
  | 50 | 57% | 14% | 6.2 s | 5.6 s | 3.7 s | 3.8 s |
  | 100 | 103% | 29% | 7.0 s | 6.5 s | 3.0 s | 3.2 s |

  Up to 100 applications a pass fit in its second before as well, so the
  killed replica came back in the same three to four seconds either way
  (the 0.3 s at 10 applications is the measurement seeing the killed
  container as still running for a moment, not a recovery); what the change
  buys at these sizes is the processor, and `shipwick ps` with 100
  applications took 149 ms before and 109 ms after, because Docker answers a
  less busy agent sooner. Beyond 100 applications it was not measured again.
- **The first thing to give out was the kernel, not Shipwick or the memory.**
  Between 300 and 400 containers Linux's table of neighbours (the ARP cache)
  was full — the kernel log says `neighbour: arp_cache: neighbor table
  overflow!` — and addresses on Docker's networks stopped being reachable:
  hostnames left the proxy and 65 of 200 applications did not answer; in
  another run deployments failed there, their health checks with `no route
  to host`. The limit is
  `net.ipv4.neigh.default.gc_thresh3`, 1024 in a stock kernel; a server meant
  to carry hundreds of containers needs it raised ([Preparing a
  server](#preparing-a-server), item 7), and `shipwick doctor` says so from
  a quarter of the table on. Memory would have been next: nine tenths of the 4 GB were
  in use at 250 applications.
- **The agent's own share, Docker aside**, is small and was made smaller
  in 0.10. Measured on the machine above with `go test -bench` in
  `agent/internal/deploy`, where Docker and the proxy are in-memory stand-ins
  that answer at once, so that what is left is the agent's: applications of
  two replicas, each with a hostname and a health check; medians of three
  runs. One supervision pass took 5.5 ms of processor time with 50
  applications, 10.9 ms with 100 and 22.4 ms with 200, and takes 2.6, 5.0
  and 10.1 ms: it read each application's deployment and its replicas from
  the database one application at a time, seven statements for each, and
  reads them in one go now. `GET /applications` with 100 applications cost
  the agent 2.4 ms and costs 1.2; `GET /server` 2.2 ms and 1.0; the sampler's
  round every 30 seconds 6.3 ms and 4.7. What an agent does with its
  database before it answers — recovering what was left, telling the proxy
  the routes — is 1.5 ms with 50 applications and 2.8 ms with 100: an
  agent's start is Docker's and the migrations' time, not this. One line of
  the proxy's access log costs the agent 2.2 µs to read and count; the
  proxy's own lookup of an application's replicas, in `caddy/`, 0.26 µs and
  six small allocations per request. In the server, measured again with
  `measure-limits.sh apps` at 50 and 100 applications before and after, the
  agent's own processor went from 2% and 3% of one to 1% and 2% — the
  script's resolution is the percent — and the server's idle from 13% and
  28% to 14% and 25%; `shipwick ps`, `GET /applications` and `GET /server`
  took the same 55 to 126 ms, nine tenths of which is Docker listing the
  containers (`list` in the script's table).
- `shipwick status <app>` took 2.0 s at every size: it waits for Docker's two
  readings of the CPU. `GET /applications` and `GET /server` took what
  `shipwick ps` took; `GET /metrics` 4 to 10 ms.
- The agent asks, for every hostname and every 30 seconds, whether it still
  points at the server, eight hostnames at a time. With a resolver that
  answers in a millisecond that costs nothing. Until 0.8 it asked one
  hostname after the other, and in a run where each answer took 180 ms — the
  test's `*.localhost` names, which two of the three public resolvers do not
  know — 200 such hostnames made a rolling deployment take 57 s and kept a
  killed replica away for a minute. Eight at a time, the same 200 answers
  would take 4.5 s instead of 36: hostnames that resolve slowly, many of
  them, still cost, eight times less.

On 4 CPUs and 8 GB this part was not measured: the run shared the machine,
and with it the kernel's table, with a second test server, and failed at 100
applications for that reason.

**Requests through the proxy.** [oha](https://github.com/hatoo/oha) 1.16 in a
container next to the server, on processors the server does not have, sending
`GET /` over HTTPS (HTTP/1.1, the proxy's own certificate authority) to one
application for 20 seconds, as fast as the connections allow. "New" opens a
connection, with its TLS handshake, for every request. Each cell: requests a
second, median and 99th percentile of the latency.

| Server | Replicas | Connections | Kept | New |
|---|---|---|---|---|
| 2 CPUs | 1 | 16 | 7,300 · 1.8 ms · 7 ms | 2,600 · 4.5 ms · 10 ms |
| | 1 | 64 | 7,100 · 7.9 ms · 27 ms | 3,400 · 18 ms · 37 ms |
| | 1 | 256 | 2,200 · 59 ms · 259 ms, 0.8% answered 503 | 1,900 · 100 ms · 246 ms, 0.5% answered 503 |
| | 4 | 16 | 5,900 · 2.3 ms · 9 ms | 3,100 · 4.8 ms · 12 ms |
| | 4 | 64 | 5,900 · 9.5 ms · 33 ms | 3,100 · 20 ms · 43 ms |
| | 4 | 256 | 5,600 · 44 ms · 109 ms | 3,100 · 81 ms · 160 ms |
| 4 CPUs | 1 | 16 | 12,400 · 1.0 ms · 5 ms | 4,600 · 2.4 ms · 8 ms |
| | 1 | 64 | 12,700 · 4.1 ms · 17 ms | 5,400 · 10 ms · 43 ms |
| | 1 | 256 | 1,900 · 32 ms · 5.0 s, 1.7% answered 503 | 3,400 · 51 ms · 175 ms, 0.3% answered 503 |
| | 4 | 16 | 10,500 · 1.1 ms · 7 ms | 4,600 · 2.9 ms · 11 ms |
| | 4 | 64 | 11,600 · 4.3 ms · 21 ms | 4,800 · 12 ms · 44 ms |
| | 4 | 256 | 10,900 · 20 ms · 81 ms | 5,100 · 45 ms · 134 ms |

The server is saturated at 16 connections already: more connections add
latency, not requests. Twice the processors carried 1.7 times the requests.
Replicas add nothing on one server when the application is this cheap — they
share the processors with the proxy — and one thing they do change: a single
replica behind 256 connections was the only arrangement in which requests
failed. Why that replica stopped being served was not established. Over
plain HTTP nothing was measured: the proxy answers it with a redirect to
HTTPS and serves no application there. The 4 CPU numbers were taken while a
second test server was deploying applications on other processors of the
same machine.

During a rolling deployment of the four replicas, at a fixed rate for 40
seconds: 20,001 of 20,001 requests answered 200 at 500 a second on kept
connections, and 8,001 of 8,001 at 200 a second on new ones, on both sizes;
the deployments took 9.5 to 10.5 s.

**The database in a year.** Rows and the bytes of their pages, indexes
included, as SQLite's `dbstat` counts them in the database of the server
above after an hour with 250 applications and 297 deployments:

| | Bytes a row | Rows | Kept |
|---|---|---|---|
| A CPU and memory sample | 101 | one per replica every 30 s | 7 days |
| A minute of an application's traffic | 221 (from 74 rows) | one per application and minute with requests | 7 days |
| A deployment of two replicas: its record, its replicas, its 13 events | 2,460 in all | | as long as the application |
| An audit entry | 244 | one per request that changes something | a year, at most 100,000 |
| An ended container in the log archive's index | 605 | one per replaced or crashed replica | 14 days; the lines are files, at most 1 GB |
| An application's other events | 125 | | the newest 500 per application |

Runs of jobs (the last 50 per job) and of backups (`keep`, 7 by default) are
bounded too; their rows were not measured, too few existed. For 10
applications with 20 replicas between them, 5 deployments a day, requests in
every minute:

```text
samples      20 replicas × 20,160 in a week × 101 bytes   = 41 MB, and no more after the first week
traffic      10 applications × 10,080 minutes × 221 bytes = 22 MB, and no more after the first week
deployments  5 a day × 365 × 2,460 bytes                  = 4.5 MB a year, for ever
audit        5 a day × 365 × 244 bytes                    = 0.4 MB, and no more after the first year
events       10 applications × 500 × 125 bytes            = 0.6 MB at most
```

About 70 MB after a year, of which only the deployments keep growing: 45 MB
in ten years. A deployment's record holds its `deploy.yaml`, 254 bytes in the
test; a longer one, with `env`, adds its length to every deployment. The
measured file was 5.3 MB with 42,000 samples in it, next to a write-ahead log
of 5.2 MB that stays at about that size. The database is not what a server
runs out of.

What the queries cost against a database of that age was measured too, on
the machine above and not in the server, with `go test -bench` in
`agent/internal/store` (`BenchmarkYearOldDatabase`): 20 applications, ten of
them deployed every day for a year, 3,660 deployments with their replicas and
13 events each, 500 supervisor events per application, a week of 30-second
samples of 40 replicas (403,200 rows), a week of traffic minutes (201,600
rows) and 100,000 audit entries. Everything a request or the agent's loops
ask is answered in less than a millisecond — the list of recent deployments
in 0.7 ms, an application's 25 newest in 0.44 ms (it was 1.3: the whole year
of that application was sorted for the page), its 50 newest events in
0.18 ms, a page of the audit trail in 0.25 to 0.34 ms with any filter, the
read every supervision pass makes of all applications in 0.56 ms (5.4 before
1.0: it walked the year's deployments to find the 20 active ones), the
hourly prune of a week's samples in 6 ms with an hour's rows to remove and
0.1 ms with none (it was 123 ms either way, and read the whole week) — with
two exceptions. The metrics history over `7d` reads the 40,320 samples of an
application's two replicas and takes 150 ms; over `24h` 20 ms, over `1h`
0.8 ms. The traffic over `7d` reads 10,080 minutes and takes 61 ms. Both are
asked once every 30 seconds by a dashboard that shows that range, which is
well under one percent of a processor; the samples are aggregated when they
are read so that the step can be chosen per request, and the rows are the
price. Beyond these, a supervisor restart writes its count against a table
of replicas that has no index on the container (0.55 ms over the year's
7,320 rows), and pruning an application's own events after one is recorded
takes 2.4 ms for an application with a year of deployment events; neither
happens more than a few times an hour on the busiest server.

**A backup and a restore.** One volume holding one file of random bytes,
`shipwick backups run`, `verify` and `restore`, to the server's own directory
(no bucket), each size once without and once with
`SHIPWICK_BACKUP_PASSPHRASE`, on both server sizes. The CLI asks every half
second whether the server is done, so no time is finer than that.

| Volume | Backup | Verify | Restore |
|---|---|---|---|
| 100 MB | 0.5 s | 1.0 s | 0.5 s |
| 1 GB | 1.5–2.0 s | 1.5 s | 1.0 s |
| 5 GB | 11.5–15.0 s (330–430 MB/s) | 6.0–10.5 s | 3.5–6.5 s (770–1,430 MB/s) |

Encryption made no difference that this resolution shows, and neither did
the data: an archive is not compressed, and 1 GB of one repeated line took
the same as 1 GB of random bytes in three runs of four (5.5 s in the fourth).
The files had just been written and the disk is a desktop's: on a server the
disk decides, and a first reading of 5 GB from a network volume is slower
than this. A bucket adds the upload, which was not measured.

The agent's own state, with a database of 220 to 230 KB: `shipwick server
backup` 0.5 s, decrypting the file 0.1 s, and — following
[Restoring the agent's state](#backups-the-server-takes) on the same server —
1.0 s from stopping the agent to an agent that answers with the restored
database. With a database of the size a year makes it was not measured.

**When you have outgrown Shipwick.** By these numbers, not at twenty
applications: a small server carries fifty with about a seventh of one
processor spent on watching them, and a few thousand requests a second
through the proxy before the proxy is what limits it. You have outgrown it

- when the containers number in the hundreds. Supervision is one loop that
  goes over every application every second, and its cost grows with each one.
  Beyond 100 applications on two processors it was last measured in 0.8:
  there it no longer kept that pace, and recovery and deployments slowed
  down with every application added. Past 300 containers the kernel's
  defaults give out, whatever the server's size, until you raise them;
- when one server's processors or memory are not enough for the applications
  themselves, and the next size is not for sale. Replicas on one server
  protect against a crash and a bad deployment; they do not add capacity;
- when the server's own failure must not be an outage.
  [A second server kept ready](#a-second-server-kept-ready) shortens it;
  nothing in Shipwick removes it, and scheduling across machines is
  [out of scope](../ROADMAP.md#out-of-scope) for good.

Until then the limits are the server's: its memory first, at 7 MB a container
before the application uses any.

## 11. Caddy

```yaml
port: 8080
domain: api.example.com
```

That is the whole configuration. Point the domain's DNS at the server, deploy,
and [Caddy](https://caddyserver.com) serves it over HTTPS: the certificate is
obtained and renewed automatically, and plain HTTP is redirected. Shipwick does
not reimplement any of that — it only tells Caddy what to route where. The
API's and the dashboard's own hostnames answer with
`Strict-Transport-Security: max-age=31536000`, so a browser that has seen
them once asks over HTTPS from the start; an application sets its own through
`proxy.headers` ([below](#11-caddy)).

```text
Internet ──▶ Caddy :443 ──▶ my-api:8080 ──┬──▶ shipwick_my-api_7_1
                                          └──▶ shipwick_my-api_7_2
```

Caddy is told a *name*, not a list of containers. Every application has one on
the server's `shipwick-services` network — its own name — and a replica answers
to it exactly while it is ready for traffic: it takes the name once it passed
its health check, and loses it the moment it stops. Docker's DNS returns one
address per replica that carries the name, and Caddy asks it again every
second.

Now and then Docker's DNS does not answer. The proxy then goes on with the
replicas of the last answer, for up to two seconds, and asks again in the
background: a request waits a fifth of a second at most, and the requests of
one application never wait for the name of another. Its log says when a name
stopped being answered and when it was answered again. If the silence lasts
longer, requests wait for it to end, up to five seconds each.

**One application's requests never reach another.** Docker gives the address
of a container that stopped to the next container that starts, and for a
moment the proxy still holds that address for the application that had it.
So the agent lets such an address rest before a container of another
application may start. When it stops a replica itself — retired by a
deployment, stopped, restarted — it tells the proxy to forget that replica,
and the address rests for half a second after the proxy has answered. When a
container stops by itself, a crash, nobody could tell the proxy in time, and
the address rests for 2.5 seconds, which is longer than the proxy remembers
it. A deployment of one application never waits for itself, and several
deployed at once (`shipwick.yaml`) wait a little for each other: three
applications of two replicas each, redeployed together, took 7.3 to 7.8
seconds where one alone took about 6; measured again for 0.9, 6.0 to 6.7
seconds against 5.0. The second and a half is the rest itself — each
application's second replica starts just as the others' first old replicas
have stopped, and waits the half second for their addresses — and the three
deployments taking turns at the proxy's routing, which is done for one
application at a time.

- **Only healthy replicas receive traffic.** A replica that fails its health
  check is taken off the name as soon as the agent sees it, and the proxy
  stops sending to it within a second of that; it is put back once it passes
  again. One that crashes disappears from the name at once. Requests are
  spread round-robin.
- **A deployment does not touch the proxy.** A new replica takes the name only
  once it is healthy; the old one it replaces keeps answering until it is
  stopped, and taking it off the name is the same thing as stopping it. Caddy's
  configuration changes when a domain, a path or a port does, and when an
  application goes from having a ready replica to having none, or back — so a
  rollout, the crash of one replica among several and a restart never reload
  it; a reload is the one thing that costs requests: Caddy resets connections that are being established at that
  instant. Measured with a new connection per request, 12 clients and 50 ms of
  added latency, through 18 consecutive rolling redeploys: 15,774 of 15,774
  requests answered, 0 reloads.
- **No healthy replica, or `shipwick stop`:** the domain answers `503` rather
  than timing out, and keeps its certificate. A hostname nothing serves has no
  certificate, so an HTTPS connection to it fails before any answer, and plain
  HTTP is redirected to HTTPS first; a request that does get through with an
  unknown hostname answers `404`.
- **A hostname and path, one application.** A second application claiming a
  hostname in use — as its domain, an alias or a redirect — is refused as a
  config error before anything is started, unless the two serve different
  `path`s of it. A hostname that is redirected is taken whole.
- Application containers publish no host ports, unless `publish` asks for
  some (see [Deployment](#7-deployment)). The proxy is the only other way in
  from outside.
- **Responses are compressed** with zstd or gzip when the browser asks for
  it, for text, JSON, JavaScript, SVG and the other types that shrink, from a
  kilobyte up. What the application already compressed, or does not ask to
  have compressed, leaves as it came. The agent's own API and the dashboard
  are compressed the same way; a followed log goes around the encoder, which
  would keep the response's first bytes back until the application printed
  its next line.

What a crash costs: requests in flight on the replica that died are lost with
it, and a request that arrives in the second before its name is dropped may
get a `503`; everything after it goes to the surviving replicas.

**DNS first.** A hostname is handed to Caddy only once it resolves to this
server. Deploying before the DNS record exists is fine: the deployment
succeeds, and instead of `Routed https://…` it prints a warning that names the
record to create — `Routing https://api.example.com is waiting for DNS: does
not resolve yet; add an A record: api.example.com → 203.0.113.10 (DNS only,
not proxied). It is served, and its certificate obtained, once the record
points at this server` — with an AAAA line as well when the server has an IPv6
address. A record that points at another server is told to change; one that
points at Cloudflare's proxy is recognised — `resolves to Cloudflare's proxy
(104.21.5.6), not to this server: turn the proxy off for this record (DNS
only), or set SHIPWICK_CLOUDFLARE_API_TOKEN on the agent to keep it on` —
because the record itself is right there, and the orange cloud is what breaks
the certificate (see *Behind Cloudflare* below for the second way out).
The agent checks again every 10 seconds, and as soon as the record is right
the hostname is served, the certificate is obtained, and the application's
events say so.
The reason is Let's Encrypt's rate limit: five failed authorizations per
hostname per hour. Caddy asks for a certificate the moment it hears of a
hostname, and one that does not resolve fails within seconds — deployed before
its DNS, a domain would use up the five in minutes and stay without a
certificate for the rest of the hour, however quickly the record was fixed.
The agent asks public resolvers (Cloudflare's, Google's, Quad9's) rather
than the server's own, which remembers that a record did not exist for as long
as the zone's negative TTL says — half an hour on Cloudflare — and would keep
saying so after the record was created; a certificate authority looks from
the outside too. When none of them can be reached, the server's resolver
decides, and `SHIPWICK_DNS_RESOLVERS` names others to ask (see
[Behind a corporate proxy](#behind-a-corporate-proxy)). The agent's and the
dashboard's own hostnames are never held back.

**A redirect loop, caught.** An application that sends its bare domain to
`www` — a `next.config` with `redirects`, a framework setting, a line in
its own proxy — deployed with `redirects: [www.example.com]`, which sends
`www` back, passes every health check and serves nobody: each request goes
round until the browser gives up. So once a deployment is done, the agent
asks the application its own hostname once, the way a visitor would: through
the proxy, `GET https://<domain><path>/`, following no redirect, five
seconds at most. An answer that redirects to a hostname of `redirects` is a
loop, and the deployment's output says so and what to swap:

```text
! https://example.com/ sends its visitors to www.example.com, which `redirects` sends back: every request loops. Make www.example.com the `domain` and example.com a redirect, or stop the application redirecting
```

Any other answer is recorded and not judged — `https://example.com/ answers
HTTP 302 through the proxy to https://example.com/login` is an application
with a sign-in page, and its business. The question is asked after the
deployment is complete, so nothing waits for it: `shipwick deploy` gives the
answer a few seconds under its summary, and `shipwick status` shows a loop
for as long as the deployment is the active one; the proxy's certificate for
a new hostname may be minutes away, and the agent asks again every ten
seconds for three minutes while the proxy cannot answer. An answer counts
only under a certificate that names the hostname; the chain behind it is not
checked, since on a development machine the issuer is Caddy's own authority
and nothing is sent over the connection. `shipwick doctor`
makes the same judgement from outside, from the answer `https://<domain>/`
gives it. A folder, an application deployed stopped and a hostname still
waiting for DNS are not asked.

**Behind Cloudflare.** With the orange cloud on, a visitor's connection ends
at Cloudflare, and so does the certificate authority's: Caddy cannot prove
over HTTP or TLS that it serves the hostname. Give the agent a Cloudflare API
token and it proves it through a DNS record instead (the ACME DNS-01
challenge), which needs nothing to reach the server:

```bash
# on a new server
curl -fsSL https://get.shipwick.com | SHIPWICK_CLOUDFLARE_API_TOKEN=... sh

# on an existing one: add the line to /opt/shipwick/.env, then
cd /opt/shipwick && docker compose up -d
```

- **The token.** Cloudflare dashboard → *My Profile* → *API Tokens* → *Create
  Token*, with two permissions on the zones your hostnames are in: *Zone →
  Zone → Read* and *Zone → DNS → Edit* — those two exactly. *DNS Settings*,
  *DNS Firewall* and *DNS Views* are other permissions; a token with one of
  them in place of *DNS → Edit* lists the zones perfectly well and cannot
  create a record, and the proxy's log says only *Authentication error (code
  10000)*. Not the Global API Key. Caddy uses the token to create and remove
  the `_acme-challenge` TXT records, nothing else.
- **The token's IP filter**, if you give it one (*Client IP Address
  Filtering*), must name every address the server calls from. A server with
  an IPv6 address calls Cloudflare from it, and a filter that names the IPv4
  address alone is refused with the same *Authentication error (code
  10000)*. The agent's check (next) prints the address Cloudflare saw.
- **The token, checked.** When the agent starts, and whenever `shipwick
  doctor` asks, the agent verifies the token the way the proxy will use it:
  whether Cloudflare accepts it from the address the server really calls
  from, which zones it sees, and — the only sure test of *DNS → Edit* —
  whether it can create a TXT record in each: `_shipwick-check.<zone>`, with
  a TTL of 60 and a value that names the server, removed at once. The result
  is one line in the agent's log, `cloudflare` in `GET /server`, and lines in
  `shipwick doctor` that say what to change: *the token cannot edit DNS
  records of example.com: it needs Zone → DNS → Edit (DNS Settings, DNS
  Firewall and DNS Views are other permissions)*; *Cloudflare refuses the
  token from this server's address 2a01:…: an IP filter on the token must
  name that address, or the token is not valid*; *no zone is visible to the
  token*. A hostname served from a zone the token cannot edit, or from a zone
  it does not see, is a problem in `doctor` — its certificate is not coming;
  anything else wrong with the token is a problem once hostnames are served
  and worth a look until then. Because the check writes, it runs once at
  start and at most once a minute on request, never in a loop; `doctor` with
  an `admin` token asks for a fresh one, any other token reads the last. The
  installer, given the token, prints these lines once the agent is up.
  Nothing of the token itself is in any of this.
- **SSL/TLS mode: Full (strict).** Set it on the zone. In *Flexible* mode
  Cloudflare talks to the server over plain HTTP, which Caddy redirects to
  HTTPS, which Cloudflare fetches over HTTP again: a redirect loop. *Full*
  works but accepts any certificate from the server; *Full (strict)* checks
  the one Caddy obtained, which is the point of obtaining it.
- **Every certificate then comes through Cloudflare DNS**, also for hostnames
  whose record is DNS only. A hostname in a zone the token cannot edit, or at
  another DNS provider, gets no certificate while the token is set.
- **The DNS gate.** A hostname that resolves to Cloudflare's addresses is
  taken as ready: where Cloudflare sends its traffic cannot be seen from the
  outside, and the certificate no longer depends on it. A hostname that does
  not resolve, or resolves to some other server, waits as before.
- **The visitor's address.** Cloudflare's address ranges become trusted
  proxies of Caddy, so applications find the visitor's address first in
  `X-Forwarded-For`, followed by Cloudflare's; from any other sender the
  header is replaced, since anyone can send one. The ranges are the ones
  Cloudflare publishes, compiled into the agent:
  [pkg/cloudflare/cloudflare.go](../pkg/cloudflare/cloudflare.go) has the list
  and the day it was taken.
- **Where the token is.** In `/opt/shipwick/.env`, in the agent's environment,
  and inside the configuration the agent loads into Caddy — and therefore in
  Caddy's autosaved copy of it on the `caddy-config` volume. It is never
  logged and never returned by the API; `GET /server` says only that the DNS
  challenge is on (`proxy.dns_challenge`) and what the check above found
  (`cloudflare`), both of which `shipwick doctor` reads.

The proxy is Shipwick's own build of Caddy, `ghcr.io/shipwick/caddy`: the
official image with Alpine's package fixes applied, plus the Cloudflare DNS
module and Shipwick's own way of finding replicas (above), and nothing else,
on every installation whether or not the token is set
([Dockerfile.caddy](../Dockerfile.caddy)).

**A proxy image of your own** (`SHIPWICK_CADDY_IMAGE`), for another DNS
provider for instance, is built from that Dockerfile with your module added.
The agent also works with a Caddy that lacks Shipwick's part — the official
image, or the proxy of a release before 0.8 — by asking for replicas the way
every Caddy can; a name lookup that Docker leaves unanswered then holds the
requests to every application until the resolver gives up, five seconds.
Such a proxy cannot be told to forget a replica either, so every address
rests for the full 2.5 seconds and applications deployed together wait for
each other: the three above took 17.6 seconds.
`shipwick doctor` and the dashboard's page of the server say when that is the
case, and the agent offers the proxy its own way again once a minute, so
replacing the image is all it takes.

**Going back to a release before 0.8.** The installer does it like any other
version (`SHIPWICK_VERSION=v0.7.0`), and removes the configuration the proxy
saved, which the older proxy cannot read; the agent loads the routes again a
few seconds later. Without the installer — the packages, or a compose file of
your own — remove it yourself before the older proxy starts, or it will not
start: `docker compose run --rm --no-deps --entrypoint rm caddy -f
/config/caddy/autosave.json`. What else going back can take is under
[Upgrading](#upgrading).

**Wildcards.** `domain` and `aliases` may be a wildcard — one leading `*`
label, quoted in YAML:

```yaml
domain: example.com
aliases: ["*.example.com"]
```

`*.example.com` is every name one label below the domain: `a.example.com`, and
neither `example.com` nor `a.b.example.com`. An authority issues a wildcard
certificate only through the DNS challenge, so a deployment that names one is
refused unless the agent has `SHIPWICK_CLOUDFLARE_API_TOKEN` or a certificate
of your own covers it (below). `*.example.com` and `api.example.com` are
different hostnames and may belong to different applications; a request for
`api.example.com` goes to the application that names it exactly, every other
name under the domain to the wildcard's. Behind Cloudflare's proxy, mind what
Cloudflare's own certificate covers: on its free plan that is the zone and one
label below it, so `*.example.com` is served and `*.apps.example.com` is
refused at Cloudflare before it reaches the server, whatever certificate the
server holds. `redirects` cannot be wildcards, and
cannot point at a wildcard `domain`.

**A certificate of your own.** For a hostname whose certificate comes from
somewhere else — a corporate authority, a wildcard bought for the whole
domain — give the agent the certificate and its key:

```bash
shipwick cert set example.com --cert fullchain.pem --key privkey.pem
shipwick cert set '*.example.com' --cert wildcard.pem --key wildcard.key
shipwick cert ls                 # HOSTNAME  ISSUER  EXPIRES  COVERS
shipwick cert rm example.com
```

`--cert` is the chain in PEM, the hostname's certificate first and the
intermediates after it; `--key` its private key, without a passphrase. The
agent checks before it stores anything: the chain parses, the key belongs to
the first certificate, that certificate covers the hostname it is stored
under and has not expired. Each failure is a sentence that says which.

A certificate belongs to the server, not to one application. Every hostname
it covers — its DNS names, a wildcard among them counting for one label — is
served with it, whichever application the hostname belongs to; Caddy asks no
authority for those hostnames, and they do not wait for DNS, since there is no
rate limit to protect. A deployment says so: `Routed https://example.com to 2
replicas, with the certificate you supplied for it`. Replacing a certificate
is `cert set` again. Removing one puts its hostnames back under automatic
certificates, and behind the DNS gate, at once.

The key is encrypted in the database like a secret (§12), and nothing returns
it: `cert ls` and the API show the issuer, the dates and the names. Shipwick
does not renew what it did not obtain — `cert ls` marks a certificate in its
last 30 days and one that has expired, `shipwick doctor` reports both, and
Caddy goes on serving an expired certificate until you replace or remove it. Setting and removing certificates
needs an `admin` token; listing needs `read`. At most 50 can be stored.

**Certificates.** Caddy obtains and renews them without being asked, and says
little while it does. `shipwick status` names every hostname whose certificate
is not in order, and why:

```text
HOSTNAME            CERTIFICATE
www.example.com     waiting for DNS: does not resolve yet; add an A record: www.example.com → 203.0.113.10 (DNS only, not proxied)
new.example.com     being obtained: the proxy has no certificate for it yet; HTTPS connections to it fail until it does
shop.example.com    being obtained: the proxy has no certificate for it yet: Let's Encrypt could not connect to the server on port 443 (tls-alpn-01): a firewall in front of it?
old.example.com     expires in 9 days, on 2026-03-10 (Let's Encrypt E7)
```

`--verbose` lists the ones that are in order too, with their issuer and last
day. `shipwick ps` marks an application that has such a hostname, and one
with active alerts, at the end of its line:

```text
NAME     STATUS    VERSION   REPLICAS   DOMAIN            UPDATED
my-api   HEALTHY   1.4.2     2/2        api.example.com   5m ago    certificate waiting for DNS, 2 alerts
blog     HEALTHY   2.0.1     1/1        blog.example.com  3d ago
```

The agent learns this the way a browser would: once a minute — every ten
seconds while a certificate is still being obtained — it connects
to Caddy with the hostname as the server name and reads the certificate it is
handed, without verifying it — on a development machine the issuer is Caddy's
own authority, and is reported as that. A hostname is *waiting for DNS* while
the gate above holds it back, *being obtained* from the moment Caddy serves
it until it presents a certificate for it, and *expiring* with 14 days or
less to go: Caddy renews a ninety-day certificate thirty days before its end,
so a certificate that gets that far is one whose renewal has been failing.
Why is read out of Caddy's log for you: the agent follows the proxy's own
messages as it follows its access log, and the last failure it logged for
each hostname — which challenge, what the authority answered — is in
`shipwick status` next to *being obtained*, in the application's events once
per reason, in `GET /applications/:name` (`certificates[].failure`) and in
`shipwick doctor` as a problem. The two a real server produced read *Let's
Encrypt could not connect to the server on port 443 (tls-alpn-01): a firewall
in front of it?* and *the DNS record for the challenge could not be created:
the token cannot edit DNS records of example.com: it needs Zone → DNS →
Edit (DNS Settings, DNS Firewall and DNS Views are other permissions)*. A
failure is forgotten when a certificate arrives; Caddy's own words
stay in `docker logs shipwick-caddy-1`. The application's events record a
certificate being obtained and one running out, and a [webhook](#7-deployment)
is told `certificate.expiring` at 14 days and again at 3. The agent reaches
Caddy at `caddy:443`; `SHIPWICK_PROXY_TLS_ADDR` changes that.

**Traffic.** What the application writes is in `shipwick logs`; what was
asked of it — how often, how it answered, how long it took — is in
`shipwick traffic`:

```text
$ shipwick traffic
Requests through the proxy over the last hour
APP      REQ/MIN   5XX          P95     BYTES
my-api   208       20 (0.2%)    48ms    118 MB
web      12.4      0            2.1ms   3.2 MB

$ shipwick traffic my-api --since 24h
$ shipwick traffic my-api --requests --follow
15:04:05  200  GET /api/users  12ms  2 KB  203.0.113.7
15:04:06  502  POST /checkout  1.2s  45 B  203.0.113.9
```

With an application, the command prints its totals — requests, status
classes, the 50th, 95th and 99th percentile of the duration, bytes sent — and
the slowest and the failing paths among its most recent requests.
`--requests` lists those, one per line, and with `--follow` it keeps printing
new ones.

The numbers come from Caddy's access log, which the agent follows. A request
counts for the application whose hostname it was sent to, redirects and the
`503` of a stopped application included; a static application has traffic
like any other. Counts are kept per application and minute for seven days,
next to the metrics; durations are counted into a histogram, so a percentile
is as exact as its bucket is wide (48 ms means "between 25 and 50"). The
requests themselves are the last 200 of each application, in the agent's
memory only, and neither the log nor the agent ever holds a query string or
a header: a path is all that is kept of a URL. The access log is written to
the Caddy container's standard output, where Docker caps it at 3 × 10 MB.
Requests for the agent's and the dashboard's own hostnames are not logged.
Reading the log costs the agent about 27 µs of CPU per request — 3% of one
core at 880 requests a second, measured on the development stack, where
Caddy itself used 15 times as much for the same requests.

**Several hostnames, and www.** An application can answer to more than one
hostname:

```yaml
domain: example.com
aliases: [api.example.com]                  # served exactly like example.com
redirects: [www.example.com, example.net]   # 308 → https://example.com/<same path>
```

Aliases share the domain's route and replicas. Redirects need no replica at
all: `https://www.example.com/docs?x=1` is answered with a `308` to
`https://example.com/docs?x=1` whether or not the application is running, and
the method is kept. Every hostname gets its own certificate; point each one's
DNS at the server. A hostname that is redirected belongs to one application;
one that is served can be shared, path by path.

**Paths on one domain.** `path` limits an application to one part of its
domain, so that several applications answer under one hostname:

```yaml
name: api                 # example.com/api and everything under it
domain: example.com
path: /api
```

```yaml
name: web                 # the rest of example.com
domain: example.com
```

The longest path wins: with a third application at `/api/admin`, a request
for `/api/admin/users` goes there, `/api/users` to `api`, and everything else
to `web`. Without an application that takes the rest, the rest is a `404`. A
path matches whole segments — `/api` and `/api/users`, not `/apix` — and
without regard to case, so `/API` and `/api` are one path. Each application
keeps its own replicas, health checks, rollouts and rollbacks. Aliases are
served under the same path; `redirects` remain whole hostnames, and lead to
the application's path: with `redirects: [api.example.net]` on `api`,
`https://api.example.net/users?page=2` is answered with a `308` to
`https://example.com/api/users?page=2`. Two
applications cannot have the same path of a hostname, or both none: the
second deployment is refused and says which application has it.

The application sees the path as the visitor sent it, `/api/users`. Most
frameworks can be told their base path; for one that cannot,
`proxy.strip_prefix: true` removes it and the application sees `/users` —
its redirects and links must then add the prefix themselves, the proxy does
not rewrite responses. A static application under a path is always served
with the prefix removed, since its files are looked up in its folder, and a
request for the path itself is answered with a `308` to the path with a
trailing slash, as a web server would, so that relative links in the page
lead below it.

**Headers, passwords and redirects.** The `proxy` block says what Caddy does
for an application's requests beyond passing them on:

```yaml
domain: example.com
proxy:
  headers:                        # on every response
    X-Frame-Options: DENY
    Strict-Transport-Security: max-age=31536000
  basic_auth:
    - path: /admin                # optional; without it, the whole application
      username: admin
      password: ${ADMIN_PASSWORD}
  redirects:
    - from: /old
      to: /new                    # or https://elsewhere.example/page
      status: 308                 # 301, 302, 307 or 308
```

A request meets them in that order: a redirect answers first, then the proxy
asks for a password, then the application — or the folder of a static one —
answers, and the headers are set on what it sends, replacing a header of the
same name. They are on the redirects too, and not on the `401` that asks for
the password. Every path in the block is a path as the visitor asks for it:
under `path: /api`, the admin area is `/api/admin`, with or without
`strip_prefix`, and paths outside `/api` are refused.

*Passwords.* A password is a secret, treated like an `env` value: write
`${ADMIN_PASSWORD}` and it is filled in by the CLI from its environment or
`--env-file`, else by the agent from the secrets stored with `shipwick secret
set`. It is encrypted in the database, shown as `********` wherever the
configuration is shown, and Caddy is given a bcrypt hash of it, never the
password. It must have at least 8 characters and at most 72 bytes. Several
entries with the same `path` are several users of it. Where the paths of two
entries overlap, the longer one decides: with one account for everything and
another for `/admin`, `/admin` accepts only the second. A gate with a `path`
matches the path as the proxy reads it — case-insensitively, with `..`, `//`
and percent-encoding resolved — and nothing else: `/admin;x`, `/admin.` or
`/admin%20` are not `/admin` to the proxy and reach the application, which may
well read them as `/admin` (Tomcat drops `;…`, IIS a trailing dot), so an
application with routes of its own under the gated path is gated without
`path`, or does its own authentication. Basic authentication
sends the password with every request; it is protected by HTTPS, which every
domain has. It keeps a staging site or an admin area closed; it is not a
login system.

*Redirects.* `from` is one path, matched exactly; `to` is a path on the same
host or an absolute `https://` URL. The query string travels along unless `to`
has one. The default status, `308`, keeps the method. A redirect to itself,
or a circle of them, is refused.

*Headers.* Values are sent as written: nothing in them is expanded by the
proxy. The headers that describe a connection or the framing of a message —
`Connection`, `Content-Length`, `Content-Encoding`, `Transfer-Encoding`,
`Upgrade` and their relatives — are Caddy's to write and are refused.

After restarting the agent, Caddy's configuration is loaded once more when
an application has passwords: the hashes are made again, with new salts.

**Reaching one application from another.** The same names serve the
applications themselves. A replica is on the `shipwick-services` network from
its first second, so `orders` reaches `payments` at `http://payments:8080` —
the port is the one in `payments`' `deploy.yaml` — and gets a healthy replica
of whatever version is current, without a domain, a certificate or a trip
through the proxy. A database run by Shipwick (see [Deployment](#7-deployment))
is reached the same way, `postgres:5432`. Nothing outside the server can reach
these names.

**A folder served by Caddy itself.** A static application
(`static: dist/`, see [Deployment](#7-deployment)) has no replica and no name
on the network: its route is a Caddy `file_server` whose root is the folder
the agent copied into Caddy's own container, `/srv/shipwick/<app>/<digest>`,
on the `caddy-static` volume of the compose setup. Aliases, redirects, `path`
and the `proxy` block work as above. Because the root changes with every new folder, deploying a static
application reloads Caddy once — the one kind of change a rollout of
containers never causes.

**The agent owns Caddy's configuration entirely** — it regenerates and reloads
the full config whenever a domain, a path or a port changes, or an
application's last ready replica comes or goes, and restores it within
seconds should Caddy ever come back without it. Do not edit it by hand: it
would be overwritten. Custom Caddy directives are not supported; the `proxy`
block of `deploy.yaml` is the supported way to ask more of it.

**The agent's own API over HTTPS.** Set `SHIPWICK_AGENT_DOMAIN=agent.example.com`
and the API is served there through Caddy — the way to reach it from a laptop
or CI without an SSH tunnel:

```bash
shipwick login --url https://agent.example.com
```

Try it locally: `*.localhost` resolves to your machine and Caddy issues
certificates for it from its own local CA, so with the development stack up,
`domain: hello.localhost` is reachable at `https://hello.localhost:8443`
(`curl -k`, or trust Caddy's root certificate).

### Behind Cloudflare only

A server that admits ports 80 and 443 from Cloudflare's addresses alone, and
from nowhere else, is a sound arrangement: every visitor comes through
Cloudflare, and what Cloudflare refuses never reaches the server. It takes
five things, and it changes what `shipwick doctor` can see.

- **The provider's firewall** admits 80 and 443 (and 443/udp) from
  Cloudflare's published ranges only — <https://www.cloudflare.com/ips-v4>
  and <https://www.cloudflare.com/ips-v6> — and SSH from where you administer.
  The ranges change rarely, and they do change: keep the firewall's copy
  current. (The agent carries its own copy for recognising proxied records,
  see *Behind Cloudflare* above; the firewall's is yours.)
- **Every hostname served is proxied** (the orange cloud): the agent's and
  the dashboard's hostnames too. A record that is *DNS only* would send
  visitors straight at a server that refuses them.
- **SSL/TLS mode *Full (strict)*** on the zone, as under *Behind Cloudflare*.
- **`SHIPWICK_CLOUDFLARE_API_TOKEN`** on the agent, so that certificates come
  through DNS. Let's Encrypt cannot reach port 443 through such a firewall:
  without the token the `tls-alpn-01` challenge fails with *Timeout during
  connect (likely firewall problem)*, which `shipwick status` and `doctor`
  show as *Let's Encrypt could not connect to the server on port 443
  (tls-alpn-01): a firewall in front of it?*
- **The token's IP filter**, if it has one, names both of the server's
  addresses, the IPv6 one included: a server that has one calls Cloudflare
  from it. `doctor` prints the address Cloudflare saw the agent's check come
  from.

What `doctor` cannot see from outside: the agent's hostname resolves to
Cloudflare, so the server's own address is nowhere in DNS, and ports 80 and
443 and the targets of the records are not checked. The screen says so in
one line — `! Behind Cloudflare only: ports and record targets are not
checked from outside` — in place of the port lines. What it does see is
what the agent sees from inside: the token's check and the certificates'
failures, in the same screen.

What Cloudflare's proxy does to a long silent stream: it closes a response
that has been silent for about a hundred seconds. A followed log is not
silent that long — the agent sends a line of nothing every 20 seconds — and
when the stream is cut all the same, `shipwick logs -f` reconnects and takes
it up where it stopped (§5). What Cloudflare refuses outright is a request
body larger than its limit for your plan (100 MB on the free plan, per
Cloudflare's documentation): an image sent by `shipwick deploy` from a
`build`, a volume restore, an import. Send those through a tunnel that does
not pass through Cloudflare: `ssh -L 9000:127.0.0.1:9000 user@server`, then
`shipwick deploy --url http://127.0.0.1:9000`.

## 12. Security

**Driving Docker is root.** Whoever can ask the daemon for a container can
ask for one that mounts `/`, and the agent's work is asking the daemon for
containers. In the default installation it does so through a socket proxy
that passes the calls it makes and refuses every other, never through the
socket itself — [The Docker socket](#the-docker-socket) says what that
stops and what it does not. A request to create a container passes, so:

- **An admin token is equivalent to root SSH access to the server.** Treat it so.
- Whoever can write a `deploy.yaml` to your agent can run arbitrary images on
  your server. Shipwick is not a multi-tenant sandbox.
- The API speaks plain HTTP and binds to `127.0.0.1` by default. Serve it over
  HTTPS through Caddy (`SHIPWICK_AGENT_DOMAIN`), or reach it over an SSH tunnel
  or a private network (WireGuard, Tailscale). **Never expose port 9000
  directly to the internet.**
- **Caddy's admin API is as sensitive as the agent's**: whoever reaches it
  controls all routing and the certificate store. Shipwick talks to it over a
  unix socket in a volume shared by the agent and Caddy only. Do not move it to
  a TCP port on the application network — every application container could
  then reconfigure the proxy.

**Who can reach the API.** The proxy, the dashboard and the server itself;
not the applications. The agent has to be on the `shipwick` network, where it
probes replicas, and until 0.8 it listened there: any application's container
could reach port 9000 and try tokens against it. Now the API has a network of
its own, `shipwick-control`, which the agent, Caddy and the dashboard are on
and no application is. The agent listens on its address there and on
loopback, and on nothing else; from inside an application's container a
connection to the agent is refused, and the dashboard is not reachable from
there either. The installer sets this up, on an upgrade as well, with the
applications left running.

Where a request from an application's container reaches the agent all the
same, it is answered `403 APPLICATION_CALLER` before its token is looked at,
`GET /health` included, and it is not counted as a failed attempt. Which
requests those are is decided by network, not by the caller's address alone:
on a bridge it shares with other containers, a container can answer for any
address of that bridge — the proxy's, the gateway's — and complete a
request under it, with the capabilities every container has by default. So
on the control network the agent answers the addresses of that network and no
others, and what arrives from an address of `shipwick` or `shipwick-services`
is an application, whoever it claims to be.

An application that is meant to call the API — a deployment tool you run on
Shipwick — does so at the API's hostname (`https://<SHIPWICK_AGENT_DOMAIN>`),
through the proxy, as anything outside the server does.

Three arrangements leave the API open to applications, protected by the
token alone. The agent then works as it did before 0.8, refuses the
containers it manages by their addresses — which stops a mistake, not
someone who claims another address — writes a warning to its log when it
starts, and says so: `shipwick doctor` reports it, and `GET /server` carries
`open_to_applications`.

- **A compose file of your own without the control network.** Add it as
  `configs/compose.production.yml` has it: the agent on `shipwick-control`
  alone (it joins `shipwick` by itself), Caddy on all three networks, the
  dashboard on `shipwick-control` alone.
- **`SHIPWICK_LISTEN_ADDR` set for the agent's container.** Leave it unset:
  the image's default lets the agent choose the control network.
- **The API's port published (`ports: ["127.0.0.1:9000:9000"]`) on Docker
  before 28.** Docker forwards a published port to the network a container's
  default route goes through, and before 28 that is the `shipwick` network
  for the agent; the agent keeps listening there so that the port works. On
  Docker 28 and later the port arrives on the control network and nothing is
  open. Upgrade Docker, or give the API a hostname and remove the port.
  There is no third way on Docker 27: the compose files start the agent on
  the control network alone, and the moment it joins `shipwick` for its
  health checks the daemon moves the port there — measured on Docker 27.5.1,
  where the forwarding rule went from the control address to the
  application network's with the join, and a listener on the control address
  alone was reset; on 29.9 with the agent's gateway priority it stayed. An
  address of the agent's own on the control network changes nothing, and
  the installation's networks have no fixed subnet for one anyway. That is
  why the installer and `configs/compose.production.yml` publish no port,
  and why the development compose file, which does, says that it is open
  on Docker before 28 by design.

An agent installed [from a package](#installation-from-a-package) is a
process of the host, and the addresses of a host are reachable from every
container on it. It refuses every address of the two application networks,
and on the address it has on the control network every address that is not
of that network; nothing is open.
What stands between the agent and the Docker daemon, and what more can:
[The Docker socket](#the-docker-socket).

**Tokens and roles.** The token the installer prints is the *root* token:
`admin`, and the one to keep for yourself. Create more, each with the role it
needs — `read` sees everything, `deploy` also deploys, rolls back, stops and
starts and gets an application's `deploy.yaml` back (`shipwick config`),
`admin` also deletes applications, manages tokens, secrets, registry
credentials and certificates, and rotates the encryption key:

```bash
shipwick token create ci --role deploy      # printed once; put it in the CI secret
shipwick token ls                           # NAME  ROLE  APPLICATIONS  EXPIRES  CREATED  LAST USED
shipwick token revoke ci
```

Give CI a `deploy` token and people `admin` ones — or no tokens at all:
people can [sign in with the company's accounts](#signing-in-with-the-companys-accounts). A token with too small a role
is told so, and what it needs; `shipwick server status` shows which token and
role you are using. Deployments record which token made them (`by` in the API
and the dashboard's history), and a stop or start by a token other than root says so in the
application's events.

**A token for some applications.** A `deploy` token can be limited to the
applications you name:

```bash
shipwick token create ci --role deploy --app my-api --app web
```

Such a token does to `my-api` and `web` what the `deploy` role allows — deploy
(the first deployment included: the application need not exist yet), redeploy,
roll back, stop, start, run commands and jobs, take and verify backups — and
reads everything, as every token does: the other applications, their logs and
history, the server. It changes nothing else: another application is refused
with a message that names the token's applications, and so is anything of
the `deploy` role that is not about one application. What takes `admin` stays
refused, also for its own applications. Only `deploy` can be limited — a
`read` token changes nothing, and `admin` is for the whole server. A limit
narrows what a token can be used for by mistake or after a leak; it is not a
wall between tenants, because a limited token still reads every application's
logs and configuration (never the values of `env`).

**Changing a token.** The applications and the end of a token can be changed
while it is in use; its value stays the same, so nothing that holds it needs
touching:

```bash
shipwick token update ci --app my-api --app web --app worker   # replaces the list
shipwick token update ci --all-apps                            # lifts the limit
shipwick token update ci --expires 90d                         # moves the end
shipwick token update ci --no-expiry
```

`--app` replaces the list, it does not add to it, and is checked as at
creation: valid names, at most 50, a `deploy` token. The change holds from
the token's next request. The role cannot be changed: a token that is to do
more than it was created for is a new token, so that a `read` token handed
to a contractor never becomes `admin` by an edit. The root token cannot be
changed here at all. Every change is in the audit trail with what was there
before, under the name of whoever made it:

```
2026-10-03 20:31:10   root   token.update   ci   ok   203.0.113.9   applications my-api -> my-api web worker
```

**A token with an end.** `--expires` takes days or hours from now, or a date:

```bash
shipwick token create ci --role deploy --expires 90d
shipwick token create contractor --role read --expires 2027-01-31   # works through that day, UTC
```

From then on the token is refused, and whoever presents it is told that it
expired and when — a wrong token is told nothing of the kind. An expired token
stays in `shipwick token ls` until you revoke it; the list marks what expires
within 14 days, and `shipwick doctor` and `shipwick server status` say when
the token they run with does. The root token, the one in the agent's
environment, does not expire.

An end can be moved with `shipwick token update <name> --expires`, also for
a token that has expired already, which then works again. An end bounds how
long a token that leaked unnoticed stays useful, and moving it gives that up
for the time added: the value that may have leaked is still the one in use.
Where that matters — a token that left with a person, or sat in a log —
create its replacement, hand it over and revoke the old one instead. Where a
pipeline simply reached its date, moving the end is the honest alternative
to creating tokens without one, and the trail keeps the old date next to the
new and the name of who moved it. An end is moved into the future only: to
stop a token now, revoke it.

**Who did what.** Every request that changes something is written down: who
made it (the token's name), when, from which address, what it was about and
how it was answered.

```bash
shipwick audit                              # the last 50, newest first; needs admin
shipwick audit --app my-api --since 7d
shipwick audit --actor ci -n 200
shipwick audit --action token. --action access. --outcome refused,failed
shipwick audit --actor-kind person --since 30d
```

```
WHEN                  WHO    ACTION         ON            RESULT    FROM          DETAIL
2026-10-03 20:20:44   root   secret.set     DB_PASSWORD   ok        203.0.113.9
2026-10-03 20:20:22   ci     deploy         web           refused   203.0.113.40
2026-10-03 20:20:17   ci     deploy         my-api        ok        203.0.113.40  deployment 2
2026-10-03 20:20:06   root   token.create   ci            ok        203.0.113.9   role deploy, limited to my-api, expires 2027-01-01T17:20:06Z
```

Recorded are deployments, redeployments and rollbacks, stops and starts,
deletions, commands and jobs started by hand, uploaded images and folders,
secrets set and removed (the name, never the value), registry logins and
logouts, certificates, tokens created, changed and revoked, key rotation, backups
taken, verified, restored, removed and downloaded, volume downloads, restores
and removals, exports, imports and promotions. A request that was refused for
its role or its application limit is recorded as `refused`, any other failure
as `failed` with the error's code; `ok` means the request was accepted — how
a deployment then went is in its own record, which the detail names. Reading
is not recorded, and neither is what the agent does by itself: scheduled
backups and jobs, restarts. Behind the proxy the address is the one Caddy saw the
request come from — Cloudflare's, for an agent hostname behind Cloudflare's
proxy; on a direct connection, such as an SSH tunnel, it is that
connection's. Nothing from a request's body is kept except names. The trail
is kept for a year and at most 100,000 entries, whichever is reached first;
it lives in the agent's database and travels with its backups.

The trail is narrowed by application (`--app`), by who (`--actor`, a token's
name or a person's), by kind of actor (`--actor-kind token` or `person`), by
time (`--since`), by what was done and by how it ended. `--action` takes an
action as the ACTION column shows it, or the start of a family with its dot
— `token.` is every action on tokens, `backup.` every one on backups — and
can be repeated or given a list separated by commas; an entry matches when
one of them does. `--outcome` takes `ok`, `refused` and `failed` the same
way. Filters of different kinds narrow each other. A page that is not the
end of what matches closes with the command for the next one.

**Taking the trail out.** With `--format` or `--output` the command writes
everything that matches instead of a page:

```bash
shipwick audit --since 2026-01-01 --output audit-2026.csv      # a file only its owner reads
shipwick audit --action deploy --format json | jq -r .actor.name
```

`csv` has one row per entry under a header (`id`, `at`, `actor_kind`,
`actor`, `address`, `forwarded_for`, `action`, `application`, `target`,
`outcome`, `status`, `code`, `detail`), times in UTC; `json` has one JSON
object per line, the same object the API returns. Both are newest first.
`--output` takes the format from the file's name (`.csv`, `.json`, `.jsonl`,
`.ndjson`), does not write over a file that exists, and leaves none behind
when the export was interrupted. The agent sends the trail as it reads it,
500 entries at a time, so the largest trail costs it no more memory
than a small one.

A CSV file is usually opened in a spreadsheet, and a spreadsheet takes a
cell that begins with `=`, `+`, `-` or `@` for a formula. The trail holds
names that callers chose — a request for a token called `=HYPERLINK(…)` is
refused and recorded with that name — so every such cell is written with an
apostrophe in front, which Excel, LibreOffice and Google Sheets show as
text. The JSON export, and the trail itself, keep the values as they were
recorded. An export needs `admin` and is itself an entry, `audit.export`,
with who took it, the format, the filters and the number of entries.

What Shipwick does:

- Only the SHA-256 of each token is kept, in memory and on disk; comparison is
  constant-time. If you let the agent generate its token, it is printed once
  and cannot be recovered — but note that under Docker "printed" means it is
  in the container's log (`docker logs`) for as long as that container
  exists. The installer avoids this by generating the token itself and
  passing it in; do the same if you set things up by hand.
- Tokens, `Authorization` headers, request bodies and env values are never
  logged. Env values are masked in every API response, and the mask is
  refused as a value: a configuration copied out of an answer cannot be
  deployed with `********` for a password. `${NAME}` placeholders
  keep secrets out of `deploy.yaml` and out of your repository; the CLI fills
  them in from its environment or `--env-file` at deploy time, the agent fills
  the remaining `env` values in from the secrets stored on the server, and a
  name neither has stops the deployment.
- A secret stored with `shipwick secret set` is read by nobody afterwards: the
  API lists names, scopes and dates only, the value goes into containers and
  nowhere else. Its value is never an argument (arguments leak through `ps`
  and shell history): it is asked for without echo, piped in, or read from a
  file. A secret stored with `--app` reaches that application's containers
  and no other's.
- A registry password stored with `shipwick registry login` is handled the
  same way: never an argument, never listed, logged or returned, sent to the
  Docker daemon with a pull from its registry and nowhere else.
- The key of a certificate you supply (`shipwick cert set`) is treated the
  same way: read from a file, never logged, never returned. It does leave the
  database for one place, the proxy, which cannot serve the certificate
  without it: it is part of the configuration the agent loads into Caddy.
- `SHIPWICK_CLOUDFLARE_API_TOKEN` can edit the DNS of your zones. The agent
  keeps it in memory, hands it to Caddy inside the configuration, and removes
  it from Caddy's errors before they are logged or shown. Caddy's autosaved
  configuration on the `caddy-config` volume contains it, and the keys of
  supplied certificates: that volume is mounted by Caddy alone, and should
  stay so.
- `shipwick` never takes the token as a flag (arguments leak through `ps` and
  shell history), stores it `0600` on Unix — on Windows the file lives in the
  profile's `AppData` with the profile's own permissions (the user, SYSTEM
  and Administrators), and a `SHIPWICK_CONFIG` pointed at a shared folder
  gets no protection from the CLI — refuses to send a saved token to a different
  agent than the one it was saved for (a redirect answered at the saved URL
  is not followed, and the token is not sent where it points), and warns
  before a token crosses the network over plain HTTP.
- Guessing is answered: after 20 failed authentications within a minute
  from one address, the agent answers wrong tokens from it with `429` for
  the next minute. A valid token is never refused and `GET /health` is not
  affected: behind Caddy every client shares the proxy's address, so a
  guesser must not be able to lock anyone else out, and only failures count,
  so a mistyped token does not reach the limit.
- No shell, anywhere. The agent talks to the Docker Engine API directly and
  nothing from `deploy.yaml` is ever executed or interpolated into a command.
- Strict validation of names, images, domains and health paths — the inputs
  that end up in container names, URLs and proxy configuration. The agent
  re-validates everything the CLI sends.
- The proxy configuration is built as data and serialized, never assembled
  from strings, so even input that slipped past validation could not change
  its structure. An application cannot claim a domain that another
  application — or the agent itself — is served on.
- Containers are never privileged, run with `no-new-privileges`, get no host
  mounts and publish no host ports unless `publish` lists some, and then only
  those. Their logs are size-capped. `security` in deploy.yaml takes away
  more, per application: see below.
- The agent image is distroless: no shell, no package manager.

**Containers locked down further.** What the list above says holds for every
container and cannot be switched off. The `security` block of deploy.yaml
takes away more, for an application that can do without it. Each of its keys
narrows; there is none that widens — no capability can be added, nothing of
the server mounted, no privilege asked for — so a `deploy.yaml` with the
block is never less confined than one without it.

```yaml
user: "1000:1000"
security:
  read_only: true                  # the root filesystem cannot be written
  tmpfs:                           # scratch space, in memory
    - /tmp
    - path: /var/cache/api
      size: 200mb                  # 1mb to 1gb; 64mb unless set
  capabilities: none               # or the ones to keep: [CHOWN, SETGID, SETUID]
  non_root: true                   # a container that would run as root is refused
```

The block applies to every container made from the application: its
replicas, the `pre_deploy` hook, jobs, `shipwick run`, the container of
`backups.before_in: container` and the one a backup is verified in. A job is
not a way around it. `shipwick validate` says what the block takes away, and
`GET /applications/{name}` returns it with the rest of the spec.

*`read_only`.* An attacker who can write files inside a container can replace
the application's code and leave something behind for the next request; with
a read-only root there is nowhere to write it. Volumes stay writable, and
most applications need a little more: a `tmpfs` entry is a directory in
memory, empty when a container starts and gone when it stops, never shared
between replicas. It is mounted `nosuid`, `nodev` and `noexec` — a file there
cannot be executed — and writable by every user, like `/tmp`. What is written
to it is memory: it counts against `resources.memory` as the process's own
does, and an application that fills a `tmpfs` beyond its memory limit is
stopped for it (48 MB written into a `tmpfs` of 64 MB under `memory: 32mb`
ended with the writer killed for memory). Data that must be executed, shared
or kept belongs in a volume. An application that fails under `read_only`
names the path in its log (`Read-only file system`); that path is the
`tmpfs` entry it needs.

*`capabilities`.* A process that runs as root inside a container is root with
fourteen of the kernel's capabilities, Docker's default set: `AUDIT_WRITE`,
`CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `FSETID`, `KILL`, `MKNOD`,
`NET_BIND_SERVICE`, `NET_RAW`, `SETFCAP`, `SETGID`, `SETPCAP`, `SETUID`,
`SYS_CHROOT`. `capabilities: none` drops all of them; a list keeps the ones
it names and drops the rest. A name outside the set is refused. An
application that runs as another user than root and listens on a port above
1024 needs none. What some common images need was found by starting the
Alpine variant of each under `read_only` with one set after another, on
Docker 29.8:

| Image, as it is started | `capabilities` | `tmpfs` |
|---|---|---|
| `nginx`, as root (the image's default) | `[CHOWN, SETGID, SETUID]` | `/var/cache/nginx`, `/var/run` |
| `node`, with `user: "1000:1000"`, listening on 3000 | `none` | `/tmp`, if the application writes there |
| `postgres:17`, as root (the image's default) | `[CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETUID]` | `/var/run/postgresql`, `/tmp` |
| `postgres:17`, with `user: "70:70"` (the Alpine image's `postgres`) | `none` | `/var/run/postgresql`, `/tmp` |
| `redis:7`, as root (the image's default), a volume at `/data` | `[SETGID, SETUID]` | — |
| `redis:7`, with `user: "999:1000"` (the Alpine image's `redis`), a volume at `/data` | `none` | — |

An image that starts as root to give its files to another user and then
become that user — what these three do — needs `CHOWN`, `SETGID` and
`SETUID` for exactly that, and nothing once it runs; started as the other
user to begin with, it needs none. PostgreSQL was restarted on its filled
volume as well: with fewer than the five capabilities it starts on an empty
volume and not again. `NET_BIND_SERVICE` is missing from the list for nginx
on purpose: Docker lets every user in a container listen on every port (the
containers here had `net.ipv4.ip_unprivileged_port_start` at 0), so port 80
needs no capability. A dropped capability shows as `Operation not permitted`
in the application's log, next to the call that needed it.

*`non_root`.* The agent reads the user from `user` in deploy.yaml and, when
that is not set, from the image's own configuration, and refuses to create a
container that would run as root: a user that is missing, `root` or the id
0. A user given by name is refused as well. Which id a name stands for is
written in the image's `/etc/passwd`, which the agent does not read, and an
image is free to give the id 0 a second name; a numeric id is the one thing
that can be held to. The remedy is in the message — `user: "1000:1000"`, with
the id the image's user has. `shipwick validate` already refuses `user: root`
or a name next to `non_root`; what the image says is known once it is on the
server, so a deployment of an image that runs as root fails there, after the
pull and before anything is started, with the previous version still
serving:

```text
security.non_root refuses image nginx:1.27: it names no user, and a
container without one runs as root; set user in deploy.yaml to a numeric id
the image can run as, e.g. user: "1000:1000", or build the image with a USER
instruction
```

Every container made later from the same deployment — a restart, a job, a
command — is held to the same check when it is created, because a tag can
come to name another image.

What the block does not touch: the seccomp and AppArmor profiles are
Docker's defaults for every container, with or without it, and there is no
key to change them; user namespaces are the daemon's to configure. An agent
older than 0.8 does not know `security` and refuses a `deploy.yaml` that
has it, as it refuses every key it does not know — the application is not
deployed without what the block asks for — and `shipwick deploy` says that
the server is older than the file and how to upgrade it. An export written
before 0.9 is the exception: an agent older than 0.8 that imports one reads
the applications without the block. From 0.9 on an export names the keys it
uses, and an agent that lacks one refuses it ([Moving to a new
server](#moving-to-a-new-server)).

**Secrets at rest.** The `env` values of every deployment, the secrets
stored with `shipwick secret set`, the registry passwords stored with
`shipwick registry login`, the keys of the certificates supplied with
`shipwick cert set` and the secret values a deployment's document referred
to with `${NAME}` (kept with the deployment, so that a redeploy or rollback
need not look them up) are encrypted before they are written to
the database (AES-256-GCM; everything else in the record, including the
variable names, stays readable). The key is `encryption.key` in
the data directory, created by the agent on its first start, or the value of
`SHIPWICK_ENCRYPTION_KEY` (64 hex characters) if you prefer to manage it
yourself. This protects a copy of the database file without the key: a backup,
a snapshot, a disk that left the building. It does not protect against root on
the server, who can read the key file and the agent's memory, and it does not
touch the values inside running containers, which `docker inspect` shows to
anyone with the socket. **`encryption.key` and `shipwick.db` belong in a backup
together**: without the key, the database cannot be read, and the agent refuses
to start against it with a message that says so. The agent takes that backup
itself, daily, once `SHIPWICK_BACKUP_PASSPHRASE` is set, and `shipwick doctor`
says when it is not — see [Backups the server takes](#backups-the-server-takes). If a database written by an
earlier release is found on start, its values are encrypted in place, once.

**Rotating the key.** When the key may have been seen — a backup that held it
went astray, someone who had the server left — replace it:

```bash
shipwick server rotate-key      # needs admin
```

The running agent generates a new key, re-encrypts every stored value under it
in one transaction, and carries on with it: nothing is deployed and nothing
restarts. It then replaces `encryption.key`. The new key is written next to the
file before the database is touched and moved into place afterwards, so a
crash or a power cut at any point leaves a database and a key that fit; the
next start finishes or discards what was interrupted. The agent's log records
the rotation and the token that asked for it, never a key. **Back up the new
`encryption.key`**: backups of the database made from then on need it, and
earlier ones still need the old key. Rotation protects what is written from
now on; a copy of the old database together with the old key stays readable,
so a secret that may have leaked with them has to be changed where it is used
as well.

With the key in `SHIPWICK_ENCRYPTION_KEY` the agent cannot finish the job: it
cannot change the environment it will be started with next. The command then
prints the new key, once, for you to put into `/opt/shipwick/.env` before the
agent restarts. Until then the agent keeps working with the new key and holds
a copy of it in `encryption.key.new` in the data directory, so that a lost
terminal does not lose the key — which also means that, for as long as that
file exists, the data directory holds the key next to the database. Started
with the old key still in its environment, the agent refuses to start and says
exactly that, and where the new key is; started with the new one, it removes
the copy. A second rotation is refused until then.

**Backups.** A backup is the application's data, and the agent's own is every
secret together with the key to them. Without `SHIPWICK_BACKUP_PASSPHRASE`
application backups are plain tar files in the data directory, as readable as
the volumes next to them, and the agent's state is not backed up at all: the
key is never written anywhere unencrypted. With it, everything is encrypted
before it reaches the disk or the bucket, so whoever holds the bucket holds
nothing they can read — and whoever holds the passphrase and the bucket holds
everything, which is why the passphrase is not to be stored in the bucket's
account. Truncating or altering an encrypted backup is detected when it is
read. The passphrase and the bucket's two keys are never logged or returned by
the API; the log names the bucket and its host. Taking and verifying a backup
needs the `deploy` role; downloading, restoring or removing one, and anything
about the agent's state, needs `admin`.

**Verifying a release.** The agent is root on your server, so it should be
possible to say where it came from. From 0.8.0 on, every release is signed
by the workflow that built it, and by nothing else: there is no signing key,
in the repository or anywhere. GitHub tells Sigstore which workflow is
running and for which tag, Sigstore issues a certificate for that identity
that is valid for ten minutes, and the signature goes into a public log. A
signature verifies only for the identity you name, which for release
`v0.8.0` is

```text
https://github.com/shipwick/shipwick/.github/workflows/release.yml@refs/tags/v0.8.0
issued by https://token.actions.githubusercontent.com
```

so what it proves is that the file or image was produced by that workflow
file, at that tag, in that repository: a commit you can read. It does not
prove that the commit is good.

The release's files — the CLI for every platform, the packages, the compose
file, the installer, the digests of the images — are listed in
`checksums.txt`, and `checksums.txt` is what is signed
(`checksums.txt.sigstore.json`). With
[cosign](https://docs.sigstore.dev/cosign/system_config/installation/) 2.5
or later:

```bash
curl -fsSLO https://github.com/shipwick/shipwick/releases/download/v0.8.0/checksums.txt
curl -fsSLO https://github.com/shipwick/shipwick/releases/download/v0.8.0/checksums.txt.sigstore.json
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity https://github.com/shipwick/shipwick/.github/workflows/release.yml@refs/tags/v0.8.0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum -c --ignore-missing checksums.txt     # the files you downloaded, against the list
```

The installer and `shipwick upgrade` run the first of these for you when
cosign is installed ([§4](#4-installation)). The images are signed by
digest; a tag is resolved to its digest when you verify, so this proves what
the registry serves under the tag now. With cosign 3 (2.6 reads these
signatures with `--new-bundle-format`):

```bash
cosign verify ghcr.io/shipwick/agent:0.8.0 \
  --certificate-identity https://github.com/shipwick/shipwick/.github/workflows/release.yml@refs/tags/v0.8.0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

and the same for `ghcr.io/shipwick/dashboard` and `ghcr.io/shipwick/caddy`.
The digest it prints is the `index` line of that image in the release's
`image-digests.txt`, and what `docker image inspect --format
'{{.RepoDigests}}'` shows on a server that pulled the tag. The installer
compares the two after every pull: an image the registry serves under the
release's tag that is not the one the release published is removed again,
and the installation is left as it was ([§4](#4-installation)). Images of
your own, named in `.env`, are not compared.

Each file and each image also has a provenance attestation, kept by GitHub:
the repository, the commit, the workflow and the run. With the GitHub CLI,
signed in:

```bash
gh attestation verify shipwick_linux_amd64 --repo shipwick/shipwick \
  --cert-identity https://github.com/shipwick/shipwick/.github/workflows/release.yml@refs/tags/v0.8.0
gh attestation verify oci://ghcr.io/shipwick/agent:0.8.0 --repo shipwick/shipwick \
  --cert-identity https://github.com/shipwick/shipwick/.github/workflows/release.yml@refs/tags/v0.8.0
```

**What a release is made of.** Each binary of a release has a bill of
materials next to it, `shipwick_linux_amd64.spdx.json` and so on, and
`shipwick-agent_amd64.spdx.json` for the agent inside the packages: the Go
modules it was linked from, with their versions, and the Go it was compiled
with, read from the binary itself. They are listed in `checksums.txt` like
every other file. Each image carries one for each platform, written when it
was built from the files in it, as part of the signed manifest list:

```bash
docker buildx imagetools inspect ghcr.io/shipwick/agent:0.8.0 \
  --format '{{ json (index .SBOM "linux/amd64").SPDX }}'
```

All of them are SPDX 2.3 JSON, which scanners such as Grype and Trivy read.

**What leaves the server unasked.** One request a day, from the agent to
`https://github.com/shipwick/shipwick/releases/latest`, to learn whether a
newer release exists. It is a `HEAD` request without a body, a query or a
cookie, and its `User-Agent` is `shipwick-agent`: no version, no identifier
of the server, nothing about what it runs. GitHub sees the address the
request came from, or the proxy's, and that a Shipwick agent runs behind it;
the answer is a redirect whose target names the release, and it is not
followed. `SHIPWICK_UPDATE_CHECK=off` stops it. Everything else that leaves
the server does so because you configured it: the webhook, the bucket, the
sign-in provider, the certificate authority, the registries your images
come from. The CLI asks GitHub for the latest release only when you run
`shipwick upgrade`, `shipwick doctor` or `shipwick server bundle`, with the
`User-Agent` `shipwick/<version>`.

Protect the data directory regardless; it is created `0700`.

Found a vulnerability? Please report it privately: [SECURITY.md](../SECURITY.md).

### The Docker socket

The Docker daemon of a server runs as root, and its socket is root to whoever
holds it. In every installation the installer sets up, the agent does not:
a socket proxy holds the socket and answers the agent the calls on its list,
and the agent has no other way to the daemon. That is the default, and the
rest of this section is what stands around it: the overlay that gives the
agent the socket itself, for the few servers that want it; Docker's
authorization plugin, which reads what the proxy cannot and is what refuses a
compromised agent root; and rootless Docker, where root is nobody's. Each is
run by a script in the repository, in a Docker daemon of its own:
`sh scripts/test-socket-proxy.sh`, `sh scripts/test-docker-authz.sh`,
`sh scripts/test-rootless.sh`.

The agent says how it reaches Docker, read off the address it was given:
`docker.socket` in `GET /server` is `"proxy"` or `"direct"`, `shipwick
server status` ends its Docker line with "behind the socket proxy" or
"holding the Docker socket", and `shipwick doctor` has a hint for the second
and nothing for the first. An agent before 1.1 says nothing, which is not a
claim either way.

#### The socket proxy

[configs/compose.production.yml](../configs/compose.production.yml) runs
[wollomatic/socket-proxy](https://github.com/wollomatic/socket-proxy) as a
fourth container, `socket-proxy`, between the agent and Docker. The proxy
holds `/var/run/docker.sock`; the agent gets a second, filtered socket in a
volume the two share (`DOCKER_HOST=unix:///run/docker-proxy/docker.sock`),
and no other way to Docker. The proxy has no network, no capabilities and a
read-only filesystem, and answers only the requests on its list — a method
and a path each — with `403` for every other.

Nothing is to be done for it: a new server has it from the installer, and a
server that ran without it gains it on its next upgrade, since the installer
replaces `compose.yml`. A server that had put the proxy in by hand, with the
`compose.socket-proxy.yml` of 0.8 to 1.0 as its `compose.override.yml`,
keeps running — Compose merges the two definitions — and the installer says
to take the `socket-proxy` service and the `docker-proxy` volume out of the
override: the override's list of calls replaces the release's, and an agent
that makes one call more is refused it by the older list, which shows as
`Forbidden` in a failed operation and as a `blocked request` line in
`docker logs shipwick-socket-proxy-1`. Mounts of your own, such as a Docker
`config.json` or a CA file, go into the agent's `volumes` in the override as
before. With `SHIPWICK_SOCKET_PROXY_LOG_LEVEL=DEBUG` in `.env` the proxy
logs every request it lets through as well; `SHIPWICK_SOCKET_PROXY_IMAGE`
names another image of it than the version the file pins, and the installer
keeps the setting across upgrades. The image is pulled from Docker Hub, and
held against the digests the release published like Shipwick's own three
([§4](#4-installation), *Upgrading*); a bundle for a server with no way out
carries it.

The list, which is all the agent ever asks of Docker:

| Call | What the agent does with it |
|---|---|
| `HEAD`, `GET /_ping` | Is the daemon there, and which API version does it speak |
| `GET /info` | The server's status; the daemon's proxy, when a pull fails |
| `GET /system/df` | The sizes of volumes |
| `GET /containers/json`, `/containers/<id>/json` | The containers of an application and their state; the reverse proxy's container; its own |
| `GET /containers/<id>/logs`, `/stats` | Logs, followed or read; Caddy's access log; CPU and memory |
| `GET`, `PUT /containers/<id>/archive` | A volume read for a backup or an export, and written by a restore; the files of a static application |
| `POST /containers/create`, `/containers/<id>/start`, `/stop`, `/wait`; `DELETE /containers/<id>` | Replicas, jobs, the containers of backups |
| `POST /containers/<id>/exec`, `/exec/<id>/start`; `GET /exec/<id>/json` | Health checks by command, `backups.before`, the checks on a static folder |
| `POST /images/create`, `/images/load` | Pulling an image; an image built by the CLI, or brought by an import |
| `GET /images/json`, `/images/<name>/json`, `/images/get` | Which images are here, and their layers; an image written into an export; which image each tag names, before an archive is loaded |
| `POST /images/<id>/tag` | A tag an upload the agent refused had moved, pointed back at the image it named |
| `DELETE /images/<name>` | Images no deployment can go back to; what a refused upload brought, by its ID |
| `GET /networks/<name>`, `POST /networks/create` | The installation's networks, made where they do not exist yet; at every start, the subnets the API may be called from |
| `POST /networks/<name>/connect`, `/disconnect` | A replica's names on the services network |
| `GET /volumes`, `POST /volumes/create`, `DELETE /volumes/<name>` | The volumes of applications |
| `POST /auth` | A registry login is tried before it is stored |

It was found by reading the agent and confirmed by recording: every
operation of `scripts/test-cycle.sh` — deploy, rollout, rollback, stop and
start, a hook, a job, a one-off command, a backup with its verification, a
restore, a static folder, a built image, an export and an import, deletion —
runs through the proxy with nothing refused, and the development stack runs
the same service, so a call the list lacks is refused on the developer's
machine first.

**What it takes away.** Everything in the Engine API that is not on the
list: Swarm, plugins, builds, `commit`, `kill`, `restart`, `rename`,
`update`, `export`, `top`, events, the prune endpoints, pushing images,
removing networks. And, by a check the proxy makes on the body of a
request, every bind mount: a container created with a directory of the
server mounted (`-v /:/host`, `--mount type=bind`), with another
container's volumes (`--volumes-from`), or a volume made of a directory
(`o=bind`) is refused. The agent mounts named volumes only, so the one
directory the proxy is told to allow does not exist. Each of the bind
mounts was tried through the filtered socket and refused, as were Swarm,
plugins, `kill`, `update`, `commit`, `network rm` and `system prune`
(`scripts/test-socket-proxy.sh`).

**What it does not take away.** The proxy reads the path of a request and
its bind mounts, and nothing else of its body. `POST /containers/create` is
on the list, so whoever holds the filtered socket can create a privileged
container, one in the server's process namespace with capabilities added, or
one with a device of the server: each was tried and accepted, and each is
root on the server. They can also do everything the agent does, to anything:
run a command in any container, the reverse proxy included; read the
environment of any container, and so every secret; mount any named volume,
the agent's own data among them; remove containers, images and volumes.

So the proxy is not a wall between a compromised agent and the server. What
it changes is narrower: a fault that makes the agent send one request it
never sends is stopped and logged, the part of the Engine API it has no use
for is out of reach of anything that goes wrong in it, and the paths to root
that remain all go through creating a container, which is one place to look. A filter on
the body of that request — no `Privileged`, no added capabilities, no
devices, no namespaces of the server — is what would make it a wall. The
proxy used here checks bind mounts and stops there; the other maintained
one, [Tecnativa/docker-socket-proxy](https://github.com/Tecnativa/docker-socket-proxy),
filters by section of the API and would allow every call on containers
once any is allowed, by its documentation. Docker's own authorization
plugins see the whole request: that is the further step below. For a server
where a compromised agent must not become root, it or rootless Docker is
what holds.

#### The socket itself

[configs/compose.direct-socket.yml](../configs/compose.direct-socket.yml)
takes the proxy out and gives the agent `/var/run/docker.sock`, the way
every installation before 1.1 had it. The agent needs nothing the proxy
refuses, so the reasons are few: a daemon reached at an address of your own
rather than a socket (`DOCKER_HOST` in a `compose.override.yml`, which the
proxy cannot forward to), or a server where one container fewer weighs more
than the list. The cost is the list: whoever takes over the agent has the
whole Engine API instead of the calls above.

```bash
cd /opt/shipwick
curl -fsSL -o compose.override.yml \
  https://raw.githubusercontent.com/shipwick/shipwick/v<version>/configs/compose.direct-socket.yml    # or merge it into yours
docker compose up -d --remove-orphans    # removes the proxy's container as well
```

The overlay replaces the agent's list of mounts (`!override`) and removes the
proxy's service (`!reset`), both of which take Docker Compose 2.24.4 or
newer; mounts of your own go into the same list. The installer leaves the
override alone on an upgrade, so the choice holds. The agent says what it
has: `shipwick server status` ends its Docker line with "holding the Docker
socket", `GET /server` carries `docker.socket: "direct"`, and `shipwick
doctor` prints a hint that names this overlay and the package as the two
places this is expected:

```text
! The agent holds the Docker socket itself, and whoever takes it over has the whole Engine API. The default installation puts a filtered socket between the agent and Docker: on a server the installer set up, take compose.direct-socket.yml out of compose.override.yml and run docker compose up -d there; an agent installed from a package holds the socket by design (handbook: The Docker socket)
```

An agent installed [from a package](#installation-from-a-package) holds the
socket the same way, and for a reason of its own: it is a process of the
host, with no compose file of the installer's to put a container between it
and the daemon.

#### Behind an authorization plugin

Docker asks an [authorization
plugin](https://docs.docker.com/engine/extend/plugins_authorization/), when
one is configured, about every request to the daemon before it acts on it —
the method, the path and the body — and does what the plugin answers.
[configs/docker-authz.rego](../configs/docker-authz.rego) is a policy for
[opa-docker-authz](https://github.com/open-policy-agent/opa-docker-authz),
the Open Policy Agent's plugin, maintained since 2016 (v0.11 is of
2026-10-06). The policy allows everything except what makes a container, or a
command run in one, root on the server:

- a privileged container;
- a directory of the server mounted: `Binds`, a `Mounts` entry of type
  `bind`, another container's volumes (`--volumes-from`), and a volume with
  any driver option (`docker volume create -o …`, which is how a directory of
  the server becomes a volume: `-o o=bind` — or the same options on a
  container's `--mount type=volume,volume-opt=…`, which the daemon creates on
  the way), with one path allowed, the daemon's own socket under either of
  its names (`/var/run/docker.sock`, `/run/docker.sock`), which the socket
  proxy's container is given and which leads back to the policy;
- a namespace of the server: `--pid`, `--net`, `--ipc`, `--userns`, `--uts`
  or `--cgroupns` set to `host`;
- a capability beyond Docker's default set (`--cap-add SYS_ADMIN`, `ALL`), a
  device, `seccomp` or `apparmor` set to `unconfined`, `label=disable`, and
  `systempaths=unconfined` in the form it travels in: a `MaskedPaths` or
  `ReadonlyPaths` list of any length, which replaces the daemon's default
  set (null or absent keeps it);
- a privileged command in a container (`docker exec --privileged`);
- Swarm, and plugins.

Nothing in Shipwick changes for it: the compose file stays as it is, the
socket proxy in front of the agent included — the plugin sits at the daemon
and judges the proxy's requests like everyone's. On the server, as root:

```bash
mkdir -p /etc/docker/policies
curl -fsSL -o /etc/docker/policies/authz.rego \
  https://raw.githubusercontent.com/shipwick/shipwick/v<version>/configs/docker-authz.rego
docker plugin install --grant-all-permissions ghcr.io/open-policy-agent/opa-docker-authz:v0.11 \
  opa-args="-policy-file /opa/policies/authz.rego"
# Add to /etc/docker/daemon.json:
#   "authorization-plugins": ["ghcr.io/open-policy-agent/opa-docker-authz:v0.11"]
kill -HUP "$(pidof dockerd)"    # the daemon reads that setting again without a restart
```

The plugin has `/etc/docker` of the server at `/opa`, read-only, and reads
the policy file again for every request, so a change to the file is in
effect at once.

**What it adds to the socket proxy** is the body of the request. Each of
these was tried through the daemon's socket and refused with `authorization
denied by plugin …: request rejected by administrative policy`: `docker run
--privileged`, `-v /:/host`, `--mount type=bind`, `--volumes-from`,
`--pid=host`, `--net=host`, `--ipc=host`, `--cap-add SYS_ADMIN`, `--cap-add
ALL`, `--device`, `--security-opt seccomp=unconfined`, `--security-opt
systempaths=unconfined`, `docker exec --privileged`, `docker volume create -o
type=none -o o=bind -o device=/`, `--mount
type=volume,volume-opt=type=none,volume-opt=o=bind,volume-opt=device=/`,
`docker swarm init`, `docker plugin ls`. `scripts/test-docker-authz.sh`
installs the plugin in a daemon of its own, runs everything an installation
does through it — the agent never asks for any of the above, so everything
passes — and then tries each refusal. On Docker 29.9 with the plugin's v0.11.

One thing the plugin itself does not do: it decodes a request's body only
when the request says `Content-Type: application/json` and nothing more,
while the daemon also takes `application/json; charset=utf-8`. Sent with
that header, a request for a privileged container reached the daemon with no
body for the policy to see, and was accepted — tried here. The policy
therefore refuses a `containers/create`, an `exec` or a `volumes/create`
whose body it was not given; no Docker client sends JSON with a charset,
so nothing legitimate is refused by that.

**What it costs.** The policy judges every client of the daemon, not the
agent alone: your own `docker run --privileged` on the server is refused,
and so is a bind mount of your own — a CA file or a `config.json` in
`compose.override.yml` — until its path is added to `allowed_binds` in the
policy, and so is a volume of your own created with `-o`. `docker plugin` commands are refused too, so to change or remove the
plugin, take it out of `daemon.json` and send the daemon `HUP` first. A
policy file that is missing or unreadable makes the plugin allow every
request; it refuses nothing by accident, and protects nothing by accident
either. With rootless Docker in the same installation it was not run.

#### Rootless Docker

A [rootless daemon](https://docs.docker.com/engine/security/rootless/) runs
as an ordinary user of the server, and so does everything it starts: the
agent, the proxy, the applications. Root inside a container, a privileged
container, the Docker socket itself — each is that user and no more.
Whoever takes over the agent has that user's files, which is all of
Shipwick, its applications, their data and their secrets, and not the
server.

The installer does not set this up: it runs as root and installs into
`/opt/shipwick`. Put `compose.production.yml` of the release,
[configs/compose.rootless.yml](../configs/compose.rootless.yml) and a `.env`
with `SHIPWICK_AGENT_TOKEN` (and the hostnames) into a directory of the user
who runs Docker, and start it as that user:

```bash
docker compose -f compose.production.yml -f compose.rootless.yml up -d
```

The overlay hands the socket proxy `$XDG_RUNTIME_DIR/docker.sock`, where a
rootless daemon listens, in place of `/var/run/docker.sock`; the agent is
behind the proxy as on any server. `SHIPWICK_DOCKER_SOCKET` in `.env` names
the path instead, and makes the overlay unnecessary.

What the server needs first, as root:

```bash
# Ports 80 and 443 for a process that is not root.
echo 'net.ipv4.ip_unprivileged_port_start=80' > /etc/sysctl.d/50-shipwick.conf
sysctl --system

# Limits: let the user's services have the cgroup controllers.
mkdir -p /etc/systemd/system/user@.service.d
printf '[Service]\nDelegate=cpu cpuset io memory pids\n' > /etc/systemd/system/user@.service.d/delegate.conf
systemctl daemon-reload

# The daemon, and with it every container, starts at boot and not at login.
loginctl enable-linger <user>
```

**Ports.** Without the first setting the proxy does not start, and Docker
says why:

```text
cannot expose privileged port 80, you can add 'net.ipv4.ip_unprivileged_port_start=80' to /etc/sysctl.conf (currently 1024), or set CAP_NET_BIND_SERVICE on rootlesskit binary, or choose a larger port number (>= 1024)
```

After a start that was refused, `docker compose up -d` again is not enough:
the proxy's container was left on some of its networks only and starts that
way, reaching the agent or the applications and not both. Make it again with
`docker compose … up -d --force-recreate caddy`. The agent looks at the
proxy's networks every half minute and says which are missing: in its log
when that changes, in `GET /server` (`proxy.networks_missing`), in
`shipwick server status`, and in `shipwick doctor` as a problem with that
command. The same message fails a
deployment whose `publish` names a port below the setting; ports from it
upwards are published as on any server.

**Limits.** `resources.cpu` and `resources.memory` are enforced when the
daemon has the cgroup controllers, which takes cgroup v2, systemd and the
delegation above: with them a replica limited to 32 MB had 32 MB in its
`memory.max`, was killed when it took more, and was reported `out of
memory`, as on a rootful server. Without them — no systemd, or no
delegation — Docker accepts the limits, reports them back when asked about
the container, and applies nothing; what it reports as one container's CPU
and memory is then the usage of everything the daemon runs. Docker does not
say so when the container is created. Shipwick does, wherever a limit is
shown:

```text
$ shipwick deploy
! Docker on this server does not enforce resources.memory and resources.cpu: the replicas run without a limit. shipwick doctor says what the server lacks

$ shipwick status
Limits     0.5 CPU, 64 MB  (Docker on this server does not enforce the memory and CPU limits; see shipwick doctor)

$ shipwick server status
Docker          29.8.2, rootless, behind the socket proxy; memory and CPU limits are not enforced

$ shipwick doctor
! Docker on the server is rootless and does not enforce memory and CPU limits: no replica is held to resources.memory and resources.cpu of its deploy.yaml, and the usage shown for a replica is not its own. Delegate the cpu and memory cgroup controllers to the user who runs Docker, on a server with systemd (handbook: Rootless Docker)
```

The agent's log says it at every start, and the `memory` alert is not raised
on such a server: there is no limit for a replica to come close to. A
rootful daemon whose kernel offers no memory controller is reported the same
way on the deployment and in `shipwick status`; `shipwick server status`
leaves out "rootless", and `shipwick doctor` points at the kernel instead of
at delegation ("Its kernel offers Docker no cgroup controller for them;
docker info on the server says which"). No such server was at hand to run it
on.

**The address of a client.** Rootless Docker's default port forwarding
hands every connection to the proxy from one address, the gateway of the
proxy's network: `172.18.0.1` for a request that came from `172.17.0.11` in
the test, where a rootful daemon passed `172.17.0.11` on. Everything that
keeps a client's address therefore keeps that one: the `FROM` column of the
audit trail, and the client of the requests the proxy logs for an
application. Docker's documentation names another port
driver, `slirp4netns`, as the one that keeps the address, at a cost in
throughput. In the containers this was tested in, connections from outside
did not arrive with it, so it is not confirmed here.

**What works as on any server.** Deployments, rollouts and rollbacks; the
two networks, the names replicas carry on the second one, leaving and
joining it; health checks from the agent; published ports; volumes, backups
with their verification, restores, exports and imports; static folders;
images built by the CLI; jobs and one-off commands; the server's memory,
swap and disk in `shipwick server status`, which are the server's and not
the user's. Volumes are under the user's `~/.local/share/docker/volumes`.
After the daemon was restarted, the agent, the proxy and the applications
came back by themselves.

**Not covered.** The agent as a service of the host, as the `.deb` and
`.rpm` install it, was not run against a rootless daemon, and is not
expected to work: container networks are inside the daemon's own network
namespace, where a process of the host cannot reach a replica for its
health check. Nor was a reboot of a real server, SELinux or AppArmor in
enforcing mode.

**Tested on.** Docker 29.8.2 rootless (RootlessKit 3.1.0, Compose 5.5 and
5.6) on a 6.18 kernel with cgroup v2, in two privileged containers: the
`docker:dind-rootless` image, which has no systemd and therefore no
controllers, and Debian 12 with systemd 252 and the delegation above. Not
on a server or a virtual machine of its own. `scripts/test-rootless.sh`
runs the first of the two.

### Signing in with the company's accounts

A token is right for the CLI and for CI. For people in a browser, the agent
can leave the question of who someone is to the place that already answers
it: an OpenID Connect provider — Google Workspace, Microsoft Entra, Okta,
Keycloak, or any other. People then sign in to the dashboard there, with
whatever second factor and password rules the provider enforces, and a table
on the agent says what each of them may do. Shipwick keeps no passwords and
no list of users. Tokens keep working exactly as before, and the dashboard
still takes one.

**Turning it on.** Register Shipwick at the provider as a web application
(a *confidential* client, the authorization-code flow) with one redirect
URI, the dashboard's hostname followed by `/auth/callback`. The provider
issues a client id and a client secret; they go into `/opt/shipwick/.env`
together with the provider's issuer URL:

```bash
SHIPWICK_DASHBOARD_DOMAIN=dashboard.example.com
SHIPWICK_OIDC_ISSUER=https://accounts.example.com/realms/company
SHIPWICK_OIDC_CLIENT_ID=shipwick
SHIPWICK_OIDC_CLIENT_SECRET=…
```

```bash
cd /opt/shipwick && docker compose up -d      # the agent reads its environment at start
shipwick server status                        # Sign-in   https://accounts.example.com/realms/company
```

The issuer is the URL under which the provider publishes
`/.well-known/openid-configuration`, written exactly as the provider writes
it there. It must be `https`; plain `http` is accepted for `localhost` and
private addresses only. The agent reads the provider's endpoints and signing
keys from there and reads them again every hour, so a key the provider
rotates needs nothing done here. A provider that is down at that moment
stops sign-ins, not the agent: tokens and sessions that exist are not
affected.

| Provider | Issuer | Where to register, and what else it needs |
|---|---|---|
| Google Workspace | `https://accounts.google.com` | Google Cloud console → *APIs & Services* → *Credentials* → *Create credentials* → *OAuth client ID*, type *Web application*, with the redirect URI under *Authorized redirect URIs*. Set the consent screen's user type to *Internal* to admit your organisation only. Google's ID tokens name no groups: use rules for addresses and for your domain |
| Microsoft Entra ID | `https://login.microsoftonline.com/<tenant id>/v2.0` | *App registrations* → *New registration*, *Accounts in this organizational directory only*, redirect URI of the platform *Web*; the secret under *Certificates & secrets*. For the accounts of several tenants see [below](#accounts-of-several-microsoft-entra-tenants). For group rules add a groups claim under *Token configuration*; Entra sends each group's **object id**, so a rule reads `group:0f3c…`, and leaves the claim out for a person in more groups than fit a token — limit it to the groups assigned to the application. An account without a mail address has no `email` claim: name people by another claim, as [described below](#accounts-without-an-address) |
| Okta | `https://<your org>.okta.com` | *Applications* → *Create App Integration* → *OIDC – OpenID Connect* → *Web Application*, with the redirect URI under *Sign-in redirect URIs*. For group rules add a groups claim filter to the application's ID token (claim name `groups`) and set `SHIPWICK_OIDC_SCOPES="openid email profile groups"` |
| Keycloak | `https://<host>/realms/<realm>` | A client with *Client authentication* on and the *Standard flow*, the redirect URI under *Valid redirect URIs*. For group rules add a mapper of the type *Group Membership* to the client's dedicated scope: token claim name `groups`, *Add to ID token* on, and *Full group path* off for plain names (`developers`) or on for paths (`/developers`). An account whose e-mail address is not verified in Keycloak is refused |

Sign-in was tested against Keycloak 26, with people named by their address
and by their user name; the rows for the other three follow what those
providers document. Two more variables exist for a provider that
differs from the defaults: `SHIPWICK_OIDC_SCOPES` (`openid email profile`)
is what is asked of it, and `SHIPWICK_OIDC_GROUPS_CLAIM` (`groups`) names
the claim of the ID token that lists a person's groups.

**Who gets in, and as what.** Nobody, until a rule says so:

```bash
shipwick access grant ada@example.com --role admin
shipwick access grant group:backend --role deploy --app my-api --app worker
shipwick access grant '*@example.com' --role read
shipwick access ls                          # WHO  ROLE  APPLICATIONS  GRANTED  BY
shipwick access revoke group:backend
```

A rule gives a role — the same three a token has, and for `deploy` the same
optional limit to applications — to one address, to a group as the provider
names it, or to every address at a domain (exactly that domain, not its
subdomains). Granting again to the same address, group or domain replaces
the rule. The most specific rule that matches a person decides, and the
others are not looked at: the one for their address; else the ones for their
groups; else the one for their domain. So `*@example.com` can let the whole
company read, a group can deploy, and a rule for one address can give that
person less than their group as well as more. Of several groups the highest
role counts; where that is `deploy`, a group without a limit lifts it, and
the limits of the others add up.

Someone without a matching rule who signs in is refused with a sentence
they can forward to whoever administers the server:

```
grace@example.com signed in, and no rule on this server gives that address a role. An admin grants one with: shipwick access grant grace@example.com --role read
```

The agent takes the address from the provider's ID token, and only one the
provider does not mark as unverified. Rules are kept whether or not a
provider is configured, so the table can be prepared first. Managing it
needs `admin`.

#### Accounts without an address

A person is known to Shipwick by one name: what rules are written for, what
the audit trail and a deployment's `by` show. By default it is the `email`
claim of the ID token, and an account without one is refused. Service
accounts, administrator accounts and whole directories have none. For them
the agent reads the name from another claim:

```bash
SHIPWICK_OIDC_NAME_CLAIM=preferred_username
```

| Claim | What it holds | Worth knowing |
|---|---|---|
| `email` (default) | The account's address, brought to lowercase | Refused when the provider marks it as not verified |
| `preferred_username` | The name the person signs in with: a user name in Keycloak, usually the address in Okta and Entra | People can often change it themselves; use it where the directory is yours |
| `upn` | Entra's user principal name, `ada@corp.example` | Not in a token by default: add it as an optional claim under *Token configuration* |
| `sub` | The provider's own identifier for the account: a number, a UUID, 43 characters at Entra | Never changes and is never reassigned, and says nothing to a reader: the audit trail shows `AAAAAAAAAAAAAAAAAAAAAIkzqFVrSaSaFHy782bbtaQ` |

Any other claim that holds one string works the same way.

A name from a claim other than `email` is kept exactly as the provider
writes it, capitals included: two identifiers that differ only by case are
two people. It may hold letters, digits and `. _ % + ' @ | : = # ~ -`, at
most 254 characters, and no spaces; an account whose claim is missing or
holds anything else is refused (`name_missing`), because the name is written
into the audit trail and the log as it is. `email_verified` is looked at for
the `email` claim only: it says nothing about any other.

What `shipwick access grant` takes follows from the name:

```bash
shipwick access grant name:svc-deploy --role deploy     # exactly this name
shipwick access grant ada@corp.example --role admin     # a name that is this address
shipwick access grant '*@corp.example' --role read      # names that are addresses there
shipwick access grant group:platform --role admin       # unchanged
```

`name:` matches the name character for character and decides before every
other rule. Rules for an address and for a domain apply to names that are
addresses, without regard to case — with `upn`, and with
`preferred_username` where it is one — and to nobody when the names are
identifiers: with `sub`, write `name:` rules or use groups. The CLI says so
when a rule is granted that the claim in use cannot match, and
`shipwick server status` shows the claim. `shipwick access signout` takes
the name as `shipwick access sessions` lists it.

Changing the claim changes what everyone is called. Sessions that were
named by the old claim end with their next request, rules written for the
old names match nobody until they are rewritten, and the audit trail keeps
the old names for what was done under them. Choose the claim before the
rules.

#### Accounts of several Microsoft Entra tenants

An application registered for *Accounts in any organizational directory*
signs people in at an address that belongs to no tenant,
`https://login.microsoftonline.com/organizations/v2.0` (`common/v2.0` with
personal accounts as well). Entra issues each token in the name of the
account's own tenant, so that address has no single issuer, and its
configuration says so with a placeholder. The agent accepts it together
with the list of tenants that may sign in:

```bash
SHIPWICK_OIDC_ISSUER=https://login.microsoftonline.com/organizations/v2.0
SHIPWICK_OIDC_TENANTS=8f0d4c2e-6a1b-4c3d-9e5f-0a1b2c3d4e5f,0a1b2c3d-4e5f-4a6b-8c7d-9e8f7a6b5c4d
```

Tenants are named by their id (*Entra admin center* → *Overview* → *Tenant
ID*), separated by commas. Without the variable the agent does not start
with such an issuer. An account of another tenant is refused before the
rules are asked (`tenant_not_allowed`), and taking a tenant off the list
ends its sessions with their next request. The tenant an account signed in
from is in the detail of its `signin` entry in the audit trail.

A token is believed only if its issuer is that address with the token's own
tenant id in the placeholder's place, and the tenant is on the list; a
token whose issuer and tenant disagree is refused, whatever the list says.

Every company with a Microsoft account is a tenant, and its administrators
decide what the accounts in it are called: their addresses, their user
names. List the tenants whose administrators you would trust with your
rules. `SHIPWICK_OIDC_TENANTS=*` accepts every tenant, and is taken only
together with `SHIPWICK_OIDC_NAME_CLAIM=sub`: among all tenants the
identifier is the one name nobody can choose, so a rule `name:…` cannot be
met by an account someone named after yours. Access then rests on `name:`
rules alone, one per person: the groups an account reports are its own
tenant's to name, and with every tenant accepted the agent does not read
them.

Only the two addresses above are treated this way. A provider elsewhere
whose configuration names a different issuer than the one configured is
refused as before, placeholder or not. None of this was run against Entra
itself, which cannot be run locally: the agent was checked against Entra's
published configuration and keys, and against a provider built for the
tests that issues tokens the way Entra documents it.

**What signing in gives.** A session of ten hours: longer than a working
day, so nobody signs in twice in one, and shorter than the night between
two, so every day starts with what the provider says about the person that
day. It is not extended by use. To the agent a signed-in person is the same
kind of caller a token is, with a role and perhaps a list of applications,
so everything above about roles and limits holds unchanged, deployments name
the address in `by`, and `shipwick audit` shows the person:

```
WHEN                  WHO               ACTION    ON       RESULT   FROM          DETAIL
2026-10-03 09:14:02   ada@example.com   deploy    my-api   ok       203.0.113.9   deployment 31
2026-10-03 09:00:11   ada@example.com   signin    server   ok       203.0.113.9   role deploy, limited to my-api, expires 2026-10-03T19:00:11Z
```

Sign-ins are recorded, the refused ones too, and so is every change to the
rules.

**Taking access away.** A session rests on what the rules gave the person
when they signed in, and every request asks the rules again. Revoke the
rule, or change what it gives, and the sessions that rested on it end with
their next request — not when they expire — and say why; signing in again
gives what the rules give now, or nothing. What the agent cannot see is a
change at the provider: someone removed from a group there, or whose account
was disabled, keeps a session that exists until it ends, ten hours at most.
To end it now:

```bash
shipwick access sessions                    # who is signed in, as what, until when
shipwick access signout ada@example.com     # ends every session of that person
```

`signout` signs a person out and does not keep them out: while a rule covers
them and the provider lets them in, they can sign in again. Offboarding
happens at the provider; a rule for a single address is revoked here.

What Shipwick does about it:

- The client secret is read from the agent's environment, sent to the
  provider's token endpoint and nowhere else, and never logged or returned.
  The dashboard and the browser never see it.
- The sign-in is the authorization-code flow with PKCE. The code the
  provider appends to the callback is useless to anyone who reads it there:
  redeeming it takes a verifier that never left the dashboard's server-side
  cookie, and the provider redeems each code once.
- The agent believes an ID token only if one of the provider's keys signed
  it (RS256 or ES256; a token that claims to be unsigned is refused), if it
  was issued by the configured issuer for this client, is within its time
  and minutes old, and carries the one-time value of this sign-in. Each such
  value is accepted once.
- A provider whose configuration names another issuer than the configured
  one is refused. The one exception is Entra's address for several tenants,
  and there a token's issuer must be its own tenant's, the tenant one the
  operator listed.
- A name the provider reports is kept only if it is made of letters, digits
  and punctuation without spaces, at most 254 characters: it goes into the
  audit trail, the log and a deployment's `by`. A name that is not is
  refused, and not repeated in the refusal.
- The provider is only ever asked to send people back to the dashboard's
  configured hostname, never to an address taken from a request.
- Of a session the agent keeps the SHA-256, as of a token. A failed sign-in
  and a session nobody issued count towards the same limit as a wrong token.
- Rules, sessions and sign-ins stay on the server: an
  [export](#moving-to-a-new-server) takes none of them along, as it takes no
  tokens.

## 13. Development

Requirements: Docker; Go, in the version [go.mod](../go.mod) names or newer;
and for the dashboard Node with corepack, in the version
[its README](../dashboard/README.md#development) names. corepack fetches the
Yarn that the dashboard's `package.json` pins
(`npm install -g corepack && corepack enable`, once).

```bash
make dev    # = docker compose up --build
```

| | |
|---|---|
| Dashboard | http://localhost:3000 — sign in with `dev-token-do-not-use-in-production` |
| Agent API | http://localhost:9000 |
| Caddy | http://localhost:8080 · https://localhost:8443 |

Deploy something routed without touching DNS: `*.localhost` resolves to your
machine, and Caddy issues certificates for it from its own local CA.

```bash
export SHIPWICK_AGENT_TOKEN=dev-token-do-not-use-in-production
cd /tmp && shipwick init --name hello --image nginx:alpine --port 80 --domain hello.localhost
shipwick deploy
curl -k https://hello.localhost:8443
```

Tests:

```bash
make test               # unit tests: no Docker, no network, a few seconds
make test-race          # …under the race detector (needs cgo)
make test-race-docker   # …the same in a Linux container, for machines without cgo
make test-integration   # real container lifecycle against the local Docker daemon
make test-full-disk     # what a disk without room does to the agent, on an 8 MB filesystem in a container
make test-dashboard     # dashboard: typecheck, unit tests, production build
make lint
```

Without `make` (Windows), the targets are one-liners — see the [Makefile](../Makefile).
CI ([.github/workflows/ci.yml](../.github/workflows/ci.yml)) runs all of the
above except `test-full-disk`, plus `govulncheck`, `shellcheck`, image builds
and cross-compilation.

How the engine is tested is worth knowing before changing it: the deployment
engine talks to Docker and Caddy through two small interfaces, and the tests
drive it with in-memory fakes and a **synthetic clock** — the supervisor's
entire backoff schedule, twelve simulated minutes, runs in milliseconds. Every
behavior claimed in this handbook (zero-downtime switch, rollback, crash-loop
backoff, reconciliation) has a test that would fail without it; the numbers
quoted were additionally measured against a real Docker and Caddy.

Running the agent outside a container also works, including on Windows and
macOS with Docker Desktop — handy for a fast edit-run loop:

```bash
SHIPWICK_AGENT_TOKEN=dev-token-0123456789 SHIPWICK_DATA_DIR=./data go run ./agent/cmd/shipwick-agent
```

One limitation there: Docker Desktop does not route from the host to container
addresses, so applications with a `health` block cannot be deployed by a
host-process agent on macOS/Windows. Use `docker compose up` for those.

The dashboard has its own development loop, including a mock agent that needs
no Docker at all: [dashboard/README.md](../dashboard/README.md). Layout and design
notes for everything else: [docs/architecture.md](architecture.md). Before
opening a pull request: [CONTRIBUTING.md](../CONTRIBUTING.md).

## 14. Roadmap

What the current version does is this document; what changed between versions
is in the [changelog](../CHANGELOG.md); what comes next is in
[ROADMAP.md](../ROADMAP.md). [Out of scope](../ROADMAP.md#out-of-scope), for
good: scheduling across machines, building images on the server, anything that
requires an external database, queue or cache. Shipwick is for one server;
when you outgrow that, you have outgrown Shipwick, and that is fine.

