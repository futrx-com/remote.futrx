import assert from "node:assert/strict";
import { test } from "node:test";

import { axis, completes, destination } from "#core/services/swipe.ts";
import { back, go, route, startRouter } from "#core/state/router.ts";

const tabs = ["/", "/tasks", "/lists", "/notes", "/inbox"];

test("swipe follows tab order without wrapping or taking a diagonal scroll", () => {
  assert.equal(axis(5, 6), "waiting");
  assert.equal(axis(-12, 9), "vertical");
  assert.equal(axis(11, -32), "vertical");
  assert.equal(axis(-18, 8), "horizontal");
  assert.equal(destination(["/"], "/", -120), undefined);
  assert.equal(destination(tabs, "/", 120), undefined);
  assert.equal(destination(tabs, "/inbox", -200), undefined);
  assert.equal(destination(tabs, "/tasks", 120), "/");
  assert.equal(destination(tabs, "/tasks", -120), "/lists");
  assert.equal(destination(tabs, "/settings", -120), undefined);
});

test("distance or a deliberate flick completes a swipe, reversing or barely moving cancels it", () => {
  assert.equal(completes(120, 400, 0), true);
  assert.equal(completes(120, 500, 0), false);
  assert.equal(completes(70, 400, 0.6), true);
  assert.equal(completes(20, 400, 1.5), false);
  assert.equal(completes(160, 400, -0.8), false);
});

test("only details grow the stack, including after a deep link and rapid tab taps", async (t) => {
  type State = { parents: string[] };
  const origin = "https://app.example";
  const entries = [{ url: new URL("/lists/one", origin), state: { parents: [] as string[] } }];
  let index = 0;
  let pop: (event: { state: State }) => void;
  const history = {
    get state() { return entries[index]!.state; },
    replaceState(state: State, _: string, url: string) {
      entries[index] = { url: new URL(url, origin), state };
    },
    pushState(state: State, _: string, url: string) {
      entries.splice(++index, entries.length, { url: new URL(url, origin), state });
    },
    go(delta: number) {
      queueMicrotask(() => {
        index += delta;
        pop({ state: history.state });
      });
    },
    back() { history.go(-1); }
  };
  Object.assign(globalThis, {
    window: {
      history,
      get location() { return entries[index]!.url; },
      addEventListener(_: string, listener: typeof pop) { pop = listener; }
    }
  });
  t.after(() => { Reflect.deleteProperty(globalThis, "window"); });

  startRouter(tabs, ["/inbox"]);
  assert.equal(route().root, false);
  back("/lists");
  assert.equal(route().path, "/lists");
  assert.equal(route().motion, "pop");
  go("/tasks");
  assert.equal(route().motion, "previous");
  go("/inbox");
  assert.equal(route().motion, "next");
  go("/inbox/thread", { replace: true });
  assert.equal(route().root, true);
  assert.equal(route().tab, "/inbox");
  go("/notes");
  go("/inbox");
  assert.equal(route().path, "/inbox/thread");
  assert.equal(entries.length, 1);
  go("/settings");
  go("/settings/device");
  assert.equal(route().motion, "push");
  assert.deepEqual(route().parents, ["/inbox/thread", "/settings"]);
  back("/");
  await Promise.resolve();
  assert.equal(route().path, "/settings");
  assert.equal(route().motion, "pop");
  history.go(1);
  await Promise.resolve();
  assert.equal(route().path, "/settings/device");
  assert.equal(route().motion, "push");
  go("/tasks");
  go("/lists");
  await Promise.resolve();
  assert.equal(index, 0);
  assert.equal(route().path, "/lists");
  assert.deepEqual(route().parents, []);
  assert.throws(() => go("//other.example/"));
});
