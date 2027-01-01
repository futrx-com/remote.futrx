import { createStore } from "zustand/vanilla";
import type { VariableReviewState } from "@/modules/projects/models/protectedSecret.ts";
import { projectService } from "@/modules/projects/services/projectService.ts";

/** Load once per account. The server remembers dismissal across devices. */
export const variableReviewStore = createStore<VariableReviewState>()(
  (set, get) => ({
    email: "",
    projects: [],
    load: async (email) => {
      if (get().email === email) return;
      set({ email, projects: [] });
      if (!email) return;
      const loading = get();
      try {
        const projects = await projectService.listVariableReviewProjects();
        if (get() === loading) set({ projects });
      } catch {
        // Allow a retry when the sidebar next mounts.
        if (get() === loading) set({ email: "" });
      }
    },
    dismiss: async () => {
      const shown = get().projects;
      set({ projects: [] });
      const closing = get();
      try {
        await projectService.dismissVariableReview();
      } catch {
        if (get() === closing) set({ projects: shown });
      }
    },
  }),
);
