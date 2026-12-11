# Preview access

## Owns

Who may reach a project's dev URLs. Caddy asks `GET /auth/verify` before
every request to the platform's forward-auth hosts and lets the request
through only on a 200.

- **Preview hosts.** `<slug>--<port>.dev.<base>` maps to a project and a
  port. A caller needs a session, and either the administrator role or
  access to the project. A host on another base domain, or any other host,
  is checked as the main application: a session of a registered account.
- **Workspace tool ports.** The IDE (8842), terminal (8843), files (8844),
  and browser (9222) ports additionally need the tool's permission from
  `workspaceaccess`, evaluated against the current policy on every request,
  so a revocation applies to existing sessions at once.
- **Share links.** On any other preview port, a visitor with a live share
  link from `projectshare` passes without a session. The first request,
  carrying `?share=<token>`, is answered with a redirect to the same URL
  without the token that sets the `remote_share` cookie: a host-only,
  HttpOnly, Secure, SameSite=Lax cookie holding a share pass signed by
  `auth`. Later requests present the cookie; the pass must match the slug
  and port, and the link is re-read every time, so revoking it takes effect
  on the next request. A redirect is used because Caddy's `forward_auth`
  drops the headers of a 2xx answer.
- Without a session the browser is sent to the platform's sign-in page,
  with `return_to` set to the original URL when it stays on the platform's
  domains.

The feature stores nothing.

## Routes

Served by the handler in `transport/`:

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/auth/verify` | Forward-auth check for the main application, preview, and workspace hosts |

| Answer | When |
| --- | --- |
| `200` | The request may through |
| `302` | A share token was exchanged for the cookie, or the caller must sign in |
| `401` | The caller must sign in and no base URL is configured |
| `403` | The project, the account, or the workspace policy refuses the caller |
| `404` | The preview host names no project |

## Depends on

- `auth`: the session in the request, the user directory, and signing and
  verifying share passes. The handler gets the session token through its
  `Config.SessionToken`, which the wiring fills with the auth transport's
  `SessionToken`, since a transport may not import another feature.
- `project`: resolving a slug and checking membership.
- `projectshare`: validating share tokens and re-reading links. Optional;
  without it preview hosts need a session.
- `workspaceaccess` and `core/access`: the workspace tool permissions,
  evaluated as the signed-in user. Without workspace access every tool port
  is refused.
