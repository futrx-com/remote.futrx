# Usage

## Owns

The usage service keeps the token and cost ledger, the model price table
and the summaries and record pages used by Usage and project pages.

Each prompt has a run ID. A failed or interrupted attempt keeps its last
observation with a status and a partial flag. Retries, native compactions
and separately metered child threads carry a parent run ID. The live path
and the rebuild both use `TurnAccounting` to replace repeated observations.
A rebuild de-duplicates inherited run IDs across forks. Older completions
without an ID keep their original chat and sequence fallback.

In both the summary and records APIs, repeat `runId` to select the turns in
a task. Each matching row contributes once, including related work. Time,
project, chat and caller visibility still apply. The summary accepts
`groupBy=turn`, `kind`, `status`, `account`, `effort`, `tier` and the existing
dimensions. The run count includes separate components. Check
`missingTokenRuns`, `missingCreditRuns`, `partialRuns` and `unpricedRuns`
before comparing totals. Use `tokensReported` on a row to distinguish an
explicit zero from missing data. Legacy zero counts are unknown.

A cost the provider reports is kept as is. Otherwise the price table's
longest matching model entry estimates it, and the record is marked
`estimated`. A run whose cost cannot be determined keeps no cost rather than
zero.

Administrators see every record. Everyone else sees the records of the
projects visible to them, plus the project-less runs attributed to their own
account. Only administrators may read or change the price table and rebuild
the ledger.

The service makes all of these decisions. The handler only reads who is
calling (their email and whether they are an administrator, as the auth
middleware recorded them, through `core/transport`), reads the request, and turns
the service's result or error into a response.

## Storage

Everything is under `DATA_DIR/usage/` (mode 0700):

- `usage-YYYY-MM.jsonl`: one record per line, one file per UTC month,
  append-only (mode 0600). A rebuild rewrites every month through temporary
  files and removes months that no longer have records.
- `prices.json`: the price table (mode 0600), seeded with the shipped
  defaults on first use. A malformed file is reported, not replaced.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/usage/summary` | The caller's totals, groups, and daily series |
| `GET` | `/api/usage/records` | One page of the caller's raw records, newest first, optionally filtered by projectId, chatId and runId |
| `GET`, `PUT` | `/api/admin/usage/prices` | Read or replace the price table (administrators) |
| `POST` | `/api/admin/usage/rebuild` | Rebuild the ledger from the chat history (administrators) |
| `GET` | `/api/projects/{id}/usage` | A project's summary by model, mounted by the project routes |

## Depends on

- `service/chat`: the chat list and event logs a rebuild reads.
- `internal/modules/project/service`: project slugs and which projects a caller can see.
- `internal/modules/harness/service`: parsing the provider usage blob of a run.
- `internal/modules/run` records attempts and related work through `RecordRun`.
- `core/access` and `core/transport`: the signed-in caller, and the JSON
  request and response helpers.
- `core/storage`: rewriting month files and the price table through a
  temporary copy.
- `cmd/usage-rebuild` rebuilds the ledger offline, with the backend stopped.
  It builds the service on its own store, so it is allowed to wire the
  module.
