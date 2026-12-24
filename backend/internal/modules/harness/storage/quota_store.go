package storage

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
)

// QuotaStore keeps the last subscription-quota reading from each provider
// account in harness.QuotaFile in the data directory, and the history of
// readings in harness.QuotaHistoryDir.
//
// The file is written with corestorage.FileMode like the other settings
// files, though it holds no secret: a percentage, a reset time, and an
// opaque account ID. It exists so the dashboard has something to show after
// a restart: readings only arrive during a run, so without it an operator who
// restarts the platform sees an empty card until they happen to run an agent.
type QuotaStore struct {
	root string
	mu   sync.Mutex
	// historyMu serializes appends to the history with reads of it.
	historyMu sync.RWMutex
}

// quotaDocument is the content of harness.QuotaFile. A file written before
// readings were kept per account has no accounts list, so it loads as empty
// and the next reported window replaces it.
type quotaDocument struct {
	Accounts []harness.AccountQuota `json:"accounts"`
}

// NewQuotaStore returns a QuotaStore over the file in dataDir, creating the
// folder.
func NewQuotaStore(dataDir string) (*QuotaStore, error) {
	if err := os.MkdirAll(dataDir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &QuotaStore{root: dataDir}, nil
}

// Load returns what was last seen. A missing or unreadable file is an empty
// list, not an error: the readings are a convenience, and refusing to start the
// platform because a cache of percentages will not parse would be absurd.
func (s *QuotaStore) Load(ctx context.Context) ([]harness.AccountQuota, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.path())
	if err != nil || len(raw) == 0 {
		return nil, nil
	}
	var saved quotaDocument
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, nil
	}
	return saved.Accounts, nil
}

// Save replaces the saved readings with readings.
func (s *QuotaStore) Save(ctx context.Context, readings []harness.AccountQuota) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if readings == nil {
		readings = []harness.AccountQuota{}
	}
	if err := os.MkdirAll(s.root, corestorage.DirMode); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	err := corestorage.ReplaceFileWith(s.path(), corestorage.FileMode, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(quotaDocument{Accounts: readings})
	})
	if err != nil {
		return fmt.Errorf("save agent quota: %w", err)
	}
	return nil
}

// AppendHistory adds readings to the history file of the current UTC month,
// creating the folder on first use.
func (s *QuotaStore) AppendHistory(ctx context.Context, readings []harness.QuotaReading) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var lines []byte
	for _, reading := range readings {
		line, err := json.Marshal(reading)
		if err != nil {
			return fmt.Errorf("encode quota reading: %w", err)
		}
		lines = append(append(lines, line...), '\n')
	}

	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	dir := filepath.Join(s.root, harness.QuotaHistoryDir)
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return fmt.Errorf("create quota history folder: %w", err)
	}
	name := time.Now().UTC().Format("2006-01") + ".jsonl"
	file, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, corestorage.FileMode)
	if err != nil {
		return fmt.Errorf("open quota history: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(lines); err != nil {
		return fmt.Errorf("append quota history: %w", err)
	}
	return nil
}

// ScanHistory visits every reading measured in [from, to], oldest file first.
// A line cut short by a crash is skipped.
func (s *QuotaStore) ScanHistory(ctx context.Context, from, to int64, visit func(harness.QuotaReading)) error {
	s.historyMu.RLock()
	defer s.historyMu.RUnlock()
	names, err := filepath.Glob(filepath.Join(s.root, harness.QuotaHistoryDir, "*.jsonl"))
	if err != nil {
		return fmt.Errorf("list quota history: %w", err)
	}
	for _, name := range names {
		// A file can hold readings older than its month, which a run repeats,
		// but none newer: one that ended before the window has none of it.
		if month, err := time.Parse("2006-01", strings.TrimSuffix(filepath.Base(name), ".jsonl")); err != nil || month.AddDate(0, 1, 0).UnixMilli() <= from {
			continue
		}
		if err := scanHistoryFile(ctx, name, from, to, visit); err != nil {
			return err
		}
	}
	return nil
}

// scanHistoryFile visits the readings of one history file measured in
// [from, to].
func scanHistoryFile(ctx context.Context, name string, from, to int64, visit func(harness.QuotaReading)) error {
	file, err := os.Open(name)
	if err != nil {
		return fmt.Errorf("open quota history: %w", err)
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, harness.QuotaHistoryLineMax)
	for lines.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		var reading harness.QuotaReading
		if json.Unmarshal(lines.Bytes(), &reading) != nil || reading.MeasuredAt < from || reading.MeasuredAt > to {
			continue
		}
		visit(reading)
	}
	if err := lines.Err(); err != nil {
		return fmt.Errorf("read quota history: %w", err)
	}
	return nil
}

// path returns the file's path.
func (s *QuotaStore) path() string { return filepath.Join(s.root, harness.QuotaFile) }
