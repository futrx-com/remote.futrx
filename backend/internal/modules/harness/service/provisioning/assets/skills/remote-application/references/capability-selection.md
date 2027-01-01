# Architecture and capabilities

Read the rules shipped in the private app checkout. Paths below are relative
to that repository unless labeled as package paths. The chapter numbers refer
to `docs/dev/installable-applications/` at the SDK's Core pin. Check both the
loader contract and the stricter submission rules. A legacy layout that
loads in Core can still fail review.

| Read under `.development/guardrails/` | When | Core chapters |
| --- | --- | --- |
| `application/README.md`, `coverage.md` | Every change | 01–03, 11, 13, 16–17 |
| `backend/README.md` | Host, commands, events, agent features, permissions | 12, 15, 18, 25–26 |
| `frontend/README.md`, `frontend/architecture.md`, `frontend/lifecycle.md`, `frontend/styling.md`, `frontend/accessibility.md`, `frontend/testing.md` | Browser and workspace contributions | 05–06, 08–10, 19, 23 |
| `infrastructure/README.md` | Provisioning, services, ports, settings, cleanup | 04, 17, 21–22, 24 |

## Package boundaries

Use exactly one package at `applications/<first character>/<id>/`. The ID
matches the repository suffix and manifest, starts with a lowercase ASCII
letter or digit and uses only lowercase letters, digits and dashes. Use
regular files and directories only. Omit unused folders. The permitted
package root contains the following entries.

```text
application.json
README.md
backend/
  main.go
  internal/<domain>/
  container/
    cmd/<command>/main.go
    internal/<domain>/
futrx-app/
infra/
ui/
skills/<name>/SKILL.md
tests/
docs/
```

- Choose supported scopes and at least one real executable. Use a host for protected server work, a container command for operations inside the target container and a FutrX app for a web app with its own address. A UI, installer, service or project skill can accompany the executable. Check each declared field against code and an observable result.
- Authors submit source. The build compiles host and container programs separately for the target Linux architecture. Verified releases supply `bin/host`, `bin/futrx-app` and/or `bin/container/<command>`. Remote caches the host executable and installs commands under `/usr/local/bin`. Never compile on the customer's server, commit binary outputs or mix source and executables in a release.
- Skills, UI assets and provisioning files remain readable package files. Use `skills/<name>/SKILL.md` only for an app-specific project workflow. Check which runtime files the pinned tools ship. Do not rely on source, tests or unpublished side files being available at runtime.

## Match the feature to its owner

