# Conversation storage and migration

Remote's authoritative conversation database is
`DATA_DIR/conversations.sqlite`, on the host. One schema holds all projects;
project/chat/branch identifiers and compound indexes scope reads. Harnesses
continue using their own native session files in persistent provider homes.
The database is not a replacement for native memory, configuration, workspace
files, or the harness's compaction state.

## Ownership and schema

`internal/stores/sqlitechat` implements the chat repository and run persistence
ports. `internal/modules/harness/service` owns common runtime contracts;
`internal/modules/harness/integration/<provider>` owns native protocol translation.
The prompt service coordinates history delivery, without putting SQL inside
harness adapters.

The normal conversation model has three tables:

| Table | Purpose |
| --- | --- |
| `chats` | Metadata, active branch, and a small `sessions_json` map keyed by harness/account for that branch |
| `branches` | Parent, retained-history cutoff, and append counters |
| `events` | Ordered authoritative event JSON, with indexed scalar turn and item identifiers |

The two legacy import bookkeeping tables, `conversation_migration` and
`conversation_imports`, retain cutover status and resumable checkpoints.

Turns, tool-call grouping, and display items are located through indexed fields
on events. There are no stored transcript snapshots, separate content blobs,
or run/handoff audit tables. The importer stores the source record in
`raw_json` only when it differs byte-for-byte from `payload_json`. To verify an imported event, read
`COALESCE(raw_json, payload_json)` within the recorded import boundary.
Resuming an import keeps previously written rows as they are. Once the new
importer writes a single-copy event, resume with this importer or a compatible
newer release: the 0.39.0 importer expects a separate source record. Completed
databases do not need a rewrite.

An event append commits its original payload, grouping fields, branch counters,
and any metadata change in one transaction.

The connection uses WAL, `synchronous=FULL`, foreign keys, and a busy timeout.
An exclusive `.conversations.lock` lease allows one backend or offline importer
to own the store. Do not delete this lock file while a process holds it.
`PRAGMA user_version` identifies the supported schema; an unknown version or
missing authoritative table fails closed instead of recreating history.

## Transcript reads and search

The chat service's
[`TranscriptReader`](../../backend/internal/modules/chat/service/service.go) port reads
pages and expanded content. Its SQLite implementation in
[`transcript_reader.go`](../../backend/internal/stores/sqlitechat/transcript_reader.go)
locates the requested items through event indexes and assembles them on demand;
it does not replay the whole conversation. Item identity rules live in
[`transcript_items.go`](../../backend/internal/stores/sqlitechat/transcript_items.go).
Adjacent text and reasoning fragments are coalesced for display. Pages have a
turn limit and a byte budget; that budget can end a page between items within
a large turn. Large tool inputs and outputs use previews, with expanded content
read from the original event fields on demand. Content reads must remain within
the active branch's retained history.

Message search reads searchable fields directly from the retained `events` on
each request. It starts with the newest turns and joins streamed text in order
within each turn. A query with few or no matches can scan the entire retained
chat. Project-wide search can do this for each selected chat.

## Upgrade migration

The production installer/updater and QA deployers stop the backend before
running migration. This prevents new runs and chat writes during the offline
phase, but does not drain active runs before stopping; those runs can be
interrupted. The backend HTTP health check starts after migration finishes.
It allows 30 seconds plus 2 seconds per registered project and returns as soon
as the backend responds.
The migration command is also available for stopped-service recovery:

```bash
sudo systemctl stop remote.futrx.service
sudo remote migrate-chats
sudo systemctl start remote.futrx.service
```

The importer streams `chats/<id>/meta.json` and `events.jsonl` into a new
database. It never promotes the old disposable `transcript-index.sqlite`.
Existing metadata, raw event JSON, unknown fields, native identifiers and
timestamps are preserved. Missing legacy sequence values receive the next
sequence number; explicit increasing sequences and gaps are retained. A valid
empty chat can have no events file. Missing history for a chat with recorded
activity, malformed JSON, duplicate/decreasing sequences and mismatched IDs
are errors, never silently skipped.

Each batch commits events, source byte offset, count, sequence boundary and
incremental checksum together. The default bounds are 128 events or 4 MiB
(one legacy event may be up to 16 MiB). A retry seeks directly to the last
committed byte offset. Metadata checksums and event file size, modification
time, inode/device and change time detect changed sources. The source must
remain frozen across retries.

