import { useMemo } from "react";
import { useAvailableSkills } from "@/modules/chat/hooks/useAvailableSkills";
import { useSkillCommands } from "@/modules/chat/hooks/useSkillCommands";
import type { ChatProvider } from "@/modules/chat/models/chat";
import type { RegisteredSkill } from "@/modules/chat/models/skill";
import { CommandPaletteView } from "@/modules/chat/ui/mobile/composer/CommandPaletteView";

/** Suggests skills while the prompt has a `/command` at the caret. */
export function CommandPalette({
  provider,
  projectId,
  query,
  onSelect,
}: {
  provider: ChatProvider;
  projectId?: string;
  query: string;
  onSelect: (skill: RegisteredSkill) => void;
}) {
  const { skills, loading, error } = useAvailableSkills(provider, projectId);
  const commands = useSkillCommands();
  const items = useMemo(
    () => commands.filter(skills, query),
    [commands, skills, query],
  );
  if (query && !loading && !error && !items.length) return null;
  return (
    <CommandPaletteView
      items={items}
      loading={loading}
      error={error}
      onChoose={onSelect}
    />
  );
}
