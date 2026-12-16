import { useCallback, useState } from "preact/hooks";
import { projectService } from "@/modules/projects/services/web/projectService.web.ts";
import type {
  AccessRecord,
  ProjectDataLoadSignal,
  ProjectMeta,
} from "@/modules/projects/models/project.ts";

export function useProjectAccess(project: ProjectMeta | null) {
  const [record, setRecord] = useState<AccessRecord>({ loading: false });

  const load = useCallback(
    async (signal?: ProjectDataLoadSignal) => {
      if (!project) {
        setRecord({ loading: false });
        return;
      }
      setRecord((current) => ({ ...current, loading: true, error: undefined }));
      try {
        const data = await projectService.listAccess(project.id);
        if (signal?.cancelled) return;
        setRecord({ loading: false, data });
      } catch (error) {
        if (signal?.cancelled) return;
        setRecord({ loading: false, error: (error as Error).message });
      }
    },
    [project],
  );

  const add = useCallback(
    async (email: string) => {
      if (!project) return;
      const { email: added } = await projectService.addAccess(
        project.id,
        email,
      );
      setRecord((current) => {
        const next = current.data ? [...current.data] : [];
        if (!next.includes(added)) next.push(added);
        next.sort();
        return { loading: false, data: next };
      });
    },
    [project],
  );

  const remove = useCallback(
    async (email: string) => {
      if (!project) return;
      await projectService.removeAccess(project.id, email);
      setRecord((current) => ({
        loading: false,
        data: current.data?.filter((member) => member !== email) ?? [],
      }));
    },
    [project],
  );

  return { record, load, add, remove };
}
