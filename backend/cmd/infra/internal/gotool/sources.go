package gotool

import (
	"context"
	"encoding/json"
	"strings"
)

// Sources are where a Go release can be downloaded, in the order they are
// tried: Google's official hosts, then the archives GitHub Actions maintains
// for its runners, so a server whose network blocks Google's hosts still
// installs automatically through GitHub, which it must reach anyway.
type Sources struct {
	// Official are base URLs the archive name is appended to.
	Official []string
	// Manifest is the actions/go-versions manifest listing GitHub-hosted
	// archives.
	Manifest string
}

// manifestRelease is one Go release in the actions/go-versions manifest.
type manifestRelease struct {
	// Version is the release, such as "1.25.13".
	Version string `json:"version"`
	// Files are its per-platform archives.
	Files []manifestFile `json:"files"`
}

// manifestFile is one archive of a manifest release.
type manifestFile struct {
	// Platform is the operating system, such as "linux".
	Platform string `json:"platform"`
	// Arch is the actions architecture, such as "x64".
	Arch string `json:"arch"`
	// DownloadURL is where the archive is.
	DownloadURL string `json:"download_url"`
}

// DefaultSources are the production download locations. The direct
// dl.google.com host comes first: go.dev normally redirects there, but some
// fresh-server networks have returned a transient 404 for the redirect.
func DefaultSources() Sources {
	return Sources{
		Official: []string{"https://dl.google.com/go/", "https://go.dev/dl/"},
		Manifest: "https://raw.githubusercontent.com/actions/go-versions/main/versions-manifest.json",
	}
}

// OfficialURLs returns the official archive URLs of version for the Go
// architecture goArch, in the order to try them.
func (s Sources) OfficialURLs(version, goArch string) []string {
	name := "go" + version + ".linux-" + goArch + ".tar.gz"
	urls := make([]string, 0, len(s.Official))
	for _, base := range s.Official {
		urls = append(urls, strings.TrimSuffix(base, "/")+"/"+name)
	}
	return urls
}

// GitHubURL returns the GitHub-hosted archive of version for goArch, or ""
// when the manifest is unreachable or lists none.
func (s Sources) GitHubURL(ctx context.Context, d downloader, version, goArch string) string {
	arch, ok := actionsArch(goArch)
	if !ok || s.Manifest == "" {
		return ""
	}
	body, err := d.bytes(ctx, s.Manifest)
	if err != nil {
		return ""
	}
	var releases []manifestRelease
	if json.Unmarshal(body, &releases) != nil {
		return ""
	}
	for _, release := range releases {
		if release.Version != version {
			continue
		}
		for _, file := range release.Files {
			if file.Platform == "linux" && file.Arch == arch && file.DownloadURL != "" {
				return file.DownloadURL
			}
		}
	}
	return ""
}
