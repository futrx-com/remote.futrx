package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
	_ "modernc.org/sqlite"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

// miniMaxConversationsLock is the file the chat store locks while the backend
// runs.
const miniMaxConversationsLock = ".conversations.lock"

// mentionsMiniMax is the SQL condition, on a column, that finds the rows that
// may name the retired provider; renameMiniMaxProvider decides.
const mentionsMiniMax = ` LIKE '%"` + miniMaxOldProvider + `"%'`

// miniMaxBranches is the SQL query of the branches of the chats whose
// settings or native sessions may name the retired provider.
const miniMaxBranches = `SELECT b.id FROM branches b JOIN chats c ON c.id=b.chat_id
 WHERE CAST(c.meta_json AS TEXT)` + mentionsMiniMax + ` OR CAST(c.sessions_json AS TEXT)` + mentionsMiniMax

// lockConversations takes the chat store's lock, which fails while the
// backend runs, and returns its release. A dry run reads without it.
func (m miniMaxMigration) lockConversations() (func(), error) {
	if m.dryRun {
		return func() {}, nil
	}
	if _, err := os.Stat(filepath.Join(m.dataDir, chat.DatabaseFile)); errors.Is(err, fs.ErrNotExist) {
		return func() {}, nil
	}
	file, err := os.OpenFile(filepath.Join(m.dataDir, miniMaxConversationsLock), os.O_CREATE|os.O_RDWR, corestorage.FileMode)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("the conversations are open; stop the backend first: %w", err)
	}
	return func() { _ = file.Close() }, nil
}

