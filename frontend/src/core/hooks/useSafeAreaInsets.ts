import { safeAreaStyle } from "@/core/services/safeAreaInsets.ts";
export type { SafeAreaEdge } from "@/core/services/safeAreaInsets.ts";

const safeAreaInsets = { safeAreaStyle };

export function useSafeAreaInsets() {
  return safeAreaInsets;
}
