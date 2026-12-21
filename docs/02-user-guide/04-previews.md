# Previews

This page shows you how to open a web app that runs in a project and how to share it with people who don't have a Remote account.

When an app in a project listens on a port, Remote gives it a private HTTPS address:

```text
https://<project>--<port>.dev.<your Remote hostname>
```

For example, an app on port 5173 in the project `shop`, on a server at `remote.example.com`, is at `https://shop--5173.dev.remote.example.com`. Use the project's short name, which the **Info** tab of project settings shows under the project name.

## Open a preview

1. Ask the agent to start the app and give you its preview link. Agents in Remote know how to build it.
2. Open the link.
3. Reload it after the app changes.

![The Orbit Tasks demo app open at its private preview address](../assets/screenshots/preview.webp "A project's app at its preview address.")

Only project members and admins who are signed in to Remote can open a private preview. The first visit to a new address can take a few seconds while Remote sets up its certificate.

For a preview to work, the app must:

- listen on `0.0.0.0`, not only on `127.0.0.1` or `localhost`;
- use a port from 1024 to 65535; and
- run in a project that is running.

An app stops when its project stops or restarts. Ask the agent to start it again.

With the Browser app, you and your agent can also open the preview beside the chat. Sign in to Remote once in the Browser app first, because it keeps its own sign-ins. See [Use apps](../01-overview/03-using-apps.md).

## Share a preview publicly

A public link lets anyone open one port of your project without signing in.

1. Point at the project in the sidebar, select the gear icon, then select **Sharing**.
2. Under **Public preview links**, find the port your app uses. Only ports where an app is listening appear.
3. Choose how long the link lasts: **1 hour**, **24 hours** or **7 days**.
4. Select **Share**.
5. Select **Copy** and send the link. Remote shows it only once.

The link opens only that one port. It doesn't give access to Remote, to other ports or to the project's files. To end access early, find the link under the active links and select the revoke button. The link stops working right away.

## When a preview won't load

| Symptom | What to do |
| --- | --- |
| Remote asks you to sign in | Sign in. If you still can't open it, ask a project member to add you under **Sharing**. |
| The page doesn't load or shows an error | Check that the project is running, the app is still running, it listens on `0.0.0.0`, and its port is between 1024 and 65535. |
| The app says the host isn't allowed | Some dev servers block unknown hostnames. Ask the agent to allow the preview hostname in the app's settings. |
| **Public preview links** says no app is listening | Start the app, then select **Refresh** at the top of project settings. |
| A public link stopped working | It expired or someone revoked it. Create a new one. |

For more fixes, see [Troubleshooting](06-troubleshooting.md).
