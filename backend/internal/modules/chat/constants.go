// Package chat holds the constants and errors of the chat module: chats,
// their stored transcripts, and searching them. Every layer of the module
// imports it.
package chat

import "time"

// The chat routes and the chat socket. ResourceRoute is followed by a chat
// ID, and then optionally by one of the chat's routes, such as events.
const (
	CollectionRoute     = "/api/chats"
	SearchRoute         = "/api/chats/search"
	SearchMetadataRoute = "/api/chats/search-metadata"
	ResourceRoute       = "/api/chats/"
	SocketRoute         = "/ws/chat/"
)

// Chat socket timings and limits.
const (
	// SocketMaxMessageBytes is the largest message read from the browser.
	SocketMaxMessageBytes = 1 << 20
	// SocketPingInterval is how often the server pings an idle socket.
	SocketPingInterval = 25 * time.Second
	// SocketWriteTimeout bounds each write and ping.
	SocketWriteTimeout = 15 * time.Second
)

// Agents a chat can run, as the harness names them. A chat's provider is
// stored by these names.
const (
	ProviderClaude      = "claude"
	ProviderCodex       = "codex"
	ProviderKimi        = "kimi"
	ProviderAntigravity = "antigravity"
)

// Permission keys for creating or forking a chat: outside any project, checked
// at platform scope, and in a project, checked at the project's scope. Stored
// policy names these keys, so renaming one needs a stored-record migration
// first.
const (
	PermissionHostCreate    = "chats.host.create"
	PermissionProjectCreate = "chats.project.create"
)

// The workspace search's facets: WorkspaceFacetCount of them, and the mask
// with one bit set for each, which a chat matches when every facet does.
const (
	WorkspaceFacetCount = 8
	AllWorkspaceFacets  = (1 << WorkspaceFacetCount) - 1
)

// The conversation store: its database file, schema, and the SQL its
// queries share. The schema and every statement are persisted contracts;
// change none of them without a migration.

// A branch owns only its appended suffix. Each ancestor contributes no farther
// than the child's fork point, even if that ancestor later receives new events.
const LineageSQL = `WITH RECURSIVE lineage(id,max_seq) AS (
 SELECT ?,?
 UNION ALL
 SELECT b.parent_branch_id,min(l.max_seq,b.fork_seq)
 FROM lineage l JOIN branches b ON b.id=l.id WHERE b.parent_branch_id IS NOT NULL
) `

// Native checkpoints are storage bookkeeping, not replayable conversation
// events. Keep them out of public reads while maintenance scans retain them.
const ReplayableEventSQL = `NOT (event_type='system' AND coalesce(json_extract(payload_json,'$.subtype'),'')='native_checkpoint')`

// HandoffEvidenceSQL matches the events that prove a run reached the agent:
// visible work, or the provider confirming it accepted the input.
const HandoffEvidenceSQL = `(e.event_type IN ('assistant_text','tool_use_start','tool_use_end') OR
 (e.event_type='provider_event' AND e.payload_json ->> '$.name'='input.accepted'))`

// TurnHasEvidenceSQL matches a retained turn holding handoff evidence.
const TurnHasEvidenceSQL = `EXISTS (
 SELECT 1 FROM events e WHERE e.branch_id=r.branch_id AND e.turn_ordinal=r.turn_ordinal
 AND e.seq<=l.max_seq AND ` + HandoffEvidenceSQL + `)`

