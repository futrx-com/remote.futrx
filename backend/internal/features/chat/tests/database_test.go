package tests

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"golang.org/x/sys/unix"
)

// The persisted formats the storage tests read and write directly: the
// conversation database opened outside the store, its canonical content, the
// store's lock, and each chat's map of native sessions. They mirror the store
// so a test notices when a persisted format changes.

// sqlQuerier runs queries for one row or many: a database or a transaction.
type sqlQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// sessionState is one provider and account's entry in a chat's session map
// (chats.sessions_json).
type sessionState struct {
	BoundInstructionsKey string `json:"boundInstructionsKey,omitempty"`
	Recovering           bool   `json:"recovering,omitempty"`
	ContextTokens        int64  `json:"contextTokens,omitempty"`
	NativeSessionID      string `json:"nativeSessionId,omitempty"`
	NativeConversationID string `json:"nativeConversationId,omitempty"`
	ForkFromSessionID    string `json:"forkFromSessionId,omitempty"`
	HistoryThroughSeq    int64  `json:"historyThroughSeq"`
	State                string `json:"state"`
	BeforeHandoff        string `json:"beforeHandoff,omitempty"`
	RunID                string `json:"runId,omitempty"`
	DeliveryMethod       string `json:"deliveryMethod,omitempty"`
}

// nativeCheckpoint is the data of a stored native checkpoint event.
type nativeCheckpoint struct {
	ContextTokens  int64  `json:"contextTokens,omitempty"`
	Version        int    `json:"version"`
	SessionID      string `json:"sessionId"`
	ConversationID string `json:"conversationId"`
	Cursor         string `json:"cursor"`
	ThroughSeq     int64  `json:"throughSeq"`
}

// sessionKey returns the key of a provider and account's entry in a chat's
// session map.
func sessionKey(provider service.Provider, account string) string {
	key, _ := json.Marshal([2]string{string(provider), account})
	return string(key)
}

// readSessions returns the chat's active branch, its last sequence, and its
// session map.
func readSessions(ctx context.Context, q sqlQuerier, id service.ID) (string, int64, map[string]sessionState, error) {
	var branch string
	var tail int64
	var raw []byte
	err := q.QueryRowContext(ctx, `SELECT c.active_branch_id,b.last_seq,c.sessions_json
        FROM chats c JOIN branches b ON b.id=c.active_branch_id WHERE c.id=?`, id).Scan(&branch, &tail, &raw)
	if err != nil {
		return "", 0, nil, err
	}
	sessions := map[string]sessionState{}
	if err = json.Unmarshal(raw, &sessions); err != nil {
		return "", 0, nil, fmt.Errorf("decode conversation sessions: %w", err)
	}
	return branch, tail, sessions, nil
}

// activeBranch returns the chat's active branch and its last sequence.
func activeBranch(ctx context.Context, q sqlQuerier, id service.ID) (string, int64, error) {
	var branch string
	var seq int64
	err := q.QueryRowContext(ctx, "SELECT b.id,b.last_seq FROM chats c JOIN branches b ON b.id=c.active_branch_id WHERE c.id=?", id).Scan(&branch, &seq)
	return branch, seq, err
}

// openSchemaDatabase opens the database at path on one connection, as the
// offline migration does, read-only when readOnly.
func openSchemaDatabase(path string, readOnly bool) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path}
	q := u.Query()
	q.Set("mode", "rw")
	if readOnly {
		q.Set("mode", "ro")
		q.Add("_pragma", "query_only(ON)")
	}
	for _, pragma := range []string{"busy_timeout(5000)", "foreign_keys(ON)", "synchronous(FULL)", "trusted_schema(OFF)"} {
		q.Add("_pragma", pragma)
	}
	q.Set("_txlock", "immediate")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

// acquireStoreLock takes the conversation store's exclusive lock in root, as
// a running backend holds it.
func acquireStoreLock(root string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(root, ".conversations.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// canonicalSchemaDigest hashes every canonical column of the conversation
// database: chats, branches, events with their exact payload and raw bytes,
// and the import records. Length and type framing tells NULL, empty data,
// and value boundaries apart.
func canonicalSchemaDigest(ctx context.Context, q sqlQuerier) (string, error) {
	h := sha256.New()
	queries := []string{
		"SELECT id,project_id,active_branch_id,title,last_message_at,meta_json FROM chats ORDER BY id",
		"SELECT id,chat_id,parent_branch_id,fork_seq,last_seq,last_turn_ordinal FROM branches ORDER BY id",
		"SELECT branch_id,seq,t,event_type,turn_id,payload_json,raw_json FROM events ORDER BY branch_id,seq",
		"SELECT id,status,source_manifest,started_at,completed_at FROM conversation_migration ORDER BY id",
		"SELECT chat_id,branch_id,fingerprint,byte_offset,event_count,last_seq,hash_state,status FROM conversation_imports ORDER BY chat_id",
	}
	for _, query := range queries {
		h.Write([]byte(query))
		rows, err := q.QueryContext(ctx, query)
		if err != nil {
			return "", err
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			return "", err
		}
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		for rows.Next() {
			if err = rows.Scan(pointers...); err != nil {
				rows.Close()
				return "", err
			}
			for _, value := range values {
				var data []byte
				switch v := value.(type) {
				case nil:
					data = []byte{0}
				case []byte:
					data = append([]byte{1}, v...)
				case string:
					data = append([]byte{2}, v...)
				case int64:
					data = make([]byte, 9)
					data[0] = 3
					binary.BigEndian.PutUint64(data[1:], uint64(v))
				default:
					rows.Close()
					return "", fmt.Errorf("unexpected canonical field type %T", v)
				}
				var size [8]byte
				binary.BigEndian.PutUint64(size[:], uint64(len(data)))
				h.Write(size[:])
				h.Write(data)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
