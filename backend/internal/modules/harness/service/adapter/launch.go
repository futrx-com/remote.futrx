package adapter

import (
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// Run is what Launch and NewProtocol receive: the request, its first
// message, the options chosen for it, resolved against the manifest's
// OptionSet, the MCP servers Remote gives it, checked with
// MCPServers.Validate, and its compaction rules.
type Run struct {
	// ModelProvider pins a multi-provider CLI to the assigned vendor.
	ModelProvider string
	Request       service.RunRequest
	// Message is the first turn's full input, checked with
	// Message.Validate. Request.Prompt holds its text alone.
	Message    Message
	Options    Options
	MCPServers MCPServers
	// Compaction is the run's compaction rules; the adapter passes their
	// auto rules to its CLI.
	Compaction compaction.Rules
}

// LaunchSpec is how to start one process: what follows the binary, what the
// adapter adds to the environment, and the files placed before the start.
//
// The platform builds the rest of the environment itself: HOME, the home
// variable, the sign-in method's key and fixed variables, the variables
// secrets arrive in (secret options and MCP settings), the run's
// RuntimeEnv, and the removal of StripEnv. A spec may not set those.
type LaunchSpec struct {
	// Args follow Manifest().Install.Binary, or Program when set. A prompt
	// passed here must fit one argument; a larger one goes through the
	// Protocol on stdin.
	Args []string
	// Program, when set, starts in place of the binary, with Args, for a
	// CLI that must be started through a helper: such as `sh` with a script
	// that hands the binary, named in Args, a prompt it reads only from its
	// arguments but which is too large for one. It is a plain command name.
	Program string
	// Env adds NAME=value pairs.
	Env []string
	// Assets are files kept in place across runs, such as an instruction or
	// rule file the Args point to.
	Assets []provisioning.RuntimeAsset
	// TempFiles are written to LaunchContext.TempDir before the process
	// starts and removed with it after the run, such as instructions too
	// large for one argument.
	TempFiles []TempFile
}

// TempFile is one file of a run's temporary folder.
type TempFile struct {
	// Name is a plain file name inside LaunchContext.TempDir.
	Name    string
	Content []byte
}

// LaunchContext is where the platform will start the process. Launch reads
// it to build paths and arguments.
type LaunchContext struct {
	Scope Scope
	// WorkDir is the folder the process starts in, as the process sees it.
	WorkDir string
	// Home is the CLI home of this run, as the process sees it: the default
	// home or the saved account's isolated copy. The platform sets
	// Manifest().Home.EnvVar to it, except for the default home of a CLI
	// that keeps files beside it (Home.Beside).
	Home string
	// TempDir is this run's private folder, as the process sees it. The
	// platform creates it only when the spec has TempFiles.
	TempDir string
	// Method is the ID of the sign-in method the run uses, for CLIs that
	// need a flag or setting per method.
	Method string
	// AccountID is the saved account the run uses, or empty for the default
	// login.
	AccountID string
}

// Preparation is what a Preparer returns before a launch: the run Launch
// receives, such as with its model resolved, and files to place with the
// spec's Assets.
type Preparation struct {
	Run    Run
	Assets []provisioning.RuntimeAsset
}

// Validate returns service.ErrPromptTransportLimit when an argument is too
// large for one exec argument, ErrInvalidManifest when s sets a variable the
// platform owns for run or holds a malformed program, entry, asset, or
// temporary file, and nil otherwise.
func (s LaunchSpec) Validate(manifest Manifest, run Run) error {
	for index, arg := range s.Args {
		if len(arg) > maxArgumentBytes {
			return fmt.Errorf("%w: argument %d is %d bytes; send it through the protocol or a temporary file", service.ErrPromptTransportLimit, index, len(arg))
		}
	}
	var problems []string
	if s.Program != "" && (strings.ContainsAny(s.Program, " \t/") || strings.IndexByte(s.Program, 0) >= 0) {
		problems = append(problems, fmt.Sprintf("Program %q must be a plain command name", s.Program))
	}
	for index, arg := range s.Args {
		if strings.IndexByte(arg, 0) >= 0 {
			problems = append(problems, fmt.Sprintf("argument %d holds a NUL byte", index))
		}
	}
	reserved := manifest.reservedEnvironment()
	for _, name := range run.MCPServers.secretEnvironment() {
		reserved[name] = true
	}
	for _, entry := range s.Env {
		name, _, ok := strings.Cut(entry, "=")
		switch {
		case !ok || !environmentNamePattern.MatchString(name):
			problems = append(problems, fmt.Sprintf("Env entry %q is not NAME=value", entry))
		case reserved[name]:
			problems = append(problems, fmt.Sprintf("Env may not set %s; the platform owns it", name))
		}
	}
	for _, asset := range s.Assets {
		if err := asset.Validate(); err != nil {
			problems = append(problems, fmt.Sprintf("asset %q: %v", asset.Path, err))
		}
	}
	names := map[string]bool{}
	for _, file := range s.TempFiles {
		if !relativePath(file.Name) || strings.Contains(file.Name, "/") || names[file.Name] {
			problems = append(problems, fmt.Sprintf("temporary file %q must be a unique plain file name", file.Name))
		}
		names[file.Name] = true
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%w: launch spec: %s", ErrInvalidManifest, strings.Join(problems, "; "))
}
