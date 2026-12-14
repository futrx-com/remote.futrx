package service

import harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"

// Profile is everything one agent needs provisioned into a container.
type Profile = harnessprovisioning.Profile

// CLISpec says how to install and verify an agent CLI.
type CLISpec = harnessprovisioning.CLISpec

// CredentialSpec says which host credentials an agent shares with a container.
type CredentialSpec = harnessprovisioning.CredentialSpec

// CredentialFile is one credential file shared with a container.
type CredentialFile = harnessprovisioning.CredentialFile

// CredentialDirectory is a credential directory shared with a container.
type CredentialDirectory = harnessprovisioning.CredentialDirectory

// RuntimeAsset is a file an agent needs published into a container.
type RuntimeAsset = harnessprovisioning.RuntimeAsset

// WorkspaceSkills says where an agent reads workspace skills from.
type WorkspaceSkills = harnessprovisioning.WorkspaceSkills

// DefaultSkill is a skill every workspace starts with.
type DefaultSkill = harnessprovisioning.DefaultSkill

// DefaultSkills returns the skills every workspace starts with.
func DefaultSkills() []DefaultSkill {
	return harnessprovisioning.DefaultSkills()
}
