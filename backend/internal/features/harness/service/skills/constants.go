package skills

// FileName is the file that makes a folder a skill.
const FileName = "SKILL.md"

// MaxFileBytes is how much of a SKILL.md is read for its name and
// description.
const MaxFileBytes = 64 << 10

// frontMatterFence opens and closes a SKILL.md's front matter.
const frontMatterFence = "---"

// headingPrefix starts a Markdown title, the name of a SKILL.md without
// front matter.
const headingPrefix = "# "