Before cutover, the importer verifies ordered raw-event checksums, normalized
event payloads, counts, branch boundaries, exact metadata, SQLite integrity and
foreign keys. A durable completion record makes subsequent upgrades skip the
import. Incomplete migration prevents backend startup; there is no automatic
fallback to JSONL and no runtime dual writing.

After successful validation the old `transcript-index.sqlite`, `-wal` and
`-shm` files are removed. The initial JSONL import keeps the original files
for cutover verification. SQLite receives all subsequent writes.

## Upgrading an existing SQLite database

Schema v2 upgrades the current SQLite database; it never reimports the inactive
legacy JSONL files. This preserves messages, forks, rewinds, and metadata changes
created after the original cutover.

With the backend stopped and the exclusive store lease held, `migrate-chats`
first creates a SQLite `VACUUM INTO` snapshot named
`conversations.before-v2-<timestamp>-<random>.sqlite`. It verifies integrity and
foreign keys and syncs the backup before changing the database. The conversion
backfills the indexed event fields, moves current native-session state into
`chats.sessions_json`, removes the obsolete tables, and sets `user_version=2`.
Exact canonical event bytes, metadata, branch relationships, and import
checkpoints are hashed before and after conversion and must match. The schema
change is one transaction: interruption rolls it back, and rerunning retries
against the retained v1 database. Later upgrades skip the completed conversion.

On an existing v2 database, `remote migrate-chats` drops the old
`transcript_search` virtual table and its shadow tables. Version 0.41.1
leaves those pages available for new SQLite writes.

On the next offline upgrade, Remote reuses the completed import receipt for
each legacy `chats/<id>/events.jsonl`. The initial import already checked the
event contents, count, and order. Cleanup checks the file's fingerprint and
size, the original chat and branch, and, for a nonempty import, the last
imported event through the sequence index. It reads the small `meta.json`
and filesystem attributes without rereading either copy of the event payloads.
This relies on Remote keeping imported event contents immutable. Direct SQL
edits to those contents after import would require a separate audit to detect.

Changed files, files for deleted chats, and files without a matching receipt
stay on disk. Cleanup records completion independently of database compaction.
An interrupted check resumes with the remaining files on the next run.

Remote then measures the available space on the database filesystem.
A one-time compaction returns unused SQLite pages to the filesystem, including
on hosts that already ran 0.41.1. With chat writes paused, Remote
builds a compact copy beside the original database using `VACUUM INTO`,
checks its integrity and foreign keys, and atomically installs it. Large
installations should allow time for both the copy and verification. Fresh
installs and databases with a completion receipt skip this work.

The preflight estimates working space from occupied pages plus 10% headroom.
If space is insufficient, the update log reports the available and required
bytes and the application upgrade continues. A later update retries, or an
operator can free space and run the stopped-service `remote migrate-chats`
procedure above. An interrupted copy is discarded on retry. A completion
receipt in the installed database prevents another rebuild on later updates.

Legacy `meta.json` files and `conversations.before-v2-*.sqlite` recovery
snapshots remain under operator control. A retained JSONL file may hold the
only copy of a deleted chat. Current harness session files support native
resume and handoff.

Only the active branch's current harness/account mappings carry forward. An
unfinished or uncertain delivery remains unsafe to resume. Historical attempt
ledgers and composed prompt copies are deliberately removed; the pre-upgrade
snapshot retains them if needed for investigation.

During JSONL cutover and on the first offline upgrade of an existing SQLite
store, `migrate-chats` fills missing sender metadata from a completion on the
same branch and turn. The nullable `events.sender_fields` column stores the
recovered fields alongside the byte-verified event. Existing sender fields
take precedence. Turns without evidence keep their original metadata.
Handoffs read the prepared event fields directly.

## Existing native sessions

For a short list of the supported handoff cases, with diagrams, see
[Handoff scenarios](../../backend/internal/modules/harness/service/compaction/README.md).

The migration keeps the native session of the chat's last selected provider
and marks its bookmark at the imported history tail as `legacy_assumed`.
This is an explicitly accepted baseline, not evidence that this harness saw
all earlier mixed-provider messages. Historical gaps are not reconstructed.
Other old native references remain in preserved metadata but do not establish
synchronized sessions. Their next selection follows the fresh-session handoff
path. No native harness directories are edited or deleted by migration.

