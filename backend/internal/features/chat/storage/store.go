// Package storage is the chat feature's conversation store: Remote's
// authoritative SQLite database of chats, their branches and events, native
// sessions and checkpoints, and the offline migrations that create and
// upgrade it, including the import of the legacy JSONL chat files.
//
// The feature's constants and errors are in the chat package one folder up.
package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	_ "modernc.org/sqlite"
)

var _ service.Repository = (*Store)(nil)
var _ service.TranscriptEventSource = (*Store)(nil)
var _ service.TranscriptEventWindowSource = (*Store)(nil)
var _ service.TranscriptReader = (*Store)(nil)
var _ service.CopiedEventAppender = (*Store)(nil)

// Store is the conversation database: chats and their metadata, branches,
// events, and native sessions. It holds the store lock until closed. Writes
// are serialized by mu, and searchSlots limits how many transcript searches
// run at once.
type Store struct {
	branchStore
	contentReader
	eventStore
	runStore
	importStore
	checkpointStore
	searchStore
	transcriptContentStore
	transcriptStore

	db *sql.DB
	// Leave connections available for chat writes during long search scans.
	searchSlots chan struct{}
	root        string
	mu          sync.Mutex
	lockFile    *os.File
	closeOnce   sync.Once
	closeErr    error
}

// rowQuerier runs a query for one row: a database or a transaction.
type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// sqlQuerier runs queries for one row or many: a database or a transaction.
type sqlQuerier interface {
	rowQuerier
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// New opens the conversation database in root and takes the store's exclusive
// lock. It creates the current schema in a new database and refuses one on
// another schema or missing its tables.
func New(root string) (*Store, error) {
	if err := os.MkdirAll(root, corestorage.DirMode); err != nil {
		return nil, err
	}
	lock, err := acquireStoreLock(root)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, chat.DatabaseFile)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, corestorage.FileMode)
	if err != nil {
		lock.Close()
		return nil, err
	}
	file.Close()
	if err = os.Chmod(path, corestorage.FileMode); err != nil {
		lock.Close()
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: path}
	q := u.Query()
	// modernc's driver uses repeated _pragma parameters, rather than the
	// similarly named mattn DSN flags. Apply settings on every connection.
	for _, pragma := range []string{"busy_timeout(5000)", "foreign_keys(ON)", "journal_mode(WAL)", "synchronous(FULL)", "trusted_schema(OFF)"} {
		q.Add("_pragma", pragma)
	}
	q.Set("_txlock", "immediate")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		lock.Close()
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	s := &Store{db: db, root: root, lockFile: lock, searchSlots: make(chan struct{}, 2)}
	s.branchStore, s.contentReader, s.eventStore = branchStore{s}, contentReader{s}, eventStore{s}
	s.runStore, s.importStore, s.checkpointStore = runStore{s}, importStore{s}, checkpointStore{s}
	s.searchStore, s.transcriptContentStore, s.transcriptStore = searchStore{s}, transcriptContentStore{s}, transcriptStore{s}
	if err = s.initialize(); err != nil {
		s.Close()
		return nil, fmt.Errorf("open authoritative conversation database: %w", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err = os.Chmod(path+suffix, corestorage.FileMode); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.Close()
			return nil, err
		}
	}
	return s, nil
}

// DB is for migration and maintenance commands. Runtime callers use the typed
// repository ports rather than issuing SQL outside this package.
func (s *Store) DB() *sql.DB { return s.db }

// Close closes the database and releases the store lock.
func (s *Store) Close() error {
	s.closeOnce.Do(func() { s.closeErr = errors.Join(s.db.Close(), s.lockFile.Close()) })
	return s.closeErr
}

// newID returns 32 random hex characters.
func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// normalizeMeta fills a new chat's ID, times, title, and mode, and normalizes
// its agent settings.
func normalizeMeta(meta service.Meta) service.Meta {
	now := time.Now().UnixMilli()
	if meta.ID == "" {
		meta.ID = service.ID(newID()[:12])
	}
	if meta.CreatedAt == 0 {
		meta.CreatedAt = now
	}
	if meta.LastMessageAt == 0 {
		meta.LastMessageAt = meta.CreatedAt
	}
	if meta.LastReadAt == 0 {
		meta.LastReadAt = meta.LastMessageAt
	}
	if meta.Title == "" {
		meta.Title = "New chat"
	}
	if meta.Mode == "" {
		meta.Mode = "default"
	}
	meta.Provider = service.NormalizeProvider(meta.Provider)
	meta.NormalizeSessions()
	meta.ReasoningEffort = service.NormalizeReasoningEffort(meta.ReasoningEffort)
	meta.ServiceTier = service.NormalizeServiceTier(meta.ServiceTier)
	meta.SelectedSkills = service.NormalizeSelectedSkills(meta.SelectedSkills, meta.Provider)
	meta.Running = false
	return meta
}

