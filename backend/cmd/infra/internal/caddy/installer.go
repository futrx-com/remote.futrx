// Package caddy installs Caddy from its verified official release and keeps
// the live Caddyfile in step with the rendered one.
package caddy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/apt"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Installer installs the official Debian package from the latest stable Caddy
// GitHub release. The release's published SHA-512 checksum and the package's
// own metadata are checked before APT installs anything.
type Installer struct {
	// Runner starts dpkg, dpkg-deb and caddy.
	Runner host.Runner
	// Console receives progress.
	Console host.Console
	// APT installs the verified package.
	APT apt.APT
	// Client looks up the latest release and downloads its assets.
	Client *http.Client
	// LatestRelease is the URL that redirects to the latest Caddy release.
	LatestRelease string
	// DownloadBase is the URL release assets live under, before the tag.
	DownloadBase string
	// Retries is how many times a failed download is retried, like curl --retry.
	Retries int
	// RetryDelay is the wait before each retry.
	RetryDelay time.Duration
}

// download is one fetched URL.
type download struct {
	// body is the response body.
	body []byte
	// path is the URL path that answered, after any redirects.
	path string
}

const (
	// latestRelease redirects to the page of Caddy's latest release. The GitHub
	// API is avoided: it allows 60 anonymous requests an hour per IP address,
	// which servers behind a shared address run out of.
	latestRelease = "https://github.com/caddyserver/caddy/releases/latest"
	// downloadBase is where Caddy's release assets are published.
	downloadBase = "https://github.com/caddyserver/caddy/releases/download"
	// connectTimeout bounds connecting to GitHub, like curl --connect-timeout 15.
	connectTimeout = 15 * time.Second
	// metadataTimeout bounds the release lookup, like curl --max-time 60.
	metadataTimeout = 60 * time.Second
	// assetTimeout bounds each asset download, like curl --max-time 120.
	assetTimeout = 120 * time.Second
)

var (
	// stableTag matches a stable release tag; prereleases are refused.
	stableTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	// sha512Hex matches one SHA-512 checksum in hexadecimal.
	sha512Hex = regexp.MustCompile(`^[[:xdigit:]]{128}$`)
	// releaseArchitectures maps Debian architectures to Caddy's asset names.
	releaseArchitectures = map[string]string{
		"amd64": "amd64", "arm64": "arm64", "riscv64": "riscv64", "s390x": "s390x",
		"armhf": "armv7", "armel": "armv5", "ppc64el": "ppc64le",
	}
)

// NewInstaller returns an Installer for the official GitHub release.
func NewInstaller(r host.Runner, console host.Console, a apt.APT) Installer {
	return Installer{
		Runner:        r,
		Console:       console,
		APT:           a,
		Client:        &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: connectTimeout, DialContext: (&net.Dialer{Timeout: connectTimeout}).DialContext}},
		LatestRelease: latestRelease,
		DownloadBase:  downloadBase,
		Retries:       3,
		RetryDelay:    time.Second,
	}
}

