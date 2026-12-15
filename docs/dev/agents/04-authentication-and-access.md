# Authentication and access

Agent authentication is declared by each provider module but executed through
provider-neutral services and transports. A factory chooses one supported auth
mode, builds the matching binding together with its runtime provider, and
lets the shared registry expose status and actions without provider-specific
frontend branches.

This is distinct from Remote user authentication. A user first needs a valid,
registered Remote session; the provider gate then decides whether the rest of
the application may open.

## Auth contract

The descriptor contract is in
[`module/factory.go`](../../../backend/internal/modules/harness/service/module/factory.go), and
the runtime binding is in
[`auth/binding.go`](../../../backend/internal/modules/harness/service/auth/binding.go).

| Descriptor mode | Binding | Behavior | May satisfy onboarding gate? |
| --- | --- | --- | --- |
| `managed-code` | `NewCodeBinding` | Remote starts an interactive CLI, extracts an authorization URL, accepts a pasted code, and streams status. | Yes |
| `managed-device` | `NewDeviceBinding` | Remote starts a device-login CLI, extracts its URL/code, waits for completion, and streams status. | Yes |
| `external` | `NewExternalBinding` | The provider owns login outside Remote's managed flow. The binding exposes no mutation or live status service. | No |
| `none` | No binding | No provider sign-in is required. The generic auth catalog reports the module ready. | Yes, when explicitly declared |

Every non-`none` descriptor must provide user-facing `AuthInstructions` and a
binding with the same provider ID and matching flow. Managed bindings must be
available; `none` must not build one. Factory/runtime construction fails when
those identities or modes drift.

An external module cannot declare `SatisfiesAccessGate`: Remote has no
authoritative status signal with which to open the gate. A catalog used by an
authenticated deployment must contain at least one managed or no-auth module
marked as a gate provider, otherwise service startup fails. Multiple modules
may be eligible; the gate opens when any one is ready.

## Startup and access-gate flow

```mermaid
flowchart TD
    Factory["Provider NewFactory()"] --> Catalog["Validated module catalog"]
    Catalog --> Build["Catalog.Build(BuildDependencies)"]
    Build --> Factory["module.Factory dependency projection"]
    Factory --> Callback["Provider build callback"]
    Callback --> Binding["Fresh auth binding"]
    Callback --> Provider["Fresh runtime provider"]
    Catalog --> Runtime["Single module.Runtime"]
    Binding --> Runtime
    Provider --> Runtime
    Runtime --> Gate["Runtime.AccessReady"]
    Gate --> Middleware["HTTP/WebSocket provider gate"]
    Runtime --> API["GET /api/agent-auth metadata"]
    Runtime --> WS["Normalized auth status WebSockets"]
    API --> Frontend["Onboarding and Settings cards"]
    WS --> Frontend
```

`module.Catalog.Build` creates one `module.Runtime` atomically from the same
ordered factories. That runtime keeps the provider and auth registries private
and exposes consistent bindings, descriptors, readiness, and lookup methods.
Auth services are fresh for each runtime; packages must not retain mutable
login state in a global singleton.

When Remote user authentication is enabled, middleware applies the gates in
this order:

1. the caller has a valid Remote session;
2. the account is registered;
3. local-administrator setup is complete;
4. at least one module declared as an access gate is ready.

Agent-auth routes stay reachable before step 4 so onboarding can be completed.
Reading the auth catalog/status is available to registered users after local
admin setup. Starting, submitting, or canceling a managed login, and every
saved-account request, is restricted to administrators. When application auth
is disabled, those mutation handlers allow the local caller.

The frontend calculates the same readiness from `GET /api/agent-auth`: a gate
provider must have `status.authenticated: true`. `none` modules receive that
status synthetically. The shared cards are visible to registered users, but
the backend permits login mutations only for administrators; a non-admin
member must wait for an administrator to complete provider setup.

## HTTP and WebSocket surfaces

The normalized catalog is:

```text
GET /api/agent-auth
```

It returns providers in module registration order with ID, label, default,
execution scopes, auth mode/instructions/gate policy, and normalized status.

