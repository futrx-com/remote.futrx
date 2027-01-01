import assert from "node:assert/strict";
import { test } from "vitest";
import { createDisplayNameStore } from "@/modules/users/state/displayNameStore.ts";

const settled = () => new Promise((resolve) => setTimeout(resolve));

test("addresses wanted together share one request and are asked once", async () => {
  const requests: string[][] = [];
  const store = createDisplayNameStore(async (emails) => {
    requests.push(emails);
    return { "sam@example.com": "Sam" };
  });
  const { want } = store.getState();
  want("Sam@Example.com");
  want("lee@example.com");
  want("sam@example.com");
  want("");
  await settled();
  want("lee@example.com");
  await settled();

  assert.deepEqual(requests, [["sam@example.com", "lee@example.com"]]);
  assert.deepEqual(store.getState().names, {
    "sam@example.com": "Sam",
    "lee@example.com": "",
  });
});

test("a failed lookup is tried again", async () => {
  let fail = true;
  const store = createDisplayNameStore(async () => {
    if (fail) throw new Error("offline");
    return { "sam@example.com": "Sam" };
  });
  store.getState().want("sam@example.com");
  await settled();
  assert.deepEqual(store.getState().names, {});
  fail = false;
  store.getState().want("sam@example.com");
  await settled();
  assert.equal(store.getState().names["sam@example.com"], "Sam");
});

test("a name saved during a lookup is not replaced by the older answer", async () => {
  const store = createDisplayNameStore(async () => ({
    "sam@example.com": "Old",
  }));
  store.getState().want("sam@example.com");
  store.getState().remember("Sam@example.com", "New");
  await settled();
  assert.equal(store.getState().names["sam@example.com"], "New");
});
