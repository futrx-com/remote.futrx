import assert from "node:assert/strict";
import { expect, onTestFinished, test } from "vitest";
import type { ProtectedSecretInput } from "@/modules/projects/models/protectedSecret.ts";
import { projectProtectedSecretsApi } from "@/modules/projects/transport/projectProtectedSecretsApi.ts";

interface SentRequest {
  method?: string;
  url: string;
  body?: unknown;
}

/** Answers every request with `response` and records what was sent. */
function serve(response: () => Response): SentRequest[] {
  const sent: SentRequest[] = [];
  const originalFetch = globalThis.fetch;
  onTestFinished(() => {
    globalThis.fetch = originalFetch;
  });
  globalThis.fetch = async (url, init) => {
    sent.push({
      method: init?.method,
      url: String(url),
      body: init?.body ? JSON.parse(String(init.body)) : undefined,
    });
    return response();
  };
  return sent;
}

const input: ProtectedSecretInput = {
  value: "not-a-real-value",
  baseUrl: "https://api.example.com",
};

test("lists protected secrets and reads a null list as empty", async () => {
  const sent = serve(() => Response.json(null));
  assert.deepEqual(
    await projectProtectedSecretsApi.listProtectedSecrets("p/1"),
    [],
  );
  assert.deepEqual(sent, [
    { method: "GET", url: "/api/projects/p%2F1/vault", body: undefined },
  ]);
});

test("sends the value in the body and never in the address", async () => {
  const sent = serve(() => Response.json({ key: "API_KEY" }));
  await projectProtectedSecretsApi.setProtectedSecret("p1", "API_KEY", input);
  assert.deepEqual(sent, [
    { method: "PUT", url: "/api/projects/p1/vault/API_KEY", body: input },
  ]);
});

test("deletes a protected secret by key", async () => {
  const sent = serve(() => Response.json({ ok: true }));
  await projectProtectedSecretsApi.deleteProtectedSecret("p1", "API_KEY");
  assert.equal(sent[0].method, "DELETE");
  assert.equal(sent[0].url, "/api/projects/p1/vault/API_KEY");
});

test("passes on the server's explanation when saving fails", async () => {
  serve(() =>
    Response.json({ error: "a secret has this name" }, { status: 409 }),
  );
  await expect(
    projectProtectedSecretsApi.setProtectedSecret("p1", "API_KEY", input),
  ).rejects.toThrow("a secret has this name");
});

test("lists projects to review and dismisses the notice", async () => {
  const listed = [{ projectId: "p1", name: "Shop" }];
  const sent = serve(() => Response.json({ projects: listed }));
  assert.deepEqual(
    await projectProtectedSecretsApi.listVariableReviewProjects(),
    listed,
  );
  await projectProtectedSecretsApi.dismissVariableReview();
  assert.deepEqual(
    sent.map(({ method, url }) => `${method} ${url}`),
    ["GET /api/vault/variable-review", "DELETE /api/vault/variable-review"],
  );
});
