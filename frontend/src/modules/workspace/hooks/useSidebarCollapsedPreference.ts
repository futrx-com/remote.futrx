import { sidebarPreferenceService } from "@/modules/workspace/state/persistent/sidebarPreferenceService.ts";

/** Whether the user last left the sidebar collapsed, as saved in this browser. */
export function useSidebarCollapsedPreference(): boolean {
  return sidebarPreferenceService.readCollapsed();
}
