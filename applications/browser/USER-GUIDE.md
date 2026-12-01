# Browser

Browser is an installable application that gives a project one Chromium
session shared by a person and an agent. Use it when the work depends on a
real website, a visual login, consent, or another step that cannot be
completed through the local app preview.

To see an app running in the project, open its preview URL instead; see
[Previews](../../docs/02-user-guide/06-previews.md).

## Before you begin

- Install **Browser** in the project: **Settings → Applications**. The first
  install downloads a pinned Chrome build into the container, so allow a few
  minutes.
- Decide whether the agent may access the sites and account data in this
  browser profile. Login state is deliberately shared and persistent.
- Follow the target site's terms. Human intervention is not permission to
  bypass an access-control challenge.

## Sign in once, then let the agent work

1. Open the project chat and open the **Browser** drawer (globe icon).
2. The drawer starts Chromium on first use. In the page, go to the site and
   complete the permitted login, consent, or account-selection steps yourself.
3. In the chat, select the `browser` skill and send a precise browser task.
4. Watch the page. Take over with the mouse and keyboard whenever the site
   needs a human decision, then tell the agent to continue.

The agent drives the same Chromium through the `browser` command, and you see
an "Agent" cursor move, click and type. A login you completed is immediately
available to the agent. The agent never types passwords or codes: it stops and
asks you to finish the login in the drawer.

## What runs where

- Headless Chromium runs in the project container as the unprivileged
  `browser` user with its sandbox on.
- The drawer is part of Remote's own page, not a separate site. It streams the
  active tab as images and sends your clicks and keys back through Remote's
  authenticated application routes. Chromium's own toolbar never appears; the
  drawer has its own tabs and address bar. A closed drawer stops streaming.
- The DevTools port listens on `127.0.0.1:9222` inside the container only.
- The profile, with saved logins, lives in `/workspace/.browser/profile`, so it
  survives container replacement.

Chromium stops by itself after 20 minutes with no request to the browser
service and no open DevTools connection. Uninstalling the application stops it and
keeps the profile.

## Security and operating boundaries

- Every authorized actor and agent working in the project reaches the same
  profile.
- There is no per-task profile, per-chat session, or incognito boundary.
- The browser has normal outbound network access.
- Sign out on the website or clear its data when persistence is not desired.
- Some sites block automation. Do not defeat CAPTCHA, anti-bot, consent, or
  authorization controls that the site requires.

Treat the profile like a project credential store: only sign in to accounts
whose scope is appropriate for every trusted agent and project collaborator.

## Feature reference

| Feature | How to use it | Boundary |
| --- | --- | --- |
| Open the shared browser | Open the **Browser** drawer (globe) | Starts the project's Chromium as needed |
| Share login with agent | Sign in in the drawer, then select the `browser` skill | One profile for the whole project |
| Human intervention | Click and type in the drawer | Same session as the agent |
| Persist site sessions | Reopen the drawer later | Profile lives in `/workspace/.browser/profile` |
| Automatic stop | Leave the drawer and agent idle | Stops after 20 minutes with no activity |

## Troubleshooting

### The Browser drawer does not connect

1. Confirm the project is running and the Browser application is installed and running.
2. Open the drawer again; it starts Chromium on first use.
3. Read `/workspace/.browser/browser.log` in the project for Chromium start-up errors.
4. If Chromium's sandbox cannot start on the host, create
   `/workspace/.browser/allow-no-sandbox` to opt in to running without it,
   then reopen the drawer.
5. Check container capacity; Chromium is capped at 1.5 GB.

### The website asks for consent or blocks automation

Take control in the shared browser, complete the permitted human step, then let the agent continue. Some sites prohibit automation; follow the site's terms and never bypass an access-control challenge.

## Related documentation

- [Application README](README.md)
- [Browser architecture](OVERVIEW.md)
- [Previews](../../docs/02-user-guide/06-previews.md)
- [Threat model](../../docs/threat-model.md)
- [Known limitations](../../docs/known-limitations.md)
