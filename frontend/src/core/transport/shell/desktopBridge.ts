// The only file that talks to the desktop shell. The commands are defined in
// config/desktop/src/commands.rs, and the shell decides which page may call
// which. In a browser there is no shell: check `available` first.
import { invoke, isTauri } from "@tauri-apps/api/core";

export const desktopBridge = {
  available: isTauri(),
  savedServer: () => invoke<string | null>("saved_server"),
  connect: (address: string) => invoke<void>("connect", { address }),
  canCancel: () => invoke<boolean>("can_cancel"),
  cancelAccount: () => invoke<void>("cancel_account"),
  notify: (title: string, body: string) =>
    invoke<void>("notify", { title, body }),
  setBadge: (count: number) => invoke<void>("set_badge", { count }),
  openExternal: (url: string) => invoke<void>("open_external", { url }),
  changeServer: () => invoke<void>("change_server"),
};
