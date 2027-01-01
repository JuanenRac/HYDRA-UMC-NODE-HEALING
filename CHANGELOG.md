# Changelog

All notable changes to this project are documented here.

## [Unreleased]

### Fixed

- **The fencing example points at routes that exist:** HYDRA-UMC-SERVER (port 3000) offers `hold` and `state` for the nodes listed in its `nodeStop.robots`; only `held` counts. The token file needs a token that server accepts.
- **A node that comes back is left alone:** when it recovers while the first attempt is still under way, the following attempts are cancelled too; before, up to four more went out to a healthy node, each asking its robot to hold.
- **A recovery that is still due is no longer lost:** after the retries run out, and while it waits for the fencing by lease time, the cooldown, the budget or the lease of the healer, it is looked at again every `--recover-recheck` (1 minute; 0 gives up as before) for as long as the node stays down. The cooldown and the budget are spent only when a request really leaves, and a node removed from the registry is dropped.
- **A standby watchdog asks nothing of the robots:** the lease of the healer is checked before the fencing, not after it.
- **The fencing example can be used:** `fencing.example.json` no longer starts with a byte order mark, and the fencing, events and registry files are read when they have one.
- **A power cut no longer stops the start with `--snapshot-file`:** every line is synced to disk, and a file whose last line is damaged is kept aside as `PATH.damaged-N` while a new chain starts, with a warning.
- **A state that could not be published is sent again:** the latest retained state of each node is retried until the broker takes it.

### Added

- The watchdog publishes its own availability (retained `online`/`offline`, also as its MQTT last will) on `<topicPrefix>/watchdog/availability` when the events are on.
- The systemd unit reads `/etc/hydra-umc-node-healing/fencing.env`, so `--fencing-config` can be given to the installed service; the start and `--check-config` say plainly when no node can be recovered. Recovery still needs a cell that serves the two routes of the fencing file.

## [0.3.0] - Wider secret redaction that leaves source code readable

### Changed

- The README files in the eight languages state the current number of automated tests, 254.

### Added

- A screenshot of the command line in the README, in the eight languages, from a real run with made-up sample data.

- READMEs: the safety note says which real machines motion commands have moved (a 3D printer and a pick and place machine, not a CNC or a laser).

### Fixed

- **The secret redaction covers more formats:** `-P` of `mosquitto_pub`/`sub`, `sshpass -p`, `curl -u user:password`, passwords named in other languages, `wpa_psk`, `wifi_pass`, `auth_key`, `access_key`, `?key=` in an address, "the password is ..." and the keys of Google, Stripe, GitLab, HuggingFace and Telegram.
- **The secret redaction leaves source code readable:** `token = open(path)`, `self.token = token`, a type annotation, a comparison and `"Bearer " + token` are no longer altered.

## [0.2.9] - Current project tools and file headers

### Added

- **More tests of the edges and the failures:** the journal (line endings, no backups, a damaged line, a path that is a directory, a chain that continues from a backup), the lease client (defaults, answers that are not a grant, a lost connection, the proof on a request, the renewal interval floor), the recovery window, the file hash, the clipping of a text on characters, the swarm registry defaults and the helpers of the command line. All are deterministic and run offline.

### Changed

- The lock of the shared tools records the current text of `tools/status_lights.py` and `tools/universal_readme_check.py`.
- The name and e-mail of the author are now in the file headers.

- **The shared project tool is refreshed:** `doctor` counts a CHANGELOG note written right under the version heading, and the ecosystem release check reports a clear problem when `repositories` is not a list.
- **The README is regenerated from its source:** the iOS app is listed as SwiftUI in the related repositories, in the eight languages.

## [0.2.8] - Hardening and fixes

- **The shared tool lock no longer names the removed workflow:** `tools/shared_tools.lock.json` drops `dashboard-dispatch.yml`, which is not part of the repository any more.

- **No workflow runs on a timer any more:** the scheduled triggers (and the notice sent to the central dashboard, where there was one) are removed, so GitHub Actions only works on the software of this repository when it changes or when a person starts it.

- **A web page can no longer use this service through the browser of its own machine:** with no token configured, a page opened on the same computer could point its domain at 127.0.0.1 (DNS rebinding) and reach the HTTP API. While the service listens on loopback with no token, a request whose `Host` or `Origin` header does not name this machine now gets `421`; `HYDRA_UMC_NODE_HEALING_ALLOWED_HOSTS` lists other names to accept (comma separated). A service with a token is not affected.

- **Fencing by lease no longer gives work away on the clock alone:** a node the watchdog cannot reach may be healthy and its robot still renewing the lease, so the same mission would run in two cells. In `lease` mode the watchdog now needs `leaseStatusUrl` (`{"secondsSinceRenewal": N}`, new) or the explicit declaration `"leaseRenewalFollowsNode": true`; a fencing file with neither refuses every recovery until one of them is added. Tests added.

## [0.2.7] - The recovery cooldown and budget can survive a restart