| Need | Use |
| --- | --- |
| Project command | `backend/container/cmd/<command>/main.go` and a narrowly defined input/output contract |
| Supervised container process | Manifest `service`, a real listener via `port.internal` when needed, and a matching `healthcheck`. Let Remote manage systemd and proxying. |
| Custom provisioning | `infra/install.sh` plus tracked cleanup. Map real credentials through declared `env[]` and `connection` only when applicable. |
| Protected host operation | `backend/main.go` and an internal domain. Use checksum-pinned `hostTools[]` for required host downloads. |
| Web app people open, install on a device or use full screen | `"futrxApp": {}` and the source in `futrx-app/`. See [FutrX apps](#futrx-apps). |
| Workspace action, view or file opener | A public extension slot or opener in `ui/`. Use `web` only for a server the FutrX app template can't replace. |
| Lifecycle notification or integration | Typed `publishers[]` or `subscriptions[]` with handlers. Remote already emits its own lifecycle events. |

## FutrX apps

Check that the pinned Core supports `futrxApp` before you use it.

- Add `"futrxApp": {}` to a project app and run `tools/dev check`. It creates the starter in `futrx-app/` once and never overwrites it. Read `futrx-app/AGENTS.md` and its guides before editing. Skip the separate futrx-app skill, `./app ship`, `./app install` and ports.
- Set `subdomain` or `port` only to keep an address people already use.
- Keep the app's own work and data in `futrx-app/`. Add a host backend only for panels, events, agent tools or protected server work.
- Data is in `/workspace/.futrx-apps/<app-id>` and stays after an uninstall. A failed update runs the previous version again without undoing migrations, so keep migrations compatible.
- When replacing a `service` and `web` block, retire the old systemd unit in `infra/preinstall.sh` so the port is free.
- Test on a disposable server: open, crash, stop, start, update, rollback and uninstall.

## Go and access control

- Use formatted Go throughout `backend/`. No scripts or embedded JavaScript. Keep executable files in `package main` with imports and `func main()` only. Container commands may declare the build stamp `var version`. Main wires dependencies and delegates behavior.
- Put implementations under `backend/internal/<domain>/` or `backend/container/internal/<domain>/`. Name the package for its directory and responsibility, avoiding generic helpers or shared models. Keep operations, handlers, state, types and errors with their domain. Keep interfaces with the consumer and methods with their type.
- Use imports such as `futrx.local/catalog/applications/<id>/backend/internal/files`, omitting the letter directory. No module or workspace files in the host tree. Use public `pkg/applications` on the host and `pkg/applicationtest` for host tests. No Core internals, cross-app imports, Remote imports in container code or imports across host and container. Cross that boundary through a command or protocol.
- Wire `rpc.Serve` or `rpc.ServeWithRuntime` in host main. Implement `Describe`, `Init` and `Handle` with the owning domains. Validate input, path containment, installation and caller before privileged work. A backend can run with service privileges. Use `Request.Caller` supplied by Remote. Never trust browser identity, visibility or client-provided permissions.
- Check target Core support for manifest permissions. Use a valid key segment for the app ID (no leading digit, consecutive dashes or trailing dash). When declared, Remote gates access via `project-use` or `platform-use`. Enforce finer actions in handlers with `req.Caller.Can("action")`. Test allowed and denied calls and cross-project isolation.
- Declare real publishers in the manifest. Inject `Runtime.Events` in main. Keep each typed emitter, event identity, version and payload with the owning domain. Add subscriptions and subscriber behavior only for consumed events. Validate payloads, exclude secrets and test the trigger and emitted contract separately.
- Enable `background`, `agentTurns` and `agentTools` independently as needed. Scope turns and commands to their installation and enforce authorization for agent calls too. Exercise stop, restart, duplicate work and failures.

## UI

- Use native modules and the public extension API. Declare the entry as `ui/scripts/main.js` when explicit. Export a single `activate` function there. Wire registrations and delegate to features. Never import the entry from production code.
- Use `ui/scripts/<lowercase-kebab-feature>/<role>.js`. Choose exact filenames from the SDK's allowed table. Put transport and backend calls in `api.js`, coordinate operations in a controller, render data and emit callbacks in a view. Keep state and validation pure. Keep DOM and views out of APIs, transport and controllers out of views.
- Use literal relative imports resolving to packaged modules or JSON. Avoid cycles, private SPA internals, remote code, other apps and test dependencies. Keep optional templates in `ui/views/` and images in `ui/assets/`. Keep third-party distributions in `ui/vendor/` with their license and document provenance.
- Register once. Mount synchronously with current scope, local state and immediate cleanup. Cancel pending work, ignore stale replies, disconnect observers and remove global listeners and timers. Test close, reopen and project switches during delayed requests.
- Load styles from `ui/style/` via discovery or manifest. Avoid CSS imports and static inline styles. Scope selectors to an app ID or `remote-<id>` class, prefix keyframes and use theme tokens. Render untrusted data as text. Label controls and icon actions. Test focus, keyboard use, themes, narrow layouts and recovery after errors.

## Provisioning and cleanup

- Prefer manifest services, ports, health checks and pinned host tools. Declare only consumed inputs. Mark secrets, omit fictitious connection data and keep credentials out of defaults, arguments, logs, health responses, events and ordinary API output.
- Use idempotent Bash hooks with a Bash shebang and `set -euo pipefail` before commands. Download to temporary files and verify pinned checksums before execution. Never pipe downloads into a shell. Keep JS and TS out of `infra/`, including inline code and archives. Use a readable gzip tar for payloads. Choose a payload or container Go commands, never both.
- Custom install, preinstall or payload requires a nonempty `infra/uninstall.sh` and `"uninstall": "infra/uninstall.sh"` in the manifest. Record resources actually created. Handle partial installs and repeated cleanup. Preserve pre-existing users, packages, shared dependencies and project data.
- Remote manages commands, markers, services and project skills. An upgrade can stop on locally modified files. Inspect conflicts before moving anything. Explicit uninstall removes tracked files even after local edits. Never recursively delete a skill directory. The project cleanup hook needs a running container. Global removal deletes the dedicated container without running that hook.

## Tests and coverage

- Keep all tests in the package's `tests/`. Put catalog and installer tests at its root. Mirror Go packages with `*_test.go` under `tests/backend/` and `tests/backend/container/`. Use the source package name or its external `_test` form. Run gofmt, check shell syntax with `bash -n` and run the SDK checks. Also test and vet a separate container module if present.
- Mirror UI modules in `tests/ui/scripts/` with `.test.mjs` files. Put browser suites under `tests/ui/` and harnesses in `tests/ui/support/`. Browser coverage cannot replace Node unit coverage.
- Each active layer needs **50% overall and 80% changed** independently. Host and container measure statements and changed blocks separately. UI measures script lines. Local checks compare edits to HEAD. After commit, check against the fetched PR base to include earlier commits. Fix uncovered behavior and exercise negative paths.
