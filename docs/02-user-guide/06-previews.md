# Previews

Use a preview to inspect a web app running in your project. For an existing website where you need to sign in or let the agent navigate, use [Browser](07-agent-browser.md).

## Before you begin

Open a project chat and ask “Start the dashboard in this project, check that it loads and give me its private Remote preview link.”

If you’re running the app yourself, start an HTTP server that listens on `0.0.0.0` or another non-loopback interface. Use a port from 1024 through 65535. A project with a compatible development script can use this command.

```sh
npm run dev -- --host 0.0.0.0 --port 3000
```

Keep unrelated private services on loopback. Only expose the web app you intend to review.

## Open a preview

Follow the link in chat while signed in to Remote. The address uses the project slug and port. For a project named `workshops` using port `3000` on `remote.example.com`, the address is `https://workshops--3000.dev.remote.example.com`.

The first visit can take longer while Remote prepares HTTPS. Reload the page after the app restarts.

![A running web app beside the project chat](../assets/screenshots/live-preview.webp)

## Share one preview

1. Open the project gear and choose **Sharing → Public preview links**.
2. Find the port of the app you just checked. Select a lifetime and choose **Share**.
3. Choose **Copy** before dismissing the link. Remote shows it once.
4. Choose **Revoke link** to end access early. Closing the dialog leaves the link active.

Anyone with the link can use the app until the link expires or you revoke it. Check what the app reveals and lets a visitor change. Revoke active links before reusing a port for sensitive work.

## Preview boundaries

The ordinary preview requires a signed-in administrator or project member. A public link covers one project and one port. It does not grant access to chat, Browser or other ports. Remote removes its own sign-in and sharing cookies before forwarding requests. The web app can use its own cookies and access controls.

## When a preview does not load

Check that the project and app are running. Confirm the port matches the URL, the server listens beyond `localhost`, and the framework accepts the preview hostname. If **Info** shows no usable IPv4 address, try [Repair network](09-project-settings.md#repair-project-networking). Ask the administrator to check wildcard DNS and HTTPS if several projects fail.

## Related documentation

[Preview routing](../03-platform/06-previews-and-browser.md) · [Troubleshooting](12-troubleshooting.md) · [Threat model](../threat-model.md)
