import { nativePush } from "@/modules/notifications/state/nativePush";

export function useDisableNativePush() {
  return nativePush.disable;
}
