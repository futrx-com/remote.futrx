# Protected secrets

The vault lets a project agent use an API token without reading it. Remote
encrypts the token and stores it on the host. The host's **gateway** adds the
token to requests for the site you choose.

**The agent can do anything the token allows at that site.** If the token can
delete servers, so can the agent.

## How a request works

Suppose you want the agent to list your Hetzner servers. [Save a read-only
token](../../../../docs/02-user-guide/01-projects.md#protect-a-secret) as
`HCLOUD_TOKEN` for `api.hetzner.cloud/v1`. On the next run the agent can
use `hcloud server list` as usual.

```mermaid
sequenceDiagram
    accTitle: How an agent lists Hetzner servers
    accDescr: Only the gateway sends the real token to Hetzner. The agent gets the server list.
    participant A as hcloud in the project
    participant G as Remote gateway
    participant H as Hetzner API
    A->>G: GET /servers with placeholder
    Note over G: Check access and load token
    G->>H: GET /v1/servers with real token
    H-->>G: Server list
    Note over G: Remove the token if echoed
    G-->>A: Server list
```

The agent gets two variables for this token.

- `HCLOUD_TOKEN` holds a placeholder. Hetzner won't accept it directly.
- `HCLOUD_ENDPOINT` points to the gateway. **Keep this URL private.** It
  contains a credential called a _grant_ that Remote checks on every request.

## Who can use a secret?

| Caller                                                                                    | Protected secrets     | Duration                                             |
| ----------------------------------------------------------------------------------------- | --------------------- | ---------------------------------------------------- |
| Project chat agent                                                                        | All                   | Until the run ends or Remote restarts, up to 4 hours |
| `setup.sh`                                                                                | All                   | For the script, up to 20 minutes by default          |
| Terminals, services, scripts and [CLI API](../../../../docs/dev/agents/cli-api.md) agents | Only those you enable | While enabled, even between runs                     |

Turn on **Also let terminals and services use it** (`OutsideRuns`) for a
lasting URL that works only from this project's container. Remote gives
`setup.sh` that same URL. The [project module](../project/README.md) writes
the URL and placeholder to `/workspace/.env` alongside readable plain secrets.

## Where the vault lives

On the **Remote host**, the vault defaults to `/opt/remote.futrx/data/vault/`.
The encryption key lives separately at `/etc/remote.futrx/vault.key`.

```mermaid
flowchart TD
    accTitle: Default vault files on the Remote host
    accDescr: The data directory holds encrypted values and migration state. The encryption key lives separately under /etc.
    Host["Remote host"] --> Vault["/opt/remote.futrx/data/vault/"]
    Host --> Key["/etc/remote.futrx/vault.key<br/>Encryption key"]
    Vault --> Project["PROJECT_ID.json<br/>Settings and encrypted values"]
    Vault --> State["state.json<br/>Updates and migration"]
```

[Back up the key separately](../../../../docs/03-self-hosting/03-operations.md#back-up).
Losing it makes the saved values unrecoverable. Anyone with root access to the
host, including an agent in a chat outside a project, can read the key and data.

## What the gateway protects

- **Destination.** The gateway only calls the saved HTTPS site and paths below
  its base URL. It blocks private and host addresses and follows no redirects.
  To change the site, enter the token again.
- **Login.** Use a supported header such as `Authorization` or `X-Api-Key`.
  Reads can also use a query parameter such as `api_key`. The gateway never
  inserts a token into a path or request body.
- **Response.** The gateway replaces recognized copies of the token with the
  placeholder. A site can still forward the token or return it in an unfamiliar
  encoding. Use a trusted site and a long, random token.

## Moving existing tokens

Remote automatically moves eligible Hetzner Cloud and Cloudflare tokens once.
It keeps terminal and service access enabled so existing tools keep working.
[Replace moved tokens](../../../../docs/02-user-guide/01-projects.md#replace-moved-keys)
because agents could have read them before the move.

## Maintainer reference

<details>
<summary>Gateway URLs, grants and Git</summary>

[GrantRun](service/service.go) creates a random grant in memory. Each secret's
URL is `<BASE_URL>/vault-gateway/<grant>/<NAME>`. Remote uses a
[tool's own URL variable](service/known_service.go) when available and
`<NAME>_URL` otherwise.

- **Run.** The gateway checks that the user is still registered and has project
  access. Remote cancels active requests when the run ends or someone changes
  or deletes the secret. The [run service](../run/service/service.go) skips
  the grant when a program in the project starts an agent via the CLI API
  or an installed app replaces the agent's tools.
- **Setup and lasting URLs.** `GrantSetup` and `Environment` use [signed grants](service/token.go).
  Remote [checks the source IP](service/container.go) against the project's
  container addresses. If Remote restarts or a separate update process runs
  setup via `OpenBeside`, the temporary grant can outlive the script. It
  still expires after 20 minutes.
- **Git.** Remote uses [`insteadOf`](secret.go) to route matching HTTPS and
  SSH remotes through the gateway over HTTPS. It skips hosts starting with
  `api.`.

</details>

<details>
<summary>Request and response checks</summary>

The gateway refuses browsers and public source IPs, even for containers
that reach the host over a public network. [Service.Forward](service/service.go)
checks the grant, caller and path. The [HTTPS client](integration/upstream/client.go)
checks the destination IP when it connects.

[Authentication](service/request.go) normally replaces one placeholder,
including in a Basic auth username or password. The gateway keeps an existing
login. If none is present, it supplies a bearer token or a Git password.
Keep placement strict. A site could store a metadata header or forward a
second copy of the token.

[Redaction](service/redaction.go) checks headers and streaming bodies for
plain text, Base64 and up to two layers of JSON, URL or HTML escaping.
The gateway drops headers that could affect Remote's origin, rejects compressed
and partial responses, and discards unchecked bytes if a stream breaks.

Keep buffering and search time independent of partial matches. Otherwise a
caller could learn how much of a guess was correct. A full match is visible
because the gateway replaces it.

</details>

<details>
<summary>Storage and migration safeguards</summary>

[Storage](storage/store.go) uses `$DATA_DIR/vault/<projectID>.json`.
[AES-256-GCM](storage/sealer.go) binds each value to its project, name and
site. Remote creates `$VAULT_KEY_FILE` on first use and reads it on each use.
[State](state.go) tracks pending container changes, migration and replacement
notices without storing secret values. Recording changes first lets Remote
retry interrupted updates.

1. [Service.Start](service/service.go) waits three minutes to allow rollback.
   The [migration](service/mover.go) selects candidates once. It skips tokens
   when `setup.sh` calls the site directly or the tool's URL variable is taken.
2. Remote verifies that the key matches its records and decrypts existing
   values. Each project waits until the gateway sees its own container connect.
3. [MoveSecrets](../project/service/service.go) locks the project's secrets.
   Remote saves and reads back each token and installs its placeholder before
   removing the readable copy. It retries pending projects every 15 minutes.

</details>

<details>
<summary>HTTP routes and audit limits</summary>

| Route                                                  | Purpose                                                     |
| ------------------------------------------------------ | ----------------------------------------------------------- |
| `GET /api/projects/{id}/vault`                         | List settings without values                                |
| `PUT` or `DELETE` on `/api/projects/{id}/vault/{name}` | Save or remove a secret                                     |
| `GET` or `DELETE` on `/api/vault/notice`               | Show or dismiss the signed-in user's replacement notice     |
| `/vault-gateway/{grant}/{name}/...`                    | Forward a request using the grant without a browser session |

[Project routes](transport/handler.go) require `projects.secrets.manage` and
never return secret values. Remote audits every settings change.

| Gateway event  | Per run                      | Per lasting URL per 24 hours  |
| -------------- | ---------------------------- | ----------------------------- |
| Read           | Log once per secret          | Log once per secret           |
| Possible write | Log each, allow up to 10,000 | Log each, allow up to 100,000 |
| Refusal        | Log up to 1,000              | Log up to 1,000               |

Only `GET` and `HEAD` without a method override such as `_method` count as reads.
See [limits](constants.go) and [grant counters](service/grant.go).

</details>
