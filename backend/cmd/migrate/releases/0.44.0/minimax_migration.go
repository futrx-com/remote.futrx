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
// The release runner invokes this program while chat writes are paused.
import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// The retired harness's provider ID, the ID of the harness that replaced
// it, and the note added to the label of an account moved into it under a
// label already taken there.
const (
	miniMaxOldProvider    = "minimax"
	miniMaxNewProvider    = "withcodex-minimax"
	miniMaxMovedLabelNote = " (MiniMax)"
)

// Early 0.44.0 installations may already have completed the startup migration.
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

func main() {
	dryRun := flag.Bool("dry-run", false, "report changes without writing them")
	flag.Parse()
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		log.Fatal("DATA_DIR is required")
	}
	if err := migrateRelease(dataDir, project.WorkspaceRoot, *dryRun, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func migrateRelease(dataDir, projectsRoot string, dryRun bool, out io.Writer) error {
	if _, err := os.Stat(filepath.Join(dataDir, miniMaxReceipt)); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return runMiniMaxMigration(dataDir, projectsRoot, dryRun, out)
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
