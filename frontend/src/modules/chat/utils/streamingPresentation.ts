import type { HarnessCapabilitiesCatalog } from "@/core/models/harnessCapabilities.ts";

export function streamingPresentationFor(
  catalog: HarnessCapabilitiesCatalog | null,
  provider: string | undefined,
): "blocks" | "tokens" {
  return catalog?.providers.find((candidate) => candidate.provider === provider)
    ?.features?.streamingPresentation === "blocks"
    ? "blocks"
    : "tokens";
}
