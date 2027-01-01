import { createStore } from "zustand/vanilla";
import { STORAGE_KEYS } from "@/core/constants/storageKeys.ts";
import { browserStorageService } from "@/core/state/persistent/browserStorageService";
import { LIMIT_RESET_CHECK_INTERVAL_MS } from "@/modules/usage/constants/limitResets.ts";
import type { LimitResetState } from "@/modules/usage/models/limitResets.ts";
import { limitResetService } from "@/modules/usage/services/limitResetService.ts";

/** The resets every view shares, and the ones dismissed on this device. */
export const limitResetStore = createStore<LimitResetState>()((set, get) => {
  // Only the newest request may file its answer.
  let latest = 0;

  return {
    accounts: [],
    checkedAt: 0,
    dismissed: readDismissed(),
    attempts: 0,
    load: async ({ fresh = false } = {}) => {
      const { checkedAt } = get();
      if (!fresh && Date.now() - checkedAt < LIMIT_RESET_CHECK_INTERVAL_MS)
        return;
      const request = ++latest;
      set({ checkedAt: Date.now() });
      try {
        const { accounts } = await limitResetService.list(fresh);
        if (request === latest) set({ accounts });
      } catch {
        // Keep the last answer, and ask again at the next look.
        if (request === latest) set({ checkedAt: 0 });
      }
    },
    use: async (reset) => {
      const request = ++latest;
      try {
        const { outcome, accounts } = await limitResetService.use(reset);
        if (request === latest) set({ accounts, checkedAt: Date.now() });
        return outcome;
      } catch (error) {
        // It may have gone through. The server read the plan again.
        set({ checkedAt: 0 });
        void get().load();
        throw error;
      } finally {
        set({ attempts: get().attempts + 1 });
      }
    },
    dismiss: (keys) => {
      browserStorageService.writeJson(STORAGE_KEYS.dismissedLimitResets, keys);
      set({ dismissed: keys });
    },
  };
});

function readDismissed(): string[] {
  const saved = browserStorageService.readJson(
    STORAGE_KEYS.dismissedLimitResets,
  );
  return Array.isArray(saved)
    ? saved.filter((key): key is string => typeof key === "string")
    : [];
}
