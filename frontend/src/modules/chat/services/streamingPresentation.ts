import type { HarnessCapabilitiesCatalog } from "@/modules/harnesses/models/harnessCapabilities.ts";

export function streamingPresentationFor(
  catalog: HarnessCapabilitiesCatalog | null,
  provider: string | undefined,
): "blocks" | "tokens" {
  return catalog?.providers.find((candidate) => candidate.provider === provider)
    ?.features?.streamingPresentation === "blocks" ? "blocks" : "tokens";
}