// mergeMeta encodes meta over the stored raw metadata, keeping only the
// fields Meta does not know.
func mergeMeta(meta service.Meta, raw []byte) ([]byte, error) {
	encoded, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return encoded, nil
	}
	var old, known map[string]json.RawMessage
	if err = json.Unmarshal(raw, &old); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(encoded, &known); err != nil {
		return nil, err
	}
	// Clear optional known fields that normalization removed, preserving only
	// genuinely unknown fields from future/legacy formats.
	for _, key := range metaFields() {
		delete(old, key)
	}
	for key, value := range known {
		old[key] = value
	}
	return json.Marshal(old)
}

// metaFields returns the JSON names of Meta's fields.
func metaFields() []string {
	t := reflect.TypeOf(service.Meta{})
	fields := make([]string, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		key := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
		if key != "" && key != "-" {
			fields = append(fields, key)
		}
	}
	return fields
}

// decodeMeta decodes stored chat metadata and normalizes it.
func decodeMeta(raw []byte) (service.Meta, error) {
	var meta service.Meta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return meta, err
	}
	meta.Provider = service.NormalizeProvider(meta.Provider)
	meta.NormalizeSessions()
	meta.ReasoningEffort = service.NormalizeReasoningEffort(meta.ReasoningEffort)
	meta.ServiceTier = service.NormalizeServiceTier(meta.ServiceTier)
	meta.ApprovalPolicy = service.NormalizeApprovalPolicy(meta.ApprovalPolicy)
	meta.SandboxPolicy = service.NormalizeSandboxPolicy(meta.SandboxPolicy)
	meta.SelectedSkills = service.NormalizeSelectedSkills(meta.SelectedSkills, meta.Provider)
	if meta.LastReadAt == 0 {
		meta.LastReadAt = meta.LastMessageAt
	}
	meta.Running = false
	return meta, nil
}

// Create stores a new chat, with the defaults it lacks, and its first branch.
func (s *Store) Create(ctx context.Context, meta service.Meta) (service.Meta, error) {
	meta = normalizeMeta(meta)
	if !service.ValidID(meta.ID) {
		return service.Meta{}, chat.ErrInvalidID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return meta, err
	}
	defer tx.Rollback()
	if _, err = s.createChatTx(ctx, tx, meta, nil); err != nil {
		return meta, err
	}
	return meta, tx.Commit()
}

// readMeta returns the chat's metadata and its stored bytes, or
// chat.ErrNotFound.
func readMeta(ctx context.Context, q rowQuerier, id service.ID) (service.Meta, []byte, error) {
	if !service.ValidID(id) {
		return service.Meta{}, nil, chat.ErrInvalidID
	}
	var raw []byte
	err := q.QueryRowContext(ctx, "SELECT meta_json FROM chats WHERE id=?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		err = chat.ErrNotFound
	}
	if err != nil {
		return service.Meta{}, nil, err
	}
	m, err := decodeMeta(raw)
	if err != nil {
		return m, nil, err
	}
	return m, raw, nil
}

// Get returns the chat's metadata, or chat.ErrNotFound.
func (s *Store) Get(ctx context.Context, id service.ID) (service.Meta, error) {
	m, _, err := readMeta(ctx, s.db, id)
	return m, err
}

// List returns every chat's metadata, the most recent message first.
func (s *Store) List(ctx context.Context) ([]service.Meta, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT meta_json FROM chats ORDER BY last_message_at DESC,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []service.Meta{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		meta, err := decodeMeta(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, meta)
	}
	return out, rows.Err()
}

// writeMetaTx stores the chat's metadata in tx, merged over raw.
func writeMetaTx(ctx context.Context, tx *sql.Tx, meta service.Meta, raw []byte) error {
	data, err := mergeMeta(meta, raw)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE chats SET project_id=?,title=?,last_message_at=?,meta_json=? WHERE id=?", meta.ProjectID, meta.Title, meta.LastMessageAt, data, meta.ID)
	return err
}

