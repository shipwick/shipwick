# AGENTS.md

Instructions for coding agents working in this repository. Humans: start with
[CONTRIBUTING.md](CONTRIBUTING.md); everything here applies to you as well.

## What this is

Shipwick deploys Docker applications to a single server. Three programs, and a
module for the proxy:

| Path | What | Stack |
|---|---|---|
| `agent/` | `shipwick-agent`: runs on the server, drives Docker and Caddy, REST API | Go, SQLite |
| `cli/` | `shipwick`: the command-line client | Go, Cobra |
| `dashboard/` | Web UI, talks to the agent through its own server-side proxy | Nuxt 4, TypeScript, Tailwind |
| `caddy/` | What the proxy image adds to Caddy: how it finds an application's replicas | Go, a module of its own |

What the agent and the CLI share is in `pkg/`, above all `spec` (parsing and
validating `deploy.yaml`) and `api` (the API's types); every package is listed
in [docs/architecture.md](docs/architecture.md#repository-layout). One Go
module at the root; `caddy/` is a second one, so that Caddy and what it depends
on stay out of the agent and the CLI. `agent/internal` and `cli/internal` do
not import each other.

Read before changing behavior: [docs/architecture.md](docs/architecture.md)
(how it works and why), [docs/api.md](docs/api.md) (the API contract).

## Commands

```bash
make lint               # gofmt + go vet
make test               # Go unit tests; no Docker, a few seconds
make test-race-docker   # the same under the race detector, in a container
make test-integration   # needs a Docker daemon
make test-full-disk     # what a disk without room does, on a small filesystem in a container
make test-dashboard     # yarn install, typecheck, vitest, production build
make dev                # the whole stack: dashboard :3000, agent :9000, Caddy :8080/:8443
```

Without `make` (Windows), run the one-liners from the [Makefile](Makefile).
Dashboard alone, without Docker: `cd dashboard && yarn mock` in one terminal,
`yarn dev` in another.

Run `make lint test` before you call a Go change done, `make test-dashboard` for
a dashboard change, and the race detector for anything that touches
`agent/internal/deploy` or `caddy/`. A change in `caddy/` is in the proxy only
once its image is rebuilt (`docker compose up --build`).

## Rules that are not negotiable

- **No shell.** The agent talks to the Docker Engine API through the SDK. Never
  `exec` the `docker` CLI, never build a command line, never execute or
  interpolate anything that comes from `deploy.yaml` or an API request.
- **Never log secrets.** Tokens, `Authorization` headers, request bodies and
  `env` values do not appear in logs, errors or events. API responses carry
  `spec.App.Redacted()`, never the stored spec.
- **Validate in the agent.** Whatever the CLI or the dashboard checked, the
  agent checks again; names, images, domains and health paths end up in
  container names, URLs and proxy configuration.
- **Proxy configuration is data.** It is built as Go values and marshalled to
  JSON; never assemble Caddy configuration from strings.
- **Containers are unprivileged**: never privileged, `no-new-privileges`, no
  host mounts, no published host ports unless `publish` in deploy.yaml asks
  for them, and then only what it lists.
- **No new runtime dependencies** — external database, queue, cache — and no
  new Go or npm dependency without a reason the standard library cannot answer.
- **Deployment records are immutable.** A status changes only along the
  transition table in `agent/internal/deploy/state.go` (`CanTransition`), as a
  compare-and-swap in the store. A rollback is a new record, not an edit.
- **Schema changes are migrations**: append one to the list in
  `agent/internal/store/store.go`; never edit one that has been released.
- **1.x adds, and never removes.** A key of `deploy.yaml`, a field, path or
  code of the API, a flag or command of the CLI is added — optional, with a
  default that keeps a document or a client that worked working — and never
  renamed, retyped, removed or given another meaning before 2.0. What is to go
  is marked *Deprecated* in the changelog of a minor and keeps working through
  1.x. A migration is named in the changelog under *Changed*. The rules in
  full: `CONTRIBUTING.md`, *Changes the 1.0 promise covers*.
- **Neither side assumes the other's version.** A client reads a field an
  older agent does not send as absent, never as a fact; a CLI that calls a new
  endpoint turns the older agent's `404 ENDPOINT_NOT_FOUND` into a sentence
  or a fallback; an agent answers an older CLI's requests as it always did.

## How the code is organized, and meant to stay

- **One way to start a deployment**: `Engine.start`. Deploy, redeploy and
  rollback differ only in where the spec comes from.
- **One way replicas come to exist**: `Engine.ensureReplicas`, used by
  rollouts, rollbacks and the supervisor's reconciliation alike.
- **One lock per application**, taken by user operations (which fail fast with
  `ErrBusy` against each other) and by the supervisor (which user operations
  wait for). Look at how existing operations take it before adding one.
- The engine reaches Docker and Caddy only through the `Runtime` and `Proxy`
  interfaces in `agent/internal/deploy`. Tests use the in-memory fakes
  (`agent/internal/docker/dockertest`) and drive the supervisor with a
  synthetic clock: `tick(ctx, now)` takes the time as an argument.
  **Do not add `time.Sleep` to tests**, and do not make them depend on Docker —
  that is what `integration_test.go` (build tag `integration`) is for.
- Clients wait for a deployment by polling `GET /deployments/{id}` until
  `completed_at` is set — not until the status looks final; the application
  refuses new operations until then.
- The API's error envelope is `{"error": {"code", "message", "details"}}` with
  the codes in `pkg/api`. A new failure mode gets a code, and the CLI's
  `Render` gets a sentence that tells the user what to do next.
- An API change is four changes: `pkg/api` and the handler, `docs/api.md`,
  the CLI client, and the dashboard (`app/types/api.ts` **and**
  `mock/agent.mjs`, which must keep answering like the real agent).
- A Docker Engine API call the agent did not make before is three changes:
  the call, its line in the allow-list of the `socket-proxy` service in
  `configs/compose.production.yml` (copied into `docker-compose.yml`, which a
  unit test holds identical), and its row in the handbook's table. The
  installer runs every agent behind that proxy; `scripts/test-socket-proxy.sh`
  fails when it refused the agent anything.

## Style

- Go: `gofmt`, standard library first (`net/http` routing, `log/slog`), errors
  wrapped with context and written for the person who will read them. Comments
  explain why; do not narrate what the next line does.
- User-facing text — CLI output, API messages, dashboard copy — is short,
  specific and says what to do next. Claims are derived from current state,
  not assumed ("still running 1.4.2" only if it is).
- Dashboard: Composition API with `<script setup lang="ts">`, no UI library,
  design tokens from `app/assets/css/main.css`. State-changing requests carry
  the `X-Shipwick-Request` header; the token never reaches the browser.
- Shell: POSIX `sh`, `shellcheck -s sh` clean.
- Match the code around you: its naming, its comment density, its idiom.

## Documentation

Behavior users can see is documented in [docs/handbook.md](docs/handbook.md),
the complete description; [README.md](README.md) is the short guide. Keep both
true, and write them so that a release does not make them stale: no current
version number, no count of things that grow, no list that lives elsewhere.
User-visible changes get a line under *Unreleased* in
[CHANGELOG.md](CHANGELOG.md). Measured numbers in the docs were measured; do not
invent new ones. The public documentation at shipwick.com is a separate
repository, `shipwick/website`; say so in your summary when a change makes it
out of date.

## Git

Do not commit, tag, push or open pull requests unless the maintainer explicitly
asks for it in the current task. Leave the working tree changed and say what you
did and how you verified it. Releases are cut by maintainers only:
[docs/releasing.md](docs/releasing.md).
