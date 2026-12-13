import assert from "node:assert/strict";
import { test } from "vitest";
import type { HarnessCapabilitiesCatalog } from "@/core/models/harnessCapabilities.ts";
import { agentCapabilityState } from "@/modules/chat/services/agentCapabilityState.ts";

const catalog: HarnessCapabilitiesCatalog = {
  providers: [
    {
      provider: "codex",
      label: "Codex",
      source: "live",
      defaultMode: "default",
      features: {
        sessions: { resume: true, fork: true },
        skills: "dollar-mention",
        applicationTools: true,
        executionPolicies: true,
      },
      modes: [
        { value: "default", label: "Default" },
        { value: "plan", label: "Plan" },
      ],
      models: [
        {
          id: "",
          label: "Auto",
          reasoningEfforts: [
            { value: "", label: "Auto" },
            { value: "medium", label: "Medium" },
          ],
          serviceTiers: [{ value: "", label: "Auto" }],
        },
        {
          id: "gpt-fast",
          label: "GPT Fast",
          reasoningEfforts: [
            { value: "", label: "Auto" },
            { value: "low", label: "Low" },
          ],
          serviceTiers: [
            { value: "", label: "Auto" },
            { value: "priority", label: "Fast" },
          ],
        },
      ],
    },
  ],
};

test("resolves thinking and speed from the selected model", () => {
  const state = agentCapabilityState.resolve(
    catalog,
    "codex",
    "gpt-fast",
    false,
  );
  assert.deepEqual(
    state.reasoningEffortOptions.map((option) => option.value),
    ["", "low"],
  );
  assert.deepEqual(
    state.serviceTierOptions.map((option) => option.value),
    ["", "priority"],
  );
  assert.deepEqual(
    state.modeOptions.map((option) => option.value),
    ["default", "plan"],
  );
  assert.equal(state.supportsExecutionPolicies, true);
});

test("falls back to the auto model for an unknown saved model", () => {
  const state = agentCapabilityState.resolve(
    catalog,
    "codex",
    "retired-model",
    false,
  );
  assert.deepEqual(
    state.reasoningEffortOptions.map((option) => option.value),
    ["", "medium"],
  );
});

test("does not present the current selection as a model while the catalog loads", () => {
  const state = agentCapabilityState.resolve(null, "claude", "", true);
  assert.deepEqual(state.modelOptions, []);
});

test("disables providers with a known login requirement", () => {
  const reason = "Log in to Codex in Settings before selecting it.";
  const state = agentCapabilityState.resolve(catalog, "codex", "", false, {
    codex: reason,
  });

  assert.deepEqual(state.providerOptions, [
    {
      value: "codex",
      label: "Codex",
      disabled: true,
      disabledReason: reason,
      models: [
        { value: "", label: "Auto", sub: "available model" },
        { value: "gpt-fast", label: "GPT Fast", sub: "available model" },
      ],
    },
  ]);
});

test("keeps providers selectable when authentication is unknown", () => {
  const state = agentCapabilityState.resolve(catalog, "codex", "", false);

  assert.deepEqual(state.providerOptions, [
    {
      value: "codex",
      label: "Codex",
      disabled: false,
      disabledReason: undefined,
      models: [
        { value: "", label: "Auto", sub: "available model" },
        { value: "gpt-fast", label: "GPT Fast", sub: "available model" },
      ],
    },
  ]);
});

test("keeps a saved provider available when discovery temporarily omits it", () => {
  const state = agentCapabilityState.resolve(catalog, "claude", "opus", false);

  assert.deepEqual(state.providerOptions.at(-1), {
    value: "claude",
    label: "Claude",
    disabled: false,
    disabledReason: undefined,
    models: [{ value: "opus", label: "opus", sub: "current selection" }],
  });
  assert.deepEqual(state.modelOptions, [
    { value: "opus", label: "opus", sub: "current selection" },
  ]);
});

test("keeps a managed API-key provider locked until its credential exists", () => {
  const withMiniMax: HarnessCapabilitiesCatalog = {
    providers: [
      ...catalog.providers,
      {
        provider: "minimax",
        label: "MiniMax",
        source: "fallback",
        authentication: {
          mode: "managed-api-key",
          satisfiesAccessGate: false,
          apiKey: {
            createUrl: "https://platform.minimax.io/subscribe/token-plan",
            createLabel: "Get a MiniMax Token Plan subscription key",
            credentialLabel: "MiniMax Token Plan subscription key",
          },
        },
        features: {
          sessions: { resume: true, fork: true },
          skills: "dollar-mention",
          applicationTools: true,
          executionPolicies: true,
        },
        models: [
          {
            id: "MiniMax-M3",
            label: "MiniMax M3",
            reasoningEfforts: [],
            serviceTiers: [],
          },
        ],
        modes: [],
      },
    ],
  };

  const state = agentCapabilityState.resolve(
    withMiniMax,
    "minimax",
    "MiniMax-M3",
    false,
    {
      minimax:
        "Sign in to MiniMax in Settings → Harnesses, then refresh models.",
    },
  );

  assert.deepEqual(
    state.providerOptions.map((option) => option.value),
    ["codex", "minimax"],
  );
  assert.equal(state.providerOptions[1].disabled, true);
  assert.equal(
    state.providerOptions[1].disabledReason,
    "Sign in to MiniMax in Settings → Harnesses, then refresh models.",
  );
  assert.equal(state.providerCapabilities?.provider, "minimax");
  assert.equal(state.supportsExecutionPolicies, true);
});

