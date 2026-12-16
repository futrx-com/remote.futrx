package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/gotool"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// builder builds the frontend and backend of a checkout.
type builder struct {
	// runner runs npm and go.
	runner host.Runner
	// console receives the trimmed build output.
	console host.Console
}

// Frontend installs the frontend's dependencies and builds it into
// backend/public. Only the last few lines of npm install are shown, and of
// the build when buildTail is positive, as the shell steps did with tail.
func (b builder) Frontend(ctx context.Context, checkout string, buildTail int) error {
	dir := filepath.Join(checkout, "frontend")
	out, err := b.runner.Output(ctx, host.Cmd("npm", "install", "--silent", "--no-audit", "--no-fund").In(dir))
	b.console.Printf("%s", lastLines(out, 3))
	if err != nil {
		return err
	}
	build := host.Cmd("npm", "run", "build").In(dir)
	if buildTail <= 0 {
		return b.runner.Run(ctx, build)
	}
	out, err = b.runner.Output(ctx, build)
	b.console.Printf("%s", lastLines(out, buildTail))
	return err
}

// Backend builds cmd/remote stamped with version into output.
func (b builder) Backend(ctx context.Context, checkout, version, output string) error {
	return gotool.NewModule(b.runner, filepath.Join(checkout, "backend")).Build(ctx, "./cmd/remote", output,
		gotool.BuildOptions{Trimpath: true, LDFlags: "-s -w -X main.buildVersion=" + version})
}

// installExecutable replaces dst with a 0755 copy of src through a temporary
// file and a rename, so a running binary is never written in place.
func installExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	temporary, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".install.*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if _, err := io.Copy(temporary, in); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Chmod(0o755); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, dst); err != nil {
		return fmt.Errorf("install %s: %w", dst, err)
	}
	return nil
}

// copyPreserving copies src to dst keeping its mode and modification time,
// like cp -p.
func copyPreserving(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Chmod(dst, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

// lastLines returns the last n lines of output, each newline-terminated.
func lastLines(output string, n int) string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return ""
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n") + "\n"
}
