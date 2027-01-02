# Protected secrets

The settings page and the guides call these **Secrets**. What agents can read,
the project module's plain secrets, are **Variables** there.

Remote encrypts the key and keeps it on the host. The agent calls Remote's
**gateway**, an HTTP proxy that adds the key on the way to the saved site
and checks the reply for copies of the key.

## Protocols

Existing records omit the protocol field and retain their original HTTP
associated data. Non-web records bind the protocol, endpoint, username,
database, host key, SMTP port and a random revision to the
encrypted value. The HTTP gateway excludes them even when a name or host
matches. The destination cannot change without a new value.

The [local bridge](../../../../frontend/public/agent-references/vault-bridge.cjs)
upgrades HTTPS on the existing gateway route. The service validates the signed
project URL and source container before the upgrade. The host terminates the
client handshake, dials the pinned SSH host or verified TLS database and
authenticates using the saved identity. The project gets no signing socket.
Project deletion, rotation and the session deadline cancel the stream.

The [project secrets SDK](../../../../docs/dev/installable-applications/04-backends.md#project-secrets)
binds to an authenticated project installation. Each call checks the app's
`project-use` permission. HTTP requests share the gateway substitution and
redaction code. Streams share the protocol handshake and cancellation on
rotation. Only the container gateway accepts a signed gateway URL.

Mail logins have no project variables. The [application callback](../../../../docs/dev/installable-applications/04-backends.md)
uses the installation’s project and application ID. The service checks the
actor’s app permissions on each call and checks the account revision on each
mail operation. Inbox moves require the app’s `organize` grant and native IMAP
MOVE to a known Archive or Trash folder. Project secret management is separate from using the app. SMTP submission
and IMAP access use verified implicit TLS through the public-address dialer.
The audit event `project.secret.protected.use` records the operation, project,
calling app for mail and endpoint without provider errors, message contents or credentials.

## How a web request works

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

The webhook gets `data: KEY` in the body and no added header. If a request
has no placeholder or login of its own, the gateway adds the key as a bearer
token unless the body length is unknown.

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
    accDescr: The data directory holds encrypted values and vault settings. The encryption key lives separately under /etc.
    Host["Remote host"] --> Vault["/opt/remote.futrx/data/vault/"]
    Host --> Key["/etc/remote.futrx/vault.key<br/>Encryption key"]
    Vault --> Project["PROJECT_ID.json<br/>Settings and encrypted values"]
    Vault --> State["state.json<br/>Updates and notice dismissals"]
```

[Back up the key separately](../../../../docs/03-self-hosting/03-operations.md#back-up).
Losing it makes the saved values unrecoverable. Anyone with root access to the
host, including an agent in a chat outside a project, can read the key and data.

## Existing variables

Upgrades leave every variable unchanged. The sidebar links managers to projects
with variables last set before the first vault startup. Users can
[protect credentials one at a time](../../../../docs/02-user-guide/01-projects.md#review-existing-variables)
and dismiss the notice for their own account.

## Maintainer reference

<details>
<summary>Gateway URLs and agent logins</summary>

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
  removes such a placeholder from the agent's own process, so commands the agent
  runs don't see it either. Services and `/workspace/.env` still have it.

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
can't see a placeholder in a compressed, encrypted or Base64 body.

[Request bodies](service/request.go) are replaced while they are sent. The key
and the placeholder differ in length, which the site is told first:

| Body                             | What the gateway does                                                                                                                        |
| -------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| Up to 256 KB                     | Reads it first and sends the new length.                                                                                                     |
| Larger, placeholder in the start | Sends it without a length.                                                                                                                   |
| Larger, no placeholder there     | Keeps the length, which some sites need for uploads. A placeholder further on ends the request with an error, after the site got part of it. |
| Sent in chunks                   | Replaces it anywhere. Adds no login of its own, because the placeholder may still come.                                                      |

The gateway refuses a placeholder in a header it doesn't pass on, such as
`Referer`. It always sends the base URL as the `Referer`, because some sites
refuse a login form without one.

[Cookies](service/cookies.go) pass in both directions, so a login that sets a
session cookie works. All secrets share Remote's host, so the gateway:

- Ties each cookie to the gateway address of its secret and removes its domain.
  A cookie for a path outside the base URL is dropped.
- Never passes Remote's own login cookies on to a site.
- Renames a `__Host-` cookie for the agent and back for the site, because such a
  cookie can't have a path.

A request with a cookie has its own login, so the gateway adds none. Cookies that
only a load balancer or bot check sets don't count.

[Redaction](service/redaction.go) checks headers and streaming bodies for
plain text and up to two layers of JSON, URL or HTML escaping. It covers all
secrets of the host, because a later request can return what an earlier one sent.
It is a safety net, not a boundary: it doesn't look for other forms, such as
Base64.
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
<summary>Storage and container updates</summary>

[Storage](storage/store.go) uses `$DATA_DIR/vault/<projectID>.json`.
[AES-256-GCM](storage/sealer.go) binds each value to its project, name and
site. Remote generates a random 32-byte key on first use, saves it at
`$VAULT_KEY_FILE` and reads it on each use.
[State](state.go) records the first startup time and who dismissed the notice.
It also records pending container updates so [Service.Start](service/service.go)
can retry them after a restart and every 15 minutes. The notice lists only
projects where the caller can manage secrets. It never includes variable names
or values.

</details>

<details>
<summary>HTTP routes, audit log and request limits</summary>

| Route                                                  | Purpose                                                 |
| ------------------------------------------------------ | ------------------------------------------------------- |
| `GET /api/projects/{id}/vault`                         | List settings without values                            |
| `PUT` or `DELETE` on `/api/projects/{id}/vault/{name}` | Save or remove a secret                                 |
| `GET` or `DELETE` on `/api/vault/variable-review`      | Show or dismiss the user's variable review notice       |
| `/vault-gateway/{token}/{name}/...`                    | Forward a request from the container, without a session |

[Project routes](transport/handler.go) require `projects.secrets.manage` and
never return secret values. The HTTP gateway records only saves
(`project.secret.protected.set`) and deletions (`project.secret.protected.delete`)
in the audit log. Listing secrets and sending requests through the gateway
leave no audit entries, including when the gateway refuses a request.

Each project can make up to 100,000 requests that may change data in 24 hours.
Only `GET` and `HEAD` without a method override such as `_method` count as reads.
See [limits](constants.go) and [counters](service/calls.go).

</details>
