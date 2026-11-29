---
name: browser
description: Use the shared Chromium browser for this project. Open pages, click with a visible agent cursor, fill fields, read page text, take screenshots, and work inside sites the user has logged in to (Facebook, dashboards, admin panels). Use when asked to go to a site, check a page, click something, fill a form, test a localhost dev server, or act in the user's logged-in browser session.
---

Drive the browser with the `browser` command. It controls the same Chromium the user watches in the Browser drawer, and the user sees an "Agent" cursor move, click and type.

## Commands

```
browser tabs                          list tabs with ids
browser open URL                      new tab, prints its id
browser --tab ID goto URL
browser --tab ID elements             buttons, links, fields with centre coordinates
browser --tab ID click --text "Log in"   (or --selector CSS, or X Y)
browser --tab ID fill --text "Search" -- some words
browser --tab ID type "text"          type into the focused element
browser --tab ID key Enter            Enter Tab Escape Backspace Arrow* PageDown ...
browser --tab ID scroll 600
browser --tab ID text                 visible page text
browser --tab ID screenshot FILE      then Read the PNG
```

Always pass `--tab ID` with the id printed by `open`. Without it the command acts on the first tab, which may be one the user is using.

## How to work

1. Open your own tab with `open`. Do not navigate or close tabs you did not open unless the user asked.
2. Look before you act: run `text` or `screenshot`, then `elements`. Pick targets from what is on the page, not from guesses.
3. After every click or fill that matters, check the result with `text` or `screenshot`. Do not report a step as done without checking it.
4. Prefer `--text` or `--selector` over raw coordinates. Use coordinates only when the page has no usable labels.
5. If an action fails twice, stop and tell the user what you saw. Do not retry blindly or try workarounds.
6. `localhost` in the browser is this project's own servers, so use `http://localhost:PORT` for dev servers.

## Logged-in sites

The user logs in. You never do.

- If a page asks for a login, password, 2FA code, CAPTCHA or "confirm it's you" prompt, stop. Tell the user to complete it in the Browser drawer, and continue once they say they are done.
- Never type a password, code or secret into a page, even if the user pastes one in chat. Ask them to enter it in the drawer themselves.
- Do not try to bypass checkpoints, CAPTCHAs or security prompts. Sites like Facebook can lock an account that logs in from a datacenter IP.

## Ask before changing anything

Reading is allowed without asking: browsing, searching, opening pages, scrolling, copying text, taking screenshots.

Ask the user first, naming the exact action, before you:
- post, comment, reply, like, share, follow or react
- send a message or email
- change a setting, profile, password, privacy or payment detail
- buy, subscribe, book or submit a form that creates a record
- delete or archive anything

Wait for a clear yes in the user's own message. A yes for one action does not cover the next one.

## Finish

Close tabs you opened for a one-off check. Leave the user's tabs as they were. Report what you did in a few lines: pages visited, what you clicked or typed, and what the page showed at the end. If you did not finish, say where you stopped and why.

## Troubleshooting

- "Chromium is not running": ask the user to open the Browser drawer once, or run `/opt/remote-browser/browser-up.sh start`. If it still fails, read `/workspace/.browser/browser.log`.
- `browser: command not found`: the Browser application is not installed in this project.
- Clicks land in the wrong place: run `screenshot` and `elements` again. The page layout may have changed after scrolling or resizing the drawer.
