import assert from "node:assert/strict";
import { onTestFinished, test, vi } from "vitest";

import { extensionEventService } from "@/modules/extensions/services/extensionEventService.ts";
import type {
  ExtensionEventHandler,
  UploadCompletedEvent,
} from "@/modules/extensions/models/extension.ts";

const upload: UploadCompletedEvent = {
  chatId: "chat-1",
  projectId: "project-1",
  fileName: "shot-a8ho.png",
  directory: "/workspace/.uploads",
  path: "/workspace/.uploads/shot-a8ho.png",
  size: 233361,
  claim: () => {},
};

/**
 * Subscribes through the app-wide instance and drops the application when the test
 * ends, the way the host does when an application is uninstalled.
 */
function subscribe(
  applicationId: string,
  handler: ExtensionEventHandler<"upload.completed">,
): () => void {
  onTestFinished(() => extensionEventService.removeApplication(applicationId));
  return extensionEventService.on(applicationId, "upload.completed", handler);
}

test("a handler receives the events it subscribed to", () => {
  const seen: UploadCompletedEvent[] = [];
  subscribe("s3disk", (event) => {
    seen.push(event);
  });

  extensionEventService.emit("upload.completed", upload);

  assert.deepEqual(seen, [upload]);
});

test("unsubscribing stops delivery", () => {
  let calls = 0;
  const off = subscribe("s3disk", () => {
    calls += 1;
  });

  extensionEventService.emit("upload.completed", upload);
  off();
  extensionEventService.emit("upload.completed", upload);

  assert.equal(calls, 1);
});

test("a throwing handler does not stop the ones after it", () => {
  // The emitter sits inside the upload's onSuccess, so one extension throwing
  // has to cost that extension and nothing else.
  vi.spyOn(console, "error").mockImplementation(() => {});
  let reached = false;
  subscribe("broken", () => {
    throw new Error("boom");
  });
  subscribe("s3disk", () => {
    reached = true;
  });

  assert.doesNotThrow(() =>
    extensionEventService.emit("upload.completed", upload),
  );
  assert.equal(reached, true);
});

test("a handler may unsubscribe itself mid-emit", () => {
  let second = 0;
  const off = subscribe("s3disk", () => {
    off();
  });
  subscribe("other", () => {
    second += 1;
  });

  extensionEventService.emit("upload.completed", upload);

  assert.equal(second, 1);
});

test("removing an application drops its subscriptions and only its own", () => {
  // An uninstalled application keeps its entry module in the page, so its handlers
  // would otherwise keep firing for an app that is no longer installed.
  let removed = 0;
  let kept = 0;
  subscribe("s3disk", () => {
    removed += 1;
  });
  subscribe("other", () => {
    kept += 1;
  });

  extensionEventService.removeApplication("s3disk");
  extensionEventService.emit("upload.completed", upload);

  assert.equal(removed, 0);
  assert.equal(kept, 1);
});
