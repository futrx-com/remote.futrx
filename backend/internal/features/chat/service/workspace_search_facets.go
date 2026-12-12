package service

import (
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// workspaceChatFacets holds a chat's values for each facet, in the order
// workspaceFacets names them.
type workspaceChatFacets [chat.WorkspaceFacetCount][]string

// workspaceFacets returns the facet IDs, in the order of the bits of a
// facet mask.
func workspaceFacets() [chat.WorkspaceFacetCount]string {
	return [...]string{"project", "provider", "model", "mode", "status", "effort", "tier", "skill"}
}

// workspaceProjectsByID indexes projects by ID.
func workspaceProjectsByID(projects []project.Meta) map[chat.ProjectID]*project.Meta {
	index := make(map[chat.ProjectID]*project.Meta, len(projects))
	for i := range projects {
		index[chat.ProjectID(projects[i].ID)] = &projects[i]
	}
	return index
}

// workspaceFacetValues returns the chat's value for each facet. A chat
// outside a project is in the project " unassigned".
func workspaceFacetValues(meta chat.Meta, p *project.Meta, skills []string) workspaceChatFacets {
	projectID := " unassigned"
	if p != nil {
		projectID = string(p.ID)
	}
	var status []string
	if meta.LastMessageAt > meta.LastReadAt {
		status = append(status, "unread")
	}
	if meta.Running {
		status = append(status, "running")
	}

	return workspaceChatFacets{
		{projectID}, {string(meta.Provider)}, {meta.Model}, {meta.Mode}, status,
		{meta.ReasoningEffort}, {meta.ServiceTier}, skills,
	}
}

// workspaceSkillNames returns the names of the chat's loaded and selected
// skills.
func workspaceSkillNames(meta chat.Meta) []string {
	names := make([]string, 0, len(meta.SelectedSkills)+len(meta.LoadedSkills))
	for _, skill := range append(slices.Clone(meta.LoadedSkills), meta.SelectedSkills...) {
		if !slices.Contains(names, skill.Name) {
			names = append(names, skill.Name)
		}
	}
	return names
}

// matchMask returns the facets the chat matches: a bit for each facet with
// nothing selected or with one of the chat's values selected.
func (values workspaceChatFacets) matchMask(selection WorkspaceSearchSelection) int {
	mask := 0
	for i, id := range workspaceFacets() {
		selected := selection.Facets[id]
		if len(selected) == 0 || slices.ContainsFunc(values[i], func(value string) bool {
			return slices.Contains(selected, value)
		}) {
			mask |= 1 << i
		}
	}
	return mask
}

// WorkspaceMessageChatIDs applies chat facets and dates to the authorized
// chats. The message query itself is evaluated only against transcripts.
func WorkspaceMessageChatIDs(metas []chat.Meta, projects []project.Meta, selection WorkspaceSearchSelection) []chat.ID {
	index := workspaceProjectsByID(projects)
	ids := make([]chat.ID, 0, len(metas))
	for _, meta := range metas {
		if !selection.includesDate(meta) {
			continue
		}
		values := workspaceFacetValues(meta, index[meta.ProjectID], workspaceSkillNames(meta))
		if values.matchMask(selection) == chat.AllWorkspaceFacets {
			ids = append(ids, meta.ID)
		}
	}
	return ids
}

// newWorkspaceFacetCounts returns an empty count for each facet.
func newWorkspaceFacetCounts() map[string]map[string]int {
	counts := make(map[string]map[string]int, chat.WorkspaceFacetCount)
	for _, id := range workspaceFacets() {
		counts[id] = make(map[string]int)
	}
	return counts
}

// countMatches counts the chat's values of each facet that is the only one
// it fails, or of every facet when it matches them all.
func (values workspaceChatFacets) countMatches(counts map[string]map[string]int, mask int) {
	for i, id := range workspaceFacets() {
		// A facet's counts answer how many results remain if only that facet changes.
		if mask|(1<<i) == chat.AllWorkspaceFacets {
			for _, value := range values[i] {
				counts[id][value]++
			}
		}
	}
}

// workspaceFacetOptions returns the sorted values each facet offers: the
// selected ones and the counted ones.
func workspaceFacetOptions(selected map[string][]string, counts map[string]map[string]int) map[string][]string {
	options := make(map[string][]string, chat.WorkspaceFacetCount)
	for _, id := range workspaceFacets() {
		values := append([]string{}, selected[id]...)
		for value := range counts[id] {
			values = append(values, value)
		}
		slices.Sort(values)
		options[id] = slices.Compact(values)
	}
	return options
}