Existing managed flows use provider-derived mutation routes:

```text
POST /api/<provider>/login/start    # managed-code
POST /api/<provider>/login/code     # managed-code
POST /api/<provider>/login/cancel   # managed-code
POST /api/<provider>/login/device   # managed-device
```

Providers with saved accounts (Claude, Codex, and the `withclaude-*` and
`withcodex-*` harnesses) also register the account
routes in [Saved accounts](#saved-accounts). For them, `login/start` and
`login/device` return `400` because every login must name the account it
creates or reconnects; Claude's pasted code and cancellation still use
`login/code` and `login/cancel`. The `withclaude-*` and `withcodex-*`
harnesses create and reconnect named accounts
through their API-key route instead of an interactive login. Their normalized `Snapshot` carries a
redacted `accounts` list (ID, label, email, plan, validation time, active
flag). Credentials are never returned.

`/ws/agent-auth/<provider>` streams the stable normalized `Snapshot` used by
the frontend. The older `/api/<provider>/auth-status` and
`/ws/<provider>/auth-status` routes expose provider-specific status payloads
for compatibility. External bindings have no live stream or login mutations;
their catalog entry supplies instructions instead. A `none` module has no auth
binding and therefore no provider-specific routes.

Route registration is generic and iterates the built runtime bindings. Adding
another provider that uses an existing mode does not require another handler,
WebSocket implementation, frontend card, or route constant.

## Current provider behavior

| Provider | Mode | Host login and readiness | Project behavior |
| --- | --- | --- | --- |
| Claude | `managed-code` | Runs `claude auth login --claudeai` in a PTY with `CLAUDE_CODE_FULL_SIGN_IN_LINK=1` (the adapter bridge's code sign-in, from Claude's manifest), reads the Anthropic URL, and accepts the pasted authorization code. Each login is a [saved-account](#saved-accounts) login in a private `CLAUDE_CONFIG_DIR`. A credential file under the CLI home (`.credentials.json`, or the older `credentials.json`) holding a subscription login with a refresh token or an unexpired access token marks it authenticated (the adapter's `CredentialChecker`). `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN`, and `CLAUDE_SECURESTORAGE_CONFIG_DIR` are removed from every login, run, and probe. | A saved account is materialized into a stable `CLAUDE_CONFIG_DIR` for the native session's original chat. Each chat gets access-only credentials. Remote renews the login on the host and replaces the access token in active homes. For a single-user legacy login, Remote copies the host login into the project at run time and synchronizes it back after the turn. |
| Codex | `managed-device` | Runs `codex login --device-auth` with `OPENAI_API_KEY` removed. Each login is a [saved-account](#saved-accounts) login in an isolated `CODEX_HOME`. A non-empty auth mode other than `apikey` is considered authenticated; a missing, malformed, or mode-less `auth.json` is not. API-key auth produces a warning and is not considered authenticated. | A saved account is materialized into a stable `CODEX_HOME` for the native session's original chat, with API-key environment variables cleared. The private `auth.json` has an empty refresh field. Remote renews the login on the host and updates running chats. |
| Claude Code or Codex with another vendor's models (`withclaude-*`, `withcodex-*`) | `managed-api-key` | An admin saves one or more named, write-only API keys per vendor in Settings → Harnesses → **Model providers**. Remote rejects an empty key or one with spaces or control characters, then asks the vendor whether it takes the key before saving it (for MiniMax, a `GET /v1/models` with the key; MiniMax pay-as-you-go and Token Plan keys are both accepted). | Project-only. The account selected on the chat resolves to one key, which is injected as an environment variable into that run (`ANTHROPIC_AUTH_TOKEN` for `withclaude-*`, the vendor's key variable for `withcodex-*`), never on its command line. |
| Kimi | `managed-device` | Runs `kimi login` (the adapter bridge's device sign-in, from Kimi's manifest), in `$KIMI_CODE_HOME` when the server sets it and `~/.kimi-code` otherwise; any regular file under its `credentials` folder marks it authenticated. Saved accounts keep the whole `credentials` folder, each run in its own `KIMI_CODE_HOME` with the user's `skills` linked in and the host's `config.toml` copied in. Every Kimi command, sign-in and runs on the host and in containers, gets `KIMI_CODE_OAUTH_HOST=https://auth.kimi.ai` and `KIMI_CODE_BASE_URL=https://api.kimi.ai/coding/v1` (the manifest's `Credentials.Env`), so Kimi uses its global region: sign-in on kimi.ai and the API at api.kimi.ai. Without them a server falls back to the mainland-China region (kimi.com), which asks for a Chinese phone number. | Saved Kimi accounts receive access-only files in the chat home. For a legacy login, the persistent project home can retain project-only credentials. Before each run the host login's files are copied in when newer than the container's; after each successful project run the container's are copied back, one run at a time, while the host has a login. With no login on the host or in the container, the run fails before kimi starts. |
| Antigravity | `managed-code` | Runs `agy login --no-browser` in a PTY with `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`, reads the Google sign-in link, and accepts the code Google's Antigravity page shows (or the whole return address). The login file `~/.gemini/antigravity-cli/antigravity-oauth-token` marks it authenticated. Saved accounts keep that file; agy has no variable that moves its home, so each saved account runs with a `HOME` of its own holding its `.gemini`, with the default home's `config`, skills, settings, and instructions and the rest of the user home linked in. | The host login file is copied into the project's persistent Antigravity directory before every run, replacing any login made in the project terminal. Without a host login, a login made with `agy` in the project terminal keeps working. Nothing is copied back. |

Claude, Codex, Kimi, and `withclaude-*`/`withcodex-*` identities are not per
Remote user. Claude, Codex, and the `withclaude-*`/`withcodex-*` harnesses can
keep several saved accounts and a chat can pin one account ID. Claude and Codex materialize that selection in a private home
scoped to the account, project, and chat, so concurrent chats can run different
accounts without changing the canonical host login. The one exception is the
active account: the canonical host login is that account's login, so when the
credential manager, model discovery or a plan-usage read refreshes it in a private home, the checked login
is also written to the host (or, while a legacy run or a host-writing login is
in progress, the host is marked stale and receives it before the next run).
Refresh tokens rotate, so a host copy left behind would be signed out by the
host CLI's next refresh. The `withclaude-*` and `withcodex-*` harnesses
resolve the selected key directly and likewise support concurrent account use. Inactive
credentials stay in `agent-accounts.json` and are never
returned by the API. Kimi and Antigravity keep saved accounts like Claude and
Codex. A sole administrator can run on a legacy login with no saved accounts.
Antigravity's host login is copied into every project, where anyone with the
project's terminal can read it; a login made in a project terminal stays
project-local and is shared with everyone who can access that project.

## Saved accounts

`GET /api/admin/harness-accounts` returns a revision and a list of saved
account labels, provider IDs, account IDs and assigned emails. An admin can
replace one user's selection with a `PUT` carrying `email`, `revision` and
`keys` (each key has the form `provider:accountId`). A stale revision, another
user's account or a transfer that is still draining returns HTTP 409.

The account store commits grants and credentials together. The ordinary
role check and the assignment must both allow the selected account, even
for administrators. The chat catalog uses the filtered `accounts` list.
Account managers also receive `managedAccounts` for Harnesses. An omitted
selection resolves to the active account if allowed, then the first
permitted account. A multi-user installation requires a named account.

Revocation cancels active turns and the next assignment starts a fresh CLI
home for saved file-based logins. The assignment controls Remote's runner.
Project processes and the terminal still share the container's privileges.

Claude, Codex, Kimi, Antigravity, and the `withclaude-*` and `withcodex-*`
harnesses keep named credentials in a saved-account vault.
The composer stores an optional `accountId` on the chat, and the provider
adapter resolves it at run time. The account lifecycle
belongs to the service layer; the provider packages supply only the
credential mechanics:

| Owner | Responsibility |
| --- | --- |
| `AccountVault` and `AccountService` in [`harness/service/auth`](../../../backend/internal/modules/harness/service/auth/account_service.go) | The account set and default account, label and activation rules, account logins, isolated run snapshots and capture, legacy run leases, startup reconciliation, and every write to the store |
| `AccountStore` in [`harness/storage`](../../../backend/internal/modules/harness/storage/store.go) | `agent-accounts.json` in `DATA_DIR`: one account set per provider, mode `0600` |
| Provider `AccountCredentials` | Reading and writing the host login, provider validation, and the stable account identity a credential records |
| Provider `AccountLoginFlow` and `AccountLogin` | Running the CLI login in an isolated location and collecting what it wrote |

`module.Dependencies.Accounts` is the `*AccountVault`, not the store, and is
nil when no account store is configured. A provider opens its service with an
`AccountConfig`, attaches it to its binding with `WithAccounts`, calls
`AcquireRun` before each saved-account run and `CaptureRunCredential` after execution, takes
its login environment from `LoginEnv`, and hands a finished login to
`FinishLogin`. The legacy `BeginRunFor`/`CaptureAfterRun` path remains for a
canonical host login that has not been imported. API-key providers use the same redacted account contract but
resolve the selected opaque key directly instead of materializing a file.

| Provider | Saved credential and identity | Validation | Login policy |
| --- | --- | --- | --- |
| Claude | The subscription entries of `.credentials.json` and the `oauthAccount` profile from the CLI's global config; other entries, such as MCP server tokens, stay on the host. Identity is the profile's `accountUuid`; its email, which can change, stands in only for a profile without one. The adapter's `AccountKeeper` says this; the `runner` bridge reads and writes the files. | `claude auth status` in a private `CLAUDE_CONFIG_DIR`, plus an expiry check. Local only; Anthropic is not asked. | A new account login replaces a pending one, because an abandoned code login never finishes on its own. |
| Codex | `auth.json`. Identity is the ChatGPT account (`tokens.account_id`, else the ID token's `chatgpt_account_id` claim) and user (`chatgpt_user_id`, else `user_id`); the email claim stands in only for a token without a user ID. | The Codex app server refreshes and reads the account through OpenAI. | While an account login is pending, canonical-host imports, activations, and legacy runs are refused, because some builds, such as the Snap package, ignore the isolated `CODEX_HOME` and write the host `auth.json`, which the login then restores (`LoginMayWriteHost`). Saved-account runs use their private home and do not depend on the canonical file. |
| Kimi | Every file of the `credentials` folder, which Kimi names after the region it signed in to. Identity is the tokens' `user_id` claim, else their subject. | The saved refresh token must not have expired; Kimi has no headless account check, so a revoked login shows on its next run. | An account login runs `kimi login` in a private `KIMI_CODE_HOME`. The `config.toml` it writes is copied to the host home when the host has none, so account runs find their provider and models. |
| Antigravity | `antigravity-cli/antigravity-oauth-token`, agy's whole login file. Identity is its `id_token_email`. | `agy models` in a private `HOME`, which agy answers only with a working Google login. | An account login runs `agy login --no-browser` with a private `HOME`, since agy has no variable that moves its home. |
| `withclaude-*`, `withcodex-*` | One opaque vendor API key per record; only its label and validation timestamp are exposed. | The vendor's key check from [`vendors/`](../../../backend/internal/modules/harness/integration/vendors/), which generates nothing. | The API-key form creates a named account or reconnects an existing one. No credential file or provider login subprocess is involved. |

Two identities name the same account when they share at least one identifier
and agree on every identifier both record. A validated login that records no
identifier is rejected, so every saved account has one.

### Account routes

| Route | Body | Effect | Response |
| --- | --- | --- | --- |
| `POST /api/<provider>/accounts/import` | `{label}` | Validates the current host login and saves it as a new, active account. | Snapshot |
| `POST /api/<provider>/accounts/login` | `{label, accountId?}` | Starts an isolated login for a new account, or reconnects `accountId`. A blank label keeps a reconnected account's label. | Login state |
| `POST /api/<provider>/accounts/activate` | `{accountId}` | Validates the saved account and makes it the host login. | Snapshot |
| `DELETE /api/<provider>/accounts` | `{accountId}` | Removes a saved account other than the active one. | Snapshot |

All four are administrator-only. "Snapshot" is the provider's normalized auth
`Snapshot`, including the redacted account list. Label errors return `400`,
an unknown account `404`, and a legacy run holding the canonical host login,
removing the active account, a login already in progress, or an identity mismatch `409`; anything
else, including a committed selection whose host write failed, is `500`.
Labels are trimmed, required, at most 64 characters, and unique per provider
regardless of case.

### Activation

Activation is one transition with a single committed authority, the account
store:

1. The request is refused only while a legacy run holds the canonical host
   login, and for Codex while an account login may be writing that host login.
2. The active account's host login is captured first, by the same rules as a
   capture after a run, so tokens the CLI refreshed are not overwritten by an
   older saved copy, including when the active account is selected again.
   This is best effort; a failure is logged.
3. The provider validates the target's saved credential, which may refresh it.
4. The validated credential must still identify the saved account; otherwise
   the request fails with an identity mismatch and the account must be
   reconnected.
5. The account set is saved. If saving fails, nothing changes.
6. The active credential is written to the host.

There is no rollback. If the host write fails, the selection stays committed,
the request reports that the account is selected but its credential could not
be written, and the host is marked stale. `BeginRun` writes the active
account again before any run and refuses runs while that keeps failing.
Import validates the current host login and then commits the same way.

### Account logins

An account login runs the provider's CLI login against an isolated location
(`LoginEnv`) instead of the host login. When the CLI exits, the provider's
completion calls `FinishLogin`, which collects the credential, removes the
isolated location, undoes any write the CLI made outside it, validates the
result, and saves it as a new account or in place of the reconnected one.
A reconnect must sign in to the same provider account; a login for another
account is rejected with an identity mismatch and belongs in a new account.
A new account becomes active and is written to the canonical host login unless
a legacy run holds the lease, in which case it is saved without being activated. A reconnect of
the active account keeps its identity, so its new login is written to the host
even while a legacy run holds the lease. A failure is reported in the
login state and saves nothing. Only one account login per provider can be
pending.

### Isolated account runs

Claude, Codex and Kimi select [managed OAuth](../../../backend/internal/modules/harness/service/adapter/README.md#choosing-a-credential-policy).
Remote keeps the refresh token on the host. Every chat gets a copy containing
only its access token and the metadata its CLI needs. These files never sync
back to the vault.

`AcquireRunInHome` checks permissions and requires more than five minutes
of known access token lifetime. When necessary, chats for the same account
share a single renewal in a temporary host directory. Claude Code uses
`auth login --claudeai` with the saved refresh token and scopes in the
command environment. Codex uses `account/read` with `refreshToken` enabled.
Kimi uses `provider list --json`. These commands send no chat prompt.

The manager checks the account identity and saves the replacement only
if the starting login still matches. Cancelling a chat stops its wait.
An exchange already in progress can finish and save its result. If the save
fails, the replacement stays in memory for a later save attempt. A server
restart before that save can require reconnecting the account.

`WatchAccess` checks again after preparation, every 20 seconds during a
turn and when a saved login changes. After checking permissions it replaces
changed files atomically in the running home. An expired or undated login
that cannot be renewed fails with a retry or reconnect message. Remote
does not replay prompts when a provider rejects a token.

A native fork writing the same home waits for that home and can cancel.
Probes still require an idle account. While it is busy, discovery can
reuse [the previous catalog](03-capabilities-cache-and-refresh.md) and
quota reads skip it.

For a saved account, `AcquireRunInHome` returns an immutable
credential snapshot without switching the active account. The provider (for Claude, the `runner` bridge) derives a
filesystem-safe scope from the account, project, and original native
conversation IDs, writes the snapshot into that stable private home, and
overrides the run's credential spec and CLI home. Independent
chats have separate credential and provider-session files and may run different
accounts concurrently. A native fork retains the source conversation's home
scope across future resumes; its new native session ID remains distinct from
the source. Canonical instructions, settings, and skills are linked into the
private home rather than duplicated.

For adapters that still allow a turn to renew its own login, the runner
pulls back only that account’s private credential files.
`CaptureRunCredential` validates the result and requires it to identify the
same saved account. If that account was reconnected after the run began, the
newer vault value wins and the stale result is ignored. The `withclaude-*` and
`withcodex-*` harnesses need no files: their account ID resolves directly to
one validated key. Changing a chat from one
explicit account ID to another clears that provider's resumable session while
keeping the visible Remote transcript.

`BeginRunFor` remains a compatibility path only when no saved default exists.
It reconciles and leases the canonical host login, retaining the older
single-slot behavior until that login is imported.

An isolated run also stamps its saved account ID on every event it emits
(`harnessruntime.EmitForAccount`), so what the provider reports about that
account, such as its plan limits, is filed under it. Events from a legacy
host-login run carry no account ID. The Usage tab's plan-limit reads use the
same credential snapshots: each saved Claude or Codex account is read in a
private temporary home without a prompt, and a login the CLI refreshed there
goes through `CaptureRunCredential` like a run's. MiniMax (Claude) and
MiniMax (Codex) read the Token Plan API once per saved Token Plan key
(`sk-cp-…`), through `vendors.TokenPlanQuota`, and use its reported remaining
percentages; a pay-as-you-go key has no plan limits to read. See
[Agent quota snapshots](../../03-platform/07-data-and-frontend-state.md#agent-quota-snapshots).

### Capture after runs

Saved Claude Code, Codex and Kimi chats skip capture.
After a turn that can renew a saved login, even on failure or cancellation, the provider calls
`CaptureRunCredential` so a login the CLI refreshed is kept. It does so even
when sync-back reported an error, because one file may already have been
copied. The isolated run copy enters the vault only after validation and an
identity match with the account snapshot that started the run:

| Isolated login after the run | Result |
| --- | --- |
| Unchanged from the saved copy | Nothing changes. |
| Records another account, or none | Not saved. The private home is overwritten from the vault before its next run, and an identity mismatch is logged. |
| Same account; passes validation and still matches afterwards | Saved into that account unless a reconnect already replaced its starting credential. |
| Same account; fails validation | Not saved. The failure may be transient, and the saved copy may hold a refresh token the CLI has since rotated. |

Legacy runs without a saved default still use `CaptureAfterRun` and the
canonical-host reconciliation rules described below.

### Startup reconciliation

When the runtime opens a provider's accounts, a canonical host login that
records the active account's identity is kept for administrator operations and
the legacy no-saved-account path. Any other host state, whether signed out,
unreadable, or another account, is replaced with the saved active credential.
A failed write is logged instead of failing startup and marks the host stale
for the next legacy run. Saved-account runs use their private homes and do not
depend on this canonical file. With no active account, the host login is left
alone.

## Auth timeout ownership

Authentication handshakes have provider-specific lifecycle limits because the
upstream protocols differ. These are intentionally unrelated to the global
capability-discovery deadline:

| Provider | Relevant current limits |
| --- | --- |
| Claude | 15 seconds to observe the URL, 10 minutes for the login process, a minute to exit after code submission (the bridge's limit) |
| Codex | 8 seconds to observe device-login details, 16-minute process limit, 15-minute displayed login TTL |
| Kimi | 8 seconds to observe device-login details, 30-minute process limit, 29-minute displayed login TTL |

Validating a finished account login is bounded at 30 seconds. Import and
activation validate within the request's context.

The shared `CodeService` owns PTY/session lifecycle, state subscriptions,
cancellation, and sanitized/truncated provider-facing errors. The shared
generic `DeviceService` owns device process lifecycle and subscriptions;
provider config supplies command syntax, URL/code patterns, authentication
detection, and completion wording. For a harness on the adapter contract, such
as Kimi, Antigravity, and Claude, the `runner` bridge builds that config from
the sign-in method's `Login` and `Credentials`: the command and its
arguments, the URL and code patterns, `ReadyTimeout`, `Timeout`, and
`CodeTTL` (the platform's defaults when unset), and "signed in" as the
adapter's `CredentialChecker` accepting the login, or else the method's
credential files or folder being present. The device status is
`{"authenticated", "deviceLogin"}`, the shape the device routes have always
sent. With `SavedAccounts`, the bridge opens the account service with an
account login flow writing to a private home and the adapter's
`AccountKeeper` for what one account's login is.

`AGENT_CAPABILITY_TIMEOUT` does not alter login duration, credential transfer,
CLI installation, or normal agent runs.

## Authentication changes and model discovery

Authentication and capability caching are separate backend subsystems. The
frontend force-refreshes every currently mounted capability scope for that
browser/user when a managed provider's authenticated flag or active saved
account changes, or when a login reaches completed with a new start revision.
Intermediate URL, code, error, and warning changes do not trigger that
refresh. It does not globally delete the backend cache or proactively seed
every project container.

The next provider run performs profile-driven credential preparation. A manual
terminal login is not visible to the managed auth registry, so use **Refresh
models** after it. See
[`03-capabilities-cache-and-refresh.md`](03-capabilities-cache-and-refresh.md)
for the complete invalidation rules and
[`05-provisioning-and-updates.md`](05-provisioning-and-updates.md) for credential
placement.

## Adding authentication for a provider

When an existing mode fits:

1. Implement the provider-owned `NewAuth()` configuration when using a managed
   flow, or create an external binding when login is provider-owned.
2. Declare the mode, instructions, and gate eligibility in the provider's
   `NewFactory()`.
3. Build the binding inside the factory callback and use the exact descriptor
   provider ID.
4. Add provider auth tests and factory/catalog identity tests.
5. If credentials must reach project containers, describe them in `Profile()`;
   auth transport itself must not call LXD.
6. To offer saved accounts, implement `AccountCredentials` and
   `AccountLoginFlow`, open an `AccountService` from
   `module.Dependencies.Accounts`, and attach it with `WithAccounts`. Keep
   account persistence and selection out of the provider package. A harness
   on the adapter contract with a pasted-code login kept in files instead
   sets `SavedAccounts` and implements `adapter.AccountKeeper`; the `runner`
   bridge does the rest.

A harness on the adapter contract declares its sign-in methods in its
manifest instead of steps 1 to 3 and 6, and the `runner` bridge builds the
binding.

A fundamentally different login protocol is a contract change. Add a new
module auth mode, binding operations and normalized snapshot semantics, generic
HTTP/WebSocket behavior, frontend rendering/actions, access-gate validation,
and tests as one deliberate feature. Do not hide a new protocol behind one of
the existing mode names.

Relevant code:

- provider-neutral binding and registry:
  `backend/internal/modules/harness/service/auth/{binding,registry}.go`;
- shared code/device services:
  `backend/internal/modules/harness/service/auth/{code,device}.go`;
- saved-account lifecycle and model:
  `backend/internal/modules/harness/service/auth/{account_service,accounts}.go`;
- saved-account persistence (`agent-accounts.json`):
  `backend/internal/modules/harness/storage/store.go`;
- provider configurations: `backend/internal/modules/harness/integration/<provider>/auth.go`,
  with Codex's account credentials and isolated logins in the same package;
  for harnesses on the adapter contract, the sign-in methods in their
  `manifest.go` and the bridge's sign-in and accounts in
  `backend/internal/modules/harness/integration/runner/{signin,accounts,logins,access}.go`,
  with Claude's account logins in `integration/claude/{accounts,account_validation}.go`;
- host-authoritative credential push:
  `backend/internal/modules/container/integration/credentials/files.go`;
- HTTP catalog/actions:
  `backend/internal/modules/harness/transport/sign_in.go`;
- status WebSockets: `backend/internal/modules/harness/transport/socket.go`;
- frontend orchestration:
  `frontend/src/modules/harnesses/hooks/useHarnessAuthRegistry.ts` and
  `frontend/src/modules/harnesses/ui/HarnessAuthSettings.tsx`.
