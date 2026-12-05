import type { AgentCapabilitiesCatalog } from "@/modules/agents/models/agentCapabilities.ts";

export function streamingPresentationFor(
  catalog: AgentCapabilitiesCatalog | null,
  provider: string | undefined,
): "blocks" | "tokens" {
  return catalog?.providers.find((candidate) => candidate.provider === provider)
    ?.features?.streamingPresentation === "blocks" ? "blocks" : "tokens";
}
