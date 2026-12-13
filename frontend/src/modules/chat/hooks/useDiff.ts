import { diffService } from "@/modules/chat/services/diffService.ts";

const diff = { diffService };

export function useDiff() {
  return diff;
}
