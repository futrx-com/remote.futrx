package main

import (
	"context"
	"os"
	"path/filepath"
	"syscall"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/gotool"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
)

// handoff selects the release an install or update converges and, when that
// moves the checkout to other code, replaces this process with the selected
// release's own remote-infra: it installs that release's Go pin, builds its
// backend/remote-infra, and execs it with the same options plus --selected.
// Install and update share this one mechanism, so a release always converges
// the host with its own code.
//
// CROSS-RELEASE CONTRACT: an older remote-infra execs a newer one here.
// `remote-infra install --selected` and `remote-infra update --selected`
// must keep accepting every flag earlier releases pass (installOptions.args
// and updateOptions.args render them); add flags, never remove or rename
// them.
type handoff struct {
	// checkout is the installed checkout selection moves.
	checkout release.Checkout
	// installDir is the checkout's directory.
	installDir string
	// runner builds the selected release's remote-infra.
	runner host.Runner
	// console prints progress.
	console host.Console
	// toolchain installs the selected release's Go pin.
	toolchain goInstaller
	// exec replaces the process; syscall.Exec outside tests.
	exec func(path string, argv []string, env []string) error
}

// goInstaller installs an exact Go release. gotool.Toolchain implements it.
type goInstaller interface {
	// Ensure makes the go on PATH run version.
	Ensure(ctx context.Context, version string) error
}

// selectedCommand is a subcommand that can rerun itself on the selected
// release.
type selectedCommand interface {
	// selectedArgs returns the subcommand and its options for the selected
	// release, including --selected and ref.
	selectedArgs(ref string) []string
	// handoffEnv returns KEY=VALUE entries the rerun needs beyond this
	// process's environment, such as a secret this process removed from it.
	handoffEnv() []string
}

// newHandoff returns the hand-off for the checkout at installDir.
func newHandoff(r host.Runner, console host.Console, installDir string) handoff {
	return handoff{
		checkout:   release.Checkout{Repo: git.Open(r, installDir)},
		installDir: installDir,
		runner:     r,
		console:    console,
		toolchain:  gotool.NewToolchain(r, console),
		exec:       syscall.Exec,
	}
}

// SelectRelease moves the checkout to requested (or the latest release) and
// returns the selection. When the checkout moved, it hands over to the
// selected release instead and returns only if that fails.
func (h handoff) SelectRelease(ctx context.Context, requested string, command selectedCommand) (release.Selection, error) {
	selection, err := h.checkout.Select(ctx, requested)
	if err != nil {
		return selection, err
	}
	h.console.Step("Selected checkout at %s (ref: %s)", h.installDir, selection.Ref)
	if !selection.Moved {
		return selection, nil
	}
	return selection, h.handOver(ctx, selection.Ref, command)
}

// handOver builds the checked-out release's remote-infra with its own Go pin
// and replaces this process with it.
func (h handoff) handOver(ctx context.Context, ref string, command selectedCommand) error {
	h.console.Step("Handing over to remote-infra from %s", ref)
	versions, err := gotool.CheckoutVersions(h.installDir)
	if err != nil {
		return err
	}
	goVersion, err := versions.Go()
	if err != nil {
		return err
	}
	if err := h.toolchain.Ensure(ctx, goVersion); err != nil {
		return err
	}
	binary, err := h.build(ctx)
	if err != nil {
		return err
	}
	argv := append([]string{binary}, command.selectedArgs(ref)...)
	return h.exec(binary, argv, append(os.Environ(), command.handoffEnv()...))
}

// build compiles the checkout's remote-infra beside the backend, where the
// systemd units run it, replacing the previous binary with a rename so a
// running copy is never written in place.
func (h handoff) build(ctx context.Context) (string, error) {
	binary := filepath.Join(h.installDir, infraBinary)
	staging, err := os.MkdirTemp(filepath.Dir(binary), ".remote-infra.")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)
	staged := filepath.Join(staging, filepath.Base(binary))
	module := gotool.NewModule(h.runner, filepath.Join(h.installDir, "backend"))
	if err := module.Build(ctx, "./cmd/infra", staged, gotool.BuildOptions{Trimpath: true}); err != nil {
		return "", err
	}
	return binary, os.Rename(staged, binary)
}
