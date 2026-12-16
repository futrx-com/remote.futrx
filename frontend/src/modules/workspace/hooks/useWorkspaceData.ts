import { useStore } from "zustand";
import { useEffect, useMemo } from "react";
import { createWorkspaceSubscription } from "@/modules/workspace/services/workspaceService";
import { createWorkspaceStore } from "@/modules/workspace/state/memory/workspaceStore";

/** Subscribe to the server's live chat and project summaries. */
export function useWorkspaceData(enabled: boolean, origin?: string) {
  const store = useMemo(
    () => createWorkspaceStore(createWorkspaceSubscription(origin)),
    [origin],
  );
  const snapshot = useStore(store, (state) => state.snapshot);
  const connected = useStore(store, (state) => state.connected);

  useEffect(() => {
    store.getState().setConnected(enabled);
    return () => store.getState().setConnected(false);
  }, [enabled, store]);

  const { seedChat, seedProject } = store.getState();
  return { ...snapshot, connected, seedChat, seedProject };
}
