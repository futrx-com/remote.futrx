# FutrX app template

What an agent copies when someone asks for a whole app. The [futrx-app skill](../../backend/internal/modules/harness/service/provisioning/assets/skills/futrx-app/SKILL.md) downloads it from the Remote server it runs on.

- `template/` is the app: Go backend, Preact frontend, SQLite, tests and guardrails. Its `AGENTS.md` and `guides/` go into every app, so an app always has the guides that fit its code.
- `new-app.mjs` copies it, fills in words like `__NAME__`, then builds and starts the app.
- `new-app.mjs --package --folder <app>/futrx-app` makes the source for a [Remote app](../../docs/dev/installable-applications/04-backends.md#futrx-apps) instead. Remote gives it an address and runs it.
- The frontend build packs both into `agent-references/futrx-app.tar.gz`. The rest of this folder stays here.

Existing apps do not change with the template. Keep in it only what every app needs. Guardrails stop what is broken, unsafe or hard to maintain, never design choices.

## Test a change

Run these in a Remote project container, because they start real services.

1. `./test-ship.sh` makes a temporary app from the packed files, then tries a rejected build, a failed start, recovery and a packaged app.
2. For the screens, make another one with `node new-app.mjs "Try Out" --host <Remote hostname> --modules tasks,lists --folder /workspace/try-out --no-start` and run `./app browser` in it. After a change to navigation, follow the [navigation checks](template/guides/design.md#navigation-checks). Remove the folder afterwards.
