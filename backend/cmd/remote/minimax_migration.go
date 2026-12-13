package main

// The one-time move of what Remote kept for the retired MiniMax harness,
// provider "minimax", to MiniMax (Codex), provider "withcodex-minimax",
// which replaced it with the same Codex CLI and the same MiniMax key:
//
//   - saved accounts (agent-accounts.json), merged into any MiniMax (Codex)
//     accounts already saved, and a legacy key (agent-api-keys.json);
//   - permissions on those accounts (permissions.json);
//   - each user's default chat agent (user-settings);
//   - the last plan-limit readings (agent-quota.json) and the usage ledger;
//   - chats: their agent, native sessions, selected skills, and events, so
//     a MiniMax chat continues as a MiniMax (Codex) chat;
//   - each project's MiniMax home, agent-home/minimax, copied to
//     agent-home/withcodex/minimax so Codex resumes the chats' threads. The
//     old folder is left in place.
//
// The server runs it once on start, before it opens the conversations, and
// records that it is done in miniMaxReceipt; `remote migrate-minimax`, with
// the server stopped, runs it again by hand, and `-dry-run` only reports.
// Every step is idempotent: a second run finds nothing to move.

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
)

// The retired harness's provider ID, the ID of the harness that replaced
// it, and the note added to the label of an account moved into it under a
// label already taken there.
const (
	miniMaxOldProvider    = "minimax"
	miniMaxNewProvider    = "withcodex-minimax"
	miniMaxMovedLabelNote = " (MiniMax)"
)

// miniMaxReceipt is the file in DATA_DIR that records the move as done, so
// later starts skip it.
const miniMaxReceipt = "migrations/minimax-to-withcodex"

// miniMaxMigration is one run of the move.
type miniMaxMigration struct {
	dataDir      string
	projectsRoot string
	dryRun       bool
}

// miniMaxStep is one store's part of the move: it returns what it moved,
// or would move in a dry run, as a sentence, or "" when nothing was left.
type miniMaxStep struct {
	name string
	run  func(m miniMaxMigration) (string, error)
}

// migrateLegacyMiniMaxOnStart runs the move once, before the server opens
// the conversations, unless miniMaxReceipt records it as done. A failure is
// logged and leaves no receipt, so the next start tries again; every step
// writes atomically, so a partial move resumes.
func migrateLegacyMiniMaxOnStart(dataDir, projectsRoot string) {
	receipt := filepath.Join(dataDir, miniMaxReceipt)
	if _, err := os.Stat(receipt); err == nil {
		return
	} else if !errors.Is(err, fs.ErrNotExist) {
		log.Printf("MiniMax migration: check %s: %v", receipt, err)
		return
	}
	var report strings.Builder
	if err := runMiniMaxMigration(dataDir, projectsRoot, false, &report); err != nil {
		log.Printf("MiniMax migration failed, retrying on the next start: %v", err)
		return
	}
	if moved := strings.TrimSpace(report.String()); moved != "" {
		log.Printf("MiniMax migration:\n%s", moved)
	}
	if err := os.MkdirAll(filepath.Dir(receipt), corestorage.DirMode); err != nil {
		log.Printf("MiniMax migration: record it as done: %v", err)
		return
	}
	stamp := []byte(time.Now().UTC().Format(time.RFC3339) + "\n" + report.String())
	if err := corestorage.ReplaceFile(receipt, stamp, corestorage.FileMode); err != nil {
		log.Printf("MiniMax migration: record it as done: %v", err)
	}
}

// runMiniMaxCommand runs `remote migrate-minimax [-dry-run]` with args, the
// arguments after the command, writing its report to out.
func runMiniMaxCommand(dataDir, projectsRoot string, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("migrate-minimax", flag.ContinueOnError)
	dryRun := flags.Bool("dry-run", false, "report what would change without writing anything")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dryRun {
		fmt.Fprintln(out, "dry run: nothing is written")
	}
	return runMiniMaxMigration(dataDir, projectsRoot, *dryRun, out)
}

// runMiniMaxMigration moves every store, writing one line per store that
// had something to move to out. It takes the conversations' lock unless
// dryRun, so it fails while another server runs.
func runMiniMaxMigration(dataDir, projectsRoot string, dryRun bool, out io.Writer) error {
	m := miniMaxMigration{dataDir: dataDir, projectsRoot: projectsRoot, dryRun: dryRun}
	unlock, err := m.lockConversations()
	if err != nil {
		return err
	}
	defer unlock()

	steps := []miniMaxStep{
		{"saved accounts", miniMaxMigration.accounts},
		{"legacy API key", miniMaxMigration.apiKey},
		{"permissions", miniMaxMigration.permissions},
		{"user settings", miniMaxMigration.userSettings},
		{"plan limits", miniMaxMigration.quota},
		{"usage ledger", miniMaxMigration.usage},
		{"chats", miniMaxMigration.conversations},
		{"agent homes", miniMaxMigration.agentHomes},
	}
	for _, step := range steps {
		summary, err := step.run(m)
		if err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
		if summary != "" {
			fmt.Fprintf(out, "%s: %s\n", step.name, summary)
		}
	}
	return nil
}

// verb returns past when the move writes, and the conditional otherwise.
func (m miniMaxMigration) verb(past string) string {
	if m.dryRun {
		return "would be " + past
	}
	return past
}
