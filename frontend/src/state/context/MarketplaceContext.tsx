import { createContext, type ComponentChildren } from "preact";
import { useEffect, useContext, useCallback, useRef, useState } from "preact/hooks";
import { applicationsApi } from "../../api/applicationsApi";
import type { MarketplaceListing } from "../../models/application";
import { usePeriodicUpdateCheck } from "../hooks/server/usePeriodicUpdateCheck";

function useDiscovery(enabled: boolean) {
  const [apps, setApps] = useState<MarketplaceListing[]>([]);
  const [error, setError] = useState("");
  const request = useRef(0);
  const lastAttempt = useRef<number | null>(null);
  const refresh = useCallback(async () => {
    if (!enabled) return;
    const sequence = ++request.current;
    lastAttempt.current = Date.now();
    try {
      const listings = await applicationsApi.marketplace();
      if (sequence === request.current) {
        setApps(listings);
        setError("");
      }
    } catch (cause) {
      if (sequence === request.current) setError((cause as Error).message);
    }
  }, [enabled]);
  useEffect(() => {
    if (enabled) void refresh();
    else { setApps([]); setError(""); }
    return () => { request.current++; };
  }, [enabled, refresh]);
  usePeriodicUpdateCheck(enabled, lastAttempt, refresh);
  return { apps, error, refresh };
}

const Marketplace = createContext<ReturnType<typeof useDiscovery> | null>(null);
export const useMarketplace = () => useContext(Marketplace);
export function MarketplaceProvider({ enabled, children }: { enabled: boolean; children: ComponentChildren }) {
  return <Marketplace.Provider value={useDiscovery(enabled)}>{children}</Marketplace.Provider>;
}
