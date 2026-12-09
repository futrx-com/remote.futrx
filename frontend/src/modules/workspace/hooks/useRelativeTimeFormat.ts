import { relativeTimeService } from "@/modules/workspace/services/relativeTimeService.ts";

const relativeTimeFormat = { relativeTimeService };

export function useRelativeTimeFormat() {
  return relativeTimeFormat;
}
