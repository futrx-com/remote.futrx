import {
  endpoint,
  request,
  serverOrigin,
} from "@/core/services/mobileRemoteService.mobile";

const mobileRemote = { endpoint, request, origin: serverOrigin.get };

export function useMobileRemote() {
  return mobileRemote;
}
