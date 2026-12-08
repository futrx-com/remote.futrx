import type { HarnessCapabilityCatalogSnapshot } from "@/core/models/harnessCapabilities.ts";

export const EMPTY_HARNESS_CAPABILITY_CATALOG_SNAPSHOT: HarnessCapabilityCatalogSnapshot =
  {
    catalog: null,
    loading: false,
    refreshing: false,
    error: "",
  };
