import assert from "node:assert/strict";
import { test } from "vitest";
import { projectSettingsPresentation } from "@/modules/projects/services/projectSettingsPresentation.ts";

const { protectedSecretsDescription } = projectSettingsPresentation;

test("describes the protected secrets list", () => {
  assert.equal(
    protectedSecretsDescription({ loading: true }),
    "Loading protected secrets…",
  );
  assert.equal(
    protectedSecretsDescription({ loading: false, error: "500" }),
    "Protected secrets could not be loaded.",
  );
  assert.equal(
    protectedSecretsDescription({ loading: false, data: [] }),
    "0 protected secrets",
  );
});
