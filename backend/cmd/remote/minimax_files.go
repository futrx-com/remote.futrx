package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/usage"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
)

// The data files this command rewrites, as the stores that own them name
// them.
const (
	miniMaxAccountsFile    = "agent-accounts.json"
	miniMaxAPIKeysFile     = "agent-api-keys.json"
	miniMaxPermissionsFile = "permissions.json"
	miniMaxQuotaFile       = "agent-quota.json"
)

// miniMaxScopeKind is the kind of a permission scope on one provider
// account, whose ID is provider:account.
const miniMaxScopeKind = "provider-account"

// accounts moves the retired harness's saved accounts to its replacement.
// When the replacement has accounts already, the moved ones join them, a
// label that is taken there gaining miniMaxMovedLabelNote, and its active account
// stays active.
func (m miniMaxMigration) accounts() (string, error) {
	path := filepath.Join(m.dataDir, miniMaxAccountsFile)
	document, found, err := readMiniMaxJSON(path)
	if err != nil || !found {
		return "", err
	}
	root, _ := document.(map[string]any)
	providers, _ := root["providers"].(map[string]any)
	retired, ok := providers[miniMaxOldProvider].(map[string]any)
	if !ok {
		return "", nil
	}
	moved := miniMaxAccountList(retired)
	if existing, ok := providers[miniMaxNewProvider].(map[string]any); ok {
		moved = mergeMiniMaxAccounts(existing, retired)
	} else {
		providers[miniMaxNewProvider] = retired
	}
	delete(providers, miniMaxOldProvider)
	if err := m.writeMiniMaxJSON(path, root); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d account(s) %s", len(moved), m.verb("moved to "+miniMaxNewProvider)), nil
}

// miniMaxAccountList returns set's accounts.
func miniMaxAccountList(set map[string]any) []any {
	accounts, _ := set["accounts"].([]any)
	return accounts
}

// mergeMiniMaxAccounts adds retired's accounts to existing, except those whose ID
// existing has, and returns the ones added. An existing set without an
// active account takes retired's.
func mergeMiniMaxAccounts(existing, retired map[string]any) []any {
	accounts := miniMaxAccountList(existing)
	ids := map[string]bool{}
	labels := map[string]bool{}
	for _, account := range accounts {
		record, _ := account.(map[string]any)
		id, _ := record["id"].(string)
		label, _ := record["label"].(string)
		ids[id] = true
		labels[strings.ToLower(label)] = true
	}
	var added []any
	for _, account := range miniMaxAccountList(retired) {
		record, _ := account.(map[string]any)
		id, _ := record["id"].(string)
		if ids[id] {
			continue
		}
		label, _ := record["label"].(string)
		record["label"] = uniqueMiniMaxLabel(label, labels)
		labels[strings.ToLower(record["label"].(string))] = true
		ids[id] = true
		added = append(added, record)
	}
	existing["accounts"] = append(accounts, added...)
	if active, _ := existing["activeAccountId"].(string); active == "" {
		if retiredActive, _ := retired["activeAccountId"].(string); retiredActive != "" {
			existing["activeAccountId"] = retiredActive
		}
	}
	return added
}

// uniqueMiniMaxLabel returns label, or label with miniMaxMovedLabelNote and then a number
// when taken already names an account, within the 64 characters a label may
// have.
func uniqueMiniMaxLabel(label string, taken map[string]bool) string {
	candidate := label
	for n := 1; taken[strings.ToLower(candidate)]; n++ {
		note := miniMaxMovedLabelNote
		if n > 1 {
			note = fmt.Sprintf(" (MiniMax %d)", n)
		}
		base := []rune(label)
		if limit := 64 - len([]rune(note)); len(base) > limit {
			base = base[:limit]
		}
		candidate = string(base) + note
	}
	return candidate
}

