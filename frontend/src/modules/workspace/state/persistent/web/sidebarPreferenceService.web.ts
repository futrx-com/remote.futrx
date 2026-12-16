import { STORAGE_KEYS } from "@/core/constants/web/storageKeys.web.ts";
import { browserStorageService } from "@/core/state/persistent/web/browserStorageService.web.ts";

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

  readDismissedNotices() {
    // Older builds stored only the last dismissal, prefixed by its type.
    const legacy = browserStorageService.readString(
      STORAGE_KEYS.dismissedUpdateNotice,
    );
    return {
      core:
        browserStorageService.readString(STORAGE_KEYS.dismissedCoreUpdate) ??
        (legacy?.startsWith("release:")
          ? legacy.slice("release:".length)
          : null),
      apps:
        browserStorageService.readString(STORAGE_KEYS.dismissedAppUpdates) ??
        (legacy?.startsWith("apps:") ? legacy.slice("apps:".length) : null),
    };
  }

  writeDismissedNotice(kind: "core" | "apps", version: string): void {
    browserStorageService.writeString(
      kind === "core"
        ? STORAGE_KEYS.dismissedCoreUpdate
        : STORAGE_KEYS.dismissedAppUpdates,
      version,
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

  setProjectCollapsed(id: string, collapsed: boolean): void {
    // Merge at click time so another tab's project choices survive.
    const projects = this.readCollapsedProjects();
    if (collapsed) projects[id] = true;
    else delete projects[id];
    browserStorageService.writeJson(STORAGE_KEYS.collapsedProjects, projects);
  }
}

export const sidebarPreferenceService = new SidebarPreferenceService();
