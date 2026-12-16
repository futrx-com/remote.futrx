import { useEffect, useState } from "preact/hooks";

export function useChatDrawerController({ chatId }: { chatId: string }) {
  const [extensionDrawerId, setExtensionDrawerId] = useState<string | null>(
    null,
  );

  useEffect(() => {
    setExtensionDrawerId(null);
  }, [chatId]);

  return {
    extensionDrawerId,
    openExtensionDrawer: (drawerId: string) => setExtensionDrawerId(drawerId),
    closeExtensionDrawer: () => setExtensionDrawerId(null),
  };
}
