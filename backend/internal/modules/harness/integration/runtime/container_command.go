package runtime

import (
	"context"
	"os/exec"
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// ContainerCommandSpec is the provider-owned portion of one lxc exec command.
// The builder preserves environment precedence while keeping provider CLI
// syntax in the adapter that understands it.
type ContainerCommandSpec struct {
	ContainerName      string
	WorkingDirectory   string
	PrefixEnvironment  []string
	Secrets            []service.ProjectSecret
	ExcludedSecrets    []string
	SuffixEnvironment  []string
	RuntimeEnvironment map[string]string
	Binary             string
	Arguments          []string
}

// BuildContainerCommand constructs, but does not start, an lxc exec command.
// Runtime keys mask same-named project secrets before invalid runtime names
// are discarded, preserving the backend-issued environment's precedence.
//
// The container's own environment has the project's secrets too. An excluded
// one that is protected is therefore removed, unless the command sets the
// variable itself: the CLI would sign in with its placeholder instead of the
// account.
func BuildContainerCommand(ctx context.Context, spec ContainerCommandSpec) *exec.Cmd {
	workingDirectory := spec.WorkingDirectory
	if workingDirectory == "" {
		workingDirectory = service.ProjectWorkspacePath
	}
	args := []string{"exec", "--cwd", workingDirectory}
	for _, entry := range spec.PrefixEnvironment {
		args = append(args, "--env", entry)
	}
	excluded := make(map[string]struct{}, len(spec.ExcludedSecrets))
	for _, key := range spec.ExcludedSecrets {
		excluded[key] = struct{}{}
	}
	own := map[string]bool{}
	for _, entry := range slices.Concat(spec.PrefixEnvironment, spec.SuffixEnvironment, service.RuntimeEnvironment(spec.RuntimeEnvironment)) {
		name, _, _ := strings.Cut(entry, "=")
		own[name] = true
	}
	var removed []string
	for _, secret := range spec.Secrets {
		if _, skip := excluded[secret.Key]; skip {
			if secret.Protected && !own[secret.Key] {
				removed = append(removed, "-u", secret.Key)
			}
			continue
		}
		if _, backendIssued := spec.RuntimeEnvironment[secret.Key]; backendIssued {
			continue
		}
		args = append(args, "--env", secret.Key+"="+secret.Value)
	}
	for _, entry := range spec.SuffixEnvironment {
		args = append(args, "--env", entry)
	}
	for _, entry := range service.RuntimeEnvironment(spec.RuntimeEnvironment) {
		args = append(args, "--env", entry)
	}
	args = append(args, spec.ContainerName, "--")
	if len(removed) > 0 {
		args = append(append(args, "env"), removed...)
	}
	args = append(args, spec.Binary)
	args = append(args, spec.Arguments...)
	return exec.CommandContext(ctx, "lxc", args...)
}
