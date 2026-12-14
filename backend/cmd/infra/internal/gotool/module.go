package gotool

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Module is a Go module on disk, such as a checkout's backend/. Its commands
// run the go on PATH, which Toolchain.Ensure keeps at the pinned release.
type Module struct {
	// Dir is the module's root directory.
	Dir string
	// Runner starts go.
	Runner host.Runner
}

// BuildOptions shape `go build`. The zero value is a plain build.
type BuildOptions struct {
	// Trimpath removes file system paths from the binary.
	Trimpath bool
	// LDFlags are passed as -ldflags, such as "-s -w -X main.buildVersion=1.2.3".
	LDFlags string
	// Env holds extra KEY=VALUE entries for the build.
	Env []string
}

// NewModule returns the module at dir, built and run through r.
func NewModule(r host.Runner, dir string) Module {
	return Module{Dir: dir, Runner: r}
}

// Build compiles the package pkg (such as "./cmd/remote") into out, with the
// compiler's output streamed.
func (m Module) Build(ctx context.Context, pkg, out string, options BuildOptions) error {
	args := []string{"build"}
	if options.Trimpath {
		args = append(args, "-trimpath")
	}
	if options.LDFlags != "" {
		args = append(args, "-ldflags="+options.LDFlags)
	}
	args = append(args, "-o", out, pkg)
	return m.Runner.Run(ctx, host.Cmd("go", args...).In(m.Dir).WithEnv(options.Env...))
}

// Run compiles and runs the package pkg with args and extra KEY=VALUE env
// entries, with its output streamed.
func (m Module) Run(ctx context.Context, pkg string, args []string, env ...string) error {
	return m.Runner.Run(ctx, host.Cmd("go", append([]string{"run", pkg}, args...)...).In(m.Dir).WithEnv(env...))
}
