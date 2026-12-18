import { useContext } from "react";
import { SelfUpdateContext } from "@/modules/server/state/SelfUpdateContext.ts";
import type { SelfUpdateController } from "@/modules/server/hooks/useSelfUpdate.ts";

/** Reads the SelfUpdate state; components use this instead of the context itself. */
export function useSelfUpdateContext(): SelfUpdateController {
  const value = useContext(SelfUpdateContext);
  if (!value)
    throw new Error("useSelfUpdateContext must be used inside the workspace");
  return value;
}
