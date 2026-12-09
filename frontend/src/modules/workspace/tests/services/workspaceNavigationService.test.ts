import assert from "node:assert/strict";
import { test } from "vitest";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { PROJECT_HUES } from "@/modules/workspace/constants/workspace.ts";
import { workspaceNavigationService as service } from "@/modules/workspace/services/workspaceNavigationService.ts";

const chat = (id: string, lastMessageAt: number, projectId?: string) =>
  ({ id, title: id, createdAt: 1, lastMessageAt, projectId }) as ChatMeta;
const project = (id: string, status = "running") =>
  ({ id, name: id, status }) as ProjectMeta;

test("groups chats by calendar day, newest first, without empty groups", () => {
  const now = new Date(2026, 4, 20, 15).getTime();
  const at = (day: number, hour = 12) => new Date(2026, 4, day, hour).getTime();
  const groups = service.timeGroups(
    [
      chat("old", at(1) - 40 * 86_400_000),
      chat("early", at(20, 0)),
      chat("late", at(20, 14)),
      chat("yesterday", at(19, 23)),
    ],
    now,
  );
  assert.deepEqual(
    groups.map((group) => [group.label, group.chats.map((item) => item.id)]),
    [
      ["Today", ["late", "early"]],
      ["Yesterday", ["yesterday"]],
      ["Older", ["old"]],
    ],
  );
});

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

test("builds monograms and stable hues", () => {
  assert.equal(service.monogram("gamerhead"), "GA");
  assert.equal(service.monogram("my-side project"), "MS");
  assert.equal(service.monogram(""), "?");
  assert.equal(service.hue("abc"), service.hue("abc"));
  assert.ok(
    ["a", "b", "project-17", ""].every((id) =>
      (PROJECT_HUES as readonly number[]).includes(service.hue(id)),
    ),
  );
});
