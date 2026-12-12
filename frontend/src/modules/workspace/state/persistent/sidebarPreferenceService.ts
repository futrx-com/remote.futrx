import { STORAGE_KEYS } from "@/core/constants/storageKeys.ts";
import { browserStorageService } from "@/core/state/persistent/browserStorageService.ts";

// What the user folded away in the sidebar.
// Split from workspaceSidebarService because it changes for a different
// reason: the storage keys and their shape, not the sidebar's layout rules.
class SidebarPreferenceService {
  readCollapsed(): boolean {
    return browserStorageService.readBool(STORAGE_KEYS.sidebarCollapsed);
  }

  writeCollapsed(collapsed: boolean): void {
    browserStorageService.writeBool(STORAGE_KEYS.sidebarCollapsed, collapsed);
  }

  /** The update card last closed, so it stays closed until something newer. */
  readDismissedNotice(): string | null {
    return browserStorageService.readString(STORAGE_KEYS.dismissedUpdateNotice);
  }

  writeDismissedNotice(notice: string): void {
    browserStorageService.writeString(
      STORAGE_KEYS.dismissedUpdateNotice,
      notice,
    );
  }

  /** Which projects the user folded, remembered across reloads. A project
   *  missing from the map is open. */
  readCollapsedProjects(): Record<string, boolean> {
    const parsed = browserStorageService.readJson(
      STORAGE_KEYS.collapsedProjects,
    );
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed))
      return {};
    const collapsed: Record<string, boolean> = {};
    for (const [id, value] of Object.entries(
      parsed as Record<string, unknown>,
    )) {
      if (typeof value === "boolean") collapsed[id] = value;
    }
    return collapsed;
  }

  writeCollapsedProjects(collapsed: Record<string, boolean>): void {
    browserStorageService.writeJson(STORAGE_KEYS.collapsedProjects, collapsed);
  }
}

export const sidebarPreferenceService = new SidebarPreferenceService();
