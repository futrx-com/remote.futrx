import { resolveFileOpener } from "@/core/services/resolveFileOpener.ts";
import assert from "node:assert/strict";
import { test } from "vitest";
import {
  internalPathOpenUrl,
  isSandboxLink,
} from "@/modules/chat/services/workspaceLinkService.ts";
import { fileOpenerStore } from "@/core/state/memory/fileOpenerStore.ts";

test("file links use an installed application's opener", () => {
  const dispose = fileOpenerStore
    .getState()
    .register(
      "editor",
      ["p1"],
      ({ path, line }) =>
        `/apps/project/editor/?file=${encodeURIComponent(path)}&line=${line ?? 0}`,
    );
  try {
    assert.equal(
      internalPathOpenUrl("/workspace/src/App.tsx:12", {
        chatId: "chat-1",
        cwd: "/var/lib/remote/projects/project/workspace",
        openFileUrl: (request) =>
          resolveFileOpener(
            fileOpenerStore.getState().forProject("p1"),
            request,
          ),
      }),
      "/apps/project/editor/?file=%2Fworkspace%2Fsrc%2FApp.tsx&line=12",
    );
  } finally {
    dispose();
  }
});

test("file links download when no project opener is installed", () => {
  assert.equal(
    internalPathOpenUrl("/workspace/README.md", {
      chatId: "chat-1",
      cwd: "/var/lib/remote/projects/project/workspace",
    }),
    "/api/chats/chat-1/files/download?path=README.md",
  );
});

test("the registry supplies the selecting project to a file opener", () => {
  const dispose = fileOpenerStore
    .getState()
    .register(
      "project-editor",
      ["p1", "p2"],
      ({ projectId }) => projectId ?? null,
    );
  try {
    const request = {
      cwd: "/workspace",
      path: "/workspace/README.md",
      projectId: "wrong",
    };
    assert.equal(
      resolveFileOpener(fileOpenerStore.getState().forProject("p1"), request),
      "p1",
    );
    assert.equal(
      resolveFileOpener(fileOpenerStore.getState().forProject("p2"), request),
      "p2",
    );
    assert.equal(
      resolveFileOpener(
        fileOpenerStore.getState().forProject("missing"),
        request,
      ),
      null,
    );
  } finally {
    dispose();
  }
});

const chatIn = (folder: string) => ({
  chatId: "chat-1",
  cwd: `/var/lib/remote/projects/project/workspace${folder}`,
});
const media = (path: string) =>
  `/api/chats/chat-1/media-open?path=${encodeURIComponent(path)}`;

test("relative paths open from the chat's folder", () => {
  for (const [href, folder, path] of [
    [
      "./.browser/screenshots/live.png",
      "",
      "/workspace/.browser/screenshots/live.png",
    ],
    ["shots/live.png", "", "/workspace/shots/live.png"],
    ["live.png", "/app", "/workspace/app/live.png"],
    ["../song.wav", "/app", "/workspace/song.wav"],
    [" ./live.png ", "/app/", "/workspace/app/live.png"],
  ])
    assert.equal(internalPathOpenUrl(href, chatIn(folder)), media(path), href);
  assert.equal(
    internalPathOpenUrl("docs/README.md:12", chatIn("")),
    "/api/chats/chat-1/files/download?path=docs%2FREADME.md",
  );
});

test("relative paths cannot leave the workspace", () => {
  for (const href of [
    "../secret.png",
    "../../etc/passwd",
    "../other/workspace/a.png",
  ])
    assert.equal(internalPathOpenUrl(href, chatIn("")), null, href);
});

test("addresses, anchors and hosts are not files", () => {
  for (const href of [
    "https://example.com/a.png",
    "mailto:sam@example.com",
    "javascript:alert(1)",
    "//example.com/a.png",
    "#heading",
    "?page=2",
    "localhost:3000",
    "localhost:3000/a.png",
    "",
  ])
    assert.equal(internalPathOpenUrl(href, chatIn("")), null, href);
});

test("a relative path needs a chat in a workspace", () => {
  assert.equal(internalPathOpenUrl("./a.png"), null);
  assert.equal(
    internalPathOpenUrl("./a.png", { chatId: "chat-1", cwd: "/root" }),
    null,
  );
});

test("sandbox links open only files in the workspace", () => {
  assert.equal(
    internalPathOpenUrl("sandbox:/workspace/quick.wav", chatIn("")),
    media("/workspace/quick.wav"),
  );
  assert.equal(
    internalPathOpenUrl("sandbox:/mnt/data/quick.wav", chatIn("")),
    null,
  );
  assert.equal(isSandboxLink("sandbox:/mnt/data/quick.wav"), true);
  assert.equal(isSandboxLink("./sandbox:notes.md"), false);
});
