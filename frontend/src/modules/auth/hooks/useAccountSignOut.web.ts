import { useCallback } from "react";

import { pushSubscriptionService } from "@/modules/notifications/services/pushSubscriptionService.web.ts";

/** Revokes this browser's push endpoint before ending the current session. */
export function useAccountSignOut(account: string): () => void {
  return useCallback(() => {
    void pushSubscriptionService
      .prepareForLogout(account)
      .catch(() => {})
      .then(() => window.location.assign("/auth/logout"));
  }, [account]);
}
