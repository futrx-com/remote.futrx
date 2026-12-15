import type { VNode } from "preact";
import { ProjectSettingsContext } from "@/modules/projects/state/memory/ProjectSettingsContext.ts";
import { useProjectSettingsState } from "@/modules/projects/hooks/useProjectSettingsState.ts";
import { ProjectSettingsLayout } from "@/modules/projects/ui/web/settings/ProjectSettingsLayout.tsx";

/** `/projects/:projectId/settings/*`: the shared project state around its frame. */
export function ProjectSettingsRoute({ children }: { children?: VNode[] }) {
  const state = useProjectSettingsState();
  return (
    <ProjectSettingsContext.Provider value={state.context}>
      <ProjectSettingsLayout state={state}>{children}</ProjectSettingsLayout>
    </ProjectSettingsContext.Provider>
  );
}
