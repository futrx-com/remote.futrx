import { type ReactNode } from "react";
import { useEffect, useCallback, useRef, useState } from "react";
import { applicationsService } from "@/modules/applications/services/applicationsService.ts";
import type { MarketplaceListing } from "@/modules/applications/models/application.ts";
import type { MarketplaceValue } from "@/modules/applications/state/marketplaceValue.ts";
import { usePeriodicUpdateCheck } from "@/modules/server/hooks/usePeriodicUpdateCheck.ts";

import { MarketplaceContext } from "@/modules/applications/state/marketplaceValue.ts";

function useDiscovery(enabled: boolean): MarketplaceValue {
  const [apps, setApps] = useState<MarketplaceListing[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  const request = useRef(0);
  const lastAttempt = useRef<number | null>(null);
  const refresh = useCallback(async () => {
    if (!enabled) return;
    const sequence = ++request.current;
    lastAttempt.current = Date.now();
    try {
      const listings = await applicationsService.marketplace();
      if (sequence === request.current) {
        setApps(listings);
        setError("");
      }
    } catch (cause) {
      if (sequence === request.current) setError((cause as Error).message);
    } finally {
      if (sequence === request.current) setLoaded(true);
    }
  }, [enabled]);
  useEffect(() => {
    if (enabled) void refresh();
    else {
      setApps([]);
      setLoaded(false);
      setError("");
    }
    return () => {
      request.current++;
    };
  }, [enabled, refresh]);
  usePeriodicUpdateCheck(enabled, lastAttempt, refresh);
  const updates = apps.filter((app) => app.installed && app.update);
  return { apps, updates, loaded, error, refresh };
}

export function MarketplaceProvider({
  enabled,
  children,
}: {
  enabled: boolean;
  children: ReactNode;
}) {
  return (
    <MarketplaceContext.Provider value={useDiscovery(enabled)}>
      {children}
    </MarketplaceContext.Provider>
  );
}