// ImportSchemaSQL creates the tables that track the JSONL import.
const ImportSchemaSQL = `
CREATE TABLE IF NOT EXISTS conversation_migration (
 id INTEGER PRIMARY KEY CHECK (id = 1),
 status TEXT NOT NULL CHECK (status IN ('importing','complete')),
 source_manifest TEXT NOT NULL,
 started_at INTEGER NOT NULL,
 completed_at INTEGER,
 legacy_events_checked INTEGER NOT NULL DEFAULT 0,
 search_space_reclaimed INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS conversation_imports (
 chat_id TEXT PRIMARY KEY REFERENCES chats(id) ON DELETE CASCADE,
 branch_id TEXT NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
 fingerprint TEXT NOT NULL,
 byte_offset INTEGER NOT NULL DEFAULT 0,
 event_count INTEGER NOT NULL DEFAULT 0,
 last_seq INTEGER NOT NULL DEFAULT 0,
 hash_state BLOB,
 status TEXT NOT NULL DEFAULT 'importing' CHECK (status IN ('importing','complete'))
);`

// MaxImportRecordBytes is the longest line the JSONL import reads.
const MaxImportRecordBytes = 16 * 1024 * 1024

// NativeCheckpointSubtype is the system event subtype of a stored native
// checkpoint.
const NativeCheckpointSubtype = "native_checkpoint"

// Events are the authoritative transcript. The scalar grouping fields are
// indexed pointers into that history, not a second copy of its content.
const SchemaSQL = `
CREATE TABLE chats (
 id TEXT PRIMARY KEY, project_id TEXT NOT NULL, active_branch_id TEXT NOT NULL,
 title TEXT NOT NULL, last_message_at INTEGER NOT NULL, meta_json BLOB NOT NULL,
 sessions_json BLOB NOT NULL DEFAULT '{}'
);
CREATE INDEX chats_by_project ON chats(project_id,last_message_at DESC,id);
CREATE TABLE branches (
 id TEXT PRIMARY KEY, chat_id TEXT NOT NULL,
 parent_branch_id TEXT REFERENCES branches(id), fork_seq INTEGER NOT NULL DEFAULT 0,
 last_seq INTEGER NOT NULL DEFAULT 0, last_turn_ordinal INTEGER NOT NULL DEFAULT 0,
 last_turn_id TEXT NOT NULL DEFAULT '', last_turn_start_seq INTEGER NOT NULL DEFAULT 0,
 last_turn_has_user INTEGER NOT NULL DEFAULT 0,
 search_seq INTEGER NOT NULL DEFAULT 0, search_pending_json BLOB NOT NULL DEFAULT '{}'
);
CREATE INDEX branches_by_chat ON branches(chat_id);
-- A rowid table keeps large event payloads out of the (branch_id,seq) index.
CREATE TABLE events (
 branch_id TEXT NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
 seq INTEGER NOT NULL, t INTEGER NOT NULL, event_type TEXT NOT NULL,
 turn_id TEXT NOT NULL, payload_json BLOB NOT NULL, raw_json BLOB,
 turn_ordinal INTEGER NOT NULL, turn_start_seq INTEGER NOT NULL, turn_key TEXT NOT NULL,
 item_key TEXT NOT NULL, item_mode INTEGER NOT NULL, item_start_seq INTEGER NOT NULL,
 visible INTEGER NOT NULL, sender_fields TEXT,
 PRIMARY KEY(branch_id,seq)
);
` + EventIndexSchemaSQL

// EventIndexSchemaSQL creates the event indexes.
const EventIndexSchemaSQL = `
CREATE INDEX events_by_time ON events(branch_id,t,seq);
CREATE INDEX events_by_turn ON events(branch_id,turn_ordinal,seq);
CREATE INDEX events_by_item ON events(branch_id,turn_ordinal,item_key,seq);
CREATE INDEX events_by_item_type ON events(branch_id,turn_ordinal,item_key,event_type,seq DESC);
CREATE INDEX events_visible_items ON events(branch_id,item_start_seq DESC,seq DESC) WHERE visible=1 AND seq=item_start_seq;
CREATE INDEX events_turn_starts ON events(branch_id,seq DESC) WHERE seq=turn_start_seq;
` + NativeCheckpointIndexSchemaSQL