- **The recovery cooldown and budget can survive a restart:** with `-journal`, every allowed recovery request is written as a `recovery` line, and `-journal-restore-budget` (off by default) reads the recent ones back at start, so a watchdog restarted in a loop does not start each time with a full budget. Tests added.
- **Token and secret files saved with a byte order mark are read:** a file written by an editor of Windows as "UTF-8 with BOM" kept the mark in front of the fencing token or the shared secret of the swarm, so the other side refused it. The mark is dropped now; a UTF-16 file is refused. Test added.

## [0.2.6]

- **The fencing client does not follow redirects:** a cell that answered a state request with a 301, 302, 307 or 308 sent the client on to another host, and the state read there could confirm a stop. A redirect is now an answer that is not 200, so the robot is not confirmed. Test added with a second server that must not be asked.
- **A host name that starts with `127.` is no longer taken for the local machine in the fencing configuration:** `http://127.cell.example.com/...` passed the plain-http rule and the fencing token would have travelled unencrypted to another machine. The host counts as local only when it is `localhost` or an address that parses as a loopback address (the whole 127.0.0.0/8 block and `::1`). Tests cover the names and the addresses.
- **The SDK pin and the shared tools are up to date:** the SDK dependency names the newest release tag, and the shared tools are the canonical copies again.
- **The fleet simulation reads the final states while the watchdog still runs:** stopping the watchdog cancels a poll that is in flight, which reads as unreachable, so two simulation tests failed now and then on a slow runner; they now wait for the expected states before stopping.
- **More tests for the MQTT clients, the redaction forms, the swarm refresh loop and the event target, a simulated fleet and a coverage floor:** 40 new tests send the hand-written MQTT packets and both clients through a scripted broker that refuses, hangs up, goes silent, answers with something else and sends what is not the reader's own; they cover the JSON and line forms of the redaction, the refresh loop of the swarm registry against a SWARM-SYNC that changes, fails and recovers, and the credential files of the event target. A `Simulation bench` workflow runs the real watchdog and reactor against simulated services (steady, stuck, bouncing, dead, lying) and a simulated orchestrator with the race detector on, and a `Coverage` workflow fails when the statement coverage falls under its floor.

- Build version synchronized with `hydra-umc.project.json` and the repository-native version source.

