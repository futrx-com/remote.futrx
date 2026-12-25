import assert from "node:assert/strict";
import { test } from "vitest";
import { projectSettingsPresentation } from "@/modules/projects/services/projectSettingsPresentation.ts";

const { allowedRequestsSummary, protectedSecretsDescription } =
  projectSettingsPresentation;

test("summarizes what agents may do with a protected secret", () => {
  assert.equal(allowedRequestsSummary([]), "Nothing");
  assert.equal(allowedRequestsSummary(["GET /**"]), "View only");
  assert.equal(allowedRequestsSummary(["GET /**", "* /**"]), "Everything");
  assert.equal(
    allowedRequestsSummary(["GET /**", "POST /servers"]),
    "GET /**, POST /servers",
  );
  assert.equal(
    allowedRequestsSummary(["PUSH /futrx/site", "FETCH /futrx/*"]),
    "Git pull and push for futrx/site, Git pull for futrx/*",
  );
  assert.equal(
    allowedRequestsSummary(["GET /a", "GET /b", "GET /c", "GET /d"]),
    "GET /a, GET /b and 2 more",
  );
});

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
