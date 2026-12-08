import { useStore } from "zustand";
import { useEffect } from "preact/hooks";
import { workspaceService } from "@/modules/workspace/services/workspaceService.ts";
import type {
  WorkspaceSnapshot,
  WorkspaceStoreActions,
} from "@/modules/workspace/models/workspace.ts";
import { createWorkspaceStore } from "@/modules/workspace/state/memory/workspaceStore.ts";

interface WorkspaceFeed
  extends WorkspaceSnapshot, Pick<WorkspaceStoreActions, "seedChat"> {}

// One feed for the whole app. The concrete socket is wired here rather than
// inside the store so the store stays free of the api layer and testable.
const workspaceStore = createWorkspaceStore(workspaceService.subscribe);

// Defined once with the store, so a caller may list it as an effect or callback
// dependency without churning.
const seedChat = workspaceStore.getState().seedChat;

/** The chats and projects the server is pushing. */
export function useWorkspaceData(enabled: boolean): WorkspaceFeed {
  const snapshot = useStore(workspaceStore, (state) => state.snapshot);

  useEffect(() => {
    workspaceStore.getState().setConnected(enabled);
    return () => {
      workspaceStore.getState().setConnected(false);
    };
  }, [enabled]);

  return { ...snapshot, seedChat };
}
