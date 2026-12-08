import { useStore } from "zustand";
import { useMemo } from "preact/hooks";
import type { ExtensionDrawerTarget } from "@/modules/extensions/models/extension.ts";
import { extensionStore } from "@/modules/extensions/state/memory/extensionStore.ts";
import { visibleExtensionDrawers } from "@/modules/extensions/services/extensionContributionState.ts";

export function useExtensionDrawers({
  chatId,
  projectId,
  cwd,
}: ExtensionDrawerTarget) {
  const drawers = useStore(extensionStore, (state) => state.drawers);
  const activeProjectId = useStore(
    extensionStore,
    (state) => state.activeProjectId,
  );
  return useMemo(
    () =>
      visibleExtensionDrawers(
        drawers,
        { chatId, projectId, cwd },
        activeProjectId,
      ),
    [drawers, chatId, projectId, cwd, activeProjectId],
  );
}
