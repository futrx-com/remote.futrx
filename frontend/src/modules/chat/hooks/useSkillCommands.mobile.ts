import { useMemo } from "react";
import { foldCachedText } from "@/core/state/memory/textFoldCache.ts";
import type {
  ChatProvider,
  SelectedSkill,
} from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";
import { chatPreferenceState } from "@/modules/chat/services/chatPreferenceState.ts";
import { commandPaletteState } from "@/modules/chat/services/commandPaletteState.ts";

/** Operations behind `/skill` commands and the skills a prompt carries. */
export function useSkillCommands() {
  return useMemo(
    () => ({
      /** The `/query` at `caret`, or null when there is none. */
      query: (text: string, caret: number) =>
        commandPaletteState.query(text, Math.min(caret, text.length)),
      insert: (text: string, caret: number, skill: RegisteredSkill) =>
        commandPaletteState.insert(text, Math.min(caret, text.length), skill),
      filter: (skills: RegisteredSkill[], query: string | null) =>
        commandPaletteState.filter(skills, query, foldCachedText),
      select: (skill: RegisteredSkill, provider: ChatProvider) =>
        chatPreferenceState.selectedSkill(skill, provider),
      isSelected: (
        skills: SelectedSkill[],
        skill: RegisteredSkill,
        provider: ChatProvider,
      ) => chatPreferenceState.isLoaded(skills, skill, provider),
      without: (
        skills: SelectedSkill[],
        skill: SelectedSkill,
        provider: ChatProvider,
      ) => chatPreferenceState.withoutSkill(skills, skill, provider),
    }),
    [],
  );
}