// apiKey renames the retired harness's legacy key, which the backend turns
// into a saved account when it starts. A key the replacement has already
// is kept, and the retired one is left for the operator unless the two are
// the same.
func (m miniMaxMigration) apiKey() (string, error) {
	path := filepath.Join(m.dataDir, miniMaxAPIKeysFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	keys := map[string]string{}
	if err := json.Unmarshal(data, &keys); err != nil {
		return "", fmt.Errorf("parse %s: %w", path, err)
	}
	retired, ok := keys[miniMaxOldProvider]
	if !ok {
		return "", nil
	}
	summary := "1 key " + m.verb("moved to "+miniMaxNewProvider)
	if current, taken := keys[miniMaxNewProvider]; taken {
		if current != retired {
			return "kept: " + miniMaxNewProvider + " has its own key; remove the " + miniMaxOldProvider + " entry by hand once you no longer need it", nil
		}
		summary = "1 duplicate key " + m.verb("removed")
	} else {
		keys[miniMaxNewProvider] = retired
	}
	delete(keys, miniMaxOldProvider)
	return summary, m.writeMiniMaxJSON(path, keys)
}

// permissions renames the scopes of permissions on the retired harness's
// accounts.
func (m miniMaxMigration) permissions() (string, error) {
	return m.renameMiniMaxInFile(filepath.Join(m.dataDir, miniMaxPermissionsFile), "scope(s)")
}

// quota renames the accounts of the last plan-limit readings.
func (m miniMaxMigration) quota() (string, error) {
	return m.renameMiniMaxInFile(filepath.Join(m.dataDir, miniMaxQuotaFile), "reading(s)")
}

// userSettings renames each user's default chat agent.
func (m miniMaxMigration) userSettings() (string, error) {
	paths, err := filepath.Glob(filepath.Join(m.dataDir, usersettings.StorageDir, "*.json"))
	if err != nil {
		return "", err
	}
	changed := 0
	for _, path := range paths {
		summary, err := m.renameMiniMaxInFile(path, "")
		if err != nil {
			return "", err
		}
		if summary != "" {
			changed++
		}
	}
	if changed == 0 {
		return "", nil
	}
	return fmt.Sprintf("%d user(s) %s", changed, m.verb("updated")), nil
}

// renameMiniMaxInFile renames the provider throughout the JSON file at path,
// counting what it renamed as unit.
func (m miniMaxMigration) renameMiniMaxInFile(path, unit string) (string, error) {
	document, found, err := readMiniMaxJSON(path)
	if err != nil || !found {
		return "", err
	}
	if renamed := renameMiniMaxProvider(document); renamed > 0 {
		if err := m.writeMiniMaxJSON(path, document); err != nil {
			return "", err
		}
		return fmt.Sprintf("%d %s %s", renamed, unit, m.verb("renamed")), nil
	}
	return "", nil
}

// usage renames the provider of the ledger's records, line by line,
// leaving every other line as it was.
func (m miniMaxMigration) usage() (string, error) {
	pattern := filepath.Join(m.dataDir, usage.StorageDir, usage.MonthFilePrefix+"*"+usage.MonthFileSuffix)
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	records := 0
	for _, path := range paths {
		renamed, err := m.renameMiniMaxLedger(path)
		if err != nil {
			return "", err
		}
		records += renamed
	}
	if records == 0 {
		return "", nil
	}
	return fmt.Sprintf("%d record(s) %s", records, m.verb("renamed")), nil
}

// renameMiniMaxLedger renames the provider of the records in the ledger file at
// path and returns how many it renamed.
func (m miniMaxMigration) renameMiniMaxLedger(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var out bytes.Buffer
	renamed := 0
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64<<10), 64<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		if bytes.Contains(line, []byte(`"`+miniMaxOldProvider+`"`)) {
			record, err := decodeMiniMaxJSON(line)
			if err == nil && renameMiniMaxProvider(record) > 0 {
				if line, err = json.Marshal(record); err != nil {
					return 0, err
				}
				renamed++
			}
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("read %s: %w", path, err)
	}
	if renamed == 0 || m.dryRun {
		return renamed, nil
	}
	return renamed, replaceMiniMaxFile(path, func(w io.Writer) error {
		_, err := w.Write(out.Bytes())
		return err
	})
}

// renameMiniMaxProvider renames the retired provider in value, a decoded JSON
// document, and returns how many places it renamed: the values of the keys
// that name an agent, the keys of a chat's native sessions, and the IDs of
// provider-account permission scopes. A native event, under raw or native,
// is the CLI's own and is left as it was.
func renameMiniMaxProvider(value any) int {
	renamed := 0
	switch node := value.(type) {
	case map[string]any:
		if kind, _ := node["kind"].(string); kind == miniMaxScopeKind {
			if id, _ := node["id"].(string); strings.HasPrefix(id, miniMaxOldProvider+":") {
				node["id"] = miniMaxNewProvider + strings.TrimPrefix(id, miniMaxOldProvider)
				renamed++
			}
		}
		for key, child := range node {
			switch key {
			case "provider", "from", "to":
				if child == miniMaxOldProvider {
					node[key] = miniMaxNewProvider
					renamed++
					continue
				}
			case "sessions":
				if sessions, ok := child.(map[string]any); ok {
					if session, ok := sessions[miniMaxOldProvider]; ok {
						if _, taken := sessions[miniMaxNewProvider]; !taken {
							sessions[miniMaxNewProvider] = session
						}
						delete(sessions, miniMaxOldProvider)
						renamed++
					}
				}
			case "raw", "native":
				continue
			}
			renamed += renameMiniMaxProvider(child)
		}
	case []any:
		for _, child := range node {
			renamed += renameMiniMaxProvider(child)
		}
	}
	return renamed
}

// readMiniMaxJSON decodes the JSON file at path, keeping its numbers as written;
// found is false when there is no such file.
func readMiniMaxJSON(path string) (document any, found bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	document, err = decodeMiniMaxJSON(data)
	if err != nil {
		return nil, false, fmt.Errorf("parse %s: %w", path, err)
	}
	return document, true, nil
}

// decodeMiniMaxJSON decodes data, keeping its numbers as written.
func decodeMiniMaxJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	return document, nil
}

// writeMiniMaxJSON replaces the file at path with value, indented as the stores
// write it, unless the migration is a dry run.
func (m miniMaxMigration) writeMiniMaxJSON(path string, value any) error {
	if m.dryRun {
		return nil
	}
	return replaceMiniMaxFile(path, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(value)
	})
}

// replaceFile atomically replaces the file at path with what write writes,
// keeping its mode.
func replaceMiniMaxFile(path string, write func(io.Writer) error) error {
	mode := os.FileMode(corestorage.FileMode)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return corestorage.ReplaceFileWith(path, mode, write)
}
