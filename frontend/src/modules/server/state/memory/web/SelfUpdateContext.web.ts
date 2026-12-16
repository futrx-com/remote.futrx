import { createContext } from "preact";
import type { SelfUpdateController } from "@/modules/server/hooks/web/useSelfUpdate.web.ts";

/**
 * The workspace's one self-update controller. The sidebar badge and the
 * Updates settings page read the same status rather than polling twice.
 */
export const SelfUpdateContext = createContext<SelfUpdateController | null>(
  null,
);
