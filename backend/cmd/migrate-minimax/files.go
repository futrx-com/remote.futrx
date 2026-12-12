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
	accountsFile    = "agent-accounts.json"
	apiKeysFile     = "agent-api-keys.json"
	permissionsFile = "permissions.json"
	quotaFile       = "agent-quota.json"
)

// providerAccountScope is the kind of a permission scope on one provider
// account, whose ID is provider:account.
const providerAccountScope = "provider-account"

// accounts moves the retired harness's saved accounts to its replacement.
// When the replacement has accounts already, the moved ones join them, a
// label that is taken there gaining movedLabelNote, and its active account
// stays active.
func (m migration) accounts() (string, error) {
	path := filepath.Join(m.dataDir, accountsFile)
	document, found, err := readJSON(path)
	if err != nil || !found {
		return "", err
	}
	root, _ := document.(map[string]any)
	providers, _ := root["providers"].(map[string]any)
	retired, ok := providers[oldProvider].(map[string]any)
	if !ok {
		return "", nil
	}
	moved := accountList(retired)
	if existing, ok := providers[newProvider].(map[string]any); ok {
		moved = mergeAccounts(existing, retired)
	} else {
		providers[newProvider] = retired
	}
	delete(providers, oldProvider)
	if err := m.writeJSON(path, root); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d account(s) %s", len(moved), m.verb("moved to "+newProvider)), nil
}

// accountList returns set's accounts.
func accountList(set map[string]any) []any {
	accounts, _ := set["accounts"].([]any)
	return accounts
}

// mergeAccounts adds retired's accounts to existing, except those whose ID
// existing has, and returns the ones added. An existing set without an
// active account takes retired's.
func mergeAccounts(existing, retired map[string]any) []any {
	accounts := accountList(existing)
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
	for _, account := range accountList(retired) {
		record, _ := account.(map[string]any)
		id, _ := record["id"].(string)
		if ids[id] {
			continue
		}
		label, _ := record["label"].(string)
		record["label"] = uniqueLabel(label, labels)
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

// uniqueLabel returns label, or label with movedLabelNote and then a number
// when taken already names an account, within the 64 characters a label may
// have.
func uniqueLabel(label string, taken map[string]bool) string {
	candidate := label
	for n := 1; taken[strings.ToLower(candidate)]; n++ {
		note := movedLabelNote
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
func (m migration) apiKey() (string, error) {
	path := filepath.Join(m.dataDir, apiKeysFile)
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
	retired, ok := keys[oldProvider]
	if !ok {
		return "", nil
	}
	summary := "1 key " + m.verb("moved to "+newProvider)
	if current, taken := keys[newProvider]; taken {
		if current != retired {
			return "kept: " + newProvider + " has its own key; remove the " + oldProvider + " entry by hand once you no longer need it", nil
		}
		summary = "1 duplicate key " + m.verb("removed")
	} else {
		keys[newProvider] = retired
	}
	delete(keys, oldProvider)
	return summary, m.writeJSON(path, keys)
}

// permissions renames the scopes of permissions on the retired harness's
// accounts.
func (m migration) permissions() (string, error) {
	return m.renameInFile(filepath.Join(m.dataDir, permissionsFile), "scope(s)")
}

// quota renames the accounts of the last plan-limit readings.
func (m migration) quota() (string, error) {
	return m.renameInFile(filepath.Join(m.dataDir, quotaFile), "reading(s)")
}

// userSettings renames each user's default chat agent.
func (m migration) userSettings() (string, error) {
	paths, err := filepath.Glob(filepath.Join(m.dataDir, usersettings.StorageDir, "*.json"))
	if err != nil {
		return "", err
	}
	changed := 0
	for _, path := range paths {
		summary, err := m.renameInFile(path, "")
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

// renameInFile renames the provider throughout the JSON file at path,
// counting what it renamed as unit.
func (m migration) renameInFile(path, unit string) (string, error) {
	document, found, err := readJSON(path)
	if err != nil || !found {
		return "", err
	}
	if renamed := renameProvider(document); renamed > 0 {
		if err := m.writeJSON(path, document); err != nil {
			return "", err
		}
		return fmt.Sprintf("%d %s %s", renamed, unit, m.verb("renamed")), nil
	}
	return "", nil
}

// usage renames the provider of the ledger's records, line by line,
// leaving every other line as it was.
func (m migration) usage() (string, error) {
	pattern := filepath.Join(m.dataDir, usage.StorageDir, usage.MonthFilePrefix+"*"+usage.MonthFileSuffix)
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	records := 0
	for _, path := range paths {
		renamed, err := m.renameLedger(path)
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

// renameLedger renames the provider of the records in the ledger file at
// path and returns how many it renamed.
func (m migration) renameLedger(path string) (int, error) {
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
		if bytes.Contains(line, []byte(`"`+oldProvider+`"`)) {
			record, err := decodeJSON(line)
			if err == nil && renameProvider(record) > 0 {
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
	return renamed, replaceFile(path, func(w io.Writer) error {
		_, err := w.Write(out.Bytes())
		return err
	})
}

// renameProvider renames the retired provider in value, a decoded JSON
// document, and returns how many places it renamed: the values of the keys
// that name an agent, the keys of a chat's native sessions, and the IDs of
// provider-account permission scopes. A native event, under raw or native,
// is the CLI's own and is left as it was.
func renameProvider(value any) int {
	renamed := 0
	switch node := value.(type) {
	case map[string]any:
		if kind, _ := node["kind"].(string); kind == providerAccountScope {
			if id, _ := node["id"].(string); strings.HasPrefix(id, oldProvider+":") {
				node["id"] = newProvider + strings.TrimPrefix(id, oldProvider)
				renamed++
			}
		}
		for key, child := range node {
			switch key {
			case "provider", "from", "to":
				if child == oldProvider {
					node[key] = newProvider
					renamed++
					continue
				}
			case "sessions":
				if sessions, ok := child.(map[string]any); ok {
					if session, ok := sessions[oldProvider]; ok {
						if _, taken := sessions[newProvider]; !taken {
							sessions[newProvider] = session
						}
						delete(sessions, oldProvider)
						renamed++
					}
				}
			case "raw", "native":
				continue
			}
			renamed += renameProvider(child)
		}
	case []any:
		for _, child := range node {
			renamed += renameProvider(child)
		}
	}
	return renamed
}

// readJSON decodes the JSON file at path, keeping its numbers as written;
// found is false when there is no such file.
func readJSON(path string) (document any, found bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	document, err = decodeJSON(data)
	if err != nil {
		return nil, false, fmt.Errorf("parse %s: %w", path, err)
	}
	return document, true, nil
}

// decodeJSON decodes data, keeping its numbers as written.
func decodeJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	return document, nil
}

// writeJSON replaces the file at path with value, indented as the stores
// write it, unless the migration is a dry run.
func (m migration) writeJSON(path string, value any) error {
	if m.dryRun {
		return nil
	}
	return replaceFile(path, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(value)
	})
}

// replaceFile atomically replaces the file at path with what write writes,
// keeping its mode.
func replaceFile(path string, write func(io.Writer) error) error {
	mode := os.FileMode(corestorage.FileMode)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return corestorage.ReplaceFileWith(path, mode, write)
}
