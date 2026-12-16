import { usageRangeService } from "@/modules/usage/services/usageRangeService.web.ts";

const usageRange = { usageRangeService };

export function useUsageRangeFormat() {
  return usageRange;
}
