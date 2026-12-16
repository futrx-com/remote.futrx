import assert from "node:assert/strict";
import { test } from "vitest";
import type { HarnessCapabilitiesCatalog } from "@/core/models/harnessCapabilities.ts";
import { streamingPresentationFor } from "@/modules/chat/services/web/streamingPresentation.web.ts";

test("uses provider policy and falls back to tokens when support is absent", () => {
  const catalog = {
    providers: [
      { provider: "claude", features: { streamingPresentation: "blocks" } },
      {
        provider: "future-agent",
        features: { streamingPresentation: "tokens" },
      },
    ],
  } as HarnessCapabilitiesCatalog;

  assert.equal(streamingPresentationFor(catalog, "claude"), "blocks");
  assert.equal(streamingPresentationFor(catalog, "future-agent"), "tokens");
  assert.equal(streamingPresentationFor(catalog, "missing-agent"), "tokens");
  assert.equal(streamingPresentationFor(null, "claude"), "tokens");
});
