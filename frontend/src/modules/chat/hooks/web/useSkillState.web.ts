import type {
  ChatProvider,
  SelectedSkill,
} from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/web/skill.web.ts";
import { chatPreferenceState } from "@/modules/chat/services/chatPreferenceState.ts";

/** Why a skill cannot be picked: already loaded, or already selected. */
export type SkillState = "loaded" | "selected" | null;

/**
 * Returns a function telling whether a catalog skill can be picked for the
 * next message. A loaded skill stays with the agent for the rest of its
 * session, and a selected one already goes with the next message.
 */
export function useSkillState(
  provider: ChatProvider,
  selectedSkills: SelectedSkill[],
  loadedSkills: SelectedSkill[],
): (skill: RegisteredSkill) => SkillState {
  return (skill) => {
    if (chatPreferenceState.isLoaded(loadedSkills, skill, provider))
      return "loaded";
    if (chatPreferenceState.isLoaded(selectedSkills, skill, provider))
      return "selected";
    return null;
  };
}
