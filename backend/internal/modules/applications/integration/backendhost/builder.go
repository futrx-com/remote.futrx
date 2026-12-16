package backendhost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// SourceCatalog exposes author source only to development tools.
type SourceCatalog interface {
	BackendSource(applicationID string) (fs.FS, bool)
}

// Builder turns an application's backend/ composition root and its host
// packages into an executable, caching the result by a fingerprint of
// everything that went into it.
//
// Embedded source stays portable across server architectures. Signed binary
// releases use the same cache directory without invoking the compiler.
// Compiling once per application build and caching by fingerprint keeps the cost off
// every install: a cold build takes seconds, a warm one is a stat.
type Builder struct {
	root    string
	goTool  string
	environ func() []string
	pins    modulePins
	locks   keyedLocks
	// shared holds the half of every fingerprint that no application can change.
	// It is read and hashed once per process rather than once per build.
	sharedOnce sync.Once
	shared     sharedInputs
	sharedErr  error
}

// sharedInputs are the build inputs that are the same for every application:
// the SDK source, its generated go.mod, and the Go version pinning it. The
// backend go.mod carries the application ID in its module path, so it is added
// to the per-application fingerprint in Build.
type sharedInputs struct {
	sdkFiles    []sourceFile
	sdkModule   string
	fingerprint string
}

// buildPlan is the immutable set of materialized inputs for one compile. It
// keeps the cache identity and the source/module bytes together while the
// builder moves them through the filesystem and toolchain boundary.
type buildPlan struct {
	applicationID string
	fingerprint   string
	binary        string
	backendFiles  []sourceFile
	sdkFiles      []sourceFile
	backendModule string
	sdkModule     string
	entry         string
}

// NewDevelopment compiles local author fixtures for SDK and validation tests.
func NewDevelopment(root string, catalog SourceCatalog, options Options) *Host {
	builder := NewBuilder(root, options.GoTool, options.Environ)
	return newHost(root, builder, options, func(ctx context.Context, id string) (string, error) {
		source, ok := catalog.BackendSource(id)
		if !ok {
			return "", fmt.Errorf("%w: %s ships no backend source", applications.ErrNoBackend, id)
		}
		return builder.Build(ctx, id, source)
	})
}

// sharedInputs reads and hashes the inputs every application builds
// against, once per process.
func (b *Builder) sharedInputs() (sharedInputs, error) {
	b.sharedOnce.Do(func() {
		sdk, err := collect(api.Source())
		if err != nil {
			b.sharedErr = fmt.Errorf("read backend sdk: %w", err)
			return
		}
		sdkModule := b.sdkModuleFile()
		b.shared = sharedInputs{
			sdkFiles:    sdk,
			sdkModule:   sdkModule,
			fingerprint: sharedFingerprintOf(sdk, sdkModule, b.pins.goVersion),
		}
	})
	return b.shared, b.sharedErr
}

// NewBuilder returns a builder that keeps its cache, generated modules, and
// build cache under root. environ returns the environment the Go tool
// inherits; nil inherits nothing.
func NewBuilder(root, goTool string, environ func() []string) *Builder {
	return &Builder{
		root:    root,
		goTool:  goTool,
		environ: environ,
		pins:    readModulePins(),
		locks:   newKeyedLocks(),
	}
}

// binaryDir holds compiled backends.
func (b *Builder) binaryDir() string { return filepath.Join(b.root, "bin") }

// buildDir holds the generated modules backends were compiled from.
func (b *Builder) buildDir() string { return filepath.Join(b.root, "build") }

// Build returns the path to a current binary for an application, compiling it if the
// cache does not already hold one. Concurrent calls for the same application build
// once; calls for different applications build in parallel.
func (b *Builder) Build(ctx context.Context, applicationID string, source fs.FS) (string, error) {
	shared, err := b.sharedInputs()
	if err != nil {
		return "", err
	}
	// Only the application's host backend tree is read here; backend/container
	// was already excluded by the catalog. The SDK behind it is the same tree
	// for every application and was hashed once.
	files, err := collect(source)
	if err != nil {
		return "", fmt.Errorf("read backend source: %w", err)
	}

	backendModule := b.backendModuleFile(applicationID)
	fingerprint := fingerprintWith(files, backendModule, shared.fingerprint)
	entry := backendEntry(source)
	binary := filepath.Join(b.binaryDir(), fmt.Sprintf("%s-%s", applicationID, fingerprint))
	plan := buildPlan{
		applicationID: applicationID,
		fingerprint:   fingerprint,
		binary:        binary,
		backendFiles:  files,
		sdkFiles:      shared.sdkFiles,
		backendModule: backendModule,
		sdkModule:     shared.sdkModule,
		entry:         entry,
	}

	unlock := b.locks.lock(applicationID)
	defer unlock()

	// Re-check inside the lock: the backend that waited here may have been
	// waiting for exactly this binary.
	if info, err := os.Stat(binary); err == nil && !info.IsDir() {
		return binary, nil
	}
	if err := b.compile(ctx, plan); err != nil {
		return "", err
	}
	b.pruneStale(applicationID, filepath.Base(binary))
	return binary, nil
}

