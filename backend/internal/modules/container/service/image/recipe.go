package image

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// cliInstallPlan is what the install script installs and checks for the
// configured profiles, deduplicated and in profile order.
type cliInstallPlan struct {
	npmPackages     []string
	installScripts  []string
	binaries        []string
	versionCommands []versionCommand
}

// versionCommand is a CLI binary and the arguments that make it print its
// version.
type versionCommand struct {
	binary    string
	arguments []string
}

// cliInstallPlanCollector builds a cliInstallPlan, remembering what it has
// added so that profiles sharing a CLI contribute it only once.
type cliInstallPlanCollector struct {
	plan                cliInstallPlan
	seenNPMPackages     map[string]struct{}
	seenBinaries        map[string]struct{}
	seenVersionCommands map[string]struct{}
}

// Fingerprint identifies what only a rebuilt image can give a container: the
// source image, the base recipe and the Node pins. Agent CLI pins are left
// out, because a container installs a new pin before its next agent run.
func Fingerprint() string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		SourceImage, basePreamble(), harnessprovisioning.MustPin("NODE_MIN_VERSION"),
	}, "\n")))
	return hex.EncodeToString(sum[:])
}

// basePreamble is the provider-neutral recipe with the pinned Node major.
func basePreamble() string {
	return strings.ReplaceAll(
		baseImageInstallPreamble, "__NODE_MAJOR__", harnessprovisioning.MustPin("NODE_MAJOR"))
}

// InstallScript generates the provider-neutral base recipe plus every
// configured agent CLI at its configured version. npm-packaged CLIs install in
// one npm invocation; script-installed CLIs contribute their own pinned
// install program.
func InstallScript(profiles []harnessprovisioning.Profile) (string, error) {
	plan, err := collectCLIInstallPlan(profiles)
	if err != nil {
		return "", err
	}
	return renderInstallScript(plan), nil
}

// collectCLIInstallPlan gathers the packages, install scripts, binaries and
// version commands that profiles' CLIs need. It fails if a profile's CLI
// definition is incomplete or if no profile installs anything.
func collectCLIInstallPlan(profiles []harnessprovisioning.Profile) (cliInstallPlan, error) {
	collector := cliInstallPlanCollector{
		plan: cliInstallPlan{
			npmPackages:     make([]string, 0, len(profiles)),
			installScripts:  make([]string, 0, len(profiles)),
			binaries:        make([]string, 0, len(profiles)),
			versionCommands: make([]versionCommand, 0, len(profiles)),
		},
		seenNPMPackages:     make(map[string]struct{}, len(profiles)),
		seenBinaries:        make(map[string]struct{}, len(profiles)),
		seenVersionCommands: make(map[string]struct{}, len(profiles)),
	}
	for _, profile := range profiles {
		if profile.CLI.Binary == "" {
			return cliInstallPlan{}, fmt.Errorf("agent profile %q has an incomplete CLI definition", profile.ID)
		}
		switch {
		case profile.CLI.InstallMode == harnessprovisioning.InstallWithScript:
			if profile.CLI.InstallScript == "" {
				return cliInstallPlan{}, fmt.Errorf("agent profile %q uses script install but has no install script", profile.ID)
			}
			collector.plan.installScripts = append(collector.plan.installScripts, profile.CLI.InstallScript)
		case profile.CLI.PackageName == "":
			return cliInstallPlan{}, fmt.Errorf("agent profile %q has an incomplete CLI definition", profile.ID)
		default:
			collector.addNPMPackage(profile.CLI.NPMPackage())
		}
		collector.addBinary(profile.CLI.Binary)
		if len(profile.CLI.VersionArgs) > 0 {
			collector.addVersionCommand(profile.CLI.Binary, profile.CLI.VersionArgs)
		}
	}
	if len(collector.plan.npmPackages) == 0 && len(collector.plan.installScripts) == 0 {
		return cliInstallPlan{}, errors.New("no agent profiles configured")
	}
	return collector.plan, nil
}

