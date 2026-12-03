import { useStore } from "zustand";
import { useEffect } from "preact/hooks";
import { extensionStore } from "@/state/stores/extensions/extensionStore.ts";

export function useActiveProjectExtensions(
  projectId: string | null | undefined,
): void {
  const setActiveProject = useStore(
    extensionStore,
    (state) => state.setActiveProject,
  );
  useEffect(() => {
    setActiveProject(projectId ?? null);
  }, [projectId, setActiveProject]);
}