// Checkpoints are sparse event metadata. Keep branch preparation independent
// of transcript size, including when an imported history has no checkpoints.
const NativeCheckpointIndexSchemaSQL = `
CREATE INDEX IF NOT EXISTS events_native_checkpoints ON events(
 branch_id,json_extract(payload_json,'$.provider'),
 coalesce(json_extract(payload_json,'$.accountId'),''),seq DESC
) WHERE event_type='system' AND json_extract(payload_json,'$.subtype')='native_checkpoint';
`

// Both foreign keys are checked when a branch is deleted.
const BranchDeletionIndexesSQL = `
CREATE INDEX IF NOT EXISTS branches_by_parent ON branches(parent_branch_id);
CREATE INDEX IF NOT EXISTS conversation_imports_by_branch ON conversation_imports(branch_id);
`

// ReclaimDeferred reports a low-space skip that a later offline migration can retry.
const ReclaimDeferred = "deferred_insufficient_space"

// MarkSearchReclaimedSQL records that the dropped search index's space was
// reclaimed.
const MarkSearchReclaimedSQL = "UPDATE conversation_migration SET search_space_reclaimed=1 WHERE id=1"

// SchemaBackfillBatchBytes bounds each batch of the schema v1 to v2
// backfill.
const SchemaBackfillBatchBytes = 4 * 1024 * 1024

// The search matcher wraps phrases in these private-use runes, which survive
// Markdown stripping and are then turned into highlight offsets.
const (
	SnippetMatchOpen  = ""
	SnippetMatchClose = ""
)

// SearchChunkBytes is how much text a transcript search matches at a time.
const SearchChunkBytes = 8192

// SearchOverlapBytes is how much of a chunk the next one repeats, so a
// match across chunks is found. It covers the longest query.
const SearchOverlapBytes = 2048

// SenderFieldsPresentSQL reports whether events have the sender columns.
const SenderFieldsPresentSQL = `SELECT EXISTS(SELECT 1 FROM pragma_table_info('events') WHERE name='sender_fields')`

// Resolve the first subsequent completion within the same branch and turn.
// A user starts a new range even when the writer reused or omitted turn IDs.
// A completion without attribution still closes its range.
const BackfillSenderFieldsSQL = `
WITH boundaries AS MATERIALIZED (
 SELECT branch_id,turn_ordinal,seq,event_type,
 lag(CASE WHEN event_type='user' THEN seq ELSE seq+1 END,1,0)
 OVER (PARTITION BY branch_id,turn_ordinal ORDER BY seq) AS first_seq
 FROM events WHERE event_type IN ('user','complete')
), completions AS (
 SELECT b.branch_id,b.seq,b.turn_ordinal,max(b.first_seq,c.turn_start_seq) AS first_seq,c.turn_id,
 json_extract(c.payload_json,'$.provider') AS provider,
 nullif(json_extract(c.payload_json,'$.accountId'),'') AS account,
 nullif(json_extract(c.payload_json,'$.usage.model'),'') AS model
 FROM boundaries b JOIN events c ON c.branch_id=b.branch_id AND c.seq=b.seq
 WHERE b.event_type='complete'
)
UPDATE events AS e SET sender_fields=json_patch('{}',json_object(
 'provider', CASE WHEN coalesce(json_extract(e.payload_json,'$.provider'),'')='' THEN c.provider END,
 'accountId', CASE WHEN coalesce(json_extract(e.payload_json,'$.accountId'),'')='' THEN c.account END,
 'model', CASE WHEN e.event_type='user' AND coalesce(json_extract(e.payload_json,'$.model'),'')='' THEN c.model END
))
FROM completions c
WHERE e.branch_id=c.branch_id AND e.turn_ordinal=c.turn_ordinal AND e.turn_id=c.turn_id
 AND e.seq>=c.first_seq AND e.seq<c.seq AND coalesce(c.provider,'')!=''
 AND e.event_type IN ('user','assistant_text','tool_use_start','tool_use_end','attachment')
 AND (coalesce(json_extract(e.payload_json,'$.accountId'),'')='' OR json_extract(e.payload_json,'$.accountId')=c.account)
 AND coalesce(json_extract(e.payload_json,'$.provider'),'') IN ('',c.provider)
 AND (coalesce(json_extract(e.payload_json,'$.provider'),'')=''
   OR (coalesce(json_extract(e.payload_json,'$.accountId'),'')='' AND c.account IS NOT NULL)
   OR (e.event_type='user' AND coalesce(json_extract(e.payload_json,'$.model'),'')='' AND c.model IS NOT NULL))`

