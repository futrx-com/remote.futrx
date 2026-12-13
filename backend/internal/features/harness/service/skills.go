package service

// Skill is one skill a chat can select for a harness. Command is the folder
// the skill lives in, which is what the CLI invokes it by; Name and
// Description come from its SKILL.md; Source says whose it is: "user" (the
// server's), "project", or "remote" (one Remote ships).
type Skill struct {
	Name        string     `json:"name"`
	Command     string     `json:"command,omitempty"`
	Description string     `json:"description,omitempty"`
	Provider    ProviderID `json:"provider"`
	Source      string     `json:"source,omitempty"`
}

// SkillFolder is a folder on the server holding skills a harness's CLI can
// read, with the Source of the skills in it.
type SkillFolder struct {
	Path   string
	Source string
}

// SkillSource is implemented by a provider whose CLI reads skills.
// SkillFolders returns the folders on the server that hold the skills its
// CLI can read in a chat: one in the project whose workspace is at
// workspace on the server, or one on the server when workspace is empty.
type SkillSource interface {
	SkillFolders(workspace string) []SkillFolder
}
