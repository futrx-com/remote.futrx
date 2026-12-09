import { PROJECT_HUES } from "@/modules/workspace/constants/workspace.ts";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type { ChatTimeGroup } from "@/modules/workspace/models/workspace.ts";

class WorkspaceNavigationService {
  /** Newest first, bucketed by calendar day. Empty buckets are left out. */
  timeGroups(chats: ChatMeta[], now = Date.now()): ChatTimeGroup[] {
    const midnight = new Date(now);
    midnight.setHours(0, 0, 0, 0);
    const daysBack = (days: number) => {
      const date = new Date(midnight);
      date.setDate(date.getDate() - days);
      return date.getTime();
    };
    const buckets = [
      { label: "Today", since: daysBack(0) },
      { label: "Yesterday", since: daysBack(1) },
      { label: "Previous 7 days", since: daysBack(7) },
      { label: "Previous 30 days", since: daysBack(30) },
      { label: "Older", since: -Infinity },
    ].map((bucket) => ({ ...bucket, chats: [] as ChatMeta[] }));

    for (const chat of [...chats].sort(
      (left, right) => right.lastMessageAt - left.lastMessageAt,
    )) {
      buckets
        .find((bucket) => (chat.lastMessageAt || 0) >= bucket.since)!
        .chats.push(chat);
    }
    return buckets
      .filter((bucket) => bucket.chats.length > 0)
      .map(({ label, chats: grouped }) => ({ label, chats: grouped }));
  }

  /** Where "New chat" goes: the project in front of the user, else the one
   *  used most recently, else any usable one. Undefined means no project. */
  newChatProjectId(
    chats: ChatMeta[],
    projects: ProjectMeta[],
    activeChatId: string | null,
  ): string | undefined {
    const usable = new Set(
      projects
        .filter((project) => project.status !== "provisioning")
        .map((project) => project.id),
    );
    const active = chats.find((chat) => chat.id === activeChatId);
    if (active) {
      if (!active.projectId) return undefined;
      if (usable.has(active.projectId)) return active.projectId;
    }
    const recent = [...chats]
      .sort((left, right) => right.lastMessageAt - left.lastMessageAt)
      .find((chat) => chat.projectId && usable.has(chat.projectId));
    return (
      recent?.projectId ??
      projects.find((project) => usable.has(project.id))?.id
    );
  }

  /** Two letters that stand for a project in tight spaces. */
  monogram(name: string): string {
    const words = name.split(/[^\p{L}\p{N}]+/u).filter(Boolean);
    const letters =
      words.length > 1
        ? [words[0], words[1]].map((word) => Array.from(word)[0])
        : Array.from(words[0] ?? "?").slice(0, 2);
    return letters.join("").toUpperCase();
  }

  /** A stable colour per project, from a fixed set: eight evenly told-apart
   *  hues that the badge draws at one saturation and lightness. */
  hue(id: string): number {
    let hash = 0;
    for (const character of id)
      hash = (hash * 31 + character.codePointAt(0)!) >>> 0;
    return PROJECT_HUES[hash % PROJECT_HUES.length];
  }
}

export const workspaceNavigationService = new WorkspaceNavigationService();