## [0.2.5] - **README: the platform statement:** a note says that where the README speaks of the CM5 it means the pilot bench that runs today, and that the target platform of HYDRA-UMC, an NVIDIA Jetson Orin NX 16 GB, is a design that has not been built or tested.
- A versioned snapshot of the health of each node, in a chain of hashes (--snapshot-file, off by default): every change of state writes one healing-snapshot/1 document (identity, growing sequence, component versions, hash of the... (and 2 more changes)

- **A versioned snapshot of the health of each node, in a chain of hashes (`--snapshot-file`, off by default):** every change of state writes one `healing-snapshot/1` document (identity, growing sequence, component versions, hash of the registry, health, last actions, and the jobs the node holds) to an append-only file where each line carries the hash of the one before; `--snapshot-verify` checks a file. The document has no date. A document without identity, sequence, versions or health is refused.

- **The state of the mission queue is read, read only:** with `missionState` in the events file the watchdog reads the retained `job-dispatch-state/1` of JOB-DISPATCHER from the broker and names in the snapshot the jobs a node holds. A state that cannot be read is left out, never taken for "nothing held". The hold request of the fencing now carries `robot` next to `node`, which is what the hold route of the safety zones takes.

- **The build test of the repository compiles only on CI or when allowed:** for the stacks that compile (`rust`, `go`, `android`, `flutter`, `firmware-c`), `tools/build_test.py` prints `BUILD_TEST=SKIPPED` with exit status 2 on a plain PC, never a pass; `ALLOW_LOCAL_BUILD=1` allows it and a CI runner always may. The `python` and `node` stacks are not locked.

## [0.2.4] - Fencing is mandatory by default before a recovery is requested, and the watchdog follows the typed Watch() stream of the orchestrator and the job dispatcher on loopback with documented registration and tests of the stream

- **The `Watch()` stream uses the typed stubs:** the vendored gRPC stubs now declare `rpc Watch(Empty) returns (stream HealthReport)` (regenerated from the shared contract) and the watchdog follows the typed stream instead of a hand-made stream call.
- **Documented: ORCHESTRATOR and JOB-DISPATCHER serve `Watch()` on loopback:** the integration contract says how to register them (`address` `127.0.0.1:50114` and `127.0.0.1:50090`, the name that has to match, `"watch": true`) and that the connection is loopback without credentials by decision; `nodes.example.json` lists both.
- **Tests of the stream against a typed test server:** a node name that differs from the registered one is `INVALID`, and a stream that drops is followed by an immediate check and then reconnects when the node comes back.

- **Changed: fencing is now mandatory by default (this changes the behaviour of 0.2.3).** Before, a recovery was requested without any confirmation unless a fencing file turned fencing on. Now, with `-orchestrator-url`, a recovery is requested only after the cell confirms that the robots of the node are safe. Without `-fencing-config` nothing is requeued at all: every recovery is refused, logged and counted (`hydra_node_healing_fence_refused_total`). A fencing file that does not say `"enabled"` keeps fencing on. The only way back to the old behaviour is to declare it on purpose with `"enabled": false` (and, if wanted, `"disabledReason"`) in the file: the reason is written to the log at start-up with a warning, `-check-config` prints a warning, and `/metrics` shows `hydra_node_healing_fencing_enforced` (1 or 0) and `hydra_node_healing_fencing_info{mode,reason}`. `fencing.example.json` now ships with `"enabled": true`. Tried against stand-in cells only.

## [0.2.3] - Nodes registered from the swarm announcements, a fencing step before any recovery and a streaming watch of the health reports

- **The registry can be completed from HYDRA-UMC-SWARM-SYNC, off by default (`-swarm-config FILE`, `swarm.example.json`):** the watchdog reads `GET /state` of SWARM-SYNC and adds the nodes announced under `healing/node/<name>`. Each announcement carries an HMAC-SHA256 signature that only the holders of the operator's key can make, and goes through the same checks as a line of the file; one that fails them is left out and counted, the static registry wins over an announced entry of the same name, a read that fails leaves the nodes as they were and a SIGHUP merges again. A misspelt key in the file is refused. Tried against a stand-in SWARM-SYNC.
- **Fencing before a recovery, off by default (`-fencing-config FILE`, `fencing.example.json`, needs `-orchestrator-url`):** a recovery request is sent only after the cell confirms that the robots of the node are stopped, held or isolated (it is asked to hold them and its state is read), or, in lease mode, after the node has been failing for longer than the lease of the robot plus a margin. Any doubt (no answer, an error, a body that is not understood, another state, a timeout) is a refusal: nothing is requeued, the refusal is logged and counted (`hydra_node_healing_fence_refused_total`) and the bounded background retry asks again. Without the file the recovery works as before. Tried against a stand-in cell; the routes of the real cell are not defined yet.
- **The server-streaming `Watch()` of the health service, off by default (`"watch": true` in an entry with an `address`):** the watchdog takes the reports of the node as they arrive instead of waiting for the next poll; the poll stays as the safety net, a broken stream is followed at once by a check, and a node that answers `UNIMPLEMENTED` is polled as before. Tried against a stand-in gRPC server; no node serves the method yet.

## [0.2.2] - Every health transition published as an event, an incident proposal after a long outage and a file tree that lists the events example

- **Events of the watchdog over MQTT, and proposals of a maintenance incident, both off by default (`--events-config FILE`, `events.example.json`):** with `mqtt.enabled` in the file every transition of a node is also published, as an event envelope of the SDK, on `<topicPrefix>/<node>/state` (retained), so the Studio, the watch, the phone and the dashboard can show the alerts; with `incidentProposals.enabled`, a node that stays down for the time in the file gets ONE proposal in the form of the SDK's maintenance incident on `<topicPrefix>/<node>/incident-proposal`. It only proposes: nothing is opened or stopped, and the part that reads the proposals is not built yet. Publishing goes through a bounded queue and never delays the polling; a broker off this machine needs TLS or an explicit `allowPlaintext`; `GET /metrics` counts what was published, failed and dropped. `-check-config` also checks the file. Tested against a stand-in broker only.

- **The network and system libraries move to releases without known advisories:** `golang.org/x/net` 0.62.0, `golang.org/x/sys` 0.49.0 and `golang.org/x/text` 0.43.0. They need Go 1.26, so the minimum Go of the project goes from 1.25 to 1.26 (`go.mod`, the README and the contributor guide).

- **A lease for the healer: only one watchdog asks for the recovery of a cell.** `--healer-cell CELL` (with `--orchestrator-url`; `--healer-id` and `--healer-lease-ttl` are optional) makes the watchdog take the lease `healer-of-<cell>` at the orchestrator, renew it every third of its time and give it up when it stops. A recovery is requested only while it holds the lease and carries the proof; a watchdog that does not hold it keeps watching and logging and asks for nothing, and one whose request is refused because of the lease does not retry. Without the option nothing changes.
## [0.2.1] - The gRPC library moved to its patched release

- **The gRPC library moves to its patched release:** the transport library goes from 1.83.1 to 1.83.2 (a security fix in the same minor version), with the network, system and text libraries it requires; the behaviour of the watchdog does not change.
## [0.2.0] - The vulnerability check of the Go libraries, staticcheck in the CI and the universal README

- **The notes of the project manifest no longer carry a hand-written test count:** the counts went out of date at every change; the number of tests is stated by the README, which is checked against the code.
- **README in the universal layout:** the README and its seven translations follow the layout that the four families share (22 sections in a fixed order), with an architecture picture and a repository-structure picture drawn from `docs/architecture.json` and `docs/structure.json`; the CI validator checks both pictures and the file tree.

- **The CI looks for known vulnerabilities of the Go libraries (it only warns):** `govulncheck` runs after `staticcheck` and writes a warning in the log when it finds some, without failing the check, because the standard library of the runner can have vulnerabilities that this code does not call.
- **The layout of the README is checked in the CI:** the validator runs `tools/universal_readme_check.py` and lists, as a warning, what differs from the universal layout of the README.
- The Go module is named `github.com/JuanenRac/HYDRA-UMC-NODE-HEALING`, with the same capitals as the repository and the other Go modules of the family (it was in lower case).
- CI runs `staticcheck` and fails when `go mod tidy` would change `go.mod` or `go.sum` (both are clean today).

## [0.1.9] - Every node is polled on its own and a status endpoint for the watchdog itself

### Firmware and protocol

- **Every node is polled on its own.** A tick starts a poll only for the nodes whose previous poll has finished and does not wait for the others, so a node that answers slowly or not at all (up to attempts x check timeout plus the back-off, which can be longer than the interval) no longer delays the detection of the rest, and its polls do not pile up. `Run` still waits for the polls in flight before it closes the connections. The comment of the retry policy now states the real worst case.
- **Shared secret redaction** (`src/redact`): a Go port of the common module, passing the same 35 shared vectors (`src/redact/testdata/vectors.json`). The journal redacts everything it writes and the detail of an HTTP probe (which can quote what a node answered) is redacted before it is stored or shown. Go's regexp has no look-behind, look-ahead or back-references, so those are done by hand; the one visible difference is that a password inside a URL is only recognised up to 1000 characters.

### Programs and windows

- **The journal is off by default in the systemd unit**: the unit reads `HYDRA_UMC_NODE_HEALING_JOURNAL_ARGS` from the optional `/etc/hydra-umc-node-healing/journal.env`; putting `--journal /var/lib/hydra-umc-node-healing/journal.jsonl` there turns it on (the OS installer writes it with `--journal`).

### Tests, builds and checks

- A contract test against the real HYDRA-UMC-ORCHESTRATOR binary (`HYDRA_UMC_ORCHESTRATOR_BIN`, or the build of the repository next to this one; skipped when there is none): the recovery request the reactor sends requeues the missions of the node that fell and only those, and a wrong token is refused once instead of retried.
- **A status endpoint for the watchdog itself**: `-listen HOST:PORT` serves `GET /health` (liveness: version, uptime, number of nodes, no names) and `GET /metrics` (Prometheus text: the status of every node, last check, check duration, checks, transitions, recovery requests sent). It binds loopback unless `-status-token` / `STATUS_TOKEN` is set, which `/metrics` then demands. Off when `-listen` is empty.
- **Reload and config check**: `kill -HUP` reads the node registry again; a registry that does not load or validate is refused and the nodes stay as they were, and a node that stays keeps its state (no invented transition). `-check-config` validates the registry given with `-nodes`, prints a summary and exits.
- Tests: the status endpoint, the reload, the kept connections (one connection for five polls, a node that goes away and comes back) and the command line (`-check-config`, the open endpoint refused).
- **The node registry can come from the service registry**: `-nodes-from-ports PATH` reads `contracts/ports.yaml` of the SDK and prints a registry (`name`, `healthUrl`) for every service that has a port and a health path, listing on stderr the ones it leaves out because there is nothing honest to ask them; a test checks that `nodes.example.json` uses the registry ports when the SDK is checked out next to this repository. Tested; never run against the services of a real CM5.
- **Persistent journal.** `-journal PATH` writes every transition, recovery request and held-back request as one JSON line, each carrying the SHA-256 of the previous one, rotated by size (`-journal-max-bytes`, `-journal-backups`), the chain continuing across files and restarts. `-journal-verify` checks it and says where it breaks. A line that cannot be written is reported and never stops the watchdog. The systemd unit keeps it in its state directory. Off by default.
- Building no longer changes the version; raising it is the explicit `bump` command (`python tools/hydra_project_tool.py bump`). The build scripts only report the version they built, and CI fails if a build script runs a bump.

### Documentation

- The build and run guide says what the scripts do now (they never change the version), the recovery safeguards in front of `-orchestrator-url`, and that a node is probed over HTTP or gRPC depending on its entry; the architecture text lost a duplicated phrase; the README says the same in the eight languages.

### Other changes

- **Connections kept between polls**: a gRPC node is polled over one `grpc.NewClient` connection per address instead of dialing and closing every tick (the deprecated `DialContext` / `WithBlock` are gone); a connection that fails is dropped so the next attempt dials from scratch, and the ones of nodes removed by a reload are closed.
- `RunRepair` / `RepairStep` stay unused by the watchdog: their record callback is in memory, so the claim of evidence that survives a crash does not hold; they are marked experimental in the code.

## [0.1.8] - Headers for the health probe and documentation that matches the folders

- The banner follows the animated style of the ecosystem banners, with the name, the kind and the technologies of the project.
- **Headers per registry entry for the HTTP probe** (`"headers"`, up to eight, only with a `healthUrl`): a health route that wants a token can now be watched; the values are never logged and the headers of the connection itself are refused.
- **The Related Projects line of HYDRA-UMC-SERVER no longer says that the healer monitors its live instances:** it can watch the health endpoint like any other node of the registry, and the example registry does not include it (eight languages).
- **The READMEs no longer say that `docs/` and `images/` were pruned** (they exist); the paragraph lists the folders that really are not there, in the eight languages.
- **The roadmap of the READMEs is this project's own** (audit journal, faster probe, observability and registry reload, contract test and single-healer lease), in the eight languages; it was the roadmap of the whole ecosystem.
- Tests only: the polling loop and its stop on shutdown, the default recovery safeguards, the retry fall-back for an invalid policy, the bounded background retry (a refused request is never retried, a dead orchestrator is asked a fixed number of times), recovery refusal on shutdown, and the outcome of every answer the orchestrator can give are now asserted.
- Added `tools/hydra_project_tool.py`: the same `validate`, `test`, `version`, `status` and `bump` commands in every repository. The checks run with `HYDRA_UMC_CI=1` and fail if the version changes; only `bump` changes it.

## [0.1.7]

- Build version synchronized with `hydra-umc.project.json` and the repository-native version source.
- The licence is written as GPL-3.0-or-later in every header and in the package metadata.

## [0.1.6] - Recovery now needs proof, a dispatch node and a budget

- **Guarded recovery:** one failed look used to requeue a node's missions at once, including on the first observation after start-up and for a service that merely answered 401 or 404. A recovery is now requested only after the node has stayed down for 15 seconds (any change of state in between cancels it), never during the first 60 seconds after the watchdog starts, at most once per node every 5 minutes and three times per 10 minutes overall (past that it only logs, as a circuit breaker). New flags `--recover-confirm-after`, `--startup-grace`, `--recover-cooldown` and `--recover-budget` tune the limits.
- **Dispatch nodes:** the registry names are watched SERVICES, while the Orchestrator requeues the missions of a DISPATCH node, so recovery used to be a silent no-op. An entry now carries a `dispatchNode`; entries without one are only logged. The number of requeued missions the Orchestrator reports is logged.
- **Health classification:** an HTTP health URL that answers a redirect or a 4xx is now `MISCONFIGURED` and never triggers recovery (it used to be treated like a dead node); a node that reports itself unhealthy can now trigger it; a queue that reports `persistenceHealthy: false` is `DEGRADED` instead of healthy.
- **Token:** `ORCHESTRATOR_TOKEN` is no longer a flag default (so `-h` and usage errors no longer print it) and the systemd unit reads it from the orchestrator's environment file; a 401/403 is reported once with a clear message and is not retried. The unit also starts after the orchestrator.
- **Logs and config:** passwords in a health URL stay out of log lines, node and dispatch names and addresses are validated at load, an entry with both an address and a health URL is refused, and a recovery request in flight is cancelled when the node comes back or the process stops.
- **Example registry:** `nodes.example.json` watched two services over gRPC although no service of this ecosystem implements the gRPC health service (they would be reported unreachable for ever); it now lists the services that answer HTTP (`/health` or `/stats`), and a test keeps it that way.
- **Build and docs:** `go mod tidy` applied, the README features describe what the watchdog really does (polling every 5 seconds, no thermal data, no restarts, no alerts yet), the unit comments are current, and the manifest maturity reads functional (59 tests).

## [0.1.5] - Probes services over HTTP and presents its token to the orchestrator

- **`healthUrl` in the node registry:** an entry can name an `http://` or `https://` URL instead of a gRPC `address` (`src/watchdog/httpprobe.go`). One `GET` is classified: 2xx healthy (a JSON `status` of `degraded`, `unhealthy` or `down` is honoured), 5xx unhealthy, no answer or a timeout unreachable and retried like a gRPC failure, a redirect or a 4xx invalid and never retried, a JSON `name` that differs from the registry name invalid. Redirects are never followed and the body read is capped at 64 KB. Before this every node was probed over a gRPC `HealthService` that no service of the ecosystem implements, so a healthy service was always reported `UNREACHABLE`. An entry needs an `address` or a `healthUrl`, and a `healthUrl` must be `http` or `https`.
- **Bearer token to the orchestrator:** `-orchestrator-token` (default: the `ORCHESTRATOR_TOKEN` environment variable) is sent as `Authorization: Bearer` on every recovery request, which an orchestrator listening on a network address now requires.
- **Node names are escaped** as one path segment in `POST /nodes/<name>/recover`, so a name with a slash or a question mark can no longer address another route.
- `nodes.example.json` watches the orchestrator through its `/health` route. 11 new tests (48 in all): every answer of the HTTP probe, redirects, refused connections, slow nodes, retry behaviour, one transition per change, registry validation, the token and the escaping.

## [0.1.4] - Reversible-only repair plans

- **`RunRepair` (`src/watchdog/repair.go`):** an automatic repair plan is refused whole, before
  anything runs, if any step is not marked reversible or has no rollback. Before each step
  the rollback decision is recorded; if a step fails, every step already applied is rolled
  back newest first, and a rollback that itself fails is recorded without stopping the
  others. Five new tests.

## [0.1.3] - a bounded background retry when Orchestrator is briefly down

- 
  a recovery request was tried exactly once, at the moment of the
  transition - if Orchestrator itself happened to be unreachable at that
  exact instant and the node then just stayed down (no FURTHER transition,
  since its classification never changes tick to tick while it stays
  unreachable), nothing ever repeated the request once Orchestrator came
  back. `OrchestratorReactor` now starts a bounded, backed-off background
  retry (new `RecoveryRetryPolicy`, default 5 attempts from 2s up to 30s -
  reuses the same deterministic `RetryPolicy` already used for per-tick
  node checks) whenever its own first synchronous attempt fails; the retry
  is cancelled by any later transition for that same node - it already
  recovered on its own, a fresh Unreachable/Invalid event supersedes it, or
  a later background attempt already succeeded - so exactly one retry
  loop, and one effective recovery, is ever in flight per node.
  `OrchestratorReactor` must now be used as `&OrchestratorReactor{...}`
  (the pending-retry bookkeeping needs one real, shared instance); `main.go`
  updated. 3 new regression tests reproduce the finding's own exact
  scenario: a temporarily-down Orchestrator with no further node
  transition, a node recovering on its own cancelling the pending retry,
  and a newer transition superseding an older pending one. `go test
  -mod=readonly ./...`: all passing.
- **`OrchestratorReactor`'s default HTTP client now has a real timeout**
  (`defaultRecoveryTimeout`, 5s) - it used to fall back to
  `http.DefaultClient`, which has no timeout at all. If Orchestrator
  itself is hung - the most likely scenario during a real incident -
  the recovery POST could block forever per unhealthy-node transition,
  leaking a goroutine exactly when the system is most compromised. New
  regression test proves a server that never responds no longer blocks
  `OnTransition` past the default timeout.
- Added a "Honesty check" paragraph right after the badges in
  `README.md` and all 6 translated READMEs, naming the real modules
  (`src/watchdog/watchdog.go`, `src/watchdog/retry.go`,
  `src/watchdog/orchestrator_reactor.go`, `src/config/config.go`) and
  the real test count (32 passing, real gRPC round-trips over real
  loopback sockets). States plainly that the node registry is a static
  JSON file, not a live HYDRA-UMC-SWARM-SYNC query, since that project
  has no real API yet either. Docs-only, no version bump.

## [0.1.2] - Real recovery wiring to HYDRA-UMC-ORCHESTRATOR

- **`src/watchdog/orchestrator_reactor.go`** (new) - `OrchestratorReactor`
  fills the exact seam `watchdog.go`'s own comment has named since
  `Reactor` was introduced: "swap `watchdog.LogReactor` for a real
  implementation once ORCHESTRATOR has something to call." It now does -
  `HYDRA-UMC-ORCHESTRATOR`'s own `POST /nodes/:node/recover` (real since
  that repo's own 0.0.4). Real logging happens unconditionally first
  (the same visibility `LogReactor` already provided must never regress);
  a recovery request only fires for a transition INTO
  `StatusUnreachable`/`StatusInvalid` - not `Degraded` (still alive,
  still doing real work) and not a recovery-to-`Healthy` transition
  (nothing to recover from). Honest, undisguised coupling: this
  forwards `Node.Name` as-is to Orchestrator's own node-name space -
  whoever writes `nodes.json` is responsible for keeping the two
  consistent, this file does not invent a translation between them.
- **`main.go`** - new `--orchestrator-url` flag; omitted, behavior is
  unchanged from before this existed (`LogReactor`, detection-only).
- 6 new tests (`src/watchdog/orchestrator_reactor_test.go`, real HTTP
  against `httptest.NewServer`) - 28 total.

## [0.1.1] - The 0.1.0 fix was still wrong: this binary refuses to run with zero nodes

- **`systemd/hydra-umc-node-healing.service`** - dropped the "watching
  zero nodes" framing entirely. Live-verified on the real CM5: `config.
  LoadNodes()` itself refuses an empty registry ("is empty - nothing to
  watch") and exits 1, so 0.1.0's `nodes.json` = `[]` auto-restart-looped
  exactly like the permission bug it was meant to fix, just with a
  different error. There is genuinely no real HealthService-speaking
  node anywhere in this ecosystem yet (this repo's own
  `nodes.example.json` targets 3 services that don't run one), so this
  binary correctly has nothing it can watch today. `HYDRA-UMC-OS`'s
  `install_node_healing.sh` now installs the capability only (binary +
  unit, matching `install_vision_streamer.sh`'s own pattern) and does
  NOT create a registry or enable/start the service - see that script's
  own printed instructions for what to do once a real node exists.

## [0.1.0] - Real bug found on this device's first live install: the node registry lived somewhere this service couldn't read

- **`systemd/hydra-umc-node-healing.service`** - the node registry path
  moves from `/etc/hydra-umc/node-healing/nodes.json` to
  `/etc/hydra-umc-node-healing/nodes.json`. Live-verified failure on the
  real CM5 this was first installed on: `/etc/hydra-umc/` is `0750
  root:hydra-umc-agent` (see `install_local_agent.sh` in HYDRA-UMC-OS),
  and this service's own unprivileged systemd account is in neither, so
  it could never traverse into that directory to open its own `--nodes`
  file - `permission denied` on every start, `systemd` auto-restart-
  looping forever. A plain `os.Open()` by this process is not the same
  as a `systemd` `EnvironmentFile=` directive (read by `systemd` itself,
  as root, before it drops privileges) - other services under
  `/etc/hydra-umc/` get away with the shared tree only because they never
  open a file under it themselves.

## [0.0.9] - Real CM5 deployment

- **`src/watchdog/retry.go`** - retry backoff now caps before a duration
  doubling could overflow. Extreme but valid retry-policy bounds remain
  finite and cannot become a negative delay that alters watchdog retry
  behaviour. Landed just ahead of this build, so it ships as part of
  0.0.9 rather than its own version bump.
- **`systemd/hydra-umc-node-healing.service`** (new) - unit for
  `HYDRA-UMC-OS/provisioning/install_node_healing.sh` (new, that repo),
  which builds this pure-Go binary on-device. Starts watching an
  intentionally EMPTY node registry (`/etc/hydra-umc/node-healing/nodes.json`
  = `[]`), not this repo's own `nodes.example.json` - that file lists
  HealthService gRPC endpoints for HYDRA-UMC-ORCHESTRATOR/VISION-NODE/
  COGNITIVE-NODE, none of which run as real services on this CM5 yet
  (real, separate future work). Watching zero nodes is an honest starting
  state; add real entries by hand as those nodes come online, rather than
  shipping a registry that would only ever report every node unreachable.

## [0.0.8] - New docs/ reference set

- **`docs/ARCHITECTURE.md`, `docs/BUILD_AND_RUN.md`,
  `docs/INTEGRATION_CONTRACT.md`** (new) - a real architecture overview
  (this is a decision-only health/recovery-eligibility engine, never
  itself authorized to restart/reflash/reconfigure a node), the real
  build-test-then-release flow (`build-test.sh/.bat` for the
  deterministic, non-versioning check; `build.sh/.bat` for a real
  release), and the real integration contract a future adapter must
  honor (versioned health snapshots, stable node identity, idempotent
  repeated observations, authenticated/auditable authority required for
  any real actuation). All 7 README language files' own directory tree
  updated to reference the new `docs/` folder. Documentation-only - no
  code changed. 21/21 tests still passing.

## [0.0.7] - `LoadNodes` rejects a duplicate node `name`

- **`src/config/config.go`** - `LoadNodes` validated an empty `name` and an empty `address` per entry but never checked a `name` against the other entries in the same registry. `Watchdog.state` (`src/watchdog/watchdog.go`) is keyed by `Node.Name` alone, so two registry entries sharing a `name` with different `address` values (a realistic copy-paste mistake when adding another instance of a node) would silently share one map slot - whichever node polled last would overwrite the other's classification, and a real failure could end up masked behind the other node's healthy status. `LoadNodes` now tracks every `name` it has already accepted and returns an error naming both the offending entry's index and the earlier entry it duplicates as soon as a repeat is seen, instead of building a registry that two different nodes silently fight over.
- New `TestLoadNodes_DuplicateName` in `src/config/config_test.go` builds a two-entry registry that shares a `name` with different `address` values and asserts `LoadNodes` returns a non-nil error naming the duplicated `name`. All existing `config` and `watchdog` tests pass unchanged (18 tests total).

## [0.0.6] - Real v0: bounded retry policy + rejection of an unverifiable node identity

- **`src/watchdog/retry.go`** (new) - `RetryPolicy{MaxAttempts, BaseDelay, MaxDelay}`, `Validate()`, and `Backoff(attempt)`: deterministic exponential backoff (no jitter, directly assertable in tests) capped at `MaxDelay`. `DefaultRetryPolicy()` (3 attempts, 250ms base, 2s cap) is bounded so a fully-exhausted retry for one node can never push a poll tick past the next one.
- **`src/watchdog/watchdog.go`** - `checkNode()` split into a retry loop (new) wrapping `attemptCheck()` (the old `checkNode` body): a transport-level failure (dial/RPC error) is retried up to `RetryPolicy.MaxAttempts` times with `Backoff()` between attempts before the node is classified `UNREACHABLE`, masking transient network blips within one poll tick without an open-ended loop.
- **`src/watchdog/watchdog.go`** - new `StatusInvalid`: a node that answers the RPC but omits `NodeIdentity` or self-identifies under a different name than the one it was registered under is classified `INVALID` and never trusted or retried - unlike a transport failure, no amount of retrying fixes a node that cannot correctly say who it is.
- `Watchdog.RetryPolicy` field (defaults to `DefaultRetryPolicy()` in `NewWatchdog`); a policy that fails `Validate()` falls back to the default rather than silently disabling retries.
- 12 new tests: `RetryPolicy.Validate()`/`Backoff()` (boundaries: `MaxDelay == BaseDelay`, `attempt <= 0`, cap reached exactly), a real gRPC integration test where a node starts mid-retry-window and the transient failure never reaches the Reactor, a bounded-time test proving retry exhaustion stays close to the sum of its own backoffs, and two real gRPC tests for `StatusInvalid` (missing identity, mismatched identity) confirming the rejection is immediate, not retried. 17 tests total.
- Fixed `build.sh`: called `bump_manifest_version.py` (no `--sync`) before `bump_version.py`, double-bumping the native version one step ahead of the manifest - reordered to match `build.bat`'s already-correct native-bump-then-sync sequence.
- Real verification beyond the test suite: ran the compiled binary against `nodes.example.json` (no real nodes running) and confirmed each entry now takes visibly longer to reach `UNREACHABLE` (the retry+backoff window), not an instant single-attempt failure.

## [0.0.5]

- Build version synchronized with `hydra-umc.project.json` and the repository-native version source.

## [0.0.4]

- Build version synchronized with `hydra-umc.project.json` and the repository-native version source.

## [0.0.3] - Source layout: `src/` instead of `internal/`, unused folders removed

- Moved `internal/healthpb`, `internal/watchdog` and `internal/config`
  (added in 0.0.2) to `src/healthpb`, `src/watchdog` and `src/config` -
  this repo's real source now lives where the README always said it
  would (`src/`), rather than introducing a second, competing location.
  `main.go`/`version.go` stay at the repo root as the entry point.
- Removed the empty, unused `docs/`, `images/` and `scripts/` folders while
  there was nothing real to put in them; real content can recreate them later.
- `run.sh`/`run.bat` now forward CLI arguments (`"$@"`/`%*`) to the
  compiled binary - a gap from 0.0.2 (the README already showed
  `run.bat -nodes ...`, but the script silently dropped the flag).
- `build.sh`/`build.bat` and `run.sh`/`run.bat` no longer close their
  window immediately on exit: `build`/`run.bat` now `pause` (including
  on a failed build), and `build`/`run.sh` set an `EXIT` trap that
  prompts before closing - but only when stdin is actually a terminal
  (`[ -t 0 ]`), so CI/piped/non-interactive runs are unaffected.
- Verified for real: `go build ./...`, `go vet ./...` and `go test ./...`
  all clean after the move (import paths updated accordingly); `build.sh`
  run for real end-to-end (version bump + compile) after the trap change,
  confirmed it does not hang non-interactively.

## [0.0.2] - Real detection: node polling over the shared gRPC health contract

- **`src/healthpb/`** - Go stubs generated from the ecosystem-wide
  `hydra.common.v1` contract (`HYDRA-UMC-ORCHESTRATOR/proto/hydra_common.proto`),
  vendored locally rather than pulled as a shared Go module dependency
  between repos (each consumer generates its own bindings - see that
  proto's own `proto/README.md`).
- **`src/watchdog`** - the real polling loop: dials every registered
  node over gRPC, calls `HealthService.Check()`, classifies the result as
  `HEALTHY` / `DEGRADED` / `UNHEALTHY` / `UNREACHABLE` (the last one is
  this watchdog's own addition - a node cannot self-report that it is
  unreachable), and fires a `Reactor` callback only on an actual state
  *change*, never once per poll. `watchdog.LogReactor` (the default) logs
  every transition; `watchdog.Reactor` is the seam for a future
  ORCHESTRATOR-backed failover/soft-reboot implementation once that API
  exists.
- **`src/config`** - static JSON node registry loader
  (`nodes.example.json`), with explicit, loud errors on a missing/empty/
  malformed registry rather than silently watching nothing.
- **`main.go`** - now actually runs the watchdog loop against a
  `-nodes <path>` registry (default `nodes.example.json`) until
  SIGINT/SIGTERM, instead of only printing identity and exiting.
- Verified for real, not just "builds": `go vet ./...` clean; 8
  `go test ./...` cases pass, including 2 real gRPC round-trip tests
  (`src/watchdog`) that start an actual `net.Listen` + `*grpc.Server`
  fake node, poll it over real loopback sockets, kill it, rebind the same
  address to simulate a restart, and assert the exact transition sequence
  `UNKNOWN -> HEALTHY -> UNREACHABLE -> HEALTHY` with no duplicate
  transitions while the state doesn't change. Additionally smoke-tested
  the compiled binary itself end-to-end against a throwaway fake
  `HYDRA-UMC-ORCHESTRATOR` node on a real TCP port - correct
  `UNKNOWN -> HEALTHY` output for the running node and
  `UNKNOWN -> UNREACHABLE` for the two not-yet-implemented ones in the
  example registry.
- What's still not real: automatic failover/soft-reboot (needs an
  ORCHESTRATOR API that doesn't exist yet) and dynamic node discovery via
  HYDRA-UMC-SWARM-SYNC (same reason) - see `README.md`'s Architecture &
  Design Decisions section for why detection didn't need to wait on
  either.

## [0.0.1] - Initial scaffolding

- **`main.go`** - minimal real entry point. No healing logic yet - detecting an unresponsive/degraded node and automatically rerouting its work lands in a later pass.
- **`version.go`** - version identity (`Version` constant).
- **`build.sh` / `build.bat`**, **`run.sh` / `run.bat`** - `go build` and run the resulting binary.
