package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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
// the host with its own code. A release that predates remote-infra (a
// rollback to 0.47.0 or earlier) is converged by its own infra/update.sh
// instead, or refused by install (handOverToShell).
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

// shellHandoff runs a selected release that predates remote-infra through
// its own shell entry point, the way that release converged a host.
type shellHandoff struct {
	// script is the entry point, relative to the checkout.
	script string
	// role names the entry point in progress output.
	role string
	// args are the entry point's arguments.
	args []string
	// env are KEY=VALUE entries that replace any inherited value.
	env []string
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
	// legacyHandoff returns how a selected release that predates
	// remote-infra converges through its own shell entry point, or an error
	// when the subcommand refuses such a release.
	legacyHandoff(selection release.Selection) (shellHandoff, error)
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
// selected release instead and returns only if that fails. A release that
// predates remote-infra has no remote-infra to build: it is handed to its own
// shell entry point when command can be (handOverToShell), and refused before
// the checkout moves otherwise.
func (h handoff) SelectRelease(ctx context.Context, requested string, command selectedCommand) (release.Selection, error) {
	selection, err := h.checkout.Resolve(ctx, requested)
	if err != nil {
		return selection, err
	}
	if selection.Legacy {
		return selection, h.handOverToShell(ctx, selection, command)
	}
	if selection, err = h.checkout.MoveTo(ctx, selection); err != nil {
		return selection, err
	}
	h.console.Step("Selected checkout at %s (ref: %s)", h.installDir, selection.Ref)
	if !selection.Moved {
		return selection, nil
	}
	return selection, h.handOver(ctx, selection.Ref, command)
}

// handOverToShell moves the checkout to a release that predates remote-infra
// and replaces this process with that release's own shell entry point. When
// command refuses such a release, it returns the refusal with the checkout
// unmoved.
func (h handoff) handOverToShell(ctx context.Context, selection release.Selection, command selectedCommand) error {
	shell, err := command.legacyHandoff(selection)
	if err != nil {
		return err
	}
	bash, err := h.runner.LookPath("bash")
	if err != nil {
		return err
	}
	if _, err := h.checkout.MoveTo(ctx, selection); err != nil {
		return err
	}
	h.console.Step("%s predates remote-infra; handing over to its %s", selection.Ref, shell.role)
	argv := append([]string{bash, filepath.Join(h.installDir, shell.script)}, shell.args...)
	return h.exec(bash, argv, replaceEnv(os.Environ(), shell.env))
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

// replaceEnv returns environ with each KEY=VALUE of entries set, replacing
// any inherited value of KEY.
func replaceEnv(environ, entries []string) []string {
	replaced := make(map[string]bool, len(entries))
	for _, entry := range entries {
		key, _, _ := strings.Cut(entry, "=")
		replaced[key] = true
	}
	result := make([]string, 0, len(environ)+len(entries))
	for _, entry := range environ {
		if key, _, _ := strings.Cut(entry, "="); !replaced[key] {
			result = append(result, entry)
		}
	}
	return append(result, entries...)
}
