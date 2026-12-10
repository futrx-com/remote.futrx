package kimi

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

func TestContextRejectionAfterResumeHintDoesNotCompleteTurn(t *testing.T) {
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
	p := &Provider{host: testHost(), accountAuthorizer: &runAccountAuthorizer{allowChecks: 2}}
	err := p.Run(context.Background(), service.RunRequest{Cwd: dir, Prompt: "continue", TrackInputAcceptance: true}, func(e service.Event) {
		if e.Type == service.EventRunCompleted {
			t.Error("failed turn emitted completion")
		}
	})
	if !errors.Is(err, service.ErrContextLimit) {
		t.Fatalf("expected native context rejection, got %v", err)
	}
}

func TestLargeNativeContextReachesKimiPrintWithoutOSArgument(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node unavailable")
	}
	dir := t.TempDir()
	entry := filepath.Join(dir, "entry.mjs")
	if err := os.WriteFile(entry, []byte(`process.stdout.write(JSON.stringify(process.argv.slice(2)))`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(entry, filepath.Join(dir, "kimi")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(entry, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	p := &Provider{host: testHost()}
	marker := strings.Repeat("native context 🙂 ", 20000)
	input, _, err := p.HistoryInput(conversation.History{Records: []conversation.Record{{Kind: "handoff_context", Text: marker}}}, "next request")
	if err != nil {
		t.Fatal(err)
	}
	req := service.RunRequest{Prompt: input, Cwd: dir, ResumeID: "receiver"}
	cmd, _, err := p.buildCmd(context.Background(), req, p.args(req), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range cmd.Args {
		if strings.Contains(arg, marker) {
			t.Fatal("history in OS argv")
		}
	}
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var args []string
	if err := json.Unmarshal(raw, &args); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(args, []string{"-p", input, "--output-format", "stream-json", "--session", "receiver"}) {
		t.Fatal("Kimi CLI input changed")
	}
}

func (p *Provider) buildCmd(
	ctx context.Context,
	req service.RunRequest,
	args []string,
	emit func(service.Event),
) (*exec.Cmd, string, error) {
	target, binary, err := p.prepareCommand(ctx, req, emit)
	if err != nil {
		return nil, "", err
	}
	cmd := kimiPrintCommand(ctx, target, binary, req, args)
	return cmd, target.ContainerName(), nil
}
