// Package gotool installs and runs the Go toolchain a checkout pins. It is the
// Go port of infra/lib/go-toolchain.sh, which the shell entry points still use
// before any Go exists: when an update selects a release with a different
// GO_VERSION, Toolchain installs that pin before the release's own
// remote-infra is built. Module runs `go build` and `go run` in a checkout,
// and Versions reads the checkout's infra/versions.env.
package gotool

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Toolchain installs an exact Go release from its official tarball into
// Root/go, with go and gofmt linked into Root/bin. A host whose go on PATH
// already runs the release is left untouched.
type Toolchain struct {
	// Root holds go/ and bin/; /usr/local in production.
	Root string
	// Runner starts dpkg and go.
	Runner host.Runner
	// Console receives progress.
	Console host.Console
	// Sources are where releases are downloaded from.
	Sources Sources
	// Client sends the downloads; nil uses a client with curl's timeouts.
	Client *http.Client
	// RetryDelay separates download attempts.
	RetryDelay time.Duration
	// rename moves files; nil uses os.Rename. Tests make it fail.
	rename func(oldPath, newPath string) error
}

// DefaultRoot is where the toolchain is installed.
const DefaultRoot = "/usr/local"

// versionPattern finds the release in `go version` output.
var versionPattern = regexp.MustCompile(`go[0-9]+(\.[0-9]+)+`)

// NewToolchain returns a Toolchain for /usr/local and the official sources.
func NewToolchain(r host.Runner, console host.Console) Toolchain {
	return Toolchain{Root: DefaultRoot, Runner: r, Console: console, Sources: DefaultSources(), RetryDelay: retryDelay}
}

// Ensure makes the go on PATH run release want, downloading and installing it
// when it does not. A failed download or install leaves the previous
// toolchain in place.
func (t Toolchain) Ensure(ctx context.Context, want string) error {
	current := ""
	binary, err := t.Runner.LookPath("go")
	if err == nil {
		current = t.Version(ctx, binary)
	}
	if current == want {
		t.Console.OK("%s", t.versionLine(ctx, binary))
		return nil
	}
	if current == "" {
		current = "missing"
	}
	t.Console.Step("Installing Go %s (was %s)", want, current)

	debianArch := t.debianArch(ctx)
	goArch, ok := GoArch(debianArch)
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnsupportedArchitecture, debianArch)
	}
	tree := t.layout(ctx)
	stage, err := tree.prepare()
	if err != nil {
		return err
	}
	downloaded, source, tried, err := t.download(ctx, want, goArch)
	if err != nil {
		os.RemoveAll(stage)
		return fmt.Errorf("%w %s for Debian %s (Go %s).\nTried: %s", ErrDownloadFailed, want, debianArch, goArch, strings.Join(tried, " "))
	}
	if err := tree.stage(downloaded, stage, source, want); err != nil {
		return err
	}
	if err := tree.install(stage, want); err != nil {
		return err
	}
	if err := tree.link(); err != nil {
		return err
	}
	if _, err := t.Runner.Output(ctx, host.Cmd("dpkg", "-s", "golang-go")); err == nil {
		t.Console.Warn("distro golang-go remains installed but is shadowed by %s", tree.dir())
	}
	t.Console.OK("%s", t.versionLine(ctx, filepath.Join(tree.dir(), "bin", "go")))
	return nil
}

// Version returns the release the go binary runs, such as "1.25.13", or ""
// when it is missing or does not run.
func (t Toolchain) Version(ctx context.Context, binary string) string {
	if !executable(binary) {
		return ""
	}
	out, err := t.Runner.Output(ctx, host.Cmd(binary, "version"))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(versionPattern.FindString(out), "go")
}

// download fetches release want for goArch into a temporary archive: the
// official sources first, then the GitHub-hosted archive. It returns the
// archive, the URL it came from, and every URL tried.
func (t Toolchain) download(ctx context.Context, want, goArch string) (archive, string, []string, error) {
	file, err := os.CreateTemp("", "remote-go-*.tgz")
	if err != nil {
		return archive{}, "", nil, err
	}
	file.Close()
	downloaded := archive{path: file.Name()}
	fetch := newDownloader(t.Client, t.RetryDelay)

	tried := t.Sources.OfficialURLs(want, goArch)
	for _, url := range tried {
		switch err := t.fetch(ctx, fetch, url, downloaded); {
		case err == nil:
			return downloaded, url, tried, nil
		case errors.Is(err, errInvalidArchive):
			t.Console.Warn("Downloaded an invalid Go archive from %s; trying the next official source.", url)
		default:
			t.Console.Warn("Go download failed from %s; trying the next official source.", url)
		}
	}

	github := t.Sources.GitHubURL(ctx, fetch, want, goArch)
	if github == "" {
		t.Console.Warn("No GitHub-hosted Go %s archive is available for %s.", want, goArch)
	} else {
		tried = append(tried, github)
		switch err := t.fetch(ctx, fetch, github, downloaded); {
		case err == nil:
			return downloaded, github, tried, nil
		case errors.Is(err, errInvalidArchive):
			t.Console.Warn("Downloaded an invalid Go archive from GitHub.")
		default:
			t.Console.Warn("Go download failed from GitHub.")
		}
	}
	os.Remove(downloaded.path)
	return archive{}, "", tried, ErrDownloadFailed
}

// fetch downloads url into target and checks it is a readable archive.
func (t Toolchain) fetch(ctx context.Context, fetch downloader, url string, target archive) error {
	if err := fetch.toFile(ctx, url, target.path); err != nil {
		return err
	}
	if !target.valid() {
		return errInvalidArchive
	}
	return nil
}

// debianArch returns `dpkg --print-architecture`, or "" when dpkg fails.
func (t Toolchain) debianArch(ctx context.Context) string {
	out, err := t.Runner.Output(ctx, host.Cmd("dpkg", "--print-architecture"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// layout is the installation under Root.
func (t Toolchain) layout(ctx context.Context) layout {
	rename := t.rename
	if rename == nil {
		rename = os.Rename
	}
	root := t.Root
	if root == "" {
		root = DefaultRoot
	}
	return layout{
		root:    root,
		version: func(binary string) string { return t.Version(ctx, binary) },
		rename:  rename,
	}
}

// versionLine returns the binary's `go version` line for the summary.
func (t Toolchain) versionLine(ctx context.Context, binary string) string {
	out, _ := t.Runner.Output(ctx, host.Cmd(binary, "version"))
	return strings.TrimSpace(out)
}
