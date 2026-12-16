import { usageService } from "@/modules/usage/services/web/usageService.web.ts";

/** Rebuilds the usage records from stored chats; returns what was counted. */
export function useUsageRebuild() {
  return usageService.rebuild;
}
