# Development

Everything for working on the code: setting it up, the rules it follows, and testing it on a QA server. It is written for both people and coding agents. Read the guide for the part you are changing before you edit it, and run its check before you hand off.

| Topic                                         | Guide                           |
| --------------------------------------------- | ------------------------------- |
| Build, run, and test locally                  | [setup/](setup/README.md)       |
| Rules and checks for the frontend and backend | [Guardrails](#guardrails) below |
| Deploy and verify a change on a QA server     | [qa/](qa/README.md)             |
| Update an agent CLI, Node, or Go              | [updates/](updates/README.md)   |

For how the system fits together, read the [development documentation](../docs/dev/).

## Guardrails

| Area     | Guide                                                 | Check                                                                                    |
| -------- | ----------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| Frontend | [guardrails/frontend/](guardrails/frontend/README.md) | `npm run check:architecture` in `frontend/` (runs in CI)                                 |
| Backend  | [guardrails/backend/](guardrails/backend/README.md)   | `go -C ../.development/guardrails/backend/architecture run .` in `backend/` (runs in CI) |

### Frontend

Read the [frontend guardrails](guardrails/frontend/README.md) before changing code in `frontend/`. They cover entry points and pages, module layers, and core. After editing, run the check from `frontend/`:

```sh
npm run check:architecture
```

After editing a screen, a UI component or the UI tree, also run `npm run check:ui`. It checks that each platform builds its screens from the components the hand-written tree in `guardrails/frontend/UI/tree/` lists. To change the design, edit the tree first, then fix the code until the check passes.

### Backend

Read the [backend guardrails](guardrails/backend/README.md) before changing code in `backend/`. They cover where code goes, core, modules and their import rules, and tests. After editing, run the check from `backend/`:

```sh
go -C ../.development/guardrails/backend/architecture run .
```

### In CI

On every pull request, CI runs both checks and comments on the line of each problem, quoting the guideline it breaks. Pull requests carry `architecture violation` and `rejected` while checks fail, and `ready for review` once they pass. Only an approved, mergeable commit can get `ready to merge`. The [frontend guide](guardrails/frontend/README.md#run-the-architecture-check) explains the review labels.
