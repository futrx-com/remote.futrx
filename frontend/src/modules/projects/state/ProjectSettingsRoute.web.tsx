import type { VNode } from "preact";
import { ProjectSettingsContext } from "@/modules/projects/state/ProjectSettingsContext.web.ts";
import { useProjectSettingsState } from "@/modules/projects/hooks/useProjectSettingsState.web.ts";
import { ProjectSettingsLayout } from "@/modules/projects/ui/web/settings/ProjectSettingsLayout.web.tsx";

/** `/projects/:projectId/settings/*`: the shared project state around its frame. */
export function ProjectSettingsRoute({ children }: { children?: VNode[] }) {
  const state = useProjectSettingsState();
  return (
    <ProjectSettingsContext.Provider value={state.context}>
      <ProjectSettingsLayout state={state}>{children}</ProjectSettingsLayout>
    </ProjectSettingsContext.Provider>
  );
}
