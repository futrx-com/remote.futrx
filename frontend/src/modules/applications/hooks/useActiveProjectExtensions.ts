import { useStore } from "zustand";
import { useEffect } from "react";
import { extensionStore } from "@/modules/applications/state/extensionStore.ts";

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