// Update applies fn to the chat's metadata and stores the result, keeping
// stored fields this version does not know.
func (s *Store) Update(ctx context.Context, id service.ID, fn func(*service.Meta)) (service.Meta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return service.Meta{}, err
	}
	defer tx.Rollback()
	meta, raw, err := readMeta(ctx, tx, id)
	if err != nil {
		return meta, err
	}
	fn(&meta)
	meta.ID = id
	meta.Provider = service.NormalizeProvider(meta.Provider)
	meta.NormalizeSessions()
	meta.ReasoningEffort = service.NormalizeReasoningEffort(meta.ReasoningEffort)
	meta.ServiceTier = service.NormalizeServiceTier(meta.ServiceTier)
	meta.SelectedSkills = service.NormalizeSelectedSkills(meta.SelectedSkills, meta.Provider)
	meta.Running = false
	if err = writeMetaTx(ctx, tx, meta, raw); err != nil {
		return meta, err
	}
	return meta, tx.Commit()
}

// activeBranch returns the chat's active branch and its last sequence.
func activeBranch(ctx context.Context, q rowQuerier, id service.ID) (string, int64, error) {
	if !service.ValidID(id) {
		return "", 0, chat.ErrInvalidID
	}
	var branch string
	var seq int64
	err := q.QueryRowContext(ctx, "SELECT b.id,b.last_seq FROM chats c JOIN branches b ON b.id=c.active_branch_id WHERE c.id=?", id).Scan(&branch, &seq)
	if errors.Is(err, sql.ErrNoRows) {
		err = chat.ErrNotFound
	}
	return branch, seq, err
}

// HistoryVersion changes when a rewind replaces the active branch. Clients
// compare it before reusing a sequence cursor from an earlier connection.
func (s *Store) HistoryVersion(ctx context.Context, id service.ID) (string, error) {
	branch, _, err := activeBranch(ctx, s.db, id)
	return branch, err
}

// initialize checks an existing database's schema and tables and adds the
// current indexes, or creates the schema in an empty database.
func (s *Store) initialize() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != 0 && version != chat.CurrentSchemaVersion {
		return fmt.Errorf("unsupported conversation schema %d (expected %d); stop the backend and run remote migrate-chats", version, chat.CurrentSchemaVersion)
	}
	if version == chat.CurrentSchemaVersion {
		// Missing authoritative tables must fail startup; never recreate a broken
		// database and pretend that existing history was successfully loaded.
		for _, table := range []string{"chats", "branches", "events", "conversation_migration", "conversation_imports"} {
			var count int
			if err := s.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name=?", table).Scan(&count); err != nil {
				return err
			}
			if count != 1 {
				return fmt.Errorf("missing conversation table %s", table)
			}
		}
		var hasSenderFields bool
		if err := s.db.QueryRow(chat.SenderFieldsPresentSQL).Scan(&hasSenderFields); err != nil {
			return err
		}
		if !hasSenderFields {
			return errors.New("conversation sender metadata requires migration; stop the backend and run remote migrate-chats")
		}
		// Additive indexes preserve schema-v2 compatibility. Deployment opens
		// this store in the offline migration step before restarting the server.
		if _, err := s.db.Exec(chat.NativeCheckpointIndexSchemaSQL + chat.BranchDeletionIndexesSQL); err != nil {
			return err
		}
		return nil
	}
	var tables int
	if err := s.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&tables); err != nil {
		return err
	}
	if tables != 0 {
		return errors.New("unversioned nonempty conversation database; refusing to overwrite")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(chat.SchemaSQL + chat.ImportSchemaSQL + chat.BranchDeletionIndexesSQL); err != nil {
		return err
	}
	if _, err = tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", chat.CurrentSchemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// createChatTx inserts the chat and its first branch in tx, storing rawMeta
// when given, and returns the branch.
func (s *Store) createChatTx(ctx context.Context, tx *sql.Tx, meta service.Meta, rawMeta []byte) (string, error) {
	branch := newID()
	encoded := rawMeta
	var err error
	if len(encoded) == 0 {
		encoded, err = json.Marshal(meta)
		if err != nil {
			return "", err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO chats(id,project_id,active_branch_id,title,last_message_at,meta_json) VALUES(?,?,?,?,?,?)", meta.ID, meta.ProjectID, branch, meta.Title, meta.LastMessageAt, encoded); err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO branches(id,chat_id) VALUES(?,?)", branch, meta.ID)
	return branch, err
}
