import { useContext } from "preact/hooks";
import { WorkspaceContext } from "@/modules/workspace/state/memory/web/WorkspaceContext.web.tsx";
import type { WorkspaceContextValue } from "@/modules/workspace/state/memory/web/WorkspaceContext.web.tsx";

/** Reads the Workspace state; components use this instead of the context itself. */
export function useWorkspaceContext(): WorkspaceContextValue {
  const value = useContext(WorkspaceContext);
  if (!value)
    throw new Error(
      "useWorkspaceContext must be used inside WorkspaceProvider",
    );
  return value;
}
