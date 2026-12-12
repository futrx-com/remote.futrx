# Usage and cost

Every completed agent run is written to an append-only ledger under `DATA_DIR/usage`. The **Settings → Usage** page reads that ledger and answers the questions an operator of a shared box actually has: which project is using tokens, who ran it, and on which provider and model. The page shows token usage only. The ledger also prices each run, as described below, and the usage API still returns that cost, but no dollar amount is shown in the UI.

Two things this document is careful about, because getting them wrong makes the numbers worse than useless:

1. **Exact cost and estimated cost are never mixed silently.** Only Claude Code reports a price. Everything else is estimated from an editable table, and estimates are flagged.
2. **An unknown cost is not zero.** A run the platform cannot price is recorded with no cost at all and counted separately as an *unpriced run*.

## What each provider actually reports

The ledger can only record what a provider CLI prints. The adapters differ substantially.

| Provider | Tokens | Cost | Duration / turns | Model |
| --- | --- | --- | --- | --- |
| **Claude Code** | Exact — `input_tokens`, `output_tokens`, `cache_read_input_tokens`, `cache_creation_input_tokens` on the `result` message | **Exact** — `total_cost_usd` on the same message | Exact — `duration_ms`, `num_turns` | From the stream (`system`/`result` `model` field) |
| **Codex** | Exact — `input_tokens`, `cached_input_tokens`, `output_tokens`, `reasoning_output_tokens` on `turn.completed` | **Estimated** from the price table | Not reported | From the chat's selected model |
| **Claude Code with another provider's models** (`withclaude-*`, such as MiniMax (Claude)) | Exact — the same `result` message as Claude Code | Whatever Claude Code reports in `total_cost_usd`, recorded as exact | Exact — `duration_ms`, `num_turns` | From the stream, the provider's model ID, such as `MiniMax-M4` |
| **Codex with another provider's models** (`withcodex-*`, such as MiniMax (Codex)) | Exact — normalized from the Codex app-server token-usage stream | **Unknown by default** for models the seeded table does not list, such as MiniMax's; estimated only after an administrator adds a matching price row | Not reported | From the chat's selected model, one of the provider's |
| **Kimi Code** | **Not reported.** `kimi -p --output-format stream-json` emits assistant, tool, and a trailing resume-hint line, with no usage object | **Unknown** — recorded as an unpriced run | Not reported | From the chat's selected model |
| **Antigravity** | **Not reported.** `agy` print mode streams plain text | **Unknown** — recorded as an unpriced run | Not reported | From the chat's selected model |

Kimi and Antigravity runs therefore appear in the ledger with a provider, a model, and zero tokens. They still count toward **Runs**, and their share shows up in the "unpriced runs" note. Codex with another provider's models, such as MiniMax (Codex), reports tokens, but its runs remain unpriced until a matching price row exists. The Kimi parser forwards a `usage` object opportunistically if a future CLI release starts emitting one, so no change beyond a CLI upgrade would be needed to start counting those tokens.

Normalization happens in the provider adapters ([`internal/features/harness/service/usage.go`](../../backend/internal/features/harness/service/usage.go)), so the `usage` blob persisted on each `complete` chat event already carries tokens, cost, duration, turns, and model in one shared vocabulary. The input, cache-read, and cache-write buckets are disjoint: the Codex app-server harness used by Codex and the `withcodex-*` harnesses reports cache tokens as subsets of `input_tokens`, so its parser subtracts those subsets before emitting the normalized event. Each normalized payload carries a schema version, allowing rebuilds to migrate older Codex events without adding provider conditions to the live ledger. That keeps aggregation and pricing provider-neutral and makes an offline rebuild possible.

## Data model

One record per completed run, appended as one JSON line:

```
DATA_DIR/usage/                        mode 0700
DATA_DIR/usage/usage-2026-08.jsonl     mode 0600, append-only
DATA_DIR/usage/prices.json             mode 0600, administrator-editable
```

Files rotate **monthly by the UTC month of the run**, so a query for a date range only opens the files that can contain it.

| Field | Meaning |
| --- | --- |
| `at` | Run completion time, Unix milliseconds |
| `projectId`, `projectSlug` | Empty for a loose (project-less) chat |
| `chatId`, `runId` | `runId` is the turn ID for live runs and rebuilds; legacy events without it fall back to a matching ledger record or `<chatId>-<seq>` |
| `userEmail` | The account that started the turn, or the owner captured by an application when accepting work |
| `applicationId`, `applicationRequestId` | Application origin and its logical request ID for an application-started turn; recorded live and preserved on rebuild |
| `provider`, `model` | `claude`, `codex`, `kimi`, `antigravity`, or a provider ID such as `withclaude-minimax` or `withcodex-minimax`, and the model id when known |
| `inputTokens`, `outputTokens`, `cacheReadTokens`, `cacheWriteTokens` | Disjoint token buckets; `inputTokens` is uncached input. All are zero when the provider reports nothing |
| `costUsd` | **Absent** when the cost is unknown |
| `estimated` | `true` when `costUsd` came from the price table rather than the provider |
| `durationMs`, `turns` | Claude Code only |
| `scheduled` | Legacy scheduled-task marker; new application turns use application identity rather than this flag |