// Install downloads, verifies, and installs the latest stable Caddy package,
// then checks that the installed binary reports the verified version.
func (i Installer) Install(ctx context.Context) error {
	debArch, err := i.Runner.Output(ctx, host.Cmd("dpkg", "--print-architecture"))
	if err != nil {
		return err
	}
	debArch = strings.TrimSpace(debArch)
	releaseArch, ok := releaseArchitectures[debArch]
	if !ok {
		return fmt.Errorf("Unsupported Caddy package architecture: %s", debArch)
	}

	tag, err := i.latestTag(ctx)
	if err != nil {
		return err
	}
	if !stableTag.MatchString(tag) {
		return errors.New("The official Caddy release did not identify a stable version.")
	}
	version := strings.TrimPrefix(tag, "v")
	filename := fmt.Sprintf("caddy_%s_linux_%s.deb", version, releaseArch)

	workDir, err := os.MkdirTemp("", "caddy.")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)

	releaseURL := i.DownloadBase + "/" + tag
	checksums, err := i.fetch(ctx, releaseURL+"/caddy_"+version+"_checksums.txt", assetTimeout)
	if err != nil {
		return err
	}
	packageData, err := i.fetch(ctx, releaseURL+"/"+filename, assetTimeout)
	if err != nil {
		return err
	}
	packagePath := filepath.Join(workDir, filename)
	if err := os.WriteFile(packagePath, packageData.body, 0o644); err != nil {
		return err
	}

	checksum, ok := publishedChecksum(checksums.body, filename)
	if !ok {
		return errors.New("The official Caddy release checksum is missing or ambiguous.")
	}
	sum := sha512.Sum512(packageData.body)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), checksum) {
		return errors.New("Caddy package checksum verification failed; refusing to install it.")
	}
	if i.field(ctx, packagePath, "Package") != "caddy" ||
		i.field(ctx, packagePath, "Version") != version ||
		i.field(ctx, packagePath, "Architecture") != debArch {
		return errors.New("The verified Caddy package has unexpected package metadata.")
	}

	// The artifact is public and verified. Let APT's sandbox read the local file.
	if err := os.Chmod(workDir, 0o755); err != nil {
		return err
	}
	if err := i.APT.Get(ctx, "install", "-y", "-qq", packagePath); err != nil {
		return err
	}
	installed, _ := i.Runner.Output(ctx, host.Cmd("caddy", "version"))
	if fields := strings.Fields(installed); len(fields) == 0 || fields[0] != tag {
		return errors.New("The installed Caddy version does not match the verified release.")
	}
	return nil
}

// latestTag reads the latest release's tag, such as v2.11.7, from the release
// page GitHub redirects to. Install refuses anything but a stable tag.
func (i Installer) latestTag(ctx context.Context) (string, error) {
	page, err := i.fetch(ctx, i.LatestRelease, metadataTimeout)
	if err != nil {
		return "", err
	}
	return path.Base(page.path), nil
}

// fetch downloads url within timeout, retrying transient failures.
func (i Installer) fetch(ctx context.Context, url string, timeout time.Duration) (download, error) {
	var lastErr error
	for attempt := 0; attempt <= i.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return download{}, ctx.Err()
			case <-time.After(i.RetryDelay):
			}
		}
		fetched, retry, err := i.fetchOnce(ctx, url, timeout)
		if err == nil {
			return fetched, nil
		}
		lastErr = err
		if !retry {
			break
		}
	}
	return download{}, lastErr
}

// fetchOnce makes one download attempt and reports whether a failure is
// transient, using curl's --retry rules: transport errors, timeouts, 408,
// 429 and 5xx answers.
func (i Installer) fetchOnce(ctx context.Context, url string, timeout time.Duration) (download, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return download{}, false, err
	}
	client := i.Client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return download{}, true, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		transient := response.StatusCode == http.StatusRequestTimeout ||
			response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500
		return download{}, transient, fmt.Errorf("download %s: %s", url, response.Status)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return download{}, true, err
	}
	return download{body: body, path: response.Request.URL.Path}, false, nil
}

// field reads one control field of a .deb, or "" when dpkg-deb fails.
func (i Installer) field(ctx context.Context, packagePath, name string) string {
	out, err := i.Runner.Output(ctx, host.Cmd("dpkg-deb", "--field", packagePath, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// publishedChecksum returns the checksum listed for filename, refusing a
// missing, malformed, or repeated entry.
func publishedChecksum(checksums []byte, filename string) (string, bool) {
	var found []string
	scanner := bufio.NewScanner(bytes.NewReader(checksums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[1] == filename {
			found = append(found, fields[0])
		}
	}
	if len(found) != 1 || !sha512Hex.MatchString(found[0]) {
		return "", false
	}
	return found[0], true
}