test("hides execution policies when the selected provider does not advertise them", () => {
  const withoutExecutionPolicies: HarnessCapabilitiesCatalog = {
    providers: [
      {
        ...catalog.providers[0],
        provider: "claude",
        label: "Claude",
        features: {
          ...catalog.providers[0].features!,
          executionPolicies: false,
        },
      },
    ],
  };

  const state = agentCapabilityState.resolve(
    withoutExecutionPolicies,
    "claude",
    "",
    false,
  );
  assert.equal(state.supportsExecutionPolicies, false);
});

test("corrects selections unsupported by a live catalog", () => {
  const state = agentCapabilityState.resolve(
    catalog,
    "codex",
    "gpt-fast",
    false,
  );
  assert.deepEqual(
    agentCapabilityState.corrections(state, {
      mode: "retired-mode",
      reasoningEffort: "ultra",
      serviceTier: "slow",
    }),
    { mode: "default", reasoningEffort: "", serviceTier: "" },
  );
});

test("preserves selections when discovery used a fallback catalog", () => {
  const fallbackCatalog: HarnessCapabilitiesCatalog = {
    providers: [{ ...catalog.providers[0], source: "fallback" }],
  };
  const state = agentCapabilityState.resolve(
    fallbackCatalog,
    "codex",
    "gpt-fast",
    false,
  );
  assert.deepEqual(
    agentCapabilityState.corrections(state, {
      mode: "retired-mode",
      reasoningEffort: "ultra",
      serviceTier: "slow",
    }),
    {},
  );
});

test("corrects to the provider default only when the provider offers it", () => {
  const strayDefault: HarnessCapabilitiesCatalog = {
    providers: [{ ...catalog.providers[0], defaultMode: "retired-default" }],
  };
  const state = agentCapabilityState.resolve(
    strayDefault,
    "codex",
    "gpt-fast",
    false,
  );

  // "retired-default" is not in modeOptions, so correcting to it would fail the
  // same check next pass and re-issue forever. Fall back to an offered mode.
  assert.deepEqual(
    agentCapabilityState.corrections(state, {
      mode: "retired-mode",
      reasoningEffort: "",
      serviceTier: "",
    }),
    { mode: "default" },
  );
});

test("leaves an unsupported mode uncorrected when the provider offers no modes", () => {
  const withoutModes: HarnessCapabilitiesCatalog = {
    providers: [{ ...catalog.providers[0], modes: [], defaultMode: "" }],
  };
  const state = agentCapabilityState.resolve(
    withoutModes,
    "codex",
    "gpt-fast",
    false,
  );

  // No offered mode can satisfy the check, so emitting one would loop.
  assert.deepEqual(
    agentCapabilityState.corrections(state, {
      mode: "retired-mode",
      reasoningEffort: "",
      serviceTier: "",
    }),
    {},
  );
});

test("every emitted mode correction is one the provider offers", () => {
  for (const modes of [
    [],
    [{ value: "plan", label: "Plan" }],
    [
      { value: "default", label: "Default" },
      { value: "plan", label: "Plan" },
    ],
  ]) {
    for (const defaultMode of ["", "default", "not-offered"]) {
      const provider: HarnessCapabilitiesCatalog = {
        providers: [{ ...catalog.providers[0], modes, defaultMode }],
      };
      const state = agentCapabilityState.resolve(
        provider,
        "codex",
        "gpt-fast",
        false,
      );
      const { mode } = agentCapabilityState.corrections(state, {
        mode: "retired-mode",
        reasoningEffort: "",
        serviceTier: "",
      });
      if (mode !== undefined) {
        assert.ok(
          modes.some((option) => option.value === mode),
          `correction ${mode} is not offered by the provider`,
        );
      }
    }
  }
});

test("offers a paired harness once it has a saved key, or while the chat uses it", () => {
  const pairedCatalog: HarnessCapabilitiesCatalog = {
    providers: [
      ...catalog.providers,
      ...["withclaude-minimax", "withclaude-glm"].map((provider) => ({
        provider,
        label: provider,
        source: "live" as const,
        pairing: {
          family: "withclaude",
          familyLabel: "Claude Code",
          vendor: provider,
        },
        modes: [],
        models: [
          { id: "m", label: "M", reasoningEfforts: [], serviceTiers: [] },
        ],
      })),
    ],
  };
  const offered = (provider: string, listed?: ReadonlySet<string>) =>
    agentCapabilityState
      .resolve(pairedCatalog, provider, "", false, {}, listed)
      .providerOptions.map((option) => option.value);

  assert.deepEqual(offered("codex", new Set(["codex", "withclaude-minimax"])), [
    "codex",
    "withclaude-minimax",
  ]);
  assert.deepEqual(offered("withclaude-glm", new Set(["codex"])), [
    "codex",
    "withclaude-glm",
  ]);
  assert.deepEqual(offered("codex", new Set()), ["codex"]);
  assert.deepEqual(offered("codex"), [
    "codex",
    "withclaude-minimax",
    "withclaude-glm",
  ]);
});
