import { useContext } from "react";
import { WorkspaceContext } from "@/modules/workspace/state/workspaceValue.ts";
import type { WorkspaceContextValue } from "@/modules/workspace/state/workspaceValue.ts";

/** Reads the Workspace state; components use this instead of the context itself. */
export function useWorkspaceContext(): WorkspaceContextValue {
  const value = useContext(WorkspaceContext);
  if (!value)
    throw new Error(
      "useWorkspaceContext must be used inside WorkspaceProvider",
    );
  return value;
}
