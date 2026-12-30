import assert from "node:assert/strict";
import { test } from "vitest";
import { projectSettingsPresentation } from "@/modules/projects/services/projectSettingsPresentation.ts";

const { protectedSecretsDescription, secretsDescription } =
  projectSettingsPresentation;

test("says that agents can read variables", () => {
  assert.equal(secretsDescription({ loading: true }), "Loading variables…");
  assert.equal(
    secretsDescription({ loading: false, error: "500" }),
    "Variables could not be loaded.",
  );
  assert.equal(
    secretsDescription({ loading: false, data: [] }),
    "Agents can read these · 0 variables",
  );
});

test("says that secrets are protected from agents", () => {
  assert.equal(
    protectedSecretsDescription({ loading: true }),
    "Loading secrets…",
  );
  assert.equal(
    protectedSecretsDescription({ loading: false, error: "500" }),
    "Secrets could not be loaded.",
  );
  assert.equal(
    protectedSecretsDescription({ loading: false, data: [] }),
    "Protected from agents · 0 secrets",
  );
});
