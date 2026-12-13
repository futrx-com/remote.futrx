import { createStore } from "zustand/vanilla";
import type {
  FileOpenerEntry,
  FileOpenerStoreState,
} from "@/core/models/workspaceFiles.ts";

function createFileOpenerStore() {
  // Keep the live map private: opener callbacks may register or dispose editors
  // while resolution is iterating, and registration order must remain stable.
  const openers = new Map<string, FileOpenerEntry>();
  return createStore<FileOpenerStoreState>()((set) => {
    const notify = () => set((state) => ({ revision: state.revision + 1 }));
    return {
      revision: 0,
      register(applicationId, projectIds, open) {
        const entry = { open, projectIds };
        openers.set(applicationId, entry);
        notify();
        return () => {
          if (openers.get(applicationId) === entry) {
            openers.delete(applicationId);
            notify();
          }
        };
      },
      setProjects(applicationId, projectIds) {
        const entry = openers.get(applicationId);
        // A reinstall can change the editor origin without changing project IDs.
        if (entry) {
          entry.projectIds = projectIds;
          notify();
        }
      },
      remove(applicationId) {
        if (openers.delete(applicationId)) notify();
      },
      canOpen(projectId) {
        return Boolean(
          projectId &&
          [...openers.values()].some((entry) =>
            entry.projectIds.includes(projectId),
          ),
        );
      },
      *forProject(projectId) {
        if (!projectId) return;
        for (const entry of openers.values()) {
          if (entry.projectIds.includes(projectId))
            yield (request) => entry.open({ ...request, projectId });
        }
      },
    };
  });
}

export const fileOpenerStore = createFileOpenerStore();
