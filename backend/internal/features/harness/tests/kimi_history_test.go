package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

func TestKimiContextRejectionAfterResumeHintDoesNotCompleteTurn(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
echo '{"role":"meta","type":"session.resume_hint","session_id":"saved-session"}'
echo 'error: failed to run prompt: APIContextOverflowError: context window exceeded' >&2
exit 1
`
	if err := os.WriteFile(filepath.Join(dir, "kimi"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	p := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 2}})
	err := p.Run(context.Background(), service.RunRequest{Cwd: dir, Prompt: "continue", TrackInputAcceptance: true}, func(e service.Event) {
		if e.Type == service.EventRunCompleted {
			t.Error("failed turn emitted completion")
		}
	})
	if !errors.Is(err, service.ErrContextLimit) {
		t.Fatalf("expected native context rejection, got %v", err)
	}
}

// A native context larger than one OS argument may hold reaches kimi's print
// mode on stdin, and the pinned npm CLI still sees it as the -p argument.
func TestKimiLargeNativeContextReachesKimiPrintWithoutOSArgument(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node unavailable")
	}
	dir := t.TempDir()
	// The fake CLI records the arguments it sees and the operating system's
	// argv of its process, then ends the turn as kimi does.
	seen := filepath.Join(dir, "seen.json")
	entry := filepath.Join(dir, "entry.mjs")
	if err := os.WriteFile(entry, []byte(`import { readFileSync, writeFileSync } from "node:fs";
writeFileSync(`+strconv.Quote(seen)+`, JSON.stringify({
  args: process.argv.slice(2),
  argv: readFileSync("/proc/self/cmdline", "utf8"),
}));
console.log(JSON.stringify({ role: "meta", type: "session.resume_hint", session_id: "receiver" }));
`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(entry, filepath.Join(dir, "kimi")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(entry, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	p := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 2}})
	// Far beyond Linux's 128 KiB single-argument limit: starting any process
	// with it as one argument fails.
	marker := strings.Repeat("native context 🙂 ", 20000)
	history, ok := p.(service.HistoryInputAdapter)
	if !ok {
		t.Fatal("Kimi takes no history")
	}
	input, _, err := history.HistoryInput(conversation.History{Records: []conversation.Record{{Kind: "handoff_context", Text: marker}}}, "next request")
	if err != nil {
		t.Fatal(err)
	}
	req := service.RunRequest{Prompt: input, Cwd: dir, ResumeID: "receiver"}
	if err := p.Run(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	var cli struct {
		Args []string
		Argv string
	}
	if err := json.Unmarshal(raw, &cli); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cli.Argv, marker) {
		t.Fatal("history in OS argv")
	}
	if !slices.Equal(cli.Args, []string{"-p", input, "--output-format", "stream-json", "--session", "receiver"}) {
		t.Fatal("Kimi CLI input changed")
	}
}
