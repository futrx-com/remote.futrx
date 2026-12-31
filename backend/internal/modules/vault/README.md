# Protected secrets

The settings page and the guides call these **Secrets**. What agents can read,
the project module's plain secrets, are **Variables** there.

Remote encrypts the key and keeps it on the host. The agent calls Remote's
**gateway**, an HTTP proxy that adds the key on the way to the saved site
and checks the reply for copies of the key.

## How a request works

When you [protect a key](../../../../docs/02-user-guide/01-projects.md#add-secrets)
named `WEBHOOK_KEY`, Remote gives everything in the project's container two
variables.

| Variable          | What the tool gets                                |
| ----------------- | ------------------------------------------------- |
| `WEBHOOK_KEY`     | A placeholder that marks where the key goes       |
| `WEBHOOK_KEY_URL` | A private gateway URL for this project and secret |

Each agent run also gets a [list](service/service.go) of the project's secrets,
with the site and URL variable of each, at the end of its
[instructions](../run/service/instructions.go). So the agent doesn't have to ask
which site a secret is for.

The agent asks the shell to run `curl`. The shell expands the variables, then
`curl` connects to the URL it was given. Remote doesn't intercept the tool
call or redirect other network traffic.

```mermaid
flowchart TD
    accTitle: The URL determines who receives the request
    accDescr: The gateway adds the protected key. A direct connection to the site bypasses the gateway and gets no key from Remote.
    Tool["curl"] -->|WEBHOOK_KEY_URL| Gateway["Remote gateway"]
    Gateway -->|Adds key| Site["Saved site"]
    Tool -.->|Direct URL<br/>No key added| Site
```

**The gateway URL works only from the project's own container.** In
`/vault-gateway/<token>/WEBHOOK_KEY`, the _token_ names the project. The
gateway uses `WEBHOOK_KEY` to look up the key and its saved destination in
that project.

## Where the key goes

**The gateway puts the key wherever the caller put the placeholder:** in the
path, a query parameter, a header or the body. Everything else stays as the
caller wrote it. This command puts the placeholder in a POST body. Use only a test key with
a request inspector. It can log the entire request.

```sh
curl "$WEBHOOK_KEY_URL" \
  -H 'Content-Type: text/plain' \
  --data-raw "data: ${WEBHOOK_KEY}"
```

The webhook gets `data: KEY` in the body and no added header. A request with
neither the placeholder nor a login of its own gets the key as a bearer token,
or as a password for Git.

**One request can use every secret saved for its site,** through the URL of any
of them. So a login can send an email and a password together. The gateway
refuses the placeholder of a secret for another site and names the right URL.
Otherwise the site would take the placeholder for the value.

**A placeholder in content that the site keeps becomes the real key there.** In
the text of an issue or an uploaded file, for example, others can read it.

## Request substitution and response redaction

In this example, only the POST body changes. Here's what happens if the webhook
echoes it.

```mermaid
sequenceDiagram
    accTitle: Substitution on the way out and redaction on the way back
    accDescr: The gateway puts the real key in the outgoing body. When the webhook echoes it, the gateway restores the placeholder before replying to curl.
    participant A as curl
    participant G as Remote gateway
    participant W as Webhook
    A->>G: POST<br/>data: PLACEHOLDER
    Note over G: Check container<br/>and insert key
    G->>W: POST<br/>data: KEY
    W-->>G: 200 OK<br/>data: KEY
    Note over G: Redact headers<br/>and body
    G-->>A: 200 OK<br/>data: PLACEHOLDER
```

**The gateway filters responses.** If the site replies with just
`OK`, the agent gets `OK`. If it echoes the key, the [redactor](service/redaction.go)
replaces recognized copies in the response headers and body with the placeholder.

Redaction cannot undo what the site logged, forwarded or published. A site
can also return the key in an encoding the redactor misses. Choose a trusted
site and give the key only the permissions the agent needs.

## Who can use a secret?

**Everything in the project's container can use every protected secret, at any
time:** agents, `setup.sh`, terminals, services, scripts and
[CLI API](../../../../docs/dev/agents/cli-api.md) agents. This lasts until
someone deletes the secret. A script that an agent leaves behind can use it too.

The [project module](../project/README.md) writes the placeholders and URLs to
the container's environment and to `/workspace/.env`, alongside the readable
plain secrets. An agent run gets the current ones when it starts. A running
service needs a restart after a secret is added.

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

## Moving existing tokens

Remote automatically moves eligible Hetzner Cloud and Cloudflare tokens once.
Existing tools keep working.
[Replace moved tokens](../../../../docs/02-user-guide/01-projects.md#replace-moved-keys)
because agents could have read them before the move.

## Maintainer reference

<details>
<summary>Gateway URLs, agent logins and Git</summary>

[Environment](service/service.go) returns the variables. Each secret's URL is
`<BASE_URL>/vault-gateway/<token>/<NAME>`. Remote uses a
[tool's own URL variable](service/known_service.go) when available and
`<NAME>_URL` otherwise.

- **Token.** Each project has one, which the server [signs](service/token.go)
  instead of storing. It stays the same after a restart, and a separate update
  process makes the same one via `OpenBeside`.
- **Container.** Remote [checks the source IP](service/container.go) against
  the project's container addresses, so a copied URL is useless elsewhere.
- **Active requests.** Remote cancels them when someone changes or deletes the
  secret, and after 4 hours.
- **Agent logins.** A protected `ANTHROPIC_API_KEY` must not replace the account
  a Claude chat uses. The [harness](../harness/integration/runtime/container_command.go)
  removes such a placeholder from the agent's own process. Services still get it.
- **Git.** Remote uses [`insteadOf`](secret.go) to route matching web and SSH
  remotes through the gateway, which uses the saved address. It skips hosts
  starting with `api.`.

</details>

<details>
<summary>How the gateway checks requests and redacts responses</summary>

The gateway refuses browsers and public source IPs, even for containers
that reach the host over a public network. [Service.Forward](service/service.go)
checks the token, container and path. Requests must stay under the saved
base URL. A [secret of the same host](service/reveal.go) is filled in only if
the request stays under its base URL too. Changing a base URL requires entering
the key again, also from `https://` to `http://`, which sends the key
unencrypted. The [client](integration/upstream/client.go) blocks private and
host addresses when it connects and follows no redirects.

[Substitution](service/placeholder.go) writes the key as the place needs it:
escaped in URLs, forms, JSON and XML, and inside HTTP Basic credentials. It
can't see a placeholder in a compressed, encrypted or Base64 body. Bodies of Git
requests stay as they are, because they carry checksums.

[Request bodies](service/request.go) are replaced while they are sent. The key
and the placeholder differ in length, which the site is told first:

| Body                             | What the gateway does                                                                                                                        |
| -------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| Up to 256 KB                     | Reads it first and sends the new length.                                                                                                     |
| Larger, placeholder in the start | Sends it without a length.                                                                                                                   |
| Larger, no placeholder there     | Keeps the length, which some sites need for uploads. A placeholder further on ends the request with an error, after the site got part of it. |
| Sent in chunks                   | Replaces it anywhere. Adds no login of its own, because the placeholder may still come.                                                      |

The gateway refuses a placeholder in a header it doesn't pass on, such as
`Referer`. It passes on a `Cookie` header only when the placeholder is in it.

[Redaction](service/redaction.go) checks headers and streaming bodies for
plain text, Base64 and up to two layers of JSON, URL or HTML escaping. It covers
all secrets of the host, because a later request can return what an earlier one sent.
The [gateway](transport/gateway.go) returns the status, filtered headers and
redacted body. It drops headers that could affect Remote's origin, rejects
compressed and partial responses, and discards unchecked bytes if a stream breaks.

Keep buffering and search time independent of partial matches. Otherwise a
caller could learn how much of a guess was correct. A full match is visible
because the gateway replaces it, so a short value can be found by guessing.
Values can have any length, because the site decides that. The gateway replaces
a short one wherever the same text stands in a response.

</details>

<details>
<summary>Storage and migration safeguards</summary>

[Storage](storage/store.go) uses `$DATA_DIR/vault/<projectID>.json`.
[AES-256-GCM](storage/sealer.go) binds each value to its project, name and
site. Remote generates a random 32-byte key on first use, saves it at
`$VAULT_KEY_FILE` and reads it on each use.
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

| Route                                                  | Purpose                                                 |
| ------------------------------------------------------ | ------------------------------------------------------- |
| `GET /api/projects/{id}/vault`                         | List settings without values                            |
| `PUT` or `DELETE` on `/api/projects/{id}/vault/{name}` | Save or remove a secret                                 |
| `GET` or `DELETE` on `/api/vault/notice`               | Show or dismiss the signed-in user's replacement notice |
| `/vault-gateway/{token}/{name}/...`                    | Forward a request from the container, without a session |

[Project routes](transport/handler.go) require `projects.secrets.manage` and
never return secret values. Remote audits every settings change.

| Gateway event  | Per project in 24 hours       |
| -------------- | ----------------------------- |
| Read           | Log the first of each secret  |
| Possible write | Log each, allow up to 100,000 |
| Refusal        | Log up to 1,000               |

These entries name the project, every secret used and the request, but no user.
The gateway can't tell which process in the container sent a request.

Only `GET` and `HEAD` without a method override such as `_method` count as reads.
See [limits](constants.go) and [counters](service/calls.go).

</details>
