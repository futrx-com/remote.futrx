import { endpoint, request } from "@/core/services/mobileRemoteService.mobile";

const mobileRemote = { endpoint, request };

export function useMobileRemote() {
  return mobileRemote;
}
