import { useCallback, useState } from "preact/hooks";
import { projectService } from "@/modules/projects/services/web/projectService.web.ts";
import type {
  ContainerLimits,
  ProjectContainerRecord,
  ProjectDataLoadSignal,
  ProjectMeta,
} from "@/modules/projects/models/project.ts";

export function useProjectContainerInfo(project: ProjectMeta | null) {
  const [record, setRecord] = useState<ProjectContainerRecord>({
    loading: false,
  });

  const load = useCallback(
    async (signal?: ProjectDataLoadSignal) => {
      if (!project) {
        setRecord({ loading: false });
        return;
      }
      setRecord((current) => ({ ...current, loading: true, error: undefined }));
      try {
        const data = await projectService.fetchContainerInfo(project.id);
        if (signal?.cancelled) return;
        setRecord({ loading: false, data, refreshedAt: Date.now() });
      } catch (error) {
        if (signal?.cancelled) return;
        setRecord({
          loading: false,
          error: (error as Error).message,
          refreshedAt: Date.now(),
        });
      }
    },
    [project],
  );

  const repairNetwork = useCallback(async () => {
    if (!project) return;
    const data = await projectService.repairNetwork(project.id);
    setRecord({ loading: false, data, refreshedAt: Date.now() });
  }, [project]);

  const setLimits = useCallback(
    async (limits: ContainerLimits) => {
      if (!project) return;
      const data = await projectService.setContainerLimits(project.id, limits);
      setRecord({ loading: false, data, refreshedAt: Date.now() });
    },
    [project],
  );

  const start = useCallback(async () => {
    if (!project) return;
    await projectService.start(project.id);
    await load();
  }, [project, load]);

  const stop = useCallback(async () => {
    if (!project) return;
    await projectService.stop(project.id);
    await load();
  }, [project, load]);

  const restart = useCallback(async () => {
    if (!project) return;
    await projectService.restart(project.id);
    await load();
  }, [project, load]);

  return { record, load, repairNetwork, setLimits, start, stop, restart };
}