// conversations renames the retired provider in the chats' settings and
// native sessions and in their events, in one transaction. Only the events
// of chats that name the provider are read, so it stays quick on a large
// database; the events go first, while the chats still name it.
func (m miniMaxMigration) conversations() (string, error) {
	path := filepath.Join(m.dataDir, chat.DatabaseFile)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	db, err := openMiniMaxConversations(path, m.dryRun)
	if err != nil {
		return "", err
	}
	defer db.Close()

	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	events, err := renameMiniMaxEvents(ctx, tx, !m.dryRun)
	if err != nil {
		return "", err
	}
	chats, err := renameMiniMaxChats(ctx, tx, !m.dryRun)
	if err != nil {
		return "", err
	}
	if chats == 0 && events == 0 {
		return "", nil
	}
	if !m.dryRun {
		if err := tx.Commit(); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%d chat(s) and %d event(s) %s", chats, events, m.verb("updated")), nil
}

// openMiniMaxConversations opens the conversation database at path on one
// connection, read-only when readOnly.
func openMiniMaxConversations(path string, readOnly bool) (*sql.DB, error) {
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
	if readOnly {
		q.Set("_txlock", "deferred")
	}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

// renameMiniMaxChats renames the provider in each chat's settings, and the
// provider of its native sessions, whose keys are ["provider","account"],
// and returns how many chats it renamed it in; without write it only
// counts them.
func renameMiniMaxChats(ctx context.Context, tx *sql.Tx, write bool) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, meta_json, sessions_json FROM chats
 WHERE CAST(meta_json AS TEXT)`+mentionsMiniMax+` OR CAST(sessions_json AS TEXT)`+mentionsMiniMax)
	if err != nil {
		return 0, err
	}
	type change struct {
		id             string
		meta, sessions []byte
	}
	var changes []change
	for rows.Next() {
		var id string
		var meta, sessions []byte
		if err := rows.Scan(&id, &meta, &sessions); err != nil {
			rows.Close()
			return 0, err
		}
		newMeta, metaChanged, err := renameMiniMaxDocument(meta)
		if err != nil {
			rows.Close()
			return 0, fmt.Errorf("chat %s settings: %w", id, err)
		}
		newSessions, sessionsChanged, err := renameMiniMaxSessionKeys(sessions)
		if err != nil {
			rows.Close()
			return 0, fmt.Errorf("chat %s sessions: %w", id, err)
		}
		if metaChanged || sessionsChanged {
			changes = append(changes, change{id: id, meta: newMeta, sessions: newSessions})
		}
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if !write {
		return len(changes), nil
	}
	for _, c := range changes {
		if _, err := tx.ExecContext(ctx, `UPDATE chats SET meta_json=?, sessions_json=? WHERE id=?`, c.meta, c.sessions, c.id); err != nil {
			return 0, err
		}
	}
	return len(changes), nil
}

// renameMiniMaxEvents renames the provider in the payloads, and in the
// sender fields that override them, of the events of chats whose settings
// or native sessions name it, and returns how many events it renamed it
// in; without write it only counts them.
func renameMiniMaxEvents(ctx context.Context, tx *sql.Tx, write bool) (int, error) {
	senderColumn, err := hasMiniMaxSenderFields(ctx, tx)
	if err != nil {
		return 0, err
	}
	query := `SELECT branch_id, seq, payload_json, NULL FROM events WHERE branch_id IN (` + miniMaxBranches + `)
 AND CAST(payload_json AS TEXT)` + mentionsMiniMax
	if senderColumn {
		query = `SELECT branch_id, seq, payload_json, sender_fields FROM events WHERE branch_id IN (` + miniMaxBranches + `)
 AND (CAST(payload_json AS TEXT)` + mentionsMiniMax + ` OR sender_fields` + mentionsMiniMax + `)`
	}
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return 0, err
	}
	// An event is its branch and sequence number: a database from before
	// events had a rowid has no other key.
	type change struct {
		branch          string
		seq             int64
		payload, sender []byte
		senderChanged   bool
	}
	var changes []change
	for rows.Next() {
		var branch string
		var seq int64
		var payload []byte
		var sender sql.NullString
		if err := rows.Scan(&branch, &seq, &payload, &sender); err != nil {
			rows.Close()
			return 0, err
		}
		newPayload, payloadChanged, err := renameMiniMaxDocument(payload)
		if err != nil {
			// A payload that does not parse is left as it was.
			newPayload, payloadChanged = payload, false
		}
		c := change{branch: branch, seq: seq, payload: newPayload}
		if sender.Valid && sender.String != "" {
			newSender, changed, err := renameMiniMaxDocument([]byte(sender.String))
			if err == nil && changed {
				c.sender, c.senderChanged = newSender, true
			}
		}
		if payloadChanged || c.senderChanged {
			changes = append(changes, c)
		}
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if !write {
		return len(changes), nil
	}
	for _, c := range changes {
		if _, err := tx.ExecContext(ctx, `UPDATE events SET payload_json=? WHERE branch_id=? AND seq=?`, c.payload, c.branch, c.seq); err != nil {
			return 0, err
		}
		if c.senderChanged {
			if _, err := tx.ExecContext(ctx, `UPDATE events SET sender_fields=? WHERE branch_id=? AND seq=?`, string(c.sender), c.branch, c.seq); err != nil {
				return 0, err
			}
		}
	}
	return len(changes), nil
}

// hasMiniMaxSenderFields reports whether the events table has the sender_fields
// column, which a database from before it lacks.
func hasMiniMaxSenderFields(ctx context.Context, tx *sql.Tx) (bool, error) {
	var present bool
	err := tx.QueryRowContext(ctx, chat.SenderFieldsPresentSQL).Scan(&present)
	return present, err
}

// renameMiniMaxDocument renames the provider in the JSON document data and
// returns it re-encoded, and whether anything changed; unchanged, data is
// returned as it was.
func renameMiniMaxDocument(data []byte) ([]byte, bool, error) {
	document, err := decodeMiniMaxJSON(data)
	if err != nil {
		return data, false, err
	}
	if renameMiniMaxProvider(document) == 0 {
		return data, false, nil
	}
	encoded, err := json.Marshal(document)
	return encoded, err == nil, err
}

// renameMiniMaxSessionKeys renames the provider in the keys of a chat's native
// sessions, each the JSON array ["provider","account"]. A session the
// replacement has already for the account is kept.
func renameMiniMaxSessionKeys(data []byte) ([]byte, bool, error) {
	sessions := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &sessions); err != nil {
		return data, false, err
	}
	changed := false
	for key, session := range sessions {
		var parts [2]string
		if json.Unmarshal([]byte(key), &parts) != nil || parts[0] != miniMaxOldProvider {
			continue
		}
		renamed, err := json.Marshal([2]string{miniMaxNewProvider, parts[1]})
		if err != nil {
			return data, false, err
		}
		if _, taken := sessions[string(renamed)]; !taken {
			sessions[string(renamed)] = session
		}
		delete(sessions, key)
		changed = true
	}
	if !changed {
		return data, false, nil
	}
	encoded, err := json.Marshal(sessions)
	return encoded, err == nil, err
}
