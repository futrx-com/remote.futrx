import { turnInsightService } from "@/modules/chat/services/turnInsightService.ts";

const turnInsights = { turnInsightService };

export function useTurnInsights() {
  return turnInsights;
}