// backendEntry selects the canonical root executable when root Go source is
// present. api/ remains a compatibility entry point for older uploaded apps.
func backendEntry(source fs.FS) string {
	entries, err := fs.ReadDir(source, ".")
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") &&
				!strings.HasSuffix(entry.Name(), "_test.go") {
				return "."
			}
		}
	}
	if info, err := fs.Stat(source, "api"); err == nil && info.IsDir() {
		return "./api"
	}
	return "."
}

// compile materializes a self-contained module and runs the Go toolchain over
// it. The build directory survives a failure so the generated source can be
// inspected, and is removed once it has produced a binary.
func (b *Builder) compile(ctx context.Context, plan buildPlan) error {
	service.ReportInstallProgress(ctx, "compiling", "Compiling the application backend")
	goTool, err := findGoTool(b.goTool)
	if err != nil {
		return err
	}
	// The application's lock is held for the whole compile, so an invocation that
	// never returns — a module fetch against a proxy that accepts the
	// connection and then goes quiet, say — would not just hang this launch but
	// every later launch of the same application behind it. Bounding the toolchain
	// bounds the lock.
	ctx, cancel := context.WithTimeout(ctx, applications.BackendBuildTimeout)
	defer cancel()
	work := filepath.Join(b.buildDir(), fmt.Sprintf("%s-%s", plan.applicationID, plan.fingerprint))
	if err := os.RemoveAll(work); err != nil {
		return fmt.Errorf("clear build directory: %w", err)
	}
	source := filepath.Join(work, "src")
	sdkRoot := filepath.Join(work, "sdk")

	if err := writeAll(source, plan.backendFiles); err != nil {
		return err
	}
	if err := writeAll(filepath.Join(sdkRoot, api.PackageDir), plan.sdkFiles); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(source, "go.mod"), []byte(plan.backendModule)); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(sdkRoot, "go.mod"), []byte(plan.sdkModule)); err != nil {
		return err
	}
	if err := os.MkdirAll(b.binaryDir(), 0o755); err != nil {
		return fmt.Errorf("create binary directory: %w", err)
	}

	// -trimpath keeps the fingerprint honest: without it the binary would
	// embed the build directory's name, which contains the fingerprint.
	//
	// -buildvcs=false because this tree is generated, never checked out: there
	// is no revision to stamp. Left on, the toolchain probes for a repository
	// anyway and fails the whole build on a host where that probe errors
	// instead of reporting "no repository" — which would make every backend
	// uninstallable for a reason that has nothing to do with the backend.
	arguments := []string{"build", "-v", "-trimpath", "-buildvcs=false", "-o", plan.binary + ".tmp", plan.entry}
	offlineOutput, offlineErr := runGo(ctx, goTool, source, goEnv(b.environ, b.root, true), arguments)
	if offlineErr != nil {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("compile backend %q: gave up after %s\n%s", plan.applicationID, applications.BackendBuildTimeout, strings.TrimSpace(offlineOutput))
			}
			return fmt.Errorf("compile backend %q: %w\n%s", plan.applicationID, ctx.Err(), strings.TrimSpace(offlineOutput))
		}
		// Falling back to the network covers the case the offline path cannot:
		// a backend that needs a module the server itself does not link, and a
		// module cache that has been pruned.
		service.ReportInstallProgress(ctx, "dependencies", "Downloading backend dependencies and compiling")
		output, err := runGo(ctx, goTool, source, goEnv(b.environ, b.root, false), arguments)
		if err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf(
					"compile backend %q: gave up after %s\n%s",
					plan.applicationID, applications.BackendBuildTimeout, strings.TrimSpace(output))
			}
			return fmt.Errorf(
				"compile backend %q:\n%s\n(offline attempt: %s)",
				plan.applicationID, strings.TrimSpace(output), strings.TrimSpace(offlineOutput))
		}
	}
	if err := os.Rename(plan.binary+".tmp", plan.binary); err != nil {
		return fmt.Errorf("install backend binary: %w", err)
	}
	if err := os.Chmod(plan.binary, 0o755); err != nil {
		return fmt.Errorf("mark backend binary executable: %w", err)
	}
	_ = os.RemoveAll(work)
	return nil
}

