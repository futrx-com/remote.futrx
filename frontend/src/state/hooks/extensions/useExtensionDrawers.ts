import { useStore } from "zustand";
import { useMemo } from "preact/hooks";
import type { ExtensionDrawerTarget } from "@/models/extension.ts";
import { extensionStore } from "@/state/stores/extensions/extensionStore.ts";
import { visibleExtensionDrawers } from "@/state/hooks/extensions/extensionContributionState.ts";

export function useExtensionDrawers({ chatId, projectId, cwd }: ExtensionDrawerTarget) {
  const drawers = useStore(extensionStore, (state) => state.drawers);
  const activeProjectId = useStore(
    extensionStore,
    (state) => state.activeProjectId,
  );
  return useMemo(
    () => visibleExtensionDrawers(drawers, { chatId, projectId, cwd }, activeProjectId),
    [drawers, chatId, projectId, cwd, activeProjectId],
  );
}
