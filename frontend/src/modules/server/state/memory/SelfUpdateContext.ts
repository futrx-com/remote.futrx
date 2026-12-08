import { createContext } from "preact";
import { useContext } from "preact/hooks";
import type { SelfUpdateController } from "@/modules/server/hooks/useSelfUpdate.ts";

/**
 * The workspace's one self-update controller. The sidebar badge and the
 * Updates settings page read the same status rather than polling twice.
 */
export const SelfUpdateContext = createContext<SelfUpdateController | null>(null);

export function useSelfUpdateContext(): SelfUpdateController {
  const value = useContext(SelfUpdateContext);
  if (!value) throw new Error("useSelfUpdateContext must be used inside the workspace");
  return value;
}
