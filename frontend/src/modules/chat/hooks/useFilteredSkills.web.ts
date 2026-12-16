import { useMemo } from "preact/hooks";
import { foldCachedText } from "@/core/state/memory/web/textFoldCache.web.ts";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";
import { skillSearchService } from "@/modules/chat/services/skillSearchService.web.ts";

export function useFilteredSkills(skills: RegisteredSkill[], query: string) {
  return useMemo(
    () => skillSearchService.filter(skills, query, foldCachedText),
    [query, skills],
  );
}
