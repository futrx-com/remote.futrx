import { useCallback, useState } from "react";
import { useStore } from "zustand";
import { projectService } from "@/modules/projects/services/projectService.ts";
import type {
  ProjectDataLoadSignal,
  ProjectMeta,
} from "@/modules/projects/models/project.ts";
import type {
  ProtectedSecretInput,
  ProtectedSecretsRecord,
} from "@/modules/projects/models/protectedSecret.ts";
import { secretsToReplaceStore } from "@/modules/projects/state/secretsToReplaceStore.ts";

/** The project's protected secrets, which never include their values. */
export function useProtectedSecrets(project: ProjectMeta | null) {
  const projectId = project?.id ?? null;
  const changed = useStore(secretsToReplaceStore, (state) => state.changed);
  const [state, setState] = useState<{
    projectId: string | null;
    record: ProtectedSecretsRecord;
  }>({ projectId, record: { loading: false } });

  // Tagged with its project, so a late answer never shows in another one.
  const update = useCallback(
    (change: (record: ProtectedSecretsRecord) => ProtectedSecretsRecord) =>
      setState((current) =>
        current.projectId === projectId
          ? { projectId, record: change(current.record) }
          : current,
      ),
    [projectId],
  );

  const load = useCallback(
    async (signal?: ProjectDataLoadSignal) => {
      setState((current) => ({
        projectId,
        record: {
          loading: projectId !== null,
          data:
            current.projectId === projectId ? current.record.data : undefined,
        },
      }));
      if (!projectId) return;
      try {
        const data = await projectService.listProtectedSecrets(projectId);
        if (signal?.cancelled) return;
        update(() => ({ loading: false, data }));
      } catch (error) {
        if (signal?.cancelled) return;
        // Keeps the list, and with it a form that is open for editing.
        update((record) => ({
          loading: false,
          data: record.data,
          error: (error as Error).message,
        }));
      }
    },
    [projectId, update],
  );

  const save = useCallback(
    async (key: string, input: ProtectedSecretInput) => {
      if (!projectId) return;
      const saved = await projectService.setProtectedSecret(
        projectId,
        key,
        input,
      );
      update((record) => ({
        ...record,
        data: [
          ...(record.data ?? []).filter((secret) => secret.key !== saved.key),
          saved,
        ].sort((left, right) => left.key.localeCompare(right.key)),
      }));
      void changed(projectId);
    },
    [projectId, update, changed],
  );

  const remove = useCallback(
    async (key: string) => {
      if (!projectId) return;
      await projectService.deleteProtectedSecret(projectId, key);
      update((record) => ({
        ...record,
        data: record.data?.filter((secret) => secret.key !== key),
      }));
      void changed(projectId);
    },
    [projectId, update, changed],
  );

  const record =
    state.projectId === projectId ? state.record : { loading: true };
  return { record, load, save, remove };
}
