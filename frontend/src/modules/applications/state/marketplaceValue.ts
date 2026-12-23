import { createContext } from "react";
import type { MarketplaceListing } from "@/modules/applications/models/application.ts";

export interface MarketplaceValue {
  apps: MarketplaceListing[];
  updates: MarketplaceListing[];
  loaded: boolean;
  error: string;
  refresh: () => Promise<void>;
}

export const MarketplaceContext = createContext<MarketplaceValue | null>(null);