// addNPMPackage adds npmPackage to the plan unless it is already there.
func (c *cliInstallPlanCollector) addNPMPackage(npmPackage string) {
	if _, exists := c.seenNPMPackages[npmPackage]; exists {
		return
	}
	c.seenNPMPackages[npmPackage] = struct{}{}
	c.plan.npmPackages = append(c.plan.npmPackages, npmPackage)
}

// addBinary adds binary to the plan's sanity check unless it is already
// there.
func (c *cliInstallPlanCollector) addBinary(binary string) {
	if _, exists := c.seenBinaries[binary]; exists {
		return
	}
	c.seenBinaries[binary] = struct{}{}
	c.plan.binaries = append(c.plan.binaries, binary)
}

// addVersionCommand adds binary's version command to the plan unless the same
// rendered command is already there. It copies arguments.
func (c *cliInstallPlanCollector) addVersionCommand(binary string, arguments []string) {
	command := versionCommand{binary: binary, arguments: append([]string(nil), arguments...)}
	renderedCommand := command.render()
	if _, exists := c.seenVersionCommands[renderedCommand]; exists {
		return
	}
	c.seenVersionCommands[renderedCommand] = struct{}{}
	c.plan.versionCommands = append(c.plan.versionCommands, command)
}

// render returns the command as one shell line, quoting words as needed.
func (c versionCommand) render() string {
	var rendered strings.Builder
	rendered.WriteString(shellWord(c.binary))
	for _, argument := range c.arguments {
		rendered.WriteByte(' ')
		rendered.WriteString(shellWord(argument))
	}
	return rendered.String()
}

// renderInstallScript writes the base preamble with the pinned Node major
// version, then the plan's npm install, its script installs, and a sanity
// check of the toolchain and every CLI's version.
func renderInstallScript(plan cliInstallPlan) string {
	var script strings.Builder
	script.WriteString(basePreamble())
	if len(plan.npmPackages) > 0 {
		script.WriteString("\n\n# Agent CLIs.\nnpm install -g ")
		writeShellWords(&script, plan.npmPackages)
		script.WriteString(" --silent 2>&1 | tail -8")
	}
	for _, installer := range plan.installScripts {
		script.WriteString("\n\n# Script-installed agent CLI.\n(\n")
		script.WriteString(installer)
		script.WriteString("\n)")
	}
	script.WriteString("\n\n# Sanity check the full toolchain.\nwhich ")
	writeShellWords(&script, plan.binaries)
	script.WriteString(" git gh jq node npm python3 ssh\n")
	for _, command := range plan.versionCommands {
		script.WriteString(command.render())
		script.WriteByte('\n')
	}
	script.WriteString("node --version\ngh --version | head -1")
	return script.String()
}

// writeShellWords writes values to script as space-separated shell words.
func writeShellWords(script *strings.Builder, values []string) {
	for index, value := range values {
		if index > 0 {
			script.WriteByte(' ')
		}
		script.WriteString(shellWord(value))
	}
}

// shellWord returns value unchanged if every character is safe in a bare
// shell word, and single-quoted otherwise.
func shellWord(value string) string {
	for _, character := range value {
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') || strings.ContainsRune("_@%+=:,./-", character) {
			continue
		}
		return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
	}
	return value
}

// description returns the published image's description: the Ubuntu and
// pinned Node versions, then each distinct CLI image label in profile order.
func description(profiles []harnessprovisioning.Profile) string {
	labels := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		// Harnesses that share a CLI, such as Claude Code with another
		// vendor's models, share its label too.
		if profile.CLI.ImageLabel != "" && !slices.Contains(labels, profile.CLI.ImageLabel) {
			labels = append(labels, profile.CLI.ImageLabel)
		}
	}
	description := "futrx remote dev base: ubuntu 24.04 + node " + harnessprovisioning.MustPin("NODE_MAJOR")
	if len(labels) > 0 {
		description += " + " + strings.Join(labels, " + ")
	}
	return description
}
