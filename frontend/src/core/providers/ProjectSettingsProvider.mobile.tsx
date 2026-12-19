import type { ReactNode } from "react";
import { ProjectSettingsContext } from "@/modules/projects/state/ProjectSettingsContext.ts";
import {
  useProjectSettingsState,
  type ProjectSettingsSource,
  type ProjectSettingsState,
} from "@/modules/projects/hooks/useProjectSettingsState.ts";

/** Shares one project's settings state with the pages inside its frame; native has no router to do it. */
export function ProjectSettingsProvider({
  source,
  children,
}: {
  source: ProjectSettingsSource;
  children: (state: ProjectSettingsState) => ReactNode;
}) {
  const state = useProjectSettingsState(source);
  return (
    <ProjectSettingsContext.Provider value={state.context}>
      {children(state)}
    </ProjectSettingsContext.Provider>
  );
}