// DatabaseFile is the conversation database, in DATA_DIR.
const DatabaseFile = "conversations.sqlite"

// CurrentSchemaVersion is the conversation database schema the store runs
// on, kept in PRAGMA user_version.
const CurrentSchemaVersion = 2

// An updated tool or collaboration item supersedes its previous value only
// within the retained branch. Hidden collaboration waits still break a stream.
const SearchEventsSQL = `SELECT seq,t,turn_key,event_type,
 CASE WHEN event_type IN ('assistant_text','thinking') THEN json_array(turn_ordinal,event_type,
 payload_json ->> '$.messageId',payload_json ->> '$.provider',payload_json ->> '$.applicationId',
 payload_json ->> '$.applicationRequestId',payload_json ->> '$.scheduledTaskId') ELSE '' END,
 CASE WHEN visible=0 OR (item_mode<>0 AND EXISTS (
 SELECT 1 FROM events newer WHERE newer.branch_id=e.branch_id AND newer.turn_ordinal=e.turn_ordinal
 AND newer.item_key=e.item_key AND newer.event_type=e.event_type AND newer.seq>e.seq AND newer.seq<=?4)) THEN ''
 WHEN event_type IN ('assistant_text','thinking') THEN coalesce(payload_json ->> '$.text','')
 ELSE coalesce(payload_json ->> '$.text','')||char(10)||coalesce(payload_json ->> '$.name','')||char(10)||
 coalesce(payload_json ->> '$.output','')||char(10)||coalesce(payload_json -> '$.input','')||char(10)||
 coalesce(payload_json ->> '$.message','')||char(10)||
 CASE WHEN event_type='collaboration' THEN coalesce(payload_json -> '$.data','') ELSE '' END END
 FROM events e WHERE branch_id=?1 AND turn_ordinal BETWEEN ?2 AND ?3 AND seq<=?4
 AND (visible=1 OR event_type='collaboration') ORDER BY turn_ordinal,seq`

// How a transcript item combines with earlier events of the same item: on
// its own, replacing them, or appended to them.
const (
	TranscriptItemSingle = iota
	TranscriptItemReplace
	TranscriptItemAppend
)

// Transcript page bounds. A page holds DefaultTranscriptTurnLimit turns
// unless the caller asks for a positive number, at most
// MaxTranscriptTurnLimit, and DefaultTranscriptByteLimit bytes, at most
// MaxTranscriptByteLimit, so one history read never becomes an unbounded
// allocation; large turns continue with the sequence cursor. A field over
// TranscriptInlineFieldBytes is cut to a preview, and its full content is
// read in chunks of DefaultTranscriptContentPageBytes, at most
// MaxTranscriptContentPageBytes.
const (
	DefaultTranscriptTurnLimit        = 20
	MaxTranscriptTurnLimit            = 100
	DefaultTranscriptByteLimit        = 4 * 1024 * 1024
	MaxTranscriptByteLimit            = 8 * 1024 * 1024
	TranscriptInlineFieldBytes        = 32 * 1024
	DefaultTranscriptContentPageBytes = 256 * 1024
	MaxTranscriptContentPageBytes     = 1024 * 1024
)

// Each application channel has its own SQLite database and process lock.
// Only the ordinary conversation root is visible to Remote's chat UI.
const (
	InstalledAppDir = "app-chats"
	FutrxAppDir     = "futrx-app-chats"
)
