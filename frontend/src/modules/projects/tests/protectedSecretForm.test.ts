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
  });
});

test("https:// may be left out, and http:// has to be typed", () => {
  for (const [typed, sent] of [
    ["api.example.com/v1/", "https://api.example.com/v1"],
    ["api.example.com:8443/v1", "https://api.example.com:8443/v1"],
    ["https://api.example.com", "https://api.example.com"],
    ["http://api.example.com/v1/", "http://api.example.com/v1"],
  ]) {
    const draft = newDraft({ baseUrl: typed });
    assert.equal(protectedSecretForm.validate(draft, []), null, typed);
    assert.equal(protectedSecretForm.input(draft).baseUrl, sent);
  }
});

test("says that http:// sends the key unencrypted", () => {
  const hint = (baseUrl: string) =>
    protectedSecretForm.siteHint(newDraft({ baseUrl }));
  assert.match(hint(" HTTP://api.example.com"), /unencrypted/);
  for (const baseUrl of ["", "https://api.example.com", "http.example.com"]) {
    assert.doesNotMatch(hint(baseUrl), /unencrypted/, baseUrl);
  }
});

test("changing https:// to http:// needs the value again", () => {
  const draft = editDraft({
    baseUrl: stored.baseUrl.replace("https:", "http:"),
  });
  assert.equal(protectedSecretForm.needsValue(draft, stored), true);
});

test("a new secret starts with an empty value", () => {
  assert.equal(protectedSecretForm.draft().value, "");
});

test("editing starts from the stored secret with an empty value", () => {
  assert.deepEqual(protectedSecretForm.draft(stored), {
    key: "HETZNER_TOKEN",
    value: "",
    baseUrl: "https://api.hetzner.cloud/v1",
  });
});

test("saving an unchanged secret leaves the value out", () => {
  const draft = editDraft();
  assert.equal(protectedSecretForm.validate(draft, [stored.key], stored), null);
  const input = protectedSecretForm.input(draft);
  assert.equal("value" in input, false);
  assert.deepEqual(input, {
    baseUrl: stored.baseUrl,
  });
});

test("the value is needed again once the site changed", () => {
  const needsValue = (overrides: Partial<ProtectedSecretDraft>) =>
    protectedSecretForm.needsValue(editDraft(overrides), stored);

  assert.equal(needsValue({}), false);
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
      }),
    ),
    {
      value: "not-a-real-value",
      baseUrl: "https://api.example.com/v1",
    },
  );
});

test("names what to fix in a new secret", () => {
  const problem = (overrides: Partial<ProtectedSecretDraft>) =>
    protectedSecretForm.validate(newDraft(overrides), ["TAKEN"]) ?? "";

  assert.match(problem({ key: " " }), /^Enter a name/);
  assert.match(problem({ key: "1KEY" }), /^The name can only/);
  assert.match(problem({ key: "MY-KEY" }), /^The name can only/);
  assert.match(problem({ key: "TAKEN" }), /already a secret/);
  assert.match(problem({ value: "" }), /^Enter the value/);
  assert.equal(problem({ value: "7" }), "");
  for (const baseUrl of [
    "",
    "http://",
    "ssh://api.example.com",
    "postgres://api.example.com",
    "https://",
    "https://user@api.example.com",
    "user:password@api.example.com",
    "my api key",
    "https://api.example.com/?key=1",
  ]) {
    assert.match(problem({ baseUrl }), /web address/, baseUrl);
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
    newDraft({ value: "abc-xyz", baseUrl: "" }),
    [],
  );
  assert.ok(problem);
  assert.equal(problem.includes("abc-xyz"), false);
});
