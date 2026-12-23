import { safeAreaStyle } from "@/core/services/safeAreaInsets.web.ts";
export type { SafeAreaEdge } from "@/core/services/safeAreaInsets.web.ts";

const safeAreaInsets = { safeAreaStyle };

export function useSafeAreaInsets() {
  return safeAreaInsets;
}
