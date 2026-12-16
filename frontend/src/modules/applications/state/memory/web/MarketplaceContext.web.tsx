import { createContext, type ComponentChildren } from "preact";
import {
  useEffect,
  useContext,
  useCallback,
  useRef,
  useState,
} from "preact/hooks";
import { applicationsService } from "@/modules/applications/services/web/applicationsService.web.ts";
import type { MarketplaceListing } from "@/modules/applications/models/application.ts";
import { usePeriodicUpdateCheck } from "@/modules/server/hooks/web/usePeriodicUpdateCheck.web.ts";

function useDiscovery(enabled: boolean) {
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
  return { apps, loaded, error, refresh };
}

const Marketplace = createContext<ReturnType<typeof useDiscovery> | null>(null);
export const useMarketplace = () => useContext(Marketplace);
export function MarketplaceProvider({
  enabled,
  children,
}: {
  enabled: boolean;
  children: ComponentChildren;
}) {
  return (
    <Marketplace.Provider value={useDiscovery(enabled)}>
      {children}
    </Marketplace.Provider>
  );
}
