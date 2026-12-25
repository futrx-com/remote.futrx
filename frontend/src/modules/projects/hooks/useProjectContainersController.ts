import { useCallback, useEffect, useMemo, useState } from "react";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { useProjectAccess } from "@/modules/projects/hooks/useProjectAccess.ts";
import { useProjectContainerInfo } from "@/modules/projects/hooks/useProjectContainerInfo.ts";
import { useProjectSecrets } from "@/modules/projects/hooks/useProjectSecrets.ts";
import { useProtectedSecrets } from "@/modules/projects/hooks/useProtectedSecrets.ts";
import { useProjectShares } from "@/modules/projects/hooks/useProjectShares.ts";

export function useProjectContainersController(
  projects: ProjectMeta[],
  selectedProjectId: string | null,
) {
  const selectedProject = useMemo(
    () => projects.find((project) => project.id === selectedProjectId) ?? null,
    [projects, selectedProjectId],
  );
  const info = useProjectContainerInfo(selectedProject);
  const secrets = useProjectSecrets(selectedProject);
  const protectedSecrets = useProtectedSecrets(selectedProject);
  const access = useProjectAccess(selectedProject);
  const shares = useProjectShares(selectedProject);
  const [refreshing, setRefreshing] = useState(false);

  const refresh = useCallback(async () => {
    if (!selectedProject) return;
    setRefreshing(true);
    try {
      await Promise.all([
        info.load(),
        secrets.load(),
        protectedSecrets.load(),
        access.load(),
        shares.load(),
      ]);
    } finally {
      setRefreshing(false);
    }
  }, [
    selectedProject,
    info.load,
    secrets.load,
    protectedSecrets.load,
    access.load,
    shares.load,
  ]);

  useEffect(() => {
    const signal = { cancelled: false };
    void info.load(signal);
    void secrets.load(signal);
    void protectedSecrets.load(signal);
    void access.load(signal);
    void shares.load(signal);
    return () => {
      signal.cancelled = true;
    };
  }, [
    info.load,
    secrets.load,
    protectedSecrets.load,
    access.load,
    shares.load,
  ]);

  return {
    selectedProject,
    info,
    secrets,
    protectedSecrets,
    access,
    shares,
    refreshing,
    refresh,
  };
}

export type ProjectContainersController = ReturnType<
  typeof useProjectContainersController
>;
