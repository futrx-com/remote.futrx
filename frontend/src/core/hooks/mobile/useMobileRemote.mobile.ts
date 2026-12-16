import { endpoint, request } from "@/core/services/mobile/mobileRemoteService";

const mobileRemote = { endpoint, request };

export function useMobileRemote() {
  return mobileRemote;
}
