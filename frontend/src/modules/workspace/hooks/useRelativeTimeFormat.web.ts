import { relativeTimeService } from "@/modules/workspace/services/relativeTimeService.web.ts";

const relativeTimeFormat = { relativeTimeService };

export function useRelativeTimeFormat() {
  return relativeTimeFormat;
}
