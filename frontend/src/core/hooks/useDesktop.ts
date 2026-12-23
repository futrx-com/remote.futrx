import { desktopService } from "@/core/services/desktopService.ts";

/** Whether this page runs inside the desktop app, and how to leave its server. */
export function useDesktop() {
  return {
    isDesktop: desktopService.isDesktop,
    changeServer: desktopService.changeServer,
  };
}
