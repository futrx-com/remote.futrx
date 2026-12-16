import { relativeTimeService } from "@/modules/workspace/services/web/relativeTimeService.web.ts";

const relativeTimeFormat = { relativeTimeService };

export function useRelativeTimeFormat() {
  return relativeTimeFormat;
}
