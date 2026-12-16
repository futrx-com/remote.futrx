import { usageRangeService } from "@/modules/usage/services/web/usageRangeService.web.ts";

const usageRange = { usageRangeService };

export function useUsageRangeFormat() {
  return usageRange;
}
