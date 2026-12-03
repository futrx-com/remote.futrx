package kimi

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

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
	p := &Provider{}
	marker := strings.Repeat("native context 🙂 ", 20000)
	input, _, err := p.HistoryInput(conversation.History{Records: []conversation.Record{{Kind: "handoff_context", Text: marker}}}, "next request")
	if err != nil {
		t.Fatal(err)
	}
	req := harness.RunRequest{Prompt: input, Cwd: dir, ResumeID: "receiver"}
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
	req harness.RunRequest,
	args []string,
	emit func(harness.Event),
) (*exec.Cmd, string, error) {
	target, binary, err := p.prepareCommand(ctx, req, emit)
	if err != nil {
		return nil, "", err
	}
	cmd := kimiPrintCommand(ctx, target, binary, req, args)
	return cmd, target.ContainerName(), nil
}
