# Previews and browser features

There are two systems:

| System | Purpose | Browser process |
| --- | --- | --- |
| App preview URLs | Reach a web app already running in the project | The user's normal browser opens `slug--port.dev.<host>` |
| Browser application | Share a signed-in browser between user and agent | Chromium runs inside the project container, installed by the [`browser` application](../../applications/browser/README.md) |

Core owns preview URLs and public share links; it has no preview drawer or
element inspector. The Browser application owns everything about the shared
Chromium: its install, launcher, idle shutdown, drawer, and agent skill.

## App discovery and preview URLs

```mermaid
flowchart LR
    App["Project process listens on TCP port"] --> Scan["Backend scans with ss"]
    Scan --> Filter["Exclude loopback-only listeners and deduplicate ports"]
    Filter --> Shares["Project sharing port list"]
    Filter --> URL["https://slug--port.dev.host"]
    URL --> Caddy["Caddy authenticates request"]
    Caddy --> DNS["slug.lxd:port"]
    DNS --> App
```

The discovered ports feed the project sharing settings; a preview URL can also be opened directly for any listening port.

Preview host rules:

- Port must be between 1024 and 65535.
- On-demand TLS asks the backend to confirm the slug is a real project before certificate issuance.
- The authenticated user must be an admin or project member, or the request must carry a valid public share link for that exact slug and port.
- Platform cookies are stripped before the request enters project code.

## Public share links

A preview can be shown to someone who has no platform account. A project member creates a share link for one port; the link authorizes that port and nothing else.

```mermaid
sequenceDiagram
    actor Client as Outside viewer
    participant Caddy
    participant Verify as /auth/verify
    participant Store as projectshares store
    participant App as Project app

    Client->>Caddy: GET https://slug--port.dev.host/?share=TOKEN
    Caddy->>Verify: forward_auth with X-Forwarded-Host and X-Forwarded-Uri
    Verify->>Store: match SHA-256 of TOKEN for this slug and port
    Store-->>Verify: live, unexpired, unrevoked link
    Verify-->>Client: 302 to the same URL without the token, Set-Cookie remote_share
    Client->>Caddy: GET https://slug--port.dev.host/
    Caddy->>Verify: forward_auth with the remote_share cookie
    Verify->>Store: is that link still live?
    Verify-->>Caddy: 200
    Caddy->>App: proxy with remote_share stripped
```

Properties that make this safe to hand out:

- **One port, one project.** The token is bound to the project slug and the port. It is refused on any other host, on Chromium's DevTools port (9222), on ports declared by application web services, and on the main application.
- **Nothing replayable is stored.** `DATA_DIR/projectshares/<projectId>.json` holds only a SHA-256 digest of each token, plus port, label, creator, timestamps, and a revocation stamp.
- **Time-boxed.** Default lifetime 24 hours; the UI offers 1 hour, 24 hours, and 7 days; the service refuses anything under 1 hour or over 30 days.
- **Revocable immediately.** Every request re-reads the link from the store, so revoking one stops the next request, cookie or not.
- **Host-scoped cookie.** `remote_share` is set without a `Domain`, so the browser sends it only to that one `<slug>--<port>.dev.<host>` origin. Its value is `{slug, port, shareId, exp}` signed with the same HMAC key as platform sessions, under a separate domain-separation tag so a share pass can never verify as a session.
- **Token leaves the URL immediately.** The first response is a redirect to the same URL minus `?share=`, so the token stays out of browser history, `Referer`, and the project's own logs. The redirect is also what makes `Set-Cookie` reach the browser: Caddy's `forward_auth` discards the auth response on 2xx and relays only non-2xx responses.
- **Stripped at the container boundary.** `remote_share` is in the Caddyfile `header_up` cookie-strip list, so code running inside the container never sees it.

Endpoints (project membership required; admins reach every project):

