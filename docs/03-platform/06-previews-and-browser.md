# Previews and browser features

Choose what the other person needs to see. A client reviewing a draft website usually only needs a preview. A teammate checking a report in a signed-in service might need the project's Browser.

| Goal | Open | Who can use it |
| --- | --- | --- |
| Review a site running in the project | `https://<slug>--<port>.dev.<host>` | Members and administrators, plus anyone with a valid link for that port |
| Open an installed application's web interface | The application in Remote, which can redirect to `https://<label>--<project>.<host>/` | Authorized Remote users |
| Work with an agent in the same browser | The **Browser** drawer in a project with Browser installed | People and agents with access to that project share one Chrome profile |

If a preview fails, check that the project and service are running. The service must listen on a network address the proxy can reach, such as `0.0.0.0`. A listener on `127.0.0.1` alone won't work.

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

1. Open **Project settings → Sharing → Public preview links**.
2. Select the port for the site, choose a lifetime and select **Share**.
3. Copy the link while it is visible. Remote only returns it once.
4. Revoke the link from the same panel when the review is over.

**Anyone with the link can interact with the service on that port.** For example, a visitor could submit a form or change data if the site allows it. Check the site with sample data before sharing it. A link does not grant access to chats, other ports or the project itself.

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

### Limits on a link

A project can have up to 50 active links.

- **One port, one project.** The token is bound to the project slug and the port. It is refused on any other host, on Chromium's DevTools port (9222), on ports declared by application web services, and on the main application.
- **Nothing replayable is stored.** `DATA_DIR/projectshares/<projectId>.json` holds only a SHA-256 digest of each token, plus port, label, creator, timestamps, and a revocation stamp.
- **Time-boxed.** Default lifetime 24 hours; the UI offers 1 hour, 24 hours, and 7 days; the service refuses anything under 1 hour or over 30 days.
- **Revocable immediately.** Every request re-reads the link from the store, so revoking one stops the next request, cookie or not.
- **Host-scoped cookie.** `remote_share` is set without a `Domain`, so the browser sends it only to that one `<slug>--<port>.dev.<host>` origin. Its value is `{slug, port, shareId, exp}` signed with the same HMAC key as platform sessions, under a separate domain-separation tag so a share pass can never verify as a session.
- **The first request redirects.** Remote sets a cookie and sends the browser to the same URL without `?share=`. Original links can remain in messages, logs or browser history. Treat them like passwords.

- **Stripped at the container boundary.** `remote_share` is in the Caddyfile `header_up` cookie-strip list, so code running inside the container never sees it.

Endpoints (project membership required; admins reach every project):

| Method | Path | Result |
| --- | --- | --- |
| `POST` | `/api/projects/{id}/shares` | Creates a link from `{port, ttlHours?, label?}` and returns the full URL **once** |
| `GET` | `/api/projects/{id}/shares` | Lists live links as metadata — never a token or digest |
| `DELETE` | `/api/projects/{id}/shares/{shareId}` | Revokes one link |

If you maintain the proxy, apply changes to its cookie filters with a [full infrastructure update](../04-operations/09-deployment-and-operations.md#update-flow).

## Browser application architecture

Open **Browser** to take over from an agent, complete a sign-in or check a result from another device. Browser stores its profile under `/workspace/.browser/profile`. Closing the drawer does not sign you out, and sessions can survive a container replacement. Use an account suitable for the whole project. Keep personal sessions in a separate project.

See the [Browser app overview](https://github.com/futrx-com/remote-applications/blob/main/applications/b/browser/README.md) for details on the shared Chrome session and how the drawer connects to it.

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

- App scanning: [`backend/internal/modules/container/integration/listeners/scanner.go`](../../backend/internal/modules/container/integration/listeners/scanner.go)
- Browser application: [`applications/b/browser`](https://github.com/futrx-com/remote-applications/tree/main/applications/b/browser/)
- Caddy routes: [`backend/cmd/infra/templates/Caddyfile.tmpl`](../../backend/cmd/infra/templates/Caddyfile.tmpl)
- Share links service: [`backend/internal/modules/projectshare/service/service.go`](../../backend/internal/modules/projectshare/service/service.go)
- Share links store: [`backend/internal/modules/projectshare/storage/store.go`](../../backend/internal/modules/projectshare/storage/store.go)
- Edge share check: [`backend/internal/modules/previewaccess/transport/handler.go`](../../backend/internal/modules/previewaccess/transport/handler.go)
