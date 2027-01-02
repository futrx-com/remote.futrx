# Working on __NAME__

One installable web app (PWA): Go backend, Preact frontend, SQLite. Everything is in this folder.

## Finish every change

1. `./app ship`: guardrails, tests, build, restart. Not done until it passes.
2. If people see the change: `./app browser`, then look at the pictures in `.cache/browser`.
3. Commit.

`./app build` prepares a local build. `./app ship` checks the new release before serving it and restarts the previous release if startup fails. Both use the same `.data/`. Keep migrations compatible with the previous release because rollback leaves database changes in place.

`./app help` lists the rest.

## Where things go

```
app.json                     name, color, icon, port, secrets
backend/cmd/app/             start. modules.go lists the modules
backend/internal/core/       shared parts. Knows no module
backend/internal/modules/<name>/   module.go → transport/ → service/ → types/, and storage/ with migrations/
frontend/src/screens/        one file per screen, listed in registry.ts (nav: true puts it in the menu)
frontend/src/modules/<name>/ ui/ → hooks/ → services/, transport/
frontend/src/core/           ui, hooks, state, services, transport, platform (device features), styles
.data/                       database, files, keys. Never commit, print or upload it
```

New part: `./app new-module notes --icon notebook` makes a working list with table, screens and tests to change.

## Navigation

Use `Screen` and the shared router. Put main screens in swipe order in `frontend/src/screens/registry.ts` with `nav: true`. Use `--no-menu` for secondary modules. Link within the app with `Link`, `LinkButton`, `Row` or `go()`. Give details a `backTo` fallback for direct links.

Tabs stay mounted to preserve scroll and drafts. Read the screen’s own `path` and `params` and use `useActiveScreen()` for effects that should stop in the background. Mark custom drag controls with `data-no-swipe`. When changing navigation, run the [phone checks](guides/design.md#navigation-checks).

## Project secrets in packaged apps

If `app.json` has `package: true`, use [the same SDK as a Remote extension](https://github.com/futrx-com/remote.futrx/blob/qa/docs/dev/installable-applications/04-backends.md#project-secrets). A transport module imports `remote` from `#core/transport/request.ts` and uses `remote.backend.call("reports/latest", { body: {} })` or `remote.backend.fetch`. The installed app's host handler uses `req.Secrets()` for HTTP, SSH/SFTP, databases and mail. Keep credentials and login logic out of browser code. Use `backend.secrets` and `project-use` in the parent application manifest.

## Data

What the user would miss if the phone were lost belongs on the server.

| What | How |
|---|---|
| Things the user makes | A module with its own table |
| Choices | `app.Settings.Define` in `Start`, `useSetting("notes.view", "list")` on the screen |
| Files | `.data/files/<module>/<id>` and a row. See data.md |
| Adding offline | `addAnywhere(path, body)` and `<WaitingCard>`. Changing and deleting need a connection |
| Text being typed | `useDraft` |
| Only for this device | `useDeviceValue`; large or private: `core/platform/device-store.ts` |
| Keys for services | The owner adds a project secret in Remote. Name it in `secrets` in `app.json`, `./app restart`, `app.Config.Secret("NAME")` |

Answers of `routes.Get` are kept on the device for offline use, those of `routes.Private` are not.

## Work

- **On a clock:** no cron and no timers of your own.

  ```go
  app.Schedule.Register(schedule.Job{ID: "summary", At: []string{"18:00"}, On: schedule.Weekly(time.Sunday), Run: run}) // or Every: time.Hour
  ```

  Times are the user's own. Missed work runs once later, missed reminders don't. Make it safe to run twice, and stop when `ctx` ends (10 minutes, or `Limit`).
- **Longer than two seconds:** save it as waiting, answer at once, and let a job with `Every: time.Minute` do it. `app.Schedule.Soon(id)` starts that job now.
- **Much memory or another program:** `core/process`.
- **Notifications:** a job with a `Reminder` returns messages and gets a switch in Settings. For events: `app.Schedule.Notify(ctx, id, message)`.
- **Live:** save first, then `Changes.Send(id)` on a `live.Topic`. `routes.Stream` and `useStream` when the server speaks first, `routes.Socket` and `useSocket` when both do. See transports.md.
- **AI** uses Remote's project socket at `/workspace/.remote-cli.sock`. Read [agents.md](guides/agents.md). Use `app.Agent.Choices` to populate **Settings → AI assistant**. Only a job calls `app.Agent.Ask`. Keep Remote conversation IDs on the server. No activation or secrets are needed for this API.

## How to

- **Show data:** `useData<Note[]>("/api/notes")` inside `<Loaded>`; after a change, `refresh("/api/notes")`.
- **Change a table:** add `storage/migrations/002_what.sql`. Never edit one that ran.
- **Messages:** `toast("Saved")`; `await ask({ title, action, danger: true })` before deleting.
- **Errors people read:** `problem.Invalid("…")` and so on, saying what to do. Others are logged.
- **Device features:** through `core/platform`. See pwa.md.
- Match this app’s design when adding screens. The [design guide](guides/design.md) describes the starter defaults. The owner can choose any palette or replace the entire design. By default, `Screen` places Settings at the top right on phones and in the sidebar on larger screens.
- Import from `"react"`. Use the variables in `core/styles/tokens.css` and `brand.css`. Set the base color and launcher icon in `app.json`. For a custom design, edit the shared styles, components and `tools/colors.mjs` as needed. Run `./app brand` to regenerate the palette and icons.
- **No sign-in is built in.** Remote guards the address, and everyone who gets in sees the same data. Add one before making it public or keeping people's data apart.

The guides named here are in `guides/`.
