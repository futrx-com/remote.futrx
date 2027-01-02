# Backends and container programs

This page explains where your app's code runs: a Go backend on the Remote host, programs inside a container, and install scripts.

| Part | Source | Runs |
| --- | --- | --- |
| Host backend | `backend/main.go` | One process per installed copy, on the Remote host |
| Container programs | `backend/container/` | Commands in `/usr/local/bin` inside the container |
| Install scripts | `infra/install.sh` | As root inside the container |

You submit Go source. The release build compiles it into static Linux executables.

A project install uses the project's container. A global install adds a copy to every project, or uses one dedicated `futrx-app-<id>` container.

## Host backend

A host backend is a Go `package main` in `backend/` that implements three methods. This is a complete backend:

```go
package main

import (
	"net/http"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
	"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc"
)

type backend struct{ router *applications.Router }

func main() {
	b := &backend{router: applications.NewRouter()}
	b.router.GET("hello", "Greet the caller", func(req applications.Request) applications.Response {
		return applications.JSON(http.StatusOK, map[string]string{"hello": req.Caller.Email})
	})
	rpc.Serve(b)
}

func (b *backend) Describe() (applications.Descriptor, error) {
	return applications.Descriptor{APIVersion: applications.APIVersion, Routes: b.router.Routes()}, nil
}

func (b *backend) Init(applications.Instance) error { return nil }

func (b *backend) Handle(req applications.Request) (applications.Response, error) {
	return b.router.Serve(req), nil
}
```

Put larger code in child packages such as `backend/internal/<domain>/`, imported as `futrx.local/catalog/applications/<id>/backend/internal/<domain>`. Remote generates the Go module, so don't add `go.mod`, `go.sum` or `go.work` under `backend/`. The contract is in [`pkg/applications`](../../../backend/pkg/applications/contract.go).

`Init` receives the installed copy: scope, project, container, resolved `Env` (including generated secrets) and `DataDir`, a host folder for your data. `DataDir` survives restarts and upgrades. Uninstall deletes it.

### Calling the backend

From your [UI extension](03-ui-extensions.md):

```js
const greeting = await remote.backend.call("hello", { projectId: context.projectId });
```

Over HTTP, a signed-in user calls `/api/applications/<instance>/backend/<path>` for a global copy, or `/api/projects/<project>/applications/<instance>/backend/<path>` for a project copy.

Remote sets `Request.Caller` (email, admin flag, permissions), so you can trust it. It never forwards the user's cookies or `Authorization` header. Bodies are limited to 1 MiB.

