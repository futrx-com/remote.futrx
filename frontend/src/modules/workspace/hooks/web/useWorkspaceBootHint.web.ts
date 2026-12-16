import { useEffect, useState } from "preact/hooks";
import {
  expectsWorkspace,
  rememberWorkspaceBoot,
} from "@/modules/workspace/state/persistent/web/workspaceBootHint.web.ts";

export function useWorkspaceBootHint(
  authLoading: boolean,
  gateOpen: boolean,
): boolean {
  // Read once per mount so persisting this boot's result cannot change its initial screen.
  const [bootsIntoWorkspace] = useState(expectsWorkspace);
  useEffect(() => {
    if (!authLoading) rememberWorkspaceBoot(gateOpen);
  }, [authLoading, gateOpen]);
  return bootsIntoWorkspace;
}
