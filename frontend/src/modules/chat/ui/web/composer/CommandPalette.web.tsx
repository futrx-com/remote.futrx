import type { KeyboardEvent as ReactKeyboardEvent } from "react";
import { forwardRef } from "react";
import { useImperativeHandle } from "react";
import type { ChatProvider } from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";
import { useCommandPalette } from "@/modules/chat/hooks/useCommandPalette.ts";
import { CommandPaletteView } from "@/modules/chat/ui/web/composer/CommandPaletteView.web.tsx";

export interface CommandPaletteHandle {
  /** Returns whether the open palette consumed the composer's keyboard event. */
  handleKeyDown(event: ReactKeyboardEvent): boolean;
}

export const CommandPalette = forwardRef<
  CommandPaletteHandle,
  {
    provider: ChatProvider;
    projectId?: string;
    query: string;
    onSelect: (skill: RegisteredSkill) => void;
    onDismiss: () => void;
  }
>(function CommandPalette(
  { provider, projectId, query, onSelect, onDismiss },
  ref,
) {
  const palette = useCommandPalette({
    provider,
    projectId,
    query,
    onSelect,
    onDismiss,
  });

  useImperativeHandle(
    ref,
    () => ({
      handleKeyDown: palette.handleKeyDown,
    }),
    [palette.handleKeyDown],
  );

  if (query && !palette.loading && !palette.error && !palette.items.length)
    return null;

  return (
    <CommandPaletteView
      items={palette.items}
      registeredCount={palette.registeredCount}
      highlighted={palette.highlighted}
      loading={palette.loading}
      error={palette.error}
      onChoose={palette.onChoose}
      onHighlight={palette.onHighlight}
    />
  );
});
