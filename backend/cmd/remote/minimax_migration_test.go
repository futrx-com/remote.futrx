package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

func TestMiniMaxMigrationMovesItToTheCodexPairing(t *testing.T) {
	dataDir, projectsRoot := t.TempDir(), t.TempDir()
	writeMiniMaxFixtures(t, dataDir, projectsRoot)
	before := miniMaxSnapshot(t, dataDir, projectsRoot)

	var out bytes.Buffer
	if err := runMiniMaxMigration(dataDir, projectsRoot, true, &out); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if after := miniMaxSnapshot(t, dataDir, projectsRoot); after != before {
		t.Fatalf("dry run changed files:\n%s", out.String())
	}
	for _, want := range []string{"would be moved", "would be renamed", "would be updated", "would be copied"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry run report lacks %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	if err := runMiniMaxMigration(dataDir, projectsRoot, false, &out); err != nil {
		t.Fatalf("run: %v", err)
	}
	report := out.String()
	for _, want := range []string{
		"saved accounts: 2 account(s) moved to withcodex-minimax",
		"legacy API key: 1 key moved to withcodex-minimax",
		"permissions: 2 scope(s) renamed",
		"user settings: 1 user(s) updated",
		"plan limits: 1 reading(s) renamed",
		"usage ledger: 1 record(s) renamed",
		"chats: 1 chat(s) and 2 event(s) updated",
		"agent homes: 1 project home(s) copied, 1 left as they were",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}

	accounts := readMiniMaxFile(t, filepath.Join(dataDir, miniMaxAccountsFile))
	var document struct {
		Providers map[string]struct {
			ActiveAccountID string `json:"activeAccountId"`
			Accounts        []struct {
				ID, Label  string
				Credential json.RawMessage
			} `json:"accounts"`
		} `json:"providers"`
	}
	if err := json.Unmarshal([]byte(accounts), &document); err != nil {
		t.Fatal(err)
	}
	if _, ok := document.Providers[miniMaxOldProvider]; ok {
		t.Fatalf("retired accounts kept: %s", accounts)
	}
	merged := document.Providers[miniMaxNewProvider]
	if merged.ActiveAccountID != "codex-1" || len(merged.Accounts) != 3 {
		t.Fatalf("merged accounts = %+v", merged)
	}
	if got := merged.Accounts[1]; got.ID != "mm-1" || got.Label != "Default (MiniMax)" || string(got.Credential) != `"sk-cp-one"` {
		t.Fatalf("moved account = %+v", got)
	}
	if got := merged.Accounts[2]; got.ID != "mm-2" || got.Label != "Work" {
		t.Fatalf("moved account = %+v", got)
	}
	if document.Providers["claude"].ActiveAccountID != "c-1" {
		t.Fatalf("other provider changed: %s", accounts)
	}

	assertMiniMaxJSON(t, filepath.Join(dataDir, miniMaxAPIKeysFile), `{"codex":"sk-codex","withcodex-minimax":"sk-cp-legacy"}`)
	permissions := readMiniMaxFile(t, filepath.Join(dataDir, miniMaxPermissionsFile))
	for _, want := range []string{`"withcodex-minimax:mm-1"`, `"withcodex-minimax:default"`, `"claude:minimax"`, `"minimax"`} {
		if !strings.Contains(permissions, want) {
			t.Errorf("permissions lack %s:\n%s", want, permissions)
		}
	}
	if strings.Contains(permissions, `"minimax:`) {
		t.Errorf("permissions keep a retired scope:\n%s", permissions)
	}
	if settings := readMiniMaxFile(t, filepath.Join(dataDir, "user-settings", "sub_a.json")); !strings.Contains(settings, `"provider": "withcodex-minimax"`) {
		t.Errorf("settings = %s", settings)
	}
	if quota := readMiniMaxFile(t, filepath.Join(dataDir, miniMaxQuotaFile)); !strings.Contains(quota, `"provider": "withcodex-minimax"`) || !strings.Contains(quota, `"provider": "codex"`) {
		t.Errorf("quota = %s", quota)
	}
	ledger := readMiniMaxFile(t, filepath.Join(dataDir, "usage", "usage-2026-11.jsonl"))
	if want := `{"at":1,"chatId":"c","provider":"codex","costUsd":0.1234567890123}` + "\n" +
		`{"at":2,"chatId":"c","costUsd":1e-7,"provider":"withcodex-minimax"}` + "\n"; ledger != want {
		t.Errorf("ledger =\n%s\nwant\n%s", ledger, want)
	}

	db := openMiniMaxTestDatabase(t, dataDir)
	var meta, sessions string
	if err := db.QueryRow(`SELECT CAST(meta_json AS TEXT), CAST(sessions_json AS TEXT) FROM chats WHERE id='chat-1'`).Scan(&meta, &sessions); err != nil {
		t.Fatal(err)
	}
	assertMiniMaxJSONText(t, "meta", meta, `{"id":"chat-1","model":"MiniMax-M3","provider":"withcodex-minimax","accountId":"mm-1",
 "sessions":{"withcodex-minimax":"thread-1","codex":"thread-2"},
 "selectedSkills":[{"name":"s","provider":"withcodex-minimax"}]}`)
	assertMiniMaxJSONText(t, "sessions", sessions, `{"[\"withcodex-minimax\",\"mm-1\"]":"thread-1","[\"codex\",\"\"]":"thread-2"}`)
	var other string
	if err := db.QueryRow(`SELECT CAST(meta_json AS TEXT) FROM chats WHERE id='chat-2'`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	assertMiniMaxJSONText(t, "other chat", other, `{"id":"chat-2","provider":"codex","model":"gpt"}`)
	rows, err := db.Query(`SELECT seq, CAST(payload_json AS TEXT), coalesce(sender_fields,'') FROM events ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64][2]string{
		1: {`{"type":"user","text":"say \"minimax\""}`, ``},
		2: {`{"type":"assistant","provider":"withcodex-minimax","raw":{"provider":"minimax"}}`, `{"provider":"withcodex-minimax","accountId":"mm-1"}`},
		3: {`{"type":"system","compaction":{"from":"withcodex-minimax","to":"codex"}}`, ``},
	}
	for rows.Next() {
		var seq int64
		var payload, sender string
		if err := rows.Scan(&seq, &payload, &sender); err != nil {
			t.Fatal(err)
		}
		assertMiniMaxJSONText(t, "payload", payload, want[seq][0])
		if want[seq][1] == "" {
			if sender != "" {
				t.Errorf("event %d sender = %s", seq, sender)
			}
		} else {
			assertMiniMaxJSONText(t, "sender", sender, want[seq][1])
		}
	}
	rows.Close()
	db.Close()

	copied := filepath.Join(projectsRoot, "one", "agent-home", "withcodex", "minimax", "sessions", "rollout.jsonl")
	if got := readMiniMaxFile(t, copied); got != "thread" {
		t.Errorf("copied thread = %q", got)
	}
	if info, err := os.Stat(filepath.Join(projectsRoot, "one", "agent-home", "withcodex")); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("family home = %v, %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(projectsRoot, "one", "agent-home", "minimax", "sessions", "rollout.jsonl")); err != nil {
		t.Errorf("retired home was not kept: %v", err)
	}
	if got := readMiniMaxFile(t, filepath.Join(projectsRoot, "two", "agent-home", "withcodex", "minimax", "own")); got != "kept" {
		t.Errorf("existing home = %q", got)
	}

	migrated := miniMaxSnapshot(t, dataDir, projectsRoot)
	out.Reset()
	if err := runMiniMaxMigration(dataDir, projectsRoot, false, &out); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if again := miniMaxSnapshot(t, dataDir, projectsRoot); again != migrated {
		t.Errorf("second run changed files:\n%s", out.String())
	}
	if strings.Contains(out.String(), " moved") || strings.Contains(out.String(), "renamed") || strings.Contains(out.String(), "copied") {
		t.Errorf("second run moved something:\n%s", out.String())
	}
}

func TestMiniMaxMigrationRefusesWhileTheServerRuns(t *testing.T) {
	dataDir, projectsRoot := t.TempDir(), t.TempDir()
	writeMiniMaxFixtures(t, dataDir, projectsRoot)
	lock, err := os.OpenFile(filepath.Join(dataDir, miniMaxConversationsLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	before := miniMaxSnapshot(t, dataDir, projectsRoot)
	err = runMiniMaxMigration(dataDir, projectsRoot, false, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "stop the backend") {
		t.Fatalf("run = %v", err)
	}
	if after := miniMaxSnapshot(t, dataDir, projectsRoot); after != before {
		t.Fatal("a refused run changed files")
	}
}

func TestMiniMaxMovedLabelStaysWithinTheLimit(t *testing.T) {
	long := strings.Repeat("a", 64)
	taken := map[string]bool{long: true, long[:54] + " (minimax)": true}
	got := uniqueMiniMaxLabel(long, taken)
	if got != long[:52]+" (MiniMax 2)" {
		t.Fatalf("label = %q", got)
	}
}

func TestMiniMaxMigrationRunsOnceOnStart(t *testing.T) {
	dataDir, projectsRoot := t.TempDir(), t.TempDir()
	writeMiniMaxFixtures(t, dataDir, projectsRoot)

	migrateLegacyMiniMaxOnStart(dataDir, projectsRoot)
	if keys := readMiniMaxFile(t, filepath.Join(dataDir, miniMaxAPIKeysFile)); strings.Contains(keys, `"minimax"`) {
		t.Fatalf("the start did not move the key: %s", keys)
	}
	receipt := readMiniMaxFile(t, filepath.Join(dataDir, miniMaxReceipt))
	if !strings.Contains(receipt, "saved accounts: 2 account(s) moved") {
		t.Fatalf("receipt = %q", receipt)
	}

	// Once done, a later start leaves even new data alone.
	if err := os.WriteFile(filepath.Join(dataDir, miniMaxAPIKeysFile), []byte(`{"minimax":"sk-again"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	migrateLegacyMiniMaxOnStart(dataDir, projectsRoot)
	if keys := readMiniMaxFile(t, filepath.Join(dataDir, miniMaxAPIKeysFile)); keys != `{"minimax":"sk-again"}` {
		t.Fatalf("a later start moved data again: %s", keys)
	}
}

func TestMiniMaxCommandDryRunWritesNothing(t *testing.T) {
	dataDir, projectsRoot := t.TempDir(), t.TempDir()
	writeMiniMaxFixtures(t, dataDir, projectsRoot)
	before := miniMaxSnapshot(t, dataDir, projectsRoot)
	var out bytes.Buffer
	if err := runMiniMaxCommand(dataDir, projectsRoot, []string{"-dry-run"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "dry run: nothing is written\n") || !strings.Contains(out.String(), "would be moved") {
		t.Fatalf("report = %s", out.String())
	}
	if miniMaxSnapshot(t, dataDir, projectsRoot) != before {
		t.Fatal("a dry run changed files")
	}
	if _, err := os.Stat(filepath.Join(dataDir, miniMaxReceipt)); err == nil {
		t.Fatal("a dry run recorded the move as done")
	}
}

func writeMiniMaxFixtures(t *testing.T, dataDir, projectsRoot string) {
	t.Helper()
	files := map[string]string{
		miniMaxAccountsFile: `{"version":1,"providers":{
 "minimax":{"activeAccountId":"mm-1","accounts":[
  {"id":"mm-1","label":"Default","validatedAt":"2026-11-01T00:00:00Z","credential":"sk-cp-one"},
  {"id":"mm-2","label":"Work","validatedAt":"2026-11-01T00:00:00Z","credential":"sk-cp-two"}]},
 "withcodex-minimax":{"activeAccountId":"codex-1","accounts":[
  {"id":"codex-1","label":"default","validatedAt":"2026-12-01T00:00:00Z","credential":"sk-new"}]},
 "claude":{"activeAccountId":"c-1","accounts":[{"id":"c-1","label":"Default","validatedAt":"2026-12-01T00:00:00Z","credential":{"token":"x"}}]}}}`,
		miniMaxAPIKeysFile: `{"minimax":"sk-cp-legacy","codex":"sk-codex"}`,
		miniMaxPermissionsFile: `{"version":1,
 "assignments":[{"id":"a1","userEmail":"u@example.com","permission":"harness.account.use","effect":"allow","scope":{"kind":"provider-account","id":"minimax:mm-1"},"createdBy":"x","createdAt":1}],
 "roles":[{"id":"minimax","name":"minimax","rules":[],"createdBy":"x","createdAt":1,"updatedAt":1}],
 "bindings":[
  {"id":"b1","roleId":"minimax","userEmail":"u@example.com","scope":{"kind":"provider-account","id":"minimax:default"},"createdBy":"x","createdAt":1},
  {"id":"b2","roleId":"r","userEmail":"u@example.com","scope":{"kind":"provider-account","id":"claude:minimax"},"createdBy":"x","createdAt":1}]}`,
		filepath.Join("user-settings", "sub_a.json"): `{"chat":{"provider":"minimax","model":"MiniMax-M3"}}`,
		filepath.Join("user-settings", "sub_b.json"): `{"chat":{"provider":"codex"}}`,
		miniMaxQuotaFile: `{"accounts":[{"provider":"minimax","accountId":"mm-1","percent":12.5},{"provider":"codex","accountId":""}]}`,
		filepath.Join("usage", "usage-2026-11.jsonl"): `{"at":1,"chatId":"c","provider":"codex","costUsd":0.1234567890123}` + "\n" +
			`{"at":2,"chatId":"c","provider":"minimax","costUsd":1e-7}` + "\n",
	}
	for name, content := range files {
		path := filepath.Join(dataDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	db, err := sql.Open("sqlite", filepath.Join(dataDir, chat.DatabaseFile))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(chat.SchemaSQL); err != nil {
		t.Fatal(err)
	}
	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO chats(id,project_id,active_branch_id,title,last_message_at,meta_json,sessions_json) VALUES(?,?,?,?,?,?,?)`, []any{
			"chat-1", "p", "b-1", "t", 1,
			[]byte(`{"id":"chat-1","model":"MiniMax-M3","provider":"minimax","accountId":"mm-1","sessions":{"minimax":"thread-1","codex":"thread-2"},"selectedSkills":[{"name":"s","provider":"minimax"}]}`),
			[]byte(`{"[\"minimax\",\"mm-1\"]":"thread-1","[\"codex\",\"\"]":"thread-2"}`),
		}},
		{`INSERT INTO chats(id,project_id,active_branch_id,title,last_message_at,meta_json) VALUES(?,?,?,?,?,?)`, []any{
			"chat-2", "p", "b-2", "t", 1, []byte(`{"id":"chat-2","provider":"codex","model":"gpt"}`),
		}},
		{`INSERT INTO branches(id,chat_id) VALUES('b-1','chat-1'),('b-2','chat-2')`, nil},
	}
	events := []struct {
		seq             int
		payload, sender string
	}{
		{1, `{"type":"user","text":"say \"minimax\""}`, ""},
		{2, `{"type":"assistant","provider":"minimax","raw":{"provider":"minimax"}}`, `{"provider":"minimax","accountId":"mm-1"}`},
		{3, `{"type":"system","compaction":{"from":"minimax","to":"codex"}}`, ""},
	}
	for _, event := range events {
		var sender any
		if event.sender != "" {
			sender = event.sender
		}
		statements = append(statements, struct {
			query string
			args  []any
		}{`INSERT INTO events(branch_id,seq,t,event_type,turn_id,payload_json,turn_ordinal,turn_start_seq,turn_key,item_key,item_mode,item_start_seq,visible,sender_fields)
 VALUES('b-1',?,0,'x','t',?,1,1,'t','i',0,1,1,?)`, []any{event.seq, []byte(event.payload), sender}})
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement.query, statement.args...); err != nil {
			t.Fatalf("%s: %v", statement.query, err)
		}
	}

	homes := map[string]string{
		filepath.Join("one", "agent-home", "minimax", "sessions", "rollout.jsonl"): "thread",
		filepath.Join("two", "agent-home", "minimax", "sessions", "rollout.jsonl"): "old",
		filepath.Join("two", "agent-home", "withcodex", "minimax", "own"):          "kept",
		filepath.Join("three", "workspace", "file"):                                "no agent home",
	}
	for name, content := range homes {
		path := filepath.Join(projectsRoot, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// miniMaxSnapshot returns the files under the roots and the chats' rows, so a run
// that changes nothing can be told from one that does.
func miniMaxSnapshot(t *testing.T, dataDir, projectsRoot string) string {
	t.Helper()
	var b strings.Builder
	for _, root := range []string{dataDir, projectsRoot} {
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if strings.Contains(path, chat.DatabaseFile) || strings.HasSuffix(path, miniMaxConversationsLock) {
				return nil
			}
			b.WriteString(path)
			if !info.IsDir() {
				b.WriteString("=" + readMiniMaxFile(t, path))
			}
			b.WriteString("\n")
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	db := openMiniMaxTestDatabase(t, dataDir)
	defer db.Close()
	for _, query := range []string{
		`SELECT id || CAST(meta_json AS TEXT) || CAST(sessions_json AS TEXT) FROM chats ORDER BY id`,
		`SELECT seq || CAST(payload_json AS TEXT) || coalesce(sender_fields,'') FROM events ORDER BY seq`,
	} {
		rows, err := db.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var row string
			if err := rows.Scan(&row); err != nil {
				t.Fatal(err)
			}
			b.WriteString(row + "\n")
		}
		rows.Close()
	}
	return b.String()
}

func openMiniMaxTestDatabase(t *testing.T, dataDir string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dataDir, chat.DatabaseFile))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func readMiniMaxFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertMiniMaxJSON(t *testing.T, path, want string) {
	t.Helper()
	assertMiniMaxJSONText(t, path, readMiniMaxFile(t, path), want)
}

func assertMiniMaxJSONText(t *testing.T, name, got, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal([]byte(got), &gotValue); err != nil {
		t.Fatalf("%s: %v: %s", name, err, got)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("%s want: %v", name, err)
	}
	gotJSON, _ := json.Marshal(gotValue)
	wantJSON, _ := json.Marshal(wantValue)
	if !bytes.Equal(gotJSON, wantJSON) {
		t.Errorf("%s =\n%s\nwant\n%s", name, gotJSON, wantJSON)
	}
}
