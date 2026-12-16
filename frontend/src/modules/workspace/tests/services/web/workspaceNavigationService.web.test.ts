import assert from "node:assert/strict";
import { test } from "vitest";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { workspaceNavigationService as service } from "@/modules/workspace/services/web/workspaceNavigationService.web.ts";

const chat = (id: string, lastMessageAt: number, projectId?: string) =>
  ({ id, title: id, createdAt: 1, lastMessageAt, projectId }) as ChatMeta;
const project = (id: string, status = "running") =>
  ({ id, name: id, status }) as ProjectMeta;

test("a new chat follows the active chat, including one without a project", () => {
  const projects = [project("a"), project("b")];
  const chats = [chat("1", 10, "a"), chat("2", 20, "b"), chat("loose", 30)];
  assert.equal(service.newChatProjectId(chats, projects, "1"), "a");
  assert.equal(service.newChatProjectId(chats, projects, "loose"), undefined);
  assert.equal(service.newChatProjectId(chats, projects, null), "b");
});

test("a new chat skips projects that are still provisioning", () => {
  const projects = [project("a", "provisioning"), project("b")];
  assert.equal(
    service.newChatProjectId([chat("1", 10, "a")], projects, "1"),
    "b",
  );
});