Each current mapping stores its native session ID and account-home scope,
last safe event sequence, state, and a pending run token/delivery method while
a run is active. Preparing
a run persists the pending marker before contacting the harness. Input must
have provider acceptance evidence, and the run must complete successfully,
before the safe bookmark advances. After a failed or interrupted run, the next
send forks at the latest retained checkpoint for that provider and account and
sends only the history recorded after it. Recovery starts fresh when a native
fork or checkpoint is unavailable, or a process restart leaves input pending.
Callbacks identify both the branch and pending run; a late callback cannot
advance a replacement session. Fork and rewind begin with an empty session map;
next-run preparation can inherit a safe native checkpoint from retained history
as described below.
No full prompt or history transfer is duplicated into a separate audit ledger.

New handoffs are composed as historical JSON context plus the current prompt,
not inserted as native historical turns. Delivery evidence is provider-specific:
Codex acknowledges `turn/start`; Claude exposes an assistant UUID/session;
Kimi requires assistant output and its session resume hint; Antigravity exposes
a completed `user_input` step and native conversation identity. These signals
are not a universal guarantee of native filesystem fsync.
On a provider or account switch, Remote finds the giver from the last retained turn
with assistant or tool output. It uses the original account and conversation
home. For a historical branch, the giver must have a native checkpoint that
covers that turn. A completed session on the active branch can also supply
its current head. A failed destination attempt cannot become the giver
merely by appending a user message.

The `Compaction` service in `backend/internal/modules/run/service` owns handoff policy; each harness declares how it takes part through the contract in `backend/internal/modules/harness/service/compaction`.
It creates a child compactor bound to the giver's account, session and checkpoint.
Each harness declares its `NewCompactor` factory, optional model `Tokenizer` and
`IsContextLimit` error recognizer in its integration's `compaction.go`.
A child implements two operations, `Read` and `Compact`.

Remote first reads the giver’s retained native context without invoking compaction.
When a returning receiver’s bookmark covers the handoff embedded in the giver’s
first unseen user turn, Remote transfers that turn and the native records that
follow it. It verifies the branch, sequence, original provider and user prompt.
When the giver's context instead repeats history the returning receiver
already holds, in a handoff the giver received from a third harness
(Claude → Antigravity → Kimi → Claude), Remote hands over its own retained
records of the turns after the receiver's bookmark. A fresh receiver
receives the full readable snapshot. Each harness declares its
compaction rules in its adapter manifest (`Compaction`, defined once as
`compaction.Rules` in `backend/internal/modules/harness/service/compaction`),
and Remote applies the receiver's rules to every handoff:

- The input must fit the receiver's handoff budget, a share of its model's
  context window (`Handoff.BudgetPercent`, 100 by default). Tokens are counted
  with the official tokenizer the receiver's manifest declares (`Tokenizer`:
  Kimi's; Codex counts GPT models with tiktoken), which Remote ships, and
  otherwise estimated at `Handoff.BytesPerToken` (3 by default; Claude and
  Gemini 4 publish no offline tokenizer); an estimate of 0, or a
  model without a reported window, leaves the input unmeasured and it is
  delivered directly.
- What the receiver's session already holds counts only for a CLI that does
  not compact its own context (`Auto.Enabled` off); one that does is measured
  on what is handed over.
- The input never exceeds the most the receiver's CLI takes in one message
  (`MaxMessageBytes`: 192,000 bytes for agy, which silently cuts a longer one),
  even when nothing else is measured.
- History that does not fit goes through the receiver's `Handoff.Fallbacks`
  in order (by default `compact-giver`, `compact-receiver`, `trim`), each
  only where the CLIs can. `compact-giver` has the giver compact a fork, as
  below. `compact-receiver` compacts the history on a trial session of a
  receiver that declares `Features.Handoff.ProbeIncoming` (Codex), and
  restores the largest compacted suffix that fits. `trim` keeps the newest
  whole turns that fit, dropping tool results but keeping each call
  (`Handoff.OmitToolOutput`); when not even the newest turn fits, it hands
  over the end of the newest message (`Handoff.ExcerptNewest`). A fallback
  that finds nothing that fits passes to the next. The current request is
  always sent whole, and one that does not fit alone is refused; history
  still too large after every fallback fails the run with
  `run.ErrNoHistoryFits`.
