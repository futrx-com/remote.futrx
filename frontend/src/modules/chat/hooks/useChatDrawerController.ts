import { useEffect, useState } from "preact/hooks";

export function useChatDrawerController({ chatId }: { chatId: string }) {
  const [historyOpen, setHistoryOpen] = useState(false);
  const [extensionDrawerId, setExtensionDrawerId] = useState<string | null>(
    null,
  );

  useEffect(() => {
    setHistoryOpen(false);
    setExtensionDrawerId(null);
  }, [chatId]);

  function openHistory() {
    setExtensionDrawerId(null);
    setHistoryOpen(true);
  }

  function openExtensionDrawer(drawerId: string) {
    setHistoryOpen(false);
    setExtensionDrawerId(drawerId);
  }

  return {
    historyOpen,
    extensionDrawerId,
    openHistory,
    openExtensionDrawer,
    closeHistory: () => setHistoryOpen(false),
    closeExtensionDrawer: () => setExtensionDrawerId(null),
  };
}
