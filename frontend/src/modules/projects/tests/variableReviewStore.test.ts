import assert from "node:assert/strict";
import { beforeEach, onTestFinished, test } from "vitest";
import { variableReviewStore } from "@/modules/projects/state/variableReviewStore.ts";

const shop = { projectId: "p1", name: "Shop" };

/** Answers with what `answer` returns, or fails, and records the methods. */
function serve(answer: () => Response): string[] {
  const methods: string[] = [];
  const originalFetch = globalThis.fetch;
  onTestFinished(() => {
    globalThis.fetch = originalFetch;
  });
  globalThis.fetch = async (_url, init) => {
    methods.push(init?.method ?? "GET");
    return answer();
  };
  return methods;
}

const failure = () => Response.json({ error: "unavailable" }, { status: 503 });

beforeEach(() => variableReviewStore.setState({ email: "", projects: [] }));

test("both sidebar views share one request and dismissal", async () => {
  const methods = serve(() => Response.json({ projects: [shop] }));
  const { load, dismiss } = variableReviewStore.getState();
  await Promise.all([load("one@example.com"), load("one@example.com")]);
  assert.deepEqual(variableReviewStore.getState().projects, [shop]);
  await dismiss();
  await load("one@example.com");
  assert.deepEqual(methods, ["GET", "DELETE"]);
  assert.deepEqual(variableReviewStore.getState().projects, []);
});

test("a late response cannot show another account's projects", async () => {
  let first = true;
  serve(() => {
    const projects = first ? [shop] : [];
    first = false;
    return Response.json({ projects });
  });
  const { load } = variableReviewStore.getState();
  await Promise.all([load("one@example.com"), load("two@example.com")]);
  assert.deepEqual(variableReviewStore.getState().projects, []);
});

test("a failed request can be retried", async () => {
  serve(failure);
  const { load } = variableReviewStore.getState();
  await load("one@example.com");
  serve(() => Response.json({ projects: [shop] }));
  await load("one@example.com");
  assert.deepEqual(variableReviewStore.getState().projects, [shop]);
});

test("closing the notice hides it at once and brings it back on failure", async () => {
  variableReviewStore.setState({ projects: [shop] });
  serve(() => Response.json({ ok: true }));
  const closing = variableReviewStore.getState().dismiss();
  assert.deepEqual(variableReviewStore.getState().projects, []);
  await closing;
  assert.deepEqual(variableReviewStore.getState().projects, []);

  variableReviewStore.setState({ projects: [shop] });
  serve(failure);
  await variableReviewStore.getState().dismiss();
  assert.deepEqual(variableReviewStore.getState().projects, [shop]);
});
