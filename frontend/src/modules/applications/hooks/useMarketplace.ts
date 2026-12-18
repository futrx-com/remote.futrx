import { useContext } from "react";
import { MarketplaceContext } from "@/modules/applications/state/marketplaceValue.ts";

export const useMarketplace = () => useContext(MarketplaceContext);
