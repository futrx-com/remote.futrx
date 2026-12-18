import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import { setupTokenPolicy } from "@/modules/auth/services/setupTokenPolicy.ts";

// Owns the browser lifecycle of the first-boot setup token: capture it once,
// then remove it from the address bar while retaining the in-memory value for
// the eventual claim request.
export function useSetupToken(): string {
  const navigate = useNavigate();
  const [setupToken] = useState(() => setupTokenPolicy.read(location.search));

  useEffect(() => {
    if (!setupToken) return;
    void navigate(
      setupTokenPolicy.strippedUrl(location.pathname, location.search),
      { replace: true },
    );
    // Strip once per token; `navigate` changes identity on every URL change.
  }, [setupToken]);

  return setupToken;
}
