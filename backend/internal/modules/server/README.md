# Server

## Owns

The running server itself: its updates, the host it runs on, and its
version report. The frontend pair is `frontend/src/modules/server`
(`selfUpdateService` and `serverInfoService`).

### Self-update

Updating the installed server to a newer release from its checkout's origin:

- The running version and whether origin has a newer release tag. Release
  tags are numeric (`0.25.1`, `v0.2`). A build stamped with a git-describe
  string resolves to its base tag; a build stamped with a bare commit hash or
  a `qa-` candidate stamp is resolved through one origin lookup, cached while
  that tag still exists. A build that cannot be resolved never claims to be
  up to date.
- Which deployment path a release takes: `application` (redeploy only) when
  the running release and the target share a major and minor version, and
  `infrastructure` (full host convergence) otherwise, including for any
  legacy or unresolved version. Retrying a failed infrastructure update
  toward the same target keeps the infrastructure path, even when the failed
  run already replaced the binary.
- The single update run. The updater runs detached from the service unit and
  survives the backend restart it causes. Only one run may be alive at a
  time. Its state is rebuilt from disk: the done marker decides the outcome,
  a live process means running, and a dead process without a marker means
  failed.
- The run's lifecycle events. `UpdateStarted` is published before the updater
  starts. `UpdateSucceeded` and `UpdateFailed` are published by the reconciler
  (`StartLifecycleReconciler`) once a run has finished, and recorded so they
  are published only once, even across restarts. Every apply attempt is
  audited as `self-update.trigger`.
- The notes of a release, read from its tagged commit's body. Reading notes
  never changes whether an update is available.
- The maintenance window. While an infrastructure update recycles
  workspaces, `remote-infra` (`backend/cmd/infra`) holds the window through a marker
  naming its process and start time. `Blocked` reports it held, so new agent
  runs and setup repairs wait, only while that process is alive and the
  marker is at most two hours old (`MaintenanceMaxAge`). A missing,
  unreadable, malformed, future-dated, stale, or orphaned marker fails open,
  so an interrupted job cannot block prompts indefinitely.
- Who may use it: only administrators may read the status, check, read
  notes, or apply. The service makes that decision. The handler only reads
  who is calling from the auth middleware's record and maps errors to status
  codes.

### Server info

What the settings page shows about the server: the host's name, operating
system, kernel, and uptime; its CPUs, their usage over a 120ms sample, and
the load averages; memory and swap; every real mounted file system once per
device; the network interfaces and their traffic; and this process (its
version, data and workspace folders, uptime, goroutines, open files, and Go
memory). Whatever the host cannot report is left zero or absent instead of
failing the request. Every signed-in user may read it.

### Version telemetry

A pseudonymous weekly heartbeat of the running version. On start, and then
every seven days (`VersionReportInterval`), it posts
`{"installationId":...,"version":...}` to `TelemetryEndpoint`, with no
User-Agent, a three-second timeout, and no redirects. A new version is
reported at once, even across restarts; otherwise a report is due a week
after the last attempt, or at once when that attempt is dated in the future.
The attempt is recorded before it is sent, and a report that cannot be
recorded is not sent, so a failing collector or disk is retried only on the
weekly schedule. Development (`dev`) and QA (`qa-...`) builds never report.
Failures are never surfaced.

## Storage

The self-update run state is under `DATA_DIR/self-update/` (mode 0700):

- `run.json`: the current run's target, kind, start time, administrator,
  updater PID, and the terminal event already published. Written by the
  service.
- `run.log`: the updater's output. A status reports its last 16 KiB with
  terminal escapes removed.
- `progress.json`: the updater's structured phase, which `remote-infra
  update` writes through `FUTRX_UPDATE_PROGRESS_PATH`.
- `done.json`: the exit code and finish time, which the updater writes when
  it finishes.
- `maintenance.json`: `{"pid":...,"startedAt":...}` (Unix seconds), the
  maintenance marker. `remote-infra`'s workspace upgrade writes it when it starts
  recycling workspaces and removes it when it exits. The module only reads
  it.

The service's own writes go through a temporary file with mode 0600. An apply
clears the previous run's files, but never the maintenance marker, and
records a "preparing" phase before it starts the updater.

The version telemetry state is under `DATA_DIR/telemetry/`, written through
a temporary file with mode 0600:

- `installation-id`: 32 lowercase hexadecimal characters, created from 16
  random bytes on first use and replaced when invalid.
- `version-report-state.json`: `{"version":...,"lastAttemptUnix":...}`, the
  last report attempt. A malformed record counts as no attempt.

Server info keeps nothing.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/server/info` | The host, its resources, and this process, for every signed-in user |
| `GET` | `/api/admin/update/status` | The running version, last check, and most recent run |
| `POST` | `/api/admin/update/check` | Check origin for a newer release and return the status |
| `POST` | `/api/admin/update/apply` | Start an update toward `{"tag": ...}`, or the newest release when the body or tag is empty |
| `GET` | `/api/admin/update/release-notes?tag=` | The notes of a release |

Status codes: 405 for another method (checked first) and 401 without a
session on every route. On the update routes, 403 "admin only" for
non-administrators (before the apply body is read), 400 for an invalid or
unknown tag, no release on origin, or a malformed body, 409 while an update
is running, 502 when release notes cannot be read, and 500 for anything
else.

## Integrations

`integration/updatecli` runs `git` against the checkout's origin using the
credentials already in its git config. It lists tags (peeling annotated tags
to their commit), finds the tags of a commit prefix, and reads a release's
notes by fetching only that tag, without touching the checkout, index, or
`FETCH_HEAD`. It starts the updater in its own session with values passed as
positional parameters. Application updates run the installed checkout's
`backend/remote-infra update --kind=application`, and fail with a clear
message when that binary is missing. Infrastructure updates first reset the
checkout to the target tag and then run that release's `infra/update.sh`, so a
fixed release can recover from a broken updater; that invocation is a
cross-release contract every newer `update.sh` keeps accepting. It also reports whether a process is alive, for the updater
and for the maintenance marker's owner. It implements the service's
`HostClient`.

`integration/hostinfo` reads Linux's `/proc` and `/etc/os-release` from the
file system it is given (`os.DirFS("/")` in production), and the hostname,
network interfaces, file system usage (`statfs`), and Go runtime from the
running system. It implements the service's `HostCollector`.

`integration/versiontelemetry` posts the version report to the endpoint and
with the timeout the wiring passes (`TelemetryEndpoint`, `TelemetryTimeout`).
It implements the service's `TelemetryReporter`.

## Depends on

- `core/access` and `core/transport`: the signed-in caller, JSON decoding,
  and responses.
- `core/storage`: replacing the run-state files through a temporary copy,
  and their modes.
- `core/audit`: recording every apply attempt.
- `core/version`: ordering release versions.
- The wiring builds it like any other module: `service.Open` creates the
  run store and the telemetry store, and
  `cmd/remote/server.go` calls it with the service's integrations
  from the running version, the install directory, the data directory, the
  workspace root, and the lifecycle publisher (`coreevents.UpdatePublisher`)
  that `cmd/remote/main.go` passes in. `composition.go` builds it before the
  run service and hands it to the run module's `Service` and `Repairer` as
  their `runservice.StartGate`. `cmd/remote` mounts its
  handler. `cmd/remote/main.go` starts the reconciler and the version
  telemetry before the server accepts requests.
