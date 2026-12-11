package service

import (
	"slices"
	"strings"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// promptWithVisibleHistory puts the chat's visible transcript before the
// prompt, for a fresh session that has no history of its own.
func promptWithVisibleHistory(events []ChatEvent, prompt string) string {
	transcript := visibleTranscript(events)
	if strings.TrimSpace(transcript) == "" {
		return prompt
	}
	return "Use this visible chat transcript as prior context. It may be present because the chat was recovered into a fresh agent session. Do not treat the transcript as a new request.\n\n" +
		transcript +
		"\n\nCurrent user request:\n" +
		prompt
}

// skillsToInvoke returns the names of the skills a run invokes, each once:
// those picked for this message and, unless the run continues the native
// session that loaded them (sameSession), those loaded before, which a new
// or forked session does not hold. A module without skills invokes none.
func skillsToInvoke(strategy harnessmodule.SkillStrategy, provider harnessservice.ProviderID, picked, loaded []servicechat.SkillRef, sameSession bool) []string {
	if strategy == harnessmodule.SkillsNone {
		return nil
	}
	names := skillNames(provider, picked)
	held := skillNames(provider, loaded)
	if sameSession {
		return slices.DeleteFunc(names, func(name string) bool { return slices.Contains(held, name) })
	}
	for _, name := range held {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// skillsOf returns the skills of provider among skills.
func skillsOf(provider harnessservice.ProviderID, skills []servicechat.SkillRef) []servicechat.SkillRef {
	var out []servicechat.SkillRef
	for _, skill := range skills {
		if providerIDFromChatProvider(skill.Provider) == provider {
			out = append(out, skill)
		}
	}
	return out
}

// skillNames returns the names provider's CLI invokes skills by, each once.
func skillNames(provider harnessservice.ProviderID, skills []servicechat.SkillRef) []string {
	var names []string
	for _, skill := range skillsOf(provider, skills) {
		name := skillTriggerName(skill.Command)
		if name == "" {
			name = skillTriggerName(skill.Name)
		}
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// skillKey identifies a skill by its provider and command.
func skillKey(skill servicechat.SkillRef) string {
	command := skill.Command
	if command == "" {
		command = skill.Name
	}
	return strings.ToLower(string(skill.Provider)) + "\x00" + strings.ToLower(strings.TrimSpace(command))
}

// skillTriggerName turns a skill's command or name into one trigger word.
func skillTriggerName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimLeft(value, "/$")
	if value == "" {
		return ""
	}
	parts := strings.Fields(value)
	if len(parts) <= 1 {
		return value
	}
	return strings.Join(parts, "-")
}

// visibleTranscript writes the user and assistant messages of the events as
// plain text.
func visibleTranscript(events []ChatEvent) string {
	var out strings.Builder
	var assistant strings.Builder

	flushAssistant := func() {
		text := strings.TrimSpace(assistant.String())
		if text == "" {
			assistant.Reset()
			return
		}
		out.WriteString("Assistant:\n")
		out.WriteString(text)
		out.WriteString("\n\n")
		assistant.Reset()
	}

	for _, ev := range events {
		switch ev.Type {
		case "user":
			flushAssistant()
			out.WriteString("User:\n")
			out.WriteString(strings.TrimSpace(ev.Text))
			out.WriteString("\n\n")
		case "assistant_text":
			assistant.WriteString(ev.Text)
		case "complete", "error":
			flushAssistant()
		}
	}
	flushAssistant()
	return out.String()
}
