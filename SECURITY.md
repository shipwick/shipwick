# Security policy

Shipwick's agent drives Docker, and whoever drives Docker is root on the
server. As the installer sets it up, the agent reaches the daemon through a
filtered socket that refuses what the agent never asks for, but a request to
create a container passes, so an admin token is root on the server all the
same. We treat security reports accordingly.

## Reporting a vulnerability

**Please do not open a public issue.** Report privately, either way:

- Email **security@shipwick.com**
- GitHub: [Report a vulnerability](https://github.com/shipwick/shipwick/security/advisories/new)
  (private; only maintainers see it)

Helpful to include: the version (`shipwick --version`, or `shipwick server status` for the agent's),
how you run the agent (the installer, your own compose file, a bare process),
what an attacker needs to start with, and steps to reproduce. A proof of
concept is welcome but not required.

What to expect:

- an acknowledgement within 3 days;
- an assessment — whether we can reproduce it, and how severe we think it is —
  within 10 days;
- a fix released before the details are published, and credit in the release
  notes unless you prefer otherwise. We will agree the disclosure date with you.

Shipwick is maintained by volunteers and has no bug bounty.

## Supported versions

Only the latest release is supported. A security fix is released as the next
patch of the latest minor, like any other fix; nothing is backported to an
older minor. Upgrading to it is one step from any 1.x release — running the
installer again — and a minor removes or renames nothing, so there is no
reason to stay behind
([docs/handbook.md](docs/handbook.md#versions-and-compatibility)).

## What counts

The trust model is described in the [Security section of the handbook](docs/handbook.md#12-security).
In short: **the API token is equivalent to root on the server, by design**, and
Shipwick is not a multi-tenant sandbox.

Before 1.0 the code was reviewed three times against that model — the Docker
Engine API calls the agent makes, the proxy configuration it generates, the
handling of tokens, secrets and uploads — and every finding was fixed; the
changelog's 0.10.0 section lists them. The reviewers were the maintainers. A
review by someone who did not write the code is welcome, and its findings are
handled as reports below.

Vulnerabilities — we want to hear about these:

- reaching the API, or the dashboard's session, without a valid token;
- recovering the token or an application's env values from logs, API
  responses, error messages, the dashboard, or files readable by others;
- input in `deploy.yaml` or an API request that executes a command, escapes
  the fields it belongs to (proxy configuration, container names, file paths),
  or yields a privileged container, a host mount or a published host port;
- an application container that can reconfigure the proxy, reach the agent's
  data, or claim a domain served for another application;
- the CLI sending a saved token somewhere other than the agent it was saved for;
- the installer fetching or running something it did not verify;
- a file or an image that verifies as signed by this repository's release
  workflow and was not produced by it, or a way to make the installer or
  `shipwick upgrade` accept a signature that is not that workflow's
  ([how releases are signed](docs/handbook.md#12-security)).

Expected behavior — not vulnerabilities:

- a holder of a valid token running arbitrary images, reading env values of
  containers through Docker, or otherwise controlling the server;
- anyone with access to the Docker socket — the filtered one the agent holds
  included, since a request to create a container passes it — the agent's
  data directory or Caddy's admin socket doing the same; what refuses that
  request is Docker's authorization plugin, which the handbook describes and
  the installer does not set up;
- an application container reaching the agent's API in one of the three
  arrangements the handbook's Security section names as leaving it open — a
  compose file of your own without the `shipwick-control` network,
  `SHIPWICK_LISTEN_ADDR` set for the agent's container, the API's port
  published on Docker before 28 — where `shipwick doctor` and
  `open_to_applications` in `GET /server` say so;
- root on the server reading the encryption key next to the database, or env
  values through `docker inspect` (documented in the handbook's Security
  section);
- exposing port 9000 to the internet against the documentation's advice;
- an installation without cosign going by the release's checksums alone: the
  installer says so, and `SHIPWICK_REQUIRE_SIGNATURE=1` refuses instead.

If you are unsure which list something belongs to, report it privately anyway.
