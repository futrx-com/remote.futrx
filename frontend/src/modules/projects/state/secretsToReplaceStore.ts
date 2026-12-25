import { createStore } from "zustand/vanilla";
import type { SecretsToReplaceState } from "@/modules/projects/models/protectedSecret.ts";
import { projectService } from "@/modules/projects/services/projectService.ts";

/**
 * The one notice about secrets that agents could read before they were moved.
 * The sidebar shows it, and the secrets page takes entries off it.
 */
export const secretsToReplaceStore = createStore<SecretsToReplaceState>()(
  (set, get) => ({
    projects: [],
    // It is only a reminder, so when it cannot be loaded it stays as it was.
    load: async () => {
      try {
        set({ projects: await projectService.listSecretsToReplace() });
      } catch {
        // The next time the app is opened asks again.
      }
    },
    changed: async (projectId) => {
      if (get().projects.some((project) => project.projectId === projectId)) {
        await get().load();
      }
    },
    dismiss: async () => {
      const shown = get().projects;
      set({ projects: [] });
      try {
        await projectService.dismissSecretsToReplace();
      } catch {
        set({ projects: shown });
      }
    },
  }),
);
