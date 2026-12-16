import { useCallback, useState } from "preact/hooks";
import { projectService } from "@/modules/projects/services/web/projectService.web.ts";
import type {
  ContainerApp,
  CreatedProjectShare,
  ProjectDataLoadSignal,
  ProjectMeta,
  SharesRecord,
} from "@/modules/projects/models/project.ts";
import { projectShareService } from "@/modules/projects/services/web/projectShareService.web.ts";

/**
 * Public preview links for one project, alongside the container's listening
 * ports so the UI can offer a share action per discovered app.
 */
export function useProjectShares(project: ProjectMeta | null) {
  const [record, setRecord] = useState<SharesRecord>({ loading: false });

  const load = useCallback(
    async (signal?: ProjectDataLoadSignal) => {
      if (!project) {
        setRecord({ loading: false });
        return;
      }
      setRecord((current) => ({ ...current, loading: true, error: undefined }));
      try {
        // Port discovery runs `ss` inside the container, so it fails whenever
        // the project is stopped. That must not hide existing links.
        const [data, apps] = await Promise.all([
          projectService.listShares(project.id),
          projectService.listApps(project.id).catch(() => [] as ContainerApp[]),
        ]);
        if (signal?.cancelled) return;
        setRecord({ loading: false, data, apps });
      } catch (error) {
        if (signal?.cancelled) return;
        setRecord({ loading: false, error: (error as Error).message });
      }
    },
    [project],
  );

  const create = useCallback(
    async (
      port: number,
      ttlHours: number,
      label?: string,
    ): Promise<CreatedProjectShare> => {
      if (!project) throw new Error("No project selected.");
      const created = await projectService.createShare(project.id, {
        port,
        ttlHours,
        label,
      });
      const metadata = { ...created, url: undefined };
      setRecord((current) => ({
        ...current,
        loading: false,
        // The url is the one-time secret; it never enters the stored list.
        data: projectShareService.add(current.data ?? [], metadata),
      }));
      return created;
    },
    [project],
  );

  const revoke = useCallback(
    async (shareId: string) => {
      if (!project) return;
      await projectService.revokeShare(project.id, shareId);
      setRecord((current) => ({
        ...current,
        loading: false,
        data: projectShareService.remove(current.data ?? [], shareId),
      }));
    },
    [project],
  );

  return { record, load, create, revoke };
}
