import assert from "node:assert/strict";
import { onTestFinished, test } from "vitest";

import { announceUpload as announceUploadWith } from "@/modules/chat/services/web/attachmentClaimPolicy.web.ts";
import type {
  CompletedUpload,
  UploadCompletedEvent,
} from "@/core/models/extensionEvents.ts";
import { extensionEventService } from "@/core/state/memory/web/extensionEvents.web.ts";

const announceUpload = announceUploadWith.bind(null, (upload) =>
  extensionEventService.emit("upload.completed", upload),
);

const UPLOAD: CompletedUpload = {
  chatId: "chat-1",
  projectId: "project-1",
  fileName: "shot-a8ho.png",
  directory: "/workspace/.uploads",
  path: "/workspace/.uploads/shot-a8ho.png",
  size: 233361,
};
const MOVED = "/workspace/s3/uploads/shot-a8ho.png";

/** Installs an extension for one test; the service is the app-wide instance. */
function extension(
  applicationId: string,
  handler: (event: UploadCompletedEvent) => void,
): void {
  extensionEventService.on(applicationId, "upload.completed", handler);
  onTestFinished(() => extensionEventService.removeApplication(applicationId));
}

/** Installs one that takes the attachment over with `work`. */
function claimant(applicationId: string, work: Promise<string | void>): void {
  extension(applicationId, (event) => {
    event.claim(work);
  });
}

test("an upload nothing claimed is finished the moment it is announced", () => {
  assert.equal(announceUpload(UPLOAD), null);
});

test("an extension that only watches is handed the upload, not waited for", () => {
  const seen: UploadCompletedEvent[] = [];
  extension("s3disk", (event) => {
    seen.push(event);
  });

  const claimed = announceUpload(UPLOAD);

  assert.equal(claimed, null);
  assert.deepEqual(seen, [{ ...UPLOAD, claim: seen[0]?.claim }]);
});

test("a claim resolving with a path re-points the prompt", async () => {
  claimant("s3disk", Promise.resolve(MOVED));

  assert.equal(await announceUpload(UPLOAD), MOVED);
});

test("a claim that resolves with nothing leaves the attachment alone", async () => {
  // The extension looked at the upload but did not move it, so the path the
  // composer already has is still the right one.
  claimant("s3disk", Promise.resolve());

  assert.equal(await announceUpload(UPLOAD), null);
});

test("a rejected claim leaves the attachment where it is", async () => {
  // The move failed, so .uploads still holds the file — re-pointing the
  // prompt here would hand the agent a path to nothing.
  claimant("s3disk", Promise.reject(new Error("bucket down")));

  assert.equal(await announceUpload(UPLOAD), null);
});

test("one failing claim does not discard another's move", async () => {
  claimant("broken", Promise.reject(new Error("bucket down")));
  claimant("s3disk", Promise.resolve(MOVED));

  assert.equal(await announceUpload(UPLOAD), MOVED);
});

test("the last claim to move the file wins", async () => {
  const archived = "/workspace/s3/archive/shot-a8ho.png";
  claimant("s3disk", Promise.resolve(MOVED));
  claimant("archiver", Promise.resolve(archived));

  assert.equal(await announceUpload(UPLOAD), archived);
});

test("every claim is waited for, not just the first to settle", async () => {
  let finished = false;
  const slow = new Promise<string>((resolve) => {
    setTimeout(() => {
      finished = true;
      resolve(MOVED);
    }, 20);
  });
  claimant("watcher", Promise.resolve());
  claimant("s3disk", slow);

  const relocated = await announceUpload(UPLOAD);

  assert.equal(finished, true);
  assert.equal(relocated, MOVED);
});

test("a claim that never settles is abandoned rather than wedging the composer", async () => {
  claimant("s3disk", new Promise<string>(() => {}));

  assert.equal(await announceUpload(UPLOAD, 10), null);
});
