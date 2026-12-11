package service

import (
	"path"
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

// promptWithSelectedSkills asks the agent to use the chat's selected skills
// for its provider, the way its module triggers skills.
func promptWithSelectedSkills(
	strategy harnessmodule.SkillStrategy,
	providerLabel string,
	provider harnessservice.ProviderID,
	skills []servicechat.SkillRef,
	projectScoped bool,
	prompt string,
) string {
	if len(skills) == 0 || strategy == harnessmodule.SkillsNone {
		return prompt
	}

	triggers := make([]string, 0, len(skills))
	for _, skill := range skills {
		if providerIDFromChatProvider(skill.Provider) != provider {
			continue
		}
		name := skillTriggerName(skill.Command)
		if name == "" {
			name = skillTriggerName(skill.Name)
		}
		if name == "" {
			continue
		}

		switch strategy {
		case harnessmodule.SkillsSlashCommand:
			triggers = append(triggers, "/"+name)
		case harnessmodule.SkillsDollarMention:
			triggers = append(triggers, "$"+name)
		case harnessmodule.SkillsInstructions:
			if name == "." || name == ".." || path.Base(name) != name {
				continue
			}
			root := "/root/.agents/skills"
			if projectScoped {
				root = "/workspace/.agents/skills"
			}
			triggers = append(triggers, path.Join(root, name, "SKILL.md"))
		}
	}
	if len(triggers) == 0 {
		return prompt
	}

	switch strategy {
	case harnessmodule.SkillsSlashCommand:
		return strings.Join(triggers, "\n") + "\n\n" + prompt
	case harnessmodule.SkillsDollarMention:
		if strings.TrimSpace(providerLabel) == "" {
			providerLabel = string(provider)
		}
		return "Use these " + providerLabel + " skills for this request: " + strings.Join(triggers, " ") + "\n\n" + prompt
	case harnessmodule.SkillsInstructions:
		return "Read and follow the selected skill instructions at " +
			strings.Join(triggers, ", ") + ".\n\n" + prompt
	default:
		return prompt
	}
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
