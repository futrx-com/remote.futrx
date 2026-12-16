import { createStore } from "zustand/vanilla";
import type { ChatJumpRequestState } from "@/core/models/web/conversationSearch.web.ts";

// The sidebar's search asks for a jump, and the chat consumes it once its
// history is ready. A newer request replaces any earlier pending jump.
export const chatJumpRequestStore = createStore<ChatJumpRequestState>()(
  (set, get) => ({
    pending: null,
    request: (jump) => set({ pending: jump }),
    peek: (chatId) => {
      const { pending } = get();
      return pending?.chatId === chatId ? pending : null;
    },
    take: (jump) => {
      if (get().pending !== jump) return false;
      set({ pending: null });
      return true;
    },
  }),
);
