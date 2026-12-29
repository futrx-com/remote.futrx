import assert from "node:assert/strict";
import { test } from "vitest";
import type {
  ProtectedSecret,
  ProtectedSecretDraft,
} from "@/modules/projects/models/protectedSecret.ts";
import { protectedSecretForm } from "@/modules/projects/services/protectedSecretForm.ts";

const stored: ProtectedSecret = {
  key: "HETZNER_TOKEN",
  baseUrl: "https://api.hetzner.cloud/v1",
  outsideRuns: true,
  updatedAt: 1,
  updatedBy: "owner@example.com",
};

function newDraft(
  overrides: Partial<ProtectedSecretDraft> = {},
): ProtectedSecretDraft {
  return {
    ...protectedSecretForm.draft(),
    key: "API_KEY",
    value: "not-a-real-value",
    baseUrl: "https://api.example.com",
    ...overrides,
  };
}

function editDraft(
  overrides: Partial<ProtectedSecretDraft> = {},
): ProtectedSecretDraft {
  return { ...protectedSecretForm.draft(stored), ...overrides };
}

test("a name, a value and a site are enough", () => {
  const draft = {
    ...protectedSecretForm.draft(),
    key: "API_KEY",
    value: "not-a-real-value",
    baseUrl: "api.example.com",
  };
  assert.equal(protectedSecretForm.validate(draft, []), null);
  assert.deepEqual(protectedSecretForm.input(draft), {
    value: "not-a-real-value",
    baseUrl: "https://api.example.com",
    outsideRuns: false,
  });
});

test("https:// may be left out, but no other scheme is accepted", () => {
  for (const [typed, sent] of [
    ["api.example.com/v1/", "https://api.example.com/v1"],
    ["api.example.com:8443/v1", "https://api.example.com:8443/v1"],
    ["https://api.example.com", "https://api.example.com"],
  ]) {
    const draft = newDraft({ baseUrl: typed });
    assert.equal(protectedSecretForm.validate(draft, []), null, typed);
    assert.equal(protectedSecretForm.input(draft).baseUrl, sent);
  }
});

test("a new secret starts with an empty value, for agent runs only", () => {
  const draft = protectedSecretForm.draft();
  assert.equal(draft.value, "");
  assert.equal(draft.outsideRuns, false);
});

test("editing starts from the stored secret with an empty value", () => {
  assert.deepEqual(protectedSecretForm.draft(stored), {
    key: "HETZNER_TOKEN",
    value: "",
    baseUrl: "https://api.hetzner.cloud/v1",
    outsideRuns: true,
  });
});

test("saving an unchanged secret leaves the value out", () => {
  const draft = editDraft();
  assert.equal(protectedSecretForm.validate(draft, [stored.key], stored), null);
  const input = protectedSecretForm.input(draft);
  assert.equal("value" in input, false);
  assert.deepEqual(input, {
    baseUrl: stored.baseUrl,
    outsideRuns: true,
  });
});

test("the value is needed again once the site changed", () => {
  const needsValue = (overrides: Partial<ProtectedSecretDraft>) =>
    protectedSecretForm.needsValue(editDraft(overrides), stored);

  assert.equal(needsValue({}), false);
  assert.equal(needsValue({ outsideRuns: false }), false);
  assert.equal(needsValue({ baseUrl: `${stored.baseUrl}/ ` }), false);
  assert.equal(needsValue({ baseUrl: "https://evil.example.com" }), true);

  const moved = editDraft({ baseUrl: "https://other.example.com" });
  assert.match(
    protectedSecretForm.validate(moved, [], stored) ?? "",
    /^Enter the value again/,
  );
  assert.equal(
    protectedSecretForm.validate(
      { ...moved, value: "not-a-real-value" },
      [],
      stored,
    ),
    null,
  );
});

test("the request trims what was typed", () => {
  assert.deepEqual(
    protectedSecretForm.input(
      newDraft({
        key: " API_KEY ",
        baseUrl: " https://api.example.com/v1/ ",
        outsideRuns: true,
      }),
    ),
    {
      value: "not-a-real-value",
      baseUrl: "https://api.example.com/v1",
      outsideRuns: true,
    },
  );
});

test("names what to fix in a new secret", () => {
  const problem = (overrides: Partial<ProtectedSecretDraft>) =>
    protectedSecretForm.validate(newDraft(overrides), ["TAKEN"]) ?? "";

  assert.match(problem({ key: " " }), /^Enter a name/);
  assert.match(problem({ key: "1KEY" }), /^The name can only/);
  assert.match(problem({ key: "MY-KEY" }), /^The name can only/);
  assert.match(problem({ key: "TAKEN" }), /already a protected secret/);
  assert.match(problem({ value: "" }), /^Enter the value/);
  assert.match(problem({ value: "short" }), /at least 16 characters/);
  for (const baseUrl of [
    "",
    "http://api.example.com",
    "https://",
    "https://user@api.example.com",
    "user:password@api.example.com",
    "my api key",
    "https://api.example.com/?key=1",
  ]) {
    assert.match(problem({ baseUrl }), /https address/, baseUrl);
  }
});

test("refuses a pasted value of several lines, but not a trailing line break", () => {
  const problem = protectedSecretForm.pasteProblem;
  assert.match(problem("first-line\nsecond-line") ?? "", /single line/);
  assert.match(problem("first-line\r\nsecond-line\r\n") ?? "", /single line/);
  assert.equal(problem("not-a-real-value\n"), null);
  assert.equal(problem("not a real passphrase"), null);
});

test("no problem text repeats the typed value", () => {
  const problem = protectedSecretForm.validate(
    newDraft({ value: "abc-xyz" }),
    [],
  );
  assert.ok(problem);
  assert.equal(problem.includes("abc-xyz"), false);
});
