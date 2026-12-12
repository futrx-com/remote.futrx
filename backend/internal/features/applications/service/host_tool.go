package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
)

// HostTool is an executable an application needs on the Remote host itself, next to
// the server process, rather than inside a container. Remote ships no tool of
// its own and keeps no package list: the application supplies the download and the
// checksum it must have, so installing Remote never pulls in a dependency only
// one optional application cares about, and a host that installs nothing keeps
// exactly the software it started with.
//
// The download is fetched over HTTPS and rejected unless it hashes to the
// declared SHA-256, so the application — not the network, and not a package mirror —
// decides what ends up on the host.
type HostTool struct {
	// Name is the executable's filename once installed. It is also how a
	// consumer looks the tool up, so it must be a plain name: no slashes.
	Name string `json:"name"`
	// Version is recorded in the install path, so upgrading an application installs
	// beside the old copy instead of overwriting a binary in use.
	Version string `json:"version"`
	// Downloads is keyed by host architecture as Go names it ("amd64",
	// "arm64"). A host whose architecture is absent cannot install the application.
	Downloads map[string]HostToolDownload `json:"downloads"`
	// VersionArgs runs the installed binary to prove it works before the
	// install is reported as successful. Defaults to ["version"].
	VersionArgs []string `json:"versionArgs,omitempty"`
}

// HostToolDownload is one architecture's artifact.
type HostToolDownload struct {
	// URL must be https. It is fetched verbatim; no mirror is substituted.
	URL string `json:"url"`
	// SHA256 is the hex digest of the bytes at URL, before decompression.
	SHA256 string `json:"sha256"`
	// Compression is "", "gzip" or "bzip2" — how the artifact wraps the single
	// executable. Archives holding more than one file are deliberately not
	// supported: one application, one binary, one checksum to read.
	Compression string `json:"compression,omitempty"`
}

// Validate reports whether a declaration is installable at all. The catalog
// calls it at load, so a malformed tool fails when the application is loaded
// rather than on the host of the first person who installs it.
func (tool HostTool) Validate() error {
	if err := ValidateHostToolName(tool.Name); err != nil {
		return err
	}
	if tool.Version == "" || strings.ContainsAny(tool.Version, `/\`) || tool.Version == "." || tool.Version == ".." {
		return fmt.Errorf("invalid version %q", tool.Version)
	}
	if len(tool.Downloads) == 0 {
		return fmt.Errorf("no downloads declared")
	}
	for arch, download := range tool.Downloads {
		if arch == "" || strings.ContainsAny(arch, `/\`) {
			return fmt.Errorf("invalid architecture %q", arch)
		}
		u, err := url.Parse(download.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return fmt.Errorf("%s download must be an https URL without credentials", arch)
		}
		if raw, err := hex.DecodeString(download.SHA256); err != nil || len(raw) != sha256.Size {
			return fmt.Errorf("%s download needs a hex sha256 digest", arch)
		}
		switch download.Compression {
		case "", "gzip", "bzip2":
		default:
			return fmt.Errorf("%s download has unsupported compression %q", arch, download.Compression)
		}
	}
	for _, arg := range tool.VersionCommand() {
		if strings.HasPrefix(arg, "-") && strings.ContainsAny(arg, " \t") {
			return fmt.Errorf("invalid version argument %q", arg)
		}
	}
	return nil
}

// VersionCommand returns the arguments that prove an installed copy runs:
// VersionArgs, or ["version"] when the application declares none.
func (tool HostTool) VersionCommand() []string {
	if len(tool.VersionArgs) > 0 {
		return tool.VersionArgs
	}
	return []string{"version"}
}

// ValidateHostToolName reports whether name can be a host tool's executable
// name: a plain, visible file name, never a path.
func ValidateHostToolName(name string) error {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return fmt.Errorf("invalid tool name %q", name)
	}
	return nil
}
