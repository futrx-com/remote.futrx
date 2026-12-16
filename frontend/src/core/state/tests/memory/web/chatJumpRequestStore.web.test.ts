import assert from "node:assert/strict";
import { test } from "vitest";
import { chatJumpRequestStore } from "@/core/state/memory/web/chatJumpRequestStore.web.ts";

const hit = {
  turnId: "t",
  itemId: "1",
  startSeq: 5,
  endSeq: 5,
  kind: "user",
  t: 1,
  text: "x",
  highlights: [],
};

test("a jump request is seen only by its chat and consumed once", () => {
  let notified = 0;
  const unsubscribe = chatJumpRequestStore.subscribe(() => {
    notified++;
  });
  const jump = { chatId: "abcd", query: "x", hit };
  chatJumpRequestStore.getState().request(jump);
  assert.equal(chatJumpRequestStore.getState().peek("ffff"), null);
  assert.equal(chatJumpRequestStore.getState().peek("abcd"), jump);
  assert.equal(chatJumpRequestStore.getState().take(jump), true);
  assert.equal(chatJumpRequestStore.getState().take(jump), false);
  assert.equal(chatJumpRequestStore.getState().peek("abcd"), null);
  assert.equal(notified, 2);
  unsubscribe();
});

test("a newer request replaces one not yet consumed", () => {
  const first = { chatId: "abcd", query: "x", hit };
  const second = { chatId: "beef", query: "y", hit };
  chatJumpRequestStore.getState().request(first);
  chatJumpRequestStore.getState().request(second);
  assert.equal(chatJumpRequestStore.getState().take(first), false);
  assert.equal(chatJumpRequestStore.getState().peek("beef"), second);
  chatJumpRequestStore.getState().take(second);
});