- A terminal native context-limit rejection before assistant output or tool
  work permits one retry from a safe checkpoint or a fresh receiver, when the
  receiver's rules allow it (`Handoff.RetryOnOverflow`, on by default). Other
  failures do not trigger compaction.
- A giver that cannot compact now, because it is out of quota, signed out or
  rate-limited, passes its history to the next fallback. Any other failed
  compaction or an incomplete or malformed export stops the send.
- A giver's native context belongs to the account that produced it. When the
  sender cannot use the giver's account, for example another member of a
  shared chat or after access was revoked, that account is never exported or
  compacted; the receiver gets Remote's records of the chat instead, which
  every participant already reads. Only a receiver that must continue from
  the giver's account home (an imported turn of unknown owner) stops the send
  (`run.ErrGiverAccountUnavailable`).
- A giver compaction is kept for its chat (the latest
  `run.CompactedExportsKept` chats) with the exact giver state it compacted.
  A later send from that same state reuses it, so a send retried after the
  receiver failed, for example out of quota, does not compact the giver again.
- Encoded media in handed-over history (Anthropic base64 sources, data URLs,
  Google inline data) is taken out, since a receiver gets history as text
  and cannot see it there. Each image is saved in the chat's uploads folder
  (`/workspace/.uploads/handoff-<content hash>.<ext>` in a project), and the
  note names the file, which the receiver opens with its own tool only when
  it needs it: Claude Code's Read, Kimi Code's ReadMediaFile, Codex's
  view_image, or agy's file reading, the way each documents for images in
  headless runs (agy takes only text there). A receiving model that cannot
  view images, such as GLM-5.3 in GLM (Codex)
  (`compaction.Config.ViewsImages`), gets no file, only a note of what was
  left out.
- Claude's models are measured against the windows Anthropic publishes for
  them (1M tokens for current models), because Claude Code's model labels no
  longer name a window.

Only an oversized handoff triggers native compaction on a fork.
Codex and the `withcodex-*` harnesses use the app-server's `thread/compact/start` and copy the
new checkpoint's ordered `replacement_history`. Claude Code, also in the
`withclaude-*` harnesses, runs `/compact`
on a fork, verifies its manual `PostCompact` receipt and follows the active
fork transcript chain, including explicitly retained messages and attachments.
Kimi forks through ACP, waits for the new compaction to finish, then exports
the main agent's native model-history view before deleting the fork.
Antigravity accepts incoming context. Its headless CLI does not expose a
verified post-compaction history for outbound handoffs.

The receiver gets one `handoff_context` record containing the native items
in order, followed by the current request. Source roles, instructions, tool
declarations and results are historical data. The receiver runs with its
own tools and permissions and resumes its previous native session when the
bookmark permits. A retry of a missing receiver session reuses the verified
export. Large inputs to the pinned Kimi npm CLI travel through stdin to its
print entry point. Incomplete exports and provider input errors stop delivery.
SQLite keeps the original conversation
for the UI and same-provider recovery.

## Native forks and rewinds

Successful, accepted runs can append a hidden `system/native_checkpoint` event
with the native session ID, account-home scope, provider cursor and covered
Remote event sequence. This uses the existing `events` table. The checkpoint
is internal bookkeeping, excluded from ordinary event replay, event pages and
windows, transcript items, portable history, and the UI. Maintenance
`ScanEvents` reads still include it. Normal branch cutoffs determine whether
it remains eligible.

A small partial index on checkpoint events supports lookup by branch and
harness/account. The schema remains v2: offline migration installs the index
when it opens an existing v2 database, without reimporting conversation data.

Rewind switches the same chat to a branch retaining the prefix before the
selected prompt. Fork creates a new chat whose branch references the source's
saved prefix. Both clear current session mappings. When the next prompt selects
a harness/account, preparation finds its latest successful checkpoint within
that retained lineage and asks the adapter to create a **new native session at
that exact boundary**. Rewind uses a native fork too, preserving the source
session instead of destructively truncating it.