Anyone who can use the installed copy can call its backend. Set `"backend": { "access": "admin" }` to allow only administrators. Check finer rules with [permissions](05-agents-and-events.md#permissions).

### Project chat and member lookups

Set `backend.projectDirectory` to `true` for a project app. Request only the fields needed for the current call. For example, to validate a chat before linking it to a record, use the running project installation's ID.

```js
await remote.backend.call("link", {
  instanceId,
  query: { remoteChats: chatId },
  body: { chatId },
});
```

| Query | Remote supplies in the Go backend |
| --- | --- |
| `remoteChats=list` | `Request.Project.Chats` with IDs and titles in this project |
| `remoteChats=<id>` | The same slice with one match, empty for an unknown or out-of-project chat |
| `remoteMembers=list` | `Request.Project.Members` with the project's member emails, subject to `projects.access.manage` |

You can combine the member and chat queries. Remote selects the project from the installation and rechecks access for the current caller. Global copies cannot request lookups. A failed authorization or lookup stops the call before it reaches your backend.

**Validate the returned values on every write.** The client controls both the request body and query and can omit either. Reject a link if `req.Project == nil`, if the submitted ID is empty, or if no returned chat has that exact ID. Check assignments against the returned member list in the same way. An omitted query or disabled capability leaves `req.Project` nil. Lookups return no transcripts, agent sessions or account credentials.

### Project secrets

A Remote extension and a packaged FutrX app can share one `backend/main.go`.
Set `"backend": {"secrets": true}` in `application.json`, use only the
`project` scope and declare the `project-use` permission. A project member
saves the login once in **Project settings → Secrets**. Other authorized
apps can use that same login. Editing a login requires separate permission.

Both screens call a route you implement. For example, an extension receives
`remote` when activated. In a packaged FutrX app, import it from
`#core/transport/request.ts` in a transport module. The call is identical.

```ts
const data = await remote.backend.call("reports/latest", { body: {} });
```

With multiple installations, pass the extension's current `instanceId`.
On the FutrX origin, Core selects the running installation from the address
and signed-in session. Its `/_remote/backend/` route uses the regular
backend handler, including access checks. The browser never supplies the
identity or a vault token. Use `remote.backend.fetch` for binary replies.
The app's own `/api/` still goes to its container. Older packages can copy
the current client from the template or fetch `/_remote/backend/reports/latest`
on their own origin with the `X-Remote-Backend: 1` header.

In the host's `Handle` method, `req.Secrets()` returns a capability for this
request. Check for nil. Core binds the user, app and project, and the vault
checks permission again for every operation. Use a fixed operation for each
route. Never expose a general proxy, credentials or arbitrary SQL to a browser.

| SDK method | Result |
| --- | --- |
| `List(ctx)` | Project keys, protocols and login metadata. HTTP entries include a placeholder. |
| `HTTP(ctx, applications.SecretHTTPRequest{Key: "REPORTS", Method: "GET", Path: "/latest"})` | Filtered HTTP response from the saved site. Each body is limited to 8 MiB. Remote adds bearer authentication by default or replaces placeholders in the request. |
| `Dial(ctx, "DATA")` | A request-scoped `net.Conn` for SSH (including SFTP), PostgreSQL or MySQL. Use the same client handshake as the [local bridge](../../../frontend/public/agent-references/vault-bridge.cjs) with the saved username and database. Close the connection before returning. |
| `Mail().Do(ctx, applications.MailRequest{Action: "accounts"})` | Project mailboxes. The mail operations and grants below apply. |

HTTP and Dial require an interactive POST to the app handler, even for an
upstream GET. A handler timeout ends the session. A login change ends
active operations using it. Agent turns retain only the mail operations
described below. Existing environment placeholders and container gateway
addresses continue to work. A standalone preview has no installed host.

### Protected mail

For mailbox access alone, set `backend.mail` to `true`. This remains a
narrower option for existing packages. Use only the `project` scope and declare a
`project-use` [permission](05-agents-and-events.md#permissions). In **Project settings → Secrets → Add secret**,
a secret manager saves an Email, IMAP or SMTP login once for the project.

During `Handle`, call [`req.Mail()`](../../../backend/pkg/applications/mail.go)
to operate on mailboxes in the installation’s project. Remote derives the app
and project from the installation and rechecks the signed-in user’s app
permissions on each call. Any app with this capability can use the same
mailboxes. The `projects.secrets.manage` permission controls editing the
secrets separately. The server handles login and keeps the password. The
callback expires when the request ends. Check for a nil callback on older hosts.

```go
mailbox := req.Mail()
if mailbox == nil {
    return applications.Text(403, "Mail unavailable"), nil
}
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
result, err := mailbox.Do(ctx, applications.MailRequest{Action: "accounts"})
```

| Action | Request | Result |
| --- | --- | --- |
| `accounts` | No other fields | `Accounts` lists ID, address, protocol and revision. |
| `list` | Set `Account` and `Revision` from the account. Optionally set `Sent` or `Query`. | `Messages` contains IMAP previews. |
| `message` | From an interactive POST, provide the account, revision and selected `Folder`, `UID` and `Validity`. | One message with selected headers and a MIME index. Set `Section` to fetch a single part on demand. |
| `thread` | Include the account and revision plus the selected message's `Folder`, `UID` and `Validity`. | `Messages` contains the conversation. Treat all message bytes as untrusted input. |
| `archive`, `trash` | Include the same fields as `thread` for one Inbox message. | A native IMAP MOVE to the existing Archive or Trash folder. The call fails if the folder or MOVE support is missing. |
| `send` | Include the reviewed account and revision, envelope `Recipients` and the complete message in `Raw`. | Success means SMTP accepted the message. `Saved` reports whether Remote saved an IMAP copy. |

For a viewer, `message` avoids a conversation search. Read `Parts` for the
first plain text and HTML alternatives (up to 512 KiB each) and metadata for
up to 128 MIME leaves. Each part retains its transfer encoding. Request one
part with its exact `Section` to load up to 12 MiB encoded. IMAP reads use
PEEK and read-only selection. Treat markup, filenames and media types as
untrusted and keep any external image requests under the user's control.

Apps can enable `backend.agentTools` for project chat commands. Remote binds
the tool call to the current user, project and installation. Treat mail as
untrusted data and keep human approval routes separate. Background turns
cannot use mail. Chat tools may read and request `archive`. Both moves require
POST and the app’s `organize` permission. Only an interactive request may
submit mail or move it to Trash. Require user approval for each such action
and bind approval to the exact message and account revision.

Sending requires a POST request and a granted project action named `send`.
Have the user review the sender, recipients and exact message before sending.
Keep the reviewed bytes and revision bound to that user. A changed login
requires a new review. A timeout can leave delivery uncertain, so avoid
automatic retries.

### Lifecycle and failures

- Stop and uninstall end the process. A new release replaces it on the next call or event.
- After a crash or server restart, it starts on the next call or event, or at once with `"background": true`.
- A panic fails only that call. A call longer than `backend.timeoutMs` (default 15000, maximum 300000) fails, and the process keeps running.
- `Handle` can run concurrently, so protect shared state.

## Container programs

Put Go programs for the container in `backend/container/`:

```text
backend/container/main.go              ->  /usr/local/bin/<app-id>
backend/container/cmd/my-tool/main.go  ->  /usr/local/bin/my-tool
```

Use `cmd/<name>/` to pick names or ship several commands. If `cmd/` exists, the root package is not built. Don't import Remote packages or host code here.

On install and upgrade, Remote copies the commands into `/usr/local/bin` before your install script and service run, and removes them on uninstall. In a project, agents can run them too.

To keep a program running, declare a `service`. Remote writes the systemd unit, starts it, and retries the `healthcheck` for up to a minute:

```json
"port": { "internal": 8400 },
"service": {
  "name": "my-app",
  "command": ["/usr/local/bin/my-app", "serve", "--port", "{{internalPort}}"]
},
"healthcheck": { "command": "/usr/local/bin/my-app ping --port {{internalPort}}" }
```

`port.internal` also maps a host port, on `127.0.0.1` by default. Don't write unit files yourself. Fields: [application.json](02-application-json.md).

## Install scripts

Remote runs `infra/install.sh` when it exists. Use it for work the manifest can't express, such as OS packages.

- It runs as root with `bash -s` inside the container, with an 8-minute timeout.
- It receives `APP_APPLICATION_ID`, `APP_APPLICATION_NAME`, `APP_APPLICATION_VERSION`, `APP_SERVICE`, `APP_INTERNAL_PORT` and one variable per `env[]` entry, with defaults and generated secrets filled in.
- It must be idempotent. It runs again on retry, on every upgrade, when Remote restores a replaced project container, and on start if the service unit is missing.
- A non-zero exit marks the copy `error` and shows the end of the output.

```bash
#!/usr/bin/env bash
set -euo pipefail
if ! command -v jq >/dev/null; then apt-get update -qq && apt-get install -y jq; fi
id -u my-app >/dev/null 2>&1 || useradd --system my-app
install -d -o my-app /var/lib/my-app
```

Never print secrets. Escape them before writing SQL or config files.

An optional `"preinstall": "infra/preinstall.sh"` runs before the commands are copied. Use it to retire what an older release left behind.

### Uninstall scripts

Declare `"uninstall": "infra/uninstall.sh"` explicitly. Review requires one when you ship a custom install or preinstall script. On a project uninstall, Remote stops the service, runs your script, then removes the unit, commands and skills.

- Remove only what your install created. Keep shared packages and project data.
- Tolerate partial installs: a retry after a failed install can run it too.
- The project container must be running. If the script fails, the copy stays so the user can retry.
- A global uninstall deletes the dedicated container and skips the script.

## Container recovery

When Remote replaces a project's container (for example, on a workspace upgrade), it reinstalls every running copy. Stopped copies stay stopped. Only the project workspace survives, so keep durable data there or in `DataDir`.

## FutrX apps

A FutrX app is a complete web app with a Go server, Preact screens and SQLite. People can install it on their phone or desktop. Add `"futrxApp": {}` to `application.json` and run `tools/dev check`. The first run creates a starter in `futrx-app/`. Later runs keep your files. Read its `AGENTS.md` before you edit it.

It can be your whole app or work beside a host backend. Each has its own job:

| | FutrX app | Host backend |
| --- | --- | --- |
| Runs | In the project container | On the Remote server |
| Serves | Its own address | Panels, events and agent tools in Remote |
| Keeps data in | `/workspace/.futrx-apps/<app-id>` | `DataDir` |

- **Address.** Remote picks the subdomain and an internal port. They stay the same across updates, stops and container replacements. In Go, read the address from `app.json`, which Remote fills in.
- **Access.** Remote checks sign-in and project access on every request. Don't add your own sign-in.
- **Start and stop.** systemd restarts a crashed or hanging server. **Stop** closes the address, then stops the server. It stays stopped after a restart or update until someone selects **Start**.
- **Updates.** Remote opens a new version only after it answers `/healthz` and `/build.txt`. If anything in the update fails before that, the previous version keeps running, together with the `service` it came with. Database migrations and what your install script changed aren't undone, so keep them compatible with the previous version. An update that removes `futrxApp` can't go back to it.
- **Logs.** Open **App log** under **Applications → Installed** in the project's settings.
- **Uninstall.** Removes the server, its address and its files. The data folder stays in the project. Say so in your README.

Inside `futrx-app/`, `./app ship` checks, tests and builds the app without starting it. Don't use `./app install` there. It is for FutrX apps made without the SDK.

If your app had a `service` and a `web` block before, replace `web` with `futrxApp` and keep its `subdomain` and `port`. Remove the `service` if the new server replaces it, and Remote stops and deletes the old one during the update. If you keep the service, move it to another port or a Unix socket.

## Web routes

For a new web app, use a [FutrX app](#futrx-apps). Use a web route for a server you run yourself. Declare a service that listens on `0.0.0.0`, and a `web` block:

```json
"web": { "port": 8400, "subdomain": "editor" }
```

Users open `https://<remote-host>/apps/<project-slug>/<app-id>/`. Remote redirects to `https://editor--<project-slug>.<remote-host>/` and proxies to port 8400.

- `subdomain` is a lowercase DNS label without `--`. `port` is 1024 to 65535.
- Remote checks project access on every request and strips cookies both ways, so your app can't use its own cookies.
- A stopped app returns 404. A service that doesn't answer returns 502.
- The server needs wildcard DNS for `*.<remote-host>`. See [Install](../../03-self-hosting/01-install.md).

For WebSockets on Remote's origin, declare `"socket": { "port": 8401 }` and connect to `/api/projects/<project>/applications/<instance>/socket/<path>`.
