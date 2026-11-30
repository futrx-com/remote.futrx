---
name: browser
description: Use the shared Chromium browser for this project. Open pages, click with a visible agent cursor, fill fields, read page text, take screenshots, and work inside sites the user has logged in to (Facebook, dashboards, admin panels). Use when asked to go to a site, check a page, click something, fill a form, test a localhost dev server, or act in the user's logged-in browser session.
---

Drive the browser with the `browser` command. It controls tabs in the user’s Browser context. The Browser drawer shows an “Agent” cursor for clicks.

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
browser --tab ID scroll 600 [X Y]
browser --tab ID text                 visible page text when needed
browser --tab ID screenshot          save a viewport PNG to /tmp/browser/
browser --tab ID --screenshot click --text "Sign in"
browser --tab ID --screenshot fill --selector 'input[type=date]' -- 2000-01-02
```

## How to work

1. Run `browser tabs` once in the current chat turn, even if it failed on an earlier turn. Remote binds the sender’s Browser context separately for each turn. If you already tried an unsupported command such as `browser contexts`, run `browser tabs` before reporting a problem. If the context is unavailable, ask the user to open the Browser drawer on the device they sent the message from. For terminal or background runs without a bound context, use `browser --context ID tabs` if the command asks you to choose one. If the user refers to a page they already have open, use the existing tab. Open a tab only when the requested page needs one. Pass its ID with `--tab ID`.
2. Take a screenshot and open the returned PNG with your image-reading tool when you need to see the page. The screenshot uses viewport CSS pixels, so you can click the pictured coordinates if your image viewer shows the original size or you account for its scaling. Use a fresh image after scrolling or layout changes.
3. If the user gave a clear button or link name, try that exact label directly with `--screenshot click --text`. The command performs the action and takes a screenshot in one call. Inspect the result before making another change. If the action completed and only the capture failed, take a standalone screenshot. Use `elements` or `text` only when you need additional details.
4. Fill only fields the user requested, and use `YYYY-MM-DD` for date inputs. Verify the result visually or from the field value before reporting it. If a target is ambiguous or the action fails, inspect the current screenshot before a targeted retry. Stop after two failed attempts at the same action.
5. Stop when the requested action is verified. A request to click Sign in ends when the sign-in screen opens.
6. `localhost` in the browser refers to the project container.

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
- Clicks land in the wrong place: capture a fresh screenshot and check the target. The page layout may have changed after scrolling or resizing the drawer.