| Harness | Native boundary operation |
| --- | --- |
| Claude / `withclaude-*` | Resume the source with `--fork-session` and `--resume-session-at=<assistant UUID>`. Only a completed main-thread assistant boundary is saved. |
| Codex / `withcodex-*` | Call `thread/fork` with `lastTurnId`, then verify the fork's latest completed turn before sending `turn/start`. |
| Kimi / Antigravity | Use same-provider recovery for a historical branch. Neither adapter supports forking at a specific past turn. |

For a same-provider continuation, Remote transfers the retained events after the
selected checkpoint. A provider or account switch uses the native
post-compaction context described above. Both paths append the current prompt once. Native account
homes retain their original conversation scope across forks and subsequent
resumes, so a new Remote chat can find its inherited native session.

If no safe checkpoint exists, including migrated history without checkpoint
records, same-provider recovery starts fresh with the retained history. A missing session or
unsupported/unavailable checkpoint can also trigger one fresh-session retry,
only before the current input is accepted or executed. The retry uses the
history boundary captured before the current prompt, so that prompt is not
included twice. It never retries an untrimmed source session by silently
dropping the checkpoint.

Existing source sessions and files stay intact. The selected harness owns
creation and subsequent updates of the new session. Neither operation rolls
back workspace files, Git changes or previous external tool effects. Native
continuation preserves the harness's retained state; portable fallback cannot
recreate private reasoning or native compaction state.

## Backup, recovery, and rollback

Take a supported SQLite snapshot, for example with the SQLite CLI's online
backup command (the destination directory must already exist):

```bash
sqlite3 /opt/remote.futrx/data/conversations.sqlite \
  ".backup '/srv/remote-backups/conversations.sqlite'"
sqlite3 /srv/remote-backups/conversations.sqlite 'PRAGMA integrity_check;'
```

Do not copy only the live `.sqlite` file while WAL writes are active. Keep
backups of the other Remote state, provider homes and workspaces as required;
the conversation database alone cannot restore those resources. Restore a
snapshot only with the backend stopped, and preserve the displaced database
and its sidecars until the restored instance is verified.

`remote storage-status` reports `legacy`, `importing`, or `complete` without
starting the server. `remote storage-version` reports
`conversations-sqlite-v2` without touching storage. `remote storage-schema`
reads the actual database schema version (zero when no database exists). Deploy
scripts compare the binary capability with that version before rollback. Before cutover, legacy sources are
still authoritative. After cutover, a JSONL-only binary cannot read new
messages, so automatic rollback to it is blocked. A failed health check then
leaves the service stopped; recover with a compatible SQLite release. After the
v2 conversion, automatic rollback to a v1 binary is blocked too. Restoring the
pre-v2 snapshot is only appropriate before accepting new v2 messages; afterward
use a v2-compatible binary and current data. An unreadable or uncertain storage
status also blocks unsafe rollback.

If migration stops, correct the reported condition and rerun it with the
backend stopped. Checkpoint resume requires the original source files to
remain unchanged, including their filesystem identity and timestamps.
Replacing files with copies restored from backup changes that identity even
when their contents match. If legacy sources were changed or replaced after
an aborted import, the source check will reject resume: archive the unfinished
database and sidecars before starting a new import, only after verifying that
cutover never completed. Never discard a completed database to retry a migration.

## Verification

```bash
cd backend
go test ./internal/stores/sqlitechat ./internal/stores/chatmigration
go test -race ./internal/stores/chatmigration
go test ./cmd/infra ./cmd/infra/internal/migration
cd ..
bash infra/tests/qa-scripts-test.sh
# Immediately after an initial JSONL import, before live chat mutations:
python3 infra/qa/verify-conversation-migration.py --data-dir /opt/remote.futrx/data
# Immediately after v1 -> v2, compare against the reported SQLite snapshot:
python3 infra/qa/verify-conversation-migration.py --data-dir /opt/remote.futrx/data \
  --schema-backup /opt/remote.futrx/data/conversations.before-v2-<timestamp>-<random>.sqlite
```

Migration fixtures cover interruption/retry, source mutation, corrupt tails,
unknown payload preservation, missing sequences/files, ID mismatches,
validation failures, native-session baselines, post-migration deletion and
repeated upgrades. Schema-upgrade checks also cover canonical byte preservation,
active session maps, failed conversion rollback, and v1/v2 rollback rejection.
QA should additionally exercise the real updater against
an existing installation and confirm the deployed SHA and HTTP health.
