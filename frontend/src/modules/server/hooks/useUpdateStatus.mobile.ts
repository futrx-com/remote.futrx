import { selfUpdateRequestService } from "@/modules/server/services/selfUpdateRequestService.ts";

export function useUpdateStatus() {
  return selfUpdateRequestService.status;
}
