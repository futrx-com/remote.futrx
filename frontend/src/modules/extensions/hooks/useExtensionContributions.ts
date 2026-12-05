import { useStore } from "zustand";
import { useMemo } from "preact/hooks";
import type {
  ExtensionContribution,
  ExtensionSlotContext,
  ExtensionSlotName,
} from "@/modules/extensions/models/extension.ts";
import { extensionStore } from "@/modules/extensions/stores/extensionStore.ts";
import { visibleExtensionContributions } from "@/modules/extensions/hooks/extensionContributionState.ts";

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
  return useMemo(
    () => visibleExtensionContributions(contributions, context, activeProjectId),
    [contributions, context, activeProjectId],
  );
}
