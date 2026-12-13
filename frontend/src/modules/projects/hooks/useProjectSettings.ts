import { useContext } from "preact/hooks";
import { ProjectSettingsContext } from "@/modules/projects/state/memory/ProjectSettingsContext.ts";
import type { ProjectSettingsContextValue } from "@/modules/projects/state/memory/ProjectSettingsContext.ts";

/** Reads the ProjectSettings state; components use this instead of the context itself. */
export function useProjectSettings(): ProjectSettingsContextValue {
  const value = useContext(ProjectSettingsContext);
  if (!value)
    throw new Error(
      "useProjectSettings must be used inside ProjectSettingsLayout",
    );
  return value;
}
