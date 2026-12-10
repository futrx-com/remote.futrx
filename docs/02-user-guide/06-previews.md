# Previews

A web app running inside a project is reachable at an authenticated HTTPS
preview URL, so you can open it in your own browser tab while the agent works.
For a real website, a login, or a page the agent should drive, use the
[Browser application](https://github.com/futrx-com/remote-applications/blob/main/applications/b/browser/docs/user-guide.md) instead.

## Before you begin

- Use a project you belong to, or an administrator account.
- Start an HTTP app inside the project container.
- Bind the app to `0.0.0.0` or another non-loopback interface. A process bound
  only to `127.0.0.1` or `localhost` is not reachable.
- Listen on a port from **1024 through 65535**, inclusive.

For example, many development servers accept a command shaped like:

```bash
npm run dev -- --host 0.0.0.0 --port 3000
```

The exact flags belong to the framework. The essential requirements are a
non-loopback binding and a supported port.

## Open a preview

1. Ask the agent to start the application, or start it with **Open Terminal**.
2. Open `https://<project-slug>--<port>.dev.<host>` in your browser, for example
   a link the agent printed in the chat.
3. Reload after rebuilding or restarting the app.

**Outcome:** Remote loads the project listener through its authenticated HTTPS
preview hostname. The first request for a new project-and-port hostname can be
slower while on-demand TLS is issued. The TLS allow check confirms that the
project slug and port are valid before a certificate is approved.

```mermaid
flowchart LR
    App["App listens on<br/>0.0.0.0:port"] --> HTTPS["https://slug--port.dev.host"]
    HTTPS --> Auth["Remote session +<br/>project membership"]
    Auth --> Strip["Strip Remote cookies"]
    Strip --> App
```

To show a preview to someone without an account, use a time-boxed public share
link from the project's sharing settings; see
[Project settings](09-project-settings.md).

## Preview boundaries

| Boundary | Current behavior |
| --- | --- |
| Allowed ports | 1024–65535 |
| Preview access | Administrator or project member with a valid Remote session, or a valid share link for that exact project and port |
| Platform cookies | Remote session, OAuth-state, return-location, and share cookies are removed before proxying to project code |
| Selected target | One project and port per hostname |

Project code can still set and receive its own cookies. The cookie stripping
protects Remote's control-plane cookies from being forwarded into the
untrusted project application; it does not make that application trusted.

## When a preview does not load

Check these in order:

1. The project is running.
2. The app process is still alive.
3. Its socket is bound to `0.0.0.0` or another non-loopback interface.
4. Its port is between 1024 and 65535.
5. The project has a usable non-loopback IPv4 address.

If all of these hold but the page still fails, check preview DNS, Caddy,
project membership, and on-demand TLS. See
[Troubleshooting](12-troubleshooting.md) for the operator path.

## Related documentation

- [Previews and browser architecture](../03-platform/06-previews-and-browser.md)
- [Files, Terminal, and application editors](05-files-terminal-and-application-editors.md)
- [Browser application](https://github.com/futrx-com/remote-applications/blob/main/applications/b/browser/docs/user-guide.md)
- [Projects and containers](../02-workspaces/03-projects-and-containers.md)
- [Threat model](../threat-model.md)
