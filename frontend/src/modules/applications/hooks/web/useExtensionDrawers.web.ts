import { useStore } from "zustand";
import { useMemo } from "preact/hooks";
import type { ExtensionDrawerTarget } from "@/modules/applications/models/extension.ts";
import { extensionStore } from "@/modules/applications/state/memory/web/extensionStore.web.ts";
import { visibleExtensionDrawers } from "@/modules/applications/services/web/extensionContributionState.web.ts";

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
  // Not read below: a change asks every drawer's `when` again.
  const visibilityRevision = useStore(
    extensionStore,
    (state) => state.visibilityRevision,
  );
  return useMemo(
    () =>
      visibleExtensionDrawers(
        drawers,
        { chatId, projectId, cwd },
        activeProjectId,
      ),
    [drawers, chatId, projectId, cwd, activeProjectId, visibilityRevision],
  );
}
