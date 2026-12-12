// migrate-minimax moves what Remote kept for the retired MiniMax harness,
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
//     old folder is left in place; delete it once the chats resume.
//
// Run it once on the host with the backend stopped, then start the backend:
//
//	migrate-minimax                     # uses $DATA_DIR
//	migrate-minimax -data-dir /opt/remote.futrx/data
//	migrate-minimax -dry-run            # report only, write nothing
//
// It is idempotent: a second run finds nothing to move.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// The retired harness's provider ID, the ID of the harness that replaced
// it, and the label of the accounts moved into it under a label already
// taken there.
const (
	oldProvider    = "minimax"
	newProvider    = "withcodex-minimax"
	movedLabelNote = " (MiniMax)"
)

func main() {
	defaultDataDir := os.Getenv("DATA_DIR")
	if defaultDataDir == "" {
		defaultDataDir = "/opt/remote.futrx/data"
	}
	dataDir := flag.String("data-dir", defaultDataDir, "Remote data directory (DATA_DIR)")
	projectsRoot := flag.String("projects-root", project.WorkspaceRoot, "folder holding each project's workspace and agent homes")
	dryRun := flag.Bool("dry-run", false, "report what would change without writing anything")
	flag.Parse()

	if err := run(*dataDir, *projectsRoot, *dryRun, os.Stdout); err != nil {
		log.Fatalf("migrate-minimax: %v", err)
	}
}

// step is one store's migration: it returns what it moved, or would move
// in a dry run, as a sentence, or "" when nothing was left to move.
type step struct {
	name string
	run  func(m migration) (string, error)
}

// migration is one run of the command.
type migration struct {
	dataDir      string
	projectsRoot string
	dryRun       bool
}

func run(dataDir, projectsRoot string, dryRun bool, out io.Writer) error {
	m := migration{dataDir: dataDir, projectsRoot: projectsRoot, dryRun: dryRun}
	unlock, err := m.lockConversations()
	if err != nil {
		return err
	}
	defer unlock()

	steps := []step{
		{"saved accounts", migration.accounts},
		{"legacy API key", migration.apiKey},
		{"permissions", migration.permissions},
		{"user settings", migration.userSettings},
		{"plan limits", migration.quota},
		{"usage ledger", migration.usage},
		{"chats", migration.conversations},
		{"agent homes", migration.agentHomes},
	}
	if dryRun {
		fmt.Fprintln(out, "dry run: nothing is written")
	}
	for _, step := range steps {
		summary, err := step.run(m)
		if err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
		if summary == "" {
			summary = "nothing to move"
		}
		fmt.Fprintf(out, "%s: %s\n", step.name, summary)
	}
	return nil
}

// verb returns past when the migration writes, and the conditional
// otherwise.
func (m migration) verb(past string) string {
	if m.dryRun {
		return "would be " + past
	}
	return past
}