// runGo runs the Go tool in dir, copying its output to the install log.
func runGo(ctx context.Context, goTool, dir string, env, arguments []string) (string, error) {
	command := exec.CommandContext(ctx, goTool, arguments...)
	command.Dir = dir
	command.Env = env
	var output bytes.Buffer
	writer := io.MultiWriter(&output, service.InstallOutput(ctx))
	command.Stdout, command.Stderr = writer, writer
	err := command.Run()
	return output.String(), err
}

// pruneStale removes binaries this application left behind under other
// fingerprints, so editing a backend does not accumulate copies of it.
//
// A binary is named "<applicationID>-<fingerprint>", and an application id may itself
// contain a dash: matching on the "<applicationID>-" prefix alone would let application
// "s3" delete "s3-disk"'s current binary. Only the last segment is the
// fingerprint, so the name is split there and the head compared whole.
func (b *Builder) pruneStale(applicationID, keep string) error {
	entries, err := os.ReadDir(b.binaryDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == keep || !isBinaryOf(name, applicationID) {
			continue
		}
		if entry.Type().IsRegular() {
			if err := os.Remove(filepath.Join(b.binaryDir(), name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// isBinaryOf reports whether a file in the binary directory is a compiled copy
// of applicationID, under any fingerprint. It also matches the ".tmp" a failed
// compile can leave behind, which belongs to the same application and is equally
// stale.
func isBinaryOf(name, applicationID string) bool {
	stem := strings.TrimSuffix(name, ".tmp")
	dash := strings.LastIndexByte(stem, '-')
	if dash < 0 || stem[:dash] != applicationID {
		return false
	}
	// Legacy builds use 16 hex characters. Signed releases use full SHA-256.
	suffix := stem[dash+1:]
	if len(suffix) != 16 && len(suffix) != 2*sha256.Size {
		return false
	}
	_, err := hex.DecodeString(suffix)
	return err == nil
}

// backendModuleFile is the go.mod compiled for an application's backend. Its
// module path matches the application's location in the catalog module so
// imports between the composition root and child host packages resolve both in this checkout
// and in the generated build directory. The SDK keeps its canonical import
// path through the replace below.
func (b *Builder) backendModuleFile(applicationID string) string {
	return fmt.Sprintf(`// Generated by the remote.futrx backend host. Do not edit.
module futrx.local/catalog/applications/%s/backend

go %s

require (
	%s v0.0.0
	%s %s
)

require (
%s)

replace %s => ../sdk
`,
		applicationID,
		b.pins.goVersion,
		api.ModulePath,
		applications.GoPluginModule, b.pins.require(applications.GoPluginModule, applications.GoPluginFallbackVersion),
		b.pins.indirectBlock(api.ModulePath, applications.GoPluginModule),
		api.ModulePath,
	)
}

// sdkModuleFile is the go.mod of the materialized SDK. It carries the same
// pins so the two modules agree without a workspace file.
func (b *Builder) sdkModuleFile() string {
	return fmt.Sprintf(`// Generated by the remote.futrx backend host. Do not edit.
module %s

go %s

require %s %s

require (
%s)
`,
		api.ModulePath,
		b.pins.goVersion,
		applications.GoPluginModule, b.pins.require(applications.GoPluginModule, applications.GoPluginFallbackVersion),
		b.pins.indirectBlock(api.ModulePath, applications.GoPluginModule),
	)
}

// materialize replaces any stale or damaged executable atomically. The cache
// never supplies the bytes for a new launch of a precompiled release.
func (b *Builder) materialize(id string, data []byte) (string, error) {
	unlock := b.locks.lock(id)
	defer unlock()
	if err := os.MkdirAll(b.binaryDir(), 0700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%x", id, sha256.Sum256(data))
	binary := filepath.Join(b.binaryDir(), name)
	if err := corestorage.ReplaceFile(binary, data, 0700); err != nil {
		return "", err
	}
	b.pruneStale(id, name)
	return binary, nil
}
