import assert from "node:assert/strict";
import test from "node:test";
import { promptQueueState } from "./promptQueueState.ts";

test("failed, stale and old local drafts cannot put new messages behind a stopped item", () => {
  const inactive = [
    { id: "failed", text: "failed run", failed: true },
    { id: "stale", text: "old branch", stale: true },
    { id: "legacy", text: "local draft only", localDraft: true },
  ];
  assert.equal(promptQueueState.hasWaitingPrompt(inactive), false);
  assert.equal(promptQueueState.hasWaitingPrompt([...inactive, { id: "wait", text: "pending" }]), true);
});

test("a reconnect can confirm a pending or already-started queued request without replay", () => {
  const pending = [{ id: "a", text: "queued, not launched" }];
  assert.equal(promptQueueState.resolveAttempt("a", null, pending, []), "accepted");
  assert.equal(promptQueueState.resolveAttempt("b", null, pending, ["b"]), "accepted");
  assert.equal(promptQueueState.resolveAttempt("other", null, pending, []), "unknown");
});

test("only a directly matching acknowledgement may reject a queue request", () => {
  const rejected = { clientId: "a", accepted: false };
  assert.equal(promptQueueState.resolveAttempt("a", rejected, [], []), "rejected");
  assert.equal(promptQueueState.resolveAttempt("b", rejected, [], []), "unknown");
  assert.equal(promptQueueState.resolveAttempt("a", rejected, [], ["a"]), "accepted");
});
