package service

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// promptWithUserTimeZone puts the sender's timezone before the prompt. A time
// the user gives without a zone ("every day at 9", "remind me tonight") then
// means their local time, which the agent cannot otherwise know: the CLIs run
// in the project container, on UTC. An empty or unresolvable zone leaves the
// prompt untouched rather than attaching a zone the host cannot read.
func promptWithUserTimeZone(prompt, zone string, now time.Time) string {
	context := userTimeZoneContext(zone, now)
	if context == "" {
		return prompt
	}
	return context + prompt
}

// userTimeZoneContext describes zone and its current local time as one
// paragraph, or returns "" when zone is not an IANA name this host resolves.
func userTimeZoneContext(zone string, now time.Time) string {
	zone = strings.TrimSpace(zone)
	if zone == "" || len(zone) > 64 {
		return ""
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return ""
	}
	local := now.In(location)
	_, offset := local.Zone()
	return fmt.Sprintf(
		"User timezone: %s (UTC%s); current local time %s. Read times the user gives without a zone in this timezone.\n\n",
		location.String(), utcOffset(offset), local.Format("2006-01-02 15:04"),
	)
}

// utcOffset formats a zone offset in seconds as +02:00 or -04:30.
func utcOffset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign = "-"
		seconds = -seconds
	}
	return fmt.Sprintf("%s%02d:%02d", sign, seconds/3600, seconds%3600/60)
}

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
func skillsToInvoke(strategy harnessmodule.SkillStrategy, provider harnessservice.ProviderID, picked, loaded []chat.SkillRef, sameSession bool) []string {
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
func skillsOf(provider harnessservice.ProviderID, skills []chat.SkillRef) []chat.SkillRef {
	var out []chat.SkillRef
	for _, skill := range skills {
		if providerIDFromChatProvider(skill.Provider) == provider {
			out = append(out, skill)
		}
	}
	return out
}

// skillNames returns the names provider's CLI invokes skills by, each once.
func skillNames(provider harnessservice.ProviderID, skills []chat.SkillRef) []string {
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
func skillKey(skill chat.SkillRef) string {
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