| Method | Path | Result |
| --- | --- | --- |
| `POST` | `/api/projects/{id}/shares` | Creates a link from `{port, ttlHours?, label?}` and returns the full URL **once** |
| `GET` | `/api/projects/{id}/shares` | Lists live links as metadata — never a token or digest |
| `DELETE` | `/api/projects/{id}/shares/{shareId}` | Revokes one link |

Operators create and revoke links under **Project settings → Sharing → Public preview links**, which lists each discovered port with a lifetime selector and a Share action.

Changing the cookie-strip list means the Caddyfile template changed, so an existing box needs `sudo bash infra/install.sh` (step `03-caddy.sh`) or `infra/update.sh` before share cookies stop reaching containers.

## Browser application architecture

```mermaid
flowchart LR
    User["User"] -->|"drawer UI in Remote's page"| Remote["Remote: session and membership"]
    Remote -->|"application backend routes"| Backend["Browser host backend"]
    Backend -->|"HTTP over the LXD bridge, access token"| Service["Browser service in the container"]
    Service -->|"CDP screencast and input"| Chrome["Chromium (unprivileged, sandboxed)"]
    Agent["Agent: browser command"] -->|"CDP, loopback"| Chrome
    Chrome --> Profile["Persistent profile in workspace"]
    Chrome --> Xvfb["Xvfb virtual display"]
```

The viewer is drawn by the application's UI extension inside Remote's page, so
it has no hostname, iframe or certificate of its own. Backend routes carry no
WebSocket, so the live view uses batched command posts and overlapping long
polls that return the newest frame. The user can sign in visually while the
agent controls the same Chromium session. The profile lives under
`/workspace/.browser/profile`, so site logins survive container replacement.
Chromium runs as the `browser` user with its sandbox on, as supervised services
with memory and CPU caps. Its DevTools port listens on `127.0.0.1:9222` only;
the service that relays to it listens on the container's bridge address and
accepts only the install's access token (or callers inside the container). The
container needs `security.nesting`, which the managed resource profile sets.

The service stops Chromium after 20 minutes with no request to it and no open
DevTools connection. Core has no browser-specific lifecycle, API, or agent
integration.

## URL and proxy layout

```mermaid
flowchart TD
    Main["https://host"] --> Backend["Main UI and API"]
    AppLaunch["https://host/apps/slug/app/"] -->|302| AppWeb["https://label--project.host/"]
    AppWeb --> WebProxy["Authorized Go web proxy → declared app port"]
    Preview["https://slug--port.dev.host"] --> ProjectApp["slug.lxd:port"]
```

The installer configures host DNS resolution for `.lxd` names through the LXD bridge. Caddy handles public HTTPS and routes to private container addresses.

## Security boundary

```mermaid
flowchart LR
    Request["Public subdomain request"] --> TLS["On-demand TLS allow check"]
    TLS --> Auth["Platform session and membership check"]
    Auth -->|"preview hosts only"| Share["Share link or share cookie check"]
    Auth --> Strip["Strip platform cookies"]
    Share --> Strip
    Strip --> Container["Untrusted project app"]
```

Preview apps may set and receive their own cookies. Caddy removes only the platform's session, OAuth-state, return-location, and share cookies from preview traffic. Application web routes remove all cookies and upstream `Set-Cookie` headers.

## Code map

- App scanning: [`backend/internal/integration/containers/listeners/scanner.go`](../../backend/internal/integration/containers/listeners/scanner.go)
- Browser application: [`applications/browser`](../../applications/browser/)
- Caddy routes: [`infra/templates/Caddyfile.tmpl`](../../infra/templates/Caddyfile.tmpl)
- Share links service: [`backend/internal/service/share/service.go`](../../backend/internal/service/share/service.go)
- Share links store: [`backend/internal/stores/fileprojectshares/store.go`](../../backend/internal/stores/fileprojectshares/store.go)
- Edge share check: [`backend/internal/transport/http/handlers/auth_verify_share.go`](../../backend/internal/transport/http/handlers/auth_verify_share.go)
