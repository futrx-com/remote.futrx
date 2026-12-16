import assert from "node:assert/strict";
import { test } from "vitest";
import type {
  AgentAuthProvider,
  PairedHarnessFamily,
} from "@/core/models/auth.ts";
import { ACCOUNT_LABEL_MAX_LENGTH } from "@/modules/harnesses/constants/web/accounts.web.ts";
import { pairedProviderForm } from "@/modules/harnesses/services/web/pairedProviderForm.web.ts";

function paired(
  family: string,
  vendor: string,
  saved: "none" | "authenticated" | "account" = "none",
): AgentAuthProvider {
  const familyLabel = family === "withclaude" ? "Claude Code" : "Codex";
  return {
    provider: `${family}-${vendor.toLowerCase()}`,
    label: `${vendor} (${familyLabel})`,
    executionScopes: ["project"],
    pairing: { family, familyLabel, vendor },
    authentication: {
      mode: "managed-api-key",
      satisfiesAccessGate: false,
      apiKey: {
        createUrl: "https://example.test/keys",
        createLabel: `Get a ${vendor} API key`,
        credentialLabel: `${vendor} API key`,
      },
    },
    status: {
      authenticated: saved === "authenticated",
      login: { active: false },
      accounts: {
        items:
          saved === "account"
            ? [{ id: "a1", label: vendor, active: true }]
            : [],
      },
    },
  };
}

function family(
  id: string,
  providers: AgentAuthProvider[],
): PairedHarnessFamily {
  return {
    family: id,
    familyLabel: id === "withclaude" ? "Claude Code" : "Codex",
    providers,
  };
}

test("addable lists only the vendors without a saved key, in catalog order", () => {
  const claude = family("withclaude", [
    paired("withclaude", "MiniMax", "authenticated"),
    paired("withclaude", "GLM"),
    paired("withclaude", "DeepSeek", "account"),
    paired("withclaude", "Kimi"),
  ]);
  assert.deepEqual(
    pairedProviderForm.addable(claude).map((entry) => entry.provider),
    ["withclaude-glm", "withclaude-kimi"],
  );
  assert.deepEqual(pairedProviderForm.addable(undefined), []);
});

test("allAdded holds only once every vendor of every family is saved", () => {
  const claude = family("withclaude", [
    paired("withclaude", "MiniMax", "authenticated"),
  ]);
  const codexOpen = family("withcodex", [paired("withcodex", "MiniMax")]);
  const codexDone = family("withcodex", [
    paired("withcodex", "MiniMax", "account"),
  ]);
  assert.equal(pairedProviderForm.allAdded([claude, codexOpen]), false);
  assert.equal(pairedProviderForm.allAdded([claude, codexDone]), true);
});

test("initialFamily opens on the first family with a vendor left to add", () => {
  const claudeDone = family("withclaude", [
    paired("withclaude", "MiniMax", "authenticated"),
  ]);
  const claudeOpen = family("withclaude", [paired("withclaude", "MiniMax")]);
  const codexOpen = family("withcodex", [paired("withcodex", "MiniMax")]);
  const codexDone = family("withcodex", [
    paired("withcodex", "MiniMax", "authenticated"),
  ]);
  assert.equal(
    pairedProviderForm.initialFamily([claudeOpen, codexOpen]),
    "withclaude",
  );
  assert.equal(
    pairedProviderForm.initialFamily([claudeDone, codexOpen]),
    "withcodex",
  );
  assert.equal(
    pairedProviderForm.initialFamily([claudeDone, codexDone]),
    "withclaude",
  );
  assert.equal(pairedProviderForm.initialFamily([]), "");
});

test("vendor names and key labels fall back to the harness label", () => {
  const minimax = paired("withclaude", "MiniMax");
  assert.equal(pairedProviderForm.vendorName(minimax), "MiniMax");
  assert.equal(pairedProviderForm.credentialLabel(minimax), "MiniMax API key");

  const bare: AgentAuthProvider = {
    ...minimax,
    pairing: undefined,
    authentication: { mode: "managed-api-key", satisfiesAccessGate: false },
  };
  assert.equal(pairedProviderForm.vendorName(bare), "MiniMax (Claude Code)");
  assert.equal(
    pairedProviderForm.credentialLabel(bare),
    "MiniMax (Claude Code) API key",
  );
});

test("defaultLabel is the vendor's name, kept within the label limit", () => {
  assert.equal(
    pairedProviderForm.defaultLabel(paired("withclaude", "MiniMax")),
    "MiniMax",
  );
  const long = pairedProviderForm.defaultLabel(
    paired("withclaude", "V".repeat(ACCOUNT_LABEL_MAX_LENGTH + 10)),
  );
  assert.equal(long.length, ACCOUNT_LABEL_MAX_LENGTH);
});

test("labelAfterPick follows the pick until the admin types their own label", () => {
  const minimax = paired("withclaude", "MiniMax");
  const glm = paired("withclaude", "GLM");
  assert.equal(
    pairedProviderForm.labelAfterPick("", undefined, minimax),
    "MiniMax",
  );
  assert.equal(pairedProviderForm.labelAfterPick("  ", minimax, glm), "GLM");
  assert.equal(
    pairedProviderForm.labelAfterPick("MiniMax", minimax, glm),
    "GLM",
  );
  assert.equal(
    pairedProviderForm.labelAfterPick("Team key", minimax, glm),
    "Team key",
  );
  assert.equal(
    pairedProviderForm.labelAfterPick("Team key", undefined, glm),
    "Team key",
  );
});

test("canSubmit needs both a label and a key", () => {
  assert.equal(pairedProviderForm.canSubmit("MiniMax", "sk-1"), true);
  assert.equal(pairedProviderForm.canSubmit(" ", "sk-1"), false);
  assert.equal(pairedProviderForm.canSubmit("MiniMax", "  "), false);
});
