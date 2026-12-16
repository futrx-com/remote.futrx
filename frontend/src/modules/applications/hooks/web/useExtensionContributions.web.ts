import { useStore } from "zustand";
import { useMemo } from "preact/hooks";
import type {
  ExtensionContribution,
  ExtensionSlotContext,
  ExtensionSlotName,
} from "@/modules/applications/models/extension.ts";
import { extensionStore } from "@/modules/applications/state/memory/web/extensionStore.web.ts";
import { visibleExtensionContributions } from "@/modules/applications/services/web/extensionContributionState.web.ts";

const NO_CONTRIBUTIONS: ExtensionContribution[] = [];

export function useExtensionContributions(
  slot: ExtensionSlotName,
  context: ExtensionSlotContext,
) {
  const contributions = useStore(
    extensionStore,
    (state) => state.bySlot.get(slot) ?? NO_CONTRIBUTIONS,
  );
  const activeProjectId = useStore(
    extensionStore,
    (state) => state.activeProjectId,
  );
  // Not read below: a change asks every contribution's `when` again.
  const visibilityRevision = useStore(
    extensionStore,
    (state) => state.visibilityRevision,
  );
  return useMemo(
    () =>
      visibleExtensionContributions(contributions, context, activeProjectId),
    [contributions, context, activeProjectId, visibilityRevision],
  );
}
