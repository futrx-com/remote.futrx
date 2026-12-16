import { useEffect, useState } from "preact/hooks";
import { useLocation } from "preact-iso";
import { setupTokenPolicy } from "@/modules/auth/services/web/setupTokenPolicy.web.ts";

// Owns the browser lifecycle of the first-boot setup token: capture it once,
// then remove it from the address bar while retaining the in-memory value for
// the eventual claim request.
export function useSetupToken(): string {
  const { route } = useLocation();
  const [setupToken] = useState(() => setupTokenPolicy.read(location.search));

  useEffect(() => {
    if (!setupToken) return;
    route(
      setupTokenPolicy.strippedUrl(location.pathname, location.search),
      true,
    );
    // Strip once per token; `route` changes identity on every URL change.
  }, [setupToken]);

  return setupToken;
}
