import { useCallback } from "react";

import { usePreparePushLogout } from "@/modules/notifications/hooks/usePreparePushLogout.web.ts";

/** Revokes this browser's push endpoint before ending the current session. */
export function useAccountSignOut(account: string): () => void {
  const prepareForLogout = usePreparePushLogout();
  return useCallback(() => {
    void prepareForLogout(account)
      .catch(() => {})
      .then(() => window.location.assign("/auth/logout"));
  }, [account, prepareForLogout]);
}
