import { useEffect } from "react";
import { useStore } from "zustand";
import { appLifecycleService } from "@/core/state/memory/appLifecycle";
import { secretsToReplaceStore } from "@/modules/projects/state/secretsToReplaceStore.ts";

const RELOAD_AFTER_MS = 60_000;

/**
 * The secrets the signed-in user should replace, and a way to close that
 * notice for good. The server moves them shortly after an update, so an app
 * that was open all along asks again when the user comes back to it.
 */
export function useSecretsToReplace(signedIn: boolean) {
  const { projects, load, dismiss } = useStore(secretsToReplaceStore);

  useEffect(() => {
    if (!signedIn) return;
    let asked = 0;
    const ask = () => {
      const now = Date.now();
      if (now - asked < RELOAD_AFTER_MS || !appLifecycleService.isVisible()) {
        return;
      }
      asked = now;
      void load();
    };
    ask();
    return appLifecycleService.subscribe(ask);
  }, [signedIn, load]);

  return { projects: signedIn ? projects : [], dismiss };
}
