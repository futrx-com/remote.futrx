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
	ContainerName string
	// WorkingDirectory is the project's workspace when empty.
	WorkingDirectory string
	// PrefixEnvironment has NAME=value pairs, which the later ones replace.
	PrefixEnvironment []string
	// Secrets are the project's variables and the placeholders and addresses
	// of its protected secrets.
	Secrets []service.ProjectSecret
	// ExcludedSecrets names the variables that decide where the CLI keeps its
	// home and which login it uses. A secret may not set them.
	ExcludedSecrets []string
	// SuffixEnvironment has NAME=value pairs that replace a secret of the same
	// name.
	SuffixEnvironment []string
	// RuntimeEnvironment is what Remote issues for this run. It replaces
	// everything else of the same name.
	RuntimeEnvironment map[string]string
	Binary             string
	Arguments          []string
}

// BuildContainerCommand constructs, but does not start, an lxc exec command.
// Runtime keys mask same-named project secrets before invalid runtime names
// are discarded, preserving the backend-issued environment's precedence.
//
// Not passing an excluded secret is not enough when it is protected. The
// container has every secret in its own environment, and the command inherits
// that. With a secret named ANTHROPIC_API_KEY, Claude would find the
// placeholder there, sign in with it instead of the account, and fail. So the
// command starts through env -u, which removes the variable for the CLI and
// what it runs, and for nothing else in the container.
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
	// own has the names the command sets itself. Removing one of those would
	// take away the login or home that Remote chose: env runs after lxc has set
	// the variables.
	own := map[string]bool{}
	for _, entry := range slices.Concat(spec.PrefixEnvironment, spec.SuffixEnvironment, service.RuntimeEnvironment(spec.RuntimeEnvironment)) {
		name, _, _ := strings.Cut(entry, "=")
		own[name] = true
	}
	// removed has the arguments of env that keep placeholders from the CLI.
	var removed []string
	for _, secret := range spec.Secrets {
		if _, skip := excluded[secret.Key]; skip {
			// A plain variable holds a real value, so it stays inherited.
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
