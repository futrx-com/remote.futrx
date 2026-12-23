import { useLayoutEffect, useRef } from "react";
import { useNavigate } from "react-router";

/**
 * Turns clicks on plain `<a href>` links into client-side navigation when the
 * address is within `scope`. Every other click keeps its browser behaviour.
 */
export function useInAppLinks(scope: RegExp): void {
  const navigate = useNavigate();
  const navigateRef = useRef(navigate);
  navigateRef.current = navigate;

  useLayoutEffect(() => {
    function onClick(event: MouseEvent) {
      if (event.ctrlKey || event.metaKey || event.altKey || event.shiftKey)
        return;
      if (event.button !== 0) return;

      const link = event
        .composedPath()
        .find(
          (node): node is HTMLAnchorElement =>
            node instanceof HTMLAnchorElement && !!node.href,
        );
      const href = link?.getAttribute("href");
      if (
        !link ||
        !href ||
        link.origin !== location.origin ||
        href.startsWith("#") ||
        !/^(_?self)?$/i.test(link.target) ||
        link.hasAttribute("download") ||
        !scope.test(href)
      )
        return;

      event.preventDefault();
      void navigateRef.current(link.href.slice(location.origin.length));
    }

    window.addEventListener("click", onClick);
    return () => window.removeEventListener("click", onClick);
  }, [scope]);
}
