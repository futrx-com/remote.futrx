import type { HarnessCapabilityCatalogSnapshot } from "@/core/models/harnessCapabilities.ts";

export const BUSY_CATALOG_RETRY_MS = 15_000;

export const EMPTY_HARNESS_CAPABILITY_CATALOG_SNAPSHOT: HarnessCapabilityCatalogSnapshot =
  {
    catalog: null,
    loading: false,
    refreshing: false,
    error: "",
  };
