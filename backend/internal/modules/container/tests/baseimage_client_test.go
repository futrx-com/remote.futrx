package tests

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	lxdbaseimage "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/baseimage"
)

// baseimageRecordingRunner records every command's arguments and answers each
// with the same output and error.
type baseimageRecordingRunner struct {
	available bool
	output    string
	err       error
	calls     [][]string
}

func (r *baseimageRecordingRunner) Available() bool { return r.available }

func (r *baseimageRecordingRunner) Run(_ context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, slices.Clone(args))
	return r.output, r.err
}

func (r *baseimageRecordingRunner) RunStdin(ctx context.Context, _ io.Reader, args ...string) (string, error) {
	return r.Run(ctx, args...)
}

func TestBaseimageClientTranslatesImageOperations(t *testing.T) {
	tests := []struct {
		name     string
		invoke   func(*lxdbaseimage.Client) (string, error)
		wantArgs []string
	}{
		{
			name: "delete container",
			invoke: func(client *lxdbaseimage.Client) (string, error) {
				return client.DeleteContainer(context.Background(), "builder")
			},
			wantArgs: []string{"delete", "--force", "builder"},
		},
		{
			name: "launch container",
			invoke: func(client *lxdbaseimage.Client) (string, error) {
				return client.LaunchContainer(context.Background(), "ubuntu:24.04", "builder")
			},
			wantArgs: []string{"launch", "ubuntu:24.04", "builder"},
		},
		{
			name: "execute script",
			invoke: func(client *lxdbaseimage.Client) (string, error) {
				return client.ExecuteScript(context.Background(), "builder", "set -e\necho ready")
			},
			wantArgs: []string{"exec", "builder", "--", "bash", "-c", "set -e\necho ready"},
		},
		{
			name: "stop container",
			invoke: func(client *lxdbaseimage.Client) (string, error) {
				return client.StopContainer(context.Background(), "builder")
			},
			wantArgs: []string{"stop", "builder"},
		},
		{
			name: "publish image",
			invoke: func(client *lxdbaseimage.Client) (string, error) {
				return client.PublishImage(context.Background(), "builder", "remote-base", "base description", "abc123")
			},
			wantArgs: []string{"publish", "builder", "--alias", "remote-base", "--compression", "none", "description=base description", "recipe=abc123"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runnerErr := errors.New("exit 1")
			runner := &baseimageRecordingRunner{available: true, output: "command output", err: runnerErr}
			client := lxdbaseimage.NewClient(runner)

			if !client.Available() {
				t.Fatal("Available() = false, want true")
			}
			output, err := tt.invoke(client)
			if output != runner.output || !errors.Is(err, runnerErr) {
				t.Fatalf("operation = (%q, %v), want (%q, %v)", output, err, runner.output, runnerErr)
			}
			if len(runner.calls) != 1 || !slices.Equal(runner.calls[0], tt.wantArgs) {
				t.Fatalf("calls = %q, want [%q]", runner.calls, tt.wantArgs)
			}
		})
	}
}