Only **completed** runs are recorded. A failed turn's token counts are not persisted in the chat event log, so counting them live would make the ledger impossible to reproduce from disk — see [Known gaps](#known-gaps).

## Cost: exact, estimated, or unknown

```mermaid
flowchart TD
    Run["Completed run"] --> HasCost{"Provider reported<br/>total_cost_usd?"}
    HasCost -->|yes| Exact["costUsd = reported<br/>estimated: false"]
    HasCost -->|no| HasTokens{"Any tokens<br/>reported?"}
    HasTokens -->|no| Unknown["costUsd absent<br/>counted as an unpriced run"]
    HasTokens -->|yes| Match{"Model matches a<br/>price-table row?"}
    Match -->|no| Unknown
    Match -->|yes| Estimate["costUsd = rate maths<br/>estimated: true"]
```

The estimate is straightforward per-million-token arithmetic:

```
cost = (uncachedInput × inputPerMTok
      + output × outputPerMTok
      + cacheRead × cacheReadPerMTok
      + cacheWrite × cacheWritePerMTok) / 1_000_000
```

The UI does not show cost. It stays in the ledger and in the usage API's `costUsd`, `estimatedCostUsd`, and `unpricedRuns` fields.

## Editing the price table

`DATA_DIR/usage/prices.json` is seeded on first use with published list prices for the Claude, GPT-5, Kimi, and Gemini families. It does not currently include MiniMax. **Treat the seed as a starting point, not a billing source of truth** — vendor prices move, and your plan may differ.

```json
{
  "version": 1,
  "currency": "USD",
  "models": [
    {
      "match": "gpt-5-codex",
      "label": "GPT-5 Codex",
      "inputPerMTok": 1.25,
      "outputPerMTok": 10,
      "cacheReadPerMTok": 0.125
    }
  ]
}
```

- `match` is a **case-insensitive substring** of the model id. The **longest** matching row wins, so `claude-sonnet-4` beats a bare `sonnet`.
- Rates are US dollars per one million tokens. Omitted cache rates count as zero.
- A model with no matching row is left unpriced rather than being charged zero.

Two ways to change it:

- **API (admin only):** `GET /api/admin/usage/prices` and `PUT /api/admin/usage/prices` with the whole document. The service normalizes on write — match keys are lower-cased, duplicates dropped, rows sorted longest-first — and rejects a table that is empty or has a negative rate, so a bad edit cannot silently disable estimation.
- **On disk:** edit `prices.json` and restart the backend. The table is cached in memory after the first read.

Editing prices **does not retroactively change existing records.** Run a rebuild afterwards if you want history repriced.

## Reading the ledger

| Method | Route | Who |
| --- | --- | --- |
| GET | `/api/usage/summary?from=&to=&groupBy=project\|user\|provider\|model\|day\|chat&projectId=&chatId=` | Any signed-in user, filtered by membership |
| GET | `/api/usage/records?projectId=&chatId=&from=&to=&limit=&cursor=` | Any signed-in user, filtered by membership |
| GET | `/api/projects/{id}/usage?from=&to=` | Project members and admins |
| GET, PUT | `/api/admin/usage/prices` | Admin only |
| POST | `/api/admin/usage/rebuild` | Admin only |

`from` and `to` are Unix milliseconds and both are optional; an open window defaults to the last 30 days. `/api/usage/records` returns newest first; `nextCursor` is opaque and should be echoed back verbatim.

**Visibility rules:**

- An **administrator** sees every record.
- A **member** sees records for the projects they belong to, plus loose-chat runs attributed to their own account. Loose chats have no membership list, so nobody else's project-less spend is exposed.
- Asking for a `projectId` you cannot read returns `403`, rather than an empty result that would look like "no usage".

## The Usage page

**Settings → Usage** shows, for the selected window:

- A range picker: 7 days, 30 days, this month, or a custom pair of dates. All ranges are bounded in **UTC**, matching how the ledger buckets days.
- KPI tiles: total tokens, runs, active projects.
- A per-day bar chart of tokens (inline SVG, no chart library).
- A table grouped by project, user, provider, model, or day. While grouped by project, selecting a row drills down to that project's individual runs.
- For administrators, a **Rebuild usage ledger** button.
- Above the ledger, **Plan limits** once a subscription account has reported a window. See [Plan limits](#plan-limits).

The project page header additionally shows a one-line month-to-date token and run count for that project.

## Plan limits

The ledger counts what this platform spent. A subscription plan is spent from everywhere its account is used, including an operator's laptop, so only the vendor knows how much is left. **Plan limits** shows each subscription account's five-hour and weekly limits the way the provider's own CLI shows them: Claude Code's `/usage` and Codex's `/status`.

| Provider | Account type | How Remote reads it | How it is shown |
| --- | --- | --- | --- |
| **Claude** | Saved Claude subscription logins | Claude Code's `get_usage` control request, the data behind `/usage` | **Current session** and **Current week (all models)**, as a percentage used |
| **Codex** | Saved ChatGPT logins | The app server's `account/rateLimits/read`, the data behind `/status` | **5h limit** and **Weekly limit**, as a percentage left; a plan with only a weekly limit shows only that |
| **MiniMax (Claude)**, **MiniMax (Codex)** | Saved Token Plan keys (`sk-cp-…`); pay-as-you-go keys have no plan limits | `GET /v1/token_plan/remains` with each saved key | **5h limit** and **Weekly limit**, as a percentage left when the coding bucket reports them |
| Other providers' models with your API key | Saved API keys | Not read | — |
| **Kimi**, **Antigravity** | No saved accounts | Not read | — |

While the Usage tab is open, the server asks each provider for every saved account's current limits, at most once a minute, and shows when each window resets. Claude and Codex use a headless CLI request that sends no prompt, so it spends none of the plan; if the CLI refreshes an expired sign-in, the refreshed login is saved back to the account by the same rules as a run. MiniMax (Claude) and MiniMax (Codex) use MiniMax's Token Plan API with the saved key. Runs keep the numbers current in between: Claude and Codex report their windows while they work.

A plan belongs to one account, not to the provider. Each saved account is listed under its label with its email, plan type, and whether it is the active account. While a provider has no active saved account, chats without a pinned account run on its current login, whose limits appear under the provider name, or as **Current login** beside saved accounts. A removed account's reading is never shown, so one account's number is never presented under another's name.

When an account cannot be read, for example because its sign-in has expired, it says so under the account and keeps its last reading, marked with its age. The section reads `GET /api/agent-quota`, available to any signed-in user. Readings persist across restarts in `DATA_DIR/agent-quota.json`.

## Rebuilding

A rebuild re-derives the ledger from the chat repository backed by
`DATA_DIR/conversations.sqlite`. It does not read the inactive legacy JSONL
backup after migration. Use it to backfill an install with existing chat
history or to reprice history after editing `prices.json`.

```bash
# Online, as an administrator
curl -s -b cookies.txt -X POST https://remote.example.com/api/admin/usage/rebuild

# Offline, with the service stopped — same `go run ./cmd/...` convention the
# installer uses for upgrade-workspaces and build-base-image
sudo systemctl stop remote.futrx
cd /opt/remote.futrx/backend && sudo DATA_DIR=/opt/remote.futrx/data go run ./cmd/usage-rebuild
sudo systemctl start remote.futrx

# See what a rebuild would produce, without changing the ledger; also offline
sudo systemctl stop remote.futrx
cd /opt/remote.futrx/backend && go run ./cmd/usage-rebuild -data-dir /opt/remote.futrx/data -dry-run
sudo systemctl start remote.futrx
```

The CLI is built from [`backend/cmd/usage-rebuild`](../../backend/cmd/usage-rebuild/main.go) and reads `DATA_DIR` from the environment when `-data-dir` is omitted.
It requires the conversation database lease even with `-dry-run`, and refuses
an incomplete migration. Use the authenticated API for an online rebuild.

**A rebuild is idempotent.** Runs are keyed by `(chatId, event timestamp)` — the same pair a live record carries — so running it twice produces identical files. New completion events preserve `userEmail`, the turn ID, and application/request identity. Rebuilds use those durable values, with matching live ledger records as a fallback for older events. Legacy scheduled attribution is retained when there is no application origin; if an older ledger incorrectly marked an application turn as scheduled, rebuilding repairs that flag from the persisted application identity.

**What a rebuild cannot recover:** older chat events may have no author data. If neither an event nor a matching live record has attribution, the run retains an empty `userEmail`, appears under *Unattributed* when grouping by user, and a member cannot see it if it was a loose chat. Events written before completion events carried their provider can also be ambiguous if the chat later switched agents; a matching live ledger record preserves the original provider/model when one exists.

## Known gaps

- **Failed runs are not billed.** Their tokens are consumed but never written to the chat event log, so the ledger cannot see or reproduce them. Spend on failed turns is invisible here.
- **Kimi and Antigravity contribute no tokens or cost.** Their CLIs disclose nothing; only run counts are meaningful for them.
- **Cache-write pricing is approximate for non-Claude providers,** which generally do not separate cache creation from ordinary input tokens.
- **The ledger has no retention policy.** Monthly files grow without rotation limits, like the chat event logs described in [Known limitations](../known-limitations.md).
- **Legacy records may lack user attribution** when neither the event nor a matching live record identifies the user, as described above.
