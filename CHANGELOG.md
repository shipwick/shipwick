# Changelog

Notable changes to Shipwick. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/). Before 1.0 a minor version could
change the API, `deploy.yaml` or the on-disk format, and the entry said so
under **Changed** with how to upgrade. From 1.0 on a patch fixes and a minor
adds; nothing is removed or renamed before 2.0, what is to go is announced
under **Deprecated** a minor before, and a release that adds to the database
names the migration under **Changed**
([docs/handbook.md](docs/handbook.md#versions-and-compatibility)).

## [Unreleased]

## [1.1.1] - 2027-01-01

A security release: upgrade by running the installer again. Nothing in
`deploy.yaml`, the API or the CLI changes.

### Security

- **Everything is built with Go 1.27.5**, whose standard library fixes six
  vulnerabilities that the agent and the CLI of 1.1.0 reach, in `net/http`
  and `encoding/json`.
- The proxy is Caddy 2.11.9 with the OpenTelemetry exporters past their
  advisories, and the dashboard's dependencies are past theirs. Four
  advisories against go-jose v3, a library Caddy brings in, have no fixed
  version yet.
- The images stand on current bases: the agent's on distroless Debian 13,
  the dashboard's on Node 26. The socket proxy is
  `wollomatic/socket-proxy:1.14.0`, which a server gets with the upgrade.

### Fixed

- The check of the Cloudflare token trusts the authorities of
  `SHIPWICK_CA_FILE`, like everything else the agent sends out. Behind a proxy
  that re-signs TLS it reported a working token as one it could not check.
- `POST /import` while a promotion runs answers `409 PROMOTION_IN_PROGRESS`,
  as the API documents, instead of `200` with an import that never began.
- The help and the error text of `shipwick traffic` name `--follow`; the `-f`
  they suggested does not exist.
- `shipwick init` writes Dockerfiles on current base images, Node 26 and
  distroless Debian 13, and installs corepack for projects on pnpm and Yarn,
  since Node's images no longer carry it. A Dockerfile that is already in
  your project is not touched.

## [1.1.0] - 2026-10-30

### Changed

- **The agent no longer holds the Docker socket.** Every installation now
  runs a fourth container, `socket-proxy` (`wollomatic/socket-proxy`, pinned
  in `compose.production.yml`), which holds `/var/run/docker.sock` and
  answers the agent the calls it makes — the list the handbook's *The Docker
  socket* has carried since 0.8 — with `403` for every other; the agent
  reaches Docker through a socket the two share and has no other way to it.
  A server gains the proxy on its next upgrade with nothing to do: the
  installer replaces `compose.yml`, as it always has. A server that had put
  the proxy in by hand, with `compose.socket-proxy.yml` as its
  `compose.override.yml`, keeps running, and the installer says to take the
  service out of the override, whose older list would hold a newer agent.
  That overlay is gone from `configs/`; its opposite,
  `configs/compose.direct-socket.yml`, gives the agent the socket itself for
  the few servers that want it. `compose.rootless.yml` now hands the proxy
  the rootless daemon's socket; `test-rootless.sh --socket-proxy` is the
  only arrangement and lost its flag. The agent says how it reaches Docker:
  `docker.socket` in `GET /server` is `"proxy"` or `"direct"` (absent from
  older agents), `shipwick server status` ends its Docker line with "behind
  the socket proxy" or "holding the Docker socket", `shipwick doctor` has a
  hint for the second, and the dashboard's server page says the same next to
  Docker's version. `SHIPWICK_SOCKET_PROXY_IMAGE` is a setting the installer
  keeps and `shipwick server configure` writes; the proxy's image is held
  against the release's `image-digests.txt` like Shipwick's own, and
  `shipwick server bundle` carries it. The packages keep the agent on the
  socket itself, as a process of the host, and say so. What it does not
  protect against: the proxy reads a request's path and its bind mounts, not
  the rest of its body, so whoever holds an admin token can still create a
  privileged container and is still root on the server; Docker's
  authorization plugin (`configs/docker-authz.rego`) is what refuses that,
  and it composes with the proxy.
- The CLI is no longer submitted to winget; the submission waited for review
  since September. On Windows the installer
  (`irm https://get.shipwick.com/windows | iex`) installs the CLI and
  `shipwick upgrade` replaces the binary it installed. `packaging/winget/`,
  with the manifests of 0.2.0 to 1.0.0, is removed, and `shipwick upgrade` no
  longer looks for a binary under winget's directories.
- CI builds the CLI and the agent on Windows on Arm (GitHub's
  `windows-11-arm` runner) on every push to `main` and before a release,
  starts them, runs the unit tests there, and runs `scripts/install.ps1`,
  which has to install the latest release and pick the arm64 build. Until
  now that build was compiled for Windows on Arm and never run on one.
- The dashboard is built with Yarn, and its dependencies are current: Nuxt
  4.6.3, Vitest 5.0.5, Vue Router 5.4.0.
- The agent, the CLI and the proxy are built with Go 1.27.3, and the proxy
  image carries Caddy 2.11.7 with the Cloudflare DNS module 0.2.4 and the
  current versions of what both depend on: `golang.org/x/net` 0.62.0 in the
  proxy, Docker's client library 0.6.2 and SQLite 3.54.1 (`modernc.org/sqlite`
  1.61.0) in the agent. Caddy 2.11.7 fixes 2.11.6's cut-off streaming
  responses: an HTTP/1.1 response to a request with a body, such as
  server-sent events opened with `POST`, ended 60 seconds after the body was
  read, and an HTTP/2 response that paused longer than a minute was reset.

### Fixed

- For a screen reader, the dashboard now names what it only showed: the
  *Logs* link of an alert says which application's logs it opens; the count of
  applications on the server's page is a link named `9 applications`, not
  `9`; the button that opens the recent requests of an application says *Show
  recent requests*; a page at the top of the tree no longer wraps its title in
  a breadcrumb landmark with nothing to navigate.
- A deployment watched on its own page is narrated step by step, as it already
  was on the application's page: each new step, and how it ended.
- Removing a volume, a secret, a certificate, a registry login, a token or a
  sign-in rule is said to a screen reader once the row is gone; before, the
  focus moved to the page and nothing was said.
- The *Deploy* button of a static application no longer explains itself as
  deploying another version of an image it does not have.
- The dashboard's sign-in page, opened afresh while already signed in — a
  bookmark, a restored tab — showed *Something went wrong* instead of the
  overview, or of the page it was told to return to.
- Building the dashboard no longer pulls the versions of `node-forge`, `undici`,
  `seroval` and `serialize-javascript` with published advisories; none of them
  was in the image.
- The proxy image no longer carries CVE-2026-111943 (`crypto/x509` of Go
  1.27.2, fixed in 1.27.3), CVE-2026-111497 (brotli 1.2.0) and CVE-2026-92392
  (curl 8.22.0) of its Alpine base, nor CVE-2026-116587 in `go-jose/v4` 4.1.5,
  a module Caddy 2.11.7 still names; the image now installs Alpine's package
  fixes when it is built, since the official Caddy image is rebuilt only when
  Caddy is released. `go-jose/v3` 3.0.5 remains, with no fixed version
  released: Caddy's built-in certificate authority (`smallstep/certificates`)
  uses it to read the keys of ACME clients, and Shipwick's configuration does
  not turn that ACME server on. The agent and the CLI, built with Go 1.27.3,
  no longer carry CVE-2026-111943 either.

## [1.0.0] - 2026-10-17

1.0.0 is a promise, not a feature. From this release on, every key of
`deploy.yaml` and `shipwick.yaml`, every path, field and code of the API
under `/api/v1`, and the format of everything in the agent's data directory
stay through 1.x; a minor adds, a patch fixes, and only 2.0 may remove what a
1.x deprecated. A CLI of any 1.x version works against an agent of any other,
and the upgrade to the latest release is one step from any 1.x. The policy
is written in [docs/handbook.md](docs/handbook.md#versions-and-compatibility),
*Versions and compatibility*; what it freezes, surface by surface, in
[docs/architecture.md](docs/architecture.md#what-10-freezes); what a change
has to carry from now on, in [CONTRIBUTING.md](CONTRIBUTING.md#changes-the-10-promise-covers).

### Changed

- The look through the proxy after a deployment accepts the proxy's answer only
  under a certificate that names the hostname asked for; the chain is still
  not verified, since on a development machine the issuer is Caddy's own
  authority and nothing is sent over the connection.

### Fixed

- The proxy image is built with `golang.org/x/net` 0.60.0, which closes five
  HTTP/2 server vulnerabilities of 0.59.0 (GO-2026-6603, -6610, -6611, -6612,
  -6617). Caddy 2.11.6 itself still names 0.59.0; the module Shipwick adds to
  it is what raises the version.
- The dashboard's lockfile takes the updates its dependency ranges already
  allowed and drops `simple-git`, which closes the `npm audit` findings that
  did not need another Nuxt; `node-forge` under Nuxt's dev server remains, as
  only a Nuxt downgrade would remove it.

## [0.10.0] - 2026-10-12

### Added

- `shipwick backups rm`, `shipwick registry logout` and `shipwick access
  revoke` ask before they act, as the other commands that remove something
  do; `--yes`/`-y` skips the question, and without a terminal it is required.
- `shipwick server status` says when the CLI and the agent are of different
  minor versions, and which of the two to upgrade.
- `shipwick server configure` and the installer accept `SHIPWICK_BACKUP_DIR`,
  which `install.sh --help` now lists; until now it had to be set in `.env`
  by hand.
- The installer retries a download from GitHub (three retries: `curl --retry 3`,
  `wget --tries=3`) before it gives up.

### Changed

- **Five fields of the API are renamed, so that the same thing has the same
  name everywhere.** A CLI of 0.9 against this agent does not fail; it reads
  the old name, finds nothing and shows what it shows for nothing:
  - `GET /applications/:name/metrics/history`: `step` (`"30s"`) → `step_seconds`
    (`30`), like `step_seconds` of the traffic history. No CLI reads it.
  - `GET /applications/:name/traffic`: a point's `t` → `at`, like a point of
    the metrics history. No CLI reads it.
  - `GET /standby`: `pull.last_export` → `pull.last_export_id`, like every other
    id. A 0.9 `shipwick standby` prints "export #0 imported …".
  - `GET /applications/:name/logs/archive` and `…/logs/search`: `deployment`
    (the deployment's number in the history) → `sequence`, the name it has on a
    deployment. A 0.9 `shipwick logs --list` names an entry "replica 2" instead
    of "#3 replica 2", and `--search` "#0 replica 2".
- A redeploy or rollback body over its 4 KB limit, and a secret, a registry
  credential, a certificate or a sign-in body over theirs, are answered `413`
  like every other body over its limit, instead of `400`; the message names
  the limit.
- `shipwick traffic --requests` follows with `--follow` only: `-f` was
  `--follow` here and `--file` everywhere else but `logs`. `shipwick audit`'s
  `--lines` is `--tail`, the name `logs` and `traffic` give it; `-n` is
  unchanged.
- `shipwick server install --context <name>` is `--name <name>`: the global
  `--context` was shadowed by it.
- `GET /applications/:name/config` writes `security` after `resources`, where
  `shipwick init` writes it.
- The build block of `deploy.yaml` refuses a key it does not know, with the
  line, as every other block does; `dockerfil: x` was dropped without a word
  and the default Dockerfile built.
- The messages of `build.dockerfile` say that it is relative to the context,
  which it is, not to deploy.yaml.
- `shipwick validate` shows a redirect's target with the application's `path`,
  as the agent routes it.
- The CLI has a sentence for `TOKEN_EXISTS` and `FOREIGN_BUCKET` that says what
  to do next.
- `shipwick server configure` names what it accepts when it refuses a setting:
  what `install.sh --help` lists, and the two hostnames.
- An import that skips an application whose image the old server could not
  write out names `shipwick backup` and `shipwick restore` for its volumes;
  it named two commands that do not exist.
- `packaging/winget/update-manifests.sh` reads a relative `SHIPWICK_CHECKSUMS`
  from where it is run, as its comment and README promised.

- **A list in an API answer is `[]` when there is nothing in it, never
  absent.** `aliases` and `redirects` of an application, `unlimited_memory`
  and `proxy.networks_missing` of `GET /server` and `unenforced_limits` of
  an application's metrics were left out when they were empty; they are
  now `[]`, like every other list. A client that read their absence as
  "none" reads the same thing; one that read it as "an older agent" can
  now tell the two apart.

- The release and CI workflows use every action at a commit, with the
  version as a comment, instead of at a tag that its owner can move.
- **The agent spends half the processor time it did on watching
  applications.** Every second the supervisor read each application's
  deployment and its replicas from the database one by one, seven
  statements per application, and parsing those statements was most of
  what a pass cost; it reads them all in one go now. Measured without
  Docker's share, on the agent's in-memory stand-ins (handbook §10, *What
  one server carries*): a pass over 100 applications of two replicas took
  10.9 ms of processor time and takes 5.0; `GET /applications` with 100
  applications cost the agent 2.4 ms and costs 1.2, `GET /server` 2.2 ms
  and 1.0. On a database with a year of daily deployments the same read
  took 5.4 ms and takes 0.56.
- The hourly pruning of resource and traffic samples goes application by
  application along the index, instead of reading every row of the week:
  with 40 replicas, 6 ms instead of 123 for an hour's rows, and 0.1 ms
  instead of 123 when there is nothing to remove.
- `GET /deployments?application=` sorts no more than the page it answers: an
  application deployed every day for a year is listed in 0.44 ms instead of
  1.3, and the lookup of its last superseded deployment in 0.1 ms instead
  of 1.3.

### Fixed

- **The authorization policy (`configs/docker-authz.rego`) refused a volume
  made of a directory of the server at `docker volume create`, but not the
  same volume asked for inline on a container's mount (`--mount
  type=volume,volume-opt=o=bind,volume-opt=device=/`), which the daemon
  creates on the way; and it refused `systempaths=unconfined` as a
  `SecurityOpt` string, which no client sends — the docker command and the
  API send it as an empty `MaskedPaths` and `ReadonlyPaths`.** Now a
  `containers/create` whose mount carries volume driver options, or whose
  `MaskedPaths` or `ReadonlyPaths` is a list, is refused;
  `scripts/test-docker-authz.sh` tries both.
- **A basic-auth username was handed to Caddy as free text and read as a
  placeholder:** `{env.HOME}` was replaced by the proxy's environment before
  the comparison, and `{env.UNSET}` made the proxy refuse the configuration,
  so the rollout failed. The username is now escaped like a header value, and
  `deploy.yaml` refuses braces in one and says why.
- **An image upload could take another application's image tag away.** An
  archive sent to `POST /applications/<a>/images` that was tagged with
  another application's image name — a `deploy` token limited to `a` could
  send one — was refused, as it should be, but Docker had already moved the
  tag to the uploaded image when it was loaded, and the refusal untagged it:
  the other application's image was left without its name, and its next
  redeploy, rollback or replica recreation failed with "is not on this
  server". The images of the proxy and of the agent could be untagged the
  same way. The agent now notes which image every tag names before it loads
  an archive and, when it refuses what arrived, points each tag the load
  moved back at the image it named and removes the uploaded image by its ID.
  Behind the socket proxy this is one more call, `POST /images/<id>/tag`;
  take the `compose.socket-proxy.yml` of this version.
- **The Splunk logging token was stored and returned in clear.**
  `logging.options.splunk-token` is a credential, and it was the one in
  `deploy.yaml` that was not treated as one: every token that could read an
  application saw it in `GET /applications/<name>` and in the deployment's
  record, and it sat unencrypted in the agent's database file. It is now
  masked as `********` wherever a configuration is handed out, encrypted at
  rest like an `env` value, may be written as `${NAME}` and filled in from
  the stored secrets like an `env` value, and the mask is refused as a value
  as it is elsewhere. A deployment recorded before this release still holds
  the token in clear until the application is deployed again: run
  `shipwick deploy` (or `shipwick redeploy`) once for each application that
  ships logs to Splunk, and rotate the token if it may have been read.
- **A `deploy` token limited to one application could run another
  application's locally built image.** `image: shipwick.local/<other>:<tag>`
  in `deploy.yaml`, or the same image given to `redeploy`, started the image
  another application's project had sent to the server, with this
  application's environment. An image under `shipwick.local` must now be the
  application's own; the refusal names the application it belongs to.
- **The installer compares the images it pulls with the release's digests.**
  A networked install or upgrade pulled the release's tags and ran what the
  registry served under them; the release's signed `image-digests.txt` was
  held only against a bundle's images. Now, after the pull, each image's
  digest is compared with that file: an image that is not the release's is
  removed again, the compose file that ran is put back and the installer
  stops with the installation as it was. Images of your own, named in `.env`,
  are not compared, and the output says so. Releases before 0.7.0 published
  no digests: the installer says so and goes on, or stops under
  `SHIPWICK_REQUIRE_SIGNATURE=1`.
- **The installer resolves `latest` to a release before it downloads
  anything.** Every file was fetched through GitHub's `latest` redirect
  separately, and the signature was accepted from any release's tag — so two
  files could come from two releases, and an older, signed release's files
  put in the latest one's place would have verified. `latest` is now one
  lookup, and everything is fetched and verified as that release's, as
  `install.ps1` and `shipwick upgrade` already did.
- **The CLI no longer follows a redirect from the agent's URL.** Go sends the
  `Authorization` header along to the same host on any port or scheme, so a
  proxy in front of the agent could have sent the token on over plain HTTP.
  A redirect is now an error that names where it pointed and says that the
  token was not sent there.
- The API's and the dashboard's hostnames answer with
  `Strict-Transport-Security: max-age=31536000`, so a browser that has seen
  them once does not ask over plain HTTP first. An application's hostnames
  are its own to set, through `proxy.headers`.
- A header value or redirect target with a `\}` in it reached the client
  without the backslash: the proxy drops it as it does the one in `\{`. Both
  braces are now escaped for the proxy.

## [0.9.1] - 2026-10-11

### Fixed

- **`shipwick server install`, run again to upgrade, kept the server's
  hostnames.** Run without `--agent-domain` and `--dashboard-domain` it sent
  both to the installer empty, and an empty setting in the environment hid
  the values of the server's `.env` from Docker Compose: the agent came up
  without its hostnames and took the API's and the dashboard's routes out of
  the proxy, and the context on the machine that ran it was moved to the
  tunnel's address without its token. The hostnames are now read from the
  server's `.env` when the flags are not given, a setting that was not given
  is not sent, the installer ignores an empty one, and a run that learned no
  hostname leaves the context alone. A hostname that resolves to Cloudflare's
  proxy is no longer probed from the laptop or asked for as a DNS-only record.
  Until then: `cd /opt/shipwick && docker compose up -d` on the server puts
  the routes back, and `shipwick login` the context.

## [0.9.0] - 2026-10-11

### Added

- **`shipwick server configure <user@host> KEY=value …`** changes the
  agent's settings in `/opt/shipwick/.env` over SSH, from your machine: each
  `KEY=value` sets or replaces its line, `KEY=` or `--unset KEY` removes it,
  then `docker compose up -d` runs on the server and the agent is waited for
  as the installer waits. Names must be settings the agent reads, values
  pass the installer's checks in the installer's words, and they travel to
  the server as data on a fixed script's standard input — never as part of
  a command, never printed. The file keeps its mode; the token in it is not
  touched. The command ends with what changed, by name, and is quiet about
  a restart when nothing would change.
- `shipwick server install` says what an ssh failure means and what to do:
  a server that does not know the key ssh offered — the key's file and
  fingerprint are named, from one more run of ssh with `-v`, with the three
  ways to put a key on a server nothing of yours gets into (select it when
  the server is created, the provider's console or rescue system, the
  provider's key install), and `ssh-copy-id` where the server also takes a
  password; a host key that changed, with the `ssh-keygen -R` line; a
  connection refused (SSH still starting, or on another port); a connection
  that times out (wrong address, another port, or a firewall that admits
  SSH from certain addresses only); a name that does not resolve.
- After the installer has finished, `shipwick server install` probes ports
  80 and 443 at the server's address from where it runs and says what it
  found: open, refused (nothing listens), or silent — which on a server
  that was just created is the provider's firewall (Hetzner Cloud Firewall,
  an AWS security group, …) and the ports to open there, 80 and 443 TCP and
  443 UDP, before any certificate can be obtained.
- The installer's summary and `shipwick server install` say how to sign in
  to the dashboard: with a token of its own, `shipwick token create
  dashboard --role admin`, and not the root token from `.env`.
- The handbook's *Preparing a server* begins with what has to be right at
  the provider before the first command: the SSH key selected when the
  server is created, and a firewall in front of the server that admits 80
  and 443 TCP and 443 UDP.
- **Dashboard: secrets have a scope.** The Secrets page shows whether a
  secret is the server's or one application's, stores one for either, and
  says when a value holds a character a URL cannot carry as it is.
- **Dashboard: the look through the proxy after a deployment** is shown on
  the deployment's page and, while that deployment runs, on the
  application's overview: a redirect loop as a warning, an answer as a line.
- **Dashboard: the server's page says what the agent found.** The proxy's
  missing networks with the command that puts it back, the kernel's table of
  neighbours next to the count of containers, and the Cloudflare token's
  check with *Check again*.
- **Dashboard: a certificate that cannot be obtained or renewed says why**,
  in the proxy's words, under its hostname.

### Changed

- `shipwick doctor` tells a port that times out from one that refuses, and
  names the provider's firewall for the timeout. When the agent itself does
  not answer, it tells a timeout (ten seconds, with the same firewall
  sentence) from a refusal (nothing listens) from a TLS handshake that
  failed (no certificate for the hostname yet, and where Caddy says why),
  instead of "cannot be reached … Is it running?" for all three.
- **A redirect loop is caught after the deployment.** An application that
  sends its domain to `www` while `redirects` sends `www` back passed every
  check and served nobody. Once a deployment is complete, the agent asks the
  application its own hostname once through the proxy and records what it
  found as a `probe` event; a redirect to a hostname of `redirects` is a
  warning that says what to swap, printed by `shipwick deploy` under its
  summary and shown by `shipwick status`. `shipwick doctor` makes the same
  judgement from outside.
- **The proxy's networks are checked.** A proxy container that came back on
  some of its three networks after a refused start serves some applications
  and not others; the agent now says which networks are missing — in its
  log, in `GET /server` (`proxy.networks_missing`), in `shipwick server
  status` and in `shipwick doctor`, with the command that makes the
  container again.
- **A server near the kernel's table of neighbours is said.** `GET /server`
  carries `kernel_limits.neighbour_table` where the agent can read
  `net.ipv4.neigh.default.gc_thresh3` (as a process of the host; a container
  cannot see it), and `shipwick doctor` warns from a quarter of the table
  on. The handbook's *Preparing a server* names the setting.
- The handbook's *Who can reach the API* says what was measured: on Docker
  before 28 no arrangement keeps a published API port off the application
  network, so the installer publishes none and the development compose file
  says that its port is open to applications there by design.
- **Secrets of one application.** `shipwick secret set NAME --app api`
  stores a secret that only `api`'s `${NAME}` resolves to, before a
  server-wide secret of the same name; without `--app` the secret is the
  server's, which every application without one of its own falls back to, as
  every secret was before. Two applications can each have a
  `DATABASE_PASSWORD`, and one registry token can serve them all. `secret ls`
  shows the scope of each; `secret rm NAME` removes the server's and says
  which applications keep their own, `secret rm NAME --app api` removes
  `api`'s. The deployment's references record which scope answered, so a
  rollback and `shipwick config` behave as they did. The API carries the
  scope as `application` in the body of `PUT /secrets/:name`, as a query
  parameter of `DELETE /secrets/:name` and in every entry of `GET /secrets`;
  an older CLI keeps working against the new agent, and the new CLI says in
  words when an agent before 0.9 keeps no secrets per application. The
  database upgrade (migration 22) keeps every existing secret as the
  server's.
- `shipwick secret set` warns, and stores the value all the same, when it
  holds `@`, `:`, `/`, `?`, `#`, `%` or whitespace — the characters a URL
  cannot carry unescaped, which break a connection string the secret is
  written into. The warning names the characters, never the value; the
  handbook says which characters are safe and how to make a password that
  is.
- **Docker's authorization plugin as a boundary.** `configs/docker-authz.rego`
  is a policy for opa-docker-authz that refuses, for every client of the
  daemon, what the socket proxy lets through: a privileged container, a
  directory of the server mounted, the server's namespaces, capabilities
  beyond Docker's default set, devices, a privileged `exec`, a volume made of
  a directory, Swarm and plugins — and a request whose body the plugin was
  not given, which is how a privileged container got past the plugin alone.
  `scripts/test-docker-authz.sh` installs the plugin in a daemon of its own,
  runs everything an installation does through it and tries each refusal.
  The handbook's *Less than the whole socket* says how to install it, what
  it adds and what it costs.
- `scripts/test-package.sh` installs the `.deb` and the `.rpm` built from the
  checkout on Debian and Rocky Linux, in a Docker daemon of their own, starts
  the agent with the unit's environment and the proxy from the package's
  compose file, and runs everything an installation does through them. The
  handbook's *Installation from a package* says what SELinux enforcing is
  expected to deny and what to do about it, as reasoned and not run.
- **An export names the keys it uses**, and an agent that does not know one
  of them refuses the import before anything is taken in, naming the key and
  the version that wrote the export, instead of deploying the application
  without it. Every export written before 0.9 is still read. An agent older
  than 0.9 keeps dropping what it does not know; the handbook says what each
  loses.
- **The Cloudflare token is checked.** With `SHIPWICK_CLOUDFLARE_API_TOKEN`
  set, the agent verifies when it starts — and `shipwick doctor` on request —
  that Cloudflare accepts the token from the address the server really calls
  from, which zones it sees, and that it can create a DNS record in each
  (a TXT record of its own, removed at once: the only sure test of *Zone →
  DNS → Edit*). The result is one line in the agent's log, `cloudflare` in
  `GET /server`, and lines in `doctor` that say what to change: the IP filter
  that must name the server's IPv6 address, the *DNS → Edit* permission that
  *DNS Settings*, *DNS Firewall* and *DNS Views* are not, the zone a hostname
  is served from and the token does not see. The installer prints them once
  the agent is up. API: `POST /server/cloudflare/verify` (admin, at most once
  a minute, recorded as `cloudflare.verify`); two new codes,
  `CLOUDFLARE_NOT_CONFIGURED` and `CLOUDFLARE_CHECKED_RECENTLY`.
- **A certificate that cannot be obtained says why.** The agent reads the
  proxy's own log, as it reads its access log, and the last failure for each
  hostname — which challenge, what the authority answered — is in `shipwick
  status` next to *being obtained*, in the application's events once per
  reason, in `GET /applications/:name` (`certificates[].failure`) and in
  `shipwick doctor` as a problem: *Let's Encrypt could not connect to the
  server on port 443 (tls-alpn-01): a firewall in front of it?*, *the DNS
  record for the challenge could not be created: the token cannot edit DNS
  records of example.com: it needs Zone → DNS → Edit*. A renewal that fails
  while the certificate still serves is said the same way.
- Handbook §11, *Behind Cloudflare only*: a server whose firewall admits
  Cloudflare's addresses alone — what it takes, what `doctor` can and cannot
  see from outside, and what does not pass through Cloudflare's proxy.
- `shipwick doctor` behind Cloudflare's proxy says `Behind Cloudflare only:
  ports and record targets are not checked from outside` in place of `The
  server's own address is not known behind Cloudflare's proxy: …`.
- **Dashboard: a followed log that is cut, or ended by an agent restarting
  for an upgrade, is taken up where it stopped**, without a line lost or
  repeated; a stream with no line and no sign of life for 45 seconds is
  marked stale.
- **Dashboard: the configuration editor names the values it masks** from the
  deployment on, next to the document, before the deployment is sent.

### Fixed

- **A supervision pass asks Docker for its containers once**, whatever the
  number of applications; it asked three times a second and once more for
  every application, which from about a hundred applications on two
  processors no longer fit in its second. Measured at 2 CPUs and 4 GB
  (`scripts/measure-limits.sh apps`), the server idled at 57% of one
  processor with 50 applications of two replicas and at 103% with 100; it
  idles at 14% and 29%. A replica the list predates is asked about by ID
  before anything is concluded.
- **Hostnames are looked up eight at a time**, each under its own three-second
  bound, instead of one after the other in the path of every rollout and of
  the supervisor's pass: with a resolver that took 180 ms and 200 hostnames, a
  rolling deployment took 57 s. A hostname that is being served still stays
  when the resolver is silent.
- **The CLI installs on Windows with one line**, `irm
  https://get.shipwick.com/windows | iex`, the counterpart of the Unix
  installer: it downloads the release's build for the machine (x64 or
  Arm64), verifies it against the release's `checksums.txt` — and the
  checksums against the release's signature where cosign is installed — puts
  it in `%LOCALAPPDATA%\Programs\shipwick` and adds that directory to your
  `PATH`, once. `SHIPWICK_VERSION` picks a release; run from a file,
  `-Version` and `-Destination` do. `scripts/install.ps1` is a file of every
  release from now on. Downloading the `.exe` and putting it on the `PATH`
  by hand was the way until now.
- `shipwick upgrade --version <tag>` installs exactly that release, a
  pre-release included, in place of whatever runs now, with the same checksum
  and signature verification: the way to try a release candidate, and the
  way back from one. The server is then compared with that release. A
  pre-release ahead of the latest release counts as current afterwards:
  `upgrade --check` and `doctor` no longer offer the release it precedes.
- A `shipwick` built past a tag (`shipwick --version` reads
  `v0.8.1-3-gabcdef`, as `git describe` names it) was taken for a pre-release
  of that tag: `doctor` said that `v0.8.1` was available and `upgrade` would
  have replaced the build with it. Such a build is a development build, and
  `doctor` says so now, the way `upgrade` does; an agent built the same way
  no longer reports the release it was built past as an update. `doctor` and
  `upgrade` also say "ahead of the latest release" instead of "the latest
  release" for a version newer than the one GitHub calls latest.
- The handbook, the installer and `shipwick upgrade` said that cosign 2.4
  reads the release's signature. It does not: cosign 2.4.1 answers "bundle
  does not contain cert for verification" to the bundle the release workflow
  writes; 2.5.0 and later read it. The texts say 2.5 now.
- **A followed log survives a proxy's idle limit.** `shipwick logs -f`
  through Cloudflare's proxy ended after a minute of a quiet application with
  `log stream interrupted: stream error: INTERNAL_ERROR`: Cloudflare closes a
  response that has carried no bytes for 100 seconds. The agent now writes a
  heartbeat line, `{"heartbeat":true,"time":…}`, into a followed log every 20
  seconds it carries nothing else (`GET …/logs?follow=true`; the dashboard
  already ignores it, a CLI before 0.9 prints an empty line for it). And the
  CLI takes a lost stream up where it left off: the follow endpoint accepts
  `since=<RFC 3339>` and begins with every line from that time, its answer
  says so with `X-Shipwick-Log-Since`, and `logs -f` reconnects after a
  second with the time of the last line or heartbeat it saw, prints nothing
  twice, says `Reconnected; nothing was missed.` on standard error (or which
  minutes may be missing, against an older agent), gives up after five
  losses in a row that brought nothing, and still ends at once on Ctrl-C. A
  stream the agent ends now says why in a last line — `{"end":"containers"}`
  after a deployment, `{"end":"shutdown"}` before a restart — so that
  `logs -f` follows the agent through a restart or an upgrade instead of
  stopping with "the containers were stopped or replaced".

## [0.8.1] - 2026-10-11

### Fixed

- **Built with Go 1.27.2**, which fixes nine vulnerabilities in the standard
  library's HTTP server and client and in TLS (GO-2026-6603 to GO-2026-6617)
  that the agent, the CLI and the proxy of 0.8.0 were built with. The proxy's
  Dockerfile names the Go it is compiled with from now on, so that the proxy
  moves with the agent instead of with its builder image.
- The dashboard's dependencies `shell-quote` (used by Nuxt's development
  tools only) and `source-map-js` moved past their advisories.

## [0.8.0] - 2026-10-04

### Added

- **The limits of one server, measured.** The handbook's *What one server
  carries* (§10) has how many applications and requests a second a server of
  2 CPUs and 4 GB carried, what each costs in memory and processor, how the
  database grows in a year, how long a backup and a restore of 100 MB to 5 GB
  took, what gave out first, and at which point one server is the wrong
  tool. `scripts/measure-limits.sh` produces the numbers again, on any
  machine with Docker.
- `shipwick doctor` names the running applications that have no memory limit
  and says when the server has no swap: the two things that let one
  application take the others down. `shipwick server status` and the
  dashboard show the swap next to the memory; `GET /server` has
  `swap_bytes` and `unlimited_memory`. Shipwick reports both and changes
  neither.
- **One application out of a `shipwick.yaml`**: `shipwick deploy api` deploys
  the named application of the file and nothing else, `shipwick deploy api
  web` those two. `after` still orders the named ones; an application that
  is left out is not waited for and is assumed to be running, which the
  output says in one line. `--image` applies when exactly one is named, so a
  pipeline that built one image deploys it with `shipwick deploy api --image
  …`. A name the file does not have is an error that lists the ones it has; a
  name next to a `deploy.yaml` is an error that says why. `shipwick validate`
  takes the same names.
- **`security` in `deploy.yaml`: containers locked down further, per
  application.** `read_only: true` makes the root filesystem read-only, with
  `tmpfs` for the directories that still have to be written (in memory, 64 MB
  each unless `size` says otherwise, `noexec`); `capabilities: none`, or a
  list of the ones to keep out of Docker's default set, drops the rest;
  `non_root: true` refuses to start a container that would run as root — the
  user from `user` or from the image has to be a numeric id other than 0 —
  and fails the deployment before anything is created, with what to set.
  Every key takes away and none adds. The block holds for every container of
  the application: replicas, `pre_deploy`, jobs, `shipwick run`,
  `backups.before_in: container` and backup verification. The handbook has
  the capabilities nginx, Node, PostgreSQL and Redis need, as tried.
  `shipwick validate` shows the block, `shipwick init` writes it as a
  commented example, and the `spec` in API responses carries it. An agent
  older than this release refuses a `deploy.yaml` with the block, as it
  always refused keys it does not know; `shipwick deploy` now says that the
  server is older than the file and how to upgrade it.
- **Releases are signed.** The workflow that publishes a release signs its
  `checksums.txt` — and through it every binary, package, the compose file,
  the installer and the digests of the images — and each image by digest,
  with a certificate issued to that workflow at that tag: no key is stored
  anywhere. The signature is a file of the release,
  `checksums.txt.sigstore.json`. Provenance attestations for the files and
  the images are recorded at GitHub. The handbook's Security section has the
  `cosign` and `gh attestation` commands, with the identity they must match.
- The installer, `shipwick upgrade` and `shipwick server bundle` verify that
  signature when cosign (2.4 or later) is installed, and stop if it is not
  the release workflow's. Without cosign they say that the signature was not
  checked and go by the checksums, as before. `SHIPWICK_REQUIRE_SIGNATURE=1`
  makes the installer refuse anything short of a verified signature. A bundle
  carries the signature of its release.
- A bill of materials for everything a release ships, in SPDX: a
  `.spdx.json` next to each CLI binary and for the agent in the packages,
  read from the binary, and one for each platform of each image, attached to
  the image.
- **When things break**, a section of the handbook: a full disk, a Docker
  daemon that does not answer, an image pull that stalls or is cut, an agent
  killed in the middle of a deployment, a proxy that cannot be reached, a
  server that reboots — for each, what you see, what Shipwick does by itself
  and what is yours to do. Every entry was produced, and each has a test
  that produces it again.
- The `docker` alert: a Docker daemon that has not answered for 30 seconds
  is reported on the webhook and in `shipwick_alerts`, and cleared by its
  first answer.
- `507 DISK_FULL`: a deployment, an uploaded folder or an image the server's
  disk has no room for is refused with that code, and `shipwick` says what
  to free.
- `make test-full-disk` runs the tests of a disk without room on an 8 MB
  filesystem in a container.
- **The agent behind a socket proxy.** `configs/compose.socket-proxy.yml`
  puts `wollomatic/socket-proxy` between the agent and Docker, with a list
  of exactly the Engine API calls the agent makes and every bind mount
  refused. It narrows what a fault in the agent can reach; it does not stop
  whoever takes the agent over from creating a privileged container, and
  the handbook says so (*Less than the whole socket*).
  `scripts/test-socket-proxy.sh` runs every operation through it in a
  daemon of its own.
- **Rootless Docker.** `configs/compose.rootless.yml` runs Shipwick on a
  daemon that is an ordinary user of the server. The handbook has what the
  server needs — ports 80 and 443, cgroup delegation, lingering — and what
  differs: every client reaches the proxy from one address.
  `scripts/test-rootless.sh` runs it.
- **Limits that are not enforced are said to be.** A Docker daemon without
  the cgroup controllers, as rootless Docker is without delegation, accepts
  `resources.cpu` and `resources.memory` and applies neither, silently. The
  deployment now says so, `shipwick status` says it next to the limits,
  `shipwick server status` next to the Docker version and `shipwick doctor`
  with what to change; `GET /server` has `docker: {rootless,
  unenforced_limits}` and an application's metrics `unenforced_limits`. The
  `memory` alert is not raised about a limit nothing applies.

### Changed

- The proxy image has a part of Shipwick's own besides the Cloudflare module
  (`caddy/` in the repository), and the agent's configuration names it. An
  agent of this version in front of a proxy without it — the proxy of an
  older release, the official Caddy image, an image of your own — still
  serves, the way it did before; `shipwick doctor`, the dashboard and
  `proxy.plain_lookups` in `GET /server` say so. An image of your own is
  built from `Dockerfile.caddy`.
- **Going back to an older release**: the installer removes the configuration
  the proxy saved when the older proxy cannot read it, and the agent loads
  the routes again within seconds. Without the installer, remove
  `/config/caddy/autosave.json` from the proxy's `caddy-config` volume
  before the older proxy starts; it does not start otherwise. The handbook has
  the command.
- **The dashboard's tooltips no longer need a mouse.** What they say — the
  date and time behind "3m ago", why a button cannot be used — shows on
  keyboard focus and on a tap, goes away with Escape, and is announced as
  the element's description. A button that is off for a reason can be
  reached with Tab; a few explanations that stood in tooltips are on the
  page now. Checked in Chrome with the keyboard and with touch emulation;
  still not used with a screen reader.
- **`shipwick config` gives back the values that were written in the file.**
  It returned every `env` value that was not a reference to a stored secret
  as `"********"`, a log level as much as a password, because the agent
  cannot tell them apart. `shipwick deploy` can: it now tells the agent which
  values stood in the file as it sent them (`?plain=` on a deployment), the
  agent keeps that with the deployment, and those values come back as they
  are — from `shipwick config`, `GET /applications/:name/config` (with a new
  `plain` list) and the dashboard's editor. A value the CLI filled in from
  the environment or `--env-file` is masked as before, and so is every value
  of an application until it is deployed again by this version of both. What
  is written in `deploy.yaml` in plain sight is therefore readable by whoever
  may deploy the application; a password belongs in `${NAME}`.
- The integration tests run against Docker 20.10, 26.1, 28 and 29 and on
  Ubuntu 22.04 as well as 24.04, each on amd64 and arm64, and the installer
  is run on Debian 12 and 13, Ubuntu 22.04, 24.04 and 26.04, Rocky Linux 8,
  9 and 10, Fedora and Alpine, on both architectures, before a release and
  on every change to `main`.
- **Upgrading from any release since 0.1.0 is running the installer, and
  nothing else.** Every release was installed as it was released, given
  applications, a volume with data, secrets, tokens, jobs and backups as far
  as it had them, and upgraded to this version: the applications' containers
  are not touched, and requests go unanswered for the two to three seconds
  in which the proxy's container is replaced. The handbook has *Upgrading*
  (§4): what happens from each release, what it costs, and the way back.
  `scripts/test-upgrade.sh` walks one release; CI walks the last two.
- **Applications no longer reach the agent's API.** The agent shares the
  `shipwick` network with the applications, to probe them, and listened
  there: any application's container could reach port 9000 and try tokens.
  The API now has a network of its own, `shipwick-control`, for the agent,
  the proxy and the dashboard; the agent listens there and on loopback only,
  and a request that comes from an application's container all the same is
  answered `403 APPLICATION_CALLER` before its token is looked at. Running
  the installer again sets this up with the applications left running. The
  dashboard is no longer reachable from application containers either. An
  application that calls the API on purpose does so at the API's hostname.
- What stays open says so: with a compose file of your own that has no
  `shipwick-control` network, with `SHIPWICK_LISTEN_ADDR` set for the agent's
  container, or with the API's port published on Docker before 28, the agent
  listens as it did, refuses the containers it manages by their address
  only, and `shipwick doctor`, the agent's log and `open_to_applications` in
  `GET /server` report it. The handbook, §12, says what to change.
- **The agent from a package**: after upgrading the package, run the compose
  command again (`docker compose --env-file /etc/shipwick/agent.env -f
  /usr/share/shipwick/compose.yml up -d`). It moves the proxy and the
  dashboard onto the control network; until then the agent refuses both. The
  proxy now reaches the agent by itself: `SHIPWICK_LISTEN_ADDR` on the Docker
  bridge is needed for the dashboard only.

### Fixed

- **One lost answer from Docker's DNS no longer holds every request.** The
  proxy looked an application's name up once a second, on behalf of whichever
  request came first and with one lock for all names. When Docker's DNS left
  a lookup unanswered — seen on a real server, with nothing being deployed —
  the requests to every application waited five seconds for the resolver to
  give up, and some ended with a `503`. The proxy now asks per application
  and in the background, and goes on with the replicas of the last answer for
  up to two seconds: a request waits a fifth of a second at most. Its log
  says when a name stopped being answered and when it was answered again.
- **A request for one application could be answered by another.** Docker
  gives the address of a container that stopped to the next one that starts,
  and for up to a second the proxy still held that address for the
  application that had it: when a replica of one application stopped — a
  crash, a deployment — just as a container of another started, and both
  listened on the same port, a request for the first could reach the second.
  Produced on purpose, it happened in four rounds of nine. An address now
  rests before a container of another application may take one: for 2.5
  seconds after a container stopped by itself, and for half a second after
  one the agent stopped, because the agent tells the proxy to forget that
  replica and waits for its answer. A deployment of one application is as
  fast as before, and several deployed at once (`shipwick.yaml`) nearly so:
  three of two replicas each took 7.3 to 7.8 seconds where one alone took
  about 6. With a proxy that is not Shipwick's image of this version every
  address rests for the 2.5 seconds, and the same three took 17.6.
- **The installer on a server with an old Compose plugin** (before 2.23.1,
  which cannot read Shipwick's compose file) replaced the compose file of a
  running installation, warned that it could not pull images, and stopped at
  Compose's own message about a property that is not allowed. It now asks
  Compose to read the new file first, and says which version is needed
  before the file in use is replaced.
- **Going back to a release whose agent cannot read the database no longer
  leaves the server without routes.** An agent refuses a database a newer
  release has added to. The installer of the older release replaced the
  proxy, started that agent and waited; the agent was restarted forever,
  nothing loaded the routes, and every hostname went unanswered until
  someone installed the newer release again. The installer now sees the
  refusal, starts the release that ran before, and says why and what going
  back takes. Produced on purpose twice, requests failed for five and for
  seven seconds while the proxy was replaced and replaced again.
- **A deployment that failed while the disk was full never ended.** When the
  agent's database could not be written, neither could the failure nor
  `completed_at`: `shipwick deploy` waited for a record that stayed in
  flight, and the next start of the agent took it for an interrupted
  deployment and ran it again — over whatever had been deployed since. The
  end of a deployment is now kept and written as soon as the database takes
  writes, and a deployment that is not the application's latest is never
  resumed.
- **A Docker daemon that took a question and never answered it stopped the
  agent without a word.** The supervisor waited with an application's lock
  in its hand, `shipwick status` waited with it, and a deployment was told
  that another operation was in progress. Questions about containers are now
  given 15 seconds; the supervisor asks one before each pass and skips the
  pass when it goes unanswered, and requests are answered
  `503 RUNTIME_UNAVAILABLE` with the cause — as they are now for a daemon
  that is not running, which used to be a `500`.
- An agent that started while Docker did not answer marked a deployment it
  could have resumed as failed. It now stops, and the start that finds
  Docker answering resumes the deployment.
- A static folder that did not fit on the server's disk was refused as
  "not a tar archive". It is refused as `DISK_FULL`.
- Deleting a static application no longer asks Docker to remove an image
  without a name. Docker answered with a `404` nobody saw; a socket proxy in
  front of it logs the request as refused.
- **A resolver that did not answer took hostnames that were being served
  out of the proxy.** The agent asks every 30 seconds whether a hostname
  still points at the server, and read a lookup that timed out like a record
  that had been removed: the hostname left the proxy and came back ten
  seconds later at the earliest. Only an answer takes a served hostname out
  now; without one it stays and is asked about again.

## [0.7.0] - 2026-10-04

### Added

- **Output that outlives its container.** The agent keeps the last lines of
  every container whose run ends — a replica that crashed, was killed for
  memory, was restarted for its health check, stopped or replaced by a
  deployment, the replicas of a deployment that failed, and the runs of jobs,
  pre-deploy commands and `shipwick run` — with what it is the output of, why
  it ended and its exit code. A replica's run keeps 2,000 lines (1 MB), a run
  of a job 10,000 (4 MB); a crash loop leaves one entry per attempt, and no
  line is kept twice.
- `shipwick logs --previous` (`-p`) shows the output of the last container
  that ended, which is the question after a crash; `--list` and `--id` show
  what is kept and one entry of it, `--run <id>` the output of a run.
  `--search TEXT`, `--since`, `--until`, `--deployment <#>` and `--replica`
  show lines of the kept output and of the running containers together.
  `shipwick status` ends with the exact command when a replica died or a
  deployment failed, and `shipwick server status` shows what the archive
  holds.
- `GET /applications/:name/logs/archive`, `…/logs/archive/:id` and
  `…/logs/search` (role `read`); `GET /server` → `log_archive`.
- `SHIPWICK_LOG_RETENTION_DAYS` (14) and `SHIPWICK_LOG_RETENTION_SIZE` (1gb;
  `0` keeps nothing) bound the archive. Over its size the application that
  holds the most loses its oldest entries; while the disk is as full as its
  alert's threshold the archive does not grow. It is removed with its
  application by `shipwick delete`, and is in neither the backup of the
  agent's state nor an export.
- `shipwick config <app> [-o file]` and `GET /applications/:name/config`
  (deploy) give back the `deploy.yaml` of what an application runs. A secret
  value that was written as a reference to a secret on the server —
  `postgres://app:${DB_PASSWORD}@db:5432/app` — is that reference again: the
  agent now remembers it with each deployment, through redeploys, rollbacks,
  key rotations, exports and imports. Any other env value or basic-auth
  password is shown as `"********"` and listed, never returned. Deployments
  made before this release have no references to give back: their secret
  values are all shown as masks until the application is deployed again from
  its file.
- `POST /applications` and `POST /validate` take a deploy.yaml and act on the
  application the document names, for a client that has a document and no
  name. A token limited to applications is checked against that name, and
  the audit trail records it. `POST /applications/:name/deploy` and
  `…/validate` are unchanged.
- `backups.before_in: container` runs `backups.before` in a container of its
  own beside the replica — same image, environment and volumes, the replica
  as `localhost` — and ends it at `backups.before_timeout`. The default,
  `replica`, is unchanged: the command runs inside the replica and cannot be
  ended there. A command that reaches the application through a socket
  outside its volumes, as `pg_dump` and `mysqldump` do by default, needs a
  host (`-h localhost`) to run in the container.
- `shipwick token update <name>` changes a token without changing its value:
  `--app` replaces the applications a `deploy` token is limited to,
  `--all-apps` lifts the limit, `--expires` moves its end and `--no-expiry`
  takes it away (`PUT /tokens/:name`, admin). A token that has expired works
  again once its end is moved. The role cannot be changed, and neither can
  the root token. Each change is in the audit trail as `token.update` with
  what it was before.
- The audit trail is searched by action, outcome and kind of actor:
  `shipwick audit --action token. --action deploy --outcome refused,failed
  --actor-kind person` (`action`, `outcome` and `actor_kind` on `GET /audit`).
  An action with a dot at its end is a family: `token.`, `backup.`.
- The audit trail can be exported whole: `shipwick audit --format csv|json`,
  to standard output or `--output <file>` (`GET /audit/export`, admin,
  streamed). In CSV a cell that a spreadsheet would run as a formula is
  written as text. An export is itself recorded, as `audit.export`.
- `GET /audit` says whether older entries match (`"more"`, next to `data`),
  so a page that is exactly full no longer looks like there is another.
- `SHIPWICK_OIDC_NAME_CLAIM`: the ID token claim people are named by, for
  providers whose accounts have no address — `preferred_username`, `upn`,
  `sub` (default `email`). Rules for one such person are written
  `shipwick access grant name:<name>`; rules by address and domain apply to
  names that are addresses. `GET /server` → `sign_in.name_claim`.
- Microsoft Entra's issuers for several tenants
  (`https://login.microsoftonline.com/organizations/v2.0`, `common/v2.0`)
  are accepted together with `SHIPWICK_OIDC_TENANTS`, the tenant ids that
  may sign in. A token is believed only if its issuer is its own tenant's;
  `*` admits every tenant and requires `SHIPWICK_OIDC_NAME_CLAIM=sub`.
- The handbook says how to keep a credential for Amazon ECR and Google
  Artifact Registry current with `shipwick registry login`.
- **A bundle whose images are proven.** A release publishes
  `image-digests.txt`, listed in its `checksums.txt`: the digests of its three
  images as the registry holds them, per platform. `shipwick server bundle`
  checks the archive of images against them before it writes the bundle, and
  the installer checks what `docker load` made of the archive before it
  replaces anything; an image that is not the release's is refused at either
  end. A bundle made with `--no-pull`, or of a release before this one, is
  not proven, and both say so. Both print the SHA-256 of the release's
  `checksums.txt`, to compare.
- A Windows build of the CLI for Arm: `shipwick_windows_arm64.exe`.
  `shipwick upgrade` picks the build for the machine, also when the shipwick
  that runs is the x64 one, and the winget manifests list both.
- **Debian and RPM packages of the agent**, for amd64 and arm64:
  `shipwick-agent_<arch>.deb` and `.rpm` in every release. They install the
  agent as a service of the host — `/usr/bin/shipwick-agent`, a systemd unit,
  `/etc/shipwick/agent.env` with a generated token, `/var/lib/shipwick` — and
  start nothing. The reverse proxy and the dashboard stay containers, started
  from the compose file the package brings. Handbook §4, "Installation from a
  package".
- **A notice when a newer release exists.** The agent asks GitHub once a day
  which release is the latest; `GET /server` → `update` carries the answer,
  and `shipwick server status` shows it. The request says nothing about the
  server (handbook §12), goes through the agent's proxy, and fails silently
  where there is no way out. `SHIPWICK_UPDATE_CHECK=off` turns it off.
- Dashboard: an application's *Logs* tab reads the log archive. *Previous* is
  the last output of the container that ended most recently, and is what the
  tab opens on when the application is not healthy and a replica crashed, was
  killed for memory or was restarted for its health check; *Archive* lists
  what is kept and opens an entry; *Search* looks through the archive and the
  running replicas. A replica that restarted links to its last output, a
  failed deployment to the output of its replicas.
- Dashboard: *Change the configuration* opens the application's deploy.yaml
  as the agent gives it back, lists the values that have to be written again
  with a link that stores each as a secret, and deploys the result. A new
  application is deployed the same way, from a pasted document.
- Dashboard: a token is edited on the *Access* page (its applications, its
  end); the audit trail is filtered by kind of action, result and
  tokens or people, and exported as CSV or as one JSON object a line.
- Dashboard: an export is downloaded as a file with a passphrase of your own,
  and a file is imported, on the server's *Export and standby* tab. Both pass
  through the dashboard's server as they arrive: it keeps neither the file
  nor the passphrase.
- Dashboard: a notice on the server's page when a newer release exists, with
  the command that upgrades.
- **The dashboard without a mouse.** Every page and dialog works with the
  keyboard alone: the focus is visible everywhere in both themes, a dialog
  keeps it and gives it back, a button that turns busy no longer drops it,
  and following a link inside the app no longer leaves it nowhere. The theme
  and a chart's range are radio groups moved through with the arrow keys. A
  screen reader hears the page's title when the page changes, each step of a
  followed deployment, how a run, a backup or a promotion ended and when the
  data stops being live, without the clocks on the page being read out;
  tables and row actions are named, and the traffic charts have their
  numbers as a table like the others. On a touch screen controls are at
  least 44 by 44 px. Text that was too faint to read reliably is darker, and
  the edge of a field has the contrast a field needs.

### Changed

- A document that holds `"********"` as an env value or a basic-auth password
  is refused, by `deploy` and `validate` alike, with `400 INVALID_CONFIG` and
  the fields to fill in: what the API masks can no longer be deployed as a
  value by pasting it back.
- An expired token's message in the CLI names `shipwick token update` next
  to creating a new one, and `shipwick token ls` no longer says that a token
  cannot be extended.
- A session ends with its next request (`SESSION_ENDED`, reason
  `sign_in_changed`) when the agent is restarted with another
  `SHIPWICK_OIDC_NAME_CLAIM`, or without the tenant the session came from.
- `ACCESS_NOT_GRANTED` carries the person's name as `details.name`;
  `details.email` holds the same and stays for older clients.

### Fixed

- Tables in the dashboard become cards by the width of the page's column
  instead of the window's. At tablet widths, beside the sidebar, the wide
  ones used to run out of their panel, and the page scrolled sideways.

## [0.6.0] - 2026-10-04

### Added

- A `deploy` token can be limited to applications: `shipwick token create ci
  --role deploy --app my-api --app web`. It deploys, stops, starts and runs
  commands in those, reads everything, and is refused anything else with
  `403 TOKEN_LIMITED` and a message that names its applications.
- Tokens can expire: `--expires 90d`, `12h` or a date. An expired token is
  refused with `401 TOKEN_EXPIRED` and a message that says when it expired;
  `shipwick token ls` shows each token's expiry and marks what expires within
  14 days, and `shipwick doctor` and `shipwick server status` say when the
  token they run with does. The root token does not expire.
- An audit trail: every request that changes something is recorded with the
  token, the time, the address, what it was about and how it was answered,
  refusals included. `shipwick audit [--app] [--actor] [--since] [-n]` and
  `GET /audit` (admin) read it; it is kept for a year.
- `GET /server` → `token` carries `kind`, `applications` and `expires_at`,
  so that a client knows what its token may do before it tries.
- **Signing in to the dashboard with the company's accounts.** With an OpenID
  Connect provider configured on the agent — `SHIPWICK_OIDC_ISSUER`,
  `SHIPWICK_OIDC_CLIENT_ID`, `SHIPWICK_OIDC_CLIENT_SECRET`, and optionally
  `SHIPWICK_OIDC_SCOPES` and `SHIPWICK_OIDC_GROUPS_CLAIM` — a person signs in
  at Google Workspace, Microsoft Entra, Okta, Keycloak or any other such
  provider, and a table on the agent says what they may do: `shipwick access
  grant ada@example.com --role admin`, `group:backend --role deploy --app
  my-api`, `'*@example.com' --role read`; `shipwick access ls`, `revoke`,
  `sessions` and `signout`. The most specific rule decides — address, then
  groups, then domain — and nobody without one gets in. A session lasts ten
  hours, is the same kind of caller a token is (`kind: "user"` in
  `GET /server` and in the audit trail, which records sign-ins too), and
  ends with its next request when the rule it rests on is revoked or
  changed. The flow is the authorization code with PKCE; the client secret
  stays in the agent. Shipwick keeps no passwords and no users; tokens work
  as before. API: `GET /auth`, `POST /auth/exchange`, `DELETE /auth/session`,
  `/access/rules`, `/access/sessions`; new codes `SIGN_IN_NOT_CONFIGURED`,
  `SIGN_IN_FAILED`, `SIGN_IN_UNAVAILABLE`, `ACCESS_NOT_GRANTED`,
  `SESSION_EXPIRED`, `SESSION_ENDED`.
- The dashboard signs people in through the agent's OpenID Connect provider:
  a button above the token field, and under *Access* the rules that give an
  address, a group or a domain a role, and who is signed in now.
- The dashboard's *Access* page creates tokens for some applications and
  tokens that expire, lists both, and reads the audit trail with its filters.
  What a token may not do on an application is said on that application's
  page, per application; a token that expired, or a session that was ended,
  returns to the sign-in page with the reason.
- **A new application from the dashboard.** *New application* takes a pasted
  `deploy.yaml`, has the agent check it, lists every field the agent refuses
  with what it expects, and deploys it when it is in order; the same page
  deploys a changed configuration of an existing application. For an image in
  a registry: a document with `build:` or `static:` is told that it is
  deployed with `shipwick deploy` from the project.
- **Several servers in one dashboard.** `SHIPWICK_AGENTS` on the dashboard
  lists servers as `name=URL` pairs. Each has its own sign-in; the box under
  the logo switches between them, `/servers` lists them, and every address
  carries its server (`?server=staging`), so a shared link opens on the
  server it was copied from. With `SHIPWICK_AGENT_URL` alone nothing changes.
- The dashboard follows a standby's promotion as it runs, marks applications
  that have an alert or a certificate problem in its lists, shows a container
  that is stopping as such from the agent's own word, names the proxy and
  the other network settings on the server's page, and adopts backups.
- The dashboard's server passes the browser's address to the agent as
  `X-Forwarded-For`, so that the audit trail names who asked and not the
  dashboard.
- Behind a corporate proxy: the agent's requests to the webhook and the bucket
  go through `HTTPS_PROXY` / `HTTP_PROXY` (unless `NO_PROXY` covers the host),
  and so do Caddy's to the certificate authority and to Cloudflare. Both
  compose files pass the three variables on, and the installer uses them and
  keeps them in `.env`. Names on the server's own networks, health checks and
  requests to replicas never go through the proxy. A proxy that refuses is
  named in the log with the destination and its answer; a password in the
  proxy's URL is never logged.
- `SHIPWICK_CA_FILE`: certificate authorities of your own, trusted by the
  agent and by `shipwick` in addition to the system's. The agent checks the
  file when it starts and says what is wrong with it.
- `SHIPWICK_ACME_DIRECTORY`: Caddy obtains certificates from an ACME server of
  your own instead of Let's Encrypt.
- `SHIPWICK_DNS_RESOLVERS`: who is asked whether a hostname points at the
  server — `system`, or name servers by address.
- `shipwick server bundle` makes one file that installs or upgrades a server
  with no connection: the release's compose file, installer and checksums,
  the CLI and the three images. `install.sh --bundle <file>` installs from it
  without a download or a pull. The release publishes `install.sh`.
- A pull that fails on the way to the registry says that images are pulled by
  the Docker daemon, and what to set in `/etc/docker/daemon.json` or
  `/etc/docker/certs.d`. `GET /server` reports the agent's proxy next to the
  daemon's (`network`); `shipwick doctor` and `shipwick server status` show it.
- **Backups larger than 5 GB to a bucket.** An archive of more than 64 MiB,
  a scheduled export included, goes to the bucket as a multipart upload, in
  parts read from the file on the server; the limit is now the service's own
  for one object, 5 TiB on S3. An upload that fails or is interrupted is
  aborted, and what an agent did not live to abort is aborted by the next
  one before its first upload, so no parts are left to be paid for.
- **`shipwick backups adopt [app]`** records the backups that the directory
  and the bucket hold and the database does not know: after the agent's
  state was restored from a backup of it, the backups taken since. They are
  listed with the trigger `adopted` and can be verified, restored, downloaded
  and pruned like any other. `POST /server/backups/adopt`, `admin`.
- **`backups.before_timeout`** in `deploy.yaml`: how long `backups.before`
  may run, 1s–24h, one hour by default as before. A backup whose command
  runs past it fails with an error that names the key.
- A promotion can be followed. `shipwick standby promote` starts it and
  prints each application as it comes up; the promotion runs on the server
  and has a record (`GET /standby/promotion`, and `promotion` in
  `GET /standby`). A lost connection no longer loses the answer, an agent
  that is restarted in the middle goes on with the promotion where it was,
  and the command run again follows the one that is under way.
  `POST /standby/promote?wait=false` answers `202` at once; without the
  parameter the request is held and answered as before, which is what a
  `shipwick` before 0.6 expects. A second promotion, or an import, while one
  runs is refused with `409 PROMOTION_IN_PROGRESS`.
- A standby remembers what it imported across restarts of its agent: the
  newest export is no longer imported once more after every restart, and
  `shipwick import --status` and `shipwick standby` answer as before it. An
  import the agent was restarted under is shown as failed.
- An import validates the configuration of every application by all the
  rules a `deploy.yaml` is held to. Health paths, the `proxy` block,
  `publish` and logging options were taken as the export had them.
- **An init process, on request.** `init: true` in `deploy.yaml` runs Docker's
  init process as the first process of every container of the application —
  replicas, the pre-deploy hook, jobs, one-off commands — so that a process
  without a handler for `SIGTERM`, such as Node started as `node server.js`,
  ends when it is asked to instead of being killed when its grace period is
  over: the same ten-line Node server stopped in 0.3 seconds with it and in
  10.4 without. Not the default, and not for images that bring their own
  init. Refused for a static application. `shipwick init` writes it for a Node
  project whose Dockerfile it writes, and the event about a container that had
  to be killed names it — an event `shipwick stop` now writes too.
- A container that is being stopped after a deployment replaced it carries
  `stopping: true` in `GET /applications/:name`, and `shipwick status` lists
  it as `stopping`, below the replicas.
- `GET /applications` says of each application whether a certificate is not
  in order (`certificate_problem`: the hostname, its status and message) and
  how many alerts about it are active (`alert_count`, `alert_severity`), and
  `shipwick ps` ends the line of such an application with a few words:
  `certificate waiting for DNS, 2 alerts`.

### Changed

- Dashboard: an application's page is tabs with addresses of their own —
  Overview, Metrics, Logs, Deployments, Jobs, Backups, Configuration — instead
  of one long page. The overview tab says first what is wrong and where to
  look: a replica that keeps crashing, a deployment that failed while the old
  version still runs, a certificate that is waiting for DNS.
- Dashboard: the server's page is tabs as well (Status, Backups, Export and
  standby, Encryption key), and the overview opens with the answer to "is
  everything fine?" and, on an empty server, the three commands that deploy
  the first application.
- Dashboard: the navigation is grouped into applications, server and
  settings. Tokens are under *Access* (`/settings/access`); secrets and
  registries moved to `/settings/secrets` and `/settings/registries`. The old
  addresses (`/tokens`, `/secrets`, `/registries`) redirect.
- Dashboard: a read token is told on the page that it cannot change anything,
  traffic numbers are named in words, and a deployment's timeline names its
  phases the way the rest of the dashboard does.

### Fixed

- The installer no longer untags the images that are in use when it removes
  those of earlier releases. Its list of images to keep never matched, and
  only Docker's refusal to remove an image a container runs on protected
  them; after an install from a bundle that refusal did not apply, and the
  next `docker compose up` on a server without a way out had nothing to start
  from.
- A hostname under `redirects` of an application with a `path` redirects to
  the domain and that path — `https://example.com/api/users` for a request
  for `/users` — instead of to the same path on the domain, which may belong
  to another application.
- The agent finds the proxy's container in the compose project it runs in
  itself, whatever that project is called. An installation started under
  another project name (`docker compose -p`, `COMPOSE_PROJECT_NAME`) had no
  traffic figures, and its static applications failed to deploy.
- On a server whose firewall drops DNS to the public resolvers, no hostname
  was ever routed: the first resolver used up the whole lookup and the
  server's own was never asked. Each now has a share of the time, and
  resolvers that do not answer are left alone for five minutes.
- With `HTTP_PROXY` in Caddy's environment, requests to applications went to
  that proxy. They never do now.
- An application that was being imported stopped when the agent restarted
  is no longer started by the deployment that resumes: an application that
  was stopped where it came from stays stopped, and one on a standby is
  served after its promotion.
- The volumes a backup verification restores into are removed after an agent
  restart interrupted it. They were swept before the container that mounted
  them was gone, and stayed.

## [0.5.1] - 2026-10-03

### Changed

- `shipwick doctor` and `shipwick server status` count what the proxy serves
  as routes, not domains: two applications may share a hostname by path.
- A registry password that is too large is told the limit, not its size.

### Fixed

- Starting a stopped application — with `shipwick start`, or by promoting a
  standby — no longer sends `application.down` and `application.recovered`
  for the second its first health check takes. An application that was
  started and does not come up is still reported down.
- `shipwick backups download -o <dir>` creates the folder instead of failing
  when it does not exist.
- `shipwick doctor` no longer says that Caddy is still obtaining a certificate
  for a hostname served with one you supplied: it says that this machine does
  not trust it. A hostname two applications share by path is looked up once.
- The agent names the basic-auth accounts it has hashed by a keyed digest
  held in memory, and checks the names that become paths under its upload
  directory where the paths are made.

## [0.5.0] - 2026-10-03

### Added

- **Cloudflare in front of the server.** With `SHIPWICK_CLOUDFLARE_API_TOKEN`
  on the agent — a Cloudflare API token with *Zone → Zone → Read* and
  *Zone → DNS → Edit* — Caddy obtains certificates through a DNS record
  instead of from the server itself, so a hostname's record can stay proxied
  (the orange cloud). A hostname that resolves to Cloudflare is then served
  instead of held back, and Cloudflare's address ranges are trusted proxies,
  so applications find the visitor's address in `X-Forwarded-For`. Set the
  zone's SSL/TLS mode to *Full (strict)*. Give the variable to the installer,
  or add it to `/opt/shipwick/.env` and run `docker compose up -d` there.
  Without it nothing changes, except that the message for a proxied record
  now names the variable. Handbook §11, *Behind Cloudflare*.
- **Wildcard hostnames.** `domain` and `aliases` may be `"*.example.com"`.
  A deployment that names one is refused unless the agent has the Cloudflare
  token or a certificate of your own covers it. `api.example.com` and
  `*.example.com` may belong to different applications; the exact name wins.
- **A certificate of your own.** `shipwick cert set example.com --cert
  fullchain.pem --key privkey.pem` serves the hostnames a certificate covers
  with it instead of one Caddy obtains; `cert ls` shows issuer, expiry and
  names, `cert rm` goes back to automatic certificates. The agent checks the
  chain, the key and the hostname before storing them and says why it
  refuses; the key is encrypted in the database and never returned. API:
  `GET /certificates`, `PUT` and `DELETE /certificates/:hostname`; a new
  error code, `INVALID_CERTIFICATE`.
- **The proxy is Shipwick's own build of Caddy**, `ghcr.io/shipwick/caddy`:
  Caddy 2.11.6 with the Cloudflare DNS module and nothing else, pinned to the
  release like the agent and the dashboard (`SHIPWICK_CADDY_IMAGE` overrides
  it). The upgrade replaces the Caddy container, so the proxy is away for the
  moment that takes; certificates and configuration are on volumes and stay.
- `shipwick doctor` names Cloudflare's proxy when a record points at it, in
  the agent's words, and accepts it when the agent has the Cloudflare token.
  It also reports a supplied certificate that has expired or will within 30
  days.
  `GET /server` reports that as `proxy.dns_challenge`.
- The CLI on the server knows its own agent. With a hostname for the API, the
  installer saves the URL and the token as a context of the user who runs it,
  through `shipwick login --token-stdin --no-check`, so `shipwick ps` works on
  the server as it does on a laptop. Run again, it puts the current token back
  into a context that points at this server and leaves every other context,
  and which one is current, as they were. Without a hostname nothing is saved,
  and a command that cannot reach the agent there no longer suggests an SSH
  tunnel: it says the agent publishes no port and how to give it a hostname.
- `shipwick login --no-check` saves the URL and the token without asking the
  agent, for a hostname whose DNS record or certificate does not exist yet.
- `GET /server` reports `dashboard_url`. `shipwick open --dashboard` opens it,
  and so does `shipwick open` in a directory without a `deploy.yaml`;
  `shipwick server status` shows it, and an application's first deployment
  ends with it next to the two commands to run next.
- `status`, `logs`, `stop`, `start`, `rollback`, `redeploy`, `run`, `jobs`,
  `open`, `backup`, `backups` and `restore` take the application's name from a
  `shipwick.yaml` when there is no `deploy.yaml`: its one application, or,
  when it describes several, an error that lists them and shows the command
  with a name.
- `shipwick init [dir]` in a directory with a `shipwick.yaml` appends an entry
  to it (`build: ./<dir>`, or `static: <dir>/dist/`) and writes the Dockerfile
  into `dir`, instead of writing a `deploy.yaml` next to it. The file's
  comments and formatting are kept; where the entry cannot be placed with
  certainty, the file is left alone and the entry is printed.
- `shipwick init` recognises SvelteKit (`adapter-node` as a server,
  `adapter-static` as a folder), Remix, Astro (with the Node adapter as a
  server), Next.js with `output: "export"` (the folder `out/`) and Python
  projects locked with uv (`uv sync --frozen`). A Node project without a lock
  file is told that its build is not reproducible until one is committed.
- `build: {dockerfile: docker/Dockerfile.prod}` without `context` builds in
  the directory of `deploy.yaml`; it was an error.
- `shipwick deploy` asks the agent to validate the file before it builds an
  image or uploads a folder, so that a port already published or a secret
  that is not stored is reported before the work, not after it. An older
  agent is asked about the domain only, as before.
- In a terminal, `docker build` is one progress line with the time and the
  last line it printed; its whole output is shown when it fails, or as it
  runs with `shipwick deploy --verbose`. Off a terminal nothing changes.
- `shipwick logs -f` says, after two seconds without a line, that it is
  following and that Ctrl-C stops it.
- `shipwick deploy` with `build:` sends only the layers the server does not
  have. The first deployment sends the whole image; after that a change to the
  application costs its own layer: `✓ Sent image to the server (22 KB; the
  server had the rest of 57.9 MB)`. The CLI asks the agent
  (`POST /applications/:name/images/missing`) and leaves the other layers out
  of the archive; with an older agent, or whenever the reduced archive cannot
  be built or is refused (`409 IMAGE_INCOMPLETE`), the whole image is sent as
  before. Works with the classic and the containerd image store, on either
  side.
- Alerts: a replica at 90% of its memory limit, the server's disk 85% full
  (critical at 95%), a replica restarted three times within ten minutes, and
  an application that has not been healthy for five minutes (again after an
  hour). Each is raised once and cleared once, on the webhook as
  `alert.raised` and `alert.cleared`, in the application's events, and as
  `alerts` in `GET /server`; `shipwick server status` and `shipwick doctor`
  print the active ones. The thresholds are `SHIPWICK_ALERT_MEMORY_PERCENT`
  and `SHIPWICK_ALERT_DISK_PERCENT`.
- `GET /server` and `shipwick server status` report how full the server's
  disk is.
- `GET /metrics` on the agent, in the Prometheus text format, for a `read`
  token: application status and replicas, CPU, memory and restarts of each
  replica, deployments by outcome, the disk and the active alerts.
- **Registry credentials the agent keeps.** `shipwick registry login ghcr.io
  --username octocat` stores a credential on the server, encrypted like a
  secret, and the agent sends it with every pull from that registry:
  deployments, rollbacks, jobs. The password is asked without echo or piped
  in, never an argument, and the agent checks it against the registry before
  storing it. `shipwick registry ls` and `registry logout` complete the set;
  the API is `GET /registries`, `PUT` and `DELETE /registries/:registry`.
  `docker login` on the server with a mount in `compose.override.yml` keeps
  working for registries without a stored credential. A pull refused for
  authentication now fails the deployment with the command to run.
- **Key rotation.** `shipwick server rotate-key` (`POST /server/rotate-key`)
  has the running agent generate a new encryption key and re-encrypt every
  stored env value, secret and registry password under it, without a
  deployment or a restart, and in an order that survives a crash at any
  point. With the key in `SHIPWICK_ENCRYPTION_KEY`, the new key is printed
  once for you to put into `/opt/shipwick/.env`.
- A job or one-off command whose image has been pruned from the server pulls
  it again, as a replica does, instead of failing.
- `path` in deploy.yaml: an application serves one path of its domain and
  everything under it, so that several applications share a hostname —
  `example.com/api` from one, the rest from another. The longest path wins.
  Each keeps its own replicas, health checks and rollouts. A hostname is now
  taken per path; the same path twice is refused.
- `proxy` in deploy.yaml: response headers, basic authentication for the
  application or a path of it, redirects from one path to another, and
  `strip_prefix` to remove `path` before the application sees the request.
  A basic-auth password is a secret like an `env` value: `${NAME}` is filled
  in from the environment, `--env-file` or `shipwick secret set`, it is
  encrypted at rest and never shown, and the proxy is given a bcrypt hash.
- `static: {dir, fallback}`: a static application answers the paths that name
  no file with a page of its folder, as a single-page application needs.
  `shipwick init` writes it for a project built by Vite.
- `shipwick ps`, `status`, `open` and the last line of `deploy` show an
  application's address with its path.
- An application that was a folder and is deployed as a container no longer
  leaves its folders in the proxy until it is deleted: the folder it replaced
  stays while a rollback would return to it, and goes with the next
  container version.
- `shipwick traffic`: what the proxy saw. Without an application, a table of
  every application's requests per minute, 5xx, 95th percentile and bytes
  over the last hour; with one, its totals for `--since 1h|24h|7d` and the
  slowest and the failing paths among its recent requests; `--requests`
  lists those, `-f` follows them. The agent reads Caddy's access log, keeps
  per-minute counts and a latency histogram for seven days and the last 200
  requests of each application in memory. The log carries no headers and no
  query strings. `GET /applications/:name/traffic` and `…/requests`.
- Certificate status: `shipwick status` names every hostname whose
  certificate is still being obtained, is waiting for DNS, or has 14 days or
  less to go (`--verbose` lists the ones in order too), and the application
  detail carries `certificates`. A certificate being obtained and one running
  out are events; a webhook is told `certificate.expiring` at 14 days and
  again at 3. `SHIPWICK_PROXY_TLS_ADDR` (default `caddy:443`) is where the
  agent looks.
- The agent's API and the dashboard are compressed by the proxy like
  application routes are. A followed log is not: the encoder would hold its
  response header back until the application printed something.
- Replacing a replica no longer waits for the old one to exit. A deployment
  is done when every new replica serves; the replaced containers get their
  `SIGTERM` and their grace period in the background. Replacing the single
  replica of an application that ignores `SIGTERM` — Node started as
  `CMD ["node", "server.js"]`, for one — took 13.5–14.0s and now takes
  2.5–3.0s. A container that had to be killed at the end of its grace period
  is reported in the application's events, with what to do about it.
- `deploy.stop_timeout` in `deploy.yaml`: how long a replica that is being
  stopped gets between `SIGTERM` and `SIGKILL`, from 1s to 10m (default 10s),
  for applications that hold WebSockets or long uploads. It applies wherever
  Shipwick stops a replica gracefully: deployments, `stop`, `delete`, restarts
  of an unhealthy replica.
- Deployments survive a restart of the agent. A deployment that is running
  when the agent stops — an upgrade of Shipwick restarts it — is no longer
  marked `FAILED`: the agent resumes it at its next start, keeps the
  containers it had created and the replicas that were already serving, and
  does what was left to do. Its events say `Resumed after the agent
  restarted`, and `shipwick deploy` waits through the restart. A `pre_deploy`
  command that was running at that moment is not run a second time: that
  deployment fails and says so.
- A deployment that fails or is rolled back removes the image it named, unless
  it is the running version's or the rollback target's. An image sent with
  `build:` for a deployment that then failed used to stay until the
  application's next successful deployment.
- `POST /api/v1/applications/{name}/validate` answers what `deploy` would
  answer for a `deploy.yaml` — a hostname or a published port another
  application holds, a secret that is not stored — without deploying it and
  without waiting for a deployment that is running. It can be asked before an
  image is built: `build` without `image` is valid there.
- **Backups the server takes.** `backups` in deploy.yaml — `schedule`, `keep`,
  `before`, `stop` — has the agent archive an application's volumes on a cron
  schedule: `before` runs a command in the replica first (a dump, a
  checkpoint) and fails the backup if it fails, `stop: true` stops the
  application for the archive and starts it again whatever happens. The
  backups are kept on the server, under `<data dir>/backups`, and the oldest
  beyond `keep` are removed; a failed scheduled backup is posted to the
  webhook as `backup.failed`. `shipwick backups <app>` lists them, with `run`,
  `restore`, `download` and `rm`, and `shipwick status` has a line for them.
  The existing `shipwick backup` and `restore` are unchanged: they move an
  archive between the server and your machine.
- **Backups off the server, encrypted.** With the `SHIPWICK_BACKUP_S3_*`
  variables the agent also sends every backup to a bucket on any
  S3-compatible service, and restores from it when the server's copy is gone.
  With `SHIPWICK_BACKUP_PASSPHRASE` everything is encrypted before it is
  written, in either place; `shipwick backups decrypt` reads such a file on
  your machine. The format is described in docs/architecture.md.
- **`shipwick backups verify`** restores a backup into scratch volumes, starts
  one container of the application's current image on them and holds it to
  the health check, then removes both. The application is not touched, and
  the backup is marked verified or not, with the container's last output.
- **The agent backs up its own state**: a consistent copy of `shipwick.db` and
  `encryption.key`, daily and with `shipwick server backup`, kept like
  application backups and only ever encrypted. Without
  `SHIPWICK_BACKUP_PASSPHRASE` the key is written nowhere, and
  `shipwick doctor` and `GET /server` (`backups`) say so. The handbook has the
  procedure for restoring it on a new server.
- **Moving to a new server.** `shipwick export` writes every application's
  configuration and secrets, the stored secrets, registry credentials and
  certificates, the images built by `shipwick deploy`, the folders of static
  applications and an archive of every volume into one file, encrypted with a
  passphrase. `shipwick import` on the new server stores them under that
  server's own key, restores each application's volumes before it first
  starts, and deploys the applications one after the other: those without a
  domain first, then the rest, oldest first. Nothing that exists is replaced
  without `--overwrite`. Both take an `admin` token. Handbook §7, *Moving to a
  new server*.
- **A second server kept ready.** With `SHIPWICK_EXPORT_SCHEDULE` the server
  writes an export to its backup bucket on a schedule; a second server with
  `SHIPWICK_STANDBY_SCHEDULE` and the same bucket imports the newest one with
  every application deployed and stopped. `shipwick standby promote` starts
  them in order and prints the DNS records to change; `shipwick standby` shows
  what is waiting. Shipwick does not fail over: a person runs the command, and
  the data is as old as the last export. `shipwick import --stopped` does the
  same from a file. Handbook §7, *A second server kept ready*.
- Deployments have two more kinds, `import` and `standby`, and four more
  error codes: `INVALID_EXPORT`, `IMPORT_IN_PROGRESS`, `EXPORT_IN_PROGRESS`,
  `STANDBY_NOT_CONFIGURED`.
- Dashboard: a **Traffic** panel on every application's page, static ones
  included: requests per step with the 5xx among them, the 95th percentile of
  their durations, the window's totals over 1h, 24h or 7d, and the most
  recent requests one by one.
- Dashboard: the **certificate** of each hostname on the application's page —
  a badge and the agent's sentence for one that waits for DNS, is being
  obtained or is about to expire — and a **Certificates** page that lists the
  supplied ones, marks their last 30 days, and lets an admin add or remove
  one.
- Dashboard: a **Registries** page to log the server in to a registry and out
  of it, and **Rotate encryption key** on the server page; with the key in
  the agent's environment the new key is shown once, with the line to put
  into `/opt/shipwick/.env`.
- Dashboard: a **Backups** panel for applications with volumes — the backups
  taken, *Back up now*, *Verify* with the container's output, a download per
  volume, *Restore* into a stopped application and *Remove* — and on the
  server page where backups go, how the agent's own state is backed up, and
  *Back up state now*.
- Dashboard: the server's **disk** and the active **alerts** on the server
  page; alerts are also marked in the navigation, listed on the overview and
  shown on the page of the application they are about.
- Dashboard: **Export to backups** and the list of exports on the server
  page, and on a standby what waits to be started, the scheduled fetch,
  *Import newest now* and *Promote*, which answers with the DNS records to
  change. A running import is shown while it runs, with each application's
  outcome afterwards.
- Dashboard: an application's address is its domain and `path` wherever it is
  shown; its page shows the `proxy` block (headers, redirects, the accounts
  by name), the fallback page of a static application, `deploy.stop_timeout`
  and the `backups` schedule. Deployments made by an import read *imported*
  or *imported, stopped*.

### Fixed

- `shipwick deploy` waiting for a deployment no longer gives up with
  "unexpected HTTP 503" when the agent restarts behind the proxy — during an
  upgrade, for one. A `502`, `503` or `504` that the proxy answers in the
  agent's place is the agent being away: the CLI waits on, the deployment
  resumes, and other commands say that the agent is not answering and what
  to look at.
- Dashboard: stopping or deleting an application whose replicas take their
  `deploy.stop_timeout` to exit no longer ends in "the agent did not answer
  within 60s"; the dashboard waits as long as the agent does.
- Dashboard: a replica that a finished deployment replaced and that is still
  stopping reads *Stopping* instead of counting as one replica too many.
- Dashboard: after a `429` the dashboard waits as long as `Retry-After` says
  before it asks again, instead of polling on.
- Dashboard: the log viewer no longer offers static applications, which have
  no logs.
- Dashboard: a deployment refused for a secret that is not stored links to
  the Secrets page with the name filled in, and one refused by a registry to
  the Registries page.

- The installer's removal of earlier releases' images, repaired in 0.4.1,
  was never run: the function existed and nothing called it. It now runs
  once the upgraded agent is healthy. Run the installer again to reclaim the
  space; it changes nothing else on a server that is up to date.

## [0.4.1] - 2026-09-28

What a first install from an empty server and an empty laptop found.

### Changed

- The dashboard's mark and favicon are Wick, the project's mascot.

### Fixed

- A static entry of a `shipwick.yaml` was deployed without its folder being
  uploaded first, which the agent refused; it is now uploaded like a
  `deploy.yaml`'s, relative to the `shipwick.yaml`.
- `shipwick server install` printed "once the records exist, check the setup"
  even when it had just confirmed the records exist, and echoed Compose's
  progress lines twice.
- A failed TCP health check said `TCP connect to :5432`; it now says
  `TCP connect to port 5432`.

- A static application deployed from the folder that holds its `deploy.yaml`
  (`static: .`, which is what `shipwick init` writes for a folder with an
  `index.html` at its root) uploaded the file too, and the proxy served it at
  `/deploy.yaml`. The CLI now leaves `deploy.yaml`, `shipwick.yaml`, `.git`
  and `.env` files out of the upload, wherever they are in the folder. Deploy
  such a site again to replace the folder on the server.
- `shipwick init` refused a `package.json` (or `.csproj`, `go.mod`,
  `pyproject.toml`) that starts with a UTF-8 byte-order mark, which is what
  PowerShell's `Set-Content` and some Windows editors write: `invalid
  character '\ufeff'`. The mark is now ignored, as the projects' own tools do.
- An image the CLI built and sent for a deployment the agent then refused
  (a domain another application serves, say) stayed on the server for good:
  no deployment named it, so no sweep considered it. The sweep after a
  successful deployment now also removes the application's local images that
  no deployment names and that are older than ten minutes; deleting the
  application removes all of them.
- `shipwick deploy` with `build:` asks the server whether another
  application already serves the domain before building, instead of finding
  out after the image was built and sent.
- A static application's first deployment ended with `shipwick logs -f` as
  the next step, which it then refused; it now suggests `shipwick open`.
- `shipwick server install` failed on every server nobody had connected to
  before: `ssh` in batch mode refuses an unknown host key, and the message
  suggested copying a login key. The key of a new server is now accepted on
  first contact; a key that changed is still refused, and the message says
  to forget the old one with `ssh-keygen -R` if the server was reinstalled.
- `shipwick server install` gave up when Docker was installed but not
  answering yet, which is where a server created a minute ago from an image
  that installs Docker at first boot often is. It now waits up to a minute
  for the daemon before saying so.
- The installer's removal of earlier releases' images did nothing: it asked
  `docker images` for two repositories at once, which it refuses. It now asks
  for each in turn. Run the installer again to reclaim the space.

## [0.4.0] - 2026-09-27

### Added

- `build: .` in deploy.yaml, in place of `image`: `shipwick deploy` builds the
  image on your machine with `docker build`, for the server's architecture,
  and sends it to the agent, which loads it — no registry, no `docker login`.
  The image is tagged `shipwick.local/<name>:<stamp>`; the agent never pulls
  from that host and never builds. `POST /applications/:name/images` takes
  the archive.
- `static: dist/` in deploy.yaml: a built frontend served by Caddy itself, with
  no container. `shipwick deploy` uploads the folder (`PUT …/static`, up to
  512 MB) and deploys it by its digest; the agent copies it into the proxy,
  checks for `index.html` and routes the domain to it. Rollback and redeploy
  re-use the kept folder. New error code `STATIC_APPLICATION` for logs, metrics
  and commands, which such an application does not have. The compose files
  give Caddy a `caddy-static` volume for the folders.
- `shipwick init` recognises the project in the current directory — a Nuxt,
  Next or Node application, a .NET project, a Go program, a Python application
  — and writes a multi-stage `Dockerfile` (small runtime image, non-root user,
  port exposed), a `.dockerignore` and a `deploy.yaml` with `build: .`. A
  folder of static files, or a Vite or Astro project that builds one, gets
  `static: <dir>` and no Dockerfile. Existing `Dockerfile` and `.dockerignore`
  files are kept; `--image` keeps the old behaviour; `--static <dir>` forces
  the static kind.
- `shipwick server install user@host` installs or upgrades the server over
  SSH from your machine: Docker when it is missing, then the installer with
  `--agent-domain` and `--dashboard-domain`. The token is saved as a context
  and the DNS records to create are printed.
- `shipwick doctor` checks the setup in one screen — CLI and agent versions
  against the latest release, token, Docker, proxy, ports 80 and 443, and for
  every domain whether DNS points at the server and HTTPS answers — and exits
  non-zero when something is broken.
- `shipwick open [app]` opens the application's address in the browser.
- `shipwick deploy` in a directory without a `deploy.yaml` writes one first,
  the way `init` does, when a terminal is attached.
- A first deployment ends with the two commands to run next: `logs -f` and
  `status`.
- **Several applications in one file.** `shipwick.yaml` holds an `apps` list
  in which every entry is a complete `deploy.yaml`; `after: [postgres]` names
  the entries one must wait for. `shipwick deploy` uses it when there is no
  `deploy.yaml`, `shipwick validate` checks it and prints the order.
  Annotated example: `configs/shipwick.example.yaml`.
- **Faster deployments.** The applications of a `shipwick.yaml` deploy at the
  same time, in dependency order, up to four at once (`--parallel N`); every
  line of output carries its application's name. An application whose
  dependency did not deploy is skipped, the rest finishes, and the command
  exits non-zero if any failed or was skipped. Several `deploy.yaml` files
  given with `-f` still deploy one after the other.
- Secrets kept on the server. `shipwick secret set DATABASE_PASSWORD` stores a
  value, encrypted like `env` values are, and `${DATABASE_PASSWORD}` in an
  `env` value of `deploy.yaml` is filled in by the agent when you deploy;
  `--env-file` becomes optional. `shipwick secret ls` lists names and dates,
  `shipwick secret rm` removes one. A name that is set neither where `shipwick`
  runs nor on the server is refused before anything is recorded, with the
  command to run. `$${NAME}` in an `env` value reaches the agent as written
  and becomes the literal `${NAME}` there. API: `GET /secrets`,
  `PUT /secrets/:name`, `DELETE /secrets/:name`.
- `health.start_period`: extra time, up to 30 minutes, that a replica gets to
  come up before failed health checks count — during a deployment and after a
  restart by the supervisor — so a slow starter no longer has to raise
  `retries`.
- `shipwick volumes` lists every volume on the server with the application it
  belongs to, how much it holds and whether that application still exists;
  `shipwick volumes rm <name>` removes a volume of a deleted application. The
  API gained `GET /volumes` and `DELETE /volumes/:name` (`409 VOLUME_IN_USE`
  while the application exists).
- The proxy compresses application responses with zstd or gzip when the
  client asks for it, for compressible content types from a kilobyte up.
- A deployment whose hostname is not ready spells out the record to create:
  `add an A record: api.example.com → 62.238.109.115 (DNS only, not proxied)`,
  with an AAAA record when the server has an IPv6 address; a hostname behind
  Cloudflare's proxy is told to turn the proxy off for the record instead.
- The API limits failed authentications: after 20 within a minute from one
  address, its wrong tokens are answered `429 RATE_LIMITED` with `Retry-After`
  for the next minute. A valid token is never refused.
- Dashboard: a **Secrets** page lists the secrets kept on the server, and an
  admin adds, replaces or removes one there; values are never shown.
- Dashboard: a **Volumes** page lists every volume on the server with its
  application and size, and an admin removes the volume of a deleted
  application there.
- Dashboard: a static application shows what it serves (`42 files, 3.1 MB,
  served by the proxy`) in place of replicas, logs and metrics; an application
  with `build` says its image is built by `shipwick deploy`, and the deploy
  dialog offers no image field for either. `health.start_period` is shown with
  the health check.

### Changed

- The database gains two migrations, applied when the 0.4 agent first starts:
  the `secrets` table and the columns of static deployments. A 0.3 agent
  refuses a database that has them, so upgrade with the installer and do not
  go back. The 0.3 CLI keeps working against the 0.4 agent; the new commands
  and `deploy.yaml` keys need the 0.4 CLI (`shipwick upgrade`).
- The compose file gives Caddy a `caddy-static` volume for the folders of
  static applications, so the upgrade recreates the Caddy container once:
  connections open at that moment are reset, applications keep running.
- The installer removes the agent and dashboard images of earlier releases
  after an upgrade; they used to stay behind, a few hundred megabytes per
  release.

### Fixed

- An empty `entrypoint` or `command` argument (`command: ""`) is refused instead
  of being handed to Docker as an empty argument.
- After a rollback, and after `shipwick start`, a replica that had just passed
  its health check could be reported as `starting` — and the application as
  `DOWN` — until the supervisor's next probe. A passed check now counts at once.
- `shipwick restore --volume nope` and `shipwick jobs logs` for an unknown job
  said the server did not know the application; they now say what was not
  found.

## [0.3.1] - 2026-09-27

Found on a real server the day 0.3.0 shipped. Upgrade by running the installer
again; nothing else changes.

### Fixed

- The DNS check that holds a hostname back until it points at the server asks
  public resolvers (1.1.1.1, 8.8.8.8, 9.9.9.9) instead of the server's own,
  which remembers that a record did not exist for the zone's negative TTL —
  half an hour on Cloudflare — and kept the hostname waiting that long after
  the record was created.
- An application could show as `FAILED` for one poll while its first deployment
  was being recorded or the moment a deployment succeeded: the application and
  its in-flight deployments were read separately, and a commit in between made
  it look as if it had neither. They are read in one transaction now.

## [0.3.0] - 2026-09-27

Before 1.0 a minor version may change how things work under the hood. This one
adds to the database and to the data directory. Upgrading is still running the
installer again: the agent applies four migrations on its first start, creates
`encryption.key` next to `shipwick.db` and encrypts the environment values of
earlier deployments once. **Back up `encryption.key` with the database**;
without it the database cannot be read. The token from the installer keeps
working as the root token, application containers are not touched, and the
compose file gains two optional variables for notifications.

### Added

- **A hostname is served once its DNS points at the server.** Deploying before
  the record exists no longer costs the certificate: Caddy is told about a
  domain, alias or redirect only when it resolves to this server, so Let's
  Encrypt's five-failures-per-hour limit is never spent on a hostname that
  cannot pass yet. Until then `shipwick deploy` warns — `does not resolve yet`,
  or `resolves to 104.21.5.6, not to this server` — instead of claiming the
  domain is routed; the record is checked again every 10 seconds, and the
  application's events say when the hostname is being served. The server's own
  addresses are learned from `SHIPWICK_AGENT_DOMAIN` and
  `SHIPWICK_DASHBOARD_DOMAIN`; with neither set, resolving at all is enough.
- **Old images are removed.** After a successful deployment, and after `shipwick
  delete`, the images only retired deployments refer to are untagged. The running
  version and the rollback target are always kept, and so is any image another
  application or a container outside Shipwick uses.
- winget manifests for the CLI under `packaging/winget/`, generated from a
  release's checksums.
- **`publish`** in `deploy.yaml`: a container port published on a port of the
  server itself, for services the proxy cannot serve because they are not
  HTTP — a database reached from a laptop, a game server. TCP or UDP, on one
  address of the server or on all; needs the recreate strategy and one replica.
  A port the agent, the proxy or another application already holds is refused
  before anything is started.
- **Several hostnames per application.** `aliases` lists hostnames served
  exactly like `domain`; `redirects` lists hostnames answered with a `308` to
  `https://<domain>` with the same path and query — `www.example.com`, an old
  domain. Redirects work while the application is stopped. A hostname in use
  anywhere, in any role, is refused, and the error names the offending line
  (`aliases[1]`).
- **Health checks for applications that are not HTTP.** `health.tcp: 5432`
  counts a replica healthy when the port accepts a connection;
  `health.command: ["pg_isready", "-U", "postgres"]` runs the command inside
  the replica and reads its exit code. `path`, `tcp` and `command` are
  alternatives; `interval`, `timeout` and `retries` apply to all three. A
  failed command check reports the exit code and the last line it printed.
- **`env` values are encrypted in the database.** Every deployment's environment
  values are stored as AES-256-GCM ciphertext; names, images and everything else
  stay readable. A copy of `shipwick.db` without the key reveals no secrets. The
  values of deployments made by earlier releases are encrypted on the first
  start after upgrading. The key comes from `SHIPWICK_ENCRYPTION_KEY` (64 hex
  characters) when set.
- **`entrypoint`, `command` and `user`** in `deploy.yaml` replace what the image
  declares, for running a worker or a second program from the same image. A
  string is one argument, a list is several; nothing goes through a shell.
- **`logging`** in `deploy.yaml` ships replica logs through a Docker logging
  driver (`gelf`, `syslog`, `fluentd`, `awslogs`, `splunk`, `journald` or
  `local`) instead of the server's disk. `shipwick logs` keeps working through
  the local copy Docker keeps.
- **Several API tokens, with roles.** `shipwick token create ci --role deploy`
  makes a token that can deploy, roll back, stop and start but not delete
  applications or manage tokens; `read` only looks; `admin` does everything.
  The token from the installer is the root token, admin, and stays as it was.
  `shipwick token ls` shows when each token was last used, `shipwick token
  revoke` ends it. A token asked to do more than its role allows is told which
  role it needs.
- Deployments record which token made them (`by` in the API and the dashboard's
  history), and a stop or start by a token other than root says so in the
  application's events.
- **`shipwick upgrade`** replaces the CLI with the latest release, verified
  against the release's checksums, and says when the server is behind (the
  server is still upgraded by running the installer there). A CLI installed
  with Homebrew or winget is left to the package manager; the command prints
  the line to run. `--check` only reports.
- **Several servers.** `shipwick login --context staging` saves a second server
  under a name; `--context` or `SHIPWICK_CONTEXT` picks one for a command, and
  `shipwick context ls | use | rm | current` manage them. An existing config
  file keeps working as the context `default`.
- **Volume backups.** `shipwick backup` downloads an application's volumes as
  tar archives, `shipwick restore` puts one back into a stopped application.
  The agent reads and writes the volume through the replica's container, so
  nothing needs to be installed on the server. New endpoints
  `GET`/`PUT /applications/:name/volumes/:volume/archive` and
  `GET /applications/:name/volumes`; a restore of a running application is
  `409 APPLICATION_RUNNING`.
- **Notifications.** Set `SHIPWICK_WEBHOOK_URL` on the agent and it posts
  every deployment's outcome — succeeded, failed, rolled back — and every
  application that goes down or recovers to a Slack or Discord webhook, or as
  JSON to any HTTPS endpoint; `SHIPWICK_WEBHOOK_SECRET` signs the requests.
  `shipwick server status` shows whether one is configured.
- **Metrics history.** The agent records the CPU and memory of every running
  replica every 30 seconds and keeps a week; `GET
  /applications/:name/metrics/history?since=1h|24h|7d` serves it per replica,
  aggregated to chart size, for the dashboard to draw.
- **`pre_deploy`** in `deploy.yaml`: a command run from the new image, with the
  application's environment, before any replica of the new version starts —
  database migrations. If it fails, the deployment fails before anything was
  touched, and its last output lines are shown with the error.
- **`jobs`** in `deploy.yaml`: commands on a cron schedule (UTC), each in a
  one-off container from the application's image. `shipwick jobs` lists them
  with their last and next run, `shipwick jobs run` starts one now,
  `shipwick jobs logs` shows a run's output.
- **`shipwick run <app> -- <command>`** runs a command in a one-off container
  of the application, prints its output and exits with its exit code.

### Changed

- The agent creates `encryption.key` in its data directory on first start; back
  it up together with `shipwick.db`. Without it the database cannot be read, and
  the agent refuses to start against it.

### Fixed

- The agent, Caddy and dashboard containers of the production compose file now
  cap their logs at 3 × 10 MB each, like application replicas always did.
  Applied on the next `curl -fsSL https://get.shipwick.com | sh`.

## [0.2.0] - 2026-09-27

Before 1.0 a minor version may change how things work under the hood. This one
does: routing. Upgrading is still running the installer again, but this
upgrade recreates the Caddy container once, because it joins a second network.
Established connections through the proxy are cut at that moment; nothing else
is, and applications keep running throughout.

### Added

- **Applications reach each other by name.** Every application is `http://<name>:<port>`
  for the other applications on the server, no domain needed: `orders` calls
  `payments` at `http://payments:8080` and gets a healthy replica of the current
  version. Nothing outside the server can reach these names.
- **`volumes`** in `deploy.yaml`: named Docker volumes mounted into the
  replica, for databases and everything else that must keep its data. A volume
  belongs to the application and survives redeployments, rollbacks and
  `shipwick delete`.
- **`deploy.strategy: recreate`**: the running version is stopped before the
  new one starts, for applications whose two versions cannot run side by side.
  Required with `volumes`. A failed deployment starts the old containers again.
- **`${NAME}` placeholders** in `deploy.yaml` are filled in by the CLI from its
  environment or from `--env-file` before the file is validated or sent, so
  that secrets stay out of the file and the repository. An unset name is an
  error, never an empty value; `$${NAME}` is a literal.
- **Several applications in one command**: `shipwick deploy -f a/deploy.yaml
  -f b/deploy.yaml` deploys them in order and stops at the first failure.
  `validate` takes several files too.

### Changed

- **Rollouts no longer reload the proxy.** Caddy is told an application's
  name and asks Docker's DNS who carries it for every request; replicas take
  the name when they are ready and lose it when they stop. A rollout, a crash
  or a restart therefore changes nothing in Caddy's configuration, which used to
  be reloaded once per replica replaced — and a reload resets connections that
  are being established at that instant. Measured with a new connection per
  request and added latency, 18 consecutive rolling redeploys answered 15,774
  of 15,774 requests. A crashed replica now leaves the rotation at once instead
  of at the supervisor's next look.
- The names `agent`, `caddy`, `dashboard` and `localhost` can no longer be
  application names: they are Shipwick's own on the network applications share.
- The agent's Docker network is joined by a second one, `<network>-services`,
  created on startup.

## [0.1.1] - 2026-09-21

Found by installing 0.1.0 on real servers. The agent, the CLI and the dashboard
are unchanged; upgrade by running the installer again.

### Added

- The CLI can be installed with Homebrew: `brew install shipwick/tap/shipwick`.

### Fixed

- The installer checks that ports 80 and 443 are free before it changes
  anything, and says what holds them. It used to write its files, start half of
  the services and stop at Docker's error.
- Run again after a first run that did not finish, the installer says where the
  API token is; it used to show it only in the run that generated it.
- `SHIPWICK_HTTP_PORT`, `SHIPWICK_HTTPS_PORT` and the image overrides given to
  the installer are kept in `.env`, so an upgrade does not move the proxy back
  to the default ports.
- The installer works with BusyBox `wget` (Alpine without curl).

### Documentation

- What a deployment costs is stated as measured on a real server: connections
  being established at the instant Caddy's configuration is reloaded are reset —
  5 of 233 requests in the worst case, a new connection per request from 100 ms
  away. The earlier figure, 100 of 100, was measured over loopback, where this
  cannot be seen.

## [0.1.0] - 2026-09-20

The first release: production deployments on a single server, without
Kubernetes.

### Added

- **Agent** (`shipwick-agent`): a single static binary that drives the Docker
  Engine API directly, keeps its state in SQLite, and exposes a token-protected
  REST API. Deployment records are immutable.
- **`deploy.yaml`**: name, image, port, domain, replicas, env, health check,
  CPU and memory limits, restart policy. Strictly validated, with errors that
  name the field and what was expected.
- **Rolling deployments**: replicas are replaced one at a time, each only after
  it proved healthy, with at most one container above the desired count. A
  failed rollout is undone automatically; the application keeps serving.
- **Rollback** to any earlier successful deployment, with its full stored
  configuration, through the same engine as a deployment.
- **Health checks** over HTTP, at deploy time and continuously afterwards.
- **Supervision**: crashed and unhealthy replicas are restarted with backoff
  (1s, 2s, 5s, 10s, 30s), then marked `CRASH_LOOP`; replicas that disappear are
  recreated within about a second.
- **Caddy integration**: automatic HTTPS and routing for every application's
  domain, load balancing across replicas, configuration verified and restored
  continuously. Optionally serves the agent's API and the dashboard over HTTPS.
- **Metrics**: CPU and memory per replica and per application, against their
  limits.
- **CLI** (`shipwick`): `init`, `validate`, `deploy`, `redeploy`, `rollback`,
  `status`, `ps`, `logs`, `stop`, `start`, `delete`, `login`, `server status`.
  Made for terminals and for CI (`shipwick deploy --image …:$GIT_SHA`).
- **Dashboard**: overview, applications, deployments, servers, live logs;
  redeploy and rollback. The token never reaches the browser.
- **Installer**: `curl -fsSL https://get.shipwick.com | sh` sets up the agent,
  Caddy and the dashboard on a server, or only the CLI with `--cli`. Release
  binaries are verified against their checksums.

### Known limitations

- Secrets in `env` are stored unencrypted in the agent's SQLite file.
- One token per agent; no users or roles.
- When a replica crashes, one in-flight request may receive a 502.
- No volumes, and no custom Caddy directives.

[Unreleased]: https://github.com/shipwick/shipwick/compare/v1.1.1...HEAD
[1.1.1]: https://github.com/shipwick/shipwick/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/shipwick/shipwick/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/shipwick/shipwick/compare/v0.10.0...v1.0.0
[0.10.0]: https://github.com/shipwick/shipwick/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/shipwick/shipwick/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/shipwick/shipwick/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/shipwick/shipwick/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/shipwick/shipwick/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/shipwick/shipwick/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/shipwick/shipwick/compare/v0.5.1...v0.6.0
[0.5.1]: https://github.com/shipwick/shipwick/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/shipwick/shipwick/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/shipwick/shipwick/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/shipwick/shipwick/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/shipwick/shipwick/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/shipwick/shipwick/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/shipwick/shipwick/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/shipwick/shipwick/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/shipwick/shipwick/releases/tag/v0.1.0
