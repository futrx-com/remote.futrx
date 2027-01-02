import { useEffect } from "react";
import { desktopService } from "@/core/services/desktopService.ts";

/**
 * In the desktop app, a plain link to another site would replace Remote in its
 * own window, so hand it to the system browser. Links that open a new tab are
 * already routed there by the shell.
 */
export function useDesktopLinks(): void {
  useEffect(() => {
    if (!desktopService.isDesktop) return;
    function onClick(event: MouseEvent) {
      if (event.defaultPrevented || event.button !== 0) return;
      const link = event
        .composedPath()
        .find(
          (node): node is HTMLAnchorElement =>
            node instanceof HTMLAnchorElement && !!node.href,
        );
      if (
        !link ||
        !/^(https?|mailto):$/.test(link.protocol) ||
        link.hostname === location.hostname ||
        link.hostname.endsWith(`.${location.hostname}`) ||
        !/^(_?self)?$/i.test(link.target) ||
        link.hasAttribute("download")
      )
        return;
      event.preventDefault();
      desktopService.openExternal(link.href);
    }
    window.addEventListener("click", onClick);
    return () => window.removeEventListener("click", onClick);
  }, []);
}
