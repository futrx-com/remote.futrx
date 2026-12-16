import { safeAreaStyle } from "@/core/services/web/safeAreaInsets.web.ts";
export type { SafeAreaEdge } from "@/core/services/web/safeAreaInsets.web.ts";

const safeAreaInsets = { safeAreaStyle };

export function useSafeAreaInsets() {
  return safeAreaInsets;
}
