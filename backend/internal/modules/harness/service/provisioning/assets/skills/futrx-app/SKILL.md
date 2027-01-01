---
name: futrx-app
description: Create a whole app (PWA) that the user will install and keep using on phone and desktop, with a Go backend, Preact frontend and SQLite. Use only for a complete new app, or to extend one made with this skill. Not for a single page, report, preview or existing project, and not for Remote Marketplace apps.
---

# FutrX app

If `app.json` has `"package": true`, the app is part of a Remote Marketplace or private app. Use the remote-application skill for building and releasing it, and this page only for step 3.

To extend an app made with this skill, open its folder (it has `app.json` and `guardrails/`) and start at step 3.

## 1. Decide

Choose a name, a one-sentence purpose, the things the app keeps (its modules) and a [Lucide](https://lucide.dev/icons) icon. Say what you chose. Ask only when the answer would lead to a different app.

## 2. Create

Set `host` to the hostname of the Remote link in your project instructions.

```sh
host=remote.example.com
kit=$(mktemp -d)
curl -fsS "https://$host/agent-references/futrx-app.tar.gz" | tar -xz -C "$kit"
node "$kit/new-app.mjs" "Recipes" --host "$host" \
  --about "Everything our family cooks" --icon chef-hat \
  --modules recipes:chef-hat,shopping-lists:shopping-cart
```

This builds, tests and starts the app in `/workspace/recipes` as a permanent service and prints its address. The first app in a project can take five minutes on a small server, so allow ten minutes and don't edit the app until it finishes. Add `--color "#e4572e"` for another palette. `--folder`, `--port` and `--no-start` also exist.

Every app already has installing, offline use, live updates, notifications, reminders, scheduled jobs, settings, nightly backups, light and dark, tests and guardrails.

## 3. Make it theirs

Read the app's `AGENTS.md`, and `guides/design.md` before designing screens. Follow the user's visual direction. Without one, keep the starter's look.

1. Each module starts as a plain list. Change its table, types, checks and screens to what it really is. Before there is real data, edit `001_*.sql` and delete `.data/db`. After that, only add migrations.
2. Home answers the question people open the app for.
3. Put realistic samples in `guardrails/sample-data.mjs`.
4. If the app needs AI, read `guides/agents.md` first. Remote supplies the connection, so never ask for a key.

Never add a second server, a dev server or a cron job. Never delete an app's data. `./app uninstall` keeps it.

## 4. Prove it

1. `./app ship` until it passes. Fix the code, not the guardrail.
2. `./app browser`, then look at the pictures in `.cache/browser`. This needs Remote's Browser app. If the project doesn't have it, finish the build, then ask the user to install it in the project's settings under **Applications → Available**, so you can test the app. Don't install another browser.
3. Use the main flow once in the browser and do the navigation checks in `guides/design.md`. Remove what you typed.
4. `./app screenshots`, then commit.

## 5. Hand it over

Give the address and how to install it (iPhone: Safari, Share, Add to Home Screen. Chrome: Install). Say that iPhones allow notifications only from the home screen, that the address needs their Remote sign-in, and that backups stay on the same server unless they download one in Settings.
