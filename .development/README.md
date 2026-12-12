# Development

The rules that keep the codebase consistent, and the checks that enforce them. They are written for both people and coding agents: read the guide for the part you are changing before you edit it, and run its check before you hand off.

## Guardrails

| Area     | Guide                                                 | Check                                                           |
| -------- | ----------------------------------------------------- | --------------------------------------------------------------- |
| Frontend | [guardrails/frontend/](guardrails/frontend/README.md) | `npm run check:architecture` in `frontend/` (runs in CI)        |
| Backend  | [backend/GUARDRAILS.md](../backend/GUARDRAILS.md)     | `go run ./cmd/check-architecture` in `backend/` (not run in CI) |

### Frontend

Read the [frontend guardrails](guardrails/frontend/README.md) before changing code in `frontend/`. They cover entry points and pages, module layers, and core. After editing, run the check from `frontend/`:

```sh
npm run check:architecture
```

On every pull request, CI runs the frontend check and comments on the line of each problem, quoting the guideline it breaks. Pull requests carry `architecture violation` and `rejected` while checks fail, and `ready to merge` once they all pass. The frontend guide has the details.
