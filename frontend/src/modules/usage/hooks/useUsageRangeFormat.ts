import { usageRangeService } from "@/modules/usage/services/usageRangeService.ts";

const usageRange = { usageRangeService };

export function useUsageRangeFormat() {
  return usageRange;
}
