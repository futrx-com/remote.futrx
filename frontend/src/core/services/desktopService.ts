import { desktopBridge } from "@/core/transport/shell/desktopBridge.ts";

// What hooks and state may ask of the desktop app. Outside it, the actions
// meant for the web UI do nothing.
export const desktopService = {
  isDesktop: desktopBridge.available,
  savedServer: desktopBridge.savedServer,
  connect: desktopBridge.connect,
  canCancel: desktopBridge.canCancel,
  cancelAccount(): void {
    void desktopBridge.cancelAccount().catch(() => {});
  },

  async notify(title: string, body: string): Promise<void> {
    if (desktopBridge.available) await desktopBridge.notify(title, body);
  },
  setBadge(count: number): void {
    if (desktopBridge.available)
      void desktopBridge.setBadge(count).catch(() => {});
  },
  openExternal(url: string): void {
    if (desktopBridge.available)
      void desktopBridge.openExternal(url).catch(() => {});
  },
  changeServer(): void {
    if (desktopBridge.available)
      void desktopBridge.changeServer().catch(() => {});
  },
};
